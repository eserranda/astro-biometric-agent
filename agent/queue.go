package agent

import (
	"astro-biometric-agent/config"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"time"

	_ "modernc.org/sqlite"
)

const (
	SyncStatusSuccess = "SUCCESS"
	SyncStatusFailed  = "FAILED"
	SyncStatusEmpty   = "EMPTY"
)

// SyncLog merepresentasikan satu baris log status pengiriman presensi per mesin dan tanggal di SQLite.
type SyncLog struct {
	DeviceUUID   string
	DeviceName   string
	TargetDate   string
	LastPullAt   string
	RecordsCount int
	Status       string
	RetryCount   int
	LastError    string
	SyncedAt     string
}

// Store mengelola database SQLite lokal yang hanya menyimpan log status sinkronisasi (berhasil/gagal) per mesin & tanggal.
type Store struct {
	db *sql.DB
}

// NewStore membuka (atau membuat) database SQLite lokal pada dbPath dan menyiapkan tabel sync_logs.
func NewStore(dbPath string) (*Store, error) {
	if dbPath == "" {
		dbPath = "astro_agent.db"
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite db %q: %w", dbPath, err)
	}

	db.SetMaxOpenConns(1)

	schema := `
	PRAGMA journal_mode=WAL;
	PRAGMA busy_timeout=5000;

	CREATE TABLE IF NOT EXISTS sync_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		device_uuid TEXT NOT NULL,
		device_name TEXT NOT NULL DEFAULT '',
		target_date TEXT NOT NULL,
		last_pull_at TEXT NOT NULL,
		records_count INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL,
		retry_count INTEGER NOT NULL DEFAULT 0,
		last_error TEXT NOT NULL DEFAULT '',
		synced_at TEXT NOT NULL DEFAULT '',
		UNIQUE(device_uuid, target_date)
	);

	CREATE INDEX IF NOT EXISTS idx_sync_logs_status_date
		ON sync_logs(device_uuid, status, target_date);

	-- Tabel cache konfigurasi branch & daftar mesin (dibatasi maksimal 1 baris dengan id = 1 agar selalu tertimpa dan tidak menumpuk)
	CREATE TABLE IF NOT EXISTS branch_config_cache (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		branch_uuid TEXT NOT NULL,
		company_uuid TEXT NOT NULL,
		branch_name TEXT NOT NULL DEFAULT '',
		timezone TEXT NOT NULL DEFAULT '',
		devices_json TEXT NOT NULL DEFAULT '[]',
		updated_at TEXT NOT NULL
	);
	`

	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to initialize sqlite schema: %w", err)
	}

	return &Store{db: db}, nil
}

// Close menutup koneksi database SQLite.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// LogSuccess mencatat bahwa data presensi untuk mesin dan tanggal tersebut telah berhasil dikirim ke API Astro.
func (s *Store) LogSuccess(deviceUUID, deviceName, targetDate string, recordsCount int, now time.Time) {
	if s == nil || s.db == nil {
		return
	}
	nowStr := now.Format("2006-01-02 15:04:05")
	_, err := s.db.Exec(`
		INSERT INTO sync_logs (
			device_uuid, device_name, target_date, last_pull_at,
			records_count, status, retry_count, last_error, synced_at
		) VALUES (?, ?, ?, ?, ?, ?, 0, '', ?)
		ON CONFLICT(device_uuid, target_date) DO UPDATE SET
			device_name = excluded.device_name,
			last_pull_at = excluded.last_pull_at,
			records_count = excluded.records_count,
			status = excluded.status,
			last_error = '',
			synced_at = excluded.synced_at
	`, deviceUUID, deviceName, targetDate, nowStr, recordsCount, SyncStatusSuccess, nowStr)
	if err != nil {
		log.Printf("[SQLite] Warning: failed to write SUCCESS log for %s (%s): %v", deviceName, targetDate, err)
	}
}

