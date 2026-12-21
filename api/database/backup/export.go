package backup

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/photoview/photoview/api/graphql/models"
	"gorm.io/gorm"
)

type nullableBytes struct {
	Bytes []byte
	Valid bool
}

func (n *nullableBytes) Scan(value any) error {
	if value == nil {
		n.Bytes = nil
		n.Valid = false
		return nil
	}
	switch v := value.(type) {
	case []byte:
		n.Bytes = append([]byte(nil), v...)
		n.Valid = true
	case string:
		n.Bytes = []byte(v)
		n.Valid = true
	default:
		return fmt.Errorf("cannot scan %T into bytes", value)
	}
	return nil
}

func appVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func (s *Service) Export(ctx context.Context, actor *models.User) (*ExportResult, error) {
	if !tryLockOperation() {
		s.recordAudit(ctx, actor, auditActionExport, "failure", map[string]any{
			"formatVersion": ArchiveFormatVersion,
			"errorCategory": "busy",
		}, true)
		return nil, ErrBusy
	}
	defer unlockOperation()

	if err := ensureBackupDir(s.backupDir); err != nil {
		s.recordAudit(ctx, actor, auditActionExport, "failure", map[string]any{
			"formatVersion": ArchiveFormatVersion,
			"errorCategory": "export_failed",
		}, true)
		return nil, err
	}

	tmpFile, err := os.CreateTemp(s.backupDir, ".export-*.ambackup")
	if err != nil {
		s.recordAudit(ctx, actor, auditActionExport, "failure", map[string]any{
			"formatVersion": ArchiveFormatVersion,
			"errorCategory": "export_failed",
		}, true)
		return nil, fmt.Errorf("create temporary export file: %w", err)
	}
	tmpPath := tmpFile.Name()
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpPath)
		return nil, fmt.Errorf("close temporary export file: %w", err)
	}

	createdAt := s.now().UTC()
	result, err := s.writeArchive(ctx, tmpPath, createdAt)
	if err != nil {
		os.Remove(tmpPath)
		s.recordAudit(ctx, actor, auditActionExport, "failure", map[string]any{
			"formatVersion": ArchiveFormatVersion,
			"errorCategory": safeErrorCategory(err, "export_failed"),
		}, true)
		return nil, err
	}

	exportResult := &ExportResult{
		Path:      tmpPath,
		SizeBytes: result.size,
		Tables:    len(result.manifest.Tables),
		Rows:      result.totalRows,
		CreatedAt: createdAt,
	}

	s.recordAudit(ctx, actor, auditActionExport, "success", map[string]any{
		"formatVersion": ArchiveFormatVersion,
		"tables":        exportResult.Tables,
		"rows":          exportResult.Rows,
		"sizeBytes":     exportResult.SizeBytes,
	}, true)

	return exportResult, nil
}

type archiveWriteResult struct {
	size      int64
	totalRows int64
	manifest  Manifest
}

func (s *Service) exportToFile(ctx context.Context, destPath string, exclusive bool) (*archiveWriteResult, error) {
	return s.writeArchive(ctx, destPath, s.now().UTC(), exclusive)
}

