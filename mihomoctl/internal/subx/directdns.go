package subx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"mihomoctl/internal/apix"
	"mihomoctl/internal/httpc"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

const (
	coreDNSLookupTimeout = 12 * time.Second
	maxCNAMEHops         = 8

	dnsTypeA     = 1
	dnsTypeCNAME = 5
	dnsTypeAAAA  = 28
)

// newDirectHostResolver returns the resolver used by direct subscription
// fetches. While the core runs it asks the core's own resolver for the real
// upstream answer, avoiding both the FakeIP mapping and any extra public DNS
// provider. Once the core is known to be stopped, eBPF interception is gone,
// so the normal Android system resolver is safe and also handles LAN names.
func newDirectHostResolver(p paths.Paths) httpc.HostResolver {
	r := &coreDirectResolver{p: p}
	return r.lookupIP
}

type coreDirectResolver struct {
	p paths.Paths
}

func (r *coreDirectResolver) lookupIP(ctx context.Context, host string) ([]netip.Addr, error) {
	if running, _ := proc.IsRunning(r.p); !running {
		return lookupSystemAddrs(ctx, host, r.p)
	}
	ips, err := r.lookupViaCore(ctx, host)
	if err == nil {
		return ips, nil
	}
	// The core can stop between the initial check and the API call. Only a
	// fresh negative process check permits the system-resolver fallback; a
	// live core with a broken API must not silently reintroduce FakeIP DNS.
	if running, _ := proc.IsRunning(r.p); running {
		return nil, err
	}
	sysIPs, sysErr := lookupSystemAddrs(ctx, host, r.p)
	if sysErr != nil {
		return nil, fmt.Errorf("core DNS failed (%v); core stopped and system DNS failed: %w", err, sysErr)
	}
	return sysIPs, nil
}

func (r *coreDirectResolver) lookupViaCore(ctx context.Context, host string) ([]netip.Addr, error) {
	client := proc.Client(r.p)
	lookupCtx, cancel := context.WithTimeout(ctx, coreDNSLookupTimeout)
	defer cancel()

	type familyResult struct {
		ips []netip.Addr
		err error
	}
	aCh := make(chan familyResult, 1)
	aaaaCh := make(chan familyResult, 1)
	go func() {
		ips, err := lookupCoreDNSFamily(lookupCtx, client, host, "A", dnsTypeA)
		aCh <- familyResult{ips: ips, err: err}
	}()
	go func() {
		ips, err := lookupCoreDNSFamily(lookupCtx, client, host, "AAAA", dnsTypeAAAA)
		aaaaCh <- familyResult{ips: ips, err: err}
	}()
	a, aaaa := <-aCh, <-aaaaCh
	ips := dedupeAddrs(append(a.ips, aaaa.ips...))
	if len(ips) > 0 {
		// A working family is sufficient; an AAAA SERVFAIL must not discard
		// usable IPv4 answers (and vice versa).
		return ips, nil
	}
	var errs []error
	if a.err != nil {
		errs = append(errs, fmt.Errorf("A: %w", a.err))
	}
	if aaaa.err != nil {
		errs = append(errs, fmt.Errorf("AAAA: %w", aaaa.err))
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("core DNS lookup %q failed: %w", host, errors.Join(errs...))
	}
	return nil, fmt.Errorf("core DNS returned no A/AAAA address for %q", host)
}

func lookupCoreDNSFamily(ctx context.Context, client *apix.Client, host, qtype string, rrType uint16) ([]netip.Addr, error) {
	current := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if current == "" {
		return nil, errors.New("empty hostname")
	}
	seen := make(map[string]struct{}, maxCNAMEHops)
	for hop := 0; hop < maxCNAMEHops; hop++ {
		if _, ok := seen[current]; ok {
			return nil, fmt.Errorf("%s CNAME loop at %q", qtype, current)
		}
		seen[current] = struct{}{}
		resp, err := client.QueryDNS(ctx, current, qtype)
		if err != nil {
			return nil, err
		}
		if resp.Status != 0 {
			return nil, fmt.Errorf("%s query returned DNS status %d", qtype, resp.Status)
		}
		if resp.TC {
			return nil, fmt.Errorf("%s response was truncated", qtype)
		}
		var addrs []netip.Addr
		cname := ""
		for _, rr := range resp.Answer {
			switch rr.Type {
			case rrType:
				ip, perr := netip.ParseAddr(strings.TrimSpace(rr.Data))
				if perr != nil {
					return nil, fmt.Errorf("%s answer %q is not a valid address", qtype, rr.Data)
				}
				ip = ip.Unmap()
				if rrType == dnsTypeA && !ip.Is4() {
					return nil, fmt.Errorf("A answer %q is not an IPv4 address", rr.Data)
				}
				if rrType == dnsTypeAAAA && !ip.Is6() {
					return nil, fmt.Errorf("AAAA answer %q is not an IPv6 address", rr.Data)
				}
				addrs = append(addrs, ip)
			case dnsTypeCNAME:
				if cname == "" {
					cname = strings.TrimSuffix(strings.TrimSpace(rr.Data), ".")
				}
			}
		}
		if len(addrs) > 0 {
			return dedupeAddrs(addrs), nil
		}
		if cname == "" {
			// NOERROR/NODATA: this family has no address. The other family
			// or the caller's overall timeout decides what happens next.
			return nil, nil
		}
		current = strings.ToLower(cname)
	}
	return nil, fmt.Errorf("%s CNAME chain exceeded %d hops", qtype, maxCNAMEHops)
}

func lookupSystemAddrs(ctx context.Context, host string, p paths.Paths) ([]netip.Addr, error) {
	// On Android, net.DefaultResolver has no /etc/resolv.conf and falls back to
	// loopback:53, which is dead while the core is stopped. Its "default
	// resolver" branch is therefore never a usable fallback there: query the
	// real network DNS and the public bootstrap servers directly instead.
	if isAndroidHost() {
		servers := androidSystemDNSServers(ctx)
		ips, err := lookupAndroidSystemAddrs(ctx, host, servers, publicFallbackDNSServers(p), lookupViaAndroidDNSServer)
		if err != nil {
			return nil, fmt.Errorf("system DNS lookup %q: %w", host, err)
		}
		return ips, nil
	}

	// Non-Android (dev/test) hosts have a working system resolver.
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("system DNS lookup %q: %w", host, err)
	}
	ips = dedupeAddrs(ips)
	if len(ips) == 0 {
		return nil, fmt.Errorf("system DNS returned no address for %q", host)
	}
	return ips, nil
}

// lookupAndroidSystemAddrs builds the Android resolution chain: the DNS
// servers reported by the current network (default network first) followed by
// the public bootstrap servers. All candidates are queried concurrently so a
// slow system server cannot starve the public fallback. Keeping this as a
// separate function makes the fallback chain testable without an Android host.
func lookupAndroidSystemAddrs(ctx context.Context, host string, servers, fallback []netip.Addr, lookup systemServerLookup) ([]netip.Addr, error) {
	candidates := dedupeAddrs(append(append([]netip.Addr(nil), servers...), fallback...))
	return lookupWithSystemDNSServers(ctx, host, candidates, lookup)
}

func dedupeAddrs(addrs []netip.Addr) []netip.Addr {
	seen := make(map[netip.Addr]struct{}, len(addrs))
	out := make([]netip.Addr, 0, len(addrs))
	for _, addr := range addrs {
		if !addr.IsValid() {
			continue
		}
		addr = addr.Unmap()
		if _, ok := seen[addr]; ok {
			continue
		}
		seen[addr] = struct{}{}
		out = append(out, addr)
	}
	return out
}
