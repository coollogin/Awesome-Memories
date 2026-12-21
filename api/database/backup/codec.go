package backup

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"time"
)

const (
	ArchiveFormat        = "awesome-memories-db-backup"
	ArchiveFormatVersion = 1

	databaseDriverSQLite   = "sqlite"
	databaseDriverMySQL    = "mysql"
	databaseDriverPostgres = "postgres"
)

type ManifestTable struct {
	Name     string   `json:"name"`
	Columns  []string `json:"columns"`
	RowCount int64    `json:"rowCount"`
	SHA256   string   `json:"sha256"`
}

type Manifest struct {
	Format         string          `json:"format"`
	FormatVersion  int             `json:"formatVersion"`
	AppVersion     string          `json:"appVersion"`
	DatabaseDriver string          `json:"databaseDriver"`
	CreatedAt      string          `json:"createdAt"`
	SchemaHash     string          `json:"schemaHash"`
	Schema         []TableSchema   `json:"schema"`
	Tables         []ManifestTable `json:"tables"`
}

func encodeRow(cols []Column, values []any) ([]byte, error) {
	if len(cols) != len(values) {
		return nil, fmt.Errorf("column count %d does not match value count %d", len(cols), len(values))
	}

	encoded := make([]any, len(values))
	for i, col := range cols {
		value, err := encodeValue(col.Type, values[i])
		if err != nil {
			return nil, fmt.Errorf("column %s: %w", col.Name, err)
		}
		encoded[i] = value
	}

	return json.Marshal(encoded)
}

func encodeValue(colType string, value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	switch colType {
	case "integer":
		v, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("expected int64, got %T", value)
		}
		return []any{"i", strconv.FormatInt(v, 10)}, nil
	case "float":
		v, ok := value.(float64)
		if !ok {
			return nil, fmt.Errorf("expected float64, got %T", value)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("non-finite float value")
		}
		return []any{"f", v}, nil
	case "boolean":
		v, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("expected bool, got %T", value)
		}
		return []any{"b", v}, nil
	case "string":
		v, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("expected string, got %T", value)
		}
		return []any{"s", v}, nil
	case "time":
		v, ok := value.(time.Time)
		if !ok {
			return nil, fmt.Errorf("expected time.Time, got %T", value)
		}
		return []any{"t", v.UTC().Format(time.RFC3339Nano)}, nil
	case "bytes":
		v, ok := value.([]byte)
		if !ok {
			return nil, fmt.Errorf("expected []byte, got %T", value)
		}
		return []any{"x", base64.StdEncoding.EncodeToString(v)}, nil
	default:
		return nil, fmt.Errorf("unknown column type %q", colType)
	}
}

func decodeRow(cols []Column, line []byte) ([]any, error) {
	var rawValues []json.RawMessage
	if err := json.Unmarshal(line, &rawValues); err != nil {
		return nil, fmt.Errorf("decode row json: %w", err)
	}
	if len(rawValues) != len(cols) {
		return nil, fmt.Errorf("column count %d does not match value count %d", len(cols), len(rawValues))
	}

	values := make([]any, len(cols))
	for i, col := range cols {
		value, err := decodeValue(col.Type, rawValues[i])
		if err != nil {
			return nil, fmt.Errorf("column %s: %w", col.Name, err)
		}
		values[i] = value
	}
	return values, nil
}

func decodeValue(colType string, raw json.RawMessage) (any, error) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}

	var tagged []json.RawMessage
	if err := json.Unmarshal(raw, &tagged); err != nil || len(tagged) != 2 {
		return nil, fmt.Errorf("value must be null or [tag, value]")
	}

	var tag string
	if err := json.Unmarshal(tagged[0], &tag); err != nil {
		return nil, fmt.Errorf("decode value tag: %w", err)
	}

	wantTag := map[string]string{
		"integer": "i",
		"float":   "f",
		"boolean": "b",
		"string":  "s",
		"time":    "t",
		"bytes":   "x",
	}[colType]
	if wantTag == "" {
		return nil, fmt.Errorf("unknown column type %q", colType)
	}
	if tag != wantTag {
		return nil, fmt.Errorf("tag %q does not match column type %s", tag, colType)
	}

	switch colType {
	case "integer":
		var s string
		if err := json.Unmarshal(tagged[1], &s); err != nil {
			return nil, fmt.Errorf("integer value must be a string: %w", err)
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse integer: %w", err)
		}
		return v, nil
	case "float":
		var v float64
		if err := json.Unmarshal(tagged[1], &v); err != nil {
			return nil, fmt.Errorf("decode float: %w", err)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("non-finite float value")
		}
		return v, nil
	case "boolean":
		var v bool
		if err := json.Unmarshal(tagged[1], &v); err != nil {
			return nil, fmt.Errorf("decode boolean: %w", err)
		}
		return v, nil
	case "string":
		var v string
		if err := json.Unmarshal(tagged[1], &v); err != nil {
			return nil, fmt.Errorf("decode string: %w", err)
		}
		return v, nil
	case "time":
		var s string
		if err := json.Unmarshal(tagged[1], &s); err != nil {
			return nil, fmt.Errorf("time value must be a string: %w", err)
		}
		v, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return nil, fmt.Errorf("parse time: %w", err)
		}
		return v.UTC(), nil
	case "bytes":
		var s string
		if err := json.Unmarshal(tagged[1], &s); err != nil {
			return nil, fmt.Errorf("bytes value must be a string: %w", err)
		}
		v, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return nil, fmt.Errorf("decode base64: %w", err)
		}
		return v, nil
	default:
		return nil, fmt.Errorf("unknown column type %q", colType)
	}
}
