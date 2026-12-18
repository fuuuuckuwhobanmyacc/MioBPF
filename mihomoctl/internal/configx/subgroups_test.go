package configx

import (
	"regexp"
	"testing"
)

func TestDefaultExcludeFilterCoversInfoAndSectionPlaceholderNodes(t *testing.T) {
	re, err := regexp.Compile(EffectiveExcludeFilter(""))
	if err != nil {
		t.Fatal(err)
	}
	excluded := []string{
		"[供应商 A] 剩余流量：8702.65 GB",
		"[供应商 A] 套餐到期：2028-04-19",
		"[供应商 A] 官网:https://example.invalid",
		"[供应商 A] tg群：https://t.me/example",
		"[供应商 A] -----VIP CN-国内免流区-----",
		"[供应商 A] -----VIP国外免流区-----",
		"[供应商 C] ---连不上的时候请更新订阅---",
		"[供应商 C] 官网地址：www.example.invalid",
	}
	for _, name := range excluded {
		if !re.MatchString(name) {
			t.Errorf("default exclude-filter must remove info/placeholder node %q", name)
		}
	}
	legitimate := []string{
		"[供应商 B] 🇯🇵日本•移联01",
		"[供应商 B] 🇸🇬新加坡•移联02",
		"[供应商 C] [Hy2]香港-01|2.0X",
		"[供应商 C] [vLess]美国-01|1.0X",
		"[供应商 A] CN-云南 01 | ws 80 | 1x",
	}
	for _, name := range legitimate {
		if re.MatchString(name) {
			t.Errorf("default exclude-filter must not remove real node %q", name)
		}
	}
}
