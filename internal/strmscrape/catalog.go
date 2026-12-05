package strmscrape

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

func catalogFolderName() string {
	return strings.TrimSpace(os.Getenv("LITEPAN_CATALOG_FOLDER"))
}

var (
	catalogCodeRE    = regexp.MustCompile(`^[A-Z]{2,6}-[0-9]{2,5}$`)
	catalogExtraRE   = regexp.MustCompile(`(?i)(?:[-_. ](?:ep|sp|sample|trailer|preview|bonus))(?:$|[-_. ])`)
	catalogTagRE     = regexp.MustCompile(`<[^>]*>`)
	catalogActorRE   = regexp.MustCompile(`href="/?[^"]*?/idols/([a-z0-9-]+)/"[^>]*>([^<]+)</a>`)
	catalogContentRE = regexp.MustCompile(`^[a-z0-9]+$`)
	catalogHTTP      = &http.Client{Timeout: 15 * time.Second}
)

type catalogMetadata struct {
	XMLName       xml.Name   `xml:"movie"`
	Title         string     `xml:"title"`
	OriginalTitle string     `xml:"originaltitle,omitempty"`
	Plot          string     `xml:"plot"`
	Sort          string     `xml:"sorttitle"`
	Studio        string     `xml:"studio,omitempty"`
	Date          string     `xml:"premiered,omitempty"`
	Code          catalogID  `xml:"uniqueid"`
	Actors        []nfoActor `xml:"actor,omitempty"`
}

type catalogID struct {
	Type    string `xml:"type,attr"`
	Default bool   `xml:"default,attr"`
	Value   string `xml:",chardata"`
}

func catalogWork(g workGroup) (code, primary string, scoped bool) {
	folder := catalogFolderName()
	if folder == "" {
		return "", "", false
	}
	parts := strings.Split(filepath.ToSlash(g.relKey), "/")
	if len(parts) < 2 || parts[0] != folder {
		return "", "", false
	}
	code = strings.ToUpper(parts[1])
	if !catalogCodeRE.MatchString(code) {
		return "", "", true
	}
	match := regexp.MustCompile(`(?i)(?:^|[^a-z0-9])` + code + `(?:$|[^a-z0-9])`)
	for _, entry := range g.entries {
		stem := strings.TrimSuffix(filepath.Base(entry.absPath), filepath.Ext(entry.absPath))
		if !match.MatchString(stem) || catalogExtraRE.MatchString(stem) {
			continue
		}
		if primary != "" {
			return code, "", true
		}
		primary = strings.TrimSuffix(entry.absPath, filepath.Ext(entry.absPath))
	}
	return code, primary, true
}

func catalogRead(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := catalogHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("编号刮削源返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("编号刮削源响应过大")
	}
	return data, err
}

func catalogField(page, label string) string {
	re := regexp.MustCompile(`(?s)<b>` + regexp.QuoteMeta(label) + `:\s*</b>(.*?)</p>`)
	if match := re.FindStringSubmatch(page); match != nil {
		return strings.TrimSpace(html.UnescapeString(catalogTagRE.ReplaceAllString(match[1], "")))
	}
	return ""
}

// setCatalogTitle keeps the verified source title and uses a Chinese translation when available.
func setCatalogTitle(ctx context.Context, meta *catalogMetadata, source string) {
	source = strings.Join(strings.Fields(source), " ")
	if source == "" {
		return
	}
	meta.OriginalTitle = source
	if translated := translateCatalogTitle(ctx, source); translated != "" {
		meta.Title = meta.Code.Value + "｜" + translated
	}
}

func translateCatalogTitle(ctx context.Context, source string) string {
	query := url.Values{"client": {"dict-chrome-ex"}, "sl": {"auto"}, "tl": {"zh-CN"}, "dt": {"t"}, "q": {source}}
	data, err := catalogRead(ctx, "https://translate.googleapis.com/translate_a/single?"+query.Encode(), 256<<10)
	if err != nil {
		return ""
	}
	var response []json.RawMessage
	var segments [][]json.RawMessage
	if json.Unmarshal(data, &response) != nil || len(response) == 0 || json.Unmarshal(response[0], &segments) != nil {
		return ""
	}
	var text strings.Builder
	for _, segment := range segments {
		var part string
		if len(segment) > 0 && json.Unmarshal(segment[0], &part) == nil {
			text.WriteString(part)
		}
	}
	title := strings.Join(strings.Fields(text.String()), " ")
	if strings.ContainsFunc(title, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return title
	}
	return ""
}

