package metadata

import (
	"strings"
	"time"
)

const (
	ConflictFieldTags        = "tags"
	ConflictFieldDescription = "description"

	ConflictReasonDifferingValues = "differing_values"
	ConflictReasonDuplicateLang   = "duplicate_lang"
	ConflictReasonExternalChange  = "external_change"
	ConflictReasonBothChanged     = "both_changed"

	ResolutionRuleMetadataDateNewer = "metadata_date_newer"
	ResolutionRuleExplicitWriteBack = "explicit_write_back"
)

type ImportSources struct {
	EmbeddedXMP  NormalizedSource
	SidecarXMP   NormalizedSource
	EmbeddedIPTC NormalizedSource
	EmbeddedEXIF NormalizedSource
}

type ResolvedTag struct {
	Value            string
	Origin           string
	SourceModifiedAt *time.Time
}

type ResolvedDescription struct {
	Lang             string
	Text             string
	Origin           string
	SourceModifiedAt *time.Time
}

type ConflictCandidate struct {
	Source       SourceKind `json:"source,omitempty"`
	Origin       string     `json:"origin,omitempty"`
	Lang         string     `json:"lang,omitempty"`
	Tags         []string   `json:"tags,omitempty"`
	Text         string     `json:"text,omitempty"`
	MetadataDate *time.Time `json:"metadata_date,omitempty"`
	Canonical    bool       `json:"canonical,omitempty"`
}

type ResolvedConflict struct {
	Field          string
	Lang           string
	Reason         string
	ResolutionRule string
	Candidates     []ConflictCandidate
	Resolved       bool
}

type InitialImportResult struct {
	Tags                    []ResolvedTag
	Descriptions            []ResolvedDescription
	Conflicts               []ResolvedConflict
	Baselines               map[SourceKind]SourceSnapshot
	TagsInitialized         bool
	DescriptionsInitialized bool
}

func ResolveInitialImport(sources ImportSources) InitialImportResult {
	result := InitialImportResult{
		Tags:                    []ResolvedTag{},
		Descriptions:            []ResolvedDescription{},
		Conflicts:               []ResolvedConflict{},
		TagsInitialized:         true,
		DescriptionsInitialized: true,
		Baselines: map[SourceKind]SourceSnapshot{
			SourceEmbeddedXMP:  baselineSnapshot(SourceEmbeddedXMP, sources.EmbeddedXMP),
			SourceEmbeddedIPTC: baselineSnapshot(SourceEmbeddedIPTC, sources.EmbeddedIPTC),
			SourceEmbeddedEXIF: baselineSnapshot(SourceEmbeddedEXIF, sources.EmbeddedEXIF),
			SourceSidecarXMP:   baselineSnapshot(SourceSidecarXMP, sources.SidecarXMP),
		},
	}

	result.Conflicts = append(result.Conflicts, duplicateLanguageConflicts(SourceEmbeddedXMP, sources.EmbeddedXMP)...)
	result.Conflicts = append(result.Conflicts, duplicateLanguageConflicts(SourceSidecarXMP, sources.SidecarXMP)...)
	result.Conflicts = appendCleanDuplicateCandidates(result.Conflicts, sources)

	result.Tags, result.Conflicts = resolveInitialTags(sources, result.Conflicts)
	result.Descriptions, result.Conflicts = resolveInitialDescriptions(sources, result.Conflicts)

	return result
}

func duplicateLangSet(duplicates []DuplicateLang) map[string]struct{} {
	langs := make(map[string]struct{}, len(duplicates))
	for _, duplicate := range duplicates {
		langs[duplicate.Lang] = struct{}{}
	}
	return langs
}

