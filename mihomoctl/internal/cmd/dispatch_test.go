package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"mihomoctl/internal/errs"
)

func TestDispatchVersionIsAStructuredValue(t *testing.T) {
	val, err := Dispatch([]string{"version"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := val.(map[string]any)
	if !ok {
		t.Fatalf("version returned %T, want map[string]any", val)
	}
	if m["name"] != "mihomoctl" || m["version"] != Version || m["ok"] != true {
		t.Fatalf("version value = %#v", m)
	}
}

func TestDispatchHelpAndUsageErrors(t *testing.T) {
	val, err := Dispatch([]string{"help"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	h, ok := val.(HelpResult)
	if !ok || h.Text == "" || !strings.Contains(h.Text, "mihomoctl") {
		t.Fatalf("help value = %#v (ok=%v)", val, ok)
	}

	for _, args := range [][]string{{}, {"no-such-command"}} {
		_, err := Dispatch(args, nil)
		e, ok := err.(*errs.Error)
		if !ok || e.Code != errs.CodeUsage || e.Exit != 1 {
			t.Fatalf("Dispatch(%q) error = %#v, want usage error with exit 1", args, err)
		}
	}
}

func decodeOneJSON(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("output is not a JSON object: %v\n%s", err, data)
	}
	return out
}

func TestPrintResultFormatsCLIOutcomes(t *testing.T) {
	t.Run("success value", func(t *testing.T) {
		var buf bytes.Buffer
		code := printResult(&buf, map[string]any{"ok": true, "value": 42}, nil)
		if code != 0 {
			t.Fatalf("exit = %d, want 0", code)
		}
		if got := decodeOneJSON(t, buf.Bytes()); got["ok"] != true || got["value"] != float64(42) {
			t.Fatalf("payload = %#v", got)
		}
		if !strings.HasSuffix(buf.String(), "\n") {
			t.Fatal("JSON output lacks trailing newline")
		}
	})

	t.Run("help is plain text", func(t *testing.T) {
		var buf bytes.Buffer
		code := printResult(&buf, HelpResult{Text: "usage text\n"}, nil)
		if code != 0 || buf.String() != "usage text\n" {
			t.Fatalf("exit=%d output=%q", code, buf.String())
		}
	})

	t.Run("typed error envelope", func(t *testing.T) {
		var buf bytes.Buffer
		code := printResult(&buf, nil, errs.New(errs.CodeValidate, "bad config"))
		if code != 1 {
			t.Fatalf("exit = %d, want 1", code)
		}
		got := decodeOneJSON(t, buf.Bytes())
		if got["ok"] != false {
			t.Fatalf("ok = %#v, want false", got["ok"])
		}
		e, _ := got["error"].(map[string]any)
		if e["code"] != errs.CodeValidate || e["message"] != "bad config" {
			t.Fatalf("error envelope = %#v", got)
		}
	})

	t.Run("partial failure keeps its payload", func(t *testing.T) {
		var buf bytes.Buffer
		payload := map[string]any{"ok": false, "failed": 1, "total": 2}
		code := printResult(&buf, nil, &partialFailure{Value: payload})
		if code != 1 {
			t.Fatalf("exit = %d, want 1", code)
		}
		got := decodeOneJSON(t, buf.Bytes())
		if got["failed"] != float64(1) || got["total"] != float64(2) {
			t.Fatalf("partial payload = %#v", got)
		}
		if _, hasError := got["error"]; hasError {
			t.Fatalf("partial payload should not be wrapped in an error envelope: %#v", got)
		}
	})
}

func TestErrorInfoAndPartialValueClassification(t *testing.T) {
	code, msg, exit := ErrorInfo(errs.New(errs.CodeFetch, "network down"))
	if code != errs.CodeFetch || msg != "network down" || exit != 1 {
		t.Fatalf("ErrorInfo = %q, %q, %d", code, msg, exit)
	}
	e := errs.New(errs.CodeUsage, "usage")
	e.Exit = 7
	if _, _, exit = ErrorInfo(e); exit != 7 {
		t.Fatalf("ErrorInfo dropped errs.Error.Exit: got %d, want 7", exit)
	}

	payload := map[string]any{"ok": false}
	err := &partialFailure{Value: payload}
	got, ok := PartialValue(err)
	if !ok || got == nil {
		t.Fatal("PartialValue did not recognize partialFailure")
	}
	if code, _, exit = ErrorInfo(err); code != "partial_failure" || exit != 1 {
		t.Fatalf("ErrorInfo(partialFailure) = %q, exit %d", code, exit)
	}
	if _, ok := PartialValue(errs.New(errs.CodeInternal, "x")); ok {
		t.Fatal("PartialValue recognized a non-partial error")
	}
}
