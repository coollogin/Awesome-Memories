package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/photoview/photoview/api/database"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

var schemaTableOrder = []string{
	"users",
	"site_info",
	"groups",
	"media_exif",
	"video_metadata",
	"albums",
	"media",
	"media_urls",
	"access_tokens",
	"share_tokens",
	"user_media_data",
	"user_albums",
	"user_preferences",
	"face_groups",
	"image_faces",
	"dsphoto_sessions",
	"group_members",
	"album_acl_entries",
	"audit_events",
	"media_metadata",
	"media_metadata_tags",
	"media_metadata_descriptions",
	"media_metadata_sources",
	"media_metadata_conflicts",
	"media_metadata_writebacks",
}

type Column struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	Nullable      bool   `json:"nullable"`
	PrimaryKey    bool   `json:"primaryKey"`
	AutoIncrement bool   `json:"autoIncrement"`
}

type TableSchema struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
}

type Schema struct {
	Tables []TableSchema `json:"tables"`
}

func CanonicalSchema(db *gorm.DB) (Schema, error) {
	tables := make(map[string]TableSchema, len(schemaTableOrder))

	for _, model := range database.Models() {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(model); err != nil {
			return Schema{}, fmt.Errorf("parse model schema: %w", err)
		}

		table := TableSchema{
			Name:    stmt.Schema.Table,
			Columns: make([]Column, 0, len(stmt.Schema.Fields)),
		}

		for _, field := range stmt.Schema.Fields {
			if field.DBName == "" {
				continue
			}

			columnType, err := columnType(field)
			if err != nil {
				return Schema{}, fmt.Errorf("table %s column %s: %w", stmt.Schema.Table, field.DBName, err)
			}

			table.Columns = append(table.Columns, Column{
				Name:          field.DBName,
				Type:          columnType,
				Nullable:      !field.NotNull && !field.PrimaryKey,
				PrimaryKey:    field.PrimaryKey,
				AutoIncrement: field.AutoIncrement,
			})
		}

		if _, exists := tables[table.Name]; exists {
			return Schema{}, fmt.Errorf("duplicate table in models: %s", table.Name)
		}
		tables[table.Name] = table
	}

	if len(tables) != len(schemaTableOrder) {
		return Schema{}, fmt.Errorf("model tables count %d does not match canonical order %d", len(tables), len(schemaTableOrder))
	}

	result := Schema{Tables: make([]TableSchema, 0, len(schemaTableOrder))}
	for _, name := range schemaTableOrder {
		table, ok := tables[name]
		if !ok {
			return Schema{}, fmt.Errorf("model table missing from canonical order: %s", name)
		}
		result.Tables = append(result.Tables, table)
	}

	return result, nil
}

func columnType(field *schema.Field) (string, error) {
	switch field.DataType {
	case schema.Bool:
		return "boolean", nil
	case schema.Int, schema.Uint:
		return "integer", nil
	case schema.Float:
		return "float", nil
	case schema.String:
		return "string", nil
	case schema.Time:
		return "time", nil
	case schema.Bytes:
		return "bytes", nil
	}

	dataType := strings.ToUpper(string(field.DataType))
	switch {
	case strings.Contains(dataType, "CHAR"), strings.Contains(dataType, "TEXT"), strings.Contains(dataType, "CLOB"):
		return "string", nil
	case strings.Contains(dataType, "BLOB"), strings.Contains(dataType, "BYTE"), strings.Contains(dataType, "BINARY"):
		return "bytes", nil
	}

	fieldType := field.FieldType
	for fieldType.Kind() == reflect.Pointer {
		fieldType = fieldType.Elem()
	}
	switch {
	case fieldType == reflect.TypeOf(time.Time{}):
		return "time", nil
	case fieldType.Kind() == reflect.Bool:
		return "boolean", nil
	case fieldType.Kind() >= reflect.Int && fieldType.Kind() <= reflect.Uint64:
		return "integer", nil
	case fieldType.Kind() == reflect.Float32 || fieldType.Kind() == reflect.Float64:
		return "float", nil
	case fieldType.Kind() == reflect.String:
		return "string", nil
	case fieldType.Kind() == reflect.Array || fieldType.Kind() == reflect.Slice:
		return "bytes", nil
	}

	return "", fmt.Errorf("unsupported data type %s", field.DataType)
}

func (s Schema) Hash() (string, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (s Schema) Table(name string) (TableSchema, bool) {
	for _, table := range s.Tables {
		if table.Name == name {
			columns := append([]Column(nil), table.Columns...)
			return TableSchema{Name: table.Name, Columns: columns}, true
		}
	}
	return TableSchema{}, false
}