func appendCleanDuplicateCandidates(conflicts []ResolvedConflict, sources ImportSources) []ResolvedConflict {
	embeddedDuplicates := duplicateLangSet(sources.EmbeddedXMP.Duplicates)
	sidecarDuplicates := duplicateLangSet(sources.SidecarXMP.Duplicates)

	for i := range conflicts {
		conflict := &conflicts[i]
		if conflict.Reason != ConflictReasonDuplicateLang || len(conflict.Candidates) == 0 {
			continue
		}
		switch conflict.Candidates[0].Source {
		case SourceEmbeddedXMP:
			if _, duplicated := sidecarDuplicates[conflict.Lang]; duplicated {
				continue
			}
			desc, ok := findDescription(sources.SidecarXMP.Descriptions, conflict.Lang)
			if !ok {
				continue
			}
			conflict.Candidates = append(conflict.Candidates, ConflictCandidate{
				Source:       SourceSidecarXMP,
				Origin:       SourceSidecarXMP.Origin(),
				Lang:         conflict.Lang,
				Text:         desc.Text,
				MetadataDate: cloneTime(sources.SidecarXMP.MetadataDate),
			})
		case SourceSidecarXMP:
			if _, duplicated := embeddedDuplicates[conflict.Lang]; duplicated {
				continue
			}
			desc, ok := findDescription(sources.EmbeddedXMP.Descriptions, conflict.Lang)
			if !ok {
				continue
			}
			conflict.Candidates = append(conflict.Candidates, ConflictCandidate{
				Source:       SourceEmbeddedXMP,
				Origin:       SourceEmbeddedXMP.Origin(),
				Lang:         conflict.Lang,
				Text:         desc.Text,
				MetadataDate: cloneTime(sources.EmbeddedXMP.MetadataDate),
			})
		}
	}
	return conflicts
}

func findDescription(descriptions []Description, lang string) (Description, bool) {
	for _, desc := range descriptions {
		if desc.Lang == lang {
			return desc, true
		}
	}
	return Description{}, false
}

func baselineSnapshot(kind SourceKind, source NormalizedSource) SourceSnapshot {
	snapshot := source.Snapshot()
	snapshot.Source = kind
	return snapshot
}

func duplicateLanguageConflicts(source SourceKind, normalized NormalizedSource) []ResolvedConflict {
	if len(normalized.Duplicates) == 0 {
		return nil
	}

	conflicts := make([]ResolvedConflict, 0, len(normalized.Duplicates))
	for _, duplicate := range normalized.Duplicates {
		candidates := make([]ConflictCandidate, 0, len(duplicate.Texts))
		for _, text := range duplicate.Texts {
			candidates = append(candidates, ConflictCandidate{
				Source:       source,
				Origin:       source.Origin(),
				Lang:         duplicate.Lang,
				Text:         text,
				MetadataDate: cloneTime(normalized.MetadataDate),
			})
		}
		conflicts = append(conflicts, ResolvedConflict{
			Field:      ConflictFieldDescription,
			Lang:       duplicate.Lang,
			Reason:     ConflictReasonDuplicateLang,
			Candidates: candidates,
			Resolved:   false,
		})
	}
	return conflicts
}

func resolveInitialTags(sources ImportSources, conflicts []ResolvedConflict) ([]ResolvedTag, []ResolvedConflict) {
	embeddedTags := sources.EmbeddedXMP.Tags
	sidecarTags := sources.SidecarXMP.Tags

	switch {
	case len(embeddedTags) == 0 && len(sidecarTags) == 0:
		if len(sources.EmbeddedIPTC.Tags) == 0 {
			return []ResolvedTag{}, conflicts
		}
		tags := make([]ResolvedTag, 0, len(sources.EmbeddedIPTC.Tags))
		for _, tag := range sources.EmbeddedIPTC.Tags {
			tags = append(tags, ResolvedTag{
				Value:  tag,
				Origin: OriginIPTCKeywords,
			})
		}
		return tags, conflicts

	case len(embeddedTags) > 0 && len(sidecarTags) == 0:
		return resolvedTagsFrom(embeddedTags, SourceEmbeddedXMP.Origin(), sources.EmbeddedXMP.MetadataDate), conflicts

	case len(embeddedTags) == 0 && len(sidecarTags) > 0:
		return resolvedTagsFrom(sidecarTags, SourceSidecarXMP.Origin(), sources.SidecarXMP.MetadataDate), conflicts
	}

	if equalStringSets(embeddedTags, sidecarTags) {
		origin := joinOrigins(SourceEmbeddedXMP.Origin(), SourceSidecarXMP.Origin())
		date := latestDate(sources.EmbeddedXMP.MetadataDate, sources.SidecarXMP.MetadataDate)
		return resolvedTagsFrom(embeddedTags, origin, date), conflicts
	}

	candidates := []ConflictCandidate{
		{
			Source:       SourceEmbeddedXMP,
			Origin:       SourceEmbeddedXMP.Origin(),
			Tags:         append([]string{}, embeddedTags...),
			MetadataDate: cloneTime(sources.EmbeddedXMP.MetadataDate),
		},
		{
			Source:       SourceSidecarXMP,
			Origin:       SourceSidecarXMP.Origin(),
			Tags:         append([]string{}, sidecarTags...),
			MetadataDate: cloneTime(sources.SidecarXMP.MetadataDate),
		},
	}

	conflict := ResolvedConflict{
		Field:      ConflictFieldTags,
		Reason:     ConflictReasonDifferingValues,
		Candidates: candidates,
	}
	winner, resolved := resolveByMetadataDate(
		SourceEmbeddedXMP, sources.EmbeddedXMP.MetadataDate,
		SourceSidecarXMP, sources.SidecarXMP.MetadataDate,
	)
	if resolved {
		conflict.Resolved = true
		conflict.ResolutionRule = ResolutionRuleMetadataDateNewer
		if winner == SourceEmbeddedXMP {
			return resolvedTagsFrom(embeddedTags, SourceEmbeddedXMP.Origin(), sources.EmbeddedXMP.MetadataDate), append(conflicts, conflict)
		}
		return resolvedTagsFrom(sidecarTags, SourceSidecarXMP.Origin(), sources.SidecarXMP.MetadataDate), append(conflicts, conflict)
	}

	return []ResolvedTag{}, append(conflicts, conflict)
}

