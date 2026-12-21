package backup

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInsertBatchSQLPerDriver(t *testing.T) {
	table := TableSchema{Name: "users", Columns: []Column{{Name: "id"}, {Name: "name"}}}
	sqlite, err := insertBatchSQL(databaseDriverSQLite, table, 2)
	require.NoError(t, err)
	require.Equal(t, `INSERT INTO "users" ("id", "name") VALUES (?, ?), (?, ?)`, sqlite)

	mysql, err := insertBatchSQL(databaseDriverMySQL, table, 2)
	require.NoError(t, err)
	require.Equal(t, "INSERT INTO `users` (`id`, `name`) VALUES (?, ?), (?, ?)", mysql)

	postgres, err := insertBatchSQL(databaseDriverPostgres, table, 2)
	require.NoError(t, err)
	require.Equal(t, `INSERT INTO "users" ("id", "name") VALUES ($1, $2), ($3, $4)`, postgres)
}

func TestDeleteAllAndSequenceResetSQL(t *testing.T) {
	schema := Schema{Tables: []TableSchema{
		{Name: "users", Columns: []Column{{Name: "id", Type: "integer", PrimaryKey: true, AutoIncrement: true}}},
		{Name: "media", Columns: []Column{{Name: "id", Type: "integer", PrimaryKey: true, AutoIncrement: true}}},
	}}
	sqlite, err := deleteAllSQL(databaseDriverSQLite, schema)
	require.NoError(t, err)
	require.Equal(t, []string{`DELETE FROM "media"`, `DELETE FROM "users"`}, sqlite)

	mysql, err := deleteAllSQL(databaseDriverMySQL, schema)
	require.NoError(t, err)
	require.Equal(t, []string{"DELETE FROM `media`", "DELETE FROM `users`"}, mysql)

	postgres, err := deleteAllSQL(databaseDriverPostgres, schema)
	require.NoError(t, err)
	require.Len(t, postgres, 1)
	require.Contains(t, postgres[0], "TRUNCATE TABLE")
	require.Contains(t, postgres[0], "RESTART IDENTITY CASCADE")
	require.Less(t, strings.Index(postgres[0], `"media"`), strings.Index(postgres[0], `"users"`))

	reset, err := sequenceResetSQL(databaseDriverPostgres, schema.Tables[0])
	require.NoError(t, err)
	require.Contains(t, reset, "setval")
	require.Contains(t, reset, "MAX")
	require.Contains(t, reset, `"users"`)

	empty, err := sequenceResetSQL(databaseDriverSQLite, schema.Tables[0])
	require.NoError(t, err)
	require.Empty(t, empty)
}

func TestInsertBatchSQLRejectsEmptyInputs(t *testing.T) {
	table := TableSchema{Name: "users", Columns: []Column{{Name: "id"}}}
	_, err := insertBatchSQL(databaseDriverSQLite, table, 0)
	require.Error(t, err)

	_, err = insertBatchSQL(databaseDriverSQLite, TableSchema{Name: "users"}, 1)
	require.Error(t, err)

	_, err = deleteAllSQL("oracle", Schema{})
	require.Error(t, err)
}
