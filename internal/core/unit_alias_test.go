package core

import (
	"testing"
	"unicode/utf8"
)

func TestUnitShortText(t *testing.T) {
	cases := []struct {
		input string
		want  string
		ok    bool
	}{
		{" 通用分包 ", "通用分包", true},
		{"挖机", "挖机", true},
		{"   ", "", false},
		{"", "", false},
		{"一二三四五", "", false},
		{"一二三四五 ", "", false},
		{"A1作业车", "", false},
	}
	for _, tc := range cases {
		got, ok := UnitShortText(tc.input)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("UnitShortText(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}

func TestUnitAliasFourRunesUnique(t *testing.T) {
	units := []string{
		"", "中建三局劳务", "中建三局安装", "中建三局钢构", "浙江建工混凝土",
		"上海宝冶构件", "江苏南通劳务", "华西屋面", "安徽送变电", "场保部",
		"某某市第一建筑工程有限责任公司", "某某市第一建筑工程有限责任公司分公司",
		"测试单位甲", "测试单位乙", "A", "AB", "ABC",
	}
	existing := map[string]string{}
	for _, unit := range units {
		alias := UnitAliasResolve(unit, existing)
		if n := utf8.RuneCountInString(alias); n != 4 {
			t.Fatalf("unit %q alias %q length=%d, want 4", unit, alias, n)
		}
		for otherUnit, otherAlias := range existing {
			if otherAlias == alias {
				t.Fatalf("unit %q alias %q duplicates unit %q", unit, alias, otherUnit)
			}
		}
		// 同一单位名再次解析必须得到同一别名
		if again := UnitAliasResolve(unit, existing); again != alias {
			t.Fatalf("unit %q alias not stable: %q vs %q", unit, alias, again)
		}
		existing[unit] = alias
	}
}

func TestUnitAliasKeepsKnownNamesDistinct(t *testing.T) {
	seen := map[string]string{}
	for _, unit := range []string{
		"中建三局劳务", "中建三局安装", "中建三局钢构",
		"浙江建工混凝土", "上海宝冶构件", "江苏南通劳务", "华西屋面", "安徽送变电",
	} {
		alias := UnitAliasResolve(unit, seen)
		if prev, exists := seen[unit]; exists && prev != alias {
			t.Fatalf("alias for %s changed", unit)
		}
		seen[unit] = alias
	}
	aliases := map[string]string{}
	for unit, alias := range seen {
		if other, dup := aliases[alias]; dup {
			t.Fatalf("unit %s and %s share alias %s", unit, other, alias)
		}
		aliases[alias] = unit
	}
}

func TestUnitAliasResolvePrefersPersisted(t *testing.T) {
	existing := map[string]string{"中建三局劳务": "三局劳务", "某单位": "某单甲乙"}
	if got := UnitAliasResolve(" 中建三局劳务 ", existing); got != "三局劳务" {
		t.Fatalf("persisted alias not reused: %q", got)
	}
	// 旧数据里非四字的别名不沿用，重新生成四字且避开已占用别名
	existing["旧单位"] = "旧名"
	got := UnitAliasResolve("旧单位", existing)
	if got == "旧名" || utf8.RuneCountInString(got) != 4 {
		t.Fatalf("legacy alias should be regenerated, got %q", got)
	}
	if got == "某单甲乙" {
		t.Fatalf("regenerated alias collided with other unit: %q", got)
	}
}
