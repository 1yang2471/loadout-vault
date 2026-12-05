package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"loadout-vault/internal/lolcfg"
)

// The public gallery is the only online surface the client talks to. Keep it
// one host so link import can never become a general-purpose downloader.
const defaultGalleryBase = "https://loadout-vault.pages.dev"

// A sanitized snapshot is normally tens of KB; the site accepts 24MB, the KV
// value cap. Refuse anything larger before it reaches disk.
const maxGalleryDownload = 24 << 20

var (
	galleryIDPattern   = regexp.MustCompile(`^[a-z0-9-]{1,64}$`)
	galleryFilePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+\.lvs$`)
)

// ShareInfo is the result of a one-click upload. Wails drops a normal error
// result, so failures travel inside this struct instead of the error return.
type ShareInfo struct {
	Failed      bool   `json:"failed"`
	Message     string `json:"message,omitempty"`
	Warning     string `json:"warning,omitempty"`
	ID          string `json:"id,omitempty"`
	URL         string `json:"url,omitempty"`
	RevokeToken string `json:"revokeToken,omitempty"`
	Title       string `json:"title,omitempty"`
}

func (a *App) galleryURL() (*url.URL, error) {
	raw := strings.TrimSpace(a.galleryBase)
	if raw == "" {
		raw = defaultGalleryBase
	}
	base, err := url.Parse(raw)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, fmt.Errorf("设置库地址无效")
	}
	// The revoke token travels in a header. Cleartext is only acceptable on a
	// loopback test server; anything else must be HTTPS so the token is not
	// exposed to the network.
	host := strings.ToLower(base.Hostname())
	loopback := host == "127.0.0.1" || host == "localhost" || host == "::1"
	if base.Scheme != "https" && !(base.Scheme == "http" && loopback) {
		return nil, fmt.Errorf("设置库必须使用 HTTPS")
	}
	return base, nil
}

func (a *App) galleryContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	parent := a.ctx
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, timeout)
}

func (a *App) galleryHTTP(timeout time.Duration) (*http.Client, error) {
	base, err := a.galleryURL()
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != base.Scheme || !strings.EqualFold(req.URL.Host, base.Host) {
				return fmt.Errorf("设置库跳转到了其他地址")
			}
			if len(via) >= 3 {
				return fmt.Errorf("设置库重定向过多")
			}
			return nil
		},
	}, nil
}

func (a *App) galleryEndpoint(suffix string) (string, error) {
	base, err := a.galleryURL()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(base.String(), "/") + suffix, nil
}

// ShareSnapshot uploads a sanitized copy of the selected snapshot. The gallery
// strips account identity again; the local copy is never mutated.
func (a *App) ShareSnapshot(snapshotPath string) ShareInfo {
	info, err := a.shareSnapshot(snapshotPath)
	if err != nil {
		return ShareInfo{Failed: true, Message: err.Error()}
	}
	return *info
}

func (a *App) shareSnapshot(snapshotPath string) (*ShareInfo, error) {
	if err := a.ensureSnapshotPath(snapshotPath); err != nil {
		return nil, err
	}
	snap, err := lolcfg.LoadSnapshot(snapshotPath)
	if err != nil {
		return nil, err
	}
	if snap.Manifest.Kind == "pre-apply" {
		return nil, fmt.Errorf("回滚点不能上传：请先复制成一份普通快照")
	}
	if rec, ok := a.shareForPath(snapshotPath); ok {
		return nil, fmt.Errorf("这份快照已经分享过：%s", rec.URL)
	}
	share := sanitizeForShare(snap)
	archive, err := share.Encode()
	if err != nil {
		return nil, err
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "snapshot.lvs")
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(archive); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	endpoint, err := a.galleryEndpoint("/api/upload")
	if err != nil {
		return nil, err
	}
	ctx, cancel := a.galleryContext(30 * time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	client, err := a.galleryHTTP(30 * time.Second)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("上传失败：%w", err)
	}
	defer resp.Body.Close()
	var out struct {
		OK          bool   `json:"ok"`
		Error       string `json:"error"`
		ID          string `json:"id"`
		RevokeToken string `json:"revokeToken"`
		Profile     struct {
			Title string `json:"title"`
		} `json:"profile"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("设置库返回了无法解析的结果（HTTP %d）", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK || !out.OK {
		msg := strings.TrimSpace(out.Error)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("上传失败：%s", msg)
	}
	if !galleryIDPattern.MatchString(out.ID) || out.RevokeToken == "" {
		return nil, fmt.Errorf("设置库返回的分享信息不完整")
	}
	base, err := a.galleryURL()
	if err != nil {
		return nil, err
	}
	link := strings.TrimRight(base.String(), "/") + "/?snap=" + url.QueryEscape(out.ID)
	title := strings.TrimSpace(out.Profile.Title)
	if title == "" {
		title = share.Manifest.Name
	}
	rec := shareRecord{
		ID:           out.ID,
		URL:          link,
		Token:        out.RevokeToken,
		SnapshotPath: filepath.Clean(snapshotPath),
		SnapshotName: share.Manifest.Name,
		CreatedAt:    time.Now().UTC().Format(time.RFC3339),
	}
	info := &ShareInfo{ID: out.ID, URL: link, RevokeToken: out.RevokeToken, Title: title}
	if err := a.addShareRecord(rec); err != nil {
		// The upload succeeded; the token is still returned so the player can
		// save it manually, but this machine cannot revoke it later.
		a.logf("保存分享记录失败（%s）：%v", out.ID, err)
		info.Warning = "上传成功，但撤回记录没有保存；请立即保存撤回码"
	}
	return info, nil
}

// ImportFromLink fetches a .lvs from the gallery and adds it to the local
// library. Only this gallery's scheme/host is accepted; redirects to another
// host are refused so the client cannot be used as a generic downloader.
func (a *App) ImportFromLink(raw string) (SnapshotInfo, error) {
	targets, err := a.galleryDownloadURLs(raw)
	if err != nil {
		return SnapshotInfo{}, err
	}
	ctx, cancel := a.galleryContext(2 * time.Minute)
	defer cancel()
	client, err := a.galleryHTTP(2 * time.Minute)
	if err != nil {
		return SnapshotInfo{}, err
	}
	// A detail link may name an upload (/api/download/<id>) or a bundled
	// sample (/files/<id>.lvs). Try the upload API first, then the sample path;
	// only a 404 moves on to the fallback.
	var firstErr error
	for i, target := range targets {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return SnapshotInfo{}, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return SnapshotInfo{}, fmt.Errorf("下载失败：%w", err)
		}
		if resp.StatusCode != http.StatusOK {
			var out struct {
				Error string `json:"error"`
			}
			_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
			resp.Body.Close()
			msg := strings.TrimSpace(out.Error)
			if msg == "" {
				msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
			}
			attemptErr := fmt.Errorf("下载失败：%s", msg)
			if resp.StatusCode == http.StatusNotFound && i+1 < len(targets) {
				if firstErr == nil {
					firstErr = attemptErr
				}
				continue
			}
			// The detail link itself is the user's input; when neither the
			// upload nor the sample exists, report its "not found" first.
			if firstErr != nil && resp.StatusCode == http.StatusNotFound {
				return SnapshotInfo{}, firstErr
			}
			return SnapshotInfo{}, attemptErr
		}
		info, err := a.importGalleryResponse(resp)
		resp.Body.Close()
		if err != nil {
			return SnapshotInfo{}, err
		}
		return info, nil
	}
	if firstErr != nil {
		return SnapshotInfo{}, firstErr
	}
	return SnapshotInfo{}, fmt.Errorf("下载失败：没有可用的设置库链接")
}

