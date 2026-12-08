package api

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nwaples/rardecode/v2"
	"golang.org/x/net/html"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	textunicode "golang.org/x/text/encoding/unicode"
)

const (
	assrtArchiveLimit     = 8 << 20
	assrtUnpackedLimit    = 16 << 20
	assrtEntryLimit       = 64
	assrtDownloadAttempts = 4
)

var (
	assrtFileHost = regexp.MustCompile("^file[0-9]+[.]assrt[.]net$")
	srtTiming     = regexp.MustCompile("^[0-9]{2}:[0-9]{2}:[0-9]{2}[,.][0-9]{3} +--> +[0-9]{2}:[0-9]{2}:[0-9]{2}[,.][0-9]{3}")
	assTiming     = regexp.MustCompile("^Dialogue: *[0-9]+,[0-9]+:[0-9]{2}:[0-9]{2}[.][0-9]{2},[0-9]+:[0-9]{2}:[0-9]{2}[.][0-9]{2},")
)

type downloadedSubtitle struct {
	ext  string
	data []byte
}

func findAssrtSubtitle(r *http.Request, query subtitleMediaQuery, file string) (downloadedSubtitle, error) {
	results, err := lookupAssrt(r, query)
	if err != nil {
		return downloadedSubtitle{}, err
	}
	release := normalizeSubtitleTitle(path.Base(file))
	score := func(hit subResult) int {
		name := normalizeSubtitleTitle(hit.Name)
		score := 0
		for _, hints := range [][]string{{"2160p", "4k"}, {"1080p"}, {"720p"}, {"x265", "h265", "hevc"}, {"x264", "h264", "avc"}, {"remux"}} {
			if containsSubtitleHint(release, hints) && containsSubtitleHint(name, hints) {
				score += 2
			}
		}
		if strings.Contains(hit.Language, "简体") {
			score++
		}
		return score
	}
	sort.SliceStable(results, func(i, j int) bool { return score(results[i]) > score(results[j]) })
	attempts := 0
	for _, hit := range results {
		if !query.IsEpisode && subtitleYear.FindString(hit.Name) != query.Year {
			continue
		}
		if !assrtReleaseCompatible(release, normalizeSubtitleTitle(hit.Name)) {
			continue
		}
		if attempts == assrtDownloadAttempts || r.Context().Err() != nil {
			break
		}
		attempts++
		ext, archive, downloadErr := downloadAssrtArchive(r, hit.URL)
		if downloadErr != nil {
			err = downloadErr
			continue
		}
		if sub := readAssrtArchive(ext, hit.Language, archive); sub.data != nil {
			return sub, nil
		}
	}
	return downloadedSubtitle{}, err
}

// Match the source and edition when known. Resolution and codec may differ.
func assrtReleaseCompatible(file, name string) bool {
	source := func(release string) string {
		switch {
		case containsSubtitleHint(release, []string{"dvdscr", "hdts", "hdcam", "telesync", "telecine"}):
			return "preview"
		case containsSubtitleHint(release, []string{"bluray", "bdrip", "brrip"}):
			return "bluray"
		case containsSubtitleHint(release, []string{"webdl", "webrip", "web1080", "web2160", "web720"}):
			return "web"
		case containsSubtitleHint(release, []string{"hdtv", "dvdrip", "dvdremux"}):
			return "broadcast"
		}
		return ""
	}
	target, candidate := source(file), source(name)
	if candidate == "preview" || target != "" && target != candidate {
		return false
	}
	for _, cut := range []string{"extendedcut", "directorscut", "theatricalcut", "unrated"} {
		if strings.Contains(file, cut) != strings.Contains(name, cut) {
			return false
		}
	}
	return true
}

func downloadAssrtArchive(r *http.Request, detail string) (string, []byte, error) {
	page, err := url.Parse(detail)
	if err != nil || page.Scheme != "https" || page.Host != "assrt.net" || page.User != nil || !assrtResultPath.MatchString(page.Path) {
		return "", nil, errors.New("射手网字幕详情地址无效")
	}
	doc, err := fetchSubtitlePage(r, detail)
	if err != nil {
		return "", nil, err
	}
	links := subtitleHTMLNodes(doc, func(n *html.Node) bool {
		return n.Data == "a" && subtitleAttr(n, "id") == "btn_download"
	})
	if len(links) == 0 {
		return "", nil, errors.New("射手网没有提供字幕压缩包")
	}
	addr, err := page.Parse(subtitleAttr(links[0], "href"))
	prefix := "/download/" + strings.TrimSuffix(path.Base(page.Path), ".xml") + "/"
	if err != nil || !validAssrtArchiveURL(addr, prefix, false) {
		return "", nil, errors.New("射手网字幕下载地址无效")
	}
	ext := strings.ToLower(path.Ext(addr.Path))
	for hop := 0; hop < 3; hop++ {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, addr.String(), nil)
		if err != nil {
			return "", nil, err
		}
		req.Header.Set("Referer", detail)
		resp, err := subtitleHTTP.Do(req)
		if err != nil {
			return "", nil, err
		}
		if resp.StatusCode == http.StatusOK {
			data, readErr := io.ReadAll(io.LimitReader(resp.Body, assrtArchiveLimit+1))
			resp.Body.Close()
			if readErr != nil || len(data) == 0 || len(data) > assrtArchiveLimit {
				return "", nil, errors.New("射手网字幕压缩包读取失败或过大")
			}
			return ext, data, nil
		}
		resp.Body.Close()
		if resp.StatusCode < 300 || resp.StatusCode >= 400 {
			return "", nil, fmt.Errorf("射手网字幕下载返回 HTTP %d", resp.StatusCode)
		}
		next, err := addr.Parse(resp.Header.Get("Location"))
		if err != nil || !validAssrtArchiveURL(next, prefix, true) || next.Path != addr.Path {
			return "", nil, errors.New("射手网字幕下载跳转地址无效")
		}
		// Assrt's file servers advertise HTTP links and also serve them over HTTPS.
		next.Scheme = "https"
		addr = next
	}
	return "", nil, errors.New("射手网字幕下载跳转次数过多")
}

