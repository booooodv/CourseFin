package storage

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	maxWebDAVEntries = 100000
	maxWebDAVDepth   = 64
)

type WebDAV struct {
	baseURL    *url.URL
	rootPath   string
	username   string
	password   string
	tlsSkip    bool
	httpClient *http.Client
}

type webDAVConfig struct {
	URL           string `json:"url"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	TLSSkipVerify bool   `json:"tls_skip_verify"`
}

func NewWebDAV(rootPath, configJSON string) (*WebDAV, error) {
	var cfg webDAVConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return nil, fmt.Errorf("decode webdav config: %w", err)
	}
	if strings.TrimSpace(cfg.URL) == "" {
		return nil, fmt.Errorf("webdav url is required")
	}
	base, err := url.Parse(cfg.URL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" || base.User != nil {
		return nil, fmt.Errorf("webdav url must be an absolute http or https URL without embedded credentials")
	}
	cleanRoot, err := cleanWebDAVRoot(rootPath)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: cfg.TLSSkipVerify}
	return &WebDAV{
		baseURL: base, rootPath: cleanRoot, username: cfg.Username, password: cfg.Password,
		tlsSkip: cfg.TLSSkipVerify, httpClient: &http.Client{Timeout: 60 * time.Second, Transport: transport},
	}, nil
}

func (w *WebDAV) Walk(ctx context.Context, rootRelPath string) ([]FileEntry, error) {
	start, err := w.remotePath(rootRelPath)
	if err != nil {
		return nil, err
	}
	var entries []FileEntry
	queue := []string{""}
	depths := map[string]int{"": 0}
	entryCount := 0
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rel := queue[0]
		queue = queue[1:]
		items, err := w.propfind(ctx, start, rel)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.RelPath == rel {
				continue
			}
			entryCount++
			if entryCount > maxWebDAVEntries {
				return nil, fmt.Errorf("webdav entry limit exceeded (%d)", maxWebDAVEntries)
			}
			entries = append(entries, item.FileEntry)
			if item.IsDir {
				depth := depths[rel] + 1
				if depth > maxWebDAVDepth {
					return nil, fmt.Errorf("webdav directory depth exceeds %d", maxWebDAVDepth)
				}
				depths[item.RelPath] = depth
				queue = append(queue, item.RelPath)
			}
		}
	}
	return entries, nil
}

func (w *WebDAV) Stat(ctx context.Context, relPath string) (FileInfo, error) {
	clean, err := cleanRemotePath(relPath)
	if err != nil {
		return FileInfo{}, err
	}
	items, err := w.propfind(ctx, w.basePath(), clean)
	if err != nil {
		return FileInfo{}, err
	}
	for _, item := range items {
		if item.RelPath == clean {
			return FileInfo(item.FileEntry), nil
		}
	}
	return FileInfo{}, fmt.Errorf("webdav path not found: %s", relPath)
}

func (w *WebDAV) Open(ctx context.Context, relPath string) (io.ReadSeekCloser, error) {
	clean, err := cleanRemotePath(relPath)
	if err != nil {
		return nil, err
	}
	req, err := w.newRequest(ctx, http.MethodGet, clean)
	if err != nil {
		return nil, err
	}
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		return nil, fmt.Errorf("webdav GET %s: %s", relPath, resp.Status)
	}
	tmp, err := os.CreateTemp("", "coursefin-webdav-*")
	if err != nil {
		resp.Body.Close()
		return nil, err
	}
	name := tmp.Name()
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		resp.Body.Close()
		tmp.Close()
		os.Remove(name)
		return nil, err
	}
	resp.Body.Close()
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		tmp.Close()
		os.Remove(name)
		return nil, err
	}
	return &webDAVReadSeekCloser{File: tmp, name: name}, nil
}

func (w *WebDAV) DirectURL(ctx context.Context, relPath string) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if _, err := cleanRemotePath(relPath); err != nil {
		return "", false, err
	}
	return "", false, nil
}

type webDAVReadSeekCloser struct {
	*os.File
	name string
}

func (r *webDAVReadSeekCloser) Close() error {
	err := r.File.Close()
	removeErr := os.Remove(r.name)
	if err != nil {
		return err
	}
	return removeErr
}

type davItem struct{ FileEntry }
type davResponse struct {
	Href  string        `xml:"href"`
	Props []davPropStat `xml:"propstat"`
}
type davPropStat struct {
	Prop davProp `xml:"prop"`
}
type davProp struct {
	ResourceType davResourceType `xml:"resourcetype"`
	Size         string          `xml:"getcontentlength"`
	Modified     string          `xml:"getlastmodified"`
}
type davResourceType struct {
	Collection *struct{} `xml:"collection"`
}
type davMultiStatus struct {
	Responses []davResponse `xml:"response"`
}

func (w *WebDAV) propfind(ctx context.Context, base *url.URL, rel string) ([]davItem, error) {
	req, err := w.newRequestAt(ctx, "PROPFIND", base, rel)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.Body = io.NopCloser(strings.NewReader(`<?xml version="1.0" encoding="utf-8" ?><propfind xmlns="DAV:"><prop><resourcetype/><getcontentlength/><getlastmodified/></prop></propfind>`))
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("webdav PROPFIND %s: %s", rel, resp.Status)
	}
	var ms davMultiStatus
	if err := xml.NewDecoder(resp.Body).Decode(&ms); err != nil {
		return nil, fmt.Errorf("decode webdav PROPFIND: %w", err)
	}
	result := make([]davItem, 0, len(ms.Responses))
	for _, response := range ms.Responses {
		resolved, err := url.Parse(response.Href)
		if err != nil {
			continue
		}
		pathRel, err := w.relativeFromURL(resolved)
		if err != nil {
			continue
		}
		var prop davProp
		if len(response.Props) > 0 {
			prop = response.Props[0].Prop
		}
		size := int64(-1)
		if prop.Size != "" {
			parsed, parseErr := strconv.ParseInt(prop.Size, 10, 64)
			if parseErr != nil || parsed < 0 {
				return nil, fmt.Errorf("invalid webdav content length for %s", pathRel)
			}
			size = parsed
		}
		var modTime time.Time
		if prop.Modified != "" {
			parsed, parseErr := http.ParseTime(prop.Modified)
			if parseErr != nil {
				return nil, fmt.Errorf("invalid webdav modification time for %s", pathRel)
			}
			modTime = parsed.UTC()
		}
		name := path.Base(strings.TrimSuffix(pathRel, "/"))
		result = append(result, davItem{FileEntry: FileEntry{RelPath: strings.TrimSuffix(pathRel, "/"), Name: name, IsDir: prop.ResourceType.Collection != nil, Size: size, ModTime: modTime.UTC()}})
	}
	return result, nil
}

func (w *WebDAV) newRequest(ctx context.Context, method, rel string) (*http.Request, error) {
	return w.newRequestAt(ctx, method, w.baseURL, rel)
}
func (w *WebDAV) newRequestAt(ctx context.Context, method string, base *url.URL, rel string) (*http.Request, error) {
	target := *base
	requestPath := joinURLPath(base.Path, path.Join(w.rootPath, rel))
	target.Path = requestPath
	target.RawPath = escapeURLPath(requestPath)
	req, err := http.NewRequestWithContext(ctx, method, target.String(), nil)
	if err != nil {
		return nil, err
	}
	if w.username != "" {
		req.SetBasicAuth(w.username, w.password)
	}
	return req, nil
}
func (w *WebDAV) basePath() *url.URL { return w.baseURL }
func (w *WebDAV) remotePath(rel string) (*url.URL, error) {
	if _, err := cleanRemotePath(rel); err != nil {
		return nil, err
	}
	return w.baseURL, nil
}
func (w *WebDAV) relativeFromURL(u *url.URL) (string, error) {
	prefix := strings.TrimSuffix(joinURLPath(w.baseURL.Path, w.rootPath), "/")
	p := strings.TrimSuffix(u.Path, "/")
	if p == prefix {
		return "", nil
	}
	if !strings.HasPrefix(p, prefix+"/") {
		return "", ErrPathOutsideRoot
	}
	return strings.TrimPrefix(p, prefix+"/"), nil
}
func cleanWebDAVRoot(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" {
		return "", nil
	}
	clean := path.Clean(p)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", ErrPathOutsideRoot
	}
	return clean, nil
}

func cleanRemotePath(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" || p == "/" {
		return "", nil
	}
	if strings.HasPrefix(p, "/") {
		return "", ErrPathOutsideRoot
	}
	clean := path.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", ErrPathOutsideRoot
	}
	return clean, nil
}
func joinURLPath(parts ...string) string {
	var result string
	for _, part := range parts {
		if strings.Trim(part, "/") != "" {
			result += "/" + strings.Trim(part, "/")
		}
	}
	if result == "" {
		return "/"
	}
	return result
}

func escapeURLPath(raw string) string {
	segments := strings.Split(raw, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.Join(segments, "/")
}
