package httpc

import (
	"net/http"
	"testing"
	"time"
)

func TestNewDirectHasNilProxyAndExplicitProxyURL(t *testing.T) {
	direct := New(Options{Timeout: time.Second})
	dtr, ok := direct.Transport.(*http.Transport)
	if !ok || dtr.Proxy != nil {
		t.Fatalf("direct Transport.Proxy must be explicitly nil: %#v", direct.Transport)
	}
	proxied := New(Options{Timeout: time.Second, ProxyURL: ProxyURL(7890)})
	ptr, ok := proxied.Transport.(*http.Transport)
	if !ok || ptr.Proxy == nil {
		t.Fatal("proxy Transport.Proxy missing")
	}
	req, _ := http.NewRequest("GET", "http://sub.invalid/sub", nil)
	u, err := ptr.Proxy(req)
	if err != nil || u == nil || u.String() != "http://127.0.0.1:7890" {
		t.Fatalf("explicit proxy returned %v,%v", u, err)
	}
}
