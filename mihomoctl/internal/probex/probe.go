// Package probex implements read-only device capability probing. Every check
// reports ok / missing / warn / unknown honestly; undetectable is never "ok".
package probex

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type Item struct {
	Status string `json:"status"` // ok | missing | warn | unknown | unsupported
	Value  string `json:"value,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type Result struct {
	Supported    bool     `json:"supported"`
	Platform     string   `json:"platform"`
	Arch         string   `json:"arch"`
	Kernel       Item     `json:"kernel"`
	Root         Item     `json:"root"`
	Cgroup2      Item     `json:"cgroup2"`
	BPFFS        Item     `json:"bpffs"`
	TC           Item     `json:"tc"`
	SELinux      Item     `json:"selinux"`
	PrivateDNS   Item     `json:"private_dns_mode"`
	DefaultRoute Item     `json:"default_route"`
	Architecture string   `json:"architecture_support"`
	Warnings     []string `json:"warnings,omitempty"`
}

func runOut(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func fileNonEmpty(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(data)), true
}

func isLinux() bool { return runtime.GOOS == "linux" || runtime.GOOS == "android" }

// Probe runs all device checks.
func Probe() *Result {
	r := &Result{
		Platform: runtime.GOOS,
		Arch:     runtime.GOARCH,
	}
	r.Supported = isLinux()
	if !isLinux() {
		r.Architecture = "unknown"
		r.Warnings = append(r.Warnings, "host is not Linux/Android; device checks are reported as unknown")
		r.Kernel = Item{Status: "unknown", Value: runtime.GOOS}
		r.Root = Item{Status: "unknown"}
		r.Cgroup2 = Item{Status: "unknown"}
		r.BPFFS = Item{Status: "unknown"}
		r.TC = Item{Status: "unknown"}
		r.SELinux = Item{Status: "unknown"}
		r.PrivateDNS = Item{Status: "unknown"}
		r.DefaultRoute = Item{Status: "unknown"}
		return r
	}

	// Kernel release.
	if v, ok := fileNonEmpty("/proc/sys/kernel/osrelease"); ok {
		r.Kernel = Item{Status: "ok", Value: v}
	} else {
		r.Kernel = Item{Status: "unknown", Detail: "/proc/sys/kernel/osrelease unreadable"}
	}

	// Root / uid.
	if os.Geteuid() == 0 {
		r.Root = Item{Status: "ok", Value: "0"}
	} else {
		r.Root = Item{Status: "missing", Value: "non-root", Detail: "eBPF attach requires root"}
	}

	// Architecture.
	switch runtime.GOARCH {
	case "arm64":
		r.Architecture = "arm64-v8a supported"
	default:
		r.Architecture = runtime.GOARCH + " (module targets arm64-v8a)"
		r.Warnings = append(r.Warnings, "binary is not arm64")
	}

	// cgroup v2.
	if ctrl, ok := fileNonEmpty("/sys/fs/cgroup/cgroup.controllers"); ok {
		status := "ok"
		detail := "controllers: " + ctrl
		if !strings.Contains(ctrl, "cpu") && !strings.Contains(ctrl, "memory") {
			status = "warn"
		}
		r.Cgroup2 = Item{Status: status, Value: "/sys/fs/cgroup", Detail: detail}
	} else {
		if _, err := os.Stat("/sys/fs/cgroup"); err != nil {
			r.Cgroup2 = Item{Status: "missing", Detail: "cgroup2 hierarchy not mounted at /sys/fs/cgroup"}
		} else {
			r.Cgroup2 = Item{Status: "missing", Detail: "/sys/fs/cgroup/cgroup.controllers not found (cgroup v1 only?)"}
			r.Warnings = append(r.Warnings, "cgroup v2 is required by the eBPF inbound")
		}
	}

	// /sys/fs/bpf.
	if st, err := os.Stat("/sys/fs/bpf"); err == nil && st.IsDir() {
		status := "ok"
		if mounts, ok := fileNonEmpty("/proc/mounts"); ok && !strings.Contains(mounts, " /sys/fs/bpf bpf ") {
			status = "warn"
		}
		r.BPFFS = Item{Status: status, Value: "/sys/fs/bpf"}
	} else {
		r.BPFFS = Item{Status: "missing", Detail: "/sys/fs/bpf is unavailable"}
	}

	// tc.
	if p, err := exec.LookPath("tc"); err == nil {
		item := Item{Status: "ok", Value: p}
		if out, verr := runOut(2*time.Second, p, "-V"); verr == nil {
			if i := strings.Index(out, "\n"); i > 0 {
				out = out[:i]
			}
			item.Detail = out
		}
		r.TC = item
	} else {
		r.TC = Item{Status: "missing", Detail: "tc binary not found"}
	}

	// SELinux.
	if v, ok := fileNonEmpty("/sys/fs/selinux/enforce"); ok {
		switch v {
		case "1":
			r.SELinux = Item{Status: "ok", Value: "enforcing"}
		case "0":
			r.SELinux = Item{Status: "warn", Value: "permissive"}
		default:
			r.SELinux = Item{Status: "unknown", Value: v}
		}
	} else if _, err := os.Stat("/sys/fs/selinux"); err != nil {
		out, oerr := runOut(2*time.Second, "getenforce")
		switch {
		case oerr == nil && out != "":
			r.SELinux = Item{Status: "ok", Value: strings.ToLower(out)}
		case oerr != nil && strings.Contains(strings.ToLower(oerr.Error()), "not found"):
			r.SELinux = Item{Status: "warn", Value: "disabled", Detail: "SELinux not present"}
		default:
			r.SELinux = Item{Status: "unknown"}
		}
	} else {
		r.SELinux = Item{Status: "unknown", Detail: "cannot read /sys/fs/selinux/enforce"}
	}

	// Private DNS (Android).
	if out, err := runOut(3*time.Second, "settings", "get", "global", "private_dns_mode"); err == nil {
		mode := strings.ToLower(strings.TrimSpace(out))
		switch mode {
		case "off":
			r.PrivateDNS = Item{Status: "ok", Value: mode}
		case "opportunistic", "hostname":
			r.PrivateDNS = Item{Status: "warn", Value: mode, Detail: "Private DNS can bypass port-53 hijack; set it to off"}
			r.Warnings = append(r.Warnings, "Android Private DNS is "+mode+"; browser/system DoT (853) may bypass eBPF DNS hijack")
		default:
			r.PrivateDNS = Item{Status: "unknown", Value: mode}
		}
	} else {
		r.PrivateDNS = Item{Status: "unknown", Detail: "settings command unavailable or failed"}
	}

	// Default route.
	if out, err := runOut(3*time.Second, "ip", "route", "get", "1.1.1.1"); err == nil && out != "" {
		dev := ""
		fields := strings.Fields(out)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] == "dev" {
				dev = fields[i+1]
				break
			}
		}
		if dev != "" {
			r.DefaultRoute = Item{Status: "ok", Value: dev}
		} else {
			r.DefaultRoute = Item{Status: "unknown", Detail: "no dev field in ip route output"}
		}
	} else {
		r.DefaultRoute = Item{Status: "missing", Detail: "no default route or ip command failed"}
	}
	return r
}
