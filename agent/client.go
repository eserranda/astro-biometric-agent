package agent

import (
	"astro-biometric-agent/config"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"
)

const (
	AttendanceSourceMachine = "MACHINE"
)

// BranchConfigResponse merepresentasikan data branch dan daftar mesin biometrik yang diambil dari GET /internal/branch-devices.
type BranchConfigResponse struct {
	CompanyUUID string                `json:"company_uuid"`
	BranchUUID  string                `json:"branch_uuid"`
	BranchName  string                `json:"branch_name"`
	TimeZone    string                `json:"timezone"`
	Devices     []config.DeviceConfig `json:"devices"`
}

type apiBranchConfigEnvelope struct {
	Success bool                 `json:"success"`
	Code    int                  `json:"code"`
	Message string               `json:"message"`
	Data    BranchConfigResponse `json:"data"`
}

// AttendanceRecord merepresentasikan struktur payload JSON yang dikirim ke endpoint POST /internal/process-attendance.
type AttendanceRecord struct {
	FingerID   string `json:"finger_id"`
	Date       string `json:"date"`
	Time       string `json:"time"`
	Condition  string `json:"condition"`
	TimeMillis int64  `json:"time_millis"`
	Source     string `json:"source"`
}

// APIClient menangani pengiriman data presensi yang sudah siap ke API server utama Astro.
type APIClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewAPIClient membuat instance HTTP client baru untuk berkomunikasi dengan Astro API pusat.
func NewAPIClient(baseURL, apiKey string, timeout time.Duration) *APIClient {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &APIClient{
		baseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

// SendAttendances mengirimkan daftar data presensi ke endpoint /internal/process-attendance dengan mekanisme coba ulang (retry) otomatis jika terjadi gangguan jaringan sementara.
func (c *APIClient) SendAttendances(ctx context.Context, companyUUID, branchUUID, deviceUUID string, records []AttendanceRecord) error {
	body, err := json.Marshal(records)
	if err != nil {
		return fmt.Errorf("failed to marshal attendance records: %w", err)
	}

	params := url.Values{}
	params.Set("company_uuid", companyUUID)
	params.Set("branch_uuid", branchUUID)
	params.Set("device_uuid", deviceUUID)

	endpoint := fmt.Sprintf("%s/internal/process-attendance?%s", c.baseURL, params.Encode())

	var lastErr error
	maxAttempts := 3

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBuffer(body))
		if err != nil {
			return err
		}

		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Internal-Key", c.apiKey)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			log.Printf("[API] attempt %d/%d failed to reach server: %v", attempt, maxAttempts, err)
			if attempt < maxAttempts {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(attempt*3) * time.Second):
				}
			}
			continue
		}

		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		_ = resp.Body.Close()

		if resp.StatusCode == http.StatusOK {
			log.Printf("[API] Successfully sent %d attendance records for device %s (HTTP %d)", len(records), deviceUUID, resp.StatusCode)
			return nil
		}

		lastErr = fmt.Errorf("api error: status %d - %s", resp.StatusCode, string(respBody))
		log.Printf("[API] attempt %d/%d returned non-200 status: %v", attempt, maxAttempts, lastErr)

		// Jangan lakukan retry jika error berasal dari sisi client (4xx),
		// kecuali 408 Request Timeout atau 429 Too Many Requests
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusTooManyRequests {
			return lastErr
		}

		if attempt < maxAttempts {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*3) * time.Second):
			}
		}
	}

	return lastErr
}

// FetchBranchDevices mengambil informasi cabang (company_uuid, branch_name, timezone) beserta daftar mesin biometrik terbaru
// dari endpoint GET /internal/branch-devices pada server utama Astro.
func (c *APIClient) FetchBranchDevices(ctx context.Context, branchUUID string) (*BranchConfigResponse, error) {
	params := url.Values{}
	params.Set("branch_uuid", branchUUID)

	endpoint := fmt.Sprintf("%s/internal/branch-devices?%s", c.baseURL, params.Encode())

	var lastErr error
	maxAttempts := 3

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}

		req.Header.Set("X-Internal-Key", c.apiKey)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			log.Printf("[API] attempt %d/%d gagal mengambil konfigurasi branch dari server: %v", attempt, maxAttempts, err)
			if attempt < maxAttempts {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(time.Duration(attempt*2) * time.Second):
				}
			}
			continue
		}

		respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}

		if resp.StatusCode == http.StatusOK {
			var envelope apiBranchConfigEnvelope
			if err := json.Unmarshal(respBody, &envelope); err != nil {
				return nil, fmt.Errorf("gagal parse response JSON branch-devices: %w", err)
			}
			return &envelope.Data, nil
		}

		lastErr = fmt.Errorf("api error: status %d - %s", resp.StatusCode, string(respBody))
		log.Printf("[API] attempt %d/%d GET branch-devices mengembalikan status non-200: %v", attempt, maxAttempts, lastErr)

		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusTooManyRequests {
			return nil, lastErr
		}

		if attempt < maxAttempts {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt*2) * time.Second):
			}
		}
	}

	return nil, lastErr
}
