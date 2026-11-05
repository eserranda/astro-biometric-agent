package astrobio

import (
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"time"
)

// GetAttendances retrieves all attendance logs stored on the biometric terminal.
func (d *Device) GetAttendances() ([]*AttendanceLog, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if err := d.getUsersBuffer(); err != nil {
		return nil, err
	}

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

	// Unpack 40-byte attendance record:
	// [0:2]   H   -> UID (uint16)
	// [2:26]  24s -> UserID string (null-padded)
	// [26]    B   -> VerifyType (byte)
	// [27:31] 4s  -> Encoded Timestamp (4 bytes)
	// [31]    B   -> State (0=CheckIn, 1=CheckOut, etc.)
	// [32:40] 8s  -> WorkCode / Reserved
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

// GetAttendancesByDate retrieves attendance logs filtered by a specific date string ("YYYY-MM-DD").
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

// GetAttendancesSince retrieves attendance logs recorded at or after the specified time.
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

// ClearAttendances deletes all attendance logs stored on the biometric terminal.
// Note: Use with caution as deleted attendance logs cannot be recovered from the terminal.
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

