// Package stipple provides an optional document-trust gate for doc7 pipelines.
//
// When enabled, each converted document is submitted to the Stipple REST API
// (https://www.stipple.sh) for forensic authenticity inspection before the
// Markdown output is trusted by downstream RAG/agent pipelines. The result —
// a risk band, inspection quality, and per-signal evidence — is attached to
// the doc7 manifest under "document_trust" so downstream systems can filter
// or flag untrusted sources.
//
// Free anonymous tier: no API key required. Set STIPPLE_API_KEY for your own
// metering. Disable with --trust-gate=false (the default keeps doc7 offline).
package stipple

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	defaultBaseURL = "https://www.stipple.sh"
	apiPath        = "/v1/warrants"
	userAgent      = "doc7-trust-gate/1.0"
)

// Options configures the trust gate.
type Options struct {
	Enabled bool   // run the gate at all
	BaseURL string // Stipple base URL (override for testing)
	APIKey  string // optional stp_... key; empty = anonymous free tier
	Timeout time.Duration
}

// DefaultOptions returns the gate's default configuration.
func DefaultOptions() Options {
	return Options{
		Enabled: false,
		BaseURL: defaultBaseURL,
		APIKey:  os.Getenv("STIPPLE_API_KEY"),
		Timeout: 300 * time.Second,
	}
}

// Result is the subset of the Stipple warrant that matters downstream.
type Result struct {
	WarrantID         string `json:"warrant_id"`
	RiskBand          string `json:"risk_band"`
	RiskScore         float64 `json:"risk_score"`
	InspectionQuality string `json:"inspection_quality"`
	RecommendedAction string `json:"recommended_action"`
	Summary           string `json:"summary"`
	Cached            bool   `json:"cached"`
}

// Warning describes a non-fatal gate failure (network down, API error, ...).
// The gate never breaks a conversion; it records the failure instead.
type Warning struct {
	Error string `json:"error"`
}

// Inspect submits a converted document for forensic authenticity inspection.
// It is best-effort: any transport or API failure returns a Warning, never a
// hard error, because the gate must not take down a working conversion.
func Inspect(ctx context.Context, documentPath string, opts Options) (*Result, *Warning) {
	if !opts.Enabled {
		return nil, nil
	}
	if opts.BaseURL == "" {
		opts.BaseURL = defaultBaseURL
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 300 * time.Second
	}

	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	fw, err := mw.CreateFormFile("file", filepath.Base(documentPath))
	if err != nil {
		return nil, &Warning{Error: "trust gate: " + err.Error()}
	}
	fh, err := os.Open(documentPath)
	if err != nil {
		return nil, &Warning{Error: "trust gate: open input: " + err.Error()}
	}
	defer fh.Close()
	if _, err := io.Copy(fw, fh); err != nil {
		return nil, &Warning{Error: "trust gate: read input: " + err.Error()}
	}
	if err := mw.Close(); err != nil {
		return nil, &Warning{Error: "trust gate: " + err.Error()}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, opts.BaseURL+apiPath, body)
	if err != nil {
		return nil, &Warning{Error: "trust gate: " + err.Error()}
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if opts.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+opts.APIKey)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, &Warning{Error: "trust gate: unreachable: " + err.Error()}
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, &Warning{Error: fmt.Sprintf("trust gate: API %d: %.120s", resp.StatusCode, string(raw))}
	}

	var payload struct {
		WarrantID         string  `json:"warrant_id"`
		RiskBand          string  `json:"risk_band"`
		RiskScore         float64 `json:"risk_score"`
		InspectionQuality string  `json:"inspection_quality"`
		RecommendedAction string  `json:"recommended_action"`
		Summary           string  `json:"summary"`
		Cached            *bool   `json:"cached,omitempty"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, &Warning{Error: "trust gate: decode: " + err.Error()}
	}
	result := &Result{
		WarrantID:         payload.WarrantID,
		RiskBand:          payload.RiskBand,
		RiskScore:         payload.RiskScore,
		InspectionQuality: payload.InspectionQuality,
		RecommendedAction: payload.RecommendedAction,
		Summary:           payload.Summary,
	}
	if payload.Cached != nil {
		result.Cached = *payload.Cached
	}
	return result, nil
}
