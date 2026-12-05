package embyproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

type catalogTitleItem struct {
	ID            string
	Path          string
	Name          string
	OriginalTitle string
}

func (s *Service) SyncCatalogTitles(ctx context.Context, configID, libraryID, libraryPath string, titles map[string][2]string) (int, error) {
	if len(titles) == 0 {
		return 0, nil
	}
	cfg, err := s.resolveConfig(configID)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	items := make(map[string]catalogTitleItem)
	var admin string
	changed := 0
	done := make(map[string]bool)
	for {
		clear(items)
		for start := 0; ; {
			q := url.Values{
				"ParentId": {libraryID}, "Recursive": {"true"}, "Fields": {"Path,OriginalTitle"},
				"StartIndex": {strconv.Itoa(start)}, "Limit": {"200"},
			}
			var page struct {
				Items            []catalogTitleItem
				TotalRecordCount int
			}
			if err := s.catalogJSON(ctx, cfg, http.MethodGet, "/Items?"+q.Encode(), nil, &page); err != nil {
				return changed, err
			}
			for _, item := range page.Items {
				if item.ID != "" && item.Path != "" {
					items[item.Path] = item
				}
			}
			start += len(page.Items)
			if len(page.Items) == 0 || start >= page.TotalRecordCount {
				break
			}
		}
		for relative, title := range titles {
			if done[relative] {
				continue
			}
			item, ok := items[path.Join(libraryPath, relative)]
			if !ok {
				continue
			}
			if item.Name != title[0] || item.OriginalTitle != title[1] {
				if admin == "" {
					admin, err = s.catalogAdmin(ctx, cfg)
					if err != nil {
						return changed, err
					}
				}
				if err := s.updateCatalogTitle(ctx, cfg, admin, item.ID, title); err != nil {
					return changed, err
				}
				changed++
			}
			done[relative] = true
		}
		if len(done) == len(titles) {
			return changed, nil
		}
		timer := time.NewTimer(4 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return changed, fmt.Errorf("Emby 刷库后仍有 %d 个编号正片未索引：%w", len(titles)-len(done), ctx.Err())
		case <-timer.C:
		}
	}
}

func (s *Service) catalogAdmin(ctx context.Context, cfg Config) (string, error) {
	var accounts []struct {
		ID     string
		Policy struct{ IsAdministrator bool }
	}
	if err := s.catalogJSON(ctx, cfg, http.MethodGet, "/Users", nil, &accounts); err != nil {
		return "", err
	}
	for _, account := range accounts {
		if account.Policy.IsAdministrator && account.ID != "" {
			return account.ID, nil
		}
	}
	return "", fmt.Errorf("Emby 未返回管理员账户")
}

func (s *Service) updateCatalogTitle(ctx context.Context, cfg Config, admin, itemID string, title [2]string) error {
	var item map[string]json.RawMessage
	suffix := "/Items/" + url.PathEscape(itemID)
	if err := s.catalogJSON(ctx, cfg, http.MethodGet, "/Users/"+url.PathEscape(admin)+suffix, nil, &item); err != nil {
		return err
	}
	var locked []string
	if raw := item["LockedFields"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &locked); err != nil {
			return err
		}
	}
	hasNameLock := false
	for _, field := range locked {
		hasNameLock = hasNameLock || field == "Name"
	}
	if !hasNameLock {
		locked = append(locked, "Name")
	}
	item["Name"], _ = json.Marshal(title[0])
	item["OriginalTitle"], _ = json.Marshal(title[1])
	item["LockedFields"], _ = json.Marshal(locked)
	body, err := json.Marshal(item)
	if err != nil {
		return err
	}
	return s.catalogJSON(ctx, cfg, http.MethodPost, suffix, body, nil)
}

func (s *Service) catalogJSON(ctx context.Context, cfg Config, method, endpoint string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(cfg.EmbyURL, "/")+endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	setMediaServerAuth(req, cfg.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return embyTestConnectError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return embyTestHTTPError(resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}
