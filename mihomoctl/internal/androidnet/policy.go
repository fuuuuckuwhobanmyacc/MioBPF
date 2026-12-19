package androidnet

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"regexp"
	"sort"
	"strings"

	"mihomoctl/internal/fsx"
)

const (
	SystemDNSPolicyVersion = 1
	ThreeGPPDomainPolicy   = "+.3gppnetwork.org"
)

// PolicyState is the independent on-disk snapshot for the private 3GPP DNS
// policy. Nameservers are already in mihomo config syntax; EqualSelection
// determines whether a build/reload is required.
type PolicyState struct {
	Version     int       `json:"version"`
	Source      string    `json:"source"` // mobile-data | ims
	NetworkID   int       `json:"network_id"`
	Interface   string    `json:"interface,omitempty"`
	DNS         []string  `json:"dns_addresses"`
	Nameservers []string  `json:"nameservers"`
	Networks    []Network `json:"networks,omitempty"`
}

// SameSelection compares only the fields that affect the generated runtime
// config. Order is normalized before states are stored.
func (s PolicyState) SameSelection(other PolicyState) bool {
	if s.Version != other.Version || s.Source != other.Source || s.NetworkID != other.NetworkID || s.Interface != other.Interface {
		return false
	}
	return equalStrings(s.DNS, other.DNS) && equalStrings(s.Nameservers, other.Nameservers)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (s PolicyState) Usable() bool {
	return s.Version == SystemDNSPolicyVersion && len(s.Nameservers) > 0
}

var ifaceNameOK = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)

// SelectPolicy selects DNS from mobile networks only. It first prefers the
// mobile-data PDN (for example extra: 3gnet), then falls back to the IMS PDN
// with an interface-bound nameserver. Wi-Fi DNS is intentionally never mixed
// in: mihomo races nameservers and an immediate Wi-Fi NXDOMAIN could beat the
// carrier's answer for an operator-private 3gppnetwork.org name.
func SelectPolicy(snap Snapshot) (PolicyState, bool) {
	mobile := make([]Network, 0, len(snap.Networks))
	for _, n := range snap.Networks {
		if n.IsMobile() && len(n.DNS) > 0 {
			mobile = append(mobile, n)
		}
	}
	if len(mobile) == 0 {
		return PolicyState{}, false
	}
	// Prefer the default network when it is a mobile data PDN, otherwise use
	// the first eligible network in dumpsys order.
	ordered := make([]Network, 0, len(mobile))
	for _, n := range mobile {
		if n.ID == snap.DefaultNetworkID {
			ordered = append(ordered, n)
		}
	}
	for _, n := range mobile {
		if n.ID != snap.DefaultNetworkID {
			ordered = append(ordered, n)
		}
	}

	for _, n := range ordered {
		if n.HasExtra("ims") {
			continue
		}
		return makeState(n, "mobile-data", n.ID != snap.DefaultNetworkID)
	}
	for _, n := range ordered {
		if !n.HasExtra("ims") || n.Interface == "" || !ifaceNameOK.MatchString(n.Interface) {
			continue
		}
		return makeState(n, "ims", true)
	}
	return PolicyState{}, false
}

func makeState(n Network, source string, bind bool) (PolicyState, bool) {
	dns := sortedUnique(n.DNS)
	if len(dns) == 0 {
		return PolicyState{}, false
	}
	nameservers := make([]string, 0, len(dns))
	for _, ipText := range dns {
		ip, err := netip.ParseAddr(ipText)
		if err != nil {
			continue
		}
		if bind && n.Interface != "" && !ifaceNameOK.MatchString(n.Interface) {
			continue
		}
		host := ip.String()
		if ip.Is6() {
			host = "[" + host + "]"
		}
		entry := "udp://" + host + ":53"
		if bind {
			entry += "#" + n.Interface
		}
		nameservers = append(nameservers, entry)
	}
	if len(nameservers) == 0 {
		return PolicyState{}, false
	}
	return PolicyState{
		Version:     SystemDNSPolicyVersion,
		Source:      source,
		NetworkID:   n.ID,
		Interface:   n.Interface,
		DNS:         dns,
		Nameservers: nameservers,
		Networks:    []Network{n},
	}, true
}

func sortedUnique(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func LoadPolicyState(path string) (PolicyState, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return PolicyState{}, false, nil
		}
		return PolicyState{}, false, err
	}
	var s PolicyState
	if err := json.Unmarshal(data, &s); err != nil {
		return PolicyState{}, true, fmt.Errorf("decode %s: %w", path, err)
	}
	if s.Version != SystemDNSPolicyVersion {
		return s, true, fmt.Errorf("unsupported system DNS state version %d", s.Version)
	}
	return s, true, nil
}

func SavePolicyState(path string, state PolicyState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return fsx.AtomicWriteFile(path, data, 0o600)
}

// NameserverInterface extracts the "#iface" fragment from an injected
// nameserver entry. It is used for the proxy-name collision guard before
// injecting into mihomo's config.
func NameserverInterface(entry string) string {
	at := strings.LastIndexByte(entry, '#')
	if at < 0 || at == len(entry)-1 {
		return ""
	}
	return entry[at+1:]
}
