package scanner_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"coursefin/internal/db"
	"coursefin/internal/id"
	"coursefin/internal/scanner"
	"coursefin/internal/storage"
)

func TestRemoteWebDAVScanCachesAndInvalidatesByMetadata(t *testing.T) {
	var size atomic.Int64
	var gets atomic.Int32
	size.Store(5)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "PROPFIND":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>/dav/course/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response><d:response><d:href>/dav/course/lesson.mp4</d:href><d:propstat><d:prop><d:getcontentlength>`+formatInt(size.Load())+`</d:getcontentlength><d:getlastmodified>Sun, 06 Dec 2026 00:00:00 GMT</d:getlastmodified><d:resourcetype/></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`)
		case http.MethodGet:
			gets.Add(1)
			w.Header().Set("Content-Length", formatInt(size.Load()))
			_, _ = io.WriteString(w, string(make([]byte, int(size.Load()))))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	dataDir := t.TempDir()
	conn, err := db.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	sourceID := id.New()
	now := time.Now().UTC().Format(time.RFC3339)
	config, _ := json.Marshal(map[string]string{"url": server.URL + "/dav"})
	_, err = conn.Exec(`INSERT INTO storage_sources (id, name, driver, root_path, config_json, enabled, created_at, updated_at) VALUES (?, 'Remote', 'webdav', '/course', ?, 1, ?, ?)`, sourceID, string(config), now, now)
	if err != nil {
		t.Fatal(err)
	}

	prober := &fakeProber{}
	svc := scanner.NewService(conn, dataDir, storage.NewRegistry(), prober)
	first, err := svc.ScanSource(context.Background(), sourceID)
	if err != nil || first.AddedVideos != 1 || prober.probeCalls.Load() != 1 || gets.Load() != 1 {
		t.Fatalf("first scan report=%+v err=%v probes=%d gets=%d", first, err, prober.probeCalls.Load(), gets.Load())
	}
	second, err := svc.ScanSource(context.Background(), sourceID)
	if err != nil || second.SkippedVideos != 1 || prober.probeCalls.Load() != 1 || gets.Load() != 1 {
		t.Fatalf("second scan report=%+v err=%v probes=%d gets=%d", second, err, prober.probeCalls.Load(), gets.Load())
	}
	size.Store(6)
	third, err := svc.ScanSource(context.Background(), sourceID)
	if err != nil || third.UpdatedVideos != 1 || prober.probeCalls.Load() != 2 || gets.Load() != 2 {
		t.Fatalf("changed scan report=%+v err=%v probes=%d gets=%d", third, err, prober.probeCalls.Load(), gets.Load())
	}
}

func formatInt(value int64) string {
	if value < 0 {
		return "-1"
	}
	return fmt.Sprintf("%d", value)
}
