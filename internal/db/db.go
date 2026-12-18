package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type DB struct {
	read  *sql.DB
	write *sql.DB
}

func New(stateDir string) (*DB, error) {
	path := filepath.Join(stateDir, "spola.sqlite")
	dsn := path + "?_txlock=immediate"

	write, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open write db: %w", err)
	}
	write.SetMaxOpenConns(1)

	read, err := sql.Open("sqlite", dsn)
	if err != nil {
		write.Close()
		return nil, fmt.Errorf("open read db: %w", err)
	}

	for _, db := range []*sql.DB{write, read} {
		for _, pragma := range []string{
			"PRAGMA journal_mode=WAL",
			"PRAGMA synchronous=NORMAL",
			"PRAGMA busy_timeout=5000",
			"PRAGMA cache_size=-20000",
			"PRAGMA foreign_keys=ON",
		} {
			if _, err := db.Exec(pragma); err != nil {
				return nil, fmt.Errorf("%s: %w", pragma, err)
			}
		}
	}

	if err := migrate(write); err != nil {
		write.Close()
		read.Close()
		return nil, err
	}

	return &DB{read: read, write: write}, nil
}

func migrate(db *sql.DB) error {
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS links (
			id         INTEGER PRIMARY KEY,
			slug       TEXT UNIQUE NOT NULL,
			target     TEXT NOT NULL,
			status     INTEGER NOT NULL DEFAULT 302,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			expires_at TEXT,
			hits       INTEGER NOT NULL DEFAULT 0
		);

		CREATE TABLE IF NOT EXISTS files (
			id           TEXT PRIMARY KEY,
			slug         TEXT UNIQUE NOT NULL,
			name         TEXT NOT NULL,
			size         INTEGER,
			content_type TEXT,
			storage_path TEXT,
			created_at   TEXT NOT NULL,
			expires_at   TEXT,
			revoked      INTEGER NOT NULL DEFAULT 0
		);

		CREATE TABLE IF NOT EXISTS uploads (
			id           TEXT PRIMARY KEY,
			name         TEXT,
			size         INTEGER,
			content_type TEXT,
			storage_path TEXT,
			created_at   TEXT NOT NULL,
			completed_at TEXT,
			slug         TEXT
		);

		CREATE TABLE IF NOT EXISTS audit (
			id      INTEGER PRIMARY KEY,
			at      TEXT NOT NULL,
			who     TEXT NOT NULL,
			action  TEXT NOT NULL,
			subject TEXT,
			detail  TEXT
		);

		CREATE TABLE IF NOT EXISTS clicks (
			id         INTEGER PRIMARY KEY,
			slug       TEXT NOT NULL,
			clicked_at TEXT NOT NULL,
			referrer   TEXT,
			country    TEXT,
			ua         TEXT,
			ip_hash    TEXT
		);
		CREATE INDEX IF NOT EXISTS idx_clicks_slug ON clicks(slug);
		CREATE INDEX IF NOT EXISTS idx_clicks_at ON clicks(clicked_at);
	`)
	return err
}

func (d *DB) Close() error {
	d.read.Close()
	return d.write.Close()
}

func (d *DB) Audit(who, action, subject string, detail any) {
	var detailStr string
	if detail != nil {
		b, _ := json.Marshal(detail)
		detailStr = string(b)
	}
	d.write.Exec(
		"INSERT INTO audit (at, who, action, subject, detail) VALUES (?, ?, ?, ?, ?)",
		time.Now().UTC().Format(time.RFC3339), who, action, subject, detailStr,
	)
}

type Link struct {
	ID        int64   `json:"id"`
	Slug      string  `json:"slug"`
	Target    string  `json:"target"`
	Status    int     `json:"status"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
	ExpiresAt *string `json:"expiresAt,omitempty"`
	Hits      int64   `json:"hits"`
}

