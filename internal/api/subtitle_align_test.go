package api

import (
	"net"
	"testing"
)

func TestSubtitleReferenceUsesLocalPlayback(t *testing.T) {
	addr := &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 5211}
	valid := []string{
		"/api/strm/play/1/ZmlsZQ/t/token/n/a%20movie.mkv",
		"/api/strm/path/1/root/dir/t/token/n/%E7%89%87.mkv/s/signature",
	}
	for _, playback := range valid {
		got, err := subtitleReferenceURL("https://public.example"+playback+"\n", addr)
		if err != nil || got != "http://127.0.0.1:5211"+playback {
			t.Fatalf("subtitleReferenceURL(%q) = %q, %v", playback, got, err)
		}
	}
	for _, raw := range []string{
		"file:///etc/shadow",
		"https://public.example/redirect",
		"https://public.example/api/strm/play/1/file/t/token/n/%2e%2e",
		"https://public.example/api/strm/play/1/file/t/token/n/a%2fb",
		"https://public.example/api/strm/play/1/file/t/token/n/a.mkv?url=http://localhost",
	} {
		if _, err := subtitleReferenceURL(raw, addr); err == nil {
			t.Errorf("accepted unsafe STRM reference: %q", raw)
		}
	}
}
