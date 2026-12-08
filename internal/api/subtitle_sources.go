package api

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/net/html"
)

var (
	subHDResultPath = regexp.MustCompile(`^/a/[a-zA-Z0-9]+$`)
	assrtResultPath = regexp.MustCompile(`^/xml/sub/[0-9]+/[0-9]+\.xml$`)
	subtitleYear    = regexp.MustCompile(`\b(?:19|20)[0-9]{2}\b`)
)

type subtitleMediaQuery struct {
	Title, English, Year, IMDb string
	Season, Episode            int
	IsEpisode                  bool
}

func subtitleSourceMedia(root *os.Root, file, title string) subtitleMediaQuery {
	query := subtitleMediaQuery{Title: title, Year: subtitleYear.FindString(path.Base(file))}
	if left, right, ok := strings.Cut(title, " - "); ok {
		query.Title, query.English = strings.TrimSpace(left), strings.TrimSpace(right)
	}
	nfo := stem(file) + ".nfo"
	if ep := episodeTag.FindStringSubmatch(path.Base(file)); ep != nil {
		query.IsEpisode = true
		query.Season, _ = strconv.Atoi(ep[1])
		query.Episode, _ = strconv.Atoi(ep[2])
		dir := path.Dir(file)
		if seasonDir.MatchString(path.Base(dir)) {
			dir = path.Dir(dir)
		}
		nfo = path.Join(dir, "tvshow.nfo")
	}
	f, err := root.Open(nfo)
	if err != nil {
		return query
	}
	defer f.Close()
	var meta struct {
		Title    string `xml:"title"`
		Original string `xml:"originaltitle"`
		Year     string `xml:"year"`
		IMDb     string `xml:"imdbid"`
		IDs      []struct {
			Type  string `xml:"type,attr"`
			Value string `xml:",chardata"`
		} `xml:"uniqueid"`
	}
	if xml.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&meta) != nil {
		return query
	}
	if strings.TrimSpace(meta.Title) != "" {
		query.Title = strings.TrimSpace(meta.Title)
	}
	if strings.TrimSpace(meta.Original) != "" {
		query.English = strings.TrimSpace(meta.Original)
	}
	if year := strings.TrimSpace(meta.Year); subtitleYear.MatchString(year) && len(year) == 4 {
		query.Year = year
	}
	if imdbID.MatchString(strings.TrimSpace(meta.IMDb)) {
		query.IMDb = strings.TrimSpace(meta.IMDb)
	}
	for _, id := range meta.IDs {
		if strings.EqualFold(id.Type, "imdb") && imdbID.MatchString(strings.TrimSpace(id.Value)) {
			query.IMDb = strings.TrimSpace(id.Value)
			break
		}
	}
	return query
}

func (q subtitleMediaQuery) lookupTitle() string {
	if q.English != "" {
		return q.English
	}
	return q.Title
}

