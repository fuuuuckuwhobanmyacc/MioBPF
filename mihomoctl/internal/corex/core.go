// Package corex manages the pinned mihomo arm64 eBPF core: status, manual
// update with validation, automatic rollback, and explicit rollback.
package corex

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mihomoctl/internal/configx"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/httpc"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
	"mihomoctl/internal/redact"
	"mihomoctl/internal/store"
	"mihomoctl/internal/txn"
)

const (
	PinnedVersion   = "alpha-smart-319c9cd-ebpf"
	PinnedCommit    = "319c9cd033d54082e13a4e715ba4448e9f336470"
	PinnedSHA256    = "d4057220d9770b936201a4c28ea2101d57372570f56f7df92d1057b3d21acc19"
	PinnedSourceURL = "https://github.com/liuran001/mihomo/releases/download/Prerelease-Alpha/mihomo-android-arm64-v8-alpha-smart-319c9cd-ebpf.gz"
)

type Record struct {
	Source      string `json:"source,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Version     string `json:"version,omitempty"`
	Size        int64  `json:"size,omitempty"`
	InstalledAt string `json:"installed_at,omitempty"`
}

type Meta struct {
	Schema   int      `json:"schema"`
	Current  *Record  `json:"current,omitempty"`
	Previous *Record  `json:"previous,omitempty"`
	History  []Record `json:"history,omitempty"`
}

type Status struct {
	Path          string `json:"path"`
	SHA256        string `json:"sha256,omitempty"`
	Version       string `json:"version,omitempty"`
	PinnedVersion string `json:"pinned_version"`
	PinnedSHA256  string `json:"pinned_sha256"`
	MatchesPin    bool   `json:"matches_pin"`
	BackupPresent bool   `json:"backup_present"`
	BackupSHA256  string `json:"backup_sha256,omitempty"`
	Running       bool   `json:"running"`
	Meta          *Meta  `json:"meta,omitempty"`
	MetaError     string `json:"meta_error,omitempty"`
}

func LoadMeta(p paths.Paths) (*Meta, error) {
	m := &Meta{Schema: 1}
	data, err := os.ReadFile(p.CoreMeta())
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, err
	}
	m.Schema = 1
	return m, nil
}

func SaveMeta(p paths.Paths, m *Meta) error {
	return store.WriteJSON(p.CoreMeta(), m, 0o600)
}

// VerifyELFArm64 checks the ELF header identifies AArch64 (arm64-v8a).
func VerifyELFArm64(data []byte) error {
	if len(data) < 64 {
		return errs.New(errs.CodeValidate, "core binary is too small to be an ELF executable")
	}
	if data[0] != 0x7f || data[1] != 'E' || data[2] != 'L' || data[3] != 'F' {
		return errs.New(errs.CodeValidate, "core binary is not an ELF executable")
	}
	if data[4] != 2 {
		return errs.New(errs.CodeValidate, "core binary is not 64-bit ELF")
	}
	if data[5] != 1 {
		return errs.New(errs.CodeValidate, "core binary is not little-endian ELF")
	}
	machine := uint16(data[18]) | uint16(data[19])<<8
	if machine != 0xB7 {
		return errs.New(errs.CodeValidate, "core binary ELF machine is 0x%X, expected 0xB7 (AArch64/arm64-v8a)", machine)
	}
	return nil
}

func StatusOf(p paths.Paths) *Status {
	st := &Status{
		Path:          p.CoreBin,
		PinnedVersion: PinnedVersion,
		PinnedSHA256:  PinnedSHA256,
	}
	if sha, err := fsx.SHA256File(p.CoreBin); err == nil {
		st.SHA256 = sha
		st.MatchesPin = strings.EqualFold(sha, PinnedSHA256)
		st.Version = configx.CoreVersion(p.CoreBin)
	}
	if fsx.Exists(p.CoreBak()) {
		st.BackupPresent = true
		st.BackupSHA256, _ = fsx.SHA256File(p.CoreBak())
	}
	st.Running, _ = proc.IsRunning(p)
	st.Meta, _ = LoadMeta(p)
	return st
}

type UpdateOptions struct {
	Source  string
	SHA256  string
	Timeout time.Duration
}

type UpdateResult struct {
	OK          bool   `json:"ok"`
	Version     string `json:"version,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
	PreviousSHA string `json:"previous_sha256,omitempty"`
	BackupPath  string `json:"backup_path,omitempty"`
	RolledBack  bool   `json:"rolled_back,omitempty"`
	Running     bool   `json:"running"`
	Message     string `json:"message,omitempty"`
}

