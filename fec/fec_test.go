package fec_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/fec-cli/fec"
)

// fakePage builds a JSON response shaped like the FEC paginated wrapper.
func fakePage(results any, total int) []byte {
	type pag struct {
		Count   int `json:"count"`
		Page    int `json:"page"`
		PerPage int `json:"per_page"`
		Pages   int `json:"pages"`
	}
	env := map[string]any{
		"results": results,
		"pagination": pag{
			Count: total, Page: 1, PerPage: 20, Pages: 1,
		},
	}
	b, _ := json.Marshal(env)
	return b
}

func newTestClient(ts *httptest.Server) *fec.Client {
	cfg := fec.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	cfg.APIKey = "TEST"
	return fec.NewClientWithConfig(cfg)
}

// TestCandidatesList checks that Candidates returns decoded records.
func TestCandidatesList(t *testing.T) {
	candidates := []*fec.Candidate{
		{ID: "P00000001", Name: "SMITH, JOHN", Party: "Democratic Party", Office: "President"},
		{ID: "P00000002", Name: "DOE, JANE", Party: "Republican Party", Office: "Senate"},
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") != "TEST" {
			t.Errorf("missing api_key, got %q", r.URL.Query().Get("api_key"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fakePage(candidates, len(candidates)))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	got, err := c.Candidates(context.Background(), fec.CandidateFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].ID != "P00000001" {
		t.Errorf("ID = %q, want P00000001", got[0].ID)
	}
}

// TestCandidatesStateFilter checks that state param is forwarded.
func TestCandidatesStateFilter(t *testing.T) {
	var gotState string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotState = r.URL.Query().Get("state")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fakePage([]*fec.Candidate{{ID: "H1CA00001", Name: "TEST, A", State: "CA"}}, 1))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, err := c.Candidates(context.Background(), fec.CandidateFilter{State: "CA", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if gotState != "CA" {
		t.Errorf("state param = %q, want CA", gotState)
	}
}

// TestCommitteesList checks that Committees returns decoded records.
func TestCommitteesList(t *testing.T) {
	committees := []*fec.Committee{
		{ID: "C00000001", Name: "FRIENDS OF SMITH", Type: "Principal campaign committee"},
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fakePage(committees, len(committees)))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	got, err := c.Committees(context.Background(), fec.CommitteeFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	if got[0].ID != "C00000001" {
		t.Errorf("ID = %q, want C00000001", got[0].ID)
	}
}

// TestSingleCandidate checks that Candidate() fetches and decodes one record.
func TestSingleCandidate(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fakePage([]*fec.Candidate{{
			ID:    "P80000722",
			Name:  "BIDEN, JOSEPH R JR",
			Party: "Democratic Party",
		}}, 1))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	got, err := c.Candidate(context.Background(), "P80000722")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "BIDEN, JOSEPH R JR" {
		t.Errorf("Name = %q, want BIDEN, JOSEPH R JR", got.Name)
	}
}

// TestRetryOn503 checks that the client retries on 503 and succeeds.
func TestRetryOn503(t *testing.T) {
	hits := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fakePage([]*fec.Candidate{{ID: "P00001234", Name: "RETRY, TEST"}}, 1))
	}))
	defer ts.Close()

	cfg := fec.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	cfg.APIKey = "TEST"
	cfg.Retries = 5
	c := fec.NewClientWithConfig(cfg)

	got, err := c.Candidates(context.Background(), fec.CandidateFilter{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("expected a candidate after retries")
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
}

// TestUserAgentHeader checks that every request carries a User-Agent.
func TestUserAgentHeader(t *testing.T) {
	var gotUA string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fakePage([]*fec.Committee{}, 0))
	}))
	defer ts.Close()

	c := newTestClient(ts)
	_, _ = c.Committees(context.Background(), fec.CommitteeFilter{Limit: 1})
	if gotUA == "" {
		t.Error("request carried no User-Agent")
	}
}
