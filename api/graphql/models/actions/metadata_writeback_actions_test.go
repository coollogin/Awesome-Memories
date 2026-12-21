package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/photoview/photoview/api/authorization"
	"github.com/photoview/photoview/api/database"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const (
	writeBackAuditTagMarker  = "TAG-MARKER-9137"
	writeBackAuditDescMarker = "DESC-MARKER-4821"
)

type actionWriteEnvelope struct {
	Kind          string                 `json:"kind"`
	Tags          []string               `json:"tags"`
	Descriptions  []metadata.Description `json:"descriptions"`
	Date          string                 `json:"date"`
	IPTC          []string               `json:"iptc"`
	EXIF          string                 `json:"exif"`
	IPTCSupported bool                   `json:"iptcSupported"`
}

func normalizeActionEnvelope(env actionWriteEnvelope) actionWriteEnvelope {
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
	return env
}

func decodeActionEnvelope(data []byte) (actionWriteEnvelope, error) {
	var env actionWriteEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return env, err
	}
	return normalizeActionEnvelope(env), nil
}

func encodeActionEnvelope(t *testing.T, env actionWriteEnvelope) []byte {
	t.Helper()
	env = normalizeActionEnvelope(env)
	data, err := json.Marshal(env)
	require.NoError(t, err)
	return data
}

func writeActionEnvelopeFile(t *testing.T, path string, env actionWriteEnvelope) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, encodeActionEnvelope(t, env), 0o600))
}