func downloadToFile(p paths.Paths, src string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	dir := filepath.Join(p.DataDir, "runtime")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".core-download-*.tmp")
	if err != nil {
		return "", errs.Wrap(errs.CodeInternal, err, "create download temp file")
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
		if rerr != nil {
			_ = tmp.Close()
			return "", errs.Wrap(errs.CodeUsage, rerr, "invalid core URL")
		}
		req.Header.Set("User-Agent", "mihomoctl/1.0")
		resp, derr := httpc.Client(timeout).Do(req)
		if derr != nil {
			_ = tmp.Close()
			return "", errs.Wrap(errs.CodeFetch, derr, "download core")
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = tmp.Close()
			return "", errs.New(errs.CodeFetch, "core server returned HTTP %d", resp.StatusCode)
		}
		const maxSize = 300 << 20
		n, cerr := io.Copy(tmp, io.LimitReader(resp.Body, maxSize+1))
		if cerr != nil {
			_ = tmp.Close()
			return "", errs.Wrap(errs.CodeFetch, cerr, "download core body")
		}
		if n > maxSize {
			_ = tmp.Close()
			return "", errs.New(errs.CodeFetch, "core download exceeds %d bytes", maxSize)
		}
	} else {
		local := strings.TrimPrefix(src, "file://")
		if strings.Contains(local, "://") {
			_ = tmp.Close()
			return "", errs.New(errs.CodeUsage, "unsupported core source scheme (use http/https or a local path)")
		}
		in, oerr := os.Open(local)
		if oerr != nil {
			_ = tmp.Close()
			return "", errs.Wrap(errs.CodeNotFound, oerr, "open local core file")
		}
		_, cerr := io.Copy(tmp, io.LimitReader(in, 300<<20))
		_ = in.Close()
		if cerr != nil {
			_ = tmp.Close()
			return "", errs.Wrap(errs.CodeFetch, cerr, "copy local core file")
		}
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}

	// Transparently gunzip .gz payloads (detected by magic, not extension).
	f, err := os.Open(tmpPath)
	if err != nil {
		return "", err
	}
	head := make([]byte, 2)
	_, _ = io.ReadFull(f, head)
	_, _ = f.Seek(0, io.SeekStart)
	if head[0] == 0x1f && head[1] == 0x8b {
		zr, zerr := gzip.NewReader(f)
		if zerr != nil {
			_ = f.Close()
			return "", errs.Wrap(errs.CodeValidate, zerr, "core payload claims gzip but cannot be decoded")
		}
		out, oerr := os.CreateTemp(dir, ".core-unpacked-*.tmp")
		if oerr != nil {
			_ = zr.Close()
			_ = f.Close()
			return "", oerr
		}
		outPath := out.Name()
		_, cpErr := io.Copy(out, io.LimitReader(zr, 300<<20))
		closeErr := out.Close()
		_ = zr.Close()
		_ = f.Close()
		if cpErr != nil || closeErr != nil {
			_ = os.Remove(outPath)
			// Preserve the original error if any.
			if cpErr == nil {
				cpErr = closeErr
			}
			return "", errs.Wrap(errs.CodeValidate, cpErr, "gunzip core payload")
		}
		_ = os.Remove(tmpPath)
		ok = true
		return outPath, nil
	}
	_ = f.Close()
	ok = true
	return tmpPath, nil
}

