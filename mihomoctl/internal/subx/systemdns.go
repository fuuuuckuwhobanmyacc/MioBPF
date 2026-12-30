package subx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"mihomoctl/internal/androidnet"
	"mihomoctl/internal/paths"
	"mihomoctl/internal/regionx"
)

const (
	// The parent direct-dial probe budget is 4s (fetch.go). Every child timeout
	// below must stay well under it: a single slow server must not consume the
	// whole budget and starve the remaining fallbacks.
	androidDNSCommandTimeout = 1 * time.Second
	androidDNSAttemptTimeout = 1500 * time.Millisecond
	androidDNSDialTimeout    = 1 * time.Second
)

// publicFallbackDNSServers mirrors the region's bootstrap DNS (the same set
// configx writes into default-nameserver). It is consulted only on Android
// with the core stopped, when dumpsys-provided servers are missing or
// unusable, so the pure-Go resolver never has to fall back to the dead
// loopback:53 address. A corrupt region state degrades to the cn defaults
// rather than failing resolution outright.
func publicFallbackDNSServers(p paths.Paths) []netip.Addr {
	region, err := regionx.LoadRegion(p)
	if err != nil {
		region = ""
	}
	var out []netip.Addr
	for _, server := range regionx.BootstrapDNS(region) {
		if ip, perr := netip.ParseAddr(server); perr == nil {
			out = append(out, ip)
		}
	}
	return out
}

// isAndroidHost reports whether this process runs on Android. A statically
// linked Go binary has no /etc/resolv.conf there, which is why the default
// resolver cannot be trusted for the core-stopped path.
func isAndroidHost() bool {
	_, err := os.Stat("/system/bin/dumpsys")
	return err == nil
}

// androidSystemDNSServers reads the DNS servers Android assigned to the
// current networks. The active default network (typically wlan0) is listed
// first so a slow cellular/IMS server cannot eat the resolution budget.
func androidSystemDNSServers(ctx context.Context) []netip.Addr {
	if !isAndroidHost() {
		return nil
	}
	cmdCtx, cancel := context.WithTimeout(ctx, androidDNSCommandTimeout)
	defer cancel()
	snap, err := androidnet.ReadConnectivity(cmdCtx)
	if err != nil {
		return nil
	}
	return dnsStringsToAddrs(snap.AllDNSServers())
}

// parseAndroidDNSServers extracts the DnsAddresses fields printed by
// ConnectivityService. Only addresses are retained; the surrounding output
// contains unrelated network details and is never logged.
func parseAndroidDNSServers(out []byte) []netip.Addr {
	return dnsStringsToAddrs(androidnet.ParseConnectivity(out).AllDNSServers())
}

func dnsStringsToAddrs(servers []string) []netip.Addr {
	out := make([]netip.Addr, 0, len(servers))
	for _, value := range servers {
		if ip, err := netip.ParseAddr(value); err == nil {
			out = append(out, ip)
		}
	}
	return out
}

type systemServerLookup func(ctx context.Context, host string, server netip.Addr) ([]netip.Addr, error)

type queryResult struct {
	index int
	ips   []netip.Addr
	err   error
	done  bool
}

// decidedResult returns the highest-priority successful answer once it is
// determined: a result at index k wins only when k succeeded and every higher
// priority (index < k) has already finished. Index 0 succeeding is decided
// immediately. This preserves "default-network DNS first" while allowing an
// early return the moment a winner is known.
func decidedResult(results []queryResult) ([]netip.Addr, bool) {
	for _, r := range results {
		if !r.done {
			return nil, false // a higher-priority server is still in flight
		}
		if len(r.ips) > 0 {
			return r.ips, true
		}
	}
	return nil, false
}

// lookupWithSystemDNSServers queries every candidate server concurrently and
// returns the highest-priority successful answer (server order is preserved:
// default-network DNS first, then public DNS). Concurrency is essential here —
// a sequential first attempt that hangs would burn the short parent (4s)
// direct-dial budget and starve every later fallback. As soon as the winning
// answer is determined the remaining lookups are cancelled rather than waited
// out, so a fast default-network answer never stalls on a slow public server.
// Each attempt is also bounded by its own timeout, including caller-supplied
// lookups that would otherwise hang forever.
func lookupWithSystemDNSServers(ctx context.Context, host string, servers []netip.Addr, lookup systemServerLookup) ([]netip.Addr, error) {
	results := make([]queryResult, len(servers))
	doneCh := make(chan queryResult, len(servers))
	queryCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	for i, server := range servers {
		wg.Add(1)
		go func(i int, server netip.Addr) {
			defer wg.Done()
			attemptCtx, attemptCancel := context.WithTimeout(queryCtx, androidDNSAttemptTimeout)
			defer attemptCancel()
			ips, err := lookup(attemptCtx, host, server)
			doneCh <- queryResult{index: i, ips: dedupeAddrs(ips), err: err, done: true}
		}(i, server)
	}

	for completed := 0; completed < len(servers); completed++ {
		r := <-doneCh
		results[r.index] = r
		if ips, ok := decidedResult(results); ok {
			cancel() // stop the remaining in-flight lookups
			wg.Wait()
			return ips, nil
		}
	}
	wg.Wait()

	var errs []error
	for i, r := range results {
		err := r.err
		if err == nil {
			err = errors.New("no address returned")
		}
		errs = append(errs, fmt.Errorf("DNS server %s: %w", servers[i], err))
	}
	if len(errs) == 0 {
		return nil, fmt.Errorf("no DNS servers configured for %q", host)
	}
	return nil, errors.Join(errs...)
}

func lookupViaAndroidDNSServer(ctx context.Context, host string, server netip.Addr) ([]netip.Addr, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, androidDNSAttemptTimeout)
	defer cancel()
	dialer := &net.Dialer{Timeout: androidDNSDialTimeout}
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			// Go's resolver supplies its built-in loopback server address;
			// ignore that and use the real Android-provided DNS server.
			return dialer.DialContext(ctx, network, net.JoinHostPort(server.String(), "53"))
		},
	}
	return resolver.LookupNetIP(attemptCtx, "ip", host)
}
