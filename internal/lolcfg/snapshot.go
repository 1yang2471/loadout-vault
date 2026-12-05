package lolcfg

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const snapshotFormatVersion = 1

// Guard against zip bombs and absurd snapshots from untrusted sources.
const (
	maxSnapshotFiles    = 64
	maxSnapshotBytes    = 32 << 20
	maxSnapshotFileSize = 64 << 20
	maxManifestBytes    = 256 << 10
)

type SnapshotOptions struct {
	// Context is optional metadata about the machine the snapshot was taken
	// on. It is never written back to the client; it only makes the numbers
	// meaningful to whoever reads the snapshot.
	Context *SnapshotContext
	// Platform is the server the account belongs to (e.g. HN1). Region above
	// is only the client family, so this is what tells 艾欧尼亚 from 黑色玫瑰.
	Platform string
	// Role is the position the player tuned this for. Free text on purpose:
	// players use their own vocabulary, so no fixed list is enforced.
	Role string
}

// SnapshotContext records the out-of-game half of mouse feel. The client stores
// a relative sensitivity, so a bare "55" cannot be reproduced without the DPI
// it was tuned against. The Windows pointer speed is recorded as environment
// information only: a 2026-12-04 measurement showed the game never changes it,
// in or out of a match, so it does not affect in-game aiming.
type SnapshotContext struct {
	DPI            int             `json:"dpi,omitempty"`
	Mouse          string          `json:"mouse,omitempty"`
	OSPointerSpeed int             `json:"osPointerSpeed,omitempty"`
	OSAccel        *bool           `json:"osAccel,omitempty"`
	Desktop        *DesktopContext `json:"desktop,omitempty"`
}

// DesktopContext records the primary display environment. Like the rest of
// SnapshotContext it is reference data: it is never restored.
type DesktopContext struct {
	Width        int `json:"width,omitempty"`
	Height       int `json:"height,omitempty"`
	RefreshHz    int `json:"refreshHz,omitempty"`
	ScalePercent int `json:"scalePercent,omitempty"`
}

// Empty reports whether the context carries no reference data at all.
func (c SnapshotContext) Empty() bool {
	return c.DPI == 0 && c.Mouse == "" && c.OSPointerSpeed == 0 && c.OSAccel == nil && c.Desktop == nil
}