func normalizeSubtitleTitle(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func (q subtitleMediaQuery) matchesTitle(name string, exact bool) bool {
	label := normalizeSubtitleTitle(name)
	for _, candidate := range []string{q.Title, q.English} {
		normalized := normalizeSubtitleTitle(candidate)
		if normalized != "" && (label == normalized || !exact && strings.Contains(label, normalized)) {
			return true
		}
	}
	return false
}

func (q subtitleMediaQuery) matchesRelease(title, name string) bool {
	if !q.matchesTitle(title+" "+name, false) {
		return false
	}
	if !q.IsEpisode {
		year := subtitleYear.FindString(name)
		return year == "" || q.Year == "" || year == q.Year
	}
	for _, match := range episodeTag.FindAllStringSubmatch(title+" "+name, -1) {
		season, _ := strconv.Atoi(match[1])
		episode, _ := strconv.Atoi(match[2])
		if season == q.Season && episode == q.Episode {
			return true
		}
	}
	return false
}

func openSubtitleLanguage(lang string) string {
	switch strings.ToLower(lang) {
	case "zhs", "zhcn", "zh-cn", "zh-hans":
		return "简体"
	case "zht", "zhtw", "zh-tw", "zh-hant":
		return "繁体"
	case "zhe":
		return "中英双语"
	case "chi", "zho", "zh", "cmn":
		return "中文"
	default:
		return ""
	}
}

func lookupSubtitleSources(r *http.Request, q subtitleMediaQuery, file string) ([]subResult, []string) {
	sources := []struct {
		label string
		find  func(*http.Request) ([]subResult, error)
	}{
		{"OpenSubtitles", func(r *http.Request) ([]subResult, error) {
			return lookupOpenSubtitles(r, q.lookupTitle(), file, q.Year, false, nil)
		}},
		{"SubHD", func(r *http.Request) ([]subResult, error) { return lookupSubHD(r, q) }},
		{"射手网（伪）", func(r *http.Request) ([]subResult, error) { return lookupAssrt(r, q) }},
	}
	type response struct {
		rows []subResult
		err  error
	}
	results := make([]response, len(sources))
	var group sync.WaitGroup
	for i, source := range sources {
		group.Go(func() {
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			results[i].rows, results[i].err = source.find(r.WithContext(ctx))
		})
	}
	group.Wait()

	rows := []subResult{}
	var notes []string
	seen := map[string]bool{}
	for i, result := range results {
		if result.err != nil {
			notes = append(notes, sources[i].label+" 暂时不可用")
		}
		for _, row := range result.rows {
			if !seen[row.URL] {
				rows = append(rows, row)
				seen[row.URL] = true
			}
		}
	}
	codecs := [][]string{{"2160p", "4k"}, {"1080p"}, {"720p"}, {"hevc", "h265", "x265"}, {"h264", "avc", "x264"}, {"dtshd"}, {"remux"}, {"hdr"}, {"bluray"}, {"webdl", "webrip"}}
	parts := normalizeSubtitleTitle(path.Base(file))
	score := func(result subResult) int {
		release := normalizeSubtitleTitle(result.Name)
		matches := 0
		for _, hints := range codecs {
			if containsSubtitleHint(parts, hints) && containsSubtitleHint(release, hints) {
				matches++
			}
		}
		return matches
	}
	sort.SliceStable(rows, func(i, j int) bool { return score(rows[i]) > score(rows[j]) })
	return rows, notes
}

func containsSubtitleHint(value string, hints []string) bool {
	for _, hint := range hints {
		if strings.Contains(value, hint) {
			return true
		}
	}
	return false
}

func lookupSubHD(r *http.Request, q subtitleMediaQuery) ([]subResult, error) {
	key := q.lookupTitle()
	if !q.IsEpisode {
		if q.IMDb == "" {
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			catalog, err := loadSubtitleCatalog(r.WithContext(ctx), "movie", key, nil)
			cancel()
			if err == nil {
				for _, item := range catalog.Metas {
					if imdbID.MatchString(item.ID) && (q.Year == "" || strings.HasPrefix(item.ReleaseInfo, q.Year)) && q.matchesTitle(item.Name, true) {
						q.IMDb = item.ID
						break
					}
				}
			}
		}
		if q.IMDb != "" {
			key = q.IMDb
		}
	}
	page, err := fetchSubtitlePage(r, "https://subhd.tv/search/"+url.PathEscape(key))
	if err != nil {
		return nil, err
	}
	return parseSubHD(page, q, key == q.IMDb), nil
}

func lookupAssrt(r *http.Request, q subtitleMediaQuery) ([]subResult, error) {
	key := q.lookupTitle()
	if q.IsEpisode {
		key += fmt.Sprintf(" S%02dE%02d", q.Season, q.Episode)
	} else if q.Year != "" {
		key += " " + q.Year
	}
	values := url.Values{"searchword": {key}}
	page, err := fetchSubtitlePage(r, "https://assrt.net/sub/?"+values.Encode())
	if err != nil {
		return nil, err
	}
	return parseAssrt(page, q), nil
}

func fetchSubtitlePage(r *http.Request, address string) (*html.Node, error) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/html")
	resp, err := subtitleHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("字幕搜索服务返回 HTTP %d", resp.StatusCode)
	}
	doc, err := html.Parse(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, errors.New("字幕搜索页面为空")
	}
	return doc, nil
}

