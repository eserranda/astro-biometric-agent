package astrobio

import (
	"fmt"
	"time"
)

// Konstanta State (kondisi/status) presensi dari mesin biometrik
const (
	StateCheckIn  = 0
	StateCheckOut = 1
	StateBreakOut = 2
	StateBreakIn  = 3
	StateOTIn     = 4
	StateOTOut    = 5
)

// Konstanta metode verifikasi biometrik (VerifyType)
const (
	VerifyPassword = 0
	VerifyFinger   = 1
	VerifyCard     = 2
	VerifyFace     = 15
)

// Response merepresentasikan paket balasan tingkat rendah (low-level) dari mesin biometrik.
type Response struct {
	Status    bool
	Code      int
	TCPLength int
	CommandID int
	Data      []byte
	ReplyID   int
}

func (r Response) String() string {
	return fmt.Sprintf("Status %v Code %d", r.Status, r.Code)
}

// User merepresentasikan data pengguna/karyawan yang terdaftar di dalam mesin biometrik.
type User struct {
	UID       uint16 // Slot/indeks internal di dalam mesin (digunakan untuk DeleteUser / DeleteUserTemplate)
	UserID    string // Nomor ID / Finger ID karyawan pada mesin
	Name      string // Nama tampilan karyawan pada mesin
	Privilege int    // Hak akses di mesin (USER_DEFAULT, USER_ADMIN, dll.)
	Card      uint32 // Nomor kartu RFID jika didaftarkan
}

// AttendanceLog merepresentasikan satu catatan transaksi presensi yang dibaca dari mesin biometrik.
type AttendanceLog struct {
	UID        uint16    // Indeks internal catatan di mesin
	UserID     int64     // Finger ID / Biometric ID karyawan
	AttendedAt time.Time // Waktu tap presensi sesuai zona waktu yang dikonfigurasi
	State      int       // 0=CheckIn, 1=CheckOut, 2=BreakOut, 3=BreakIn, 4=OTIn, 5=OTOut
	VerifyType int       // Metode verifikasi (Sidik Jari, Wajah, Kartu, Password)
}

// Condition mengembalikan kode kondisi presensi sesuai standar Astro API ("C/In", "C/Out", atau "Unknown").
func (a *AttendanceLog) Condition() string {
	switch a.State {
	case StateCheckIn:
		return "C/In"
	case StateCheckOut:
		return "C/Out"
	default:
		return "Unknown"
	}
}

// StateString mengembalikan teks keterangan untuk nilai State presensi.
func (a *AttendanceLog) StateString() string {
	switch a.State {
	case StateCheckIn:
		return "CHECK_IN"
	case StateCheckOut:
		return "CHECK_OUT"
	case StateBreakOut:
		return "BREAK_OUT"
	case StateBreakIn:
		return "BREAK_IN"
	case StateOTIn:
		return "OT_IN"
	case StateOTOut:
		return "OT_OUT"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", a.State)
	}
}

// VerifyTypeString mengembalikan teks keterangan untuk metode verifikasi biometrik yang digunakan.
func (a *AttendanceLog) VerifyTypeString() string {
	switch a.VerifyType {
	case VerifyPassword:
		return "PASSWORD"
	case VerifyFinger:
		return "FINGERPRINT"
	case VerifyCard:
		return "CARD"
	case VerifyFace:
		return "FACE"
	default:
		return fmt.Sprintf("OTHER(%d)", a.VerifyType)
	}
}
