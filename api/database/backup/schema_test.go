package backup

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCanonicalSchemaTableOrderAndColumns(t *testing.T) {
	db := openBackupTestDB(t)
	schema, err := CanonicalSchema(db)
	require.NoError(t, err)

	wantOrder := []string{
		"users", "site_info", "groups", "media_exif", "video_metadata",
		"albums", "media", "media_urls", "access_tokens", "share_tokens",
		"user_media_data", "user_albums", "user_preferences", "face_groups",
		"image_faces", "dsphoto_sessions", "group_members", "album_acl_entries",
		"audit_events", "media_metadata", "media_metadata_tags",
		"media_metadata_descriptions", "media_metadata_sources",
		"media_metadata_conflicts", "media_metadata_writebacks",
	}
	require.Len(t, schema.Tables, len(wantOrder))
	for i, name := range wantOrder {
		require.Equal(t, name, schema.Tables[i].Name)
	}

	users, ok := schema.Table("users")
	require.True(t, ok)
	require.Contains(t, users.Columns, Column{Name: "id", Type: "integer", Nullable: false, PrimaryKey: true, AutoIncrement: true})
	require.Contains(t, users.Columns, Column{Name: "password", Type: "string", Nullable: true})
	require.Contains(t, users.Columns, Column{Name: "admin", Type: "boolean", Nullable: true})
	for _, col := range users.Columns {
		require.NotEqual(t, "albums", col.Name)
	}

	group, _ := schema.Table("groups")
	for _, col := range group.Columns {
		require.NotEqual(t, "members", col.Name)
	}
	media, _ := schema.Table("media")
	for _, col := range media.Columns {
		require.NotEqual(t, "share_access", col.Name)
	}
	mediaURL, _ := schema.Table("media_urls")
	for _, col := range mediaURL.Columns {
		require.NotEqual(t, "preview", col.Name)
	}
}

func TestSchemaHashIsStableHexSHA256(t *testing.T) {
	db := openBackupTestDB(t)
	schema, err := CanonicalSchema(db)
	require.NoError(t, err)

	first, err := schema.Hash()
	require.NoError(t, err)
	second, err := schema.Hash()
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Regexp(t, regexp.MustCompile(`^[0-9a-f]{64}$`), first)
}