func validAssrtArchiveURL(u *url.URL, prefix string, redirect bool) bool {
	if u.User != nil || u.Fragment != "" || !strings.HasPrefix(u.Path, prefix) {
		return false
	}
	name := strings.TrimPrefix(u.Path, prefix)
	ext := strings.ToLower(path.Ext(name))
	if strings.ContainsAny(name, "/\\\x00") || (ext != ".zip" && ext != ".rar") {
		return false
	}
	if redirect {
		return assrtFileHost.MatchString(u.Host) && (u.Scheme == "http" || u.Scheme == "https")
	}
	return u.Host == "assrt.net" && u.Scheme == "https"
}

func readAssrtArchive(ext, language string, archive []byte) downloadedSubtitle {
	var best downloadedSubtitle
	bestScore := 0
	read := func(name string, size int64, reader io.Reader) {
		ext := strings.ToLower(path.Ext(name))
		if size <= 0 || size > subtitleLimit || (ext != ".srt" && ext != ".ass" && ext != ".ssa") {
			return
		}
		data, err := io.ReadAll(io.LimitReader(reader, size+1))
		if err != nil || int64(len(data)) != size {
			return
		}
		data = assrtUTF8(name, language, data)
		if !validAssrtSubtitle(ext, data) {
			return
		}
		score := 1
		if ext == ".srt" {
			score++
		}
		if assrtChineseHint(name) == "简体" {
			score += 2
		}
		if score > bestScore {
			best, bestScore = downloadedSubtitle{ext: ext, data: data}, score
		}
	}

	switch ext {
	case ".zip":
		z, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil || len(z.File) > assrtEntryLimit {
			return downloadedSubtitle{}
		}
		var total uint64
		for _, f := range z.File {
			if f.UncompressedSize64 > assrtUnpackedLimit-total {
				return downloadedSubtitle{}
			}
			total += f.UncompressedSize64
			if !f.Mode().IsRegular() || !subExt(f.Name) || f.Flags&1 != 0 {
				continue
			}
			if rc, err := f.Open(); err == nil {
				read(f.Name, int64(f.UncompressedSize64), rc)
				rc.Close()
			}
		}
	case ".rar":
		z, err := rardecode.NewReader(bytes.NewReader(archive), rardecode.MaxDictionarySize(32<<20))
		if err != nil {
			return downloadedSubtitle{}
		}
		var total int64
		for n := 0; ; n++ {
			f, err := z.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil || n >= assrtEntryLimit || f.UnKnownSize || f.UnPackedSize < 0 || f.UnPackedSize > assrtUnpackedLimit-total {
				return downloadedSubtitle{}
			}
			total += f.UnPackedSize
			if f.Mode().IsRegular() && !f.Encrypted && f.LinkType == 0 {
				read(f.Name, f.UnPackedSize, z)
			}
		}
	}
	return best
}

func assrtChineseHint(name string) string {
	base := strings.ToLower(path.Base(stem(name)))
	for _, part := range strings.FieldsFunc(base, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		switch part {
		case "简", "简体", "简中", "简英", "chs", "sc", "zhs", "gbk", "gb2312":
			return "简体"
		case "繁", "繁体", "繁體", "繁中", "台", "港", "cht", "tc", "zht", "big5":
			return "繁体"
		}
	}
	return ""
}

func assrtUTF8(name, language string, data []byte) []byte {
	switch {
	case utf8.Valid(data):
		return bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		decoded, _ := textunicode.UTF16(textunicode.LittleEndian, textunicode.ExpectBOM).NewDecoder().Bytes(data)
		return decoded
	}
	hint := assrtChineseHint(name)
	if hint == "" && strings.Contains(language, "简体") != strings.Contains(language, "繁体") {
		hint, _, _ = strings.Cut(language, " · ")
	}
	switch hint {
	case "简体":
		decoded, _ := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
		return decoded
	case "繁体":
		decoded, _ := traditionalchinese.Big5.NewDecoder().Bytes(data)
		return decoded
	}
	return nil
}

func validAssrtSubtitle(ext string, data []byte) bool {
	if !subtitleContentValid(ext, data) || !utf8.Valid(data) {
		return false
	}
	timing := srtTiming
	if ext != ".srt" {
		timing = assTiming
	}
	timed, chinese := 0, 0
	for line := range bytes.Lines(data) {
		if timing.Match(line) {
			timed++
		}
		if bytes.ContainsFunc(line, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			chinese++
		}
		if timed >= 8 && chinese >= 8 {
			return true
		}
	}
	return false
}
