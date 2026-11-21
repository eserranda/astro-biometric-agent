package astrobio

import (
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"time"
)

// GetAttendances mengambil seluruh data log presensi yang tersimpan di dalam mesin biometrik.
func (d *Device) GetAttendances() ([]*AttendanceLog, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	_, _ = d.sendCommand(CMD_DISABLEDEVICE, nil, 8)
	defer func() {
		_, _ = d.sendCommand(CMD_ENABLEDEVICE, nil, 8)
	}()

	records, err := d.readSize()
	if err != nil {
		return nil, err
	}

	if records == 0 {
		return []*AttendanceLog{}, nil
	}

	data, size, err := d.readWithBuffer(CMD_ATTLOG_RRQ, 0, 0)
	if err != nil {
		return nil, err
	}

	if size < 4 || len(data) < 4 {
		return []*AttendanceLog{}, nil
	}

	totalSize := int(binary.LittleEndian.Uint32(data[:4]))
	data = data[4:]

	recordSize := totalSize / records
	if recordSize == 8 || recordSize == 16 {
		return nil, errors.New("unsupported legacy 8/16-byte attendance record format")
	}

	attendances := make([]*AttendanceLog, 0, records)

	// Membongkar (unpack) setiap record presensi berukuran 40 byte:
	// [0:2]   H   -> UID internal (uint16)
	// [2:26]  24s -> String UserID / Finger ID (dipad dengan null byte)
	// [26]    B   -> VerifyType / Metode verifikasi (byte)
	// [27:31] 4s  -> Waktu tap presensi yang ter-encode (4 byte)
	// [31]    B   -> State presensi (0=CheckIn, 1=CheckOut, dst.)
	// [32:40] 8s  -> WorkCode / Cadangan
	for len(data) >= 40 {
		record := data[:40]
		data = data[40:]

		uid := binary.LittleEndian.Uint16(record[0:2])
		rawUserID := strings.TrimSpace(strings.ReplaceAll(string(record[2:26]), "\x00", ""))
		verifyType := int(record[26])

		timestamp, err := d.decodeTime(record[27:31])
		if err != nil {
			return nil, err
		}

		stateValue := int(record[31])

		userID, err := strconv.ParseInt(rawUserID, 10, 64)
		if err != nil {
			continue
		}

		attendances = append(attendances, &AttendanceLog{
			UID:        uid,
			UserID:     userID,
			AttendedAt: timestamp,
			State:      stateValue,
			VerifyType: verifyType,
		})
	}

	return attendances, nil
}

// GetAttendancesByDate mengambil daftar log presensi yang difilter khusus untuk tanggal tertentu ("YYYY-MM-DD").
func (d *Device) GetAttendancesByDate(dateStr string) ([]*AttendanceLog, error) {
	allLogs, err := d.GetAttendances()
	if err != nil {
		return nil, err
	}

	filtered := make([]*AttendanceLog, 0)
	for _, logEntry := range allLogs {
		if logEntry.AttendedAt.Format("2006-01-02") == dateStr {
			filtered = append(filtered, logEntry)
		}
	}

	return filtered, nil
}

// GetAttendancesSince mengambil daftar log presensi yang tercatat mulai dari waktu yang ditentukan hingga terbaru.
func (d *Device) GetAttendancesSince(since time.Time) ([]*AttendanceLog, error) {
	allLogs, err := d.GetAttendances()
	if err != nil {
		return nil, err
	}

	filtered := make([]*AttendanceLog, 0)
	for _, logEntry := range allLogs {
		if !logEntry.AttendedAt.Before(since) {
			filtered = append(filtered, logEntry)
		}
	}

	return filtered, nil
}

// ClearAttendances menghapus seluruh catatan log presensi yang tersimpan di dalam memori mesin biometrik.
// Perhatian: Gunakan dengan hati-hati karena data presensi yang sudah dihapus dari mesin tidak dapat dikembalikan.
func (d *Device) ClearAttendances() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	res, err := d.sendCommand(CMD_CLEAR_ATTLOG, nil, 8)
	if err != nil {
		return err
	}
	if !res.Status {
		return errors.New("failed to clear attendance logs on device")
	}

	_, _ = d.sendCommand(CMD_REFRESHDATA, nil, 8)
	return nil
}
