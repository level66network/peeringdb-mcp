package tools_test

import "testing"

type searchResult struct {
	Networks []struct {
		ASN  uint32 `json:"asn"`
		Name string `json:"name"`
	} `json:"networks"`
	Exchanges []struct {
		IXID    int    `json:"ix_id"`
		Name    string `json:"name"`
		City    string `json:"city"`
		Country string `json:"country"`
	} `json:"exchanges"`
	NetworksTotal  int    `json:"networks_total"`
	ExchangesTotal int    `json:"exchanges_total"`
	Truncated      bool   `json:"truncated"`
	Note           string `json:"note"`
}

func TestSearch(t *testing.T) {
	out := succeed[searchResult](t, sample(), "search", args{"text": "ex"})
	if out.NetworksTotal != 1 || out.ExchangesTotal != 2 || out.Truncated || out.Note != "" {
		t.Fatalf("out = %+v", out)
	}
	if out.Networks[0].ASN != 64500 || out.Exchanges[0].IXID != 1 || out.Exchanges[0].City != "Frankfurt" || out.Exchanges[0].Country != "DE" {
		t.Errorf("out = %+v", out)
	}
	out = succeed[searchResult](t, sample(), "search", args{"text": "net", "limit": 2})
	if out.NetworksTotal != 3 || len(out.Networks) != 2 || !out.Truncated || out.Networks[0].ASN != 64500 {
		t.Errorf("limited: %+v", out)
	}
}

func TestSearchOneKind(t *testing.T) {
	out := succeed[searchResult](t, sample(), "search", args{"text": "ex", "kind": "network"})
	if out.NetworksTotal != 1 || out.ExchangesTotal != 0 || out.Exchanges == nil {
		t.Errorf("network: %+v", out)
	}
	out = succeed[searchResult](t, sample(), "search", args{"text": "ex", "kind": "Exchange"})
	if out.NetworksTotal != 0 || out.ExchangesTotal != 2 || out.Networks == nil {
		t.Errorf("exchange: %+v", out)
	}
}

func TestSearchEmptyHasNote(t *testing.T) {
	out := succeed[searchResult](t, sample(), "search", args{"text": "zz"})
	if out.Note != "try another spelling, for example with or without hyphens or spaces" || out.Networks == nil || out.Exchanges == nil {
		t.Errorf("out = %+v", out)
	}
	fail(t, sample(), "search", args{"text": " a "}, "at least 2 characters")
}
