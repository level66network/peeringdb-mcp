package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	kindNetwork     = "network"
	kindExchange    = "exchange"
	minSearchLength = 2
	spellingNote    = "try another spelling, for example with or without hyphens or spaces"
	narrowNote      = "not all matches are listed: give a longer text or one kind, or a limit up to %d"
)

type searchInput struct {
	Text  string `json:"text" jsonschema:"name or part of a name, at least 2 characters"`
	Kind  string `json:"kind,omitempty" jsonschema:"network or exchange; left out or empty for both"`
	Limit int    `json:"limit,omitempty" jsonschema:"most results of each kind, 1-500, larger values are reduced to 500, default 20 (also for 0)"`
}

type searchOutput struct {
	Networks       []networkHit  `json:"networks"`
	Exchanges      []exchangeHit `json:"exchanges"`
	NetworksTotal  int           `json:"networks_total"`
	ExchangesTotal int           `json:"exchanges_total"`
	Truncated      bool          `json:"truncated"`
	Note           string        `json:"note,omitempty"`
}

type networkHit struct {
	ASN  uint32 `json:"asn"`
	Name string `json:"name"`
}

type exchangeHit struct {
	IXID    int    `json:"ix_id"`
	Name    string `json:"name"`
	City    string `json:"city"`
	Country string `json:"country"`
}

// parse checks the input and applies the defaults.
func (in searchInput) parse() (searchInput, error) {
	in.Text = strings.TrimSpace(in.Text)
	if utf8.RuneCountInString(in.Text) < minSearchLength {
		return in, errors.New("text needs at least 2 characters")
	}
	in.Limit = bounded(in.Limit, searchLimit)
	return in, nil
}

func (h handlers) search(ctx context.Context, in searchInput) (searchOutput, error) {
	var none searchOutput
	in, err := in.parse()
	if err != nil {
		return none, err
	}
	var networks []networkHit
	var exchanges []exchangeHit
	if in.Kind != kindExchange {
		if networks, err = h.searchNetworks(ctx, in.Text); err != nil {
			return none, err
		}
	}
	if in.Kind != kindNetwork {
		if exchanges, err = h.searchExchanges(ctx, in.Text); err != nil {
			return none, err
		}
	}
	listedNetworks, networkPage := cut(networks, in.Limit)
	listedExchanges, exchangePage := cut(exchanges, in.Limit)
	out := searchOutput{
		Networks: listedNetworks, NetworksTotal: networkPage.Total,
		Exchanges: listedExchanges, ExchangesTotal: exchangePage.Total,
		Truncated: networkPage.Truncated || exchangePage.Truncated,
	}
	switch {
	case len(networks)+len(exchanges) == 0:
		out.Note = spellingNote
	case out.Truncated:
		out.Note = fmt.Sprintf(narrowNote, maxLimit)
	}
	return out, nil
}

func (h handlers) searchNetworks(ctx context.Context, text string) ([]networkHit, error) {
	found, err := h.api.SearchNetworks(ctx, text)
	hits := make([]networkHit, len(found))
	for i, n := range found {
		hits[i] = networkHit{ASN: n.ASN, Name: n.Name}
	}
	slices.SortFunc(hits, func(a, b networkHit) int {
		return cmp.Or(closest(text, a.Name, b.Name), cmp.Compare(a.ASN, b.ASN))
	})
	return hits, err
}

func (h handlers) searchExchanges(ctx context.Context, text string) ([]exchangeHit, error) {
	found, err := h.api.SearchExchanges(ctx, text)
	hits := make([]exchangeHit, len(found))
	for i, e := range found {
		hits[i] = exchangeHit{IXID: e.ID, Name: e.Name, City: e.City, Country: e.Country}
	}
	slices.SortFunc(hits, func(a, b exchangeHit) int {
		return cmp.Or(closest(text, a.Name, b.Name), cmp.Compare(a.IXID, b.IXID))
	})
	return hits, err
}

// closest puts the likeliest names first, as the list may be cut.
func closest(text, a, b string) int {
	rank := func(name string) int {
		switch {
		case strings.EqualFold(name, text):
			return 0
		case strings.HasPrefix(strings.ToLower(name), strings.ToLower(text)):
			return 1
		}
		return 2
	}
	return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(strings.ToLower(a), strings.ToLower(b)))
}
