package daemon

import (
	"bufio"
	"bytes"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	appPackageName          = "com.miobpf.manager"
	defaultPackagesListPath = "/data/system/packages.list"
	minAppID                = 10000
	uidMissCooldown         = 2 * time.Second
)

// DefaultPackagesListPath honors MIHOMO_PACKAGES_LIST so tests can point the
// daemon at a fixture. Device runs use /data/system/packages.list.
func DefaultPackagesListPath() string {
	if p := strings.TrimSpace(os.Getenv("MIHOMO_PACKAGES_LIST")); p != "" {
		return p
	}
	return defaultPackagesListPath
}

// parseAppIDFromPackagesList finds the com.miobpf.manager line in a
// packages.list body and returns its appId. Android normal app IDs start at
// 10000; anything below that (0, 1000, ...) is rejected so a malformed line can
// never whitelist a system UID. Only fields[0] == the package name and a valid
// integer fields[1] are considered.
func parseAppIDFromPackagesList(data []byte) (uint32, bool) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 || fields[0] != appPackageName {
			continue
		}
		v, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil || v < minAppID {
			continue
		}
		return uint32(v), true
	}
	return 0, false
}

// uidMatchesAppID accepts the app's UID in any Android user: user 0 is appId,
// user N is N*100000 + appId. Isolated/other process UIDs do not match.
func uidMatchesAppID(uid, appID uint32) bool {
	if appID < minAppID {
		return false
	}
	if uid == appID {
		return true
	}
	return uid >= 100000 && uid%100000 == appID
}

// PeerAuth caches the app UID parsed from packages.list. It answers peer
// credential checks for the daemon's accept loop.
type PeerAuth struct {
	path string
	now  func() time.Time

	mu       sync.Mutex
	loaded   bool
	appID    uint32
	modNano  int64
	size     int64
	lastRead time.Time
}

func NewPeerAuth(path string) *PeerAuth {
	if strings.TrimSpace(path) == "" {
		path = defaultPackagesListPath
	}
	return &PeerAuth{path: path, now: time.Now}
}

// Allow reports whether a peer UID is allowed to talk to the daemon. Root is
// always allowed; other UIDs must match com.miobpf.manager's appId. The list is
// re-read when its mtime/size changes. A miss triggers at most one forced
// re-read per uidMissCooldown, so a stream of bad UIDs cannot make the daemon
// re-read packages.list for every connection.
func (a *PeerAuth) Allow(uid uint32) bool {
	if uid == 0 {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	now := a.now()
	if !a.loaded {
		a.reloadLocked(now)
	}
	if st, err := os.Stat(a.path); err == nil {
		if st.ModTime().UnixNano() != a.modNano || st.Size() != a.size {
			a.reloadLocked(now)
		}
	} else if a.loaded {
		// Fail closed if the list suddenly disappears.
		a.appID = 0
	}

	if uidMatchesAppID(uid, a.appID) {
		return true
	}
	if now.Sub(a.lastRead) >= uidMissCooldown {
		a.reloadLocked(now)
		return uidMatchesAppID(uid, a.appID)
	}
	return false
}

// reloadLocked rereads packages.list. Read/parse failures clear the cached
// appId (fail closed). Callers must hold a.mu.
func (a *PeerAuth) reloadLocked(now time.Time) {
	a.loaded = true
	a.lastRead = now
	data, rerr := os.ReadFile(a.path)
	if rerr != nil {
		a.appID = 0
		a.modNano = 0
		a.size = 0
		return
	}
	st, serr := os.Stat(a.path)
	if serr != nil {
		a.appID = 0
		a.modNano = 0
		a.size = 0
		return
	}
	a.modNano = st.ModTime().UnixNano()
	a.size = st.Size()
	if id, ok := parseAppIDFromPackagesList(data); ok {
		a.appID = id
	} else {
		a.appID = 0
	}
}
