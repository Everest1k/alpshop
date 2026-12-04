package main

// Создаёт новые таблицы и в чистой базе, и в уже существующем томе MySQL.
func initSchema() error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS sessions (
			id CHAR(64) CHARACTER SET ascii COLLATE ascii_bin PRIMARY KEY,
			csrf_token CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
			expires_at DATETIME NOT NULL,
			INDEX (expires_at)
		)`,
		`CREATE TABLE IF NOT EXISTS product_pdfs (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			product_id INT NOT NULL,
			file_name VARCHAR(255) NOT NULL,
			content MEDIUMBLOB NOT NULL,
			FOREIGN KEY (product_id) REFERENCES products (id) ON DELETE CASCADE
		) DEFAULT CHARSET = utf8mb4`,
		`DELETE FROM sessions WHERE expires_at <= UTC_TIMESTAMP()`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}
