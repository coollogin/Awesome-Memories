package metadata

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

type SourceKind string

const (
	SourceEmbeddedXMP  SourceKind = "embedded_xmp"
	SourceEmbeddedIPTC SourceKind = "embedded_iptc"
	SourceEmbeddedEXIF SourceKind = "embedded_exif"
	SourceSidecarXMP   SourceKind = "sidecar_xmp"
)

const (
	OriginEmbeddedXMP        = "embedded_xmp"
	OriginSidecarXMP         = "sidecar_xmp"
	OriginIPTCKeywords       = "iptc_keywords"
	OriginEXIFDescription    = "exif_description"
	OriginLegacyEXIF         = "legacy_exif"
	OriginUserEdit           = "user_edit"
	OriginConflictResolution = "conflict_resolution"
	OriginMigration          = "migration"
)

func (s SourceKind) Origin() string {
	switch s {
	case SourceEmbeddedXMP:
		return OriginEmbeddedXMP
	case SourceSidecarXMP:
		return OriginSidecarXMP
	case SourceEmbeddedIPTC:
		return OriginIPTCKeywords
	case SourceEmbeddedEXIF:
		return OriginEXIFDescription
	default:
		return string(s)
	}
}

type Description struct {
	Lang string `json:"lang"`
	Text string `json:"text"`
}

type DuplicateLang struct {
	Lang  string   `json:"lang"`
	Texts []string `json:"texts"`
}

type SourceSnapshot struct {
	Source       SourceKind      `json:"source"`
	Present      bool            `json:"present"`
	Tags         []string        `json:"tags"`
	Descriptions []Description   `json:"descriptions"`
	Duplicates   []DuplicateLang `json:"duplicates,omitempty"`
	MetadataDate *time.Time      `json:"metadata_date,omitempty"`
}

type NormalizedSource struct {
	Source       SourceKind
	Present      bool
	Tags         []string
	Descriptions []Description
	Duplicates   []DuplicateLang
	MetadataDate *time.Time
	Diagnostics  []string
}

func (n NormalizedSource) Snapshot() SourceSnapshot {
	snap := SourceSnapshot{
		Source:       n.Source,
		Present:      n.Present,
		Tags:         append([]string{}, n.Tags...),
		Descriptions: append([]Description{}, n.Descriptions...),
		MetadataDate: cloneTime(n.MetadataDate),
	}
	if len(n.Duplicates) > 0 {
		snap.Duplicates = make([]DuplicateLang, 0, len(n.Duplicates))
		for _, d := range n.Duplicates {
			snap.Duplicates = append(snap.Duplicates, DuplicateLang{
				Lang:  d.Lang,
				Texts: append([]string{}, d.Texts...),
			})
		}
	}
	return snap
}

func (s SourceSnapshot) Fingerprint() string {
	tags := append([]string{}, s.Tags...)
	sort.Strings(tags)

	descriptions := append([]Description{}, s.Descriptions...)
	sort.Slice(descriptions, func(i, j int) bool {
		if descriptions[i].Lang != descriptions[j].Lang {
			return descriptions[i].Lang < descriptions[j].Lang
		}
		return descriptions[i].Text < descriptions[j].Text
	})

	duplicates := make([]DuplicateLang, 0, len(s.Duplicates))
	for _, dup := range s.Duplicates {
		texts := append([]string{}, dup.Texts...)
		sort.Strings(texts)
		duplicates = append(duplicates, DuplicateLang{Lang: dup.Lang, Texts: texts})
	}
	sort.Slice(duplicates, func(i, j int) bool {
		return duplicates[i].Lang < duplicates[j].Lang
	})

	var date *string
	if s.MetadataDate != nil {
		formatted := s.MetadataDate.UTC().Format(time.RFC3339Nano)
		date = &formatted
	}

	payload := struct {
		Source       SourceKind      `json:"source"`
		Present      bool            `json:"present"`
		Tags         []string        `json:"tags"`
		Descriptions []Description   `json:"descriptions"`
		Duplicates   []DuplicateLang `json:"duplicates"`
		MetadataDate *string         `json:"metadata_date"`
	}{
		Source:       s.Source,
		Present:      s.Present,
		Tags:         tags,
		Descriptions: descriptions,
		Duplicates:   duplicates,
		MetadataDate: date,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SemanticEqual compares two snapshots as metadata values: tags as sets,
// descriptions as language maps, and duplicates as unordered candidate sets.
func (s SourceSnapshot) SemanticEqual(other SourceSnapshot) bool {
	if s.Source != other.Source || s.Present != other.Present {
		return false
	}
	if !equalStringSets(s.Tags, other.Tags) {
		return false
	}
	if !equalDescriptionMaps(s.Descriptions, other.Descriptions) {
		return false
	}
	if !equalDuplicateSets(s.Duplicates, other.Duplicates) {
		return false
	}
	return equalTimePtr(s.MetadataDate, other.MetadataDate)
}

func equalStringSets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(a))
	for _, v := range a {
		seen[v]++
	}
	for _, v := range b {
		seen[v]--
		if seen[v] < 0 {
			return false
		}
	}
	return true
}

func equalDescriptionMaps(a, b []Description) bool {
	if len(a) != len(b) {
		return false
	}
	bm := make(map[string]string, len(b))
	for _, d := range b {
		bm[d.Lang] = d.Text
	}
	for _, d := range a {
		if text, ok := bm[d.Lang]; !ok || text != d.Text {
			return false
		}
	}
	return true
}

func equalDuplicateSets(a, b []DuplicateLang) bool {
	if len(a) != len(b) {
		return false
	}
	bm := make(map[string][]string, len(b))
	for _, d := range b {
		bm[d.Lang] = d.Texts
	}
	for _, d := range a {
		texts, ok := bm[d.Lang]
		if !ok || !equalStringSets(d.Texts, texts) {
			return false
		}
	}
	return true
}

func equalTimePtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func cloneTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := *t
	return &v
}

func joinOrigins(origins ...string) string {
	unique := make([]string, 0, len(origins))
	for _, origin := range origins {
		if origin == "" {
			continue
		}
		found := false
		for _, existing := range unique {
			if existing == origin {
				found = true
				break
			}
		}
		if !found {
			unique = append(unique, origin)
		}
	}
	sort.Strings(unique)
	return strings.Join(unique, "+")
}