// importGalleryResponse copies one successful download into a temp file and
// imports it. The caller owns resp.Body.
func (a *App) importGalleryResponse(resp *http.Response) (SnapshotInfo, error) {
	if resp.ContentLength > maxGalleryDownload {
		return SnapshotInfo{}, fmt.Errorf("快照超过 24MB，已拒绝")
	}
	tmp, err := os.CreateTemp("", "loadoutvault-link-*.lvs")
	if err != nil {
		return SnapshotInfo{}, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	written, err := io.Copy(tmp, io.LimitReader(resp.Body, maxGalleryDownload+1))
	if err != nil {
		tmp.Close()
		return SnapshotInfo{}, fmt.Errorf("下载失败：%w", err)
	}
	if written > maxGalleryDownload {
		tmp.Close()
		return SnapshotInfo{}, fmt.Errorf("快照超过 24MB，已拒绝")
	}
	if err := tmp.Close(); err != nil {
		return SnapshotInfo{}, err
	}
	return a.importSnapshotFile(tmpName)
}

// galleryDownloadURLs accepts a detail link (`/?snap=<id>`, which may be an
// upload or a bundled sample), a download link (`/api/download/<id>`), or a
// sample file (`/files/<name>.lvs`). Every accepted link must live on the
// configured gallery host, and every candidate is rebuilt from that origin so
// a crafted path or trailing slash cannot change the request.
func (a *App) galleryDownloadURLs(raw string) ([]string, error) {
	base, err := a.galleryURL()
	if err != nil {
		return nil, err
	}
	origin := strings.TrimRight(base.String(), "/")
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("请粘贴设置库链接")
	}
	if u.User != nil || u.Scheme != base.Scheme || !strings.EqualFold(u.Host, base.Host) {
		return nil, fmt.Errorf("只接受设置库域名（%s）的链接", base.Host)
	}
	switch {
	case u.Path == "" || u.Path == "/" || u.Path == "/index.html":
		id := u.Query().Get("snap")
		if !galleryIDPattern.MatchString(id) {
			return nil, fmt.Errorf("链接里没有有效的快照 ID（?snap=...）")
		}
		return []string{
			origin + "/api/download/" + url.PathEscape(id),
			origin + "/files/" + url.PathEscape(id) + ".lvs",
		}, nil
	case strings.HasPrefix(u.Path, "/api/download/"):
		id := strings.TrimPrefix(u.Path, "/api/download/")
		if !galleryIDPattern.MatchString(id) {
			return nil, fmt.Errorf("下载链接里的快照 ID 无效")
		}
		return []string{origin + "/api/download/" + url.PathEscape(id)}, nil
	case strings.HasPrefix(u.Path, "/files/"):
		name := path.Base(u.Path)
		if !galleryFilePattern.MatchString(name) {
			return nil, fmt.Errorf("示例快照文件名无效")
		}
		return []string{origin + "/files/" + url.PathEscape(name)}, nil
	default:
		return nil, fmt.Errorf("只接受设置库链接（?snap=... 或 .lvs 下载链接）")
	}
}

