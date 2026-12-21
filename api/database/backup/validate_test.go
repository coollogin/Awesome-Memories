package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type tarEntry struct {
	name string
	data []byte
}

func exportTestArchive(t *testing.T, db *gorm.DB, dir string) string {
	t.Helper()
	actor := &models.User{ID: 1, Username: "admin"}
	svc := NewService(db, dir)
	result, err := svc.Export(context.Background(), actor)
	require.NoError(t, err)
	return result.Path
}

func readArchiveEntries(t *testing.T, path string) []tarEntry {
	t.Helper()
	file, err := os.Open(path)
	require.NoError(t, err)
	defer file.Close()
	gz, err := gzip.NewReader(file)
	require.NoError(t, err)
	tr := tar.NewReader(gz)
	var entries []tarEntry
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		data, err := io.ReadAll(tr)
		require.NoError(t, err)
		entries = append(entries, tarEntry{name: hdr.Name, data: data})
	}
	return entries
}

func writeArchiveEntries(t *testing.T, dir string, entries []tarEntry) string {
	t.Helper()
	path := filepath.Join(dir, fmt.Sprintf("archive-%d.ambackup", len(entries)))
	file, err := os.Create(path)
	require.NoError(t, err)
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		require.NoError(t, tw.WriteHeader(&tar.Header{
			Name: entry.name,
			Mode: 0o600,
			Size: int64(len(entry.data)),
		}))
		_, err := tw.Write(entry.data)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	require.NoError(t, file.Close())
	return path
}

func mutateManifest(t *testing.T, entries []tarEntry, mutate func(*Manifest)) []tarEntry {
	t.Helper()
	out := make([]tarEntry, len(entries))
	copy(out, entries)
	var manifest Manifest
	require.NoError(t, json.Unmarshal(out[len(out)-1].data, &manifest))
	mutate(&manifest)
	data, err := json.Marshal(manifest)
	require.NoError(t, err)
	out[len(out)-1].data = data
	return out
}

func replaceTableData(t *testing.T, entries []tarEntry, table string, data []byte) []tarEntry {
	t.Helper()
	out := make([]tarEntry, len(entries))
	copy(out, entries)
	name := "tables/" + table + ".jsonl"
	found := false
	for i := range out {
		if out[i].name != name {
			continue
		}
		out[i].data = data
		found = true
		break
	}
	require.True(t, found)

	var manifest Manifest
	require.NoError(t, json.Unmarshal(out[len(out)-1].data, &manifest))
	sum := sha256.Sum256(data)
	for i := range manifest.Tables {
		if manifest.Tables[i].Name == table {
			manifest.Tables[i].RowCount = int64(bytes.Count(data, []byte("\n")))
			manifest.Tables[i].SHA256 = hex.EncodeToString(sum[:])
		}
	}
	manifestData, err := json.Marshal(manifest)
	require.NoError(t, err)
	out[len(out)-1].data = manifestData
	return out
}

func replaceTableLine(t *testing.T, entries []tarEntry, table, line string) []tarEntry {
	t.Helper()
	return replaceTableData(t, entries, table, []byte(line+"\n"))
}

func reverseAlbumsLines(t *testing.T, entries []tarEntry) []tarEntry {
	t.Helper()
	var data []byte
	for _, entry := range entries {
		if entry.name == "tables/albums.jsonl" {
			data = entry.data
			break
		}
	}
	require.NotEmpty(t, data)
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	return replaceTableData(t, entries, "albums", []byte(strings.Join(lines, "\n")+"\n"))
}

func countAllBackupRows(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	schema, err := CanonicalSchema(db)
	require.NoError(t, err)
	var total int64
	for _, table := range schema.Tables {
		var count int64
		require.NoError(t, db.Table(table.Name).Count(&count).Error)
		total += count
	}
	return total
}

func TestValidateArchiveAcceptsExportedArchive(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	schema, err := CanonicalSchema(db)
	require.NoError(t, err)
	path := exportTestArchive(t, db, t.TempDir())

	info, err := ValidateArchive(context.Background(), path, databaseDriverSQLite, schema)
	require.NoError(t, err)
	require.Equal(t, ArchiveFormat, info.Manifest.Format)
	require.Equal(t, ArchiveFormatVersion, info.Manifest.FormatVersion)
	require.Len(t, info.Manifest.Tables, len(schema.Tables))
	require.Greater(t, info.TotalRows, int64(0))
}

