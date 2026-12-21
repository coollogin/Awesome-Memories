package metadata_test

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeEnvelope struct {
	Kind          string                 `json:"kind"`
	Preserved     string                 `json:"preserved"`
	Tags          []string               `json:"tags"`
	Descriptions  []metadata.Description `json:"descriptions"`
	Date          string                 `json:"date"`
	IPTC          []string               `json:"iptc"`
	EXIF          string                 `json:"exif"`
	IPTCSupported bool                   `json:"iptcSupported"`
	unknown       map[string]any
}

var fakeEnvelopeKnownKeys = map[string]bool{
	"kind":          true,
	"preserved":     true,
	"tags":          true,
	"descriptions":  true,
	"date":          true,
	"iptc":          true,
	"exif":          true,
	"iptcSupported": true,
}

func decodeFakeEnvelope(data []byte) (fakeEnvelope, error) {
	var env fakeEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return env, err
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return env, err
	}
	env.unknown = map[string]any{}
	for key, value := range raw {
		if !fakeEnvelopeKnownKeys[key] {
			env.unknown[key] = value
		}
	}
	if env.Tags == nil {
		env.Tags = []string{}
	}
	if env.Descriptions == nil {
		env.Descriptions = []metadata.Description{}
	}
	if env.IPTC == nil {
		env.IPTC = []string{}
	}
	return env, nil
}

func encodeFakeEnvelope(t *testing.T, env fakeEnvelope) []byte {
	t.Helper()
	knownData, err := json.Marshal(env)
	require.NoError(t, err)
	var raw map[string]any
	require.NoError(t, json.Unmarshal(knownData, &raw))
	for key, value := range env.unknown {
		if _, exists := raw[key]; !exists {
			raw[key] = value
		}
	}
	data, err := json.Marshal(raw)
	require.NoError(t, err)
	return data
}

func writeFakeEnvelopeFile(t *testing.T, path string, env fakeEnvelope) {
	t.Helper()
	if env.Kind == "" {
		env.Kind = "embedded"
	}
	if env.Tags == nil {
		env.Tags = []string{}
	}
	if env.Descriptions == nil {
		env.Descriptions = []metadata.Description{}
	}
	if env.IPTC == nil {
		env.IPTC = []string{}
	}
	require.NoError(t, os.WriteFile(path, encodeFakeEnvelope(t, env), 0o600))
}

func readFakeEnvelopeFile(t *testing.T, path string) fakeEnvelope {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	env, err := decodeFakeEnvelope(data)
	require.NoError(t, err)
	return env
}

type fakeWriteCodec struct {
	mu             sync.Mutex
	writeOrder     []string
	writeErrAt     map[string]error
	onWrite        func(path string, target metadata.WriteTargetKind) error
	onWriteSuccess func(path string, target metadata.WriteTargetKind)
	readErrPaths   map[string]error
	blockWrite     chan struct{}
	writeStarted   chan string
	reads          []string
}

