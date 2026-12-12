package streamcheck

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDirectHTTPActive(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("sample"))
	}))
	defer s.Close()
	got := Check(context.Background(), DefaultClient(), s.URL)
	if got.Status != "ACTIVE" { t.Fatalf("status=%s detail=%s", got.Status, got.Detail) }
}

func TestNotFoundInactive(t *testing.T) {
	s := httptest.NewServer(http.NotFoundHandler())
	defer s.Close()
	got := Check(context.Background(), DefaultClient(), s.URL)
	if got.Status != "INACTIVE" { t.Fatalf("status=%s", got.Status) }
}

func TestHLSMediaPlaylistAndTransportStream(t *testing.T) {
	ts := make([]byte, 564)
	for i := 0; i < len(ts); i += 188 { ts[i] = 0x47 }
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/live.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = fmt.Fprintln(w, "#EXTM3U\n#EXT-X-TARGETDURATION:6\n#EXTINF:6,\nseg.ts")
		case "/seg.ts":
			w.Header().Set("Content-Type", "video/mp2t")
			_, _ = w.Write(ts)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	got := Check(context.Background(), DefaultClient(), s.URL+"/live.m3u8")
	if got.Status != "ACTIVE" || !strings.Contains(got.Detail, "sincronizado") {
		t.Fatalf("status=%s detail=%s", got.Status, got.Detail)
	}
}

func TestHLSMissingSegmentIsIndeterminate(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/live.m3u8" {
			_, _ = fmt.Fprintln(w, "#EXTM3U\n#EXTINF:6,\nmissing.ts")
			return
		}
		http.NotFound(w, r)
	}))
	defer s.Close()
	got := Check(context.Background(), DefaultClient(), s.URL+"/live.m3u8")
	if got.Status != "INDETERMINATE" { t.Fatalf("status=%s detail=%s", got.Status, got.Detail) }
}

func TestMPEGTSRequiresSyncBytes(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp2t")
		_, _ = w.Write([]byte(strings.Repeat("x", 564)))
	}))
	defer s.Close()
	got := Check(context.Background(), DefaultClient(), s.URL)
	if got.Status != "INDETERMINATE" { t.Fatalf("status=%s", got.Status) }
}
