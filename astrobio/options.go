package astrobio

import "time"

const (
	DefaultPort              = 4370
	DefaultDialTimeout       = 5 * time.Second
	DefaultReadSocketTimeout = 5 * time.Second
	DefaultKeepAlivePeriod   = 60 * time.Second
)

// Option configures a Device instance.
type Option func(*Device)

// WithPin sets the communication password/PIN for the biometric device.
func WithPin(pin int) Option {
	return func(d *Device) {
		d.pin = pin
	}
}

// WithTimezone sets the timezone location used to decode/encode timestamps from the device.
func WithTimezone(tz string) Option {
	return func(d *Device) {
		d.loc = LoadLocation(tz)
	}
}

// WithLocation sets a pre-loaded *time.Location on the device.
func WithLocation(loc *time.Location) Option {
	return func(d *Device) {
		if loc != nil {
			d.loc = loc
		}
	}
}

// WithDialTimeout sets the TCP connection dial timeout.
func WithDialTimeout(timeout time.Duration) Option {
	return func(d *Device) {
		if timeout > 0 {
			d.dialTimeout = timeout
		}
	}
}

// WithReadTimeout sets the socket read deadline timeout per command.
func WithReadTimeout(timeout time.Duration) Option {
	return func(d *Device) {
		if timeout > 0 {
			d.readTimeout = timeout
		}
	}
}

// WithKeepAlive sets the TCP keep-alive period.
func WithKeepAlive(period time.Duration) Option {
	return func(d *Device) {
		if period > 0 {
			d.keepAlivePeriod = period
		}
	}
}

// LoadLocation safely parses an IANA timezone name, falling back to time.Local on error.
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