func (c *fakeWriteCodec) ReadSources(mediaPath string) (metadata.ImportSources, error) {
	sidecarPath := mediaPath + ".xmp"

	c.mu.Lock()
	c.reads = append(c.reads, mediaPath)
	if err := c.readErrPaths[mediaPath]; err != nil {
		c.mu.Unlock()
		return metadata.ImportSources{}, err
	}
	if err := c.readErrPaths[sidecarPath]; err != nil {
		c.mu.Unlock()
		return metadata.ImportSources{}, err
	}
	c.mu.Unlock()

	data, err := os.ReadFile(mediaPath)
	if err != nil {
		return metadata.ImportSources{}, err
	}
	embedded, err := decodeFakeEnvelope(data)
	if err != nil {
		return metadata.ImportSources{}, fmt.Errorf("decode embedded envelope: %w", err)
	}

	sidecarData, sidecarErr := os.ReadFile(sidecarPath)
	if sidecarErr != nil && !errors.Is(sidecarErr, os.ErrNotExist) {
		return metadata.ImportSources{}, sidecarErr
	}

	var sources metadata.ImportSources
	embeddedXMP, err := fakeXMPNormalized(metadata.SourceEmbeddedXMP, embedded)
	if err != nil {
		return metadata.ImportSources{}, err
	}
	sources.EmbeddedXMP = embeddedXMP

	iptcTags := []string{}
	if embedded.IPTCSupported {
		iptcTags = append([]string{}, embedded.IPTC...)
	}
	sources.EmbeddedIPTC = metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:  metadata.SourceEmbeddedIPTC,
		Present: len(iptcTags) > 0,
		Tags:    iptcTags,
	})

	var exifDescriptions []metadata.Description
	if strings.TrimSpace(embedded.EXIF) != "" {
		exifDescriptions = []metadata.Description{{Lang: metadata.LanguageDefault, Text: embedded.EXIF}}
	}
	sources.EmbeddedEXIF = metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:       metadata.SourceEmbeddedEXIF,
		Present:      len(exifDescriptions) > 0,
		Descriptions: exifDescriptions,
	})

	if sidecarErr == nil {
		sidecarXMP, err := fakeSidecarNormalized(sidecarData)
		if err != nil {
			return metadata.ImportSources{}, fmt.Errorf("decode sidecar envelope: %w", err)
		}
		sources.SidecarXMP = sidecarXMP
	} else {
		sources.SidecarXMP = metadata.NormalizeSource(metadata.SourceSnapshot{Source: metadata.SourceSidecarXMP})
	}

	return sources, nil
}

func fakeSidecarNormalized(data []byte) (metadata.NormalizedSource, error) {
	if env, err := decodeFakeEnvelope(data); err == nil {
		return fakeXMPNormalized(metadata.SourceSidecarXMP, env)
	}
	snapshot, err := metadata.ParseXMP(data, metadata.SourceSidecarXMP)
	if err != nil {
		return metadata.NormalizedSource{}, err
	}
	return metadata.NormalizeSource(snapshot), nil
}

func encodeFakeSidecarXMP(env fakeEnvelope) []byte {
	escape := func(value string) string {
		var buf bytes.Buffer
		_ = xml.EscapeText(&buf, []byte(value))
		return buf.String()
	}
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<x:xmpmeta xmlns:x=\"adobe:ns:meta/\">\n")
	b.WriteString("  <rdf:RDF xmlns:rdf=\"http://www.w3.org/1999/02/22-rdf-syntax-ns#\">\n")
	b.WriteString("    <rdf:Description rdf:about=\"\" xmlns:dc=\"http://purl.org/dc/elements/1.1/\" xmlns:xmp=\"http://ns.adobe.com/xap/1.0/\">\n")
	if env.Preserved != "" {
		b.WriteString("      <!-- preserved: ")
		b.WriteString(strings.ReplaceAll(env.Preserved, "--", "- -"))
		b.WriteString(" -->\n")
	}
	b.WriteString("      <dc:subject><rdf:Bag>")
	for _, tag := range env.Tags {
		b.WriteString("<rdf:li>")
		b.WriteString(escape(tag))
		b.WriteString("</rdf:li>")
	}
	b.WriteString("</rdf:Bag></dc:subject>\n")
	b.WriteString("      <dc:description><rdf:Alt>")
	for _, desc := range env.Descriptions {
		b.WriteString("<rdf:li xml:lang=\"")
		b.WriteString(escape(desc.Lang))
		b.WriteString("\">")
		b.WriteString(escape(desc.Text))
		b.WriteString("</rdf:li>")
	}
	b.WriteString("</rdf:Alt></dc:description>\n")
	if env.Date != "" {
		b.WriteString("      <xmp:MetadataDate>")
		b.WriteString(escape(env.Date))
		b.WriteString("</xmp:MetadataDate>\n")
	}
	b.WriteString("    </rdf:Description>\n")
	b.WriteString("  </rdf:RDF>\n")
	b.WriteString("</x:xmpmeta>\n")
	return []byte(b.String())
}