func (s *Service) writeArchive(ctx context.Context, destPath string, createdAt time.Time, exclusive ...bool) (result *archiveWriteResult, err error) {
	schema, err := CanonicalSchema(s.db)
	if err != nil {
		return nil, err
	}
	schemaHash, err := schema.Hash()
	if err != nil {
		return nil, err
	}

	useExclusive := len(exclusive) > 0 && exclusive[0]
	flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	if useExclusive {
		flags = os.O_CREATE | os.O_WRONLY | os.O_EXCL
	}
	file, err := os.OpenFile(destPath, flags, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create archive file: %w", err)
	}
	if err := os.Chmod(destPath, 0o600); err != nil {
		file.Close()
		os.Remove(destPath)
		return nil, fmt.Errorf("set archive permissions: %w", err)
	}

	cleanup := true
	defer func() {
		if err != nil {
			file.Close()
			if cleanup {
				os.Remove(destPath)
			}
		}
	}()

	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)

	driver := databaseDriverName(s.db)
	manifest := Manifest{
		Format:         ArchiveFormat,
		FormatVersion:  ArchiveFormatVersion,
		AppVersion:     appVersion(),
		DatabaseDriver: driver,
		CreatedAt:      createdAt.UTC().Format(time.RFC3339),
		SchemaHash:     schemaHash,
		Schema:         schema.Tables,
		Tables:         make([]ManifestTable, 0, len(schema.Tables)),
	}

	var totalRows int64

	txOpts := snapshotTxOptions(driver)
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, table := range schema.Tables {
			if s.hooks.exportBeforeTable != nil {
				if err := s.hooks.exportBeforeTable(table.Name); err != nil {
					return err
				}
			}

			rows, err := readTableRows(tx, driver, table)
			if err != nil {
				return fmt.Errorf("read table %s: %w", table.Name, err)
			}
			if table.Name == "albums" {
				rows, err = reorderAlbums(table, rows)
				if err != nil {
					return fmt.Errorf("order albums: %w", err)
				}
			}

			tableManifest, fileSize, err := s.writeTableTemp(tx, table, rows)
			if err != nil {
				return err
			}
			tempPath := filepath.Join(s.backupDir, tableManifest.tempName)
			if err := appendTarFile(tw, "tables/"+table.Name+".jsonl", tempPath, fileSize, createdAt); err != nil {
				os.Remove(tempPath)
				return err
			}
			os.Remove(tempPath)

			manifest.Tables = append(manifest.Tables, ManifestTable{
				Name:     table.Name,
				Columns:  columnNames(table.Columns),
				RowCount: int64(len(rows)),
				SHA256:   tableManifest.sha256,
			})
			totalRows += int64(len(rows))
		}

		manifestBytes, err := json.Marshal(manifest)
		if err != nil {
			return fmt.Errorf("encode manifest: %w", err)
		}
		hdr := &tar.Header{
			Name:    "manifest.json",
			Mode:    0o600,
			Size:    int64(len(manifestBytes)),
			ModTime: createdAt,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err = tw.Write(manifestBytes)
		return err
	}, txOpts)
	if err != nil {
		tw.Close()
		gz.Close()
		return nil, err
	}

	if err := tw.Close(); err != nil {
		gz.Close()
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	if err := file.Sync(); err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}

	info, err := os.Stat(destPath)
	if err != nil {
		return nil, err
	}
	cleanup = false

	return &archiveWriteResult{
		size:      info.Size(),
		totalRows: totalRows,
		manifest:  manifest,
	}, nil
}

func snapshotTxOptions(driver string) *sql.TxOptions {
	if driver == databaseDriverSQLite {
		return &sql.TxOptions{}
	}
	return &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	}
}

type tableTempResult struct {
	tempName string
	sha256   string
}

