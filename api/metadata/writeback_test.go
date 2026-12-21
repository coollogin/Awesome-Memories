package metadata_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"github.com/photoview/photoview/api/utils"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestMetadataBackupRootEnvAndDefault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", dir)
	root, err := metadata.MetadataBackupRoot()
	require.NoError(t, err)
	require.Equal(t, dir, root)

	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", "rel/backups")
	root, err = metadata.MetadataBackupRoot()
	require.NoError(t, err)
	require.Equal(t, "rel/backups", root)

	cache := t.TempDir()
	utils.ConfigureTestCache(cache)
	t.Cleanup(func() {
		utils.ConfigureTestCache("")
	})
	t.Setenv("AWESOME_MEMORIES_METADATA_BACKUP_PATH", "")
	root, err = metadata.MetadataBackupRoot()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(cache, "metadata-backups"), root)
}

func TestPlanWriteBackNotImportedAndRevision(t *testing.T) {
	t.Run("absent row expected revision zero returns not imported plan", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		service := metadata.NewService(db, codec)

		plan, err := service.PlanWriteBack(context.Background(), media, 0)
		require.NoError(t, err)
		require.Equal(t, 0, plan.Revision)
		require.False(t, plan.CanExecute)
		require.NotEmpty(t, plan.Fingerprint)
		require.Len(t, plan.Blockers, 1)
		require.Equal(t, "not_imported", plan.Blockers[0].Code)
	})

	t.Run("absent row expected revision one conflicts", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		service := metadata.NewService(db, codec)

		_, err := service.PlanWriteBack(context.Background(), media, 1)
		require.ErrorIs(t, err, metadata.ErrRevisionConflict)
	})

	t.Run("pre-import row with nil last imported returns not imported plan", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		require.NoError(t, db.Create(&models.MediaMetadata{
			MediaID:                 media.ID,
			Revision:                1,
			SyncStatus:              models.MetadataSyncDBAhead,
			TagsInitialized:         true,
			DescriptionsInitialized: true,
		}).Error)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, 1)
		require.NoError(t, err)
		require.Equal(t, 1, plan.Revision)
		require.False(t, plan.CanExecute)
		require.NotEmpty(t, plan.Fingerprint)
		require.Len(t, plan.Blockers, 1)
		require.Equal(t, "not_imported", plan.Blockers[0].Code)
	})

	t.Run("imported row stale expected revision conflicts", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		require.NoError(t, metadata.NewService(db, codec).SyncMedia(context.Background(), media))
		require.Equal(t, 1, loadMetadataState(t, db, media.ID).Revision)

		_, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, 0)
		require.ErrorIs(t, err, metadata.ErrRevisionConflict)
	})
}

func TestPlanWriteBackBlocksSymlinkedMedia(t *testing.T) {
	db, media, codec := newWriteBackFixture(t)
	realPath := filepath.Join(filepath.Dir(media.Path), "real-"+filepath.Base(media.Path))
	require.NoError(t, os.Rename(media.Path, realPath))
	require.NoError(t, os.Symlink(realPath, media.Path))
	originalBytes, err := os.ReadFile(realPath)
	require.NoError(t, err)

	rev := importWriteBackFixture(t, db, media, codec, []string{"alpha"}, nil)
	service := metadata.NewService(db, codec)
	plan, err := service.PlanWriteBack(context.Background(), media, rev)
	require.NoError(t, err)
	require.False(t, plan.CanExecute)
	require.NotEmpty(t, plan.Blockers)
	require.Equal(t, "media_missing", plan.Blockers[0].Code)

	_, err = service.ExecuteWriteBack(context.Background(), media, 1, rev, plan.Fingerprint, false)
	require.ErrorIs(t, err, metadata.ErrWriteBackBlocked)

	info, err := os.Lstat(media.Path)
	require.NoError(t, err)
	require.NotZero(t, info.Mode()&os.ModeSymlink)
	afterBytes, err := os.ReadFile(realPath)
	require.NoError(t, err)
	require.Equal(t, originalBytes, afterBytes)
}

