package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const userAgent = "GamingExplorer/1.0 (school project; Go net/http)"

// Client is the shared HTTP client for all external APIs.
// One transport, per-request context timeouts, descriptive User-Agent.
type Client struct {
	HTTP    *http.Client
	Timeout time.Duration
}

func NewClient(timeout time.Duration) *Client {
	return &Client{
		HTTP: &http.Client{
			Transport: &http.Transport{MaxIdleConnsPerHost: 4, IdleConnTimeout: 90 * time.Second},
			Timeout:   timeout,
		},
		Timeout: timeout,
	}
}

// GetJSON performs a single GET with a deadline (S6), verifies the status
// code, then decodes the JSON body into v.
func (c *Client) GetJSON(ctx context.Context, source, url string, v any) error {
	reqCtx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return &Error{Source: source, Err: fmt.Errorf("build request: %w", err)}
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &Error{Source: source, Err: err}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return &Error{Source: source, Status: resp.StatusCode, Err: fmt.Errorf("unexpected status %d", resp.StatusCode)}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20)) // 8 MiB cap
	if err != nil {
		return &Error{Source: source, Err: fmt.Errorf("read body: %w", err)}
	}
	if err := json.Unmarshal(body, v); err != nil {
		return &Error{Source: source, Status: resp.StatusCode, Err: fmt.Errorf("decode json: %w", err)}
	}
	return nil
}
