package agent

import (
	"astro-biometric-agent/astrobio"
	"astro-biometric-agent/config"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDeduplicateLogs_CheckInEarliest_CheckOutLatest(t *testing.T) {
	loc := astrobio.LoadLocation("Asia/Makassar")
	t0750 := time.Date(2026, 11, 8, 7, 50, 0, 0, loc)
	t0815 := time.Date(2026, 11, 8, 8, 15, 0, 0, loc)
	t1705 := time.Date(2026, 11, 8, 17, 5, 0, 0, loc)
	t1930 := time.Date(2026, 11, 8, 19, 30, 0, 0, loc)

	// Sengaja dibuat tidak berurutan untuk memastikan perbandingan TimeMillis akurat
	logs := []*astrobio.AttendanceLog{
		{UserID: 101, AttendedAt: t0815, State: astrobio.StateCheckIn},
		{UserID: 101, AttendedAt: t0750, State: astrobio.StateCheckIn},
		{UserID: 101, AttendedAt: t1930, State: astrobio.StateCheckOut},
		{UserID: 101, AttendedAt: t1705, State: astrobio.StateCheckOut},
		{UserID: 101, AttendedAt: t1705, State: astrobio.StateBreakOut}, // Unknown -> harus dilewati
	}

	records := deduplicateLogs(logs, "2026-11-08", loc)
	if len(records) != 2 {
		t.Fatalf("expected 2 deduplicated records, got %d", len(records))
	}

	var checkIn, checkOut AttendanceRecord
	for _, r := range records {
		switch r.Condition {
		case "C/In":
			checkIn = r
		case "C/Out":
			checkOut = r
		}
	}

	if checkIn.Time != "07:50" {
		t.Errorf("expected C/In to keep earliest tap 07:50, got %s", checkIn.Time)
	}
	if checkOut.Time != "19:30" {
		t.Errorf("expected C/Out to keep latest tap 19:30, got %s", checkOut.Time)
	}
}

func TestSyncLogStore_GetDatesToPull(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "test_sync_logs.db")
	store, err := NewStore(dbFile)
	if err != nil {
		t.Fatalf("failed to create sqlite store: %v", err)
	}
	defer store.Close()

	loc := astrobio.LoadLocation("Asia/Makassar")
	now := time.Date(2026, 11, 8, 9, 0, 0, 0, loc)

	// 1. Kondisi awal (belum ada log sama sekali / habis mati lampu kemarin):
	// Harus menarik H-1 (2026-11-07) dan Hari Ini (2026-11-08)
	dates := store.GetDatesToPull("dev-1", now, "", 1)
	expected := []string{"2026-11-07", "2026-11-08"}
	if !reflect.DeepEqual(dates, expected) {
		t.Fatalf("expected %v, got %v", expected, dates)
	}

	// 2. Jika tanggal 2026-11-05 pernah gagal (status FAILED), maka 2026-11-05 otomatis ikut ditarik ulang dari mesin!
	store.LogFailed("dev-1", "Mesin 1", "2026-11-05", 12, errors.New("connection timeout"), now)
	dates = store.GetDatesToPull("dev-1", now, "", 1)
	expected = []string{"2026-11-05", "2026-11-07", "2026-11-08"}
	if !reflect.DeepEqual(dates, expected) {
		t.Fatalf("expected failed date 2026-11-05 to be included: want %v, got %v", expected, dates)
	}

	// 3. Setelah 2026-11-05 dan 2026-11-07 berhasil dikirim (di atas jam 23:55 kemarin),
	// maka jadwal berikutnya cukup menarik Hari Ini (2026-11-08) saja!
	store.LogSuccess("dev-1", "Mesin 1", "2026-11-05", 12, now)
	store.LogSuccess("dev-1", "Mesin 1", "2026-11-07", 25, now)

	dates = store.GetDatesToPull("dev-1", now, "", 1)
	expected = []string{"2026-11-08"}
	if !reflect.DeepEqual(dates, expected) {
		t.Fatalf("expected only today [2026-11-08] after past dates succeeded, got %v", dates)
	}
}

func TestBranchConfigCache_AlwaysSingleRowReplaced(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "test_branch_cache.db")
	store, err := NewStore(dbFile)
	if err != nil {
		t.Fatalf("failed to create sqlite store: %v", err)
	}
	defer store.Close()

	now := time.Now()

	// Simpan versi pertama
	first := &BranchConfigResponse{
		CompanyUUID: "comp-1",
		BranchUUID:  "branch-1",
		BranchName:  "Cabang Lama",
		TimeZone:    "Asia/Makassar",
		Devices: []config.DeviceConfig{
			{UUID: "dev-1", Name: "Mesin 1", IPAddress: "192.168.1.201", Port: 4370, Active: true},
		},
	}
	if err := store.SaveBranchConfigCache(first, now); err != nil {
		t.Fatalf("failed to save first cache: %v", err)
	}

	// Simpan versi kedua (harus menimpa baris id=1, tidak menambah baris baru)
	second := &BranchConfigResponse{
		CompanyUUID: "comp-1",
		BranchUUID:  "branch-1",
		BranchName:  "Cabang Baru",
		TimeZone:    "Asia/Jakarta",
		Devices: []config.DeviceConfig{
			{UUID: "dev-1", Name: "Mesin 1 Updated", IPAddress: "192.168.1.202", Port: 4370, Active: true},
			{UUID: "dev-2", Name: "Mesin 2 Baru", IPAddress: "192.168.1.203", Port: 4370, Active: true},
		},
	}
	if err := store.SaveBranchConfigCache(second, now.Add(time.Hour)); err != nil {
		t.Fatalf("failed to save second cache: %v", err)
	}

	// Pastikan jumlah baris di tabel branch_config_cache selalu tepat 1 (tidak menumpuk)
	var rowCount int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM branch_config_cache`).Scan(&rowCount); err != nil {
		t.Fatalf("failed to count cache rows: %v", err)
	}
	if rowCount != 1 {
		t.Fatalf("expected exactly 1 row in branch_config_cache, got %d", rowCount)
	}

	// Pastikan data yang dibaca adalah versi terbaru
	loaded, err := store.LoadBranchConfigCache("branch-1")
	if err != nil {
		t.Fatalf("failed to load branch cache: %v", err)
	}
	if loaded.BranchName != "Cabang Baru" || loaded.TimeZone != "Asia/Jakarta" || len(loaded.Devices) != 2 {
		t.Fatalf("unexpected loaded cache data: %+v", loaded)
	}
}