func setupDiffFixture(t *testing.T) (*gorm.DB, *models.Media, *fakeWriteCodec, int, []metadata.Description) {
	t.Helper()
	db, media, codec := newWriteBackFixture(t)
	writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
		Kind:      "embedded",
		Preserved: "keep",
		Tags:      []string{"alpha"},
		Descriptions: []metadata.Description{
			{Lang: metadata.LanguageDefault, Text: "Old"},
			{Lang: "ru", Text: "Русский"},
		},
		IPTC:          []string{"alpha"},
		EXIF:          "Legacy",
		IPTCSupported: true,
	})

	tags := []string{"alpha", "beta"}
	descriptions := []metadata.Description{
		{Lang: metadata.LanguageDefault, Text: "Default"},
		{Lang: "ru", Text: "Русский"},
	}
	rev := importWriteBackFixture(t, db, media, codec, tags, descriptions)
	return db, media, codec, rev, descriptions
}

func findDiffRow(plan *metadata.WriteBackPlan, target, field, lang string) *metadata.WriteBackDiff {
	for i := range plan.Diff {
		row := &plan.Diff[i]
		if row.Target == target && row.Field == field && row.Lang == lang {
			return row
		}
	}
	return nil
}

func TestPlanWriteBackTargetsWarningsAndDiff(t *testing.T) {
	db, media, codec, rev, _ := setupDiffFixture(t)
	service := metadata.NewService(db, codec)

	plan, err := service.PlanWriteBack(context.Background(), media, rev)
	require.NoError(t, err)
	require.Equal(t, rev, plan.Revision)
	require.True(t, plan.CanExecute)
	require.False(t, plan.RequiresExternalOverwrite)
	require.Empty(t, plan.Blockers)
	require.Empty(t, plan.Warnings)
	require.Equal(t, []metadata.WriteBackTarget{
		{Kind: "embedded", Path: media.Path, Action: "update"},
	}, plan.Targets)

	require.Len(t, plan.Diff, 3)
	cases := []struct {
		target, field, lang, current, proposed string
	}{
		{"embedded", "tags", "", "alpha", "alpha, beta"},
		{"embedded", "description", metadata.LanguageDefault, "Old", "Default"},
		{"embedded", "exif_description", "", "Legacy", "Default"},
	}
	for _, tc := range cases {
		row := findDiffRow(plan, tc.target, tc.field, tc.lang)
		require.NotNil(t, row, "missing diff row %s/%s/%s", tc.target, tc.field, tc.lang)
		require.Equal(t, tc.current, row.Current)
		require.Equal(t, tc.proposed, row.Proposed)
	}
	require.Nil(t, findDiffRow(plan, "embedded", "description", "ru"))

	again, err := service.PlanWriteBack(context.Background(), media, rev)
	require.NoError(t, err)
	require.Equal(t, plan.Fingerprint, again.Fingerprint)

	t.Run("file bytes change fingerprint", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		service := metadata.NewService(db, codec)
		base, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)

		env := readFakeEnvelopeFile(t, media.Path)
		env.Preserved = "changed"
		writeFakeEnvelopeFile(t, media.Path, env)

		changed, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.NotEqual(t, base.Fingerprint, changed.Fingerprint)
	})

	t.Run("revision change fingerprint", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		service := metadata.NewService(db, codec)
		base, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)

		_, err = metadata.SetTagsTx(db, media, 1, rev, []string{"alpha", "beta"})
		require.NoError(t, err)
		nextRev := loadMetadataState(t, db, media.ID).Revision
		require.Equal(t, rev+1, nextRev)

		changed, err := service.PlanWriteBack(context.Background(), media, nextRev)
		require.NoError(t, err)
		require.NotEqual(t, base.Fingerprint, changed.Fingerprint)
	})

	t.Run("canonical change fingerprint", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		service := metadata.NewService(db, codec)
		base, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)

		_, err = metadata.SetTagsTx(db, media, 1, rev, []string{"alpha", "beta", "gamma"})
		require.NoError(t, err)
		nextRev := loadMetadataState(t, db, media.ID).Revision

		changed, err := service.PlanWriteBack(context.Background(), media, nextRev)
		require.NoError(t, err)
		require.NotEqual(t, base.Fingerprint, changed.Fingerprint)
	})

	t.Run("persisted conflict changes fingerprint", func(t *testing.T) {
		db, media, codec, rev, _ := setupDiffFixture(t)
		service := metadata.NewService(db, codec)
		base, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)

		require.NoError(t, db.Create(&models.MediaMetadataConflict{
			MediaID:    media.ID,
			Field:      metadata.ConflictFieldTags,
			Reason:     metadata.ConflictReasonDifferingValues,
			Candidates: `[{"source":"embedded_xmp","tags":["other"]}]`,
			Resolved:   false,
		}).Error)

		changed, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.NotEqual(t, base.Fingerprint, changed.Fingerprint)
		require.False(t, changed.CanExecute)
		require.NotEmpty(t, changed.Blockers)
		require.Equal(t, metadata.ConflictReasonDifferingValues, changed.Blockers[0].Code)
	})
}