func encodeActionSidecarXMP(env actionWriteEnvelope) []byte {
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

func actionXMPNormalized(kind metadata.SourceKind, env actionWriteEnvelope) (metadata.NormalizedSource, error) {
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

func actionDescriptionFallback(descriptions []metadata.Description) string {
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

type actionWriteCodec struct{}

func (c *actionWriteCodec) ReadSources(mediaPath string) (metadata.ImportSources, error) {
	data, err := os.ReadFile(mediaPath)
	if err != nil {
		return metadata.ImportSources{}, err
	}
	embedded, err := decodeActionEnvelope(data)
	if err != nil {
		return metadata.ImportSources{}, fmt.Errorf("decode embedded envelope: %w", err)
	}

	var sources metadata.ImportSources
	embeddedXMP, err := actionXMPNormalized(metadata.SourceEmbeddedXMP, embedded)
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

	sidecarData, sidecarErr := os.ReadFile(mediaPath + ".xmp")
	if sidecarErr != nil && !errors.Is(sidecarErr, os.ErrNotExist) {
		return metadata.ImportSources{}, sidecarErr
	}
	if sidecarErr == nil {
		if sidecarEnv, decodeErr := decodeActionEnvelope(sidecarData); decodeErr == nil {
			sidecarXMP, err := actionXMPNormalized(metadata.SourceSidecarXMP, sidecarEnv)
			if err != nil {
				return metadata.ImportSources{}, err
			}
			sources.SidecarXMP = sidecarXMP
		} else {
			snapshot, parseErr := metadata.ParseXMP(sidecarData, metadata.SourceSidecarXMP)
			if parseErr != nil {
				return metadata.ImportSources{}, fmt.Errorf("parse sidecar XMP: %w", parseErr)
			}
			sources.SidecarXMP = metadata.NormalizeSource(snapshot)
		}
	} else {
		sources.SidecarXMP = metadata.NormalizeSource(metadata.SourceSnapshot{Source: metadata.SourceSidecarXMP})
	}

	return sources, nil
}

func (c *actionWriteCodec) WriteFile(path string, target metadata.WriteTargetKind, payload metadata.WritePayload) error {
	var env actionWriteEnvelope
	data, err := os.ReadFile(path)
	if err == nil {
		env, err = decodeActionEnvelope(data)
		if err != nil && target == metadata.WriteTargetSidecar {
			env = actionWriteEnvelope{Kind: "sidecar"}
			err = nil
		}
		if err != nil {
			return fmt.Errorf("decode envelope for write: %w", err)
		}
	} else if errors.Is(err, os.ErrNotExist) && target == metadata.WriteTargetSidecar {
		env = actionWriteEnvelope{Kind: "sidecar"}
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
			env.EXIF = actionDescriptionFallback(payload.Descriptions)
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
		encoded = encodeActionSidecarXMP(env)
	} else {
		encoded, err = json.Marshal(normalizeActionEnvelope(env))
		if err != nil {
			return err
		}
	}
	return os.WriteFile(path, encoded, 0o600)
}

func openWriteBackActionTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:metadata_writeback_actions_%d?mode=memory&cache=shared&_foreign_keys=ON", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })
	require.NoError(t, database.MigrateDatabase(db))
	require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
	return db
}

type writeBackActionFixtures struct {
	db          *gorm.DB
	media       models.Media
	notImported models.Media
	owner       *models.User
	reader      *models.User
	writer      *models.User
	denied      *models.User
	admin       *models.User
	codec       *actionWriteCodec
}

func setupWriteBackActionFixtures(t *testing.T) writeBackActionFixtures {
	t.Helper()
	db := openWriteBackActionTestDB(t)

	owner := &models.User{Username: "owner"}
	reader := &models.User{Username: "reader"}
	writer := &models.User{Username: "writer"}
	denied := &models.User{Username: "denied"}
	admin := &models.User{Username: "admin", Admin: true}
	for _, user := range []*models.User{owner, reader, writer, denied, admin} {
		require.NoError(t, db.Create(user).Error)
	}

	album := models.Album{Title: "root", Path: "/lib/root"}
	require.NoError(t, db.Create(&album).Error)
	require.NoError(t, db.Model(owner).Association("Albums").Append(&album))
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: album.ID, UserID: &reader.ID, AllowMask: int(authorization.PermissionRead),
	}).Error)
	require.NoError(t, db.Create(&models.AlbumACLEntry{
		AlbumID: album.ID, UserID: &writer.ID, AllowMask: int(authorization.PermissionRead | authorization.PermissionWrite),
	}).Error)

	dir := t.TempDir()
	mediaPath := filepath.Join(dir, "photo.jpg")
	writeActionEnvelopeFile(t, mediaPath, actionWriteEnvelope{
		Kind:          "embedded",
		Tags:          []string{},
		Descriptions:  []metadata.Description{},
		IPTC:          []string{},
		IPTCSupported: true,
	})
	notImportedPath := filepath.Join(dir, "not-imported.jpg")
	writeActionEnvelopeFile(t, notImportedPath, actionWriteEnvelope{
		Kind:          "embedded",
		Tags:          []string{},
		Descriptions:  []metadata.Description{},
		IPTC:          []string{},
		IPTCSupported: true,
	})

	media := models.Media{
		Title: "photo.jpg", Path: mediaPath, AlbumID: album.ID,
		DateShot: time.Now().UTC(), Type: models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&media).Error)
	notImported := models.Media{
		Title: "not-imported.jpg", Path: notImportedPath, AlbumID: album.ID,
		DateShot: time.Now().UTC(), Type: models.MediaTypePhoto,
	}
	require.NoError(t, db.Create(&notImported).Error)

	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", filepath.Join(dir, "metadata-backups"))

	return writeBackActionFixtures{
		db: db, media: media, notImported: notImported,
		owner: owner, reader: reader, writer: writer, denied: denied, admin: admin,
		codec: &actionWriteCodec{},
	}
}

func findWriteBackTargetView(t *testing.T, targets []metadata.WriteBackTarget, kind string) metadata.WriteBackTarget {
	t.Helper()
	for _, target := range targets {
		if target.Kind == kind {
			return target
		}
	}
	t.Fatalf("write-back target %q not found", kind)
	return metadata.WriteBackTarget{}
}

func decodeAuditDetails(t *testing.T, event models.AuditEvent) map[string]any {
	t.Helper()
	var details map[string]any
	require.NoError(t, json.Unmarshal([]byte(event.Details), &details))
	return details
}

