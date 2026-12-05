package automation

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type life115TestTransport func(*http.Request) (*http.Response, error)

func (f life115TestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestLatest115Life(t *testing.T) {
	tests := []struct {
		name string
		body string
		want uint64
		fail bool
	}{
		{"mixed ID types", `{"state":true,"data":{"list":[{"id":"9007199254740993"},{"id":9007199254740994}]}}`, 9007199254740994, false},
		{"empty feed", `{"state":true,"data":{"list":[]}}`, 0, false},
		{"expired login", `{"state":false}`, 0, true},
		{"invalid ID", `{"state":true,"data":{"list":[{"id":null}]}}`, 0, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &http.Client{Transport: life115TestTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.Host != "webapi.115.com" || req.URL.Query().Get("type") != "move_file" || req.Header.Get("Cookie") != "UID=test" {
					t.Fatal("request did not target the authenticated movement feed")
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(test.body))}, nil
			})}
			got, err := latest115Life(t.Context(), client, "UID=test", "move_file")
			if got != test.want || (err != nil) != test.fail {
				t.Fatalf("latest = %d, err = %v; want %d, fail = %t", got, err, test.want, test.fail)
			}
		})
	}
}
