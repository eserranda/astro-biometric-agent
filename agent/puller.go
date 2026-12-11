package agent

import (
	"astro-biometric-agent/astrobio"
	"astro-biometric-agent/config"
	"context"
	"fmt"
	"log"
	"time"
)

// Puller mengatur proses penarikan log presensi dari mesin biometrik lokal
// dan meneruskannya ke API pusat Astro.
type Puller struct {
	cfg       *config.Config
	apiClient *APIClient
	store     *Store
}

// NewPuller membuat instance Puller baru beserta koneksi penyimpanan SQLite lokal.
func NewPuller(cfg *config.Config) (*Puller, error) {
	store, err := NewStore(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	return &Puller{
		cfg:       cfg,
		apiClient: NewAPIClient(cfg.AstroAPIURL, cfg.InternalAPIKey, 30*time.Second),
		store:     store,
	}, nil
}

// Close menutup koneksi database SQLite lokal pada Puller.
func (p *Puller) Close() error {
	if p.store != nil {
		return p.store.Close()
	}
	return nil
}

// SyncBranchConfig mengambil data branch (company_uuid, branch_name, timezone) dan daftar mesin biometrik terbaru
// dari API pusat lalu menimpa cache tunggal (id=1) di SQLite.
// Jika server utama sedang tidak bisa dijangkau, otomatis fallback ke cache terakhir di SQLite (atau config lokal jika ada).
func (p *Puller) SyncBranchConfig(ctx context.Context) error {
	remoteCfg, err := p.apiClient.FetchBranchDevices(ctx, p.cfg.BranchUUID)
	if err == nil && remoteCfg != nil {
		p.applyBranchConfig(remoteCfg)
		if saveErr := p.store.SaveBranchConfigCache(remoteCfg, time.Now()); saveErr != nil {
			log.Printf("[Sync] Warning: gagal menyimpan cache konfigurasi branch ke SQLite: %v", saveErr)
		}
		log.Printf("[Sync] Konfigurasi branch diperbarui dari API pusat | Branch=%s | TimeZone=%s | Devices=%d",
			p.cfg.BranchName, p.cfg.TimeZone, len(p.cfg.Devices))
		return nil
	}

	log.Printf("[Sync] Warning: gagal fetch konfigurasi branch dari API pusat (%v), mencoba fallback ke cache SQLite lokal...", err)
	cachedCfg, cacheErr := p.store.LoadBranchConfigCache(p.cfg.BranchUUID)
	if cacheErr == nil && cachedCfg != nil {
		p.applyBranchConfig(cachedCfg)
		log.Printf("[Sync] Berhasil memuat konfigurasi branch dari cache SQLite lokal | Branch=%s | TimeZone=%s | Devices=%d",
			p.cfg.BranchName, p.cfg.TimeZone, len(p.cfg.Devices))
		return nil
	}

	// Fallback terakhir: jika di config.json lokal sudah diisi manual company_uuid & devices
	if p.cfg.CompanyUUID != "" && len(p.cfg.Devices) > 0 {
		log.Printf("[Sync] Menggunakan konfigurasi manual dari config.json lokal (Devices=%d)", len(p.cfg.Devices))
		return nil
	}

	return fmt.Errorf("gagal fetch konfigurasi branch dari API (%v) dan cache SQLite tidak tersedia (%v)", err, cacheErr)
}

func (p *Puller) applyBranchConfig(info *BranchConfigResponse) {
	if info.CompanyUUID != "" {
		p.cfg.CompanyUUID = info.CompanyUUID
	}
	if info.BranchName != "" {
		p.cfg.BranchName = info.BranchName
	}
	if info.TimeZone != "" {
		p.cfg.TimeZone = info.TimeZone
	}

	devices := make([]config.DeviceConfig, 0, len(info.Devices))
	for _, dev := range info.Devices {
		if dev.Port <= 0 {
			dev.Port = 4370
		}
		if dev.TimeZone == "" {
			dev.TimeZone = p.cfg.TimeZone
		}
		devices = append(devices, dev)
	}
	p.cfg.Devices = devices
}

// PullAttendancesFromDevices menyegarkan konfigurasi branch & daftar mesin dari API pusat (dengan fallback cache SQLite),
// memeriksa log tanggal mana saja yang gagal/belum terkirim di SQLite, menarik datanya dari mesin,
// lalu mengirimkannya ke API pusat.
func (p *Puller) PullAttendancesFromDevices(ctx context.Context, targetDate string) error {
	if err := p.SyncBranchConfig(ctx); err != nil {
		log.Printf("[Puller] Error: tidak dapat melanjutkan penarikan karena konfigurasi branch tidak tersedia: %v", err)
		return err
	}

	branchLoc := astrobio.LoadLocation(p.cfg.TimeZone)
	pruneBeforeDate := time.Now().In(branchLoc).AddDate(0, 0, -90).Format("2006-01-02")
	p.store.PruneLogsBefore(pruneBeforeDate)

	activeCount := 0
	for _, dev := range p.cfg.Devices {
		if !dev.Active {
			log.Printf("[Puller] Skipping inactive device: %s (%s:%d)", dev.Name, dev.IPAddress, dev.Port)
			continue
		}
		activeCount++

		if err := ctx.Err(); err != nil {
			return err
		}

		p.pullSingleDevice(ctx, dev, targetDate)
	}

	if activeCount == 0 {
		log.Printf("[Puller] Warning: no active biometric devices configured")
	}

	return nil
}

func (p *Puller) pullSingleDevice(ctx context.Context, fd config.DeviceConfig, targetDate string) {
	timeZone := fd.TimeZone
	if timeZone == "" {
		timeZone = p.cfg.TimeZone
	}
	loc := astrobio.LoadLocation(timeZone)
	nowLocal := time.Now().In(loc)

	datesToProcess := p.store.GetDatesToPull(fd.UUID, nowLocal, targetDate, p.cfg.LookbackDays)

	device := astrobio.NewDevice(
		fd.IPAddress,
		fd.Port,
		astrobio.WithPin(fd.Pin),
		astrobio.WithLocation(loc),
	)

	if err := device.Connect(); err != nil {
		log.Printf("[Puller] Error: cannot connect to device %s at %s:%d - %v", fd.Name, fd.IPAddress, fd.Port, err)
		for _, d := range datesToProcess {
			p.store.LogFailed(fd.UUID, fd.Name, d, 0, fmt.Errorf("connect failed: %w", err), nowLocal)
		}
		return
	}
	// Langsung putuskan koneksi TCP segera setelah selesai menarik data dari mesin ini (mencegah koneksi menggantung di dalam loop)
	defer func() {
		if err := device.Disconnect(); err != nil {
			log.Printf("[Puller] Warning: disconnect error on device %s: %v", fd.Name, err)
		}
	}()

	log.Printf("[Puller] Connected to device %s at %s:%d (timezone: %s)", fd.Name, fd.IPAddress, fd.Port, timeZone)

	if devTime, errTime := device.GetTime(); errTime == nil {
		drift := devTime.Sub(nowLocal)
		if drift < 0 {
			drift = -drift
		}
		if drift > 2*time.Minute {
			log.Printf("[Puller] Warning: device %s clock drift detected! DeviceTime=%s vs ServerTime=%s (diff=%v)",
				fd.Name, devTime.Format("2006-01-02 15:04:05"), nowLocal.Format("2006-01-02 15:04:05"), drift.Round(time.Second))
		}
	}

	atts, err := device.GetAttendances()
	if err != nil {
		log.Printf("[Puller] Error reading attendances from %s: %v", fd.Name, err)
		for _, d := range datesToProcess {
			p.store.LogFailed(fd.UUID, fd.Name, d, 0, fmt.Errorf("read attendances failed: %w", err), nowLocal)
		}
		return
	}

	for _, filterDate := range datesToProcess {
		attendanceRecords := deduplicateLogs(atts, filterDate, loc)
		if len(attendanceRecords) == 0 {
			log.Printf("[Puller] Info: attendance record is empty for %s on date %s (skipping API call)", fd.Name, filterDate)
			p.store.LogEmpty(fd.UUID, fd.Name, filterDate, nowLocal)
			continue
		}

		log.Printf("[Puller] Prepared %d unique attendance records from %s for date %s, sending to central API...",
			len(attendanceRecords), fd.Name, filterDate)

		if err := p.apiClient.SendAttendances(ctx, p.cfg.CompanyUUID, p.cfg.BranchUUID, fd.UUID, attendanceRecords); err != nil {
			log.Printf("[Puller] Warning: gagal kirim ke API untuk device %s (date %s): %v", fd.Name, filterDate, err)
			p.store.LogFailed(fd.UUID, fd.Name, filterDate, len(attendanceRecords), err, nowLocal)
			continue
		}

		p.store.LogSuccess(fd.UUID, fd.Name, filterDate, len(attendanceRecords), nowLocal)
	}
}

// deduplicateLogs menyaring log presensi untuk tanggal tertentu dan melakukan deduplikasi per FingerID + Date + Condition:
// - Untuk C/In (Check-In): menyimpan tap paling awal (TimeMillis terkecil)
// - Untuk C/Out (Check-Out): menyimpan tap paling akhir (TimeMillis terbesar)
func deduplicateLogs(atts []*astrobio.AttendanceLog, filterDate string, loc *time.Location) []AttendanceRecord {
	var attendanceRecords []AttendanceRecord
	seen := make(map[string]int)

	for _, att := range atts {
		attDateStr := att.AttendedAt.Format("2006-01-02")
		if attDateStr != filterDate {
			continue
		}

		condition := att.Condition()
		if condition == "Unknown" {
			continue
		}

		dateTimeStr := att.AttendedAt.Format("2006-01-02 15:04:05")
		dateMillisLocal := dateStrToMillisLocal(dateTimeStr, loc)

		uniqueKey := fmt.Sprintf("%d|%s|%s", att.UserID, attDateStr, condition)

		record := AttendanceRecord{
			FingerID:   fmt.Sprintf("%d", att.UserID),
			Date:       attDateStr,
			Time:       att.AttendedAt.Format("15:04"),
			Condition:  condition,
			TimeMillis: dateMillisLocal,
			Source:     AttendanceSourceMachine,
		}

		if idx, exists := seen[uniqueKey]; exists {
			existing := attendanceRecords[idx]
			if condition == "C/In" {
				if record.TimeMillis < existing.TimeMillis {
					attendanceRecords[idx] = record
				}
			} else {
				if record.TimeMillis >= existing.TimeMillis {
					attendanceRecords[idx] = record
				}
			}
		} else {
			seen[uniqueKey] = len(attendanceRecords)
			attendanceRecords = append(attendanceRecords, record)
		}
	}

	return attendanceRecords
}

// TestDevices menguji koneksi TCP dan menampilkan informasi diagnostik seluruh mesin biometrik tanpa memanggil API pusat.
func (p *Puller) TestDevices() {
	log.Printf("=== Testing Biometric Devices for Branch %s ===", p.cfg.BranchUUID)
	for _, fd := range p.cfg.Devices {
		timeZone := fd.TimeZone
		if timeZone == "" {
			timeZone = p.cfg.TimeZone
		}
		loc := astrobio.LoadLocation(timeZone)

		device := astrobio.NewDevice(
			fd.IPAddress,
			fd.Port,
			astrobio.WithPin(fd.Pin),
			astrobio.WithLocation(loc),
		)

		log.Printf("-> Connecting to %s (%s:%d, Active=%v)...", fd.Name, fd.IPAddress, fd.Port, fd.Active)
		if err := device.Connect(); err != nil {
			log.Printf("   [FAIL] Cannot connect: %v", err)
			continue
		}

		sn, errSN := device.GetSerialNumber()
		if errSN != nil {
			sn = fmt.Sprintf("err: %v", errSN)
		}

		devTime, errTime := device.GetTime()
		timeStr := "unknown"
		if errTime == nil {
			timeStr = devTime.Format("2006-01-02 15:04:05 MST")
		}

		atts, errAtt := device.GetAttendances()
		attCount := 0
		if errAtt == nil {
			attCount = len(atts)
		}

		_ = device.Disconnect()
		log.Printf("   [OK] Connected! SerialNumber=%s | DeviceTime=%s | TotalLogsInDevice=%d", sn, timeStr, attCount)
	}
}

func dateStrToMillisLocal(dateStr string, loc *time.Location) int64 {
	t, _ := time.ParseInLocation("2006-01-02 15:04:05", dateStr, loc)
	return t.UnixMilli()
}
