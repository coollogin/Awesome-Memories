package metadata

import "sort"

type SyncStatus string

const (
	SyncStatusInSync         SyncStatus = "in_sync"
	SyncStatusDBAhead        SyncStatus = "db_ahead"
	SyncStatusExternalChange SyncStatus = "external_change"
	SyncStatusConflict       SyncStatus = "conflict"
	SyncStatusWriteFailed    SyncStatus = "write_failed"
)

type CanonicalMetadata struct {
	Tags         []string
	Descriptions []Description
}

type SyncInput struct {
	Current          ImportSources
	Baselines        map[SourceKind]SourceSnapshot
	Canonical        CanonicalMetadata
	WriteFailed      bool
	HasOpenConflicts bool
}

type SyncResult struct {
	Status           SyncStatus
	Conflicts        []ResolvedConflict
	RefreshBaselines map[SourceKind]bool
	BaselineUpdates  map[SourceKind]SourceSnapshot
}

type baselineRefresh struct {
	snapshot SourceSnapshot
	touched  bool
}

type syncEvaluator struct {
	result         SyncResult
	current        map[SourceKind]SourceSnapshot
	baselines      map[SourceKind]SourceSnapshot
	canonicalTags  []string
	canonicalDesc  map[string]string
	refresh        map[SourceKind]*baselineRefresh
	duplicateLangs map[SourceKind]map[string]struct{}
}

func EvaluateSync(input SyncInput) SyncResult {
	evaluator := &syncEvaluator{
		result: SyncResult{
			Status:           SyncStatusInSync,
			Conflicts:        []ResolvedConflict{},
			RefreshBaselines: map[SourceKind]bool{},
			BaselineUpdates:  map[SourceKind]SourceSnapshot{},
		},
		current: map[SourceKind]SourceSnapshot{
			SourceEmbeddedXMP:  baselineSnapshot(SourceEmbeddedXMP, input.Current.EmbeddedXMP),
			SourceEmbeddedIPTC: baselineSnapshot(SourceEmbeddedIPTC, input.Current.EmbeddedIPTC),
			SourceEmbeddedEXIF: baselineSnapshot(SourceEmbeddedEXIF, input.Current.EmbeddedEXIF),
			SourceSidecarXMP:   baselineSnapshot(SourceSidecarXMP, input.Current.SidecarXMP),
		},
		baselines: map[SourceKind]SourceSnapshot{
			SourceEmbeddedXMP:  baselineOrEmpty(SourceEmbeddedXMP, input.Baselines[SourceEmbeddedXMP]),
			SourceEmbeddedIPTC: baselineOrEmpty(SourceEmbeddedIPTC, input.Baselines[SourceEmbeddedIPTC]),
			SourceEmbeddedEXIF: baselineOrEmpty(SourceEmbeddedEXIF, input.Baselines[SourceEmbeddedEXIF]),
			SourceSidecarXMP:   baselineOrEmpty(SourceSidecarXMP, input.Baselines[SourceSidecarXMP]),
		},
		canonicalTags: append([]string{}, input.Canonical.Tags...),
		canonicalDesc: map[string]string{},
		refresh:       map[SourceKind]*baselineRefresh{},
	}
	for _, desc := range input.Canonical.Descriptions {
		evaluator.canonicalDesc[desc.Lang] = desc.Text
	}
	evaluator.duplicateLangs = map[SourceKind]map[string]struct{}{
		SourceEmbeddedXMP: duplicateLangCoverage(input.Current.EmbeddedXMP.Duplicates, input.Baselines[SourceEmbeddedXMP].Duplicates),
		SourceSidecarXMP:  duplicateLangCoverage(input.Current.SidecarXMP.Duplicates, input.Baselines[SourceSidecarXMP].Duplicates),
	}

	for _, kind := range []SourceKind{SourceEmbeddedXMP, SourceSidecarXMP} {
		var normalized NormalizedSource
		if kind == SourceEmbeddedXMP {
			normalized = input.Current.EmbeddedXMP
		} else {
			normalized = input.Current.SidecarXMP
		}
		duplicateConflicts := duplicateLanguageConflicts(kind, normalized)
		if len(duplicateConflicts) > 0 {
			evaluator.result.Conflicts = append(evaluator.result.Conflicts, duplicateConflicts...)
			evaluator.addStatus(SyncStatusConflict)
		}
	}

	evaluator.evaluateTags()
	evaluator.evaluateDescriptions()

	if input.HasOpenConflicts {
		evaluator.addStatus(SyncStatusConflict)
	}
	if input.WriteFailed {
		evaluator.result.Status = SyncStatusWriteFailed
	}

	for kind, refresh := range evaluator.refresh {
		if refresh == nil || !refresh.touched {
			continue
		}
		evaluator.result.RefreshBaselines[kind] = true
		evaluator.result.BaselineUpdates[kind] = refresh.snapshot
	}

	return evaluator.result
}

