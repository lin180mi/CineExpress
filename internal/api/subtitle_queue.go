package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type subtitleWork struct {
	Files   []string
	Group   string
	Status  string
	Current string
	Results map[string]string
	Failed  map[string]bool
}
type subtitleQueue struct {
	sync.Mutex
	Job      subtitleWork
	Embedded map[string]bool
	cancel   context.CancelFunc
}
type queueCommand struct {
	Action, Group, Key string
	Files              []string
	Enabled            bool
}

func (h *Handler) queuePath() string { return filepath.Join(h.dataDir, "subtitle-queue.json") }
func (h *Handler) restoreSubtitleQueue() {
	q := &h.subtitleJobs
	q.Embedded = map[string]bool{}
	if h.dataDir == "" {
		return
	}
	data, e := os.ReadFile(h.queuePath())
	if e != nil {
		return
	}
	var saved struct {
		Job      subtitleWork
		Embedded map[string]bool
	}
	if json.Unmarshal(data, &saved) != nil {
		return
	}
	q.Job = saved.Job
	if saved.Embedded != nil {
		q.Embedded = saved.Embedded
	}
	if q.Job.Status == "running" || q.Job.Status == "stopping" {
		q.Job.Status = "paused"
		q.Job.Current = ""
	}
}
func (h *Handler) persistQueue() error {
	q := &h.subtitleJobs
	data, e := json.Marshal(map[string]any{"Job": q.Job, "Embedded": q.Embedded})
	if e != nil {
		return e
	}
	name := h.queuePath()
	if e = os.WriteFile(name+".tmp", data, 0600); e != nil {
		return e
	}
	return os.Rename(name+".tmp", name)
}
func (h *Handler) readSubtitleQueue(w http.ResponseWriter, r *http.Request) {
	q := &h.subtitleJobs
	q.Lock()
	defer q.Unlock()
	writeOK(w, map[string]any{"Job": q.Job, "Embedded": q.Embedded, "Alignment": h.subtitleAlignment.snapshot()})
}
func (h *Handler) changeSubtitleQueue(w http.ResponseWriter, r *http.Request) {
	var in queueCommand
	if e := decodeJSON(r, &in); e != nil {
		writeErr(w, e)
		return
	}
	q := &h.subtitleJobs
	q.Lock()
	defer q.Unlock()
	if in.Action == "mark" {
		if !fs.ValidPath(in.Key) || in.Key == "." {
			failSub(w, "影视路径无效")
			return
		}
		if in.Enabled {
			q.Embedded[in.Key] = true
		} else {
			delete(q.Embedded, in.Key)
		}
	} else if in.Action == "stop" {
		if q.cancel != nil {
			q.Job.Status = "stopping"
			q.cancel()
		}
	} else {
		if q.cancel != nil {
			failSub(w, "已有字幕任务正在处理")
			return
		}
		switch in.Action {
		case "start":
			if len(in.Files) == 0 || len(in.Files) > 20000 || !fs.ValidPath(in.Group) {
				failSub(w, "请选择作品")
				return
			}
			seen := map[string]bool{}
			files := []string{}
			for _, f := range in.Files {
				if !fs.ValidPath(f) || !strings.EqualFold(path.Ext(f), ".strm") || (f != in.Group && !strings.HasPrefix(f, in.Group+"/")) {
					failSub(w, "文件不属于该作品")
					return
				}
				if !seen[f] {
					files = append(files, f)
					seen[f] = true
				}
			}
			q.Job = subtitleWork{Files: files, Group: in.Group, Results: map[string]string{}, Failed: map[string]bool{}}
		case "resume":
			if q.Job.Status != "paused" {
				failSub(w, "没有已暂停的任务")
				return
			}
		case "retry":
			if len(q.Job.Failed) == 0 {
				failSub(w, "没有失败项")
				return
			}
			for f := range q.Job.Failed {
				delete(q.Job.Results, f)
				delete(q.Job.Failed, f)
			}
		default:
			failSub(w, "未知操作")
			return
		}
		q.Job.Status = "running"
		if err := h.persistQueue(); err != nil {
			q.Job.Status = "paused"
			writeErr(w, err)
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		q.cancel = cancel
		go h.workSubtitles(ctx)
		writeOK(w, true)
		return
	}
	if err := h.persistQueue(); err != nil {
		writeErr(w, err)
		return
	}
	writeOK(w, true)
}
func (h *Handler) workSubtitles(ctx context.Context) {
	q := &h.subtitleJobs
	aliases := map[string]string{}
	catalog := map[string]subtitleCatalog{}
	q.Lock()
	files := append([]string(nil), q.Job.Files...)
	q.Unlock()
	for _, file := range files {
		q.Lock()
		if ctx.Err() != nil {
			q.Unlock()
			break
		}
		if _, done := q.Job.Results[file]; done {
			q.Unlock()
			continue
		}
		embedded := q.Embedded[file] || q.Embedded[q.Job.Group]
		q.Job.Current = file
		q.Unlock()
		msg := "使用内封字幕"
		var err error
		if !embedded {
			func() {
				root, e := os.OpenRoot(h.strmDir)
				if e != nil {
					err = e
					return
				}
				defer root.Close()
				if st, e := root.Stat(file); e != nil || !st.Mode().IsRegular() {
					err = errors.New("媒体文件已移除")
					return
				}
				entries, e := fs.ReadDir(root.FS(), path.Dir(file))
				if e != nil {
					err = e
					return
				}
				for _, entry := range entries {
					if paired(file, entry.Name()) {
						tag := strings.TrimPrefix(strings.ToLower(entry.Name()), strings.ToLower(stem(path.Base(file)))+".")
						if chineseTag.MatchString(tag) {
							msg = "已有中文字幕"
							return
						}
					}
				}
				itemCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
				defer cancel()
				req, _ := http.NewRequestWithContext(itemCtx, "GET", "http://localhost", nil)
				msg, err = h.resolveSubtitle(req, root, file, aliases, catalog)
			}()
		}
		q.Lock()
		if ctx.Err() != nil {
			q.Unlock()
			break
		}
		if err != nil {
			msg = err.Error()
		}
		q.Job.Results[file] = msg
		if err != nil || strings.HasPrefix(msg, "未找到") {
			q.Job.Failed[file] = true
		}
		if e := h.persistQueue(); e != nil {
			q.Job.Status = "paused"
			q.Unlock()
			break
		}
		q.Unlock()
	}
	q.Lock()
	defer q.Unlock()
	if ctx.Err() != nil || q.Job.Status == "paused" {
		q.Job.Status = "paused"
	} else {
		q.Job.Status = "done"
	}
	q.cancel()
	q.cancel = nil
	q.Job.Current = ""
	_ = h.persistQueue()
}

var chineseTag = regexp.MustCompile("(?i)(^|[._ -])(zh|chi|zho|chs|cht|sc|tc|zhcn|zhtw|chinese)([._ -]|$)|中文|简体|繁体|簡體|繁體|中英")
