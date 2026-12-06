package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// RemoteCache stores reproducible local copies of remote media for probing and transcoding.
type RemoteCache struct{ root string }

func NewRemoteCache(root string) *RemoteCache { return &RemoteCache{root: root} }

func (c *RemoteCache) Materialize(ctx context.Context, sourceID, relPath string, size int64, modTime time.Time, download func(context.Context, string) error) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(sourceID + "\x00" + relPath + "\x00" + strconv.FormatInt(size, 10) + "\x00" + modTime.UTC().Format(time.RFC3339Nano)))
	dir := filepath.Join(c.root, "remote-media", sourceID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create remote cache: %w", err)
	}
	final := filepath.Join(dir, hex.EncodeToString(key[:])+filepath.Ext(relPath))
	if info, err := os.Stat(final); err == nil && info.Mode().IsRegular() && (size < 0 || info.Size() == size) {
		return final, nil
	}
	tmp, err := os.CreateTemp(dir, ".partial-*")
	if err != nil {
		return "", fmt.Errorf("create remote cache temp: %w", err)
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(tmpPath)
	if err := download(ctx, tmpPath); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if size >= 0 {
		info, statErr := os.Stat(tmpPath)
		if statErr != nil {
			return "", statErr
		}
		if info.Size() != size {
			return "", fmt.Errorf("remote cache size mismatch: got %d, want %d", info.Size(), size)
		}
	}
	if err := os.Rename(tmpPath, final); err != nil {
		if info, statErr := os.Stat(final); statErr == nil && info.Mode().IsRegular() && (size < 0 || info.Size() == size) {
			return final, nil
		}
		return "", fmt.Errorf("commit remote cache: %w", err)
	}
	return final, nil
}

// WriteRemoteFile is a helper for providers/tests to atomically copy a response to a path.
func WriteRemoteFile(ctx context.Context, dst string, src io.Reader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, src)
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
