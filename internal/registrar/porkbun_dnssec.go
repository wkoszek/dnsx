package registrar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// postAttempts is how many times a throttled call is retried. Porkbun answers
// bursts with an HTML error page rather than JSON, which shows up as scattered
// failures in a bulk run rather than an obvious rate-limit signal.
const postAttempts = 4

// ErrThrottled marks a response that was not JSON at all -- in practice a
// Porkbun rate-limit or WAF page. Callers can distinguish it from a genuine
// API-level rejection.
var ErrThrottled = errors.New("porkbun returned a non-JSON response (rate limited or blocked)")

// post sends an authenticated Porkbun API call and decodes the response into v,
// retrying with backoff when the API throttles us.
func (r *PorkbunRegistrar) post(ctx context.Context, path string, extra map[string]interface{}, v interface{}) error {
	payload := map[string]interface{}{
		"apikey":       r.apiKey,
		"secretapikey": r.secretKey,
	}
	for k, val := range extra {
		payload[k] = val
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	url := "https://api.porkbun.com/api/json/v3/" + strings.TrimPrefix(path, "/")

	var lastErr error
	for attempt := 1; attempt <= postAttempts; attempt++ {
		if attempt > 1 {
			// Linear backoff: Porkbun's limiter is per-second, so waiting a
			// couple of seconds clears it without a long exponential tail.
			delay := time.Duration(attempt) * 2 * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}

		req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := r.client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("do request: %w", err)
			continue
		}
		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("read response: %w", readErr)
			continue
		}

		if err := json.Unmarshal(respBody, v); err != nil {
			snippet := strings.TrimSpace(string(respBody))
			if len(snippet) > 120 {
				snippet = snippet[:120] + "..."
			}
			lastErr = fmt.Errorf("%w (HTTP %d): %s", ErrThrottled, resp.StatusCode, snippet)
			continue
		}
		return nil
	}
	return fmt.Errorf("after %d attempts: %w", postAttempts, lastErr)
}

// GetDSRecords lists the DS records currently published at the parent zone.
func (r *PorkbunRegistrar) GetDSRecords(ctx context.Context, domain string) ([]DSRecord, error) {
	// Porkbun keys the records object by key tag, so the shape is dynamic.
	var result struct {
		Status  string                     `json:"status"`
		Message string                     `json:"message"`
		Records map[string]json.RawMessage `json:"records"`
	}
	if err := r.post(ctx, "dns/getDnssecRecords/"+domain, nil, &result); err != nil {
		return nil, err
	}
	if result.Status != "SUCCESS" {
		return nil, fmt.Errorf("porkbun getDnssecRecords: %s", result.Message)
	}

	records := make([]DSRecord, 0, len(result.Records))
	for keyTag, raw := range result.Records {
		// Numeric fields come back as strings in some responses and numbers in
		// others, so decode loosely and stringify.
		var fields map[string]interface{}
		if err := json.Unmarshal(raw, &fields); err != nil {
			continue
		}
		get := func(k string) string {
			switch v := fields[k].(type) {
			case string:
				return v
			case float64:
				return fmt.Sprintf("%.0f", v)
			}
			return ""
		}
		ds := DSRecord{
			KeyTag:     firstNonEmpty(get("keyTag"), keyTag),
			Algorithm:  get("alg"),
			DigestType: get("digestType"),
			Digest:     strings.ToUpper(get("digest")),
		}
		records = append(records, ds)
	}
	return records, nil
}

// AddDSRecord publishes a DS record. It is idempotent: if a record with the
// same key tag and digest is already present it reports "exists" instead of
// duplicating, which makes bulk runs safe to repeat.
func (r *PorkbunRegistrar) AddDSRecord(ctx context.Context, domain string, ds DSRecord) (*DSResult, error) {
	if err := ds.Validate(); err != nil {
		return nil, fmt.Errorf("refusing to publish invalid DS record: %w", err)
	}

	existing, err := r.GetDSRecords(ctx, domain)
	if err != nil {
		return nil, fmt.Errorf("check existing DS records: %w", err)
	}
	for _, e := range existing {
		if e.KeyTag == ds.KeyTag && strings.EqualFold(e.Digest, ds.Digest) {
			return &DSResult{Domain: domain, Status: "exists", Record: ds}, nil
		}
	}

	var result struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Code    string `json:"code"`
	}
	err = r.post(ctx, "dns/createDnssecRecord/"+domain, map[string]interface{}{
		"keyTag":     ds.KeyTag,
		"alg":        ds.Algorithm,
		"digestType": ds.DigestType,
		"digest":     ds.Digest,
	}, &result)
	if err != nil {
		return nil, err
	}

	if result.Status != "SUCCESS" {
		msg := result.Message
		if result.Code != "" {
			msg = fmt.Sprintf("%s (code %s)", msg, result.Code)
		}
		return &DSResult{Domain: domain, Status: "error", Record: ds, Error: msg}, nil
	}
	return &DSResult{Domain: domain, Status: "created", Record: ds}, nil
}

// DeleteDSRecord removes the DS record with the given key tag.
func (r *PorkbunRegistrar) DeleteDSRecord(ctx context.Context, domain, keyTag string) error {
	var result struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}
	if err := r.post(ctx, "dns/deleteDnssecRecord/"+domain+"/"+keyTag, nil, &result); err != nil {
		return err
	}
	if result.Status != "SUCCESS" {
		return fmt.Errorf("porkbun deleteDnssecRecord: %s", result.Message)
	}
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