// LogEmpty mencatat bahwa mesin berhasil diperiksa
// pada tanggal tersebut namun belum ada data tap presensi.
func (s *Store) LogEmpty(deviceUUID, deviceName, targetDate string, now time.Time) {
	if s == nil || s.db == nil {
		return
	}
	nowStr := now.Format("2006-01-02 15:04:05")
	_, err := s.db.Exec(`
		INSERT INTO sync_logs (
			device_uuid, device_name, target_date, last_pull_at,
			records_count, status, retry_count, last_error, synced_at
		) VALUES (?, ?, ?, ?, 0, ?, 0, '', ?)
		ON CONFLICT(device_uuid, target_date) DO UPDATE SET
			device_name = excluded.device_name,
			last_pull_at = excluded.last_pull_at,
			status = CASE
				WHEN sync_logs.status = 'SUCCESS' THEN 'SUCCESS'
				ELSE excluded.status
			END,
			synced_at = CASE
				WHEN sync_logs.status = 'SUCCESS' THEN sync_logs.synced_at
				ELSE excluded.synced_at
			END
	`, deviceUUID, deviceName, targetDate, nowStr, SyncStatusEmpty, nowStr)
	if err != nil {
		log.Printf("[SQLite] Warning: failed to write EMPTY log for %s (%s): %v", deviceName, targetDate, err)
	}
}

// LogFailed mencatat bahwa penarikan dari mesin atau pengiriman ke API Astro untuk tanggal tersebut gagal,
// sehingga tanggal ini akan otomatis ditarik ulang dari mesin pada jadwal berikutnya.
func (s *Store) LogFailed(deviceUUID, deviceName, targetDate string, recordsCount int, pullErr error, now time.Time) {
	if s == nil || s.db == nil {
		return
	}
	nowStr := now.Format("2006-01-02 15:04:05")
	errMsg := ""
	if pullErr != nil {
		errMsg = pullErr.Error()
	}

	_, err := s.db.Exec(`
		INSERT INTO sync_logs (
			device_uuid, device_name, target_date, last_pull_at,
			records_count, status, retry_count, last_error, synced_at
		) VALUES (?, ?, ?, ?, ?, ?, 1, ?, '')
		ON CONFLICT(device_uuid, target_date) DO UPDATE SET
			device_name = excluded.device_name,
			last_pull_at = excluded.last_pull_at,
			records_count = excluded.records_count,
			status = excluded.status,
			retry_count = sync_logs.retry_count + 1,
			last_error = excluded.last_error
	`, deviceUUID, deviceName, targetDate, nowStr, recordsCount, SyncStatusFailed, errMsg)
	if err != nil {
		log.Printf("[SQLite] Warning: failed to write FAILED log for %s (%s): %v", deviceName, targetDate, err)
	}
}

// GetDatesToPull menentukan daftar tanggal (YYYY-MM-DD) yang harus ditarik dari mesin finger berdasarkan catatan sync_logs:
// 1. Seluruh tanggal yang berstatus FAILED pada mesin tersebut.
// 2. Tanggal-tanggal yang terlewat (misal mati lampu seharian atau cron malam 23:55 kemarin belum sempat jalan) dalam rentang lookbackDays.
// 3. Tanggal hari ini (today).
func (s *Store) GetDatesToPull(deviceUUID string, now time.Time, targetDate string, lookbackDays int) []string {
	if targetDate != "" {
		return []string{targetDate}
	}

	todayStr := now.Format("2006-01-02")
	dateSet := map[string]bool{
		todayStr: true,
	}

	if s == nil || s.db == nil {
		for i := lookbackDays; i >= 1; i-- {
			dateSet[now.AddDate(0, 0, -i).Format("2006-01-02")] = true
		}
		return sortedDates(dateSet)
	}

	// 1. Ambil semua tanggal yang berstatus FAILED untuk mesin ini
	rows, err := s.db.Query(
		`SELECT target_date FROM sync_logs WHERE device_uuid = ? AND status = ?`,
		deviceUUID, SyncStatusFailed,
	)
	if err == nil {
		for rows.Next() {
			var d string
			if err := rows.Scan(&d); err == nil && d != "" {
				dateSet[d] = true
			}
		}
		if err := rows.Err(); err != nil {
			log.Printf("[SQLite] Warning: rows iteration error on FAILED logs: %v", err)
		}
		_ = rows.Close()
	}

	// 2. Periksa tanggal dalam rentang lookbackDays (contoh H-1 s/d H-lookbackDays):
	// Jika tanggal tersebut belum ada di sync_logs (karena mati lampu) atau sync terakhirnya dilakukan sebelum pukul 23:55 pada hari itu,
	// maka masukkan ke daftar tanggal yang harus ditarik kembali dari mesin.
	for i := lookbackDays; i >= 1; i-- {
		pastDate := now.AddDate(0, 0, -i).Format("2006-01-02")
		var status, syncedAt string
		err := s.db.QueryRow(
			`SELECT status, synced_at FROM sync_logs WHERE device_uuid = ? AND target_date = ?`,
			deviceUUID, pastDate,
		).Scan(&status, &syncedAt)

		if err == sql.ErrNoRows {
			// Belum pernah tercatat sama sekali (misal server mati lampu seharian)
			dateSet[pastDate] = true
			continue
		}
		if err != nil {
			dateSet[pastDate] = true
			continue
		}

		// Jika statusnya belum SUCCESS/EMPTY, atau kemarin baru di-sync pagi/sore (belum di-sync setelah 23:55 malam)
		endOfDayThreshold := pastDate + " 23:55:00"
		if (status != SyncStatusSuccess && status != SyncStatusEmpty) || syncedAt < endOfDayThreshold {
			dateSet[pastDate] = true
		}
	}

	return sortedDates(dateSet)
}

