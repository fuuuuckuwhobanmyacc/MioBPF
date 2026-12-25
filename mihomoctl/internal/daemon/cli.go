package daemon

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mihomoctl/internal/cgroupx"
)

func envSocket() string {
	if s := os.Getenv("MIHOMO_DAEMON_SOCK"); s != "" {
		return s
	}
	return DefaultSocketAddress
}

func commonFlags(name string) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	sock := fs.String("socket", envSocket(), "Unix socket address (@name for abstract)")
	return fs, sock
}

// Main is the CLI entry for `mihomoctl daemon ...`. It is handled by main.go
// before cmd.Run so it is never reachable through the daemon exec allowlist.
func Main(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: mihomoctl daemon run|ping|exec|call ...")
		return 2
	}
	switch args[0] {
	case "run":
		return runDaemonCLI(args[1:])
	case "ping":
		return pingCLI(args[1:])
	case "exec":
		return execCLI(args[1:])
	case "call":
		return callCLI(args[1:])
	default:
		fmt.Fprintln(os.Stderr, "usage: mihomoctl daemon run|ping|exec|call ...")
		return 2
	}
}

func runDaemonCLI(args []string) int {
	fs, sock := commonFlags("daemon run")
	pl := fs.String("packages-list", DefaultPackagesListPath(), "packages.list path (tests)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: mihomoctl daemon run [--socket ADDR] [--packages-list PATH]")
		return 2
	}
	// Task #020 (v3 stage 2): the daemon is a mihomoctl process and belongs in
	// the bypass isolation cgroup. At an early boot the cgroup v2 hierarchy may
	// not be ready yet; dispatched exec requests retry placement (see
	// cmd.Dispatch), so a miss here is not fatal.
	cgroupx.PlaceSelfBypass()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Task #021 (v3 stage 3): the protection circuit breaker monitor evaluates
	// the sliding-window signals inside the long-lived daemon and trips exactly
	// once per storm (full-exclusion fallback + cooldown lock + no automatic
	// recovery). Observations are best-effort; see monitor.go.
	startBreakerMonitor(ctx)
	// Task #022a (v3 stage 3-2a): the lightweight TTL-rescue expiry watch runs
	// alongside it and revokes an expired rescue window with one rebuild + hot
	// reload, without depending on any user action.
	startRescueWatch(ctx)
	srv := NewServer(ServerOptions{Socket: *sock, PackagesList: *pl})
	if err := srv.Serve(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "daemon: %v\n", err)
		return 1
	}
	return 0
}

func callDaemon(sock string, req *Request, timeout time.Duration) (*Response, error) {
	conn, err := net.DialTimeout("unix", sock, 3*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := WriteFrame(conn, req); err != nil {
		return nil, err
	}
	body, err := ReadFrame(conn)
	if err != nil {
		return nil, err
	}
	var resp Response
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

func printResponse(resp *Response) {
	out, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "daemon response encode: %v\n", err)
		return
	}
	fmt.Println(string(out))
}

func pingCLI(args []string) int {
	fs, sock := commonFlags("daemon ping")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: mihomoctl daemon ping [--socket ADDR]")
		return 2
	}
	resp, err := callDaemon(*sock, &Request{V: ProtocolVersion, ID: "cli-ping", Method: "meta.version"}, 5*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "daemon ping: %v\n", err)
		return 2
	}
	printResponse(resp)
	if !resp.OK {
		return 1
	}
	return 0
}

func execCLI(args []string) int {
	fs, sock := commonFlags("daemon exec")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	argv := fs.Args()
	if len(argv) == 0 {
		fmt.Fprintln(os.Stderr, "usage: mihomoctl daemon exec [--socket ADDR] -- <argv...>")
		return 2
	}
	params, err := json.Marshal(execParams{Argv: argv})
	if err != nil {
		fmt.Fprintf(os.Stderr, "daemon exec: %v\n", err)
		return 2
	}
	req := &Request{V: ProtocolVersion, ID: "cli-exec", Method: "exec", Params: params}
	resp, err := callDaemon(*sock, req, 60*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "daemon exec: %v\n", err)
		return 2
	}
	printResponse(resp)
	if !resp.OK {
		return 1
	}
	return 0
}

// callCLI sends a pre-built request JSON file. It is a debugging helper for
// the non-exec RPCs (api.request/logs.tail/file.read) and is never exposed
// through the RPC allowlist.
func callCLI(args []string) int {
	fs, sock := commonFlags("daemon call")
	reqPath := fs.String("request", "", "path to a request JSON file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *reqPath == "" || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: mihomoctl daemon call --request FILE [--socket ADDR]")
		return 2
	}
	data, err := os.ReadFile(*reqPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "daemon call: %v\n", err)
		return 2
	}
	var req Request
	if err := json.Unmarshal(data, &req); err != nil {
		fmt.Fprintf(os.Stderr, "daemon call: invalid request JSON: %v\n", err)
		return 2
	}
	resp, err := callDaemon(*sock, &req, 240*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "daemon call: %v\n", err)
		return 2
	}
	printResponse(resp)
	if !resp.OK {
		return 1
	}
	return 0
}
