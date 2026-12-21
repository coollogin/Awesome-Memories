package models_test

import (
	"testing"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
)

func TestMetadataModelTableNames(t *testing.T) {
	require.Equal(t, "media_metadata", models.MediaMetadata{}.TableName())
	require.Equal(t, "media_metadata_tags", models.MediaMetadataTag{}.TableName())
	require.Equal(t, "media_metadata_descriptions", models.MediaMetadataDescription{}.TableName())
	require.Equal(t, "media_metadata_sources", models.MediaMetadataSource{}.TableName())
	require.Equal(t, "media_metadata_conflicts", models.MediaMetadataConflict{}.TableName())
}

func TestMetadataModelDefaults(t *testing.T) {
	now := time.Now()
	md := models.MediaMetadata{
		MediaID:    1,
		SyncStatus: models.MetadataSyncNotImported,
		Revision:   1,
	}
	require.Equal(t, models.MetadataSyncStatus("not_imported"), md.SyncStatus)
	require.Equal(t, 1, md.Revision)

	tag := models.MediaMetadataTag{
		MediaID:    1,
		Value:      "tag",
		Position:   1,
		Origin:     "embedded_xmp",
		ObservedAt: now,
	}
	require.Equal(t, "embedded_xmp", tag.Origin)

	desc := models.MediaMetadataDescription{
		MediaID:    1,
		Lang:       "x-default",
		Text:       "text",
		Position:   1,
		Origin:     "embedded_xmp",
		ObservedAt: now,
	}
	require.Equal(t, "x-default", desc.Lang)
}
