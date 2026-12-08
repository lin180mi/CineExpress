package api

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"image"
	"image/jpeg"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"litepan/internal/domain"
)

const subtitleLimit = 5 << 20

var episodeTag = regexp.MustCompile("(?i)S([0-9]{1,3})[ ._-]*E([0-9]{1,4})")
var seasonDir = regexp.MustCompile("(?i)^(season[ _.-]*|s)[0-9]+$|^第.+季$")
var titleSuffix = regexp.MustCompile("(?i)[ ._-]*(?:[(（]?(?:19|20)[0-9]{2}[)）]?|S[0-9]+E[0-9]+|\\{tmdb-|\\[tmdb-).*")
var imdbID = regexp.MustCompile("^tt[0-9]+$")
var subtitleHTTP = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}

type subtitleMedia struct {
	File, Group, Season, Poster string
	Subtitles                   []string
}

func stem(s string) string { return strings.TrimSuffix(s, path.Ext(s)) }
func subExt(s string) bool {
	switch strings.ToLower(path.Ext(s)) {
	case ".ass", ".ssa", ".vtt", ".srt":
		return true
	}
	return false
}
func paired(file, name string) bool {
	return subExt(name) && strings.HasPrefix(strings.ToLower(name), strings.ToLower(stem(path.Base(file)))+".")
}
func failSub(w http.ResponseWriter, msg string) {
	writeErr(w, domain.Errorf(domain.CodeValidation, "%s", msg))
}
func (h *Handler) subtitleLibrary(w http.ResponseWriter, r *http.Request) {
	root, err := os.OpenRoot(h.strmDir)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer root.Close()
	rows := []subtitleMedia{}
	err = fs.WalkDir(root.FS(), ".", func(dir string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() {
			return nil
		}
		entries, e := fs.ReadDir(root.FS(), dir)
		if e != nil {
			return e
		}
		for _, f := range entries {
			if !f.Type().IsRegular() || !strings.EqualFold(path.Ext(f.Name()), ".strm") {
				continue
			}
			file := path.Join(dir, f.Name())
			group := dir
			season := ""
			if seasonDir.MatchString(path.Base(dir)) {
				season = path.Base(dir)
				group = path.Dir(dir)
			} else if ep := episodeTag.FindStringSubmatch(f.Name()); ep != nil {
				season = "Season " + ep[1]
			} else {
				group = file
			}
			row := subtitleMedia{File: file, Group: group, Season: season, Subtitles: []string{}}
			for _, p := range []string{path.Join(dir, stem(f.Name())+"-poster.jpg"), path.Join(group, "poster.jpg"), path.Join(dir, "poster.jpg")} {
				if st, e := root.Stat(p); e == nil && st.Mode().IsRegular() {
					row.Poster = p
					break
				}
			}
			for _, s := range entries {
				if s.Type().IsRegular() && paired(file, s.Name()) {
					row.Subtitles = append(row.Subtitles, s.Name())
				}
			}
			rows = append(rows, row)
		}
		return nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, rows)
}
func (h *Handler) subtitlePoster(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("file")
	if !fs.ValidPath(name) || !strings.HasSuffix(name, "poster.jpg") {
		http.NotFound(w, r)
		return
	}
	root, e := os.OpenRoot(h.strmDir)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	f, e := root.Open(name)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Last-Modified", st.ModTime().UTC().Format(http.TimeFormat))
	if since, err := http.ParseTime(r.Header.Get("If-Modified-Since")); err == nil && !st.ModTime().Truncate(time.Second).After(since) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	cfg, err := jpeg.DecodeConfig(f)
	if _, errSeek := f.Seek(0, 0); errSeek != nil {
		return
	}
	if err == nil && cfg.Width > 320 && int64(cfg.Width)*int64(cfg.Height) <= 16000000 && cfg.Height <= cfg.Width*4 {
		src, err := jpeg.Decode(f)
		if err == nil {
			height := max(1, 320*cfg.Height/cfg.Width)
			thumb := image.NewRGBA(image.Rect(0, 0, 320, height))
			for y := 0; y < height; y++ {
				for x := 0; x < 320; x++ {
					thumb.Set(x, y, src.At(x*cfg.Width/320, y*cfg.Height/height))
				}
			}
			_ = jpeg.Encode(w, thumb, &jpeg.Options{Quality: 82})
			return
		}
		_, _ = f.Seek(0, 0)
	}
	io.Copy(w, f)
}
func (h *Handler) subtitleTarget(w http.ResponseWriter, r *http.Request) (*os.Root, string) {
	file := r.URL.Query().Get("file")
	if fs.ValidPath(file) && strings.EqualFold(path.Ext(file), ".strm") {
		root, e := os.OpenRoot(h.strmDir)
		if e == nil {
			st, e := root.Stat(file)
			if e == nil && st.Mode().IsRegular() {
				return root, file
			}
			root.Close()
		}
	}
	failSub(w, "影视文件已不存在")
	return nil, ""
}
func (h *Handler) deleteSubtitle(w http.ResponseWriter, r *http.Request) {
	root, file := h.subtitleTarget(w, r)
	if root == nil {
		return
	}
	defer root.Close()
	n := r.URL.Query().Get("name")
	if path.Base(n) != n || !paired(file, n) {
		failSub(w, "字幕与影片不匹配")
		return
	}
	if e := root.Remove(path.Join(path.Dir(file), n)); e != nil {
		writeErr(w, e)
		return
	}
	writeOK(w, true)
}
func (h *Handler) saveSubtitle(w http.ResponseWriter, r *http.Request) {
	root, file := h.subtitleTarget(w, r)
	if root == nil {
		return
	}
	defer root.Close()
	r.Body = http.MaxBytesReader(w, r.Body, subtitleLimit+65536)
	f, hdr, e := r.FormFile("subtitle")
	if e != nil {
		failSub(w, "请选择 5 MiB 以内的字幕")
		return
	}
	defer f.Close()
	if !subExt(hdr.Filename) {
		failSub(w, "支持 SRT、ASS、SSA、VTT")
		return
	}
	b, e := io.ReadAll(io.LimitReader(f, subtitleLimit+1))
	if e != nil || len(b) == 0 || len(b) > subtitleLimit {
		failSub(w, "字幕为空或过大")
		return
	}
	lang := r.FormValue("lang")
	switch lang {
	case "zh", "en", "und":
	default:
		failSub(w, "无效语言")
		return
	}
	target := stem(file) + "." + lang + strings.ToLower(path.Ext(hdr.Filename))
	out, e := root.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(e, fs.ErrExist) {
		failSub(w, "该语言和格式的字幕已存在")
		return
	}
	if e != nil {
		writeErr(w, e)
		return
	}
	_, e = out.Write(b)
	ce := out.Close()
	if e != nil || ce != nil {
		root.Remove(target)
		failSub(w, "写入字幕失败")
		return
	}
	writeOK(w, true)
}
func isAllowedSubtitleURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return strings.HasSuffix(host, ".strem.io") && len(host) > len(".strem.io")
}

