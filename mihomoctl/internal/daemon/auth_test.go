package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseAppIDFromPackagesListGuardsMinAppID(t *testing.T) {
	cases := []struct {
		name string
		body string
		want uint32
		ok   bool
	}{
		{"valid", "com.miobpf.manager 10415 0 /data/user/0/com.miobpf.manager default\n", 10415, true},
		{"zero rejects system uid", "com.miobpf.manager 0 0 /data/user/0/com.miobpf.manager default\n", 0, false},
		{"1000 rejects system uid", "com.miobpf.manager 1000 0 /data/user/0/com.miobpf.manager default\n", 0, false},
		{"9999 below app range", "com.miobpf.manager 9999 0 /data/user/0/com.miobpf.manager default\n", 0, false},
		{"not integer", "com.miobpf.manager 10x15 0 /data/user/0/com.miobpf.manager default\n", 0, false},
		{"other package ignored", "com.example 10415 0 /data/user/0/com.example default\n", 0, false},
		{"missing second field", "com.miobpf.manager\n", 0, false},
		{"tabs are whitespace", "com.miobpf.manager\t10415\t0\t/data/user/0/x\n", 10415, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseAppIDFromPackagesList([]byte(tc.body))
			if got != tc.want || ok != tc.ok {
				t.Fatalf("parse = (%d,%v), want (%d,%v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestUIDMatchesAppIDAcrossUsers(t *testing.T) {
	const appID = 10415
	for _, uid := range []uint32{10415, 110415, 210415, 1010415} {
		if !uidMatchesAppID(uid, appID) {
			t.Errorf("uid %d should match appId %d", uid, appID)
		}
	}
	for _, uid := range []uint32{1000, 1015, 10416, 110416, 2000} {
		if uidMatchesAppID(uid, appID) {
			t.Errorf("uid %d must not match appId %d", uid, appID)
		}
	}
	if uidMatchesAppID(10415, 0) || uidMatchesAppID(0, 10415) {
		t.Error("uid/appId zero or below app range must never match")
	}
}

func writePackagesList(t *testing.T, path, appID string, mtime time.Time) {
	t.Helper()
	body := "com.example 10044 0 /data/user/0/com.example default\n" +
		"com.miobpf.manager " + appID + " 0 /data/user/0/com.miobpf.manager default:targetSdkVersion=37\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestPeerAuthCacheCooldownAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "packages.list")
	t0 := time.Unix(1_700_000_000, 0)
	fixedMtime := time.Unix(1_600_000_000, 0)
	writePackagesList(t, path, "10415", fixedMtime)

	auth := NewPeerAuth(path)
	now := t0
	auth.now = func() time.Time { return now }

	if !auth.Allow(0) {
		t.Fatal("uid 0 must always be allowed")
	}
	if !auth.Allow(10415) {
		t.Fatal("app uid from packages.list was rejected")
	}
	if auth.Allow(2000) || auth.Allow(1000) || auth.Allow(9999) {
		t.Fatal("non-app UID was allowed")
	}

	// Change the appId but keep the same size and mtime so the stat cache does
	// not notice. A UID miss must not re-read until the 2s cooldown elapses.
	writePackagesList(t, path, "10515", fixedMtime)
	if auth.Allow(10515) {
		t.Fatal("uid miss re-read the list before the cooldown elapsed")
	}
	now = now.Add(uidMissCooldown)
	if !auth.Allow(10515) {
		t.Fatal("uid miss after cooldown did not re-read packages.list")
	}
	if !auth.Allow(10515) {
		t.Fatal("new app UID should now be allowed")
	}

	// An mtime change refreshes the cache immediately, without waiting for the
	// cooldown and without needing a miss.
	writePackagesList(t, path, "10615", fixedMtime.Add(time.Second))
	if !auth.Allow(10615) {
		t.Fatal("mtime change did not refresh packages.list cache")
	}
	if auth.Allow(10515) {
		t.Fatal("old app UID still allowed after packages.list changed")
	}
}

func TestPeerAuthFailsClosedOnMissingOrMalformedList(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	auth := NewPeerAuth(missing)
	if auth.Allow(10415) || auth.Allow(2000) {
		t.Fatal("missing packages.list must deny non-root UIDs")
	}

	path := filepath.Join(dir, "packages.list")
	if err := os.WriteFile(path, []byte("com.miobpf.manager 1000 0 /data/user/0/x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	auth2 := NewPeerAuth(path)
	if auth2.Allow(1000) || auth2.Allow(10415) {
		t.Fatal("malformed/system appId below 10000 must not whitelist a UID")
	}
}
