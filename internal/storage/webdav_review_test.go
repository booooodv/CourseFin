package storage_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"coursefin/internal/storage"
)

func TestWebDAVRejectsURLUserInfo(t *testing.T) {
	_, err := storage.NewWebDAV("/", `{"url":"https://user:password@example.com/dav"}`)
	if err == nil {
		t.Fatal("expected URL userinfo to be rejected")
	}
}

func TestWebDAVPreservesReservedPathCharacters(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/xml")
		io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>/dav/root/lesson%20%231%25%3F.mp4</d:href><d:propstat><d:prop><d:getcontentlength>1</d:getcontentlength><d:resourcetype/></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`)
	}))
	defer server.Close()
	config, _ := json.Marshal(map[string]string{"url": server.URL + "/dav"})
	provider, err := storage.NewWebDAV("/root", string(config))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Stat(context.Background(), "lesson #1%?.mp4"); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/dav/root/lesson #1%?.mp4" {
		t.Fatalf("request path = %q", gotPath)
	}
}

func TestWebDAVUnknownSizeIsNotZero(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>/dav/root/file.mp4</d:href><d:propstat><d:prop><d:resourcetype/></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`)
	}))
	defer server.Close()
	provider, err := storage.NewWebDAV("/root", `{"url":"`+server.URL+`/dav"}`)
	if err != nil {
		t.Fatal(err)
	}
	info, err := provider.Stat(context.Background(), "file.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != -1 {
		t.Fatalf("unknown size = %d, want -1", info.Size)
	}
}

func TestRemoteCacheRejectsKnownSizeMismatch(t *testing.T) {
	cache := storage.NewRemoteCache(t.TempDir())
	_, err := cache.Materialize(context.Background(), "source", "file.mp4", 10, time.Now(), func(ctx context.Context, dst string) error {
		return storage.WriteRemoteFile(ctx, dst, strings.NewReader("short"))
	})
	if err == nil || !strings.Contains(err.Error(), "size") {
		t.Fatalf("error = %v, want size mismatch", err)
	}
}
