package nvt

import (
	"fmt"
	"os"
	"strings"
)

// Language identifies a supported UI language.
type Language string

const (
	// LangZhHans is Simplified Chinese.
	LangZhHans Language = "zh-hans"
	// LangEnglish is English.
	LangEnglish Language = "en"
)

var currentLanguage = detectLanguage()

// CurrentLanguage returns the active UI language.
func CurrentLanguage() Language {
	return currentLanguage
}

// SetLanguage overrides the UI language, mainly for tests.
func SetLanguage(lang Language) {
	currentLanguage = lang
}

// Languages lists the supported languages.
func Languages() []Language {
	return []Language{LangZhHans, LangEnglish}
}

// detectLanguage picks a language from the environment. NVT_LANG has the
// highest priority, then the usual POSIX locale variables. The default is
// Simplified Chinese.
func detectLanguage() Language {
	for _, key := range []string{"NVT_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return ParseLocale(value)
		}
	}
	return LangZhHans
}

// ParseLocale maps a locale such as "en_US.UTF-8" or "zh_CN" to a supported
// language. Unknown locales fall back to Simplified Chinese.
func ParseLocale(locale string) Language {
	l := strings.ToLower(strings.TrimSpace(locale))
	l = strings.ReplaceAll(l, "_", "-")
	if i := strings.IndexAny(l, ".@"); i >= 0 {
		l = l[:i]
	}

	switch {
	case l == "c" || l == "posix":
		return LangEnglish
	case strings.HasPrefix(l, "en"):
		return LangEnglish
	case strings.HasPrefix(l, "zh"):
		return LangZhHans
	default:
		return LangZhHans
	}
}

// Message is one catalog entry with both translations.
type Message struct {
	ZH string
	EN string
}

// Messages returns a copy of the message catalog.
func Messages() map[string]Message {
	out := make(map[string]Message, len(messages))
	for id, msg := range messages {
		out[id] = Message{ZH: msg.ZH, EN: msg.EN}
	}
	return out
}

// T returns the message with the given catalog ID for the active language.
// args are applied with fmt.Sprintf. Use %s instead of %w here and wrap
// errors with fmt.Errorf("%s: %w", T(...), err).
func T(id string, args ...any) string {
	msg, ok := messages[id]
	if !ok {
		// Keep a missing ID visible instead of silently printing nothing.
		msg = message{ZH: id, EN: id}
	}
	text := msg.ZH
	if currentLanguage == LangEnglish {
		text = msg.EN
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}