func (e *syncEvaluator) addStatus(status SyncStatus) {
	if syncStatusPriority(status) > syncStatusPriority(e.result.Status) {
		e.result.Status = status
	}
}

func syncStatusPriority(status SyncStatus) int {
	switch status {
	case SyncStatusWriteFailed:
		return 5
	case SyncStatusConflict:
		return 4
	case SyncStatusExternalChange:
		return 3
	case SyncStatusDBAhead:
		return 2
	default:
		return 1
	}
}

func (e *syncEvaluator) evaluateTags() {
	embeddedBase := e.baselines[SourceEmbeddedXMP]
	embeddedCurrent := e.current[SourceEmbeddedXMP]
	sidecarBase := e.baselines[SourceSidecarXMP]
	sidecarCurrent := e.current[SourceSidecarXMP]

	xmpTagsPresent := len(embeddedBase.Tags) > 0 || len(embeddedCurrent.Tags) > 0 ||
		len(sidecarBase.Tags) > 0 || len(sidecarCurrent.Tags) > 0

	if len(embeddedBase.Tags) > 0 || len(embeddedCurrent.Tags) > 0 {
		e.evaluateTagSource(SourceEmbeddedXMP, embeddedBase, embeddedCurrent)
	}
	if len(sidecarBase.Tags) > 0 || len(sidecarCurrent.Tags) > 0 {
		e.evaluateTagSource(SourceSidecarXMP, sidecarBase, sidecarCurrent)
	}
	if !xmpTagsPresent {
		e.evaluateTagSource(SourceEmbeddedIPTC, e.baselines[SourceEmbeddedIPTC], e.current[SourceEmbeddedIPTC])
	}
}

func (e *syncEvaluator) evaluateTagSource(kind SourceKind, baseline, current SourceSnapshot) {
	if equalStringSets(current.Tags, baseline.Tags) {
		if equalStringSets(e.canonicalTags, current.Tags) {
			e.addStatus(SyncStatusInSync)
		} else {
			e.addStatus(SyncStatusDBAhead)
		}
		return
	}

	if equalStringSets(current.Tags, e.canonicalTags) {
		e.addStatus(SyncStatusInSync)
		e.refreshTagBaseline(kind, current)
		return
	}

	if equalStringSets(e.canonicalTags, baseline.Tags) {
		e.addStatus(SyncStatusExternalChange)
		e.result.Conflicts = append(e.result.Conflicts, ResolvedConflict{
			Field:      ConflictFieldTags,
			Reason:     ConflictReasonExternalChange,
			Resolved:   false,
			Candidates: []ConflictCandidate{tagCandidate(kind, current)},
		})
		return
	}

	e.addStatus(SyncStatusConflict)
	e.result.Conflicts = append(e.result.Conflicts, ResolvedConflict{
		Field:    ConflictFieldTags,
		Reason:   ConflictReasonBothChanged,
		Resolved: false,
		Candidates: []ConflictCandidate{
			tagCandidate(kind, current),
			canonicalTagCandidate(e.canonicalTags),
		},
	})
}