func catalogLookup(ctx context.Context, code string) (catalogMetadata, string, error) {
	meta := catalogMetadata{Sort: code, Code: catalogID{Type: "catalog", Default: true, Value: code}}
	data, err := catalogRead(ctx, "https://www.javdatabase.com/movies/"+strings.ToLower(code)+"/", 4<<20)
	if err != nil {
		return meta, "", err
	}
	page := string(data)
	if !strings.EqualFold(catalogField(page, "DVD ID"), code) {
		return meta, "", fmt.Errorf("JAV Database 未返回与 %s 一致的编号", code)
	}
	block := strings.SplitN(page, "Idol(s)/Actress(es):", 2)
	var names []string
	if len(block) == 2 {
		seen := map[string]bool{}
		for _, m := range catalogActorRE.FindAllStringSubmatch(strings.SplitN(block[1], "</p>", 2)[0], -1) {
			if seen[m[1]] {
				continue
			}
			seen[m[1]] = true
			name := strings.TrimSpace(html.UnescapeString(m[2]))
			meta.Actors = append(meta.Actors, nfoActor{Name: name, Order: len(names), Thumb: "https://www.javdatabase.com/idolimages/full/" + m[1] + ".webp"})
			names = append(names, name)
		}
	}
	meta.Title = code
	parts := []string{"编号 " + code}
	if len(names) != 0 {
		meta.Title += " " + strings.Join(names, "、")
		parts = append(parts, "出演："+strings.Join(names, "、"))
	}
	meta.Studio, meta.Date = catalogField(page, "Studio"), catalogField(page, "Release Date")
	for _, item := range [][2]string{{"片商", meta.Studio}, {"发行日期", meta.Date}, {"导演", catalogField(page, "Director")}, {"发行版时长", strings.Replace(catalogField(page, "Runtime"), " min.", " 分钟", 1)}} {
		if item[1] != "" {
			parts = append(parts, item[0]+"："+item[1])
		}
	}
	meta.Plot = strings.Join(parts, "。") + "。"
	setCatalogTitle(ctx, &meta, catalogField(page, "Title"))
	if contentID := catalogField(page, "Content ID"); catalogContentRE.MatchString(contentID) {
		return meta, "https://pics.dmm.co.jp/digital/video/" + contentID + "/" + contentID + "pl.jpg", nil
	}
	return meta, "", nil
}

func writeCatalog(ctx context.Context, code, primary string, overwrite bool) error {
	nfo, poster := primary+".nfo", primary+"-poster.jpg"
	existing, err := os.ReadFile(nfo)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var old catalogMetadata
	valid := xml.Unmarshal(existing, &old) == nil && old.Title != ""
	if valid && !overwrite && fileExists(poster) {
		return nil
	}
	meta, cover, err := catalogLookup(ctx, code)
	if err != nil {
		return err
	}
	var image []byte
	if !fileExists(poster) || overwrite {
		if cover == "" {
			return fmt.Errorf("%s 未找到封面", code)
		}
		image, err = catalogRead(ctx, cover, 8<<20)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(string(image[:min(len(image), 3)]), "\xff\xd8\xff") {
			return fmt.Errorf("%s 封面格式无效", code)
		}
	}
	if !valid || overwrite {
		if valid && old.Code.Type == "catalog" && strings.EqualFold(old.Code.Value, code) {
			if len(old.Actors) == 1 && len(meta.Actors) == 1 && old.Actors[0].Name != "" {
				meta.Actors[0].Name = old.Actors[0].Name
			}
			if len(old.Actors) > 0 && len(meta.Actors) == 0 {
				meta.Actors = old.Actors
			}
			if meta.OriginalTitle == "" || !strings.HasPrefix(meta.Title, code+"｜") {
				meta.Title = old.Title
				if meta.OriginalTitle == "" {
					meta.OriginalTitle = old.OriginalTitle
				}
			}
			if strings.Contains(old.Plot, "出演：") && !strings.Contains(meta.Plot, "出演：") {
				meta.Plot = old.Plot
			} else if len(old.Actors) == 1 && len(meta.Actors) == 1 {
				_, tail, ok := strings.Cut(meta.Plot, "出演：")
				if _, rest, end := strings.Cut(tail, "。"); ok && end {
					meta.Plot = "编号 " + code + "。出演：" + meta.Actors[0].Name + "。" + rest
				}
			}
		}
		if err := writeXML(nfo, meta); err != nil {
			return err
		}
	}
	if image != nil {
		return writeImageFile(poster, image)
	}

	return nil
}

// CatalogTitles reads the indexed work titles from the configured STRM output.
func (s *Service) CatalogTitles(ctx context.Context, taskID int64) (map[string][2]string, error) {
	folder := catalogFolderName()
	if folder == "" {
		return map[string][2]string{}, nil
	}
	_, root, err := s.resolveTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	titles := make(map[string][2]string)
	dir := filepath.Join(root, folder)
	entries, err := scanStrmFiles(dir)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].relPath = relUnder(root, entries[i].absPath)
	}
	for _, work := range groupWorks(root, entries) {
		code, stem, _ := catalogWork(work)
		if stem == "" {
			continue
		}
		data, err := os.ReadFile(stem + ".nfo")
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var meta catalogMetadata
		if xml.Unmarshal(data, &meta) != nil || meta.Code.Type != "catalog" || !strings.EqualFold(meta.Code.Value, code) {
			continue
		}
		if strings.HasPrefix(meta.Title, code+"｜") && strings.TrimSpace(meta.OriginalTitle) != "" {
			titles[filepath.ToSlash(relUnder(dir, stem+".strm"))] = [2]string{meta.Title, meta.OriginalTitle}
		}
	}
	return titles, nil
}