func TestPlanWriteBackUnsupportedPNGWebPAndFailures(t *testing.T) {
	t.Run("unsupported format without sidecar is blocked", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		newPath := renameWriteBackMedia(t, db, media, ".cr3")
		rev := importWriteBackFixture(t, db, media, codec, nil, nil)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.Equal(t, []metadata.WriteBackTarget{
			{Kind: "embedded", Path: newPath, Action: "skip", Reason: "embedded_format_unsupported"},
		}, plan.Targets)
		require.Len(t, plan.Blockers, 1)
		require.Equal(t, "embedded_write_skipped", plan.Blockers[0].Code)
		require.Empty(t, plan.Warnings)
		require.Empty(t, plan.Diff)
	})

	t.Run("png omits IPTC with warning", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		renameWriteBackMedia(t, db, media, ".png")
		rev := importWriteBackFixture(t, db, media, codec, []string{"tag"}, nil)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)
		require.Equal(t, "update", plan.Targets[0].Action)
		require.Len(t, plan.Warnings, 1)
		require.Equal(t, "embedded_iptc_skipped", plan.Warnings[0].Code)
	})

	t.Run("missing media file blocks plan", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		rev := importWriteBackFixture(t, db, media, codec, nil, nil)
		require.NoError(t, os.Remove(media.Path))

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.Len(t, plan.Blockers, 1)
		require.Equal(t, "media_missing", plan.Blockers[0].Code)
	})

	t.Run("read sources failure blocks plan without local path", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		rev := importWriteBackFixture(t, db, media, codec, nil, nil)
		codec.readErrPaths = map[string]error{media.Path: os.ErrInvalid}

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.Len(t, plan.Blockers, 1)
		require.Equal(t, "read_sources_failed", plan.Blockers[0].Code)
		require.NotContains(t, plan.Blockers[0].Message, media.Path)
	})

	t.Run("read-only codec blocks plan", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		rev := importWriteBackFixture(t, db, media, codec, nil, nil)

		service := metadata.NewService(db, &readOnlyCodec{codec})
		plan, err := service.PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.Len(t, plan.Blockers, 1)
		require.Equal(t, "write_codec_unsupported", plan.Blockers[0].Code)
	})
}

