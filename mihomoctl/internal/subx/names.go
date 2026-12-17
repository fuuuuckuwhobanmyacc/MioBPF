package subx

import (
	"encoding/base64"
	"fmt"
	"mime"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"mihomoctl/internal/errs"
)

const maxNameRunes = 48

var (
	forbiddenNameChars = regexp.MustCompile(`[\\/:*?"<>|\p{Cc}]`)
	cdStarRe           = regexp.MustCompile(`(?i)filename\*\s*=\s*(?:utf-8|iso-8859-1)''([^;]+)`)
	cdQuotedRe         = regexp.MustCompile(`(?i)filename\s*=\s*"((?:\\.|[^"])*)"`)
	cdPlainRe          = regexp.MustCompile(`(?i)filename\s*=\s*([^;]+)`)
)

// validateName accepts Unicode display names (e.g. Chinese airport titles) while
// still blocking path separators, control characters and path traversal.
func validateName(name string) error {
	if name == "" {
		return errs.New(errs.CodeUsage, "invalid subscription name: empty")
	}
	if name != strings.TrimSpace(name) {
		return errs.New(errs.CodeUsage, "invalid subscription name %q: must not start or end with whitespace", name)
	}
	if utf8.RuneCountInString(name) > maxNameRunes {
		return errs.New(errs.CodeUsage, "invalid subscription name: longer than %d characters", maxNameRunes)
	}
	if name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return errs.New(errs.CodeUsage, "invalid subscription name %q: must not start with '.'", name)
	}
	if forbiddenNameChars.MatchString(name) {
		return errs.New(errs.CodeUsage, "invalid subscription name %q: must not contain \\ / : * ? \" < > | or control characters", name)
	}
	return nil
}

// sanitizeAutoName normalizes an airport-provided title into a safe display name.
func sanitizeAutoName(raw string) string {
	s := strings.TrimSpace(raw)
	s = forbiddenNameChars.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, ". ")
	if s == "." || s == ".." {
		return ""
	}
	if r := []rune(s); len(r) > maxNameRunes {
		s = strings.TrimSpace(string(r[:maxNameRunes]))
	}
	return s
}

// decodeProfileTitle decodes the Profile-Title header variants seen in the wild:
// plain UTF-8, "base64:<data>", or RFC 2047 encoded words.
func decodeProfileTitle(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if len(s) >= 7 && strings.EqualFold(s[:7], "base64:") {
		enc := strings.TrimSpace(s[7:])
		for _, dec := range []*base64.Encoding{
			base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
		} {
			if b, err := dec.DecodeString(enc); err == nil {
				s = string(b)
				break
			}
		}
	} else if strings.HasPrefix(s, "=?") {
		if w, err := new(mime.WordDecoder).DecodeHeader(s); err == nil {
			s = w
		}
	}
	return strings.TrimSpace(s)
}

func filenameFromDisposition(cd string) string {
	cd = strings.TrimSpace(cd)
	if cd == "" {
		return ""
	}
	if m := cdStarRe.FindStringSubmatch(cd); len(m) == 2 {
		if v, err := url.PathUnescape(strings.TrimSpace(m[1])); err == nil && v != "" {
			return v
		}
	}
	if m := cdQuotedRe.FindStringSubmatch(cd); len(m) == 2 {
		v := strings.ReplaceAll(m[1], `\"`, `"`)
		if v != "" {
			return v
		}
	}
	if m := cdPlainRe.FindStringSubmatch(cd); len(m) == 2 {
		return strings.Trim(strings.TrimSpace(m[1]), `"`)
	}
	return ""
}

func stripNameExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".yaml", ".yml", ".txt", ".conf":
		return strings.TrimSuffix(name, filepath.Ext(name))
	}
	return name
}

// autoName derives a subscription name using the same priority as NetProxy:
// Profile-Title -> Content-Disposition filename -> URL host / local filename -> "订阅".
func autoName(f *fetched, src string) string {
	if title := decodeProfileTitle(f.profileTitle); title != "" {
		if n := sanitizeAutoName(title); n != "" {
			return n
		}
	}
	if fn := filenameFromDisposition(f.disposition); fn != "" {
		if n := sanitizeAutoName(stripNameExt(fn)); n != "" {
			return n
		}
	}
	src = strings.TrimSpace(src)
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		if u, err := url.Parse(src); err == nil {
			host := strings.TrimPrefix(u.Hostname(), "www.")
			if n := sanitizeAutoName(host); n != "" {
				return n
			}
		}
	} else {
		local := strings.TrimPrefix(src, "file://")
		if n := sanitizeAutoName(stripNameExt(filepath.Base(local))); n != "" {
			return n
		}
	}
	return "订阅"
}

// uniqueAutoName appends " (2)", " (3)"... when an auto-derived name collides.
func uniqueAutoName(meta *Meta, base string) string {
	base = sanitizeAutoName(base)
	if base == "" {
		base = "订阅"
	}
	if _, exists := meta.Subscriptions[base]; !exists {
		return base
	}
	for i := 2; i < 1000; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		r := []rune(base)
		limit := maxNameRunes - utf8.RuneCountInString(suffix)
		if limit < 1 {
			limit = 1
		}
		if len(r) > limit {
			r = r[:limit]
		}
		cand := strings.TrimSpace(string(r)) + suffix
		if _, exists := meta.Subscriptions[cand]; !exists {
			return cand
		}
	}
	return fmt.Sprintf("%s (%d)", base, time.Now().Unix()%100000)
}
