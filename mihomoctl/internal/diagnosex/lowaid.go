// Task #023 (v3): the diagnostic low-AID snapshot. `mihomoctl diagnose`
// additionally writes logs/low_aid_snapshot.json — the platform AIDs
// (<10000) that actually exist on the device with a uid→pkg/comm mapping —
// so support can see the low-AID segment without adb. The snapshot is a
// local file only (no upload path), and every failure degrades to a visible
// status/reason field instead of blocking the diagnose bundle.
package diagnosex

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"mihomoctl/internal/apppolicy"
	"mihomoctl/internal/errs"
	"mihomoctl/internal/fsx"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/redact"
)

// lowAIDAIDBound is the platform-AID boundary used by the v3 critical-AID
// definition (apppolicy.CriticalSystemAIDs / CriticalDRMOTASubstrings): a
// platform AID is any user-0 UID below 10000. The snapshot reports which of
// those UIDs actually exist on the device — it is an existence report, not
// the policy exclusion set (the policy excludes the fixed critical set plus
// DRM/OTA matches; everything else below 10000 follows normal UID policy).
const lowAIDAIDBound = 10000

// DeviceField is one honest device-identity field: ok with a value, or
// missing with the reason it could not be read. Never guessed.
type DeviceField struct {
	Status string `json:"status"` // ok | missing
	Value  string `json:"value,omitempty"`
	Detail string `json:"detail,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// LowAIDEntry is one existing platform AID. Pkgs comes from the package
// table (shared UIDs list every package); Comms comes from a /proc scan of
// running processes. Either may be empty, and an empty field always carries
// an explicit reason — nothing is inferred.
type LowAIDEntry struct {
	UID               uint32   `json:"uid"`
	Pkgs              []string `json:"pkgs,omitempty"`
	Comms             []string `json:"comms,omitempty"`
	PkgMissingReason  string   `json:"pkg_missing_reason,omitempty"`
	CommMissingReason string   `json:"comm_missing_reason,omitempty"`
}

// LowAIDSnapshot is the on-disk diagnostic artifact (logs/low_aid_snapshot.json).
type LowAIDSnapshot struct {
	GeneratedAt   string        `json:"generated_at"`
	Status        string        `json:"status"` // ok | degraded
	Definition    string        `json:"definition"`
	Device        DeviceInfo    `json:"device"`
	LowAIDs       []LowAIDEntry `json:"low_aids"`
	Notes         []string      `json:"notes,omitempty"`
	RedactionNote string        `json:"redaction_note"`
}

// DeviceInfo carries the brand / ROM / kernel identity fields.
type DeviceInfo struct {
	Brand  DeviceField `json:"brand"`
	ROM    DeviceField `json:"rom"`
	Kernel DeviceField `json:"kernel"`
}

// LowAIDSnapshotRef is the bundle-side pointer to the snapshot file: what
// happened to it during this diagnose run. status=error means the snapshot
// could not be written; the diagnose bundle itself still succeeds (task #023:
// generation failure must never block the main flow).
type LowAIDSnapshotRef struct {
	Status string `json:"status"` // ok | error
	Path   string `json:"path,omitempty"`
	Error  string `json:"error,omitempty"`
}

const lowAIDGetPropTimeout = 2 * time.Second

// getProp reads one Android system property. ok=false distinguishes "command
// unavailable/failed" from "property unset" by reason text.
func getProp(key string) (value string, ok bool, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), lowAIDGetPropTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "getprop", key).Output()
	if err != nil {
		return "", false, "getprop failed or unavailable: " + redact.String(err.Error())
	}
	value = strings.TrimSpace(string(out))
	if value == "" {
		return "", false, fmt.Sprintf("property %s is unset on this device", key)
	}
	return value, true, ""
}

// deviceBrand reads ro.product.brand; an unset property is stated, not
// substituted with another property.
func deviceBrand() DeviceField {
	v, ok, reason := getProp("ro.product.brand")
	if !ok {
		return DeviceField{Status: "missing", Reason: reason}
	}
	return DeviceField{Status: "ok", Value: v}
}

// deviceROM reads the Android release (ro.build.version.release) with the
// build display id as detail. Both are read verbatim; nothing is composed.
func deviceROM() DeviceField {
	v, ok, reason := getProp("ro.build.version.release")
	if !ok {
		return DeviceField{Status: "missing", Reason: reason}
	}
	f := DeviceField{Status: "ok", Value: v}
	if detail, dok, _ := getProp("ro.build.display.id"); dok {
		f.Detail = detail
	}
	return f
}

// deviceKernel reads the kernel release from /proc/sys/kernel/osrelease (the
// same source probex uses for its kernel check).
func deviceKernel() DeviceField {
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return DeviceField{Status: "missing", Reason: "/proc/sys/kernel/osrelease unreadable: " + redact.String(err.Error())}
	}
	v := strings.TrimSpace(string(data))
	if v == "" {
		return DeviceField{Status: "missing", Reason: "/proc/sys/kernel/osrelease is empty"}
	}
	return DeviceField{Status: "ok", Value: v}
}

// procRootDir is the /proc location to scan. MIHOMO_PROC_DIR is a host-test
// hook (same pattern as MIHOMO_PM_DIR in apppolicy) pointing at a directory
// of captured /proc/<pid>/status + /proc/<pid>/comm files.
func procRootDir() string {
	if d := strings.TrimSpace(os.Getenv("MIHOMO_PROC_DIR")); d != "" {
		return d
	}
	return "/proc"
}

// statusUID parses the real UID from a /proc/<pid>/status "Uid:" line.
func statusUID(status []byte) (uint32, bool) {
	for _, line := range strings.Split(string(status), "\n") {
		if !strings.HasPrefix(line, "Uid:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, false
		}
		v, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil {
			return 0, false
		}
		return uint32(v), true
	}
	return 0, false
}

// scanProcComms maps each observed UID to the sorted, deduplicated process
// names (/proc/<pid>/comm) of its running processes. The second return is a
// non-empty reason when the scan itself is unavailable (non-Linux host or
// unreadable /proc); an empty reason means the scan ran (possibly finding
// nothing). Per-PID read failures are skipped silently: a UID with no visible
// process simply gets the per-entry "no running process" reason.
func scanProcComms() (map[uint32][]string, string) {
	root := procRootDir()
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, "process scan unavailable (" + root + "): " + redact.String(err.Error())
	}
	set := map[uint32]map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid := e.Name()
		if pid == "" || pid[0] < '0' || pid[0] > '9' {
			continue
		}
		status, serr := os.ReadFile(filepath.Join(root, pid, "status"))
		if serr != nil {
			continue
		}
		uid, ok := statusUID(status)
		if !ok {
			continue
		}
		comm, cerr := os.ReadFile(filepath.Join(root, pid, "comm"))
		if cerr != nil {
			continue
		}
		name := strings.TrimSpace(string(comm))
		if name == "" {
			continue
		}
		if set[uid] == nil {
			set[uid] = map[string]bool{}
		}
		set[uid][name] = true
	}
	out := make(map[uint32][]string, len(set))
	for uid, names := range set {
		list := make([]string, 0, len(names))
		for n := range names {
			list = append(list, n)
		}
		sort.Strings(list)
		out[uid] = list
	}
	return out, ""
}

// BuildLowAID assembles the snapshot. It never fails: every degradation
// (package table unavailable, /proc unavailable, property unset) becomes a
// visible status/notes/reason field. No network access happens here — the
// snapshot is assembled from local sources only and written locally.
func BuildLowAID() *LowAIDSnapshot {
	s := &LowAIDSnapshot{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Status:      "ok",
		Definition: fmt.Sprintf("Platform AIDs below %d that actually exist on the device: user-0 package-table UIDs (same sources as app-policy resolution) union UIDs observed running in /proc. This is an existence report, not the policy exclusion set: the policy excludes the fixed critical set %v plus DRM/OTA platform matches; every other UID below %d follows the normal UID policy.",
			lowAIDAIDBound, apppolicy.CriticalSystemAIDs, lowAIDAIDBound),
		RedactionNote: "Low-AID segment only: no serial, IMEI, subscription URLs, tokens, secrets or node credentials, and no full user app list (only platform packages with AID < 10000). Local file; never uploaded.",
	}
	s.Device.Brand = deviceBrand()
	s.Device.ROM = deviceROM()
	s.Device.Kernel = deviceKernel()

	pkgMap, tableAvailable := apppolicy.UserPackageUIDs(0)
	if !tableAvailable {
		s.Status = "degraded"
		s.Notes = append(s.Notes, "package table unavailable (pm and packages.list both unreadable); only the static known-system fallback packages and /proc-observed UIDs are listed — package names beyond the static fallback cannot be stated")
	}
	commsByUID, procReason := scanProcComms()
	if procReason != "" {
		s.Notes = append(s.Notes, procReason)
	}

	pkgsByUID := map[uint32][]string{}
	for pkg, uid := range pkgMap {
		if uid < lowAIDAIDBound {
			pkgsByUID[uid] = append(pkgsByUID[uid], pkg)
		}
	}
	uidSet := map[uint32]bool{}
	for uid := range pkgsByUID {
		uidSet[uid] = true
	}
	for uid := range commsByUID {
		if uid < lowAIDAIDBound {
			uidSet[uid] = true
		}
	}
	uids := make([]uint32, 0, len(uidSet))
	for uid := range uidSet {
		uids = append(uids, uid)
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })

	for _, uid := range uids {
		e := LowAIDEntry{UID: uid}
		if pkgs, ok := pkgsByUID[uid]; ok {
			e.Pkgs = append([]string{}, pkgs...)
			sort.Strings(e.Pkgs)
		} else {
			e.PkgMissingReason = "UID not present in the user-0 package table (no package association found; not guessed)"
		}
		if comms, ok := commsByUID[uid]; ok && len(comms) > 0 {
			e.Comms = append([]string{}, comms...)
		} else if procReason != "" {
			e.CommMissingReason = procReason
		} else {
			e.CommMissingReason = "no running process observed for this UID at snapshot time"
		}
		s.LowAIDs = append(s.LowAIDs, e)
	}
	return s
}

// WriteLowAID atomically writes the snapshot to logs/low_aid_snapshot.json
// (0600). It is the only side effect of the low-AID feature: a local file,
// no upload path.
func WriteLowAID(p paths.Paths, snap *LowAIDSnapshot) (string, error) {
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return "", errs.Wrap(errs.CodeInternal, err, "marshal low-AID snapshot")
	}
	data = append(data, '\n')
	out := p.LowAIDSnapshot()
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", errs.Wrap(errs.CodeInternal, err, "create logs directory")
	}
	if err := fsx.AtomicWriteFile(out, data, 0o600); err != nil {
		return "", errs.Wrap(errs.CodeInternal, err, "write low-AID snapshot")
	}
	return out, nil
}
