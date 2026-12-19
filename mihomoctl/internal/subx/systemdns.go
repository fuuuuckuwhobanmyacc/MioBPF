package subx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"time"

	"mihomoctl/internal/androidnet"
)

const (
	androidDNSCommandTimeout = 5 * time.Second
	androidDNSAttemptTimeout = 5 * time.Second
	androidDNSDialTimeout    = 3 * time.Second
)

// androidSystemDNSServers reads the DNS servers Android assigned to the
// current networks. A statically linked Go binary has no /etc/resolv.conf on
// Android and its built-in net.DefaultResolver falls back to loopback:53,
// which only works while eBPF/mihomo is there to intercept it. With the core
// stopped we must query the real network-provided servers ourselves.
func androidSystemDNSServers(ctx context.Context) []netip.Addr {
	const dumpsys = "/system/bin/dumpsys"
	if _, err := os.Stat(dumpsys); err != nil {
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

func lookupWithSystemDNSServers(ctx context.Context, host string, servers []netip.Addr, lookup systemServerLookup) ([]netip.Addr, error) {
	var errs []error
	for _, server := range servers {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		ips, err := lookup(ctx, host, server)
		if len(ips) > 0 {
			if usable := dedupeAddrs(ips); len(usable) > 0 {
				return usable, nil
			}
		}
		if err == nil {
			err = errors.New("no address returned")
		}
		errs = append(errs, fmt.Errorf("DNS server %s: %w", server, err))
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
