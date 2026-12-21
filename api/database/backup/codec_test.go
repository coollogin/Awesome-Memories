package backup

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestEncodeDecodeRowRoundTrip(t *testing.T) {
	ts := time.Date(2026, 12, 18, 10, 20, 30, 123456789, time.UTC)
	cols := []Column{
		{Name: "i", Type: "integer"},
		{Name: "f", Type: "float", Nullable: true},
		{Name: "b", Type: "boolean"},
		{Name: "s", Type: "string", Nullable: true},
		{Name: "t", Type: "time"},
		{Name: "x", Type: "bytes"},
	}
	values := []any{int64(42), nil, true, "hello", ts, []byte{1, 2, 3}}

	line, err := encodeRow(cols, values)
	require.NoError(t, err)
	require.Equal(t, `[["i","42"],null,["b",true],["s","hello"],["t","2026-12-18T10:20:30.123456789Z"],["x","AQID"]]`, string(line))

	decoded, err := decodeRow(cols, line)
	require.NoError(t, err)
	require.Equal(t, values, decoded)
}

func TestDecodeRowRejectsMismatchedOrInvalidValues(t *testing.T) {
	cols := []Column{{Name: "i", Type: "integer"}, {Name: "b", Type: "boolean"}, {Name: "x", Type: "bytes"}}
	cases := map[string]string{
		"wrong column count": `[["i","1"]]`,
		"bad tag":            `[["s","x"],["b",true],["x","AQID"]]`,
		"bad int":            `[["i","nope"],["b",true],["x","AQID"]]`,
		"bad bool":           `[["i","1"],["b","true"],["x","AQID"]]`,
		"bad base64":         `[["i","1"],["b",true],["x","!!!"]]`,
		"not array":          `{"i":1}`,
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := decodeRow(cols, []byte(line))
			require.Error(t, err)
		})
	}

	_, err := encodeRow([]Column{{Name: "f", Type: "float"}}, []any{json.Number("NaN")})
	require.Error(t, err)
}
