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
		"[免流云机场] 剩余流量：8702.65 GB",
		"[免流云机场] 套餐到期：2028-04-19",
		"[免流云机场] 官网:https://mly1.1230658.xyz/mly",
		"[免流云机场] tg群：https://t.me/mly_cloud",
		"[免流云机场] -----VIP CN-国内免流区-----",
		"[免流云机场] -----VIP国外免流区-----",
		"[水牛云] ---连不上的时候请更新订阅---",
		"[水牛云] 官网地址：www.水牛云.org",
	}
	for _, name := range excluded {
		if !re.MatchString(name) {
			t.Errorf("default exclude-filter must remove info/placeholder node %q", name)
		}
	}
	legitimate := []string{
		"[吹雪云] 🇯🇵日本•移联01",
		"[吹雪云] 🇸🇬新加坡•移联02",
		"[水牛云] [Hy2]香港-01|2.0X",
		"[水牛云] [vLess]美国-01|1.0X",
		"[免流云机场] CN-云南 01 | ws 80 | 1x",
	}
	for _, name := range legitimate {
		if re.MatchString(name) {
			t.Errorf("default exclude-filter must not remove real node %q", name)
		}
	}
}
