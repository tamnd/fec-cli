package fec

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring, which need no network. HTTP behaviour is covered in
// fec_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "fec" {
		t.Errorf("Scheme = %q, want fec", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "fec" {
		t.Errorf("Identity.Binary = %q, want fec", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"P00000001", "candidate", "P00000001"},
		{"H1CA00001", "candidate", "H1CA00001"},
		{"S0CA00001", "candidate", "S0CA00001"},
		{"C00000001", "committee", "C00000001"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	tests := []struct {
		uriType string
		id      string
		want    string
	}{
		{"candidate", "P00000001", "https://www.fec.gov/data/candidate/P00000001/"},
		{"committee", "C00000001", "https://www.fec.gov/data/committee/C00000001/"},
	}
	for _, tt := range tests {
		got, err := Domain{}.Locate(tt.uriType, tt.id)
		if err != nil || got != tt.want {
			t.Errorf("Locate(%q, %q) = (%q, %v), want (%q, nil)", tt.uriType, tt.id, got, err, tt.want)
		}
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	c := &Candidate{ID: "P00000001", Name: "SMITH, JOHN", Party: "Democratic Party"}
	u, err := h.Mint(c)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "fec://candidate/P00000001"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("fec", "C00000001")
	if err != nil || got.String() != "fec://committee/C00000001" {
		t.Errorf("ResolveOn = (%q, %v), want fec://committee/C00000001", got.String(), err)
	}
}
