// Package androidnet parses the network inventory printed by
// `dumpsys connectivity` for the small set of consumers that need DNS servers
// from specific Android networks (subscription bootstrap and IMS private DNS).
package androidnet

import (
	"context"
	"net/netip"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// Network is one NetworkAgentInfo entry. Extras are the tokens printed after
// "extra:" (for example "ims" or "3gnet"); Interface and DNS belong to the
// same PDN, which is essential because an IMS-only DNS address may not be
// routable through the default network.
type Network struct {
	ID        int      `json:"id"`
	Transport string   `json:"transport,omitempty"`
	Extras    []string `json:"extras,omitempty"`
	Interface string   `json:"interface,omitempty"`
	DNS       []string `json:"dns,omitempty"`
}

// Snapshot is the active-network inventory parsed from one dumpsys invocation.
type Snapshot struct {
	DefaultNetworkID int       `json:"default_network_id,omitempty"`
	Networks         []Network `json:"networks"`
}

var (
	agentStart = regexp.MustCompile(`NetworkAgentInfo\{network\{(\d+)\}`)
	activeNet  = regexp.MustCompile(`(?m)^\s*Active default network:\s*(\d+)`)
	niValue    = regexp.MustCompile(`\bni\{([^}]*)\}`)
	ifaceValue = regexp.MustCompile(`\bInterfaceName:\s*([^\s}]+)`)
	dnsValue   = regexp.MustCompile(`\bDnsAddresses:\s*\[([^\]]*)\]`)
)

// ParseConnectivity extracts every NetworkAgentInfo block. It deliberately
// keeps the network context instead of returning one flat DNS list: the order
// and ownership of DNS servers is needed for network-switch decisions.
func ParseConnectivity(out []byte) Snapshot {
	text := string(out)
	var snap Snapshot
	if m := activeNet.FindStringSubmatch(text); len(m) == 2 {
		snap.DefaultNetworkID, _ = strconv.Atoi(m[1])
	}
	starts := agentStart.FindAllStringSubmatchIndex(text, -1)
	for i, at := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		id, _ := strconv.Atoi(text[at[2]:at[3]])
		block := text[at[0]:end]
		n := Network{ID: id}
		if m := niValue.FindStringSubmatch(block); len(m) == 2 {
			n.Transport, n.Extras = parseNI(m[1])
		}
		if m := ifaceValue.FindStringSubmatch(block); len(m) == 2 {
			n.Interface = strings.TrimSpace(m[1])
		}
		if m := dnsValue.FindStringSubmatch(block); len(m) == 2 {
			n.DNS = parseDNSAddresses(m[1])
		}
		snap.Networks = append(snap.Networks, n)
	}
	return snap
}

func parseNI(value string) (transport string, extras []string) {
	switch {
	case strings.Contains(value, "MOBILE"), strings.Contains(value, "CELLULAR"):
		transport = "mobile"
	case strings.Contains(value, "WIFI"):
		transport = "wifi"
	default:
		transport = "other"
	}
	if at := strings.Index(value, "extra:"); at >= 0 {
		rest := strings.TrimSpace(value[at+len("extra:"):])
		for _, field := range strings.FieldsFunc(rest, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
		}) {
			if field != "" {
				extras = append(extras, field)
			}
		}
	}
	return transport, extras
}

func parseDNSAddresses(value string) []string {
	var out []string
	seen := make(map[netip.Addr]struct{})
	for _, field := range strings.Split(value, ",") {
		field = strings.TrimSpace(field)
		field = strings.TrimPrefix(field, "/")
		field = strings.TrimSpace(field)
		ip, err := netip.ParseAddr(field)
		if err != nil {
			continue
		}
		ip = ip.Unmap()
		if !usableDNSAddress(ip) {
			continue
		}
		if _, ok := seen[ip]; ok {
			continue
		}
		seen[ip] = struct{}{}
		out = append(out, ip.String())
	}
	return out
}

func usableDNSAddress(ip netip.Addr) bool {
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return false
	}
	return true
}

// AllDNSServers returns the flat DNS view used for direct subscription
// bootstrap. Servers of the active default network (typically wlan0) come
// first: a slow or unreachable cellular/IMS DNS must not consume the short
// resolution budget before the network that actually carries the traffic is
// tried. When no default network is reported (DefaultNetworkID == 0) the
// original network order is preserved. Duplicate addresses are removed.
func (s Snapshot) AllDNSServers() []string {
	var out []string
	seen := map[string]struct{}{}
	add := func(n Network) {
		for _, v := range n.DNS {
			if _, ok := seen[v]; ok {
				continue
			}
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	if s.DefaultNetworkID != 0 {
		for _, n := range s.Networks {
			if n.ID == s.DefaultNetworkID {
				add(n)
			}
		}
	}
	for _, n := range s.Networks {
		add(n)
	}
	return out
}

func (n Network) HasExtra(extra string) bool {
	for _, v := range n.Extras {
		if v == extra {
			return true
		}
	}
	return false
}

func (n Network) IsMobile() bool { return n.Transport == "mobile" }

// ReadConnectivity invokes Android's dumpsys. The caller sets the timeout.
func ReadConnectivity(ctx context.Context) (Snapshot, error) {
	out, err := exec.CommandContext(ctx, "/system/bin/dumpsys", "connectivity").Output()
	if err != nil {
		return Snapshot{}, err
	}
	return ParseConnectivity(out), nil
}
