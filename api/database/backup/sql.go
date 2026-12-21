package backup

import (
	"fmt"
	"strings"
)

func quoteIdentifier(driver, name string) string {
	switch driver {
	case databaseDriverMySQL:
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	case databaseDriverSQLite, databaseDriverPostgres:
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	default:
		panic(fmt.Sprintf("unsupported database driver %q", driver))
	}
}

func deleteAllSQL(driver string, schema Schema) ([]string, error) {
	switch driver {
	case databaseDriverSQLite, databaseDriverMySQL:
		statements := make([]string, 0, len(schema.Tables))
		for i := len(schema.Tables) - 1; i >= 0; i-- {
			statements = append(statements, fmt.Sprintf("DELETE FROM %s", quoteIdentifier(driver, schema.Tables[i].Name)))
		}
		return statements, nil
	case databaseDriverPostgres:
		names := make([]string, 0, len(schema.Tables))
		for i := len(schema.Tables) - 1; i >= 0; i-- {
			names = append(names, quoteIdentifier(driver, schema.Tables[i].Name))
		}
		return []string{fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY CASCADE", strings.Join(names, ", "))}, nil
	default:
		return nil, fmt.Errorf("unsupported database driver %q", driver)
	}
}

func insertBatchSQL(driver string, table TableSchema, rows int) (string, error) {
	if rows <= 0 {
		return "", fmt.Errorf("insert batch must contain at least one row")
	}
	if len(table.Columns) == 0 {
		return "", fmt.Errorf("table %s has no columns", table.Name)
	}

	quotedColumns := make([]string, len(table.Columns))
	for i, column := range table.Columns {
		quotedColumns[i] = quoteIdentifier(driver, column.Name)
	}

	var placeholder func(index int) string
	switch driver {
	case databaseDriverSQLite, databaseDriverMySQL:
		placeholder = func(int) string { return "?" }
	case databaseDriverPostgres:
		placeholder = func(index int) string { return fmt.Sprintf("$%d", index) }
	default:
		return "", fmt.Errorf("unsupported database driver %q", driver)
	}

	valueGroups := make([]string, 0, rows)
	index := 1
	for row := 0; row < rows; row++ {
		placeholders := make([]string, len(table.Columns))
		for col := range table.Columns {
			placeholders[col] = placeholder(index)
			index++
		}
		valueGroups = append(valueGroups, "("+strings.Join(placeholders, ", ")+")")
	}

	return fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES %s",
		quoteIdentifier(driver, table.Name),
		strings.Join(quotedColumns, ", "),
		strings.Join(valueGroups, ", "),
	), nil
}

func sequenceResetSQL(driver string, table TableSchema) (string, error) {
	if driver != databaseDriverPostgres {
		return "", nil
	}

	var autoColumns []Column
	for _, column := range table.Columns {
		if column.PrimaryKey && column.AutoIncrement {
			autoColumns = append(autoColumns, column)
		}
	}
	if len(autoColumns) != 1 {
		return "", nil
	}

	column := autoColumns[0]
	quotedColumn := quoteIdentifier(driver, column.Name)
	quotedTable := quoteIdentifier(driver, table.Name)
	escapedTable := strings.ReplaceAll(table.Name, "'", "''")
	escapedColumn := strings.ReplaceAll(column.Name, "'", "''")

	return fmt.Sprintf(
		"SELECT setval(pg_get_serial_sequence('%s', '%s'), COALESCE(MAX(%s), 1), MAX(%s) IS NOT NULL) FROM %s",
		escapedTable,
		escapedColumn,
		quotedColumn,
		quotedColumn,
		quotedTable,
	), nil
}