func (e *syncEvaluator) evaluateDescriptions() {
	embeddedBase := e.baselines[SourceEmbeddedXMP]
	embeddedCurrent := e.current[SourceEmbeddedXMP]
	sidecarBase := e.baselines[SourceSidecarXMP]
	sidecarCurrent := e.current[SourceSidecarXMP]

	xmpDescriptionsPresent := hasDescriptionsOrDuplicates(embeddedBase) ||
		hasDescriptionsOrDuplicates(embeddedCurrent) ||
		hasDescriptionsOrDuplicates(sidecarBase) ||
		hasDescriptionsOrDuplicates(sidecarCurrent)

	if xmpDescriptionsPresent {
		xmpLangs := map[string]struct{}{}
		for _, snapshot := range []SourceSnapshot{embeddedBase, embeddedCurrent, sidecarBase, sidecarCurrent} {
			for _, desc := range snapshot.Descriptions {
				xmpLangs[desc.Lang] = struct{}{}
			}
			for _, duplicate := range snapshot.Duplicates {
				xmpLangs[duplicate.Lang] = struct{}{}
			}
		}

		if len(embeddedBase.Descriptions) > 0 || len(embeddedCurrent.Descriptions) > 0 {
			for _, lang := range sortedLangUnion(embeddedBase.Descriptions, embeddedCurrent.Descriptions) {
				if e.isDuplicateLang(SourceEmbeddedXMP, lang) {
					continue
				}
				e.evaluateDescriptionSource(SourceEmbeddedXMP, lang, embeddedBase, embeddedCurrent)
			}
		}
		if len(sidecarBase.Descriptions) > 0 || len(sidecarCurrent.Descriptions) > 0 {
			for _, lang := range sortedLangUnion(sidecarBase.Descriptions, sidecarCurrent.Descriptions) {
				if e.isDuplicateLang(SourceSidecarXMP, lang) {
					continue
				}
				e.evaluateDescriptionSource(SourceSidecarXMP, lang, sidecarBase, sidecarCurrent)
			}
		}

		for lang := range e.canonicalDesc {
			if _, covered := xmpLangs[lang]; !covered {
				e.addStatus(SyncStatusDBAhead)
			}
		}
		return
	}

	exifBase := e.baselines[SourceEmbeddedEXIF]
	exifCurrent := e.current[SourceEmbeddedEXIF]
	langs := map[string]struct{}{LanguageDefault: {}}
	for _, snapshot := range []SourceSnapshot{exifBase, exifCurrent} {
		for _, desc := range snapshot.Descriptions {
			langs[desc.Lang] = struct{}{}
		}
	}
	for lang := range e.canonicalDesc {
		langs[lang] = struct{}{}
	}
	sortedLangs := make([]string, 0, len(langs))
	for lang := range langs {
		sortedLangs = append(sortedLangs, lang)
	}
	sort.Strings(sortedLangs)
	for _, lang := range sortedLangs {
		e.evaluateDescriptionSource(SourceEmbeddedEXIF, lang, exifBase, exifCurrent)
	}
}

func (e *syncEvaluator) evaluateDescriptionSource(kind SourceKind, lang string, baseline, current SourceSnapshot) {
	baselineText, baselinePresent := descriptionValue(baseline.Descriptions, lang)
	currentText, currentPresent := descriptionValue(current.Descriptions, lang)
	canonicalText, canonicalPresent := e.canonicalDesc[lang]

	if sameDescription(baselinePresent, baselineText, currentPresent, currentText) {
		if sameDescription(currentPresent, currentText, canonicalPresent, canonicalText) {
			e.addStatus(SyncStatusInSync)
		} else {
			e.addStatus(SyncStatusDBAhead)
		}
		return
	}

	if sameDescription(currentPresent, currentText, canonicalPresent, canonicalText) {
		e.addStatus(SyncStatusInSync)
		e.refreshDescriptionBaseline(kind, lang, current)
		return
	}

	if sameDescription(canonicalPresent, canonicalText, baselinePresent, baselineText) {
		e.addStatus(SyncStatusExternalChange)
		e.result.Conflicts = append(e.result.Conflicts, ResolvedConflict{
			Field:      ConflictFieldDescription,
			Lang:       lang,
			Reason:     ConflictReasonExternalChange,
			Resolved:   false,
			Candidates: []ConflictCandidate{descriptionCandidate(kind, lang, current, currentPresent, currentText)},
		})
		return
	}

	e.addStatus(SyncStatusConflict)
	e.result.Conflicts = append(e.result.Conflicts, ResolvedConflict{
		Field:    ConflictFieldDescription,
		Lang:     lang,
		Reason:   ConflictReasonBothChanged,
		Resolved: false,
		Candidates: []ConflictCandidate{
			descriptionCandidate(kind, lang, current, currentPresent, currentText),
			{
				Lang:      lang,
				Text:      canonicalText,
				Canonical: true,
			},
		},
	})
}

func (e *syncEvaluator) refreshFor(kind SourceKind, current SourceSnapshot) *baselineRefresh {
	entry, exists := e.refresh[kind]
	if !exists {
		snapshot := cloneSnapshot(e.baselines[kind])
		snapshot.Source = kind
		if snapshot.Tags == nil {
			snapshot.Tags = []string{}
		}
		if snapshot.Descriptions == nil {
			snapshot.Descriptions = []Description{}
		}
		entry = &baselineRefresh{snapshot: snapshot}
		e.refresh[kind] = entry
	}
	entry.snapshot.Present = current.Present
	entry.snapshot.MetadataDate = cloneTime(current.MetadataDate)
	entry.touched = true
	return entry
}

