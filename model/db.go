package model

import (
	"database/sql"
	"log"

	_ "github.com/glebarez/go-sqlite"
)

var DB *sql.DB

func InitDB(dbPath string) {
	var err error
	DB, err = sql.Open("sqlite", dbPath+"?_journal_mode=WAL")
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	migrate()
}

func migrate() {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS config (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS subscriptions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			rss_url TEXT NOT NULL,
			folder_cid TEXT DEFAULT '',
			enabled INTEGER DEFAULT 1,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS episodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			sub_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			torrent_hash TEXT NOT NULL,
			pub_date DATETIME,
			status TEXT DEFAULT 'pending',
			error_msg TEXT DEFAULT '',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (sub_id) REFERENCES subscriptions(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_episodes_sub_id ON episodes(sub_id)`,
		`CREATE INDEX IF NOT EXISTS idx_episodes_hash ON episodes(torrent_hash)`,
	}
	for _, q := range queries {
		if _, err := DB.Exec(q); err != nil {
			log.Fatalf("migration failed: %v", err)
		}
	}
}
