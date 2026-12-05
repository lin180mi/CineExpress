package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"litepan/internal/domain"
)

const life115Endpoint = "https://webapi.115.com/behavior/detail"

type life115Page struct {
	State bool
	Data  struct {
		List []struct {
			ID json.RawMessage
		}
	}
}

// watch115Life polls the signed-in web account. The event only schedules the
// existing reconciliation rule, which verifies the current cloud directory.
func (s *Service) watch115Life(ctx context.Context) {
	if s.dataDir == "" {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	client := &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	for {
		if err := s.poll115Life(ctx, client); err != nil && ctx.Err() == nil {
			s.log.Warn("115 生活事件读取失败", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) poll115Life(ctx context.Context, client *http.Client) error {
	cookie, err := os.ReadFile(filepath.Join(s.dataDir, "115-life.cookie"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	session := strings.TrimSpace(string(cookie))
	if session == "" || strings.ContainsAny(session, "\r\n") {
		return fmt.Errorf("115 生活事件 Cookie 格式无效")
	}
	rules, err := s.rules.List(ctx, false)
	if err != nil {
		return err
	}
	var enabled []int64
	for _, rule := range rules {
		if rule != nil && rule.Status == domain.AutomationStatusRunning &&
			anyInt(decodeMap(rule.TriggerConfig)["watch_115_life"]) == 1 {
			enabled = append(enabled, rule.ID)
		}
	}
	if len(enabled) == 0 {
		return nil
	}
	next := make(map[string]uint64, 2)
	for _, kind := range []string{"delete_file", "move_file"} {
		id, err := latest115Life(ctx, client, session, kind)
		if err != nil {
			return err
		}
		next[kind] = id
	}
	path := filepath.Join(s.dataDir, "115-life-cursor.json")
	previous := make(map[string]uint64)
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &previous); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	changed := false
	for kind, id := range next {
		old, initialized := previous[kind]
		if initialized && id > old {
			changed = true
		}
		if id < old {
			next[kind] = old
		}
	}
	if changed {
		for _, id := range enabled {
			s.submitRun(id, "115_life", true)
		}
		s.log.Info("115 删除或移动事件已提交 STRM 同步", "rules", len(enabled))
	}
	if len(previous) != len(next) || changed {
		if err := save115LifeCursor(path, next); err != nil {
			return err
		}
		if !changed {
			s.log.Info("115 生活事件监控已建立基线")
		}
	}
	return nil
}

func latest115Life(ctx context.Context, client *http.Client, cookie, kind string) (uint64, error) {
	q := url.Values{"type": {kind}, "limit": {"32"}, "offset": {"0"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, life115Endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Referer", "https://115.com/")
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("115 生活事件接口返回 HTTP %d", res.StatusCode)
	}
	var page life115Page
	if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&page); err != nil {
		return 0, err
	}
	if !page.State {
		return 0, fmt.Errorf("115 生活事件接口拒绝读取，请检查网页登录状态")
	}
	var latest uint64
	for _, row := range page.Data.List {
		id, err := strconv.ParseUint(strings.Trim(string(row.ID), `"`), 10, 64)
		if err != nil || id == 0 {
			return 0, fmt.Errorf("115 生活事件编号无效")
		}
		latest = max(latest, id)
	}
	return latest, nil
}

func save115LifeCursor(path string, cursor map[string]uint64) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".115-life-cursor-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(cursor)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
