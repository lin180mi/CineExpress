package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type subtitleTestTransport struct{}

func (subtitleTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string
	switch req.URL.Host {
	case "v3-cinemeta.strem.io":
		body = `{"metas":[{"id":"tt12345","name":"Example","releaseInfo":"2024"}]}`
	case "opensubtitles-v3.strem.io":
		if !strings.Contains(req.URL.Path, "tt12345:1:2") {
			panic(req.URL.Path)
		}
		body = `{"subtitles":[{"lang":"chi","URL":"https://subs5.strem.io/example","SubtitleFileName":"sample.srt"}]}`
	default:
		body = "1\n00:00:01,000 --> 00:00:02,000\n中文"
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
}
func TestAutomaticEpisodeFixture(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Show", "Season 01")
	os.MkdirAll(dir, 0755)
	file := "Show/Season 01/Show.S01E02.strm"
	os.WriteFile(filepath.Join(root, file), nil, 0644)
	os.WriteFile(filepath.Join(root, "Show", "tvshow.nfo"), []byte("<tvshow><title>Example</title><year>2024</year></tvshow>"), 0644)
	old := subtitleHTTP
	subtitleHTTP = &http.Client{Transport: subtitleTestTransport{}}
	defer func() { subtitleHTTP = old }()
	h := Handler{strmDir: root}
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("POST", "/auto?file=Show%2FSeason%2001%2FShow.S01E02.strm", nil)
		w := httptest.NewRecorder()
		h.autoSubtitle(w, r)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	b, e := os.ReadFile(filepath.Join(dir, "Show.S01E02.zh.srt"))
	if e != nil || !strings.Contains(string(b), "中文") {
		t.Fatal(e)
	}
}

func TestImportSubtitleToMovieDir(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Movies", "Darkest Hour (2017)")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	file := "Movies/Darkest Hour (2017)/Darkest Hour.strm"
	if err := os.WriteFile(filepath.Join(root, file), nil, 0644); err != nil {
		t.Fatal(err)
	}
	old := subtitleHTTP
	subtitleHTTP = &http.Client{Transport: subtitleTestTransport{}}
	defer func() { subtitleHTTP = old }()
	h := Handler{strmDir: root}

	// First import saves to .zh.srt
	req1 := httptest.NewRequest("POST", "/subtitles/import?file=Movies%2FDarkest%20Hour%20(2017)%2FDarkest%20Hour.strm", strings.NewReader(`{"url":"https://subs5.strem.io/example","name":"Darkest.Hour.cht.srt","lang":"zh"}`))
	rec1 := httptest.NewRecorder()
	h.importSubtitle(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec1.Code, rec1.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "Darkest Hour.zh.srt")); err != nil {
		t.Fatalf("expected primary subtitle file: %v", err)
	}

	// Second import avoids overwriting and saves to .2.zh.srt
	req2 := httptest.NewRequest("POST", "/subtitles/import?file=Movies%2FDarkest%20Hour%20(2017)%2FDarkest%20Hour.strm", strings.NewReader(`{"url":"https://subs5.strem.io/example","name":"Darkest.Hour.chs.srt","lang":"zh"}`))
	rec2 := httptest.NewRecorder()
	h.importSubtitle(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 on second import, got %d: %s", rec2.Code, rec2.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "Darkest Hour.2.zh.srt")); err != nil {
		t.Fatalf("expected numbered subtitle file: %v", err)
	}

	// Disallowed host is rejected
	reqBad := httptest.NewRequest("POST", "/subtitles/import?file=Movies%2FDarkest%20Hour%20(2017)%2FDarkest%20Hour.strm", strings.NewReader(`{"url":"https://evil.example/sub.srt","name":"sub.srt","lang":"zh"}`))
	recBad := httptest.NewRecorder()
	h.importSubtitle(recBad, reqBad)
	if recBad.Code == http.StatusOK {
		t.Fatalf("expected disallowed host to fail, got 200: %s", recBad.Body.String())
	}
}
