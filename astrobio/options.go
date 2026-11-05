package astrobio

import "time"

const (
	DefaultPort              = 4370
	DefaultDialTimeout       = 5 * time.Second
	DefaultReadSocketTimeout = 5 * time.Second
	DefaultKeepAlivePeriod   = 60 * time.Second
)

// Option adalah fungsi konfigurasi untuk mengatur parameter pada instance Device.
type Option func(*Device)

// WithPin mengatur PIN / CommKey komunikasi untuk otentikasi ke mesin biometrik.
func WithPin(pin int) Option {
	return func(d *Device) {
		d.pin = pin
	}
}

// WithTimezone mengatur zona waktu yang digunakan saat men-decode dan meng-encode waktu dari mesin.
func WithTimezone(tz string) Option {
	return func(d *Device) {
		d.loc = LoadLocation(tz)
	}
}

// WithLocation mengatur *time.Location yang sudah dimuat sebelumnya pada instance Device.
func WithLocation(loc *time.Location) Option {
	return func(d *Device) {
		if loc != nil {
			d.loc = loc
		}
	}
}

// WithDialTimeout mengatur batas waktu tunggu (timeout) saat membuka koneksi TCP ke mesin.
func WithDialTimeout(timeout time.Duration) Option {
	return func(d *Device) {
		if timeout > 0 {
			d.dialTimeout = timeout
		}
	}
}

// WithReadTimeout mengatur batas waktu tunggu pembacaan paket socket per perintah.
func WithReadTimeout(timeout time.Duration) Option {
	return func(d *Device) {
		if timeout > 0 {
			d.readTimeout = timeout
		}
	}
}

// WithKeepAlive mengatur interval paket TCP keep-alive.
func WithKeepAlive(period time.Duration) Option {
	return func(d *Device) {
		if period > 0 {
			d.keepAlivePeriod = period
		}
	}
}

// LoadLocation memuat lokasi zona waktu IANA dengan aman, dan kembali ke time.Local jika gagal.
func LoadLocation(timezone string) *time.Location {
	if timezone == "" {
		return time.Local
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return time.Local
	}
	return location
}
