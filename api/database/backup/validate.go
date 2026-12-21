package backup

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"time"
)

const maxManifestSize = 64 << 20

type ArchiveInfo struct {
	Manifest    Manifest
	ArchiveSize int64
	TotalRows   int64
}

func invalidArchivef(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidArchive, fmt.Sprintf(format, args...))
}

func ValidateArchive(ctx context.Context, archivePath, driver string, schema Schema) (*ArchiveInfo, error) {
	hasAdmin := false
	seenAlbums := make(map[int64]struct{})

	info, err := walkArchive(ctx, archivePath, driver, schema, func(table TableSchema, _ int64, values []any) error {
		switch table.Name {
		case "users":
			adminIndex := columnIndex(table.Columns, "admin")
			if adminIndex >= 0 {
				if isAdmin, ok := values[adminIndex].(bool); ok && isAdmin {
					hasAdmin = true
				}
			}
		case "albums":
			idIndex := columnIndex(table.Columns, "id")
			parentIndex := columnIndex(table.Columns, "parent_album_id")
			if idIndex < 0 || parentIndex < 0 {
				return invalidArchivef("albums table schema is missing id columns")
			}
			id, ok := values[idIndex].(int64)
			if !ok || id <= 0 {
				return invalidArchivef("invalid album id")
			}
			if _, exists := seenAlbums[id]; exists {
				return invalidArchivef("duplicate album id %d", id)
			}
			if parent := values[parentIndex]; parent != nil {
				parentID, ok := parent.(int64)
				if !ok || parentID <= 0 {
					return invalidArchivef("invalid album parent id")
				}
				if _, exists := seenAlbums[parentID]; !exists {
					return invalidArchivef("album %d references parent %d before it appears", id, parentID)
				}
			}
			seenAlbums[id] = struct{}{}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !hasAdmin {
		return nil, invalidArchivef("archive does not contain an admin user")
	}
	return info, nil
}

func walkArchive(ctx context.Context, archivePath, driver string, schema Schema, onRow func(table TableSchema, rowIndex int64, values []any) error) (*ArchiveInfo, error) {
	stat, err := os.Stat(archivePath)
	if err != nil {
		return nil, invalidArchivef("stat archive: %v", err)
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return nil, invalidArchivef("open archive: %v", err)
	}
	defer file.Close()

	gz, err := gzip.NewReader(file)
	if err != nil {
		return nil, invalidArchivef("open gzip stream: %v", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)

	schemaHash, err := schema.Hash()
	if err != nil {
		return nil, err
	}

	var (
		manifest      Manifest
		manifestFound bool
		tableResults  []ManifestTable
		totalRows     int64
	)

	readEntry := func(wantName string, maxSize int64) ([]byte, error) {
		hdr, err := tr.Next()
		if err != nil {
			if err == io.EOF {
				return nil, invalidArchivef("missing archive entry %s", wantName)
			}
			return nil, invalidArchivef("read archive header for %s: %v", wantName, err)
		}
		if hdr.Name != wantName {
			return nil, invalidArchivef("unexpected archive entry %q, want %q", hdr.Name, wantName)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			return nil, invalidArchivef("archive entry %s is not a regular file", wantName)
		}
		if maxSize >= 0 && hdr.Size > maxSize {
			return nil, invalidArchivef("archive entry %s exceeds size limit", wantName)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			return nil, invalidArchivef("read archive entry %s: %v", wantName, err)
		}
		return data, nil
	}

	readTableEntry := func(table TableSchema) error {
		hdr, err := tr.Next()
		if err != nil {
			if err == io.EOF {
				return invalidArchivef("missing table entry %s", table.Name)
			}
			return invalidArchivef("read table entry %s: %v", table.Name, err)
		}
		wantName := "tables/" + table.Name + ".jsonl"
		if hdr.Name != wantName {
			return invalidArchivef("unexpected archive entry %q, want %q", hdr.Name, wantName)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			return invalidArchivef("table entry %s is not a regular file", table.Name)
		}

		hasher := sha256.New()
		reader := bufio.NewReader(tr)
		var rowCount int64
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			line, readErr := reader.ReadBytes('\n')
			if len(line) > 0 {
				if line[len(line)-1] != '\n' {
					return invalidArchivef("table %s row %d is not newline terminated", table.Name, rowCount+1)
				}
				content := line[:len(line)-1]
				if len(bytes.TrimSpace(content)) == 0 {
					return invalidArchivef("table %s contains an empty row", table.Name)
				}
				if _, err := hasher.Write(line); err != nil {
					return err
				}
				values, err := decodeRow(table.Columns, content)
				if err != nil {
					return invalidArchivef("table %s row %d: %v", table.Name, rowCount+1, err)
				}
				if err := onRow(table, rowCount, values); err != nil {
					return err
				}
				rowCount++
			}
			if readErr != nil {
				if readErr == io.EOF {
					break
				}
				return invalidArchivef("read table %s: %v", table.Name, readErr)
			}
		}

		tableResults = append(tableResults, ManifestTable{
			Name:     table.Name,
			Columns:  columnNames(table.Columns),
			RowCount: rowCount,
			SHA256:   hex.EncodeToString(hasher.Sum(nil)),
		})
		totalRows += rowCount
		return nil
	}

	for _, table := range schema.Tables {
		if err := readTableEntry(table); err != nil {
			return nil, err
		}
	}

	manifestBytes, err := readEntry("manifest.json", maxManifestSize)
	if err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(manifestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return nil, invalidArchivef("decode manifest: %v", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, invalidArchivef("manifest contains trailing data")
	}
	manifestFound = true

	// Nothing may follow the manifest.
	if hdr, err := tr.Next(); err != io.EOF {
		if err != nil {
			return nil, invalidArchivef("read trailing archive entry: %v", err)
		}
		if hdr != nil {
			return nil, invalidArchivef("unexpected trailing archive entry %q", hdr.Name)
		}
	}

	if !manifestFound {
		return nil, invalidArchivef("missing manifest")
	}
	if manifest.Format != ArchiveFormat {
		return nil, invalidArchivef("unsupported archive format %q", manifest.Format)
	}
	if manifest.FormatVersion != ArchiveFormatVersion {
		return nil, invalidArchivef("unsupported archive format version %d", manifest.FormatVersion)
	}
	if manifest.DatabaseDriver != driver {
		return nil, invalidArchivef("archive database driver %q does not match %q", manifest.DatabaseDriver, driver)
	}
	if _, err := time.Parse(time.RFC3339, manifest.CreatedAt); err != nil {
		return nil, invalidArchivef("invalid manifest createdAt: %v", err)
	}
	if manifest.SchemaHash != schemaHash {
		return nil, invalidArchivef("manifest schema hash does not match current schema")
	}
	if !reflect.DeepEqual(manifest.Schema, schema.Tables) {
		return nil, invalidArchivef("manifest schema does not match current schema")
	}
	if len(manifest.Tables) != len(tableResults) {
		return nil, invalidArchivef("manifest table count does not match archive")
	}
	for i := range tableResults {
		want := tableResults[i]
		got := manifest.Tables[i]
		if got.Name != want.Name || !reflect.DeepEqual(got.Columns, want.Columns) || got.RowCount != want.RowCount || got.SHA256 != want.SHA256 {
			return nil, invalidArchivef("manifest table metadata mismatch for %s", want.Name)
		}
	}

	return &ArchiveInfo{
		Manifest:    manifest,
		ArchiveSize: stat.Size(),
		TotalRows:   totalRows,
	}, nil
}

func columnIndex(columns []Column, name string) int {
	for i, column := range columns {
		if column.Name == name {
			return i
		}
	}
	return -1
}