// RevokeSnapshotShare deletes the gallery copy uploaded from this snapshot.
func (a *App) RevokeSnapshotShare(snapshotPath string) error {
	rec, ok := a.shareForPath(snapshotPath)
	if !ok {
		return fmt.Errorf("这份快照没有上传记录")
	}
	endpoint, err := a.galleryEndpoint("/api/snapshots/" + url.PathEscape(rec.ID))
	if err != nil {
		return err
	}
	ctx, cancel := a.galleryContext(30 * time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Revoke-Token", rec.Token)
	client, err := a.galleryHTTP(30 * time.Second)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("撤回失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		// Distinguish "this upload is already gone" from "the site has no
		// delete route" (an older deployment or a wrong base). Only the former
		// may drop the local token; otherwise the record is the only way back.
		var out struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
		if !strings.Contains(out.Error, "快照不存在") {
			return fmt.Errorf("撤回失败：设置库没有删除端点，本地记录已保留")
		}
		// The public copy is already gone (revoked elsewhere, or the site was
		// cleaned). Drop the stale local record so the snapshot can be deleted
		// normally.
		if err := a.removeShareRecord(rec.ID); err != nil {
			return fmt.Errorf("设置库已无这份上传，但本地记录没有清除：%w", err)
		}
		return nil
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		var out struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
		msg := strings.TrimSpace(out.Error)
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("撤回失败：%s", msg)
	}
	if err := a.removeShareRecord(rec.ID); err != nil {
		return fmt.Errorf("设置库已删除，但本地分享记录没有清除：%w", err)
	}
	return nil
}
