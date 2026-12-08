package api

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	textunicode "golang.org/x/text/encoding/unicode"
)

type assrtTestTransport func(*http.Request) (*http.Response, error)

func (f assrtTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestAutomaticAssrtFallback(t *testing.T) {
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	sub, err := z.Create("Example.2024.BluRay.chs.ass")
	if err != nil {
		t.Fatal(err)
	}
	ass := "[Script Info]\n[Events]\n" + strings.Repeat("Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,中文字幕\n", 8)
	encoded, err := textunicode.UTF16(textunicode.LittleEndian, textunicode.UseBOM).NewEncoder().String(ass)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(sub, encoded); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}

	old := subtitleHTTP
	t.Cleanup(func() { subtitleHTTP = old })
	const detail = "https://assrt.net/xml/sub/1/1234.xml"
	const download = "/download/1234/Example.zip"
	subtitleHTTP = &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: assrtTestTransport(func(req *http.Request) (*http.Response, error) {
			status, headers := http.StatusOK, make(http.Header)
			var body []byte
			switch {
			case req.URL.Host == "v3-cinemeta.strem.io":
				status = http.StatusServiceUnavailable
			case req.URL.Path == "/sub/" && req.URL.Host == "assrt.net":
				body = []byte(
					`<div class="subitem"><a class="introtitle" href="/xml/sub/1/1235.xml">Example.2024.WEB-DL</a><i id="sublangchs"></i></div>` +
						`<div class="subitem"><a class="introtitle" href="/xml/sub/1/1234.xml">Example.2024.1080p.BluRay</a><i id="sublangchs"></i></div>`)
			case req.URL.String() == detail:
				body = []byte(`<a id="btn_download" href="` + download + `">Download</a>`)
			case req.URL.Host == "assrt.net" && req.URL.Path == download:
				status = http.StatusFound
				headers.Set("Location", "http://file0.assrt.net"+download+"?_=1")
			case req.URL.String() == "https://file0.assrt.net"+download+"?_=1" && req.Referer() == detail:
				body = archive.Bytes()
			default:
				t.Errorf("unexpected request: %s", req.URL)
				return nil, fmt.Errorf("unexpected request")
			}
			return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(bytes.NewReader(body)), Request: req}, nil
		}),
	}
	root := t.TempDir()
	const media = "Example.2024.2160p.BluRay"
	for name, contents := range map[string]string{
		media + ".strm": "",
		media + ".nfo":  "<movie><title>Example</title><year>2024</year></movie>",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	h := Handler{strmDir: root}
	rec := httptest.NewRecorder()
	h.autoSubtitle(rec, httptest.NewRequest(http.MethodPost, "/auto?file="+media+".strm", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "射手网") {
		t.Fatal(rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(root, media+".zh.ass"))
	if err != nil || string(got) != ass {
		t.Fatalf("UTF-16 subtitle was not saved as UTF-8: %v", err)
	}
}
