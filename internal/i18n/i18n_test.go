package i18n

import "testing"

// TestPreferredLanguagePicksChineseVariants 校验系统语言标签能区分简繁体和英语。
func TestPreferredLanguagePicksChineseVariants(t *testing.T) {
	if got := PreferredLanguage([]string{"zh-CN"}); got != Chinese {
		t.Fatalf("zh-CN = %v, want Chinese", got)
	}
	if got := PreferredLanguage([]string{"zh-TW"}); got != TraditionalChinese {
		t.Fatalf("zh-TW = %v, want TraditionalChinese", got)
	}
	if got := PreferredLanguage([]string{"en-US", "zh-CN"}); got != English {
		t.Fatalf("en-US first = %v, want English", got)
	}
	if got := PreferredLanguage(nil); got != English {
		t.Fatalf("empty tags = %v, want English", got)
	}
}

// TestResolveAndParseChoice 校验保存值还原和界面语言解析。
func TestResolveAndParseChoice(t *testing.T) {
	if got := ParseChoice("zh-TW"); got != ChoiceZhTW {
		t.Fatalf("ParseChoice(zh-TW) = %q", got)
	}
	if got := ParseChoice("unknown"); got != ChoiceSystem {
		t.Fatalf("ParseChoice(unknown) = %q, want system", got)
	}
	if got := Resolve(ChoiceZhCN, []string{"en-US"}); got != Chinese {
		t.Fatalf("Resolve(zh-CN, en-US) = %v, want Chinese", got)
	}
	if got := Resolve(ChoiceSystem, []string{"zh-HK"}); got != TraditionalChinese {
		t.Fatalf("Resolve(system, zh-HK) = %v, want TraditionalChinese", got)
	}
}
