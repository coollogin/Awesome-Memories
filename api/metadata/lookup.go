package metadata

import (
	"strconv"
	"strings"
)

type SelectedDescription struct {
	Text          string
	SelectedLang  string
	RequestedLang string
	FallbackUsed  bool
}

func SelectDescription(descriptions []Description, requestedLang string) (SelectedDescription, bool) {
	requestedRaw := strings.TrimSpace(requestedLang)
	requested := ""
	if requestedRaw != "" {
		if canonical, diagnostic := canonicalLanguage(requestedRaw); diagnostic == "" {
			requested = canonical
		} else {
			requested = requestedRaw
		}
	}

	if len(descriptions) == 0 {
		return SelectedDescription{RequestedLang: requested}, false
	}

	if requested != "" {
		if desc, ok := findDescriptionExact(descriptions, requested); ok {
			return selected(desc, requested, false), true
		}

		for _, candidate := range truncationCandidates(requested) {
			if desc, ok := findDescriptionExact(descriptions, candidate); ok {
				return selected(desc, requested, true), true
			}
		}

		primary := primarySubtag(requested)
		if primary != "" {
			for _, desc := range descriptions {
				if primarySubtag(desc.Lang) == primary {
					return selected(desc, requested, true), true
				}
			}
		}
	}

	if desc, ok := findDescriptionExact(descriptions, LanguageDefault); ok {
		return selected(desc, requested, true), true
	}

	return selected(descriptions[0], requested, true), true
}

func selected(desc Description, requested string, fallback bool) SelectedDescription {
	return SelectedDescription{
		Text:          desc.Text,
		SelectedLang:  desc.Lang,
		RequestedLang: requested,
		FallbackUsed:  fallback,
	}
}

func findDescriptionExact(descriptions []Description, lang string) (Description, bool) {
	for _, desc := range descriptions {
		if desc.Lang == lang {
			return desc, true
		}
	}
	return Description{}, false
}

func truncationCandidates(tag string) []string {
	parts := strings.Split(tag, "-")
	candidates := make([]string, 0, len(parts))
	for i := len(parts) - 1; i >= 1; i-- {
		candidates = append(candidates, strings.Join(parts[:i], "-"))
	}
	return candidates
}

func primarySubtag(tag string) string {
	if tag == "" {
		return ""
	}
	if idx := strings.Index(tag, "-"); idx >= 0 {
		return tag[:idx]
	}
	return tag
}

func ParseAcceptLanguage(header string) string {
	bestTag := ""
	bestQ := -1.0
	for _, entry := range strings.Split(header, ",") {
		parts := strings.Split(entry, ";")
		tag := strings.TrimSpace(parts[0])
		if tag == "" {
			continue
		}
		q := 1.0
		for _, param := range parts[1:] {
			param = strings.TrimSpace(param)
			if strings.HasPrefix(strings.ToLower(param), "q=") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64); err == nil && parsed >= 0 && parsed <= 1 {
					q = parsed
				}
			}
		}
		if q > bestQ {
			bestTag = tag
			bestQ = q
		}
	}
	return bestTag
}
