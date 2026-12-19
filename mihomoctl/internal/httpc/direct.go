package httpc

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"
)

// HostResolver turns a hostname into real addresses for a direct fetch. It is
// intentionally only consulted for hostnames: IP literals never need DNS.
type HostResolver func(ctx context.Context, host string) ([]netip.Addr, error)

const directDialAttemptTimeout = 5 * time.Second

// newDirectDialer builds the DialContext used only for direct HTTP requests.
// It uses the default per-address attempt timeout.
func newDirectDialer(resolve HostResolver, dial func(context.Context, string, string) (net.Conn, error)) func(context.Context, string, string) (net.Conn, error) {
	return newDirectDialerWithTimeout(resolve, dial, directDialAttemptTimeout)
}

// newDirectDialerWithTimeout bounds both the resolver call and each connect
// attempt by attemptTimeout. The connection stays a plain TCP socket:
// http.Transport still performs TLS with the original hostname as SNI and
// sends the original Host header. Only the address handed to the kernel
// changes from a FakeIP to a real address.
func newDirectDialerWithTimeout(resolve HostResolver, dial func(context.Context, string, string) (net.Conn, error), attemptTimeout time.Duration) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if attemptTimeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, attemptTimeout)
			defer cancel()
		}
		if network != "tcp" && network != "tcp4" && network != "tcp6" {
			return nil, fmt.Errorf("direct dial: unsupported network %q", network)
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("direct dial: invalid address: %w", err)
		}
		if _, err := netip.ParseAddr(host); err == nil {
			return dial(ctx, network, addr)
		}
		ips, err := resolve(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("direct dial: resolve %q: %w", host, err)
		}
		candidates := dialCandidates(ips, network)
		if len(candidates) == 0 {
			return nil, fmt.Errorf("direct dial: %q resolved to no usable address", host)
		}
		perAddrTimeout := attemptTimeout
		if perAddrTimeout <= 0 {
			perAddrTimeout = directDialAttemptTimeout
		}
		var errs []error
		for _, ip := range candidates {
			attemptCtx, cancel := context.WithTimeout(ctx, perAddrTimeout)
			conn, derr := dial(attemptCtx, network, net.JoinHostPort(ip.String(), port))
			cancel()
			if derr == nil {
				return conn, nil
			}
			errs = append(errs, fmt.Errorf("%s: %w", ip, derr))
			if ctx.Err() != nil {
				break
			}
		}
		return nil, fmt.Errorf("direct dial: connect to %q failed: %w", host, errors.Join(errs...))
	}
}

func dialCandidates(ips []netip.Addr, network string) []netip.Addr {
	seen := make(map[netip.Addr]struct{}, len(ips))
	out := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		if !ip.IsValid() {
			continue
		}
		ip = ip.Unmap()
		if network == "tcp4" && !ip.Is4() {
			continue
		}
		if network == "tcp6" && !ip.Is6() {
			continue
		}
		if _, ok := seen[ip]; ok {
			continue
		}
		seen[ip] = struct{}{}
		out = append(out, ip)
	}
	return out
}
