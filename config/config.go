package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// DefaultSchedules mendefinisikan jadwal cron default 4 kali sehari:
// - Pukul 09:00 pagi (Sinkronisasi Check-In pagi, 30 menit sebelum Laporan Presensi Harian)
// - Pukul 14:00 siang (Sinkronisasi Check-In shift siang / istirahat)
// - Pukul 18:00 sore (Sinkronisasi Check-Out jam kerja reguler sore)
// - Pukul 23:55 malam (Sinkronisasi Check-Out malam sebelum pergantian hari)
var DefaultSchedules = []string{
	"0 9 * * *",
	"0 14 * * *",
	"0 18 * * *",
	"55 23 * * *",
}

// DeviceConfig menyimpan konfigurasi untuk satu mesin biometrik di cabang.
type DeviceConfig struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	IPAddress string `json:"ip_address"`
	Port      int    `json:"port"`
	Pin       int    `json:"pin"`
	Active    bool   `json:"active"`
	TimeZone  string `json:"timezone,omitempty"` // Opsional per mesin; jika kosong akan mengikuti TimeZone cabang
}

// UnmarshalJSON memastikan field Active bernilai default true jika tidak ditulis secara eksplisit di JSON.
func (d *DeviceConfig) UnmarshalJSON(data []byte) error {
	type Alias DeviceConfig
	aux := Alias{
		Active: true,
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*d = DeviceConfig(aux)
	return nil
}

// Config menyimpan keseluruhan konfigurasi untuk aplikasi agen biometrik cabang.
type Config struct {
	AstroAPIURL    string         `json:"astro_api_url"`
	InternalAPIKey string         `json:"internal_api_key"`
	CompanyUUID    string         `json:"company_uuid"`
	BranchUUID     string         `json:"branch_uuid"`
	BranchName     string         `json:"branch_name,omitempty"`
	TimeZone       string         `json:"timezone"`
	LookbackDays   int            `json:"lookback_days,omitempty"`
	DBPath         string         `json:"db_path,omitempty"`
	Schedules      []string       `json:"schedules"`
	Devices        []DeviceConfig `json:"devices"`
}

// Load membaca dan memvalidasi file konfigurasi JSON dari path yang diberikan.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %q: %w", path, err)
	}

	cfg := Config{
		LookbackDays: 1,
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse JSON config %q: %w", path, err)
	}

	cfg.AstroAPIURL = strings.TrimRight(strings.TrimSpace(cfg.AstroAPIURL), "/")
	cfg.InternalAPIKey = strings.TrimSpace(cfg.InternalAPIKey)
	cfg.CompanyUUID = strings.TrimSpace(cfg.CompanyUUID)
	cfg.BranchUUID = strings.TrimSpace(cfg.BranchUUID)
	cfg.BranchName = strings.TrimSpace(cfg.BranchName)
	cfg.TimeZone = strings.TrimSpace(cfg.TimeZone)
	cfg.DBPath = strings.TrimSpace(cfg.DBPath)

	if cfg.TimeZone == "" {
		cfg.TimeZone = "Asia/Makassar"
	}

	if cfg.LookbackDays < 0 {
		cfg.LookbackDays = 0
	}

	if cfg.DBPath == "" {
		cfg.DBPath = "astro_agent.db"
	}

	if len(cfg.Schedules) == 0 {
		cfg.Schedules = DefaultSchedules
	}

	for i := range cfg.Devices {
		cfg.Devices[i].UUID = strings.TrimSpace(cfg.Devices[i].UUID)
		cfg.Devices[i].Name = strings.TrimSpace(cfg.Devices[i].Name)
		cfg.Devices[i].IPAddress = strings.TrimSpace(cfg.Devices[i].IPAddress)
		cfg.Devices[i].TimeZone = strings.TrimSpace(cfg.Devices[i].TimeZone)

		if cfg.Devices[i].Port <= 0 {
			cfg.Devices[i].Port = 4370
		}
		if cfg.Devices[i].TimeZone == "" {
			cfg.Devices[i].TimeZone = cfg.TimeZone
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// Validate memeriksa apakah seluruh field wajib pada konfigurasi sudah terisi dengan benar.
func (c *Config) Validate() error {
	if c.AstroAPIURL == "" {
		return errors.New("config validation error: 'astro_api_url' is required")
	}
	if c.InternalAPIKey == "" {
		return errors.New("config validation error: 'internal_api_key' is required")
	}
	if c.CompanyUUID == "" {
		return errors.New("config validation error: 'company_uuid' is required")
	}
	if c.BranchUUID == "" {
		return errors.New("config validation error: 'branch_uuid' is required")
	}
	if len(c.Devices) == 0 {
		return errors.New("config validation error: at least one biometric device must be configured in 'devices'")
	}

	for idx, dev := range c.Devices {
		if dev.UUID == "" {
			return fmt.Errorf("config validation error: devices[%d].uuid is required", idx)
		}
		if dev.IPAddress == "" {
			return fmt.Errorf("config validation error: devices[%d].ip_address is required", idx)
		}
	}

	return nil
}