func (d *DB) ListLinks() ([]Link, error) {
	rows, err := d.read.Query(
		"SELECT id, slug, target, status, created_at, updated_at, expires_at, hits FROM links ORDER BY created_at DESC",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		if err := rows.Scan(&l.ID, &l.Slug, &l.Target, &l.Status, &l.CreatedAt, &l.UpdatedAt, &l.ExpiresAt, &l.Hits); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	if out == nil {
		out = []Link{}
	}
	return out, rows.Err()
}

func (d *DB) GetLink(slug string) (*Link, error) {
	var l Link
	err := d.read.QueryRow(
		"SELECT id, slug, target, status, created_at, updated_at, expires_at, hits FROM links WHERE slug = ?", slug,
	).Scan(&l.ID, &l.Slug, &l.Target, &l.Status, &l.CreatedAt, &l.UpdatedAt, &l.ExpiresAt, &l.Hits)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (d *DB) CreateLink(slug, target string, status int, expiresAt *string) (*Link, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	if status == 0 {
		status = 302
	}
	res, err := d.write.Exec(
		"INSERT INTO links (slug, target, status, created_at, updated_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)",
		slug, target, status, now, now, expiresAt,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Link{
		ID:        id,
		Slug:      slug,
		Target:    target,
		Status:    status,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: expiresAt,
		Hits:      0,
	}, nil
}

func (d *DB) UpdateLink(slug, target string, status int, expiresAt *string) (*Link, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := d.write.Exec(
		"UPDATE links SET target = ?, status = ?, updated_at = ?, expires_at = ? WHERE slug = ?",
		target, status, now, expiresAt, slug,
	)
	if err != nil {
		return nil, err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	return d.GetLink(slug)
}

func (d *DB) DeleteLink(slug string) (bool, error) {
	result, err := d.write.Exec("DELETE FROM links WHERE slug = ?", slug)
	if err != nil {
		return false, err
	}
	n, _ := result.RowsAffected()
	return n > 0, nil
}

func (d *DB) SlugExists(slug string) (bool, error) {
	var n int
	err := d.read.QueryRow("SELECT 1 FROM links WHERE slug = ? UNION ALL SELECT 1 FROM files WHERE slug = ?", slug, slug).Scan(&n)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// --- Files ---

type File struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Name        string  `json:"name"`
	Size        int64   `json:"size"`
	ContentType string  `json:"contentType"`
	StoragePath string  `json:"storagePath"`
	CreatedAt   string  `json:"createdAt"`
	ExpiresAt   *string `json:"expiresAt,omitempty"`
	Revoked     bool    `json:"revoked"`
}

func (d *DB) ListFiles() ([]File, error) {
	rows, err := d.read.Query(
		"SELECT id, slug, name, size, content_type, storage_path, created_at, expires_at, revoked FROM files ORDER BY created_at DESC",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []File
	for rows.Next() {
		var f File
		var revoked int
		if err := rows.Scan(&f.ID, &f.Slug, &f.Name, &f.Size, &f.ContentType, &f.StoragePath, &f.CreatedAt, &f.ExpiresAt, &revoked); err != nil {
			return nil, err
		}
		f.Revoked = revoked != 0
		out = append(out, f)
	}
	if out == nil {
		out = []File{}
	}
	return out, rows.Err()
}

func (d *DB) GetFile(id string) (*File, error) {
	var f File
	var revoked int
	err := d.read.QueryRow(
		"SELECT id, slug, name, size, content_type, storage_path, created_at, expires_at, revoked FROM files WHERE id = ?", id,
	).Scan(&f.ID, &f.Slug, &f.Name, &f.Size, &f.ContentType, &f.StoragePath, &f.CreatedAt, &f.ExpiresAt, &revoked)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.Revoked = revoked != 0
	return &f, nil
}

func (d *DB) GetFileBySlug(slug string) (*File, error) {
	var f File
	var revoked int
	err := d.read.QueryRow(
		"SELECT id, slug, name, size, content_type, storage_path, created_at, expires_at, revoked FROM files WHERE slug = ?", slug,
	).Scan(&f.ID, &f.Slug, &f.Name, &f.Size, &f.ContentType, &f.StoragePath, &f.CreatedAt, &f.ExpiresAt, &revoked)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f.Revoked = revoked != 0
	return &f, nil
}

func (d *DB) CreateFile(id, slug, name string, size int64, contentType, storagePath string) (*File, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := d.write.Exec(
		"INSERT INTO files (id, slug, name, size, content_type, storage_path, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		id, slug, name, size, contentType, storagePath, now,
	)
	if err != nil {
		return nil, err
	}
	return &File{
		ID:          id,
		Slug:        slug,
		Name:        name,
		Size:        size,
		ContentType: contentType,
		StoragePath: storagePath,
		CreatedAt:   now,
	}, nil
}

func (d *DB) RevokeFile(id string) (bool, error) {
	result, err := d.write.Exec("UPDATE files SET revoked = 1 WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := result.RowsAffected()
	return n > 0, nil
}

func (d *DB) DeleteFile(id string) (bool, error) {
	result, err := d.write.Exec("DELETE FROM files WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := result.RowsAffected()
	return n > 0, nil
}

// --- Uploads ---

type Upload struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Size        int64   `json:"size"`
	ContentType string  `json:"contentType"`
	StoragePath string  `json:"storagePath"`
	CreatedAt   string  `json:"createdAt"`
	CompletedAt *string `json:"completedAt,omitempty"`
	Slug        string  `json:"slug"`
}

func (d *DB) CreateUpload(id, name string, size int64, contentType, storagePath, slug string) (*Upload, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := d.write.Exec(
		"INSERT INTO uploads (id, name, size, content_type, storage_path, created_at, slug) VALUES (?, ?, ?, ?, ?, ?, ?)",
		id, name, size, contentType, storagePath, now, slug,
	)
	if err != nil {
		return nil, err
	}
	return &Upload{
		ID:          id,
		Name:        name,
		Size:        size,
		ContentType: contentType,
		StoragePath: storagePath,
		CreatedAt:   now,
		Slug:        slug,
	}, nil
}

func (d *DB) GetUpload(id string) (*Upload, error) {
	var u Upload
	err := d.read.QueryRow(
		"SELECT id, name, size, content_type, storage_path, created_at, completed_at, slug FROM uploads WHERE id = ?", id,
	).Scan(&u.ID, &u.Name, &u.Size, &u.ContentType, &u.StoragePath, &u.CreatedAt, &u.CompletedAt, &u.Slug)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (d *DB) CompleteUpload(id string) (*Upload, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	result, err := d.write.Exec(
		"UPDATE uploads SET completed_at = ? WHERE id = ? AND completed_at IS NULL", now, id,
	)
	if err != nil {
		return nil, err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return nil, nil
	}
	return d.GetUpload(id)
}

func (d *DB) ListPendingUploads(olderThan time.Time) ([]Upload, error) {
	rows, err := d.read.Query(
		"SELECT id, name, size, content_type, storage_path, created_at, completed_at, slug FROM uploads WHERE completed_at IS NULL AND created_at < ?",
		olderThan.UTC().Format(time.RFC3339),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Upload
	for rows.Next() {
		var u Upload
		if err := rows.Scan(&u.ID, &u.Name, &u.Size, &u.ContentType, &u.StoragePath, &u.CreatedAt, &u.CompletedAt, &u.Slug); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	if out == nil {
		out = []Upload{}
	}
	return out, rows.Err()
}

func (d *DB) DeleteUpload(id string) error {
	_, err := d.write.Exec("DELETE FROM uploads WHERE id = ?", id)
	return err
}

// --- Audit ---

type AuditEntry struct {
	ID      int64   `json:"id"`
	At      string  `json:"at"`
	Who     string  `json:"who"`
	Action  string  `json:"action"`
	Subject *string `json:"subject,omitempty"`
	Detail  *string `json:"detail,omitempty"`
}

func (d *DB) ListAudit(limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := d.read.Query(
		"SELECT id, at, who, action, subject, detail FROM audit ORDER BY id DESC LIMIT ?", limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Who, &e.Action, &e.Subject, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if out == nil {
		out = []AuditEntry{}
	}
	return out, rows.Err()
}

// --- Stats ---

type Stats struct {
	Links       int   `json:"links"`
	Files       int   `json:"files"`
	TotalHits   int64 `json:"totalHits"`
	StorageUsed int64 `json:"storageUsed"`
	LiveFiles   int   `json:"liveFiles"`
	RevokedFiles int  `json:"revokedFiles"`
	DBSizeBytes int64 `json:"dbSizeBytes"`
}

func (d *DB) Stats() (*Stats, error) {
	s := &Stats{}
	d.read.QueryRow("SELECT COUNT(*) FROM links").Scan(&s.Links)
	d.read.QueryRow("SELECT COALESCE(SUM(hits),0) FROM links").Scan(&s.TotalHits)
	d.read.QueryRow("SELECT COUNT(*) FROM files").Scan(&s.Files)
	d.read.QueryRow("SELECT COUNT(*) FROM files WHERE revoked=0").Scan(&s.LiveFiles)
	d.read.QueryRow("SELECT COUNT(*) FROM files WHERE revoked=1").Scan(&s.RevokedFiles)
	d.read.QueryRow("SELECT COALESCE(SUM(size),0) FROM files").Scan(&s.StorageUsed)

	var pages int64
	var pageSize int64
	d.read.QueryRow("PRAGMA page_count").Scan(&pages)
	d.read.QueryRow("PRAGMA page_size").Scan(&pageSize)
	s.DBSizeBytes = pages * pageSize

	return s, nil
}

type TopLink struct {
	Slug   string `json:"slug"`
	Target string `json:"target"`
	Hits   int64  `json:"hits"`
}

func (d *DB) TopLinks(limit int) ([]TopLink, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	rows, err := d.read.Query(
		"SELECT slug, target, hits FROM links ORDER BY hits DESC LIMIT ?", limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopLink
	for rows.Next() {
		var t TopLink
		if err := rows.Scan(&t.Slug, &t.Target, &t.Hits); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if out == nil {
		out = []TopLink{}
	}
	return out, rows.Err()
}

func (d *DB) RecordClick(slug, referrer, country, ua, ipHash string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := d.write.Exec(
		"INSERT INTO clicks (slug, clicked_at, referrer, country, ua, ip_hash) VALUES (?, ?, ?, ?, ?, ?)",
		slug, now, referrer, country, ua, ipHash,
	)
	if err != nil {
		return err
	}
	_, err = d.write.Exec("UPDATE links SET hits = hits + 1 WHERE slug = ?", slug)
	return err
}

type Click struct {
	ID        int64  `json:"id"`
	Slug      string `json:"slug"`
	ClickedAt string `json:"clickedAt"`
	Referrer  string `json:"referrer,omitempty"`
	Country   string `json:"country,omitempty"`
	UA        string `json:"ua,omitempty"`
	Target    string `json:"target,omitempty"`
}

func (d *DB) RecentClicks(slug string, limit int) ([]Click, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var rows *sql.Rows
	var err error
	if slug != "" {
		rows, err = d.read.Query(
			"SELECT c.id, c.slug, c.clicked_at, COALESCE(c.referrer,''), COALESCE(c.country,''), COALESCE(c.ua,''), COALESCE(l.target,'') FROM clicks c LEFT JOIN links l ON c.slug = l.slug WHERE c.slug = ? ORDER BY c.clicked_at DESC LIMIT ?",
			slug, limit,
		)
	} else {
		rows, err = d.read.Query(
			"SELECT c.id, c.slug, c.clicked_at, COALESCE(c.referrer,''), COALESCE(c.country,''), COALESCE(c.ua,''), COALESCE(l.target,'') FROM clicks c LEFT JOIN links l ON c.slug = l.slug ORDER BY c.clicked_at DESC LIMIT ?",
			limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Click
	for rows.Next() {
		var c Click
		if err := rows.Scan(&c.ID, &c.Slug, &c.ClickedAt, &c.Referrer, &c.Country, &c.UA, &c.Target); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if out == nil {
		out = []Click{}
	}
	return out, rows.Err()
}

type ClickSummary struct {
	TotalClicks    int64            `json:"totalClicks"`
	Today          int64            `json:"today"`
	ThisWeek       int64            `json:"thisWeek"`
	TopReferrers   []ReferrerCount  `json:"topReferrers"`
	TopCountries   []CountryCount   `json:"topCountries"`
	ClicksByDay    []DayCount       `json:"clicksByDay"`
	UniqueVisitors int64            `json:"uniqueVisitors"`
}

type ReferrerCount struct {
	Referrer string `json:"referrer"`
	Count    int64  `json:"count"`
}

type CountryCount struct {
	Country string `json:"country"`
	Count   int64  `json:"count"`
}

type DayCount struct {
	Day   string `json:"day"`
	Count int64  `json:"count"`
}

func (d *DB) ClickSummaryForSlug(slug string) (*ClickSummary, error) {
	s := &ClickSummary{}
	now := time.Now().UTC()
	today := now.Format("2006-01-02")
	weekAgo := now.AddDate(0, 0, -7).Format(time.RFC3339)
	thirtyDaysAgo := now.AddDate(0, 0, -30).Format(time.RFC3339)

	whereSlug := ""
	var args []any
	if slug != "" {
		whereSlug = " WHERE slug = ?"
		args = []any{slug}
	}

	d.read.QueryRow("SELECT COUNT(*) FROM clicks"+whereSlug, args...).Scan(&s.TotalClicks)
	d.read.QueryRow("SELECT COUNT(*) FROM clicks"+whereSlug+" AND clicked_at >= ?",
		append(args, today+"T00:00:00Z")...).Scan(&s.Today)
	if whereSlug == "" {
		d.read.QueryRow("SELECT COUNT(*) FROM clicks WHERE clicked_at >= ?", today+"T00:00:00Z").Scan(&s.Today)
		d.read.QueryRow("SELECT COUNT(*) FROM clicks WHERE clicked_at >= ?", weekAgo).Scan(&s.ThisWeek)
		d.read.QueryRow("SELECT COUNT(DISTINCT ip_hash) FROM clicks WHERE ip_hash != ''").Scan(&s.UniqueVisitors)
	} else {
		d.read.QueryRow("SELECT COUNT(*) FROM clicks WHERE slug = ? AND clicked_at >= ?", slug, today+"T00:00:00Z").Scan(&s.Today)
		d.read.QueryRow("SELECT COUNT(*) FROM clicks WHERE slug = ? AND clicked_at >= ?", slug, weekAgo).Scan(&s.ThisWeek)
		d.read.QueryRow("SELECT COUNT(DISTINCT ip_hash) FROM clicks WHERE slug = ? AND ip_hash != ''", slug).Scan(&s.UniqueVisitors)
	}

	// Top referrers
	refQuery := "SELECT COALESCE(NULLIF(referrer,''),'(direct)'), COUNT(*) FROM clicks"
	if slug != "" {
		refQuery += " WHERE slug = ?"
	}
	refQuery += " GROUP BY referrer ORDER BY COUNT(*) DESC LIMIT 10"
	var refArgs []any
	if slug != "" {
		refArgs = []any{slug}
	}
	refRows, err := d.read.Query(refQuery, refArgs...)
	if err == nil {
		defer refRows.Close()
		for refRows.Next() {
			var r ReferrerCount
			refRows.Scan(&r.Referrer, &r.Count)
			s.TopReferrers = append(s.TopReferrers, r)
		}
	}
	if s.TopReferrers == nil {
		s.TopReferrers = []ReferrerCount{}
	}

	// Top countries
	cntQuery := "SELECT COALESCE(NULLIF(country,''),'Unknown'), COUNT(*) FROM clicks"
	if slug != "" {
		cntQuery += " WHERE slug = ?"
	}
	cntQuery += " GROUP BY country ORDER BY COUNT(*) DESC LIMIT 10"
	cntRows, err := d.read.Query(cntQuery, refArgs...)
	if err == nil {
		defer cntRows.Close()
		for cntRows.Next() {
			var c CountryCount
			cntRows.Scan(&c.Country, &c.Count)
			s.TopCountries = append(s.TopCountries, c)
		}
	}
	if s.TopCountries == nil {
		s.TopCountries = []CountryCount{}
	}

	// Clicks by day (last 30 days)
	dayQuery := "SELECT DATE(clicked_at) as d, COUNT(*) FROM clicks WHERE clicked_at >= ?"
	var dayArgs []any
	if slug != "" {
		dayQuery = "SELECT DATE(clicked_at) as d, COUNT(*) FROM clicks WHERE slug = ? AND clicked_at >= ?"
		dayArgs = []any{slug, thirtyDaysAgo}
	} else {
		dayArgs = []any{thirtyDaysAgo}
	}
	dayQuery += " GROUP BY d ORDER BY d"
	dayRows, err := d.read.Query(dayQuery, dayArgs...)
	if err == nil {
		defer dayRows.Close()
		for dayRows.Next() {
			var dc DayCount
			dayRows.Scan(&dc.Day, &dc.Count)
			s.ClicksByDay = append(s.ClicksByDay, dc)
		}
	}
	if s.ClicksByDay == nil {
		s.ClicksByDay = []DayCount{}
	}

	return s, nil
}