func resolvedTagsFrom(tags []string, origin string, date *time.Time) []ResolvedTag {
	result := make([]ResolvedTag, 0, len(tags))
	for _, tag := range tags {
		result = append(result, ResolvedTag{
			Value:            tag,
			Origin:           origin,
			SourceModifiedAt: cloneTime(date),
		})
	}
	return result
}

func resolveInitialDescriptions(sources ImportSources, conflicts []ResolvedConflict) ([]ResolvedDescription, []ResolvedConflict) {
	xmpHasDescriptions := len(sources.EmbeddedXMP.Descriptions) > 0 ||
		len(sources.SidecarXMP.Descriptions) > 0 ||
		len(sources.EmbeddedXMP.Duplicates) > 0 ||
		len(sources.SidecarXMP.Duplicates) > 0

	if !xmpHasDescriptions {
		text, ok := fallbackEXIFDescription(sources.EmbeddedEXIF)
		if !ok {
			return []ResolvedDescription{}, conflicts
		}
		return []ResolvedDescription{{
			Lang:   LanguageDefault,
			Text:   text,
			Origin: OriginEXIFDescription,
		}}, conflicts
	}

	embeddedMap := make(map[string]Description, len(sources.EmbeddedXMP.Descriptions))
	sidecarMap := make(map[string]Description, len(sources.SidecarXMP.Descriptions))
	order := make([]string, 0, len(sources.EmbeddedXMP.Descriptions)+len(sources.SidecarXMP.Descriptions))
	seenOrder := make(map[string]struct{})

	for _, desc := range sources.EmbeddedXMP.Descriptions {
		embeddedMap[desc.Lang] = desc
		if _, exists := seenOrder[desc.Lang]; !exists {
			seenOrder[desc.Lang] = struct{}{}
			order = append(order, desc.Lang)
		}
	}
	for _, desc := range sources.SidecarXMP.Descriptions {
		sidecarMap[desc.Lang] = desc
		if _, exists := seenOrder[desc.Lang]; !exists {
			seenOrder[desc.Lang] = struct{}{}
			order = append(order, desc.Lang)
		}
	}

	embeddedDuplicates := duplicateLangSet(sources.EmbeddedXMP.Duplicates)
	sidecarDuplicates := duplicateLangSet(sources.SidecarXMP.Duplicates)
	descriptions := make([]ResolvedDescription, 0, len(order))
	for _, lang := range order {
		if _, duplicated := embeddedDuplicates[lang]; duplicated {
			continue
		}
		if _, duplicated := sidecarDuplicates[lang]; duplicated {
			continue
		}
		embeddedDesc, hasEmbedded := embeddedMap[lang]
		sidecarDesc, hasSidecar := sidecarMap[lang]

		switch {
		case hasEmbedded && !hasSidecar:
			descriptions = append(descriptions, ResolvedDescription{
				Lang:             lang,
				Text:             embeddedDesc.Text,
				Origin:           SourceEmbeddedXMP.Origin(),
				SourceModifiedAt: cloneTime(sources.EmbeddedXMP.MetadataDate),
			})

		case !hasEmbedded && hasSidecar:
			descriptions = append(descriptions, ResolvedDescription{
				Lang:             lang,
				Text:             sidecarDesc.Text,
				Origin:           SourceSidecarXMP.Origin(),
				SourceModifiedAt: cloneTime(sources.SidecarXMP.MetadataDate),
			})

		case embeddedDesc.Text == sidecarDesc.Text:
			origin := joinOrigins(SourceEmbeddedXMP.Origin(), SourceSidecarXMP.Origin())
			date := latestDate(sources.EmbeddedXMP.MetadataDate, sources.SidecarXMP.MetadataDate)
			descriptions = append(descriptions, ResolvedDescription{
				Lang:             lang,
				Text:             embeddedDesc.Text,
				Origin:           origin,
				SourceModifiedAt: date,
			})

		default:
			candidates := []ConflictCandidate{
				{
					Source:       SourceEmbeddedXMP,
					Origin:       SourceEmbeddedXMP.Origin(),
					Lang:         lang,
					Text:         embeddedDesc.Text,
					MetadataDate: cloneTime(sources.EmbeddedXMP.MetadataDate),
				},
				{
					Source:       SourceSidecarXMP,
					Origin:       SourceSidecarXMP.Origin(),
					Lang:         lang,
					Text:         sidecarDesc.Text,
					MetadataDate: cloneTime(sources.SidecarXMP.MetadataDate),
				},
			}
			conflict := ResolvedConflict{
				Field:      ConflictFieldDescription,
				Lang:       lang,
				Reason:     ConflictReasonDifferingValues,
				Candidates: candidates,
			}

			winner, resolved := resolveByMetadataDate(
				SourceEmbeddedXMP, sources.EmbeddedXMP.MetadataDate,
				SourceSidecarXMP, sources.SidecarXMP.MetadataDate,
			)
			if resolved {
				conflict.Resolved = true
				conflict.ResolutionRule = ResolutionRuleMetadataDateNewer
				if winner == SourceEmbeddedXMP {
					descriptions = append(descriptions, ResolvedDescription{
						Lang:             lang,
						Text:             embeddedDesc.Text,
						Origin:           SourceEmbeddedXMP.Origin(),
						SourceModifiedAt: cloneTime(sources.EmbeddedXMP.MetadataDate),
					})
				} else {
					descriptions = append(descriptions, ResolvedDescription{
						Lang:             lang,
						Text:             sidecarDesc.Text,
						Origin:           SourceSidecarXMP.Origin(),
						SourceModifiedAt: cloneTime(sources.SidecarXMP.MetadataDate),
					})
				}
			}
			conflicts = append(conflicts, conflict)
		}
	}

	return descriptions, conflicts
}

func fallbackEXIFDescription(source NormalizedSource) (string, bool) {
	if len(source.Descriptions) == 0 {
		return "", false
	}
	for _, desc := range source.Descriptions {
		if desc.Lang == LanguageDefault && strings.TrimSpace(desc.Text) != "" {
			return desc.Text, true
		}
	}
	for _, desc := range source.Descriptions {
		if strings.TrimSpace(desc.Text) != "" {
			return desc.Text, true
		}
	}
	return "", false
}

func resolveByMetadataDate(embeddedKind SourceKind, embeddedDate *time.Time, sidecarKind SourceKind, sidecarDate *time.Time) (SourceKind, bool) {
	if embeddedDate == nil || sidecarDate == nil {
		return "", false
	}
	if embeddedDate.Equal(*sidecarDate) {
		return "", false
	}
	if embeddedDate.After(*sidecarDate) {
		return embeddedKind, true
	}
	return sidecarKind, true
}

func latestDate(a, b *time.Time) *time.Time {
	if a == nil {
		return cloneTime(b)
	}
	if b == nil {
		return cloneTime(a)
	}
	if a.After(*b) {
		return cloneTime(a)
	}
	return cloneTime(b)
}