func (s *Service) writeTableTemp(tx *gorm.DB, table TableSchema, rows [][]any) (tableTempResult, int64, error) {
	tmp, err := os.CreateTemp(s.backupDir, ".table-*.jsonl")
	if err != nil {
		return tableTempResult{}, 0, fmt.Errorf("create temp table file: %w", err)
	}
	tmpPath := tmp.Name()
	remove := true
	defer func() {
		if remove {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return tableTempResult{}, 0, err
	}

	hasher := sha256.New()
	writer := bufio.NewWriter(tmp)
	for _, values := range rows {
		line, err := encodeRow(table.Columns, values)
		if err != nil {
			return tableTempResult{}, 0, fmt.Errorf("encode row for table %s: %w", table.Name, err)
		}
		if _, err := hasher.Write(line); err != nil {
			return tableTempResult{}, 0, err
		}
		if _, err := hasher.Write([]byte("\n")); err != nil {
			return tableTempResult{}, 0, err
		}
		if _, err := writer.Write(line); err != nil {
			return tableTempResult{}, 0, err
		}
		if err := writer.WriteByte('\n'); err != nil {
			return tableTempResult{}, 0, err
		}
	}
	if err := writer.Flush(); err != nil {
		return tableTempResult{}, 0, err
	}
	if err := tmp.Sync(); err != nil {
		return tableTempResult{}, 0, err
	}
	info, err := tmp.Stat()
	if err != nil {
		return tableTempResult{}, 0, err
	}
	if err := tmp.Close(); err != nil {
		return tableTempResult{}, 0, err
	}
	remove = false

	return tableTempResult{
		tempName: filepath.Base(tmpPath),
		sha256:   hex.EncodeToString(hasher.Sum(nil)),
	}, info.Size(), nil
}

func appendTarFile(tw *tar.Writer, archiveName, path string, size int64, modTime time.Time) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	hdr := &tar.Header{
		Name:    archiveName,
		Mode:    0o600,
		Size:    size,
		ModTime: modTime,
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err = io.Copy(tw, file)
	return err
}

func columnNames(columns []Column) []string {
	names := make([]string, len(columns))
	for i, column := range columns {
		names[i] = column.Name
	}
	return names
}

func readTableRows(tx *gorm.DB, driver string, table TableSchema) ([][]any, error) {
	quotedColumns := make([]string, len(table.Columns))
	tableColumns := make([]string, len(table.Columns))
	var pkColumns []string
	for i, column := range table.Columns {
		quotedColumns[i] = quoteIdentifier(driver, column.Name)
		tableColumns[i] = column.Name
		if column.PrimaryKey {
			pkColumns = append(pkColumns, quoteIdentifier(driver, column.Name))
		}
	}
	if len(pkColumns) == 0 {
		pkColumns = quotedColumns
	}

	query := fmt.Sprintf(
		"SELECT %s FROM %s ORDER BY %s",
		strings.Join(quotedColumns, ", "),
		quoteIdentifier(driver, table.Name),
		strings.Join(pkColumns, ", "),
	)

	rows, err := tx.Raw(query).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result [][]any
	for rows.Next() {
		dest := make([]any, len(table.Columns))
		for i, column := range table.Columns {
			dest[i] = newScanTarget(column)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		values := make([]any, len(dest))
		for i := range dest {
			values[i] = extractScanValue(dest[i])
		}
		result = append(result, values)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func newScanTarget(column Column) any {
	switch column.Type {
	case "integer":
		return new(sql.NullInt64)
	case "float":
		return new(sql.NullFloat64)
	case "boolean":
		return new(sql.NullBool)
	case "string":
		return new(sql.NullString)
	case "time":
		return new(sql.NullTime)
	case "bytes":
		return &nullableBytes{}
	default:
		return new(sql.NullString)
	}
}

func extractScanValue(target any) any {
	switch v := target.(type) {
	case *sql.NullInt64:
		if v.Valid {
			return v.Int64
		}
	case *sql.NullFloat64:
		if v.Valid {
			return v.Float64
		}
	case *sql.NullBool:
		if v.Valid {
			return v.Bool
		}
	case *sql.NullString:
		if v.Valid {
			return v.String
		}
	case *sql.NullTime:
		if v.Valid {
			return v.Time.UTC()
		}
	case *nullableBytes:
		if v.Valid {
			return v.Bytes
		}
	}
	return nil
}

func reorderAlbums(table TableSchema, rows [][]any) ([][]any, error) {
	idIndex, parentIndex := -1, -1
	for i, column := range table.Columns {
		switch column.Name {
		case "id":
			idIndex = i
		case "parent_album_id":
			parentIndex = i
		}
	}
	if idIndex < 0 || parentIndex < 0 {
		return nil, fmt.Errorf("albums schema missing id or parent_album_id")
	}

	rowsByID := make(map[int64][]any, len(rows))
	idsInOrder := make([]int64, 0, len(rows))
	for _, row := range rows {
		id, ok := row[idIndex].(int64)
		if !ok || id <= 0 {
			return nil, fmt.Errorf("invalid album id")
		}
		if _, exists := rowsByID[id]; exists {
			return nil, fmt.Errorf("duplicate album id %d", id)
		}
		rowsByID[id] = row
		idsInOrder = append(idsInOrder, id)
	}

	state := make(map[int64]int, len(rows))
	ordered := make([][]any, 0, len(rows))
	var visit func(id int64) error
	visit = func(id int64) error {
		switch state[id] {
		case 2:
			return nil
		case 1:
			return fmt.Errorf("album parent cycle at id %d", id)
		}
		state[id] = 1
		row := rowsByID[id]
		if parentValue := row[parentIndex]; parentValue != nil {
			parentID, ok := parentValue.(int64)
			if !ok || parentID <= 0 {
				return fmt.Errorf("invalid parent album id")
			}
			if _, exists := rowsByID[parentID]; !exists {
				return fmt.Errorf("missing parent album %d", parentID)
			}
			if err := visit(parentID); err != nil {
				return err
			}
		}
		state[id] = 2
		ordered = append(ordered, row)
		return nil
	}
	for _, id := range idsInOrder {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}
