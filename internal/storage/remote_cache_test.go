package storage_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"coursefin/internal/storage"
)

func TestRemoteCacheMaterializeAndInvalidate(t *testing.T) {
	cache := storage.NewRemoteCache(t.TempDir())
	var downloads int
	download := func(ctx context.Context, dst string) error {
		downloads++
		return storage.WriteRemoteFile(ctx, dst, strings.NewReader(strings.Repeat("v", 5)))
	}
	mod := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	first, err := cache.Materialize(context.Background(), "source-1", "课程/01.mp4", 5, mod, download)
	if err != nil {
		t.Fatalf("first materialize: %v", err)
	}
	second, err := cache.Materialize(context.Background(), "source-1", "课程/01.mp4", 5, mod, download)
	if err != nil {
		t.Fatalf("second materialize: %v", err)
	}
	if first != second || downloads != 1 {
		t.Fatalf("cache miss: first=%q second=%q downloads=%d", first, second, downloads)
	}
	third, err := cache.Materialize(context.Background(), "source-1", "课程/01.mp4", 5, mod.Add(time.Second), download)
	if err != nil {
		t.Fatalf("changed materialize: %v", err)
	}
	if third == second || downloads != 2 {
		t.Fatalf("metadata change did not invalidate: third=%q downloads=%d", third, downloads)
	}
	f, err := os.ReadFile(third)
	if err != nil || string(f) != "vvvvv" {
		t.Fatalf("cached content=%q err=%v", f, err)
	}
}

func TestRemoteCacheCleansFailedDownload(t *testing.T) {
	cache := storage.NewRemoteCache(t.TempDir())
	_, err := cache.Materialize(context.Background(), "source", "bad.mp4", 7, time.Now(), func(ctx context.Context, dst string) error {
		return storage.WriteRemoteFile(ctx, dst, strings.NewReader("partial"))
	})
	if err != nil {
		t.Fatalf("expected successful write: %v", err)
	}
	_, err = cache.Materialize(context.Background(), "source", "bad.mp4", 2, time.Now(), func(ctx context.Context, dst string) error {
		return context.Canceled
	})
	if err == nil {
		t.Fatal("expected cancelled download")
	}
}
