package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const subtitleAlignDir = "/opt/litepan-subtitle"

var (
	subtitlePlaybackPath = regexp.MustCompile(`^/api/strm/(?:play/[0-9]+/[^/]+|path/[0-9]+/[^/]+/[^/]+)/t/[^/]+/n/[^/]+(?:/s/[^/]+)?$`)
	alignedSubtitleTag   = regexp.MustCompile(`^(?:[0-9]+\.)?ai-sync(?:\.|$)`)
)

type subtitleAlignment struct {
	mu  sync.Mutex
	job subtitleAlignmentJob
}

type subtitleAlignmentJob struct {
	File     string `json:"file"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Output   string `json:"output,omitempty"`
	OffsetMS int    `json:"offset_ms,omitempty"`
	Error    string `json:"error,omitempty"`
}

func (a *subtitleAlignment) snapshot() *subtitleAlignmentJob {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.job.Status == "" {
		return nil
	}
	job := a.job
	return &job
}

func (h *Handler) startSubtitleAlignment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	root, file := h.subtitleTarget(w, r)
	if root == nil {
		return
	}
	sourcePath := path.Join(path.Dir(file), in.Name)
	if path.Base(in.Name) != in.Name || !paired(file, in.Name) {
		root.Close()
		failSub(w, "请选择与当前影片匹配的外挂字幕")
		return
	}
	tag := strings.TrimPrefix(strings.ToLower(stem(in.Name)), strings.ToLower(stem(path.Base(file)))+".")
	if strings.EqualFold(stem(in.Name), stem(path.Base(file))) {
		tag = ""
	}
	if alignedSubtitleTag.MatchString(tag) {
		root.Close()
		failSub(w, "请从原始外挂字幕开始调轴")
		return
	}
	if st, err := root.Stat(sourcePath); err != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > subtitleLimit {
		root.Close()
		failSub(w, "字幕不存在、为空或超过 5 MiB")
		return
	}
	if _, err := os.Stat(subtitleAlignDir + "/silero.onnx"); err != nil {
		root.Close()
		failSub(w, "当前部署未安装 AI 字幕调轴运行环境")
		return
	}
	addr, _ := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	reference, err := subtitleReadFile(root, file, 8192)
	if err != nil {
		root.Close()
		failSub(w, "无法读取 STRM 播放入口")
		return
	}
	localURL, err := subtitleReferenceURL(string(reference), addr)
	if err != nil {
		root.Close()
		failSub(w, err.Error())
		return
	}
	state := &h.subtitleAlignment
	state.mu.Lock()
	if state.job.Status == "running" {
		state.mu.Unlock()
		root.Close()
		failSub(w, "已有字幕正在调轴，请等它完成")
		return
	}
	job := subtitleAlignmentJob{File: file, Name: in.Name, Status: "running"}
	state.job = job
	state.mu.Unlock()

	go func() {
		defer root.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
		defer cancel()
		job.Status = "done"
		if err := alignSubtitle(ctx, root, localURL, sourcePath, tag, &job); err != nil {
			job.Status, job.Error = "failed", err.Error()
		}
		state.mu.Lock()
		state.job = job
		state.mu.Unlock()
	}()
	writeOK(w, subtitleAlignmentJob{File: file, Name: in.Name, Status: "running"})
}

// Resolve only LitePan's own playback route. Never pass the hostname stored
// in a STRM file to FFmpeg. The playback route verifies its token as usual.
func subtitleReferenceURL(raw string, addr *net.TCPAddr) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || addr == nil || addr.Port < 1 || len(addr.IP) == 0 || (u.Scheme != "http" && u.Scheme != "https") ||
		u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		!subtitlePlaybackPath.MatchString(u.Path) {
		return "", errors.New("仅支持 LitePan 生成的 STRM 播放入口")
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return "", errors.New("STRM 播放路径无效")
		}
	}
	host := addr.IP.String()
	if addr.IP.IsUnspecified() {
		host = "127.0.0.1"
		if addr.IP.To4() == nil {
			host = "::1"
		}
	}
	u.Scheme, u.Host = "http", net.JoinHostPort(host, strconv.Itoa(addr.Port))
	return u.String(), nil
}

func subtitleReadFile(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("文件不是普通文件")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("文件读取失败或过大")
	}
	return b, nil
}

func alignSubtitle(ctx context.Context, root *os.Root, reference, sourcePath, tag string, job *subtitleAlignmentJob) error {
	original, err := subtitleReadFile(root, sourcePath, subtitleLimit)
	if err != nil {
		return errors.New("原字幕无法读取")
	}
	work, err := os.MkdirTemp("", "litepan-subtitle-align-")
	if err != nil {
		return errors.New("无法创建调轴临时目录")
	}
	defer os.RemoveAll(work)
	ext := strings.ToLower(path.Ext(job.Name))
	in, out := filepath.Join(work, "source"+ext), filepath.Join(work, "aligned"+ext)
	if err := os.WriteFile(in, original, 0600); err != nil {
		return errors.New("无法准备调轴字幕")
	}
	cmd := exec.CommandContext(ctx, subtitleAlignDir+"/bin/python", subtitleAlignDir+"/align.py", reference, in, out)
	cmd.Env = append(os.Environ(), "OPENBLAS_NUM_THREADS=1")
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	stdout, err := cmd.Output()
	if ctx.Err() != nil {
		return errors.New("字幕调轴超时")
	}
	var result struct {
		OffsetMS int    `json:"offset_ms"`
		Error    string `json:"error"`
	}
	if err != nil || json.Unmarshal(stdout, &result) != nil {
		return errors.New("AI 调轴未完成，请检查运行环境和影片音轨")
	}
	if result.Error != "" {
		return errors.New(result.Error)
	}
	if result.OffsetMS < -30000 || result.OffsetMS > 30000 {
		return errors.New("字幕偏移超出可校准范围")
	}
	job.OffsetMS = result.OffsetMS
	if job.OffsetMS > -96 && job.OffsetMS < 96 {
		return nil
	}

	tmp, err := os.OpenRoot(work)
	if err != nil {
		return errors.New("无法读取调轴结果")
	}
	defer tmp.Close()
	b, err := subtitleReadFile(tmp, filepath.Base(out), subtitleLimit)
	if err != nil || !subtitleContentValid(ext, b) {
		return errors.New("调轴结果不是有效字幕")
	}
	label := "ai-sync"
	if tag != "" {
		label += "." + tag
	}
	if ctx.Err() != nil {
		return errors.New("字幕调轴超时")
	}
	job.Output, err = writeSubtitleUnique(root, job.File, label, ext, b)
	if err != nil {
		return errors.New("无法保存调轴字幕")
	}
	return nil
}
