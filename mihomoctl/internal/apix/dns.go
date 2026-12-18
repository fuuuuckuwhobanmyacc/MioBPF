package apix

import (
	"context"
	"net/url"
)

// DNSRecord is one resource record returned by the controller's /dns/query
// endpoint. Type uses the DNS RR type numbers (1=A, 5=CNAME, 28=AAAA).
type DNSRecord struct {
	Name string `json:"name"`
	Type uint16 `json:"type"`
	TTL  uint32 `json:"TTL"`
	Data string `json:"data"`
}

// DNSResponse is the JSON response of GET /dns/query. Status is the DNS RCODE
// and may be non-zero even when the HTTP request itself returned 200.
type DNSResponse struct {
	Status int         `json:"Status"`
	TC     bool        `json:"TC"`
	Answer []DNSRecord `json:"Answer"`
}

// QueryDNS asks the running core's resolver for a real upstream answer. The
// controller endpoint calls resolver.DefaultResolver directly, so this does
// not pass through the DNS server's FakeIP/mapping middleware.
func (c *Client) QueryDNS(ctx context.Context, name, qtype string) (*DNSResponse, error) {
	q := url.Values{}
	q.Set("name", name)
	q.Set("type", qtype)
	var out DNSResponse
	if err := c.GetJSON(ctx, "/dns/query", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
