package astrobio

import (
	"encoding/binary"
	"errors"
	"strings"
)

// GetUsers melakukan pembacaan awal buffer user yang dibutuhkan oleh beberapa versi firmware mesin sebelum membaca log presensi.
func (d *Device) GetUsers() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.getUsersBuffer()
}

func (d *Device) getUsersBuffer() error {
	if _, err := d.readSize(); err != nil {
		return err
	}
	_, size, err := d.readWithBuffer(CMD_USERTEMP_RRQ, FCT_USER, 0)
	if err != nil {
		return err
	}
	if size < 4 {
		return nil
	}
	return nil
}

// GetBiometricUsers mengambil daftar lengkap user/karyawan yang terdaftar di dalam mesin biometrik.
func (d *Device) GetBiometricUsers() ([]*User, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	records, err := d.readSize()
	if err != nil {
		return nil, err
	}
	if records == 0 {
		return []*User{}, nil
	}

	userdata, size, err := d.readWithBuffer(CMD_USERTEMP_RRQ, FCT_USER, 0)
	if err != nil {
		return nil, err
	}

	if size <= 4 || len(userdata) <= 4 {
		return nil, errors.New("user data payload too short")
	}

	totalSize := int(binary.LittleEndian.Uint32(userdata[:4]))
	if totalSize/records == 8 || totalSize/records == 16 {
		return nil, errors.New("unsupported legacy user record format")
	}

	userdata = userdata[4:]
	users := make([]*User, 0, records)

	// Membongkar (unpack) setiap record data user berukuran 72 byte:
	// [0:2]   H   -> UID internal (uint16)
	// [2]     B   -> Privilege / Hak akses (byte)
	// [3:11]  8s  -> Password
	// [11:35] 24s -> Nama user
	// [35:39] I   -> Nomor Kartu RFID (uint32)
	// [39:46] 7s  -> Pengaturan Grup / Zona Waktu
	// [46:70] 24s -> String UserID / Finger ID
	for len(userdata) >= 72 {
		record := userdata[:72]
		userdata = userdata[72:]

		uid := binary.LittleEndian.Uint16(record[0:2])
		privilege := int(record[2])
		name := cleanNullString(record[11:35])
		card := binary.LittleEndian.Uint32(record[35:39])
		userID := cleanNullString(record[46:70])

		users = append(users, &User{
			UID:       uid,
			UserID:    userID,
			Name:      name,
			Privilege: privilege,
			Card:      card,
		})
	}

	return users, nil
}

// DeleteUser menghapus data user (beserta template biometrik miliknya) dari mesin berdasarkan UID internal.
func (d *Device) DeleteUser(uid uint16) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	payload := make([]byte, 2)
	binary.LittleEndian.PutUint16(payload, uid)

	res, err := d.sendCommand(CMD_DELETE_USER, payload, 8)
	if err != nil {
		return err
	}
	if !res.Status {
		return errors.New("failed to delete user from device")
	}

	_, _ = d.sendCommand(CMD_REFRESHDATA, nil, 8)
	return nil
}

// DeleteUserTemplate menghapus template sidik jari tertentu (fingerIdx 0..9) milik user berdasarkan UID internal.
func (d *Device) DeleteUserTemplate(uid uint16, fingerIdx byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	payload := make([]byte, 3)
	binary.LittleEndian.PutUint16(payload[0:2], uid)
	payload[2] = fingerIdx

	res, err := d.sendCommand(CMD_DELETE_USERTEMP, payload, 8)
	if err != nil {
		return err
	}
	if !res.Status {
		return errors.New("failed to delete fingerprint template from device")
	}

	_, _ = d.sendCommand(CMD_REFRESHDATA, nil, 8)
	return nil
}

func cleanNullString(b []byte) string {
	s := string(b)
	if idx := strings.IndexByte(s, 0); idx != -1 {
		s = s[:idx]
	}
	return strings.TrimSpace(s)
}
