package api

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSubtitleQueueRestoreAndResume(t *testing.T) {
	dir := t.TempDir()
	h := &Handler{dataDir: dir, strmDir: dir}
	h.restoreSubtitleQueue()
	files := []string{"Show/A.strm", "Show/B.strm"}
	h.subtitleJobs.Job = subtitleWork{Group: "Show", Files: files, Status: "running", Results: map[string]string{files[0]: "已保存中文字幕"}, Failed: map[string]bool{}}
	h.subtitleJobs.Embedded["Show"] = true
	if err := h.persistQueue(); err != nil {
		t.Fatal(err)
	}
	restarted := &Handler{dataDir: dir, strmDir: dir}
	restarted.restoreSubtitleQueue()
	if restarted.subtitleJobs.Job.Status != "paused" {
		t.Fatal("interrupted work should pause")
	}
	restarted.subtitleJobs.Job.Status = "running"
	ctx, cancel := context.WithCancel(context.Background())
	restarted.subtitleJobs.cancel = cancel
	restarted.workSubtitles(ctx)
	job := restarted.subtitleJobs.Job
	if job.Status != "done" || job.Results[files[0]] != "已保存中文字幕" || job.Results[files[1]] != "使用内封字幕" {
		t.Fatalf("%+v", job)
	}
	if _, err := os.Stat(filepath.Join(dir, "subtitle-queue.json")); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	restarted.readSubtitleQueue(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}
