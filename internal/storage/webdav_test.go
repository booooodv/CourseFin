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

func TestWebDAVWalkStatOpenAndRegistry(t *testing.T) {
	const content = "remote video bytes"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "coursefin" || pass != "secret" {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method {
		case "PROPFIND":
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			w.WriteHeader(http.StatusMultiStatus)
			if strings.TrimSuffix(r.URL.Path, "/") == "/dav/courses/sub" {
				_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>/dav/courses/sub/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`)
				return
			}
			_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">
<d:response><d:href>/dav/courses/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype><d:getlastmodified>Mon, 01 Dec 2026 00:00:00 GMT</d:getlastmodified></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>
<d:response><d:href>/dav/courses/第一课.mp4</d:href><d:propstat><d:prop><d:getcontentlength>18</d:getcontentlength><d:getlastmodified>Mon, 01 Dec 2026 00:00:00 GMT</d:getlastmodified><d:resourcetype/></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>
<d:response><d:href>/dav/courses/sub/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/></d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`)
		case http.MethodGet:
			if r.URL.Path != "/dav/courses/%E7%AC%AC%E4%B8%80%E8%AF%BE.mp4" && r.URL.Path != "/dav/courses/第一课.mp4" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Length", "18")
			_, _ = io.WriteString(w, content)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	cfg, _ := json.Marshal(map[string]any{"url": server.URL + "/dav", "username": "coursefin", "password": "secret"})
	provider, err := storage.NewWebDAV("/courses", string(cfg))
	if err != nil {
		t.Fatalf("NewWebDAV: %v", err)
	}

	entries, err := provider.Walk(context.Background(), "")
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("Walk returned %d entries, want 2: %+v", len(entries), entries)
	}
	var found storage.FileEntry
	for _, entry := range entries {
		if entry.RelPath == "第一课.mp4" {
			found = entry
		}
	}
	if found.IsDir || found.Size != int64(len(content)) || found.ModTime.IsZero() {
		t.Fatalf("unexpected file entry: %+v", found)
	}

	info, err := provider.Stat(context.Background(), "第一课.mp4")
	if err != nil || info.Size != int64(len(content)) || info.IsDir {
		t.Fatalf("Stat = %+v, %v", info, err)
	}
	file, err := provider.Open(context.Background(), "第一课.mp4")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer file.Close()
	got, err := io.ReadAll(file)
	if err != nil || string(got) != content {
		t.Fatalf("ReadAll = %q, %v", got, err)
	}
	if url, ok, err := provider.DirectURL(context.Background(), "第一课.mp4"); err != nil || ok || url != "" {
		t.Fatalf("DirectURL = %q, %v, %v", url, ok, err)
	}

	reg := storage.NewRegistry()
	registered, err := reg.ProviderFor("webdav", "/courses", string(cfg))
	if err != nil {
		t.Fatalf("Registry webdav: %v", err)
	}
	if _, err := registered.Stat(context.Background(), "第一课.mp4"); err != nil {
		t.Fatalf("registered Stat: %v", err)
	}
}

func TestWebDAVRejectsInvalidConfigAndTraversal(t *testing.T) {
	if _, err := storage.NewWebDAV("/", `{}`); err == nil {
		t.Fatal("expected invalid config error")
	}
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	cfg := `{"url":"` + server.URL + `","username":"u","password":"p"}`
	provider, err := storage.NewWebDAV("/root", cfg)
	if err != nil {
		t.Fatalf("NewWebDAV: %v", err)
	}
	for _, rel := range []string{"../secret.mp4", "/etc/passwd", "a/../../b"} {
		if _, err := provider.Stat(context.Background(), rel); err == nil {
			t.Errorf("Stat(%q) accepted traversal", rel)
		}
	}
}

func TestWebDAVHonorsContextCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}))
	defer server.Close()
	provider, err := storage.NewWebDAV("/", `{"url":"`+server.URL+`"}`)
	if err != nil {
		t.Fatalf("NewWebDAV: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := provider.Stat(ctx, "file.mp4"); err == nil || !strings.Contains(err.Error(), "context") {
		t.Fatalf("Stat cancellation error = %v", err)
	}
}
