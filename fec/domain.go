package fec

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes the FEC Open Data API as a kit Domain. A multi-domain
// host (ant) can enable it with a single blank import:
//
//	import _ "github.com/tamnd/fec-cli/fec"
//
// The same Domain also builds the standalone fec binary, so the binary and a
// host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the fec driver. It carries no state; the per-run client is built
// by the factory Register hands to kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "fec",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "fec",
			Short:  "Federal Election Commission open data CLI.",
			Long: `fec is a command line for the FEC Open Data API (api.open.fec.gov).

It reads public campaign-finance data — candidates, committees, and financial
totals — and prints clean JSON records that pipe into the rest of your tools.
A free DEMO_KEY works out of the box; register at api.open.fec.gov for
higher rate limits.`,
			Site: "api.open.fec.gov",
			Repo: "https://github.com/tamnd/fec-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// candidates — list candidates with optional filters
	kit.Handle(app, kit.OpMeta{
		Name:    "candidates",
		Group:   "read",
		List:    true,
		Summary: "List FEC candidates",
		URIType: "candidate",
	}, listCandidates)

	// candidate — single candidate by ID
	kit.Handle(app, kit.OpMeta{
		Name:     "candidate",
		Group:    "read",
		Single:   true,
		Summary:  "Fetch a single candidate by ID",
		URIType:  "candidate",
		Resolver: true,
		Args:     []kit.Arg{{Name: "id", Help: "candidate ID (e.g. P00000001)"}},
	}, getCandidate)

	// committees — list committees with optional filters
	kit.Handle(app, kit.OpMeta{
		Name:    "committees",
		Group:   "read",
		List:    true,
		Summary: "List FEC committees",
		URIType: "committee",
	}, listCommittees)

	// committee — single committee by ID
	kit.Handle(app, kit.OpMeta{
		Name:     "committee",
		Group:    "read",
		Single:   true,
		Summary:  "Fetch a single committee by ID",
		URIType:  "committee",
		Resolver: true,
		Args:     []kit.Arg{{Name: "id", Help: "committee ID (e.g. C00000001)"}},
	}, getCommittee)
}

// newClient builds a Client from the host-resolved kit.Config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.cfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.cfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.cfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.cfg.Timeout = cfg.Timeout
		c.http.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- input structs ---

type candidatesInput struct {
	State  string  `kit:"flag" help:"filter by two-letter state code (e.g. CA)"`
	Party  string  `kit:"flag" help:"filter by party abbreviation (DEM, REP, IND)"`
	Office string  `kit:"flag" help:"filter by office (P=President, H=House, S=Senate)"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Key    string  `kit:"flag" help:"FEC API key" default:"DEMO_KEY"`
	Client *Client `kit:"inject"`
}

type candidateInput struct {
	ID     string  `kit:"arg" help:"candidate ID (e.g. P00000001)"`
	Key    string  `kit:"flag" help:"FEC API key" default:"DEMO_KEY"`
	Client *Client `kit:"inject"`
}

type committeesInput struct {
	Type  string  `kit:"flag" help:"filter by committee type (P, Q, N)"`
	State string  `kit:"flag" help:"filter by two-letter state code"`
	Limit int     `kit:"flag,inherit" help:"max results"`
	Key   string  `kit:"flag" help:"FEC API key" default:"DEMO_KEY"`
	Client *Client `kit:"inject"`
}

type committeeInput struct {
	ID     string  `kit:"arg" help:"committee ID (e.g. C00000001)"`
	Key    string  `kit:"flag" help:"FEC API key" default:"DEMO_KEY"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func listCandidates(ctx context.Context, in candidatesInput, emit func(*Candidate) error) error {
	if in.Key != "" {
		in.Client.cfg.APIKey = in.Key
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	results, err := in.Client.Candidates(ctx, CandidateFilter{
		State:  in.State,
		Party:  in.Party,
		Office: in.Office,
		Limit:  limit,
	})
	if err != nil {
		return mapErr(err)
	}
	for _, c := range results {
		if err := emit(c); err != nil {
			return err
		}
	}
	return nil
}

func getCandidate(ctx context.Context, in candidateInput, emit func(*Candidate) error) error {
	if in.Key != "" {
		in.Client.cfg.APIKey = in.Key
	}
	c, err := in.Client.Candidate(ctx, in.ID)
	if err != nil {
		return mapErr(err)
	}
	return emit(c)
}

func listCommittees(ctx context.Context, in committeesInput, emit func(*Committee) error) error {
	if in.Key != "" {
		in.Client.cfg.APIKey = in.Key
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	results, err := in.Client.Committees(ctx, CommitteeFilter{
		Type:  in.Type,
		State: in.State,
		Limit: limit,
	})
	if err != nil {
		return mapErr(err)
	}
	for _, c := range results {
		if err := emit(c); err != nil {
			return err
		}
	}
	return nil
}

func getCommittee(ctx context.Context, in committeeInput, emit func(*Committee) error) error {
	if in.Key != "" {
		in.Client.cfg.APIKey = in.Key
	}
	c, err := in.Client.Committee(ctx, in.ID)
	if err != nil {
		return mapErr(err)
	}
	return emit(c)
}

// --- Domain resolver interface ---

// Classify turns any accepted input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	// Try to identify by prefix pattern: C = committee, P/H/S = candidate
	if len(input) >= 1 {
		switch input[0] {
		case 'C', 'c':
			return "committee", strings.ToUpper(input), nil
		case 'P', 'H', 'S':
			return "candidate", strings.ToUpper(input), nil
		}
	}
	return "", "", errs.Usage("unrecognized FEC reference: %q", input)
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "candidate":
		return "https://www.fec.gov/data/candidate/" + id + "/", nil
	case "committee":
		return "https://www.fec.gov/data/committee/" + id + "/", nil
	default:
		return "", errs.Usage("fec has no resource type %q", uriType)
	}
}

// --- helpers ---

func mapErr(err error) error {
	return err
}

