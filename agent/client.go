package agent

import (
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

// AttendanceRecord matches the payload structure expected by POST /internal/process-attendance.
type AttendanceRecord struct {
	FingerID   string `json:"finger_id"`
	Date       string `json:"date"`
	Time       string `json:"time"`
	Condition  string `json:"condition"`
	TimeMillis int64  `json:"time_millis"`
	Source     string `json:"source"`
}

// APIClient handles sending ready attendance records to the central Astro Server API.
type APIClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewAPIClient creates a new HTTP client for the central Astro API.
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

// SendAttendances sends the prepared attendance records to /internal/process-attendance with automatic retry on transient failure.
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

		// Do not retry on client errors (4xx) except 408/429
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

