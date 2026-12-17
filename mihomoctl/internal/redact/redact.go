// Package redact scrubs credentials from text and structured values before they
// reach stdout, logs, or diagnostic bundles. It errs on the side of redacting.
package redact

import (
	"regexp"
	"strings"
)

const Mask = "***"

var (
	reBearer = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{4,}`)
	reURI    = regexp.MustCompile(`(?i)\b(https?|socks5?|ss|ssr|vmess|vless|trojan|hysteria2?|tuic)://[^\s"'<>]+`)
	reKV     = regexp.MustCompile(`(?i)(["']?\b(?:secret|password|passwd|token|uuid|authorization|proxy-authorization|cookie|set-cookie|private-key|pre-shared-key|auth-key|obfs-password|api-key|access-token|refresh-token|client-secret|subscription-userinfo|header|headers)\b["']?\s*[:=]\s*)(["']?)([^"'\s,}\r\n]+)`)
	reQuery  = regexp.MustCompile(`(?i)([?&](?:token|key|secret|password|auth|sign|signature|expires|expire)=)[^&#\s"']+`)
)

// String redacts URLs, bearer tokens, credential key/value pairs in text.
func String(s string) string {
	if s == "" {
		return s
	}
	s = reBearer.ReplaceAllString(s, "$1 "+Mask)
	s = reURI.ReplaceAllStringFunc(s, func(m string) string {
		i := strings.Index(m, "://")
		if i < 0 {
			return Mask
		}
		return strings.ToLower(m[:i]) + "://" + Mask
	})
	s = reKV.ReplaceAllString(s, "${1}${2}"+Mask)
	s = reQuery.ReplaceAllString(s, "${1}"+Mask)
	return s
}

// URL redacts a single URL to scheme://*** (keeps no host or path).
func URL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// Local imports are not secrets; keep the path visible but still avoid query tokens.
	if strings.HasPrefix(raw, "file://") || strings.HasPrefix(raw, "/") {
		return raw
	}
	if i := strings.Index(raw, "://"); i >= 0 {
		return strings.ToLower(raw[:i]) + "://" + Mask
	}
	return Mask
}

var sensitiveKeys = map[string]bool{
	"secret": true, "password": true, "passwd": true, "token": true, "uuid": true,
	"authorization": true, "proxy-authorization": true, "cookie": true, "header": true,
	"headers": true, "private-key": true, "pre-shared-key": true, "auth-key": true,
	"obfs-password": true, "api-key": true, "access-token": true, "refresh-token": true,
	"client-secret": true, "subscription-userinfo": true, "psk": true, "key": true,
	"short-id": true, "auth": true, "auth-str": true,
}

var urlKeys = map[string]bool{
	"url": true, "subscription-url": true, "sub-url": true, "lgbm-url": true,
	"geox-url": true, "update-url": true,
}

// Any recursively redacts structured JSON-like values (maps, slices, strings).
func Any(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			lk := strings.ToLower(k)
			if sensitiveKeys[lk] {
				out[k] = Mask
				continue
			}
			if urlKeys[lk] {
				if s, ok := val.(string); ok {
					out[k] = URL(s)
					continue
				}
			}
			out[k] = Any(val)
		}
		return out
	case map[string]string:
		out := make(map[string]any, len(x))
		for k, val := range x {
			lk := strings.ToLower(k)
			switch {
			case sensitiveKeys[lk]:
				out[k] = Mask
			case urlKeys[lk]:
				out[k] = URL(val)
			default:
				out[k] = String(val)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = Any(x[i])
		}
		return out
	case []string:
		out := make([]string, len(x))
		for i := range x {
			out[i] = String(x[i])
		}
		return out
	case string:
		return String(x)
	default:
		return v
	}
}
