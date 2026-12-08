package tools

import (
	"cmp"
	"context"
	"slices"
)

type networkFacilitiesInput struct {
	ASN    uint32 `json:"asn" jsonschema:"AS number of the network as a bare number: 64500, not AS64500"`
	Limit  int    `json:"limit,omitempty" jsonschema:"most facilities to list, 1-500, larger values are reduced to 500, default 100 (also for 0)"`
	Offset int    `json:"offset,omitempty" jsonschema:"facilities to skip: the next_offset of a cut answer; default 0"`
}

type networkFacilitiesOutput struct {
	ASN uint32 `json:"asn"`
	listPage
	Facilities []facility `json:"facilities"`
}

type ixFacilitiesInput struct {
	ixInput
	Limit  int `json:"limit,omitempty" jsonschema:"most facilities to list, 1-500, larger values are reduced to 500, default 100 (also for 0)"`
	Offset int `json:"offset,omitempty" jsonschema:"facilities to skip: the next_offset of a cut answer; default 0"`
}

type ixFacilitiesOutput struct {
	IXID int `json:"ix_id"`
	listPage
	Facilities []facility `json:"facilities"`
}

// byName sorts facilities by name and lists each once.
func byName(facilities []facility) []facility {
	slices.SortFunc(facilities, func(a, b facility) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.FacID, b.FacID))
	})
	return slices.CompactFunc(facilities, func(a, b facility) bool { return a.FacID == b.FacID })
}

func (h handlers) networkFacilities(ctx context.Context, in networkFacilitiesInput) (networkFacilitiesOutput, error) {
	var none networkFacilitiesOutput
	presences, err := h.api.FacilitiesOfNetwork(ctx, in.ASN)
	if err != nil {
		return none, err
	}
	// Only an empty list leaves open whether the network exists.
	if len(presences) == 0 {
		if _, err := h.network(ctx, in.ASN); err != nil {
			return none, err
		}
	}
	found := make([]facility, len(presences))
	for i, p := range presences {
		found[i] = facility{FacID: p.FacilityID, Name: p.Name, City: p.City, Country: p.Country}
	}
	listed, shown := paginate(byName(found), in.Offset, bounded(in.Limit, defaultLimit), "")
	return networkFacilitiesOutput{ASN: in.ASN, listPage: shown, Facilities: listed}, nil
}

func (h handlers) ixFacilities(ctx context.Context, in ixFacilitiesInput) (ixFacilitiesOutput, error) {
	var none ixFacilitiesOutput
	id := in.IXID
	if id == 0 {
		exchange, err := h.findExchange(ctx, in.Name)
		if err != nil {
			return none, err
		}
		id = exchange.ID
	}
	links, err := h.api.FacilitiesOfExchange(ctx, id)
	if err != nil {
		return none, err
	}
	// Only an empty list leaves open whether the exchange exists.
	if len(links) == 0 {
		if _, err := h.exchange(ctx, id); err != nil {
			return none, err
		}
	}
	found := make([]facility, len(links))
	for i, l := range links {
		found[i] = facility{FacID: l.FacilityID, Name: l.Name, City: l.City, Country: l.Country}
	}
	listed, shown := paginate(byName(found), in.Offset, bounded(in.Limit, defaultLimit), "")
	return ixFacilitiesOutput{IXID: id, listPage: shown, Facilities: listed}, nil
}
