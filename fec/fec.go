// Package fec is the library behind the fec command line:
// the HTTP client, request shaping, and the typed data models for the
// FEC Open Data API (api.open.fec.gov/v1).
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, appends
// the required api_key param, and retries the transient failures (429
// and 5xx) that any public API throws under load.
package fec

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Host is the domain this client talks to.
const Host = "api.open.fec.gov"

// Config holds all runtime knobs for the client.
type Config struct {
	BaseURL   string
	UserAgent string
	APIKey    string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns sensible defaults for the FEC Open Data API.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://api.open.fec.gov/v1",
		UserAgent: "fec-cli/0.1.0 (github.com/tamnd/fec-cli)",
		APIKey:    "DEMO_KEY",
		Rate:      300 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to the FEC Open Data API over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client with the default configuration.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// NewClientWithConfig returns a Client configured from cfg.
func NewClientWithConfig(cfg Config) *Client {
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// --- data models ---

// Candidate is a single FEC candidate record.
type Candidate struct {
	ID            string `json:"candidate_id"                  kit:"id"`
	Name          string `json:"name"                          kit:"body"`
	Party         string `json:"party_full,omitempty"`
	Office        string `json:"office_full,omitempty"`
	State         string `json:"state,omitempty"`
	District      string `json:"district,omitempty"`
	Incumbent     string `json:"incumbent_challenge_full,omitempty"`
	FirstFileDate string `json:"first_file_date,omitempty"`
	ActiveThrough int    `json:"active_through,omitempty"`
}

// Committee is a single FEC committee record.
type Committee struct {
	ID            string `json:"committee_id"           kit:"id"`
	Name          string `json:"name"                   kit:"body"`
	Type          string `json:"committee_type_full,omitempty"`
	Party         string `json:"party_full,omitempty"`
	State         string `json:"state,omitempty"`
	Treasurer     string `json:"treasurer_name,omitempty"`
	FilingFreq    string `json:"filing_frequency,omitempty"`
	FirstFileDate string `json:"first_file_date,omitempty"`
}

// page is the generic paginated wrapper the FEC API returns.
type page[T any] struct {
	Results    []T        `json:"results"`
	Pagination pagination `json:"pagination"`
}

type pagination struct {
	Count   int `json:"count"`
	Page    int `json:"page"`
	PerPage int `json:"per_page"`
	Pages   int `json:"pages"`
}

// --- query option types ---

// CandidateFilter holds the optional filters for listing candidates.
type CandidateFilter struct {
	State  string
	Party  string
	Office string
	Limit  int
}

// CommitteeFilter holds the optional filters for listing committees.
type CommitteeFilter struct {
	Type  string
	State string
	Limit int
}

// --- API calls ---

// Candidates returns a list of candidates matching the optional filters.
func (c *Client) Candidates(ctx context.Context, f CandidateFilter) ([]*Candidate, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 20
	}
	perPage := limit
	if perPage > 100 {
		perPage = 100
	}

	params := url.Values{}
	params.Set("per_page", fmt.Sprint(perPage))
	if f.State != "" {
		params.Set("state", f.State)
	}
	if f.Party != "" {
		params.Set("party", f.Party)
	}
	if f.Office != "" {
		params.Set("office", f.Office)
	}

	var out []*Candidate
	pg := 1
	for len(out) < limit {
		params.Set("page", fmt.Sprint(pg))
		raw, err := c.get(ctx, "/candidates/", params)
		if err != nil {
			return nil, err
		}
		var p page[*Candidate]
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("decode candidates: %w", err)
		}
		out = append(out, p.Results...)
		if pg >= p.Pagination.Pages || len(out) >= limit {
			break
		}
		pg++
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Candidate fetches a single candidate by ID.
func (c *Client) Candidate(ctx context.Context, id string) (*Candidate, error) {
	raw, err := c.get(ctx, "/candidate/"+id+"/", url.Values{})
	if err != nil {
		return nil, err
	}
	// single-candidate endpoint wraps in results too
	var p page[*Candidate]
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("decode candidate: %w", err)
	}
	if len(p.Results) == 0 {
		return nil, fmt.Errorf("candidate %q not found", id)
	}
	return p.Results[0], nil
}

// Committees returns a list of committees matching the optional filters.
func (c *Client) Committees(ctx context.Context, f CommitteeFilter) ([]*Committee, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 20
	}
	perPage := limit
	if perPage > 100 {
		perPage = 100
	}

	params := url.Values{}
	params.Set("per_page", fmt.Sprint(perPage))
	if f.Type != "" {
		params.Set("committee_type", f.Type)
	}
	if f.State != "" {
		params.Set("state", f.State)
	}

	var out []*Committee
	pg := 1
	for len(out) < limit {
		params.Set("page", fmt.Sprint(pg))
		raw, err := c.get(ctx, "/committees/", params)
		if err != nil {
			return nil, err
		}
		var p page[*Committee]
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("decode committees: %w", err)
		}
		out = append(out, p.Results...)
		if pg >= p.Pagination.Pages || len(out) >= limit {
			break
		}
		pg++
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Committee fetches a single committee by ID.
func (c *Client) Committee(ctx context.Context, id string) (*Committee, error) {
	raw, err := c.get(ctx, "/committee/"+id+"/", url.Values{})
	if err != nil {
		return nil, err
	}
	var p page[*Committee]
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("decode committee: %w", err)
	}
	if len(p.Results) == 0 {
		return nil, fmt.Errorf("committee %q not found", id)
	}
	return p.Results[0], nil
}

// --- transport ---

// get performs a GET to path (relative to BaseURL) with the given query params,
// always appending api_key.
func (c *Client) get(ctx context.Context, path string, params url.Values) ([]byte, error) {
	if params == nil {
		params = url.Values{}
	}
	params.Set("api_key", c.cfg.APIKey)
	u := strings.TrimRight(c.cfg.BaseURL, "/") + path + "?" + params.Encode()

	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, u)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", u, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the last request.
func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	c.mu.Lock()
	wait := c.cfg.Rate - time.Since(c.last)
	c.last = time.Now().Add(max(0, wait))
	c.mu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}
}

func max(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
