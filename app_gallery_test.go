package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"loadout-vault/internal/lolcfg"
)

// The client shares a sanitized copy, remembers the revoke token locally, and
// can revoke or re-share through the same API. Import only accepts this
// gallery's host and never follows a redirect to another one.
func TestGalleryShareImportRevoke(t *testing.T) {
	app, _ := newTestInstall(t)
	original, err := app.CreateSnapshot("", "我的国服设置", SnapshotMeta{})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	inst, err := app.installInfo()
	if err != nil {
		t.Fatalf("installInfo: %v", err)
	}
	preApply, _, err := app.createPreApplySnapshot(inst, "回滚点")
	if err != nil {
		t.Fatalf("createPreApplySnapshot: %v", err)
	}

	var uploaded []byte
	var revokedToken string
	var revokedID string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		uploaded, err = io.ReadAll(file)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          true,
			"id":          "02test-abc",
			"revokeToken": "test-revoke-token",
			"profile":     map[string]any{"title": "我的国服设置"},
		})
	})
	mux.HandleFunc("/api/snapshots/02test-abc", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		revokedID = "02test-abc"
		revokedToken = r.Header.Get("X-Revoke-Token")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
	serveSnapshot := func(path string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			data, err := os.ReadFile(path)
			if err != nil {
				http.Error(w, "missing", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(data)
		}
	}
	mux.HandleFunc("/api/download/02test-abc", serveSnapshot(original.Path))
	mux.HandleFunc("/api/download/pre-apply", serveSnapshot(preApply))
	// A bundled sample lives under /files/; its detail link has no upload API
	// entry, so import must fall back to the sample path.
	mux.HandleFunc("/files/sample-1.lvs", serveSnapshot(original.Path))
	mux.HandleFunc("/api/download/redirect-me", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/steal", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	app.galleryBase = srv.URL

	info := app.ShareSnapshot(original.Path)
	if info.Failed {
		t.Fatalf("ShareSnapshot failed: %s", info.Message)
	}
	if info.ID != "02test-abc" || info.RevokeToken != "test-revoke-token" {
		t.Fatalf("share info = %+v", info)
	}
	if info.URL != srv.URL+"/?snap=02test-abc" {
		t.Fatalf("share URL = %q", info.URL)
	}
	tmp := filepath.Join(t.TempDir(), "uploaded.lvs")
	if err := os.WriteFile(tmp, uploaded, 0o644); err != nil {
		t.Fatal(err)
	}
	shared, err := lolcfg.LoadSnapshot(tmp)
	if err != nil {
		t.Fatalf("the uploaded archive does not load: %v", err)
	}
	if shared.Manifest.AccountID != "" || shared.Manifest.AccountName != "" {
		t.Fatalf("uploaded copy kept account identity: %+v", shared.Manifest)
	}
	if shared.Manifest.Kind != "" {
		t.Fatalf("uploaded copy kept local kind %q", shared.Manifest.Kind)
	}
	if len(shared.Files) != 3 {
		t.Fatalf("uploaded files = %d; want 3", len(shared.Files))
	}
	if shared.Manifest.Name != "我的国服设置" {
		t.Fatalf("uploaded name = %q", shared.Manifest.Name)
	}

	list, err := app.ListSnapshots()
	if err != nil {
		t.Fatal(err)
	}
	var sharedInfo *SnapshotInfo
	for i := range list {
		if samePath(list[i].Path, original.Path) {
			sharedInfo = &list[i]
		}
	}
	if sharedInfo == nil || !sharedInfo.Shared || sharedInfo.ShareURL != info.URL {
		t.Fatalf("list does not mark the share: %+v", sharedInfo)
	}

	// A second upload of the same snapshot is refused; a rollback point is
	// never uploadable.
	if second := app.ShareSnapshot(original.Path); !second.Failed || !strings.Contains(second.Message, "已经分享过") {
		t.Fatalf("duplicate share = %+v; want refusal", second)
	}
	if pre := app.ShareSnapshot(preApply); !pre.Failed || !strings.Contains(pre.Message, "回滚点不能上传") {
		t.Fatalf("pre-apply share = %+v; want refusal", pre)
	}
	// Deleting the local file while its public copy exists would orphan the
	// revoke code; make the user revoke first.
	if err := app.DeleteSnapshot(original.Path); err == nil || !strings.Contains(err.Error(), "先撤回") {
		t.Fatalf("DeleteSnapshot while shared = %v; want refusal", err)
	}

	// A 404 from a host without the delete route (an older deployment or a
	// wrong base) must keep the local token; only "快照不存在" may drop it.
	noDelete := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	app.galleryBase = noDelete.URL
	if err := app.RevokeSnapshotShare(original.Path); err == nil || !strings.Contains(err.Error(), "本地记录已保留") {
		t.Fatalf("revoke against a route-less host = %v; want a kept record", err)
	}
	if _, ok := app.shareForPath(original.Path); !ok {
		t.Fatal("a route-less 404 dropped the share record")
	}
	noDelete.Close()
	app.galleryBase = srv.URL

	// The revoke endpoint receives the stored token, and the local record is
	// removed only after the gallery confirms.
	if err := app.RevokeSnapshotShare(original.Path); err != nil {
		t.Fatalf("RevokeSnapshotShare: %v", err)
	}
	if revokedID != "02test-abc" || revokedToken != "test-revoke-token" {
		t.Fatalf("revoke request = id %q token %q", revokedID, revokedToken)
	}
	if _, ok := app.shareForPath(original.Path); ok {
		t.Fatal("share record survived a successful revoke")
	}
	if list, err := app.ListSnapshots(); err != nil {
		t.Fatal(err)
	} else {
		for _, snapshot := range list {
			if samePath(snapshot.Path, original.Path) && snapshot.Shared {
				t.Fatal("list still marks a revoked snapshot as shared")
			}
		}
	}

	// Import through the detail link; the local copy is sanitized and gets a
	// fresh path. A rollback-point source must not keep its local kind.
	imported, err := app.ImportFromLink(srv.URL + "/?snap=02test-abc")
	if err != nil {
		t.Fatalf("ImportFromLink detail link: %v", err)
	}
	if samePath(imported.Path, original.Path) {
		t.Fatal("import reused the source path")
	}
	if imported.Kind != "" {
		t.Fatalf("imported kind = %q; want empty", imported.Kind)
	}
	fromPreApply, err := app.ImportFromLink(srv.URL + "/api/download/pre-apply")
	if err != nil {
		t.Fatalf("ImportFromLink direct download: %v", err)
	}
	loaded, err := lolcfg.LoadSnapshot(fromPreApply.Path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Manifest.Kind != "" {
		t.Fatalf("imported rollback point kept kind %q", loaded.Manifest.Kind)
	}
	// A sample detail link has no upload API entry and must fall back to the
	// bundled /files/<id>.lvs path, which is exactly what the site's "copy
	// link" button produces.
	sample, err := app.ImportFromLink(srv.URL + "/?snap=sample-1")
	if err != nil {
		t.Fatalf("ImportFromLink sample detail link: %v", err)
	}
	if sample.Name == "" || samePath(sample.Path, original.Path) {
		t.Fatalf("sample import = %+v", sample)
	}

	// Foreign hosts and cross-host redirects are refused.
	if _, err := app.ImportFromLink("https://evil.example/?snap=02test-abc"); err == nil ||
		!strings.Contains(err.Error(), "设置库域名") {
		t.Fatalf("foreign host error = %v", err)
	}
	if _, err := app.ImportFromLink(srv.URL + "/api/download/redirect-me"); err == nil ||
		!strings.Contains(err.Error(), "跳转") {
		t.Fatalf("redirect error = %v", err)
	}
}

func TestCorruptSharesFileIsPreserved(t *testing.T) {
	app, _ := newTestInstall(t)
	corrupt := []byte("{not json")
	if err := os.MkdirAll(filepath.Dir(app.sharesPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app.sharesPath(), corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := app.sharesByPath(); len(got) != 0 {
		t.Fatalf("corrupt shares produced %d records", len(got))
	}
	backup, err := os.ReadFile(app.sharesPath() + ".corrupt")
	if err != nil {
		t.Fatalf("corrupt shares were not preserved: %v", err)
	}
	if string(backup) != string(corrupt) {
		t.Fatalf("preserved shares = %q; want %q", backup, corrupt)
	}
	// The next write starts a fresh file instead of overwriting the preserved
	// copy, so the old tokens remain recoverable by hand.
	if err := app.addShareRecord(shareRecord{ID: "x", Token: "t", SnapshotPath: "p"}); err != nil {
		t.Fatal(err)
	}
	if backup, err = os.ReadFile(app.sharesPath() + ".corrupt"); err != nil || string(backup) != string(corrupt) {
		t.Fatalf("preserved copy changed after a write: %q, %v", backup, err)
	}
	// A second, different corruption must not overwrite the first backup.
	second := []byte("{different")
	if err := os.WriteFile(app.sharesPath(), second, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := app.sharesByPath(); len(got) != 0 {
		t.Fatalf("second corrupt shares produced %d records", len(got))
	}
	matches, err := filepath.Glob(app.sharesPath() + ".corrupt-*")
	if err != nil || len(matches) != 1 {
		t.Fatalf("timestamped corrupt backups = %v, %v; want one", matches, err)
	}
	if payload, err := os.ReadFile(matches[0]); err != nil || string(payload) != string(second) {
		t.Fatalf("timestamped backup = %q, %v; want %q", payload, err, second)
	}
	if backup, err := os.ReadFile(app.sharesPath() + ".corrupt"); err != nil || string(backup) != string(corrupt) {
		t.Fatalf("first corrupt backup was overwritten: %q, %v", backup, err)
	}
}

func TestLocalStateReportsCorruptShares(t *testing.T) {
	app, _ := newTestInstall(t)
	if info := app.LocalState(); info.SharesCorrupt || info.SharesBackup != "" {
		t.Fatalf("fresh local state = %+v; want no warning", info)
	}
	if err := os.MkdirAll(filepath.Dir(app.sharesPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app.sharesPath(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	info := app.LocalState()
	if !info.SharesCorrupt || info.SharesBackup == "" {
		t.Fatalf("corrupt local state = %+v; want a visible warning", info)
	}
	if _, err := os.Stat(info.SharesBackup); err != nil {
		t.Fatalf("reported backup does not exist: %v", err)
	}
	// Moving the preserved file away is how the player clears the warning.
	if err := os.Remove(info.SharesBackup); err != nil {
		t.Fatal(err)
	}
	if info := app.LocalState(); info.SharesCorrupt {
		t.Fatalf("warning survived after the backup was removed: %+v", info)
	}
}

func TestGalleryLinkParsing(t *testing.T) {
	app := NewApp()
	app.galleryBase = "https://loadout-vault.pages.dev"
	cases := []struct {
		raw  string
		want []string
		ok   bool
	}{
		{
			"https://loadout-vault.pages.dev/?snap=02abc-def",
			[]string{
				"https://loadout-vault.pages.dev/api/download/02abc-def",
				"https://loadout-vault.pages.dev/files/02abc-def.lvs",
			},
			true,
		},
		{
			"https://loadout-vault.pages.dev/api/download/02abc-def",
			[]string{"https://loadout-vault.pages.dev/api/download/02abc-def"},
			true,
		},
		{
			"https://loadout-vault.pages.dev/files/mid-55.lvs",
			[]string{"https://loadout-vault.pages.dev/files/mid-55.lvs"},
			true,
		},
		{
			// A trailing slash is dropped when the URL is rebuilt.
			"https://loadout-vault.pages.dev/files/mid-55.lvs/",
			[]string{"https://loadout-vault.pages.dev/files/mid-55.lvs"},
			true,
		},
		{"http://loadout-vault.pages.dev/?snap=02abc-def", nil, false},
		{"https://evil.example/?snap=02abc-def", nil, false},
		{"https://loadout-vault.pages.dev/?snap=../etc", nil, false},
		{"https://loadout-vault.pages.dev/files/foo.lvs@evil.example/", nil, false},
		{"https://loadout-vault.pages.dev/admin", nil, false},
	}
	for _, tc := range cases {
		got, err := app.galleryDownloadURLs(tc.raw)
		if tc.ok {
			if err != nil || strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Fatalf("%q: got %q, %v; want %q", tc.raw, got, err, tc.want)
			}
		} else if err == nil {
			t.Fatalf("%q: accepted %q; want refusal", tc.raw, got)
		}
	}
}