// PruneLogsBefore menghapus catatan sync_logs yang sudah SUCCESS/EMPTY dan lebih lama dari tanggal batas (contoh 90 hari).
func (s *Store) PruneLogsBefore(beforeDate string) {
	if s == nil || s.db == nil || beforeDate == "" {
		return
	}
	_, _ = s.db.Exec(
		`DELETE FROM sync_logs WHERE status IN (?, ?) AND target_date < ?`,
		SyncStatusSuccess, SyncStatusEmpty, beforeDate,
	)
}

// SaveBranchConfigCache menyimpan (dan selalu menimpa baris tunggal id=1) cache konfigurasi branch & daftar mesin di SQLite
// agar data cache tidak pernah menumpuk di database lokal.
func (s *Store) SaveBranchConfigCache(info *BranchConfigResponse, now time.Time) error {
	if s == nil || s.db == nil || info == nil {
		return nil
	}

	devicesJSON, err := json.Marshal(info.Devices)
	if err != nil {
		return fmt.Errorf("gagal encode devices_json: %w", err)
	}

	_, err = s.db.Exec(`
		INSERT OR REPLACE INTO branch_config_cache (
			id, branch_uuid, company_uuid, branch_name, timezone, devices_json, updated_at
		) VALUES (1, ?, ?, ?, ?, ?, ?)
	`, info.BranchUUID, info.CompanyUUID, info.BranchName, info.TimeZone, string(devicesJSON), now.Format("2006-01-02 15:04:05"))
	if err != nil {
		return fmt.Errorf("gagal menyimpan cache konfigurasi branch di SQLite: %w", err)
	}

	return nil
}

// LoadBranchConfigCache membaca cache konfigurasi branch & daftar mesin terakhir yang tersimpan di SQLite (baris tunggal id=1).
func (s *Store) LoadBranchConfigCache(branchUUID string) (*BranchConfigResponse, error) {
	if s == nil || s.db == nil {
		return nil, sql.ErrNoRows
	}

	var info BranchConfigResponse
	var devicesJSON string
	err := s.db.QueryRow(`
		SELECT branch_uuid, company_uuid, branch_name, timezone, devices_json
		FROM branch_config_cache
		WHERE id = 1 AND branch_uuid = ?
	`, branchUUID).Scan(&info.BranchUUID, &info.CompanyUUID, &info.BranchName, &info.TimeZone, &devicesJSON)
	if err != nil {
		return nil, err
	}

	var devices []config.DeviceConfig
	if err := json.Unmarshal([]byte(devicesJSON), &devices); err != nil {
		return nil, fmt.Errorf("gagal decode devices_json dari cache SQLite: %w", err)
	}
	info.Devices = devices

	return &info, nil
}

func sortedDates(dateSet map[string]bool) []string {
	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	return dates
}