func TestPlanWriteBackFreshAndStoredConflicts(t *testing.T) {
	hasIssue := func(issues []metadata.WriteBackIssue, code, field, lang string) bool {
		for _, issue := range issues {
			if issue.Code == code && issue.Field == field && issue.Lang == lang {
				return true
			}
		}
		return false
	}

	t.Run("fresh external tag change requires overwrite warning", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
			Kind: "embedded", Preserved: "keep", Tags: []string{"alpha"}, IPTCSupported: true,
		})
		rev := importWriteBackFixture(t, db, media, codec, []string{"alpha"}, nil)

		env := readFakeEnvelopeFile(t, media.Path)
		env.Tags = []string{"beta"}
		env.IPTC = []string{"beta"}
		writeFakeEnvelopeFile(t, media.Path, env)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)
		require.True(t, plan.RequiresExternalOverwrite)
		require.Empty(t, plan.Blockers)
		require.True(t, hasIssue(plan.Warnings, metadata.ConflictReasonExternalChange, metadata.ConflictFieldTags, ""))
	})

	t.Run("canonical and file changed blocks both_changed", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
			Kind: "embedded", Preserved: "keep", Tags: []string{"alpha"}, IPTCSupported: true,
		})
		rev := importWriteBackFixture(t, db, media, codec, []string{"alpha"}, nil)

		_, err := metadata.SetTagsTx(db, media, 1, rev, []string{"gamma"})
		require.NoError(t, err)
		rev = loadMetadataState(t, db, media.ID).Revision

		env := readFakeEnvelopeFile(t, media.Path)
		env.Tags = []string{"beta"}
		env.IPTC = []string{"beta"}
		writeFakeEnvelopeFile(t, media.Path, env)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.True(t, hasIssue(plan.Blockers, metadata.ConflictReasonBothChanged, metadata.ConflictFieldTags, ""))
	})

	t.Run("duplicate language in file blocks plan", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
			Kind: "embedded", Preserved: "keep",
			Descriptions: []metadata.Description{
				{Lang: metadata.LanguageDefault, Text: "One"},
				{Lang: metadata.LanguageDefault, Text: "Two"},
			},
			IPTCSupported: true,
		})
		require.NoError(t, metadata.NewService(db, codec).SyncMedia(context.Background(), media))
		rev := loadMetadataState(t, db, media.ID).Revision

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.True(t, hasIssue(plan.Blockers, metadata.ConflictReasonDuplicateLang, metadata.ConflictFieldDescription, metadata.LanguageDefault))
	})

	t.Run("stored differing values conflict blocks plan", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		rev := importWriteBackFixture(t, db, media, codec, nil, nil)
		require.NoError(t, db.Create(&models.MediaMetadataConflict{
			MediaID:    media.ID,
			Field:      metadata.ConflictFieldTags,
			Reason:     metadata.ConflictReasonDifferingValues,
			Candidates: `[{"source":"embedded_xmp"},{"source":"sidecar_xmp"}]`,
			Resolved:   false,
		}).Error)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.True(t, hasIssue(plan.Blockers, metadata.ConflictReasonDifferingValues, metadata.ConflictFieldTags, ""))
	})

	t.Run("skip format external embedded change blocks plan", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
			Kind: "embedded", Preserved: "keep", Tags: []string{"alpha"}, IPTCSupported: true,
		})
		newPath := renameWriteBackMedia(t, db, media, ".cr3")
		rev := importWriteBackFixture(t, db, media, codec, []string{"alpha"}, nil)

		env := readFakeEnvelopeFile(t, newPath)
		env.Tags = []string{"beta"}
		env.IPTC = []string{"beta"}
		writeFakeEnvelopeFile(t, newPath, env)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.False(t, plan.CanExecute)
		require.False(t, plan.RequiresExternalOverwrite)
		require.True(t, hasIssue(plan.Blockers, "external_change_unsupported", metadata.ConflictFieldTags, ""))
	})

	t.Run("skip format sidecar-only external change requires overwrite", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		newPath := renameWriteBackMedia(t, db, media, ".cr3")
		writeFakeEnvelopeFile(t, newPath+".xmp", fakeEnvelope{
			Kind: "sidecar", Preserved: "keep", Tags: []string{"alpha"},
		})
		rev := importWriteBackFixture(t, db, media, codec, []string{"alpha"}, nil)
		tags := loadMetadataTags(t, db, media.ID)
		require.Len(t, tags, 1)
		require.Equal(t, "alpha", tags[0].Value)

		env := readFakeEnvelopeFile(t, newPath+".xmp")
		env.Tags = []string{"beta"}
		writeFakeEnvelopeFile(t, newPath+".xmp", env)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)
		require.True(t, plan.RequiresExternalOverwrite)
		require.Empty(t, plan.Blockers)
		require.True(t, hasIssue(plan.Warnings, metadata.ConflictReasonExternalChange, metadata.ConflictFieldTags, ""))
	})

	t.Run("stored external change requires overwrite even when file matches canonical", func(t *testing.T) {
		db, media, codec := newWriteBackFixture(t)
		writeFakeEnvelopeFile(t, media.Path, fakeEnvelope{
			Kind: "embedded", Preserved: "keep", Tags: []string{"alpha"}, IPTCSupported: true,
		})
		rev := importWriteBackFixture(t, db, media, codec, []string{"alpha"}, nil)
		require.NoError(t, db.Create(&models.MediaMetadataConflict{
			MediaID:    media.ID,
			Field:      metadata.ConflictFieldTags,
			Reason:     metadata.ConflictReasonExternalChange,
			Candidates: `[{"source":"embedded_xmp","tags":["old"]}]`,
			Resolved:   false,
		}).Error)

		plan, err := metadata.NewService(db, codec).PlanWriteBack(context.Background(), media, rev)
		require.NoError(t, err)
		require.True(t, plan.CanExecute)
		require.True(t, plan.RequiresExternalOverwrite)
		require.True(t, hasIssue(plan.Warnings, metadata.ConflictReasonExternalChange, metadata.ConflictFieldTags, ""))
	})
}
