package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type searchFacilitiesInput struct {
	Name    string `json:"name,omitempty" jsonschema:"name or part of a name of the data centre, at least 2 characters"`
	City    string `json:"city,omitempty" jsonschema:"city or part of it"`
	Country string `json:"country,omitempty" jsonschema:"two-letter country code, for example DE"`
	Limit   int    `json:"limit,omitempty" jsonschema:"most facilities to list, 1-500, larger values are reduced to 500, default 20 (also for 0)"`
	Offset  int    `json:"offset,omitempty" jsonschema:"facilities to skip: the next_offset of a cut answer; default 0"`
}

type searchFacilitiesOutput struct {
	listPage
	Facilities []rankedFacility `json:"facilities"`
}

type rankedFacility struct {
	facility
	Networks  int `json:"networks"`
	Carriers  int `json:"carriers"`
	Exchanges int `json:"exchanges"`
}

type presenceInput struct {
	FacID  int `json:"fac_id" jsonschema:"PeeringDB ID of the data centre, as search_facilities returns it"`
	Limit  int `json:"limit,omitempty" jsonschema:"most networks to list, 1-500, larger values are reduced to 500, default 100 (also for 0)"`
	Offset int `json:"offset,omitempty" jsonschema:"networks to skip: the next_offset of a cut answer; default 0"`
}

type presenceOutput struct {
	facility
	CarriersTotal  int           `json:"carriers_total"`
	Carriers       []carrier     `json:"carriers"`
	ExchangesTotal int           `json:"exchanges_total"`
	Exchanges      []exchangeHit `json:"exchanges"`
	// The page is that of the networks.
	listPage
	Networks []networkHit `json:"networks"`
}

type carrier struct {
	Name string `json:"name"`
}

// query checks the filters and brings them into the form PeeringDB expects.
func (in searchFacilitiesInput) query() (peeringdb.FacilityQuery, error) {
	query := peeringdb.FacilityQuery{
		Name:    strings.TrimSpace(in.Name),
		City:    strings.TrimSpace(in.City),
		Country: strings.ToUpper(strings.TrimSpace(in.Country)),
	}
	switch {
	case query == peeringdb.FacilityQuery{}:
		return query, errors.New("give name, city or country")
	case query.Name != "" && utf8.RuneCountInString(query.Name) < minSearchLength:
		return query, errors.New("name needs at least 2 characters")
	case query.Country != "" && len(query.Country) != 2:
		return query, errors.New("country is a two-letter code, for example DE")
	}
	return query, nil
}

func summary(f peeringdb.Facility) facility {
	return facility{FacID: f.ID, Name: f.Name, City: f.City, Country: f.Country}
}

func (h handlers) searchFacilities(ctx context.Context, in searchFacilitiesInput) (searchFacilitiesOutput, error) {
	var none searchFacilitiesOutput
	query, err := in.query()
	if err != nil {
		return none, err
	}
	found, err := h.api.Facilities(ctx, query)
	if err != nil {
		return none, err
	}
	slices.SortFunc(found, func(a, b peeringdb.Facility) int {
		return cmp.Or(cmp.Compare(b.Networks, a.Networks), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	listed, shown := paginate(found, in.Offset, bounded(in.Limit, searchLimit), "")
	if len(found) == 0 {
		shown.Note = spellingNote
	}
	out := searchFacilitiesOutput{listPage: shown, Facilities: make([]rankedFacility, len(listed))}
	for i, f := range listed {
		out.Facilities[i] = rankedFacility{
			facility: summary(f), Networks: f.Networks, Carriers: f.Carriers, Exchanges: f.Exchanges,
		}
	}
	return out, nil
}

func (h handlers) facilityPresence(ctx context.Context, in presenceInput) (presenceOutput, error) {
	var none presenceOutput
	found, err := h.api.Facility(ctx, in.FacID)
	if errors.Is(err, peeringdb.ErrNotFound) {
		return none, fmt.Errorf("facility with fac_id %d is not in PeeringDB", in.FacID)
	}
	if err != nil {
		return none, err
	}
	out := presenceOutput{facility: summary(found)}
	if out.Carriers, err = h.carriersAt(ctx, in.FacID); err != nil {
		return none, err
	}
	out.CarriersTotal = len(out.Carriers)
	if out.Exchanges, err = h.exchangesAt(ctx, in.FacID); err != nil {
		return none, err
	}
	out.ExchangesTotal = len(out.Exchanges)
	presences, err := h.api.NetworksAt(ctx, in.FacID)
	if err != nil {
		return none, err
	}
	asns := make([]uint32, len(presences))
	for i, p := range presences {
		asns[i] = p.ASN
	}
	slices.Sort(asns)
	listed, shown := paginate(slices.Compact(asns), in.Offset, bounded(in.Limit, defaultLimit), "")
	out.listPage = shown
	out.Networks, err = h.named(ctx, listed)
	return out, err
}

// carriersAt lists every carrier, as even large facilities have few.
func (h handlers) carriersAt(ctx context.Context, facID int) ([]carrier, error) {
	found, err := h.api.CarriersAt(ctx, facID)
	carriers := make([]carrier, len(found))
	for i, c := range found {
		carriers[i] = carrier{Name: c.Name}
	}
	slices.SortFunc(carriers, func(a, b carrier) int { return cmp.Compare(a.Name, b.Name) })
	return carriers, err
}

// exchangesAt lists every exchange, as even large facilities have few.
func (h handlers) exchangesAt(ctx context.Context, facID int) ([]exchangeHit, error) {
	found, err := h.api.ExchangesAt(ctx, facID)
	hits := make([]exchangeHit, len(found))
	for i, e := range found {
		hits[i] = exchangeHit{IXID: e.ID, Name: e.Name, City: e.City, Country: e.Country}
	}
	slices.SortFunc(hits, func(a, b exchangeHit) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.IXID, b.IXID))
	})
	return hits, err
}

// named adds the names to AS numbers, keeping their order.
func (h handlers) named(ctx context.Context, asns []uint32) ([]networkHit, error) {
	names, err := h.names(ctx, asns)
	hits := make([]networkHit, len(asns))
	for i, asn := range asns {
		hits[i] = networkHit{ASN: asn, Name: names[asn]}
	}
	return hits, err
}

func (h handlers) names(ctx context.Context, asns []uint32) (map[uint32]string, error) {
	networks, err := h.api.Networks(ctx, asns)
	names := map[uint32]string{}
	for _, network := range networks {
		names[network.ASN] = network.Name
	}
	return names, err
}