type FileMeta struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type Manifest struct {
	FormatVersion int       `json:"formatVersion"`
	Name          string    `json:"name,omitempty"`
	AccountID     string    `json:"accountId,omitempty"`
	AccountName   string    `json:"accountName,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	Region        string    `json:"region"`
	Platform      string    `json:"platform,omitempty"`
	Role          string    `json:"role,omitempty"`
	// Kind is a local-only marker, currently "pre-apply" for the automatic
	// rollback point. The gallery drops it; older readers ignore it.
	Kind       string           `json:"kind,omitempty"`
	CfgVersion string           `json:"cfgVersion"`
	Resolution string           `json:"resolution"`
	Context    *SnapshotContext `json:"context,omitempty"`
	Files      []FileMeta       `json:"files"`
}

type Snapshot struct {
	Manifest Manifest
	Files    map[string][]byte
}

// FileSet returns the snapshot's settings as a merge input.
func (s *Snapshot) FileSet() FileSet {
	return FileSet{
		GameCFG:   s.Files[FileGameCFG],
		InputINI:  s.Files[FileInputINI],
		Persisted: s.Files[FilePersisted],
	}
}

// CreateSnapshot reads the core settings files from configDir.
// LeagueClientSettings.yaml is deliberately never captured: it contains an
// accountId and is not a portable setting.
func CreateSnapshot(configDir, region string, opts SnapshotOptions) (*Snapshot, error) {
	files := map[string][]byte{}
	required := []string{FileGameCFG, FilePersisted}
	for _, name := range required {
		data, err := os.ReadFile(filepath.Join(configDir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		files[name] = data
	}
	optional := []string{FileInputINI}
	for _, name := range optional {
		data, err := os.ReadFile(filepath.Join(configDir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		files[name] = data
	}
	// A half-written file (the client may still be writing it) or an empty
	// one would produce a snapshot that can never apply; reject it here.
	if err := validateCoreFiles(files); err != nil {
		return nil, err
	}

	m := Manifest{
		FormatVersion: snapshotFormatVersion,
		CreatedAt:     time.Now().UTC(),
		Region:        region,
		Platform:      opts.Platform,
		Role:          opts.Role,
		Context:       opts.Context,
	}
	if ini, err := ParseINI(files[FileGameCFG]); err == nil {
		m.CfgVersion, _ = ini.Get("General", "CfgVersion")
		h, _ := ini.Get("General", "Height")
		w, _ := ini.Get("General", "Width")
		if h != "" && w != "" {
			m.Resolution = w + "x" + h
		}
	}
	for _, name := range sortedFileNames(files) {
		sum := sha256.Sum256(files[name])
		m.Files = append(m.Files, FileMeta{Name: name, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(files[name]))})
	}
	return &Snapshot{Manifest: m, Files: files}, nil
}

// Encode returns the snapshot as a .lvs archive in memory. The gallery upload
// uses it so the share copy never has to touch the disk.
func (s *Snapshot) Encode() ([]byte, error) {
	var buf bytes.Buffer
	if err := s.encode(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *Snapshot) encode(w io.Writer) error {
	zw := zip.NewWriter(w)
	mw, err := zw.Create("manifest.json")
	if err != nil {
		return err
	}
	manifest, err := json.MarshalIndent(s.Manifest, "", "    ")
	if err != nil {
		return err
	}
	if _, err := mw.Write(append(manifest, '\n')); err != nil {
		return err
	}
	for _, name := range sortedFileNames(s.Files) {
		fw, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := fw.Write(s.Files[name]); err != nil {
			return err
		}
	}
	return zw.Close()
}

func (s *Snapshot) Save(path string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".loadoutvault-*.lvs")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if err := s.encode(tmp); err != nil {
		tmp.Close()
		return err
	}
	// Flush before rename: otherwise a power loss can leave a renamed snapshot
	// with empty or partial content on disk. Same contract as writeFileAtomic.
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func LoadSnapshot(path string) (*Snapshot, error) {
	if err := checkSnapshotFileSize(path); err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()

	manifest, err := readManifest(&zr.Reader)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	var total int64
	for _, zf := range zr.File {
		name := filepath.ToSlash(zf.Name)
		if name == "manifest.json" {
			continue
		}
		if strings.Contains(name, "..") || strings.HasPrefix(name, "/") {
			return nil, fmt.Errorf("unsafe path in snapshot: %q", name)
		}
		switch name {
		case FileGameCFG, FileInputINI, FilePersisted:
		default:
			return nil, fmt.Errorf("snapshot contains unsupported file %q", name)
		}
		if _, dup := files[name]; dup {
			return nil, fmt.Errorf("duplicate file in snapshot: %q", name)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, maxSnapshotBytes+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > maxSnapshotBytes {
			return nil, fmt.Errorf("snapshot file %q is too large", name)
		}
		total += int64(len(data))
		if total > maxSnapshotBytes {
			return nil, fmt.Errorf("snapshot is too large")
		}
		files[name] = data
	}
	listed := map[string]bool{}
	for _, fm := range manifest.Files {
		data, ok := files[fm.Name]
		if !ok {
			return nil, fmt.Errorf("manifest lists missing file %q", fm.Name)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != fm.SHA256 {
			return nil, fmt.Errorf("checksum mismatch for %q", fm.Name)
		}
		if int64(len(data)) != fm.Size {
			return nil, fmt.Errorf("size mismatch for %q", fm.Name)
		}
		listed[fm.Name] = true
	}
	for name := range files {
		if !listed[name] {
			return nil, fmt.Errorf("snapshot contains unlisted file %q", name)
		}
	}
	// Without usable core files the merge would silently produce an empty plan,
	// so reject the snapshot instead of loading one that can never apply.
	if err := validateCoreFiles(files); err != nil {
		return nil, err
	}
	return &Snapshot{Manifest: manifest, Files: files}, nil
}

// validateCoreFiles rejects snapshots whose settings files are missing, empty
// or structurally broken. game.cfg and PersistedSettings.json are required;
// input.ini is optional because not every install has one, but when it is
// present it must not be empty either.
func validateCoreFiles(files map[string][]byte) error {
	for _, name := range []string{FileGameCFG, FilePersisted} {
		if _, ok := files[name]; !ok {
			return fmt.Errorf("快照缺少核心文件 %q", name)
		}
	}
	for _, name := range []string{FileGameCFG, FileInputINI, FilePersisted} {
		data, ok := files[name]
		if !ok {
			continue
		}
		if len(bytes.TrimSpace(data)) == 0 {
			return fmt.Errorf("核心文件 %s 为空，快照可能不完整", name)
		}
		switch name {
		case FileGameCFG:
			if !hasINISection(data) {
				return fmt.Errorf("核心文件 %s 不含任何 [section] 行，不是有效的配置文件", name)
			}
		case FilePersisted:
			if _, err := ParsePersisted(data); err != nil {
				return fmt.Errorf("核心文件 %s 不是合法的 JSON 对象（客户端可能正在写入）: %w", name, err)
			}
		}
	}
	return nil
}

// hasINISection reports whether data contains at least one non-empty
// [section] line. It tolerates a UTF-8 BOM and trailing inline comments.
func hasINISection(data []byte) bool {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	// Scan bytes instead of strings.Split: a 32MB file of newlines would
	// otherwise allocate tens of millions of string headers before the
	// first section line.
	for len(data) > 0 {
		nl := bytes.IndexByte(data, '\n')
		var line []byte
		if nl < 0 {
			line = data
			data = nil
		} else {
			line = data[:nl]
			data = data[nl+1:]
		}
		line = bytes.TrimSpace(line)
		if len(line) > 1 && line[0] == '[' {
			if end := bytes.IndexByte(line, ']'); end > 1 {
				return true
			}
		}
	}
	return false
}

// LoadManifest reads only manifest.json. The snapshot library uses it so one
// damaged file cannot make the whole list disappear, and listing does not pay
// for hashing every settings file.
func LoadManifest(path string) (*Manifest, error) {
	if err := checkSnapshotFileSize(path); err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	manifest, err := readManifest(&zr.Reader)
	if err != nil {
		return nil, err
	}
	return &manifest, nil
}

func checkSnapshotFileSize(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() > maxSnapshotFileSize {
		return fmt.Errorf("snapshot file is too large")
	}
	return nil
}

func readManifest(zr *zip.Reader) (Manifest, error) {
	var manifest Manifest
	haveManifest := false
	if len(zr.File) > maxSnapshotFiles {
		return manifest, fmt.Errorf("snapshot has too many files (%d)", len(zr.File))
	}
	for _, zf := range zr.File {
		if filepath.ToSlash(zf.Name) != "manifest.json" {
			continue
		}
		if haveManifest {
			return manifest, fmt.Errorf("duplicate manifest.json in snapshot")
		}
		rc, err := zf.Open()
		if err != nil {
			return manifest, err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, maxManifestBytes+1))
		rc.Close()
		if err != nil {
			return manifest, err
		}
		if int64(len(raw)) > maxManifestBytes {
			return manifest, fmt.Errorf("snapshot manifest is too large")
		}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return manifest, fmt.Errorf("manifest: %w", err)
		}
		haveManifest = true
	}
	if !haveManifest {
		return manifest, fmt.Errorf("snapshot has no manifest.json")
	}
	if manifest.FormatVersion != snapshotFormatVersion {
		return manifest, fmt.Errorf("unsupported snapshot format %d (this build reads %d)", manifest.FormatVersion, snapshotFormatVersion)
	}
	return manifest, nil
}

func sortedFileNames(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