func fakeXMPNormalized(kind metadata.SourceKind, env fakeEnvelope) (metadata.NormalizedSource, error) {
	var date *time.Time
	if strings.TrimSpace(env.Date) != "" {
		parsed, err := time.Parse(time.RFC3339, env.Date)
		if err != nil {
			return metadata.NormalizedSource{}, fmt.Errorf("parse envelope date: %w", err)
		}
		date = &parsed
	}
	return metadata.NormalizeSource(metadata.SourceSnapshot{
		Source:       kind,
		Present:      len(env.Tags) > 0 || len(env.Descriptions) > 0 || date != nil,
		Tags:         append([]string{}, env.Tags...),
		Descriptions: append([]metadata.Description{}, env.Descriptions...),
		MetadataDate: date,
	}), nil
}

func fakeDescriptionFallback(descriptions []metadata.Description) string {
	for _, desc := range descriptions {
		if desc.Lang == metadata.LanguageDefault {
			return desc.Text
		}
	}
	if len(descriptions) > 0 {
		return descriptions[0].Text
	}
	return ""
}

func (c *fakeWriteCodec) WriteFile(path string, target metadata.WriteTargetKind, payload metadata.WritePayload) error {
	c.mu.Lock()
	c.writeOrder = append(c.writeOrder, path)
	onWrite := c.onWrite
	onWriteSuccess := c.onWriteSuccess
	blockWrite := c.blockWrite
	writeStarted := c.writeStarted
	hookErr := c.lookupWriteErrorLocked(path, target)
	c.mu.Unlock()

	if hookErr != nil {
		return hookErr
	}
	if onWrite != nil {
		if err := onWrite(path, target); err != nil {
			return err
		}
	}
	if blockWrite != nil {
		if writeStarted != nil {
			writeStarted <- string(target)
		}
		<-blockWrite
	}

	var env fakeEnvelope
	data, err := os.ReadFile(path)
	if err == nil {
		env, err = decodeFakeEnvelope(data)
		if err != nil && target == metadata.WriteTargetSidecar {
			env = fakeEnvelope{Kind: "sidecar", Preserved: "keep", Tags: []string{}, Descriptions: []metadata.Description{}, IPTC: []string{}}
			err = nil
		}
		if err != nil {
			return fmt.Errorf("decode envelope for write: %w", err)
		}
	} else if errors.Is(err, os.ErrNotExist) && target == metadata.WriteTargetSidecar {
		env = fakeEnvelope{Kind: "sidecar", Preserved: "keep", Tags: []string{}, Descriptions: []metadata.Description{}, IPTC: []string{}}
	} else {
		return err
	}

	env.Tags = append([]string{}, payload.Tags...)
	env.Descriptions = append([]metadata.Description{}, payload.Descriptions...)

	switch target {
	case metadata.WriteTargetEmbedded:
		caps, ok := metadata.EmbeddedWriteCapabilities(path)
		if !ok {
			return fmt.Errorf("%w: %s", metadata.ErrWriteBackCodecUnsupported, filepath.Ext(path))
		}
		env.Kind = "embedded"
		env.IPTCSupported = caps.IPTC
		if caps.IPTC {
			env.IPTC = append([]string{}, payload.Tags...)
		} else {
			env.IPTC = []string{}
		}
		if caps.EXIF {
			env.EXIF = fakeDescriptionFallback(payload.Descriptions)
		} else {
			env.EXIF = ""
		}
	case metadata.WriteTargetSidecar:
		env.Kind = "sidecar"
		env.IPTCSupported = false
		env.IPTC = []string{}
		env.EXIF = ""
	default:
		return fmt.Errorf("%w: %s", metadata.ErrWriteBackCodecUnsupported, target)
	}

	var encoded []byte
	if target == metadata.WriteTargetSidecar {
		encoded = encodeFakeSidecarXMP(env)
	} else {
		encoded = encodeFakeEnvelopeForRuntime(env)
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		return err
	}
	if onWriteSuccess != nil {
		onWriteSuccess(path, target)
	}
	return nil
}