func TestValidateArchiveRejectsInvalidArchivesWithoutDBChange(t *testing.T) {
	db := openBackupTestDB(t)
	seedBackupFixture(t, db)
	schema, _ := CanonicalSchema(db)
	valid := exportTestArchive(t, db, t.TempDir())
	before := countAllBackupRows(t, db)

	tests := []struct {
		name   string
		mutate func(t *testing.T, entries []tarEntry) []tarEntry
	}{
		{"missing manifest", func(t *testing.T, e []tarEntry) []tarEntry { return e[:len(e)-1] }},
		{"unknown extra entry", func(t *testing.T, e []tarEntry) []tarEntry {
			return append(e, tarEntry{name: "tables/unknown.jsonl"})
		}},
		{"duplicate entry", func(t *testing.T, e []tarEntry) []tarEntry {
			return append(e[:len(e)-1], e[0], e[len(e)-1])
		}},
		{"path traversal", func(t *testing.T, e []tarEntry) []tarEntry {
			out := append([]tarEntry(nil), e...)
			out[0].name = "../evil.jsonl"
			return out
		}},
		{"wrong format", func(t *testing.T, e []tarEntry) []tarEntry {
			return mutateManifest(t, e, func(m *Manifest) { m.Format = "other" })
		}},
		{"wrong version", func(t *testing.T, e []tarEntry) []tarEntry {
			return mutateManifest(t, e, func(m *Manifest) { m.FormatVersion = 2 })
		}},
		{"wrong driver", func(t *testing.T, e []tarEntry) []tarEntry {
			return mutateManifest(t, e, func(m *Manifest) { m.DatabaseDriver = databaseDriverPostgres })
		}},
		{"wrong schema hash", func(t *testing.T, e []tarEntry) []tarEntry {
			return mutateManifest(t, e, func(m *Manifest) { m.SchemaHash = "deadbeef" })
		}},
		{"wrong table sha", func(t *testing.T, e []tarEntry) []tarEntry {
			return mutateManifest(t, e, func(m *Manifest) { m.Tables[0].SHA256 = "deadbeef" })
		}},
		{"wrong table row count", func(t *testing.T, e []tarEntry) []tarEntry {
			return mutateManifest(t, e, func(m *Manifest) { m.Tables[0].RowCount++ })
		}},
		{"wrong column count in row", func(t *testing.T, e []tarEntry) []tarEntry {
			return replaceTableLine(t, e, "users", `["i","1"]`)
		}},
		{"bad value tag", func(t *testing.T, e []tarEntry) []tarEntry {
			return replaceTableLine(t, e, "users", `[["s","1"],null,null,["s","user"],null,["b",true]]`)
		}},
		{"invalid json line", func(t *testing.T, e []tarEntry) []tarEntry {
			return replaceTableLine(t, e, "users", `{broken`)
		}},
		{"child before parent album", func(t *testing.T, e []tarEntry) []tarEntry {
			return reverseAlbumsLines(t, e)
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			entries := readArchiveEntries(t, valid)
			mutated := tc.mutate(t, entries)
			path := writeArchiveEntries(t, t.TempDir(), mutated)
			_, err := ValidateArchive(context.Background(), path, databaseDriverSQLite, schema)
			require.ErrorIs(t, err, ErrInvalidArchive)
			require.Equal(t, before, countAllBackupRows(t, db))
		})
	}

	t.Run("broken gzip", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bad.ambackup")
		require.NoError(t, os.WriteFile(path, []byte("not-gzip"), 0o600))
		_, err := ValidateArchive(context.Background(), path, databaseDriverSQLite, schema)
		require.ErrorIs(t, err, ErrInvalidArchive)
	})
}

func TestValidateArchiveRequiresAdminUser(t *testing.T) {
	db := openBackupTestDB(t)
	user := &models.User{Username: "onlyuser", Admin: false}
	require.NoError(t, db.Create(user).Error)
	schema, _ := CanonicalSchema(db)
	path := exportTestArchive(t, db, t.TempDir())
	_, err := ValidateArchive(context.Background(), path, databaseDriverSQLite, schema)
	require.ErrorIs(t, err, ErrInvalidArchive)
}