// Update installs a new core binary after ELF/SHA/config validation and
// restarts the core with automatic rollback to mihomo.bak on failure.
func Update(p paths.Paths, opts UpdateOptions) (*UpdateResult, error) {
	if err := p.EnsureDataDirs(); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "create data dirs")
	}
	if !fsx.Exists(p.CoreBin) {
		return nil, errs.New(errs.CodeNotFound, "current core binary not found at %s", p.CoreBin)
	}
	if !fsx.Exists(p.RuntimeConfig()) {
		b, berr := configx.Build(p)
		if berr != nil {
			return nil, berr
		}
		if cerr := configx.Commit(p, b); cerr != nil {
			return nil, cerr
		}
	}

	// Snapshot state BEFORE the lock-free download/validation window. The
	// lock section below re-reads both and short-circuits on any change, so a
	// concurrent update can never be overwritten by a stale download.
	oldSHA, _ := fsx.SHA256File(p.CoreBin)
	cfgSHA, cfgErr := fsx.SHA256File(p.RuntimeConfig())
	if cfgErr != nil {
		return nil, errs.Wrap(errs.CodeInternal, cfgErr, "hash runtime config")
	}
	res := &UpdateResult{BackupPath: p.CoreBak(), PreviousSHA: oldSHA}
	src := strings.TrimSpace(opts.Source)
	if src == "" {
		src = PinnedSourceURL
	}
	tmpPath, derr := downloadToFile(p, src, opts.Timeout)
	if derr != nil {
		res.Message = redact.String(derr.Error())
		return res, derr
	}
	defer os.Remove(tmpPath)

	st, serr := os.Stat(tmpPath)
	if serr != nil {
		return nil, errs.Wrap(errs.CodeInternal, serr, "stat downloaded core")
	}
	if verr := verifyELFArm64File(tmpPath); verr != nil {
		res.Message = verr.Error()
		return res, verr
	}
	gotSHA, herr := fsx.SHA256File(tmpPath)
	if herr != nil {
		return nil, errs.Wrap(errs.CodeInternal, herr, "hash downloaded core")
	}
	if opts.SHA256 != "" && !strings.EqualFold(strings.TrimSpace(opts.SHA256), gotSHA) {
		e := errs.New(errs.CodeValidate, "sha256 mismatch: expected %s, got %s", opts.SHA256, gotSHA)
		res.Message = e.Error()
		return res, e
	}
	res.SHA256 = gotSHA
	res.Bytes = st.Size()

	// Validate the new binary against the current runtime config before replacing.
	if err := os.Chmod(tmpPath, 0o700); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "chmod downloaded core")
	}
	if _, verr := configx.ValidateConfig(tmpPath, p.DataDir, p.RuntimeConfig()); verr != nil {
		res.Message = "new core rejected current runtime/config.yaml; existing core untouched"
		return res, verr
	}
	newVersion := configx.CoreVersion(tmpPath)

	// ---- lock section: re-check state, then replace/rollback/restart ----
	lock, err := fsx.AcquireLock(p.LockFile())
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "acquire CLI lock")
	}
	defer lock.Release()

	// Re-read both snapshots inside the lock: if another command changed the
	// core or runtime config during download/validation, abort without writing
	// so a stale download cannot overwrite a newer version.
	if curSHA, _ := fsx.SHA256File(p.CoreBin); curSHA != oldSHA {
		res.Message = "core binary changed during update; aborting to avoid overwriting a newer version"
		return res, errs.New("conflict", "%s", res.Message)
	}
	if curCfg, _ := fsx.SHA256File(p.RuntimeConfig()); curCfg != cfgSHA {
		res.Message = "runtime config changed during update; aborting to avoid validating against a stale config"
		return res, errs.New("conflict", "%s", res.Message)
	}
	wasRunning, _ := proc.IsRunning(p)

	// Snapshot core files on disk: the two ~70 MB binaries must not be read
	// into memory just to recover from a failed update.
	snap, snapErr := txn.CaptureDisk(p.CoreBin, p.CoreBak(), p.CoreMeta())
	if snapErr != nil {
		return nil, errs.Wrap(errs.CodeInternal, snapErr, "snapshot core files")
	}
	defer snap.Close()
	restored := false
	restoreOnce := func() {
		if !restored {
			_ = snap.Restore()
			restored = true
		}
	}
	defer func() {
		if !res.OK {
			restoreOnce()
		}
	}()

	// Backup old core then atomically install the new one (streaming, never silent nil).
	if err := copyFileAtomic(p.CoreBin, p.CoreBak(), 0o755); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "backup core to mihomo.bak")
	}
	if err := copyFileAtomic(tmpPath, p.CoreBin, 0o755); err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "replace core binary")
	}
	oldMeta, _ := LoadMeta(p)
	newMeta := &Meta{Schema: 1}
	if oldMeta != nil {
		newMeta.Previous = oldMeta.Current
		newMeta.History = append([]Record{}, oldMeta.History...)
		if oldMeta.Current == nil && oldSHA != "" {
			newMeta.Previous = &Record{SHA256: oldSHA}
		}
	}
	rec := Record{
		Source:      redact.String(src),
		SHA256:      gotSHA,
		Version:     newVersion,
		Size:        st.Size(),
		InstalledAt: time.Now().UTC().Format(time.RFC3339),
	}
	newMeta.Current = &rec
	newMeta.History = append(newMeta.History, rec)
	if len(newMeta.History) > 20 {
		newMeta.History = newMeta.History[len(newMeta.History)-20:]
	}
	_ = SaveMeta(p, newMeta)

	restartErr := func() error {
		if wasRunning {
			if _, serr := proc.Stop(p); serr != nil {
				return serr
			}
		}
		_, serr := proc.Start(p, proc.StartOptions{Timeout: 15 * time.Second, AllowRollback: true, SkipMerge: true})
		return serr
	}()
	if restartErr != nil {
		// Roll back core & metadata, then restore connectivity with the old core.
		restoreOnce()
		_, rerr := proc.Start(p, proc.StartOptions{Timeout: 15 * time.Second, AllowRollback: true, SkipMerge: true})
		res.RolledBack = true
		res.OK = false
		if rerr != nil {
			res.Message = "new core failed AND rollback restart failed: " + redact.String(restartErr.Error()) + " / " + redact.String(rerr.Error())
			return res, errs.New("core_update_failed", "%s", res.Message)
		}
		res.Message = "new core failed health check; rolled back to mihomo.bak and restarted old core: " + redact.String(restartErr.Error())
		return res, errs.New("core_update_failed", "%s", res.Message)
	}
	res.OK = true
	res.Version = newVersion
	res.Running = true
	res.Message = "core updated and restarted"
	return res, nil
}

