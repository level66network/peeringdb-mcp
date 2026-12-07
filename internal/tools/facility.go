package tools

import (
	"cmp"
	"context"
	"slices"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type facilitiesInput struct {
	pairInput
	Limit  int `json:"limit,omitempty" jsonschema:"most facilities to list, 1-500, larger values are reduced to 500, default 100 (also for 0)"`
	Offset int `json:"offset,omitempty" jsonschema:"facilities to skip: the next_offset of a cut answer; default 0"`
}

type facilitiesOutput struct {
	pairOutput
	Facilities []facility `json:"facilities"`
}

type facility struct {
	FacID   int    `json:"fac_id"`
	Name    string `json:"name"`
	City    string `json:"city"`
	Country string `json:"country"`
}

func (h handlers) commonFacilities(ctx context.Context, in facilitiesInput) (facilitiesOutput, error) {
	var none facilitiesOutput
	if err := in.distinct(""); err != nil {
		return none, err
	}
	presences, err := h.api.FacilitiesOfPair(ctx, in.ASN, in.OtherASN)
	if err != nil {
		return none, err
	}
	presenceASN := func(p peeringdb.Presence) uint32 { return p.ASN }
	if err := h.requireNetworks(ctx, unlisted(presences, presenceASN, in.ASN, in.OtherASN)); err != nil {
		return none, err
	}
	shared := sharedFacilities(presences, in.ASN, in.OtherASN)
	listed, shown := paginate(shared, in.Offset, bounded(in.Limit, defaultLimit), "")
	return facilitiesOutput{pairOutput: in.output(shown), Facilities: listed}, nil
}

// sharedFacilities lists the facilities where both networks are present, once
// each, sorted by name.
func sharedFacilities(presences []peeringdb.Presence, asn, other uint32) []facility {
	atOther := map[int]bool{}
	for _, p := range presences {
		if p.ASN == other {
			atOther[p.FacilityID] = true
		}
	}
	var shared []facility
	for _, p := range presences {
		if p.ASN == asn && atOther[p.FacilityID] {
			shared = append(shared, facility{FacID: p.FacilityID, Name: p.Name, City: p.City, Country: p.Country})
		}
	}
	slices.SortFunc(shared, func(a, b facility) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.FacID, b.FacID))
	})
	return slices.CompactFunc(shared, func(a, b facility) bool { return a.FacID == b.FacID })
}
