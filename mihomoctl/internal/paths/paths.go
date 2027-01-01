// Package paths resolves filesystem locations, honoring environment overrides
// so the CLI can be exercised on a host (MIHOMO_DEV_ROOT or per-dir variables).
package paths

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	DefaultModuleDir  = "/data/adb/modules/mihomo-ebpf"
	DefaultDataDir    = "/data/adb/mihomo-ebpf"
	DefaultRuntimeDir = "/dev/mihomo-ebpf"
)

type Paths struct {
	ModuleDir  string
	DataDir    string
	RuntimeDir string
	CoreBin    string
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func Load() Paths {
	p := Paths{}
	devRoot := strings.TrimSpace(os.Getenv("MIHOMO_DEV_ROOT"))
	if devRoot != "" {
		p.ModuleDir = filepath.Join(devRoot, "module")
		p.DataDir = filepath.Join(devRoot, "data")
		p.RuntimeDir = filepath.Join(devRoot, "runtime")
	} else {
		p.ModuleDir = DefaultModuleDir
		p.DataDir = DefaultDataDir
		p.RuntimeDir = DefaultRuntimeDir
	}
	p.ModuleDir = envOr("MIHOMO_MODULE_DIR", p.ModuleDir)
	p.DataDir = envOr("MIHOMO_DATA_DIR", p.DataDir)
	p.RuntimeDir = envOr("MIHOMO_RUNTIME_DIR", p.RuntimeDir)
	p.CoreBin = envOr("MIHOMO_CORE_BIN", filepath.Join(p.ModuleDir, "bin", "mihomo"))
	return p
}

func (p Paths) CtlBin() string { return filepath.Join(p.ModuleDir, "bin", "mihomoctl") }

func (p Paths) DefaultsDir() string  { return filepath.Join(p.ModuleDir, "defaults") }
func (p Paths) ConfigDir() string    { return filepath.Join(p.DataDir, "config") }
func (p Paths) SubDir() string       { return filepath.Join(p.DataDir, "subscriptions") }
func (p Paths) ProvidersDir() string { return filepath.Join(p.DataDir, "subscriptions", "providers") }
func (p Paths) SubMeta() string      { return filepath.Join(p.DataDir, "subscriptions", "meta.json") }
func (p Paths) HeadersDir() string   { return filepath.Join(p.SubDir(), "headers") }
func (p Paths) HeaderFile(name string) string {
	return filepath.Join(p.HeadersDir(), name+".json")
}
func (p Paths) RulesDir() string      { return filepath.Join(p.DataDir, "rules") }
func (p Paths) RulesSources() string  { return filepath.Join(p.DataDir, "rules", "sources.json") }

// RulesRegionState stores the selected direct-connect bypass region
// (task #047): {"schema":1,"region":"<cc>","updated_at":"..."}. A missing file
// means no region was ever selected and the static cn defaults stay in effect
// (zero behavior change on upgrade). Written by `mihomoctl rules region set`
// and the module installer's region selection; read by configx merge-time
// injection and the rules auto-updater.
func (p Paths) RulesRegionState() string {
	return filepath.Join(p.DataDir, "rules", "region.json")
}
func (p Paths) CacheDir() string      { return filepath.Join(p.DataDir, "cache") }
func (p Paths) RevisionsFile() string { return filepath.Join(p.CacheDir(), "revisions.json") }
func (p Paths) NodesIndex() string    { return filepath.Join(p.CacheDir(), "nodes-index.json") }
func (p Paths) LockFile() string      { return filepath.Join(p.CacheDir(), "mihomoctl.lock") }

// AppPolicySnapshot persists the app-policy resolution (effective excludes +
// dynamic query telemetry) at commit time so `status` can report the effective
// exclude set without re-running package queries on every poll.
func (p Paths) AppPolicySnapshot() string {
	return filepath.Join(p.CacheDir(), "app-policy-snapshot.json")
}

// AppPolicyMigration is the persisted evidence of the last app-policy.conf
// schema migration (task #022b): from/to schema, dropped legacy exclusion
// entries, mode and timestamp. status/diagnose/init report it so a migration
// is never silent. A missing file means this install never migrated.
func (p Paths) AppPolicyMigration() string {
	return filepath.Join(p.CacheDir(), "app-policy-migration.json")
}

// LowAIDSnapshot is the diagnostic low-AID snapshot (task #023): the platform
// AIDs (<10000) that actually exist on the device, with uid→pkg/comm mapping.
// It lives in the logs directory next to the rotating diagnose-*.json bundles
// under a fixed name (atomic overwrite, never accumulated) and is written by
// `mihomoctl diagnose` only — local file, no upload path.
func (p Paths) LowAIDSnapshot() string {
	return filepath.Join(p.LogsDir(), "low_aid_snapshot.json")
}
func (p Paths) DataInfoDir() string { return filepath.Join(p.DataDir, "data") }
func (p Paths) LogsDir() string     { return filepath.Join(p.DataDir, "data", "logs") }
func (p Paths) CoreLog() string     { return filepath.Join(p.DataDir, "data", "logs", "mihomo.log") }
func (p Paths) ServiceLog() string  { return filepath.Join(p.DataDir, "data", "logs", "service.log") }
func (p Paths) OperationLog() string {
	return filepath.Join(p.DataDir, "data", "logs", "mihomoctl.log")
}
func (p Paths) SmartDir() string { return filepath.Join(p.DataDir, "data", "smart") }
func (p Paths) GeoDir() string   { return filepath.Join(p.DataDir, "data", "geo") }

// RuntimeConfig is the generated merged config (persistent data directory).
func (p Paths) RuntimeConfig() string { return filepath.Join(p.DataDir, "runtime", "config.yaml") }
func (p Paths) RuntimeConfigBak() string {
	return filepath.Join(p.DataDir, "runtime", "config.yaml.bak")
}

func (p Paths) PidFile() string        { return filepath.Join(p.RuntimeDir, "mihomo.pid") }
func (p Paths) ServiceLock() string    { return filepath.Join(p.RuntimeDir, "service.lock") }
func (p Paths) EffectiveState() string { return filepath.Join(p.RuntimeDir, "effective-state.json") }
func (p Paths) StoppedMarker() string  { return filepath.Join(p.RuntimeDir, "stopped") }
func (p Paths) CircuitMarker() string  { return filepath.Join(p.RuntimeDir, "circuit-open") }
func (p Paths) TxJournal() string      { return filepath.Join(p.RuntimeDir, "tx.journal") }

// Circuit breaker state and signal feed (task #021, v3 stage 3). The breaker
// state is the persisted tripped/cooldown/reset record; the event feed is the
// append-only JSONL the sliding-window evaluation reads. They live in cache/
// next to the other breaker-adjacent metadata. Note this is distinct from the
// RuntimeDir circuit-open marker, which is service.sh's daemon fast-failure
// circuit and unrelated to the protection breaker.
func (p Paths) BreakerState() string { return filepath.Join(p.CacheDir(), "circuit-breaker.json") }
func (p Paths) BreakerEvents() string {
	return filepath.Join(p.CacheDir(), "breaker-events.jsonl")
}
func (p Paths) BreakerEventsLock() string {
	return filepath.Join(p.CacheDir(), "breaker-events.lock")
}

// TTL rescue state (task #022a, v3 stage 3-2a): the persisted rescue window
// (enabled/enabled_at/ttl/expires_at/source) that re-applies the full-
// exclusion overlay until the TTL passes. Separate file from the breaker
// state so neither side can clear the other.
func (p Paths) RescueState() string { return filepath.Join(p.CacheDir(), "rescue-state.json") }
func (p Paths) ConfigFragment(name string) string {
	return filepath.Join(p.ConfigDir(), name)
}
func (p Paths) AutostartFile() string {
	return filepath.Join(p.ConfigDir(), "autostart.conf")
}
func (p Paths) OplusGmsConf() string {
	return filepath.Join(p.ConfigDir(), "oplus-gms.conf")
}
func (p Paths) RulesAutoUpdateConf() string {
	return filepath.Join(p.ConfigDir(), "rules-auto-update.conf")
}
func (p Paths) RulesAutoUpdateState() string {
	return filepath.Join(p.DataInfoDir(), "rules-auto-update.json")
}

// CustomRulesFile stores the controller-managed custom routing rules
// (schema-versioned JSON). It is separate from config/custom.yaml so hand-written
// advanced YAML and the App rule editor never overwrite each other.
func (p Paths) CustomRulesFile() string {
	return filepath.Join(p.ConfigDir(), "custom-rules.json")
}

// CustomGroupsFile stores the controller-managed custom policy groups
// (schema-versioned JSON), separate from hand-written YAML like custom rules.
func (p Paths) CustomGroupsFile() string {
	return filepath.Join(p.ConfigDir(), "custom-groups.json")
}

// SystemDNSPolicyState stores the last non-empty mobile/IMS DNS selection for
// the +.3gppnetwork.org nameserver-policy. It is separate from user config so
// network changes do not rewrite config/dns.yaml.
func (p Paths) SystemDNSPolicyState() string {
	return filepath.Join(p.DataInfoDir(), "system-dns-policy.json")
}
func (p Paths) RulesAutoUpdateNext() string {
	return filepath.Join(p.DataInfoDir(), "rules-auto-update.next")
}
func (p Paths) RulesAutoLock() string {
	return filepath.Join(p.CacheDir(), "rules-auto-update.lock")
}

// Subscription auto-update follows the same state + next-epoch layout as the
// offline rule-set auto updater. The schedule itself is the per-subscription
// AutoUpdate / UpdateIntervalHours pair in subscriptions/meta.json; these
// files hold only failure backoff state and the small epoch the shell watch
// reads without parsing JSON.
func (p Paths) SubAutoUpdateState() string {
	return filepath.Join(p.DataInfoDir(), "sub-auto-update.json")
}
func (p Paths) SubAutoUpdateNext() string {
	return filepath.Join(p.DataInfoDir(), "sub-auto-update.next")
}
func (p Paths) SubAutoLock() string {
	return filepath.Join(p.CacheDir(), "sub-auto-update.lock")
}
func (p Paths) ProviderFile(name string) string {
	return filepath.Join(p.ProvidersDir(), name+".yaml")
}
func (p Paths) RuleFile(name string) string {
	return filepath.Join(p.RulesDir(), name+".mrs")
}

// EnsureDataDirs creates the persistent/transient directories owned by the module.
func (p Paths) EnsureDataDirs() error {
	dirs := []string{
		p.ConfigDir(), p.SubDir(), p.ProvidersDir(), p.HeadersDir(), p.RulesDir(), p.CacheDir(),
		p.DataInfoDir(), p.LogsDir(), p.SmartDir(), p.GeoDir(),
		filepath.Join(p.DataDir, "runtime"), p.RuntimeDir,
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}