func verifyELFArm64File(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var hdr [64]byte
	n, err := io.ReadFull(f, hdr[:])
	if err != nil {
		if n < len(hdr) && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
			return errs.New(errs.CodeValidate, "core binary is too small to be an ELF executable")
		}
		return errs.Wrap(errs.CodeInternal, err, "read core ELF header")
	}
	return VerifyELFArm64(hdr[:])
}

// copyFileAtomic streams src into a temp file next to dst and renames it into
// place. Errors are never swallowed: callers must not silently install or
// back up a truncated/empty file.
func copyFileAtomic(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Rollback restores bin/mihomo.bak over bin/mihomo and restarts the core.
func Rollback(p paths.Paths) (*UpdateResult, error) {
	lock, err := fsx.AcquireLock(p.LockFile())
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternal, err, "acquire CLI lock")
	}
	defer lock.Release()
	res := &UpdateResult{BackupPath: p.CoreBak()}
	if !fsx.Exists(p.CoreBak()) {
		e := errs.New(errs.CodeNotFound, "no core backup at %s", p.CoreBak())
		res.Message = e.Error()
		return res, e
	}
	bakStat, err := os.Stat(p.CoreBak())
	if err != nil {
		return res, errs.Wrap(errs.CodeInternal, err, "stat core backup")
	}
	if verr := verifyELFArm64File(p.CoreBak()); verr != nil {
		res.Message = verr.Error()
		return res, verr
	}
	bakSHA, err := fsx.SHA256File(p.CoreBak())
	if err != nil {
		return res, errs.Wrap(errs.CodeInternal, err, "hash core backup")
	}
	wasRunning, _ := proc.IsRunning(p)
	snap, snapErr := txn.CaptureDisk(p.CoreBin, p.CoreBak(), p.CoreMeta())
	if snapErr != nil {
		return res, errs.Wrap(errs.CodeInternal, snapErr, "snapshot core files")
	}
	defer snap.Close()
	restored := false
	restoreOnce := func() {
		if !restored {
			_ = snap.Restore()
			restored = true
		}
	}
	defer func() {
		if !res.OK {
			restoreOnce()
		}
	}()
	if err := copyFileAtomic(p.CoreBak(), p.CoreBin, 0o755); err != nil {
		return res, errs.Wrap(errs.CodeInternal, err, "restore core from backup")
	}
	if prev := snap.SavedPath(p.CoreBin); prev != "" {
		if err := copyFileAtomic(prev, p.CoreBak(), 0o755); err != nil {
			return res, errs.Wrap(errs.CodeInternal, err, "swap previous core into mihomo.bak")
		}
	}
	if wasRunning {
		_, _ = proc.Stop(p)
	}
	if _, serr := proc.Start(p, proc.StartOptions{Timeout: 15 * time.Second, AllowRollback: true, SkipMerge: true}); serr != nil {
		restoreOnce()
		_, _ = proc.Start(p, proc.StartOptions{Timeout: 15 * time.Second, AllowRollback: true, SkipMerge: true})
		res.RolledBack = true
		res.Message = "rollback binary failed health check; previous binary restored: " + redact.String(serr.Error())
		return res, errs.New("core_rollback_failed", "%s", res.Message)
	}
	res.OK = true
	res.SHA256 = bakSHA
	res.Version = configx.CoreVersion(p.CoreBin)
	res.Bytes = bakStat.Size()
	res.Running = true
	res.Message = "core rolled back and restarted"
	if meta, merr := LoadMeta(p); merr == nil {
		newMeta := &Meta{Schema: 1, Previous: meta.Current, History: append([]Record{}, meta.History...)}
		rec := Record{Source: "rollback:bin/mihomo.bak", SHA256: res.SHA256, Version: res.Version, Size: res.Bytes, InstalledAt: time.Now().UTC().Format(time.RFC3339)}
		newMeta.Current = &rec
		newMeta.History = append(newMeta.History, rec)
		if len(newMeta.History) > 20 {
			newMeta.History = newMeta.History[len(newMeta.History)-20:]
		}
		_ = SaveMeta(p, newMeta)
	}
	return res, nil
}