func (c *fakeWriteCodec) lookupWriteErrorLocked(path string, target metadata.WriteTargetKind) error {
	if c.writeErrAt == nil {
		return nil
	}
	if err := c.writeErrAt[path]; err != nil {
		return err
	}
	if err := c.writeErrAt[string(target)]; err != nil {
		return err
	}
	for key, err := range c.writeErrAt {
		if strings.HasSuffix(path, key) {
			return err
		}
	}
	return nil
}

func encodeFakeEnvelopeForRuntime(env fakeEnvelope) []byte {
	if env.Kind == "" {
		env.Kind = "embedded"
	}
	if env.Tags == nil {
		env.Tags = []string{}
	}
	if env.Descriptions == nil {
		env.Descriptions = []metadata.Description{}
	}
	if env.IPTC == nil {
		env.IPTC = []string{}
	}
	knownData, err := json.Marshal(env)
	if err != nil {
		panic(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(knownData, &raw); err != nil {
		panic(err)
	}
	for key, value := range env.unknown {
		if _, exists := raw[key]; !exists {
			raw[key] = value
		}
	}
	data, err := json.Marshal(raw)
	if err != nil {
		panic(err)
	}
	return data
}

func (c *fakeWriteCodec) writeCalls() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{}, c.writeOrder...)
}

func (c *fakeWriteCodec) readCalls() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string{}, c.reads...)
}

type readOnlyCodec struct {
	metadata.MetadataCodec
}

func newWriteBackFixture(t *testing.T) (*gorm.DB, *models.Media, *fakeWriteCodec) {
	t.Helper()
	db, media := newMetadataRepositoryTest(t)
	codec := &fakeWriteCodec{}
	writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
		Kind:          "embedded",
		Preserved:     "keep",
		Tags:          []string{},
		Descriptions:  []metadata.Description{},
		IPTC:          []string{},
		IPTCSupported: true,
	})
	return db, media, codec
}

func importWriteBackFixture(t *testing.T, db *gorm.DB, media *models.Media, codec *fakeWriteCodec, tags []string, descriptions []metadata.Description) int {
	t.Helper()

	service := metadata.NewService(db, codec)
	require.NoError(t, service.SyncMedia(context.Background(), media))

	rev := loadMetadataState(t, db, media.ID).Revision

	currentTags := loadMetadataTags(t, db, media.ID)
	tagValues := make([]string, 0, len(currentTags))
	for _, row := range currentTags {
		tagValues = append(tagValues, row.Value)
	}
	desiredTags := append([]string{}, tags...)
	if !slices.Equal(tagValues, desiredTags) {
		_, err := metadata.SetTagsTx(db, media, 1, rev, desiredTags)
		require.NoError(t, err)
		rev++
	}

	currentDescriptions := loadMetadataDescriptions(t, db, media.ID)
	currentText := make(map[string]string, len(currentDescriptions))
	for _, row := range currentDescriptions {
		currentText[row.Lang] = row.Text
	}
	for _, desc := range descriptions {
		if existing, ok := currentText[desc.Lang]; ok && existing == desc.Text {
			continue
		}
		_, err := metadata.SetDescriptionTx(db, media, 1, rev, desc.Lang, desc.Text)
		require.NoError(t, err)
		rev++
		currentText[desc.Lang] = desc.Text
	}

	return rev
}

func renameWriteBackMedia(t *testing.T, db *gorm.DB, media *models.Media, newExt string) string {
	t.Helper()
	newPath := strings.TrimSuffix(media.Path, filepath.Ext(media.Path)) + newExt
	require.NoError(t, os.Rename(media.Path, newPath))
	require.NoError(t, db.Model(media).Update("path", newPath).Error)
	media.Path = newPath
	return newPath
}
