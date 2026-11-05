package astrobio

import (
	"encoding/binary"
	"errors"
	"strings"
	"time"
)

// EnableDevice mengaktifkan kembali tombol keypad, sensor biometrik, dan layar mesin setelah proses sinkronisasi selesai.
func (d *Device) EnableDevice() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	res, err := d.sendCommand(CMD_ENABLEDEVICE, nil, 8)
	if err != nil {
		return err
	}
	if !res.Status {
		return errors.New("failed to enable device")
	}

	d.disabled = false
	return nil
}

// DisableDevice mengunci sementara layar/sensor mesin ("Working...") selama proses pembacaan atau penulisan data berlangsung.
func (d *Device) DisableDevice() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	res, err := d.sendCommand(CMD_DISABLEDEVICE, nil, 8)
	if err != nil {
		return err
	}
	if !res.Status {
		return errors.New("failed to disable device")
	}

	d.disabled = true
	return nil
}

// GetSerialNumber mengambil nomor seri perangkat keras (Serial Number) dari mesin biometrik.
func (d *Device) GetSerialNumber() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	commandString := []byte("~SerialNumber\x00")
	res, err := d.sendCommand(CMD_OPTIONS_RRQ, commandString, 1024)
	if err != nil {
		return "", err
	}

	raw := string(res.Data)
	raw = strings.TrimPrefix(raw, "SerialNumber=")
	if idx := strings.IndexByte(raw, 0); idx != -1 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw), nil
}

// GetFirmwareVersion mengambil informasi versi firmware dari mesin biometrik.
func (d *Device) GetFirmwareVersion() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	res, err := d.sendCommand(CMD_GET_VERSION, nil, 1024)
	if err != nil {
		return "", err
	}
	if !res.Status {
		return "", errors.New("failed to read firmware version")
	}

	return cleanNullString(res.Data), nil
}

// GetTime membaca waktu jam internal yang sedang berjalan di dalam mesin biometrik.
func (d *Device) GetTime() (time.Time, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	res, err := d.sendCommand(CMD_GET_TIME, nil, 1032)
	if err != nil {
		return time.Now(), err
	}
	if !res.Status || len(res.Data) < 4 {
		return time.Now(), errors.New("cannot get device time")
	}

	return d.decodeTime(res.Data[:4])
}

// SetTime menyinkronkan waktu jam internal mesin biometrik dengan waktu yang diberikan.
func (d *Device) SetTime(t time.Time) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	payload := d.encodeTime(t)
	res, err := d.sendCommand(CMD_SET_TIME, payload, 8)
	if err != nil {
		return err
	}
	if !res.Status {
		return errors.New("failed to set device time")
	}

	return nil
}

// Restart melakukan mulai ulang (reboot) pada mesin biometrik.
func (d *Device) Restart() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	res, err := d.sendCommand(CMD_RESTART, nil, 8)
	if err != nil {
		return err
	}
	if !res.Status {
		return errors.New("failed to restart device")
	}
	return nil
}

// TestVoice memutar suara uji coba pada mesin biometrik berdasarkan indeks suara (contoh: 0 = "Terima kasih").
func (d *Device) TestVoice(index int) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	payload := make([]byte, 2)
	binary.LittleEndian.PutUint16(payload, uint16(index))

	res, err := d.sendCommand(CMD_TESTVOICE, payload, 8)
	if err != nil {
		return err
	}
	if !res.Status {
		return errors.New("failed to play test voice")
	}
	return nil
}
