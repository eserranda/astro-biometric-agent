package agent

import (
	"astro-biometric-agent/astrobio"
	"astro-biometric-agent/config"
	"context"
	"fmt"
	"log"
	"time"
)

// Puller orchestrates pulling attendance logs from local biometric terminals and forwarding them to the central Astro API.
type Puller struct {
	cfg       *config.Config
	apiClient *APIClient
}

// NewPuller creates a new Puller instance.
func NewPuller(cfg *config.Config) *Puller {
	return &Puller{
		cfg:       cfg,
		apiClient: NewAPIClient(cfg.AstroAPIURL, cfg.InternalAPIKey, 30*time.Second),
	}
}

// PullAttendancesFromDevices connects to each active biometric device in the branch config,
// extracts & deduplicates attendance records for the target date (or today if targetDate is empty),
// and sends them to the central Astro API only when records are ready.
func (p *Puller) PullAttendancesFromDevices(ctx context.Context, targetDate string) error {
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

	device := astrobio.NewDevice(
		fd.IPAddress,
		fd.Port,
		astrobio.WithPin(fd.Pin),
		astrobio.WithLocation(loc),
	)

	if err := device.Connect(); err != nil {
		log.Printf("[Puller] Error: cannot connect to device %s at %s:%d - %v", fd.Name, fd.IPAddress, fd.Port, err)
		return
	}
	// Disconnect immediately when done with this single device (fixes defer-in-loop issue)
	defer func() {
		if err := device.Disconnect(); err != nil {
			log.Printf("[Puller] Warning: disconnect error on device %s: %v", fd.Name, err)
		}
	}()

	log.Printf("[Puller] Connected to device %s at %s:%d (timezone: %s)", fd.Name, fd.IPAddress, fd.Port, timeZone)

	atts, err := device.GetAttendances()
	if err != nil {
		log.Printf("[Puller] Error reading attendances from %s: %v", fd.Name, err)
		return
	}

	filterDate := targetDate
	if filterDate == "" {
		filterDate = time.Now().In(loc).Format("2006-01-02")
	}

	var attendanceRecords []AttendanceRecord
	// Key: FingerID | Date | Status (C/In or C/Out)
	seen := make(map[string]int)

	for _, att := range atts {
		attDateStr := att.AttendedAt.Format("2006-01-02")
		if attDateStr != filterDate {
			continue
		}

		status := att.Condition()
		if status == "Unknown" {
			continue
		}

		dateTimeStr := att.AttendedAt.Format("2006-01-02 15:04:05")
		dateMillisLocal := dateStrToMillisLocal(dateTimeStr, loc)

		uniqueKey := fmt.Sprintf("%d|%s|%s", att.UserID, attDateStr, status)

		record := AttendanceRecord{
			FingerID:   fmt.Sprintf("%d", att.UserID),
			Date:       attDateStr,
			Time:       att.AttendedAt.Format("15:04"),
			Condition:  status,
			TimeMillis: dateMillisLocal,
			Source:     AttendanceSourceMachine,
		}

		// Overwrite previous record with the latest tap for the same (FingerID, Date, Condition)
		if idx, exists := seen[uniqueKey]; exists {
			attendanceRecords[idx] = record
		} else {
			seen[uniqueKey] = len(attendanceRecords)
			attendanceRecords = append(attendanceRecords, record)
		}
	}

	if len(attendanceRecords) == 0 {
		log.Printf("[Puller] Info: attendance record is empty for %s on date %s (skipping API call)", fd.Name, filterDate)
		return
	}

	log.Printf("[Puller] Prepared %d unique attendance records from %s for date %s, sending to central API...",
		len(attendanceRecords), fd.Name, filterDate)

	if err := p.apiClient.SendAttendances(ctx, p.cfg.CompanyUUID, p.cfg.BranchUUID, fd.UUID, attendanceRecords); err != nil {
		log.Printf("[Puller] Warning: gagal kirim ke API untuk device %s: %v", fd.Name, err)
		return
	}
}

// TestDevices tests TCP connectivity and prints diagnostic info for all configured devices without calling the central API.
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