func parseSubHD(doc *html.Node, query subtitleMediaQuery, exactID bool) []subResult {
	var results []subResult
	for _, card := range subtitleHTMLNodes(doc, func(n *html.Node) bool { return subtitleHasClass(n, "position-relative") }) {
		labels := subtitleHTMLNodes(card, func(n *html.Node) bool { return subtitleHasClass(n, "text-truncate") })
		if len(labels) == 0 {
			continue
		}
		var simple, traditional, bilingual bool
		for _, badge := range subtitleHTMLNodes(labels[0], func(n *html.Node) bool { return n.Data == "span" }) {
			switch subtitleNodeText(badge) {
			case "简体", "简中":
				simple = true
			case "繁体", "繁中":
				traditional = true
			case "双语":
				bilingual = true
			}
		}
		if !simple && !traditional {
			continue
		}
		links := subtitleHTMLNodes(card, func(n *html.Node) bool { return n.Data == "a" && subHDResultPath.MatchString(subtitleAttr(n, "href")) })
		if len(links) < 2 {
			continue
		}
		href := subtitleAttr(links[0], "href")
		title, name := subtitleNodeText(links[0]), subtitleNodeText(links[1])
		if subtitleAttr(links[1], "href") != href || name == "" || (!exactID && !query.matchesRelease(title, name)) {
			continue
		}
		results = append(results, subResult{Title: title, Name: name, URL: "https://subhd.tv" + href,
			Source: "SubHD", Language: subtitleLanguageLabel(simple, traditional, bilingual), PageOnly: true})
	}
	return results
}

func parseAssrt(doc *html.Node, query subtitleMediaQuery) []subResult {
	var results []subResult
	for _, card := range subtitleHTMLNodes(doc, func(n *html.Node) bool { return subtitleHasClass(n, "subitem") }) {
		links := subtitleHTMLNodes(card, func(n *html.Node) bool { return n.Data == "a" && subtitleHasClass(n, "introtitle") })
		if len(links) == 0 {
			continue
		}
		var simple, traditional, bilingual bool
		for _, tag := range subtitleHTMLNodes(card, func(n *html.Node) bool { return strings.HasPrefix(subtitleAttr(n, "id"), "sublang") }) {
			switch subtitleAttr(tag, "id") {
			case "sublangchs":
				simple = true
			case "sublangcht":
				traditional = true
			case "sublangdou":
				bilingual = true
			}
		}
		href, name := subtitleAttr(links[0], "href"), subtitleNodeText(links[0])
		if !(simple || traditional) || !assrtResultPath.MatchString(href) || !query.matchesRelease("", name) {
			continue
		}
		results = append(results, subResult{Title: query.Title, Name: name, URL: "https://assrt.net" + href,
			Source: "射手网（伪）", Language: subtitleLanguageLabel(simple, traditional, bilingual), PageOnly: true})
	}
	return results
}

func subtitleLanguageLabel(simple, traditional, bilingual bool) string {
	var labels []string
	if simple {
		labels = append(labels, "简体")
	}
	if traditional {
		labels = append(labels, "繁体")
	}
	if bilingual {
		labels = append(labels, "双语")
	}
	return strings.Join(labels, " · ")
}

func subtitleHTMLNodes(root *html.Node, match func(*html.Node) bool) []*html.Node {
	var nodes []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode && match(n) {
			nodes = append(nodes, n)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return nodes
}

func subtitleAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}

func subtitleHasClass(n *html.Node, class string) bool {
	for _, item := range strings.Fields(subtitleAttr(n, "class")) {
		if item == class {
			return true
		}
	}
	return false
}

func subtitleNodeText(node *html.Node) string {
	var text strings.Builder
	var write func(*html.Node)
	write = func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			write(child)
		}
	}
	write(node)
	return strings.Join(strings.Fields(text.String()), " ")
}
