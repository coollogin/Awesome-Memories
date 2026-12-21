package metadata

import (
	"fmt"
	"strings"

	"golang.org/x/text/language"
)

const (
	LanguageUndefined = "und"
	LanguageDefault   = "x-default"
)

// NormalizeSource trims and deduplicates tags, canonicalizes description
// languages, collapses identical language duplicates and records differing
// duplicates separately.
func NormalizeSource(snapshot SourceSnapshot) NormalizedSource {
	result := NormalizedSource{
		Source:       snapshot.Source,
		Present:      snapshot.Present,
		MetadataDate: cloneTime(snapshot.MetadataDate),
	}

	seenTags := make(map[string]struct{}, len(snapshot.Tags))
	for _, raw := range snapshot.Tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if _, exists := seenTags[tag]; exists {
			continue
		}
		seenTags[tag] = struct{}{}
		result.Tags = append(result.Tags, tag)
	}

	type langGroup struct {
		lang  string
		texts []string
	}
	groups := make(map[string]*langGroup)
	order := make([]string, 0, len(snapshot.Descriptions))

	for _, desc := range snapshot.Descriptions {
		if strings.TrimSpace(desc.Text) == "" {
			continue
		}
		lang, diagnostic := canonicalLanguage(desc.Lang)
		if diagnostic != "" {
			result.Diagnostics = append(result.Diagnostics, diagnostic)
		}

		group, exists := groups[lang]
		if !exists {
			group = &langGroup{lang: lang}
			groups[lang] = group
			order = append(order, lang)
		}
		if !containsString(group.texts, desc.Text) {
			group.texts = append(group.texts, desc.Text)
		}
	}

	for _, lang := range order {
		group := groups[lang]
		if len(group.texts) == 1 {
			result.Descriptions = append(result.Descriptions, Description{Lang: lang, Text: group.texts[0]})
			continue
		}
		result.Duplicates = append(result.Duplicates, DuplicateLang{
			Lang:  group.lang,
			Texts: append([]string{}, group.texts...),
		})
	}

	for _, duplicate := range snapshot.Duplicates {
		result.Duplicates = append(result.Duplicates, DuplicateLang{
			Lang:  duplicate.Lang,
			Texts: append([]string{}, duplicate.Texts...),
		})
	}

	return result
}

func canonicalLanguage(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return LanguageUndefined, "missing xml:lang; normalized to und"
	}
	if strings.EqualFold(trimmed, LanguageDefault) {
		return LanguageDefault, ""
	}
	if !validLanguageTagSyntax(trimmed) {
		return LanguageUndefined, fmt.Sprintf("invalid xml:lang %q; normalized to und", raw)
	}

	if _, err := language.Parse(trimmed); err != nil {
		return LanguageUndefined, fmt.Sprintf("invalid xml:lang %q; normalized to und", raw)
	}

	canonical := canonicalizeLanguageCase(trimmed)
	return canonical, ""
}

func validLanguageTagSyntax(tag string) bool {
	if tag == "" || len(tag) > 64 || tag[0] == '-' || tag[len(tag)-1] == '-' {
		return false
	}
	prevHyphen := false
	for i := 0; i < len(tag); i++ {
		c := tag[i]
		if c == '-' {
			if prevHyphen {
				return false
			}
			prevHyphen = true
			continue
		}
		prevHyphen = false
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func canonicalizeLanguageCase(tag string) string {
	parts := strings.Split(tag, "-")
	out := make([]string, 0, len(parts))
	afterSingleton := false

	for i, part := range parts {
		lower := strings.ToLower(part)
		if i == 0 {
			out = append(out, lower)
			continue
		}
		if len(part) == 1 {
			afterSingleton = true
			out = append(out, lower)
			continue
		}
		if afterSingleton {
			out = append(out, lower)
			continue
		}
		switch {
		case len(part) == 4 && isASCIIAlpha(part):
			out = append(out, strings.ToUpper(part[:1])+strings.ToLower(part[1:]))
		case (len(part) == 2 && isASCIIAlpha(part)) || (len(part) == 3 && isASCIIDigit(part)):
			out = append(out, strings.ToUpper(part))
		default:
			out = append(out, lower)
		}
	}

	return strings.Join(out, "-")
}

func isASCIIAlpha(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return len(s) > 0
}

func isASCIIDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// CanonicalizeLanguage returns the canonical BCP 47 tag (or x-default) and a
// diagnostic when the input required normalization or was invalid.
func CanonicalizeLanguage(raw string) (string, string) {
	return canonicalLanguage(raw)
}
