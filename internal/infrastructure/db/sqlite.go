package db

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

// OpenSQLite 打开SQLite数据库连接
func OpenSQLite(dsn string) (*sql.DB, error) {
	return sql.Open("sqlite", dsn)
}
