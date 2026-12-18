package subx

import (
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
	"mihomoctl/internal/errs"
)

var userInfoRe = regexp.MustCompile(`(?i)(upload|download|total|expire)\s*=\s*([0-9]+)`)

func ParseUserInfo(header string) *UserInfo {
	header = strings.TrimSpace(header)
	if header == "" {
		return nil
	}
	ui := &UserInfo{}
	found := false
	for _, m := range userInfoRe.FindAllStringSubmatch(header, -1) {
		val, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil {
			continue
		}
		switch strings.ToLower(m[1]) {
		case "upload":
			ui.Upload = val
			found = true
		case "download":
			ui.Download = val
			found = true
		case "total":
			ui.Total = val
			found = true
		case "expire":
			ui.Expire = val
			found = true
		}
	}
	if !found {
		return nil
	}
	return ui
}

type parsedSub struct {
	NodeCount int
	Names     []string
	Types     map[string]string
}

func validateSubscription(data []byte) (*parsedSub, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, errs.New(errs.CodeValidate, "subscription file is empty")
	}
	if isHTML(data) {
		return nil, errs.New(errs.CodeValidate, "subscription response is HTML, not Clash/Mihomo YAML")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, errs.New(errs.CodeValidate, "subscription is not valid YAML: %v", err)
	}
	raw, ok := doc["proxies"]
	if !ok {
		return nil, errs.New(errs.CodeValidate, "subscription YAML has no `proxies` section")
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, errs.New(errs.CodeValidate, "subscription `proxies` is empty")
	}
	seen := map[string]bool{}
	ps := &parsedSub{Types: map[string]string{}}
	for i, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, errs.New(errs.CodeValidate, "proxies[%d] is not a mapping", i)
		}
		name, _ := m["name"].(string)
		typ, _ := m["type"].(string)
		if strings.TrimSpace(name) == "" {
			return nil, errs.New(errs.CodeValidate, "proxies[%d] has no name", i)
		}
		if strings.TrimSpace(typ) == "" {
			return nil, errs.New(errs.CodeValidate, "proxy %q has no type", name)
		}
		if seen[name] {
			return nil, errs.New(errs.CodeValidate, "duplicate proxy name %q in subscription", name)
		}
		seen[name] = true
		ps.Names = append(ps.Names, name)
		ps.Types[name] = typ
	}
	ps.NodeCount = len(ps.Names)
	return ps, nil
}