func subtitleContentValid(ext string, data []byte) bool {
	if len(data) == 0 || len(data) > subtitleLimit || bytes.Contains(data, []byte{0}) {
		return false
	}
	switch strings.ToLower(ext) {
	case ".ass", ".ssa":
		return bytes.Contains(data, []byte("[Script Info]")) || bytes.Contains(data, []byte("Dialogue:"))
	default:
		return bytes.Contains(data, []byte("-->"))
	}
}

func writeSubtitleUnique(root *os.Root, file, lang, ext string, data []byte) (string, error) {
	return writeSubtitle(root, file, lang, ext, data, 99)
}

func writeSubtitle(root *os.Root, file, lang, ext string, data []byte, maxCopies int) (string, error) {
	tmpPath := path.Join(path.Dir(file), ".subtitle-"+uuid.NewString())
	tmp, err := root.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	defer root.Remove(tmpPath)
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil || closeErr != nil {
		return "", errors.New("字幕写入失败")
	}
	baseStem := stem(file)
	for i := 1; i <= maxCopies; i++ {
		target := baseStem + "." + lang + ext
		if i > 1 {
			target = baseStem + "." + strconv.Itoa(i) + "." + lang + ext
		}
		err = root.Link(tmpPath, target)
		if err == nil {
			return path.Base(target), nil
		}
		if maxCopies == 1 || !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", errors.New("同名同语言字幕数量已达上限")
}

func (h *Handler) importSubtitle(w http.ResponseWriter, r *http.Request) {
	root, file := h.subtitleTarget(w, r)
	if root == nil {
		return
	}
	defer root.Close()
	var body struct {
		URL  string `json:"url"`
		Name string `json:"name"`
		Lang string `json:"lang"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&body); err != nil {
		failSub(w, "请求参数无效")
		return
	}
	rawURL := strings.TrimSpace(body.URL)
	if !isAllowedSubtitleURL(rawURL) {
		failSub(w, "不支持的字幕来源地址")
		return
	}
	lang := strings.TrimSpace(body.Lang)
	if lang == "" {
		lang = "zh"
	}
	switch lang {
	case "zh", "en", "und":
	default:
		failSub(w, "无效语言")
		return
	}
	ext := ".srt"
	if subExt(body.Name) {
		ext = strings.ToLower(path.Ext(body.Name))
	} else if u, err := url.Parse(rawURL); err == nil && subExt(u.Path) {
		ext = strings.ToLower(path.Ext(u.Path))
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", rawURL, nil)
	if err != nil {
		failSub(w, "无效字幕链接")
		return
	}
	res, err := subtitleHTTP.Do(req)
	if err != nil {
		failSub(w, "字幕下载失败："+err.Error())
		return
	}
	data, readErr := io.ReadAll(io.LimitReader(res.Body, subtitleLimit+1))
	res.Body.Close()
	if res.StatusCode != http.StatusOK || readErr != nil {
		failSub(w, fmt.Sprintf("字幕源下载失败（HTTP %d）", res.StatusCode))
		return
	}
	if !subtitleContentValid(ext, data) {
		failSub(w, "字幕内容无效或超出 5 MiB 限制")
		return
	}
	savedName, err := writeSubtitleUnique(root, file, lang, ext, data)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, map[string]string{"name": savedName})
}

func subJSON(r *http.Request, u string, out any) error {
	req, e := http.NewRequestWithContext(r.Context(), "GET", u, nil)
	if e != nil {
		return e
	}
	res, e := subtitleHTTP.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("字幕检索服务返回 %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

type subResult struct {
	Title, Name, URL, Source, Language string
	PageOnly                           bool
}

type subtitleCatalog struct {
	Metas []struct{ ID, Name, ReleaseInfo string }
}

func loadSubtitleCatalog(r *http.Request, typ, title string, cache map[string]subtitleCatalog) (subtitleCatalog, error) {
	key := typ + "/" + title
	if catalog, ok := cache[key]; ok {
		return catalog, nil
	}
	var catalog subtitleCatalog
	err := subJSON(r, "https://v3-cinemeta.strem.io/catalog/"+typ+"/top/search="+url.PathEscape(title)+".json", &catalog)
	if err == nil && cache != nil {
		cache[key] = catalog
	}
	return catalog, err
}

func lookupSubs(r *http.Request, title, file string, exactYear string, cache map[string]subtitleCatalog) ([]subResult, error) {
	return lookupOpenSubtitles(r, title, file, exactYear, true, cache)
}

func lookupOpenSubtitles(r *http.Request, title, file, exactYear string, strictTitle bool, cache map[string]subtitleCatalog) ([]subResult, error) {
	typ := "movie"
	suffix := ""
	if m := episodeTag.FindStringSubmatch(file); m != nil {
		typ = "series"
		season, _ := strconv.Atoi(m[1])
		episode, _ := strconv.Atoi(m[2])
		suffix = fmt.Sprintf(":%d:%d", season, episode)
	}
	catalog, err := loadSubtitleCatalog(r, typ, title, cache)
	if err != nil {
		return nil, err
	}
	results := []subResult{}
	for i, m := range catalog.Metas {
		if i >= 3 {
			break
		}
		if exactYear != "" && (!strings.HasPrefix(m.ReleaseInfo, exactYear) || (strictTitle && !strings.EqualFold(strings.TrimSpace(m.Name), strings.TrimSpace(title)))) {
			continue
		}
		if !imdbID.MatchString(m.ID) {
			continue
		}
		var resp struct {
			Subtitles []struct{ Lang, URL, SubtitleFileName string }
		}
		if e := subJSON(r, "https://opensubtitles-v3.strem.io/subtitles/"+typ+"/"+m.ID+suffix+".json", &resp); e != nil {
			return nil, e
		}
		for _, s := range resp.Subtitles {
			language := openSubtitleLanguage(s.Lang)
			if language == "" {
				continue
			}
			if isAllowedSubtitleURL(s.URL) {
				results = append(results, subResult{
					Title: m.Name + " " + m.ReleaseInfo, Name: s.SubtitleFileName, URL: s.URL,
					Source: "OpenSubtitles", Language: language,
				})
			}
		}
	}
	return results, nil
}
func (h *Handler) searchSubtitles(w http.ResponseWriter, r *http.Request) {
	root, file := h.subtitleTarget(w, r)
	if root == nil {
		return
	}
	defer root.Close()
	title := strings.TrimSpace(titleSuffix.ReplaceAllString(stem(path.Base(file)), ""))
	if title == "" {
		dir := path.Dir(file)
		if seasonDir.MatchString(path.Base(dir)) {
			dir = path.Dir(dir)
		}
		title = path.Base(dir)
	}
	media := subtitleSourceMedia(root, file, title)
	rows, notes := lookupSubtitleSources(r, media, file)
	ai := false
	if len(rows) == 0 && h.aiOrganize != nil {
		ai = true
		alias, err := h.aiOrganize.SubtitleAlias(r.Context(), title)
		if err != nil {
			notes = append(notes, "AI 片名重查未完成")
		} else if alias != "" && !strings.EqualFold(alias, title) {
			media.Title = alias
			media.English = ""
			rows, notes = lookupSubtitleSources(r, media, file)
			title = alias
		} else {
			notes = append(notes, "AI 未找到其他片名")
		}
	}
	writeOK(w, map[string]any{"items": rows, "ai": ai, "title": title, "note": strings.Join(notes, "；")})
}

func (h *Handler) autoSubtitle(w http.ResponseWriter, r *http.Request) {
	root, file := h.subtitleTarget(w, r)
	if root == nil {
		return
	}
	defer root.Close()
	msg, err := h.resolveSubtitle(r, root, file, map[string]string{}, nil)
	if err != nil {
		failSub(w, err.Error())
		return
	}
	writeOK(w, msg)
}
func (h *Handler) resolveSubtitle(r *http.Request, root *os.Root, file string, aliases map[string]string, catalog map[string]subtitleCatalog) (string, error) {
	dir := path.Dir(file)
	nfo := stem(file) + ".nfo"
	if episodeTag.MatchString(path.Base(file)) {
		if seasonDir.MatchString(path.Base(dir)) {
			dir = path.Dir(dir)
		}
		nfo = path.Join(dir, "tvshow.nfo")
	}
	var meta struct {
		Title    string `xml:"title"`
		Original string `xml:"originaltitle"`
		Year     string `xml:"year"`
	}
	f, err := root.Open(nfo)
	if err == nil {
		err = xml.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&meta)
		f.Close()
	}
	if err != nil || len(meta.Year) != 4 || meta.Title == "" {
		return "", errors.New("缺少可核对的片名或年份，请手动查找")
	}
	release := titleSuffix.ReplaceAllString(stem(path.Base(file)), "")
	_, english, _ := strings.Cut(release, " - ")
	english = strings.TrimSpace(english)
	if english == "" {
		english = strings.TrimSpace(meta.Original)
	}
	seen := map[string]bool{}
	var sourceErr error
	findOpenSubtitles := func(name string) (downloadedSubtitle, error) {
		if name == "" || seen[strings.ToLower(name)] {
			return downloadedSubtitle{}, nil
		}
		seen[strings.ToLower(name)] = true
		return downloadOpenSubtitle(r, name, file, meta.Year, catalog)
	}
	for _, name := range []string{meta.Title, english} {
		sub, err := findOpenSubtitles(name)
		if err != nil {
			sourceErr = err
		}
		if sub.data != nil {
			return saveAutomaticSubtitle(root, file, sub, "OpenSubtitles")
		}
	}

	query := subtitleSourceMedia(root, file, meta.Title)
	if query.English == "" {
		query.English = english
	}
	fallbackContext, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	sub, assrtErr := findAssrtSubtitle(r.WithContext(fallbackContext), query, file)
	cancel()
	if sub.data != nil {
		return saveAutomaticSubtitle(root, file, sub, "射手网（伪）")
	}

	if h.aiOrganize != nil && r.Context().Err() == nil {
		key := meta.Title + " (" + meta.Year + ")"
		alias, known := aliases[key]
		if !known {
			alias, err = h.aiOrganize.SubtitleAlias(r.Context(), key)
			if err == nil && aliases != nil {
				aliases[key] = alias
			}
		}
		if err == nil {
			sub, err = findOpenSubtitles(alias)
			if err != nil {
				sourceErr = err
			}
			if sub.data != nil {
				return saveAutomaticSubtitle(root, file, sub, "OpenSubtitles")
			}
		}
	}
	if err := r.Context().Err(); err != nil {
		return "", err
	}
	if sourceErr != nil || assrtErr != nil {
		return "", errors.New("未能获取匹配中文字幕，部分字幕源请求失败")
	}
	return "未找到可自动保存的匹配中文字幕", nil
}

func downloadOpenSubtitle(r *http.Request, title, file, year string, catalog map[string]subtitleCatalog) (downloadedSubtitle, error) {
	hits, err := lookupSubs(r, title, file, year, catalog)
	if err != nil {
		return downloadedSubtitle{}, err
	}
	var downloadErr error
	for _, hit := range hits {
		if !strings.EqualFold(path.Ext(hit.Name), ".srt") {
			continue
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, hit.URL, nil)
		if err != nil {
			continue
		}
		resp, err := subtitleHTTP.Do(req)
		if err != nil {
			downloadErr = err
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, subtitleLimit+1))
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK && err == nil && subtitleContentValid(".srt", data) {
			return downloadedSubtitle{ext: ".srt", data: data}, nil
		}
		downloadErr = errors.New("OpenSubtitles 字幕下载失败")
	}
	return downloadedSubtitle{}, downloadErr
}

func saveAutomaticSubtitle(root *os.Root, file string, sub downloadedSubtitle, source string) (string, error) {
	_, err := writeSubtitle(root, file, "zh", sub.ext, sub.data, 1)
	if errors.Is(err, fs.ErrExist) {
		return "已有中文字幕", nil
	}
	if err != nil {
		return "", err
	}
	return "已保存中文字幕（" + source + "）", nil
}
