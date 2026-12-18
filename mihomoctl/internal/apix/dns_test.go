package apix

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestQueryDNSDecodesAnswerAndSendsAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/dns/query" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got, want := r.Header.Get("Authorization"), "Bearer test-secret"; got != want {
			t.Errorf("Authorization = %q, want %q", got, want)
		}
		if r.URL.Query().Get("name") != "sub.invalid" || r.URL.Query().Get("type") != "A" {
			t.Errorf("query = %v", r.URL.Query())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"Status": 0, "TC": false,
			"Answer": [
				{"name":"sub.invalid.","type":5,"TTL":60,"data":"edge.invalid."},
				{"name":"edge.invalid.","type":1,"TTL":30,"data":"203.0.113.7"}
			]
		}`))
	}))
	defer srv.Close()
	client := New(srv.URL, "test-secret")
	resp, err := client.QueryDNS(context.Background(), "sub.invalid", "A")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 0 || resp.TC || len(resp.Answer) != 2 {
		t.Fatalf("response = %+v", resp)
	}
	if resp.Answer[0].Type != 5 || resp.Answer[0].Data != "edge.invalid." {
		t.Fatalf("CNAME = %+v", resp.Answer[0])
	}
	if a := resp.Answer[1]; a.Type != 1 || a.TTL != 30 || a.Data != "203.0.113.7" {
		t.Fatalf("A = %+v", a)
	}
}

func TestQueryDNSLeavesDNSRCodeToCaller(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Status":3,"TC":false}`))
	}))
	defer srv.Close()
	resp, err := New(srv.URL, "").QueryDNS(context.Background(), "missing.invalid", "A")
	if err != nil {
		t.Fatalf("HTTP 200 with DNS RCODE must decode without a transport error: %v", err)
	}
	if resp.Status != 3 || len(resp.Answer) != 0 {
		t.Fatalf("response = %+v", resp)
	}
}
