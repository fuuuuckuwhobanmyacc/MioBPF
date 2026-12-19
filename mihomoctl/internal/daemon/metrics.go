package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"mihomoctl/internal/paths"
	"mihomoctl/internal/proc"
)

type metricsProcParams struct {
	PID int `json:"pid"`
}

type procMetrics struct {
	Ticks   int64
	RSSKB   int64
	TotalKB int64
}

// handleMetricsProc returns the small subset of /proc data the dashboard uses
// for CPU/memory. Only the currently recorded mihomo core pid is readable, so
// the RPC cannot be used as an arbitrary process-info oracle. It takes no
// command lock and never requires the App to call su.
func handleMetricsProc(req *Request) *Response {
	var p metricsProcParams
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &p) != nil || p.PID <= 0 {
		return newErrorResponse(req.ID, "bad_params", "metrics.proc requires params.pid")
	}
	pp := paths.Load()
	corePID := proc.ReadPID(pp)
	if corePID <= 0 || corePID != p.PID || !proc.Alive(corePID) {
		return newErrorResponse(req.ID, "not_found", "metrics.proc pid is not the running core")
	}
	m, err := readProcMetrics(p.PID)
	if err != nil {
		return newErrorResponse(req.ID, "not_found", "cannot read core proc metrics")
	}
	return &Response{
		V:  ProtocolVersion,
		ID: req.ID,
		OK: true,
		Result: map[string]any{
			"ticks":    m.Ticks,
			"rss_kb":   m.RSSKB,
			"total_kb": m.TotalKB,
		},
	}
}

func readProcMetrics(pid int) (*procMetrics, error) {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return nil, err
	}
	ticks, ok := parseProcStatTicks(string(stat))
	if !ok {
		return nil, errors.New("invalid /proc stat")
	}
	m := &procMetrics{Ticks: ticks}
	if status, serr := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid)); serr == nil {
		m.RSSKB = parseVmRSSKB(string(status))
	}
	if meminfo, merr := os.ReadFile("/proc/meminfo"); merr == nil {
		m.TotalKB = parseMemTotalKB(string(meminfo))
	}
	return m, nil
}

// parseProcStatTicks parses utime+stime from /proc/<pid>/stat. Fields after the
// comm field are indexed from the state field (index 0), so utime/stime are
// indices 11 and 12; using the last ')' keeps comm names containing spaces or
// parentheses intact.
func parseProcStatTicks(stat string) (int64, bool) {
	rparen := strings.LastIndexByte(stat, ')')
	if rparen < 0 {
		return 0, false
	}
	tokens := strings.Fields(stat[rparen+1:])
	if len(tokens) < 13 {
		return 0, false
	}
	utime, err := strconv.ParseInt(tokens[11], 10, 64)
	if err != nil {
		return 0, false
	}
	stime, err := strconv.ParseInt(tokens[12], 10, 64)
	if err != nil {
		return 0, false
	}
	return utime + stime, true
}

func parseVmRSSKB(status string) int64 {
	for _, line := range strings.Split(status, "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		fields := strings.Fields(line[len("VmRSS:"):])
		if len(fields) == 0 {
			return 0
		}
		v, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || v < 0 {
			return 0
		}
		return v
	}
	return 0
}

func parseMemTotalKB(meminfo string) int64 {
	for _, line := range strings.Split(meminfo, "\n") {
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line[len("MemTotal:"):])
		if len(fields) == 0 {
			return 0
		}
		v, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil || v < 0 {
			return 0
		}
		return v
	}
	return 0
}