func (e *syncEvaluator) refreshTagBaseline(kind SourceKind, current SourceSnapshot) {
	entry := e.refreshFor(kind, current)
	entry.snapshot.Tags = append([]string{}, current.Tags...)
}

func (e *syncEvaluator) refreshDescriptionBaseline(kind SourceKind, lang string, current SourceSnapshot) {
	entry := e.refreshFor(kind, current)
	if text, present := descriptionValue(current.Descriptions, lang); present {
		for i := range entry.snapshot.Descriptions {
			if entry.snapshot.Descriptions[i].Lang == lang {
				entry.snapshot.Descriptions[i].Text = text
				return
			}
		}
		entry.snapshot.Descriptions = append(entry.snapshot.Descriptions, Description{Lang: lang, Text: text})
		return
	}

	kept := entry.snapshot.Descriptions[:0]
	for _, desc := range entry.snapshot.Descriptions {
		if desc.Lang != lang {
			kept = append(kept, desc)
		}
	}
	entry.snapshot.Descriptions = kept
}

func tagCandidate(kind SourceKind, snapshot SourceSnapshot) ConflictCandidate {
	candidate := ConflictCandidate{
		Source:       kind,
		Origin:       kind.Origin(),
		MetadataDate: cloneTime(snapshot.MetadataDate),
	}
	if len(snapshot.Tags) > 0 {
		candidate.Tags = append([]string{}, snapshot.Tags...)
	}
	return candidate
}

func canonicalTagCandidate(tags []string) ConflictCandidate {
	candidate := ConflictCandidate{Canonical: true}
	if len(tags) > 0 {
		candidate.Tags = append([]string{}, tags...)
	}
	return candidate
}

func descriptionCandidate(kind SourceKind, lang string, snapshot SourceSnapshot, present bool, text string) ConflictCandidate {
	candidate := ConflictCandidate{
		Source:       kind,
		Origin:       kind.Origin(),
		Lang:         lang,
		MetadataDate: cloneTime(snapshot.MetadataDate),
	}
	if present {
		candidate.Text = text
	}
	return candidate
}

func sameDescription(aPresent bool, a string, bPresent bool, b string) bool {
	if aPresent != bPresent {
		return false
	}
	if !aPresent {
		return true
	}
	return a == b
}

func descriptionValue(descriptions []Description, lang string) (string, bool) {
	for _, desc := range descriptions {
		if desc.Lang == lang {
			return desc.Text, true
		}
	}
	return "", false
}

func sortedLangUnion(a, b []Description) []string {
	seen := map[string]struct{}{}
	for _, descriptions := range [][]Description{a, b} {
		for _, desc := range descriptions {
			seen[desc.Lang] = struct{}{}
		}
	}
	langs := make([]string, 0, len(seen))
	for lang := range seen {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	return langs
}

func hasDescriptionsOrDuplicates(snapshot SourceSnapshot) bool {
	return len(snapshot.Descriptions) > 0 || len(snapshot.Duplicates) > 0
}

func duplicateLangCoverage(current, baseline []DuplicateLang) map[string]struct{} {
	langs := duplicateLangSet(current)
	for _, duplicate := range baseline {
		langs[duplicate.Lang] = struct{}{}
	}
	return langs
}

func (e *syncEvaluator) isDuplicateLang(kind SourceKind, lang string) bool {
	_, duplicated := e.duplicateLangs[kind][lang]
	return duplicated
}

func baselineOrEmpty(kind SourceKind, snapshot SourceSnapshot) SourceSnapshot {
	cloned := cloneSnapshot(snapshot)
	cloned.Source = kind
	if cloned.Tags == nil {
		cloned.Tags = []string{}
	}
	if cloned.Descriptions == nil {
		cloned.Descriptions = []Description{}
	}
	return cloned
}

func cloneSnapshot(snapshot SourceSnapshot) SourceSnapshot {
	cloned := SourceSnapshot{
		Source:       snapshot.Source,
		Present:      snapshot.Present,
		Tags:         append([]string{}, snapshot.Tags...),
		Descriptions: append([]Description{}, snapshot.Descriptions...),
		MetadataDate: cloneTime(snapshot.MetadataDate),
	}
	if len(snapshot.Duplicates) > 0 {
		cloned.Duplicates = make([]DuplicateLang, 0, len(snapshot.Duplicates))
		for _, duplicate := range snapshot.Duplicates {
			cloned.Duplicates = append(cloned.Duplicates, DuplicateLang{
				Lang:  duplicate.Lang,
				Texts: append([]string{}, duplicate.Texts...),
			})
		}
	}
	return cloned
}