func TestMetadataWriteBackActionsAuthorizationAndAudit(t *testing.T) {
	f := setupWriteBackActionFixtures(t)

	service := metadata.NewService(f.db, f.codec)
	require.NoError(t, service.SyncMedia(context.Background(), &f.media))

	view, err := metadata.LoadMetadataView(f.db, f.media.ID)
	require.NoError(t, err)
	view, err = metadata.SetTagsTx(f.db, &f.media, f.writer.ID, view.Revision, []string{writeBackAuditTagMarker, "второй-тег"})
	require.NoError(t, err)
	view, err = metadata.SetDescriptionTx(f.db, &f.media, f.writer.ID, view.Revision, metadata.LanguageDefault, writeBackAuditDescMarker)
	require.NoError(t, err)
	rev := view.Revision

	previousFactory := newMetadataWriteBackService
	newMetadataWriteBackService = func(db *gorm.DB) *metadata.Service {
		return metadata.NewService(db, f.codec)
	}
	t.Cleanup(func() { newMetadataWriteBackService = previousFactory })

	_, err = PlanMediaWriteBack(f.db, nil, f.media.ID, rev)
	require.EqualError(t, err, "unauthorized")
	_, err = ExecuteMediaWriteBack(f.db, nil, f.media.ID, rev, "fp", false)
	require.EqualError(t, err, "unauthorized")

	for _, actor := range []*models.User{f.reader, f.denied} {
		_, err = PlanMediaWriteBack(f.db, actor, f.media.ID, rev)
		require.EqualError(t, err, "forbidden")
		_, err = ExecuteMediaWriteBack(f.db, actor, f.media.ID, rev, "fp", false)
		require.EqualError(t, err, "forbidden")
	}

	_, err = PlanMediaWriteBack(f.db, f.owner, 999999, rev)
	require.EqualError(t, err, "media not found")
	_, err = ExecuteMediaWriteBack(f.db, f.owner, 999999, rev, "fp", false)
	require.EqualError(t, err, "media not found")

	notImportedPlan, err := PlanMediaWriteBack(f.db, f.writer, f.notImported.ID, 0)
	require.NoError(t, err)
	require.False(t, notImportedPlan.CanExecute)
	require.NotEmpty(t, notImportedPlan.Fingerprint)
	require.NotEmpty(t, notImportedPlan.Blockers)
	require.Equal(t, "not_imported", notImportedPlan.Blockers[0].Code)

	_, err = ExecuteMediaWriteBack(f.db, f.writer, f.notImported.ID, 0, notImportedPlan.Fingerprint, false)
	require.ErrorIs(t, err, metadata.ErrWriteBackBlocked)
	require.ErrorContains(t, err, "metadata write-back blocked: ")

	_, err = PlanMediaWriteBack(f.db, f.owner, f.media.ID, rev)
	require.NoError(t, err)

	var bypassBefore []models.AuditEvent
	require.NoError(t, f.db.Where("action = ?", "admin.bypass").Find(&bypassBefore).Error)
	require.Empty(t, bypassBefore)

	adminPlan, err := PlanMediaWriteBack(f.db, f.admin, f.media.ID, rev)
	require.NoError(t, err)
	require.True(t, adminPlan.CanExecute)

	var bypassAfterPlan []models.AuditEvent
	require.NoError(t, f.db.Where("action = ?", "admin.bypass").Find(&bypassAfterPlan).Error)
	require.Empty(t, bypassAfterPlan)

	writerPlan, err := PlanMediaWriteBack(f.db, f.writer, f.media.ID, rev)
	require.NoError(t, err)
	require.True(t, writerPlan.CanExecute)
	require.NotEmpty(t, writerPlan.Fingerprint)
	require.Len(t, writerPlan.Targets, 1)

	embeddedTarget := findWriteBackTargetView(t, writerPlan.Targets, "embedded")
	require.Equal(t, "update", embeddedTarget.Action)

	_, err = ExecuteMediaWriteBack(f.db, f.writer, f.media.ID, rev, "stale-fingerprint", false)
	require.EqualError(t, err, "metadata write-back plan is stale")

	writerResult, err := ExecuteMediaWriteBack(f.db, f.writer, f.media.ID, rev, writerPlan.Fingerprint, false)
	require.NoError(t, err)
	require.NotZero(t, writerResult.LedgerID)
	require.Equal(t, "succeeded", writerResult.Status)
	require.NotEmpty(t, writerResult.ManifestPath)
	info, err := os.Stat(writerResult.ManifestPath)
	require.NoError(t, err)
	require.True(t, info.Mode().IsRegular())
	require.NotNil(t, writerResult.Metadata)
	require.Equal(t, rev, writerResult.Metadata.Revision)
	require.Equal(t, string(models.MetadataSyncInSync), writerResult.Metadata.SyncStatus)

	var writerEvents []models.AuditEvent
	require.NoError(t, f.db.Where("action = ? AND target_type = ? AND target_id = ?", "metadata.write_back", "media", f.media.ID).Find(&writerEvents).Error)
	require.Len(t, writerEvents, 1)
	require.Equal(t, "success", writerEvents[0].Result)
	require.NotNil(t, writerEvents[0].ActorUserID)
	require.Equal(t, f.writer.ID, *writerEvents[0].ActorUserID)
	require.NotContains(t, writerEvents[0].Details, writeBackAuditTagMarker)
	require.NotContains(t, writerEvents[0].Details, writeBackAuditDescMarker)

	var writerBypass []models.AuditEvent
	require.NoError(t, f.db.Where("action = ?", "admin.bypass").Find(&writerBypass).Error)
	require.Empty(t, writerBypass)

	adminPlan, err = PlanMediaWriteBack(f.db, f.admin, f.media.ID, rev)
	require.NoError(t, err)
	require.True(t, adminPlan.CanExecute)

	adminResult, err := ExecuteMediaWriteBack(f.db, f.admin, f.media.ID, rev, adminPlan.Fingerprint, false)
	require.NoError(t, err)
	require.Equal(t, "succeeded", adminResult.Status)
	require.NotEqual(t, writerResult.LedgerID, adminResult.LedgerID)

	var events []models.AuditEvent
	require.NoError(t, f.db.Where("action = ?", "metadata.write_back").Order("id ASC").Find(&events).Error)
	require.Len(t, events, 2)
	require.Equal(t, "success", events[0].Result)
	require.Equal(t, "success", events[1].Result)
	require.NotNil(t, events[1].ActorUserID)
	require.Equal(t, f.admin.ID, *events[1].ActorUserID)

	details := decodeAuditDetails(t, events[1])
	require.Contains(t, details, "media_id")
	require.Contains(t, details, "writeback_id")
	require.Contains(t, details, "revision")
	require.Contains(t, details, "targets")
	for key := range details {
		require.NotContains(t, strings.ToLower(key), "path")
	}
	require.NotContains(t, events[1].Details, writeBackAuditTagMarker)
	require.NotContains(t, events[1].Details, writeBackAuditDescMarker)
	require.NotContains(t, events[1].Details, ".xmp")

	var bypass []models.AuditEvent
	require.NoError(t, f.db.Where("action = ?", "admin.bypass").Find(&bypass).Error)
	require.Len(t, bypass, 1)
	require.Equal(t, "media", bypass[0].TargetType)
	require.NotNil(t, bypass[0].TargetID)
	require.Equal(t, f.media.ID, *bypass[0].TargetID)
	bypassDetails := decodeAuditDetails(t, bypass[0])
	require.Equal(t, "metadata.write_back", bypassDetails["operation"])

	var ledgers []models.MediaMetadataWriteback
	require.NoError(t, f.db.Where("media_id = ?", f.media.ID).Order("id ASC").Find(&ledgers).Error)
	require.Len(t, ledgers, 2)
	for _, ledger := range ledgers {
		require.Equal(t, "succeeded", ledger.Status)
		require.Equal(t, rev, ledger.Revision)
	}
}
