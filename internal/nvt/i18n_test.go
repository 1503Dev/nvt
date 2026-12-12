package nvt

import "testing"

func TestParseLocale(t *testing.T) {
	cases := map[string]Language{
		"en":          LangEnglish,
		"en_US.UTF-8": LangEnglish,
		"EN-us":       LangEnglish,
		"zh_CN.UTF-8": LangZhHans,
		"zh-hans":     LangZhHans,
		"zh_TW":       LangZhHans,
		"C":           LangEnglish,
		"POSIX":       LangEnglish,
		"fr_FR.UTF-8": LangZhHans,
		"":            LangZhHans,
	}
	for in, want := range cases {
		if got := ParseLocale(in); got != want {
			t.Errorf("ParseLocale(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestDetectLanguagePriority(t *testing.T) {
	old := currentLanguage
	defer SetLanguage(old)

	t.Setenv("NVT_LANG", "en")
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	t.Setenv("LANG", "zh_CN.UTF-8")
	if got := detectLanguage(); got != LangEnglish {
		t.Errorf("NVT_LANG should win, got %s", got)
	}

	t.Setenv("NVT_LANG", "")
	if got := detectLanguage(); got != LangZhHans {
		t.Errorf("LC_ALL should be used, got %s", got)
	}
}

func TestT(t *testing.T) {
	old := currentLanguage
	defer SetLanguage(old)

	SetLanguage(LangZhHans)
	if got := T("download.failed.to.download", "v1"); got != "下载 v1 失败" {
		t.Errorf("zh = %q", got)
	}

	SetLanguage(LangEnglish)
	if got := T("download.failed.to.download", "v1"); got != "failed to download v1" {
		t.Errorf("en = %q", got)
	}

	if got := T("no.such.message.id"); got != "no.such.message.id" {
		t.Errorf("missing id = %q", got)
	}
}
