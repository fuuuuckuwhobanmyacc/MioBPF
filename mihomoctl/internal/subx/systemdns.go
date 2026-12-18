package subx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"time"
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
	out, err := exec.CommandContext(cmdCtx, dumpsys, "connectivity").Output()
	if err != nil {
		return nil
	}
	return parseAndroidDNSServers(out)
}

// parseAndroidDNSServers extracts the DnsAddresses fields printed by
// ConnectivityService. Only addresses are retained; the surrounding output
// contains unrelated network details and is never logged.
func parseAndroidDNSServers(out []byte) []netip.Addr {
	var servers []netip.Addr
	seen := make(map[netip.Addr]struct{})
	for _, line := range strings.Split(string(out), "\n") {
		const label = "DnsAddresses:"
		i := strings.Index(line, label)
		if i < 0 {
			continue
		}
		rest := line[i+len(label):]
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			continue
		}
		for _, field := range strings.Split(rest[:end], ",") {
			value := strings.TrimSpace(field)
			value = strings.TrimPrefix(value, "[")
			value = strings.TrimSpace(value)
			value = strings.TrimPrefix(value, "/")
			value = strings.TrimSpace(value)
			ip, err := netip.ParseAddr(value)
			if err != nil {
				continue
			}
			ip = ip.Unmap()
			if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() {
				continue
			}
			if _, ok := seen[ip]; ok {
				continue
			}
			seen[ip] = struct{}{}
			servers = append(servers, ip)
		}
	}
	return servers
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
