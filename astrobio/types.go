package astrobio

import (
	"fmt"
	"time"
)

// Attendance State constants
const (
	StateCheckIn  = 0
	StateCheckOut = 1
	StateBreakOut = 2
	StateBreakIn  = 3
	StateOTIn     = 4
	StateOTOut    = 5
)

// Verification Type constants
const (
	VerifyPassword = 0
	VerifyFinger   = 1
	VerifyCard     = 2
	VerifyFace     = 15
)

// Response represents a low-level packet response from a biometric device.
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

// User represents a user enrolled on the biometric terminal.
type User struct {
	UID       uint16 // Internal device slot/index (used for DeleteUser / DeleteTemplate)
	UserID    string // Badge/Employee ID string on the device
	Name      string // Display name on the device
	Privilege int    // USER_DEFAULT, USER_ADMIN, etc.
	Card      uint32 // RFID card number if assigned
}

// AttendanceLog represents a single attendance event read from the biometric device.
type AttendanceLog struct {
	UID        uint16    // Internal record index
	UserID     int64     // Finger/Biometric ID of the employee
	AttendedAt time.Time // Timestamp in the device's configured timezone
	State      int       // 0=CheckIn, 1=CheckOut, 2=BreakOut, 3=BreakIn, 4=OTIn, 5=OTOut
	VerifyType int       // Verification method (Finger, Face, Card, Password)
}

// Condition returns the Astro API attendance condition ("C/In", "C/Out", or "Unknown").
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

// StateString returns a human-readable label for the attendance state.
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

// VerifyTypeString returns a human-readable label for the biometric verification method.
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

