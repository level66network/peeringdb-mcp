package tools_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type facilityList struct {
	ASN        uint32           `json:"asn"`
	OtherASN   uint32           `json:"other_asn"`
	Total      int              `json:"total"`
	Truncated  bool             `json:"truncated"`
	NextOffset int              `json:"next_offset"`
	Note       string           `json:"note"`
	Facilities []listedFacility `json:"facilities"`
}

type listedFacility struct {
	FacID   int    `json:"fac_id"`
	Name    string `json:"name"`
	City    string `json:"city"`
	Country string `json:"country"`
}

func presence(facility int, asn uint32, name string) peeringdb.Presence {
	return peeringdb.Presence{FacilityID: facility, ASN: asn, Name: name, City: "Berlin", Country: "DE"}
}

// twoSharedFacilities has two facilities with both networks, listed by PeeringDB
// against the order of their names, and one with each network alone.
func twoSharedFacilities() *fakeAPI {
	api := sample()
	api.presences = []peeringdb.Presence{
		presence(9, 64501, "Zulu DC"),
		presence(9, 64500, "Zulu DC"),
		presence(5, 64500, "Alone DC"),
		presence(6, 64501, "Other Alone DC"),
		presence(4, 64501, "Alpha DC"),
		presence(4, 64500, "Alpha DC"),
	}
	return api
}

func TestCommonFacilities(t *testing.T) {
	api := twoSharedFacilities()
	out := succeed[facilityList](t, api, "common_facilities", args{"asn": 64500, "other_asn": 64501})
	if out.ASN != 64500 || out.OtherASN != 64501 || out.Total != 2 || out.Truncated || out.Note != "" {
		t.Fatalf("out = %+v", out)
	}
	want := []listedFacility{{4, "Alpha DC", "Berlin", "DE"}, {9, "Zulu DC", "Berlin", "DE"}}
	if !slices.Equal(out.Facilities, want) {
		t.Errorf("facilities = %+v", out.Facilities)
	}
	// Both networks are listed somewhere, so their existence is not in question.
	if !slices.Equal(api.requests, []string{"facilities of pair"}) {
		t.Errorf("requests = %v", api.requests)
	}
}

func TestCommonFacilitiesOrderIsStable(t *testing.T) {
	api := sample()
	for _, id := range []int{8, 2, 5} {
		api.presences = append(api.presences, presence(id, 64500, "Same DC"), presence(id, 64501, "Same DC"))
	}
	out := succeed[facilityList](t, api, "common_facilities", args{"asn": 64501, "other_asn": 64500})
	var ids []int
	for _, facility := range out.Facilities {
		ids = append(ids, facility.FacID)
	}
	if out.ASN != 64501 || !slices.Equal(ids, []int{2, 5, 8}) {
		t.Errorf("AS%d, facilities %v", out.ASN, ids)
	}
}

func TestCommonFacilitiesListsEachFacilityOnce(t *testing.T) {
	api := twoSharedFacilities()
	api.unfiltered = true
	api.presences = append(api.presences,
		presence(4, 64500, "Alpha DC"),
		// Neither a third network nor one network twice makes a facility common.
		presence(5, 64502, "Alone DC"), presence(5, 64500, "Alone DC"))
	out := succeed[facilityList](t, api, "common_facilities", args{"asn": 64500, "other_asn": 64501})
	if out.Total != 2 || len(out.Facilities) != 2 || out.Facilities[0].FacID != 4 || out.Facilities[1].FacID != 9 {
		t.Errorf("out = %+v", out)
	}
}

func TestNoCommonFacility(t *testing.T) {
	// 64502 is listed nowhere, but is in PeeringDB.
	api := twoSharedFacilities()
	out := succeed[facilityList](t, api, "common_facilities", args{"asn": 64500, "other_asn": 64502})
	if out.Total != 0 || out.Truncated || out.Facilities == nil {
		t.Errorf("out = %+v", out)
	}
	if !slices.Equal(api.requests, []string{"facilities of pair", "networks"}) || !slices.Equal(api.asked, []uint32{64502}) {
		t.Errorf("requests = %v, asked %v", api.requests, api.asked)
	}
}

func TestCommonFacilitiesNamesUnknownNetworks(t *testing.T) {
	for _, pair := range [][2]uint32{{64500, 64599}, {64599, 64500}} {
		fail(t, twoSharedFacilities(), "common_facilities",
			args{"asn": pair[0], "other_asn": pair[1]}, "AS64599 is not in PeeringDB")
	}
	api := twoSharedFacilities()
	fail(t, api, "common_facilities", args{"asn": 64599, "other_asn": 64598},
		"AS64599 and AS64598 are not in PeeringDB")
	if !slices.Equal(api.requests, []string{"facilities of pair", "networks"}) {
		t.Errorf("requests = %v", api.requests)
	}
}

func TestCommonFacilitiesRefusesOneNetworkTwice(t *testing.T) {
	api := twoSharedFacilities()
	fail(t, api, "common_facilities", args{"asn": 64500, "other_asn": 64500}, "two different AS numbers")
	if len(api.requests) != 0 {
		t.Errorf("requests = %v", api.requests)
	}
}

func TestCommonFacilitiesArguments(t *testing.T) {
	fail(t, sample(), "common_facilities", args{"asn": 64500}, "other_asn")
	for _, asn := range []int64{0, -1, 1 << 32} {
		fail(t, sample(), "common_facilities", args{"asn": 64500, "other_asn": asn}, "other_asn", "imum")
		fail(t, sample(), "common_facilities", args{"asn": asn, "other_asn": 64500}, "asn", "imum")
	}
	for _, argument := range []string{"limit", "offset"} {
		fail(t, sample(), "common_facilities", args{"asn": 64500, "other_asn": 64501, argument: -1}, argument)
	}
}

func TestCommonFacilitiesPages(t *testing.T) {
	pair := args{"asn": 64500, "other_asn": 64501, "limit": 1}
	first := succeed[facilityList](t, twoSharedFacilities(), "common_facilities", pair)
	if first.Total != 2 || !first.Truncated || first.NextOffset != 1 || len(first.Facilities) != 1 ||
		first.Facilities[0].FacID != 4 || first.Note != "1 more: call again with offset 1" {
		t.Fatalf("first = %+v", first)
	}
	pair["offset"] = first.NextOffset
	rest := succeed[facilityList](t, twoSharedFacilities(), "common_facilities", pair)
	if rest.Total != 2 || rest.Truncated || rest.NextOffset != 0 || len(rest.Facilities) != 1 || rest.Facilities[0].FacID != 9 {
		t.Errorf("rest = %+v", rest)
	}
}

func TestCommonFacilitiesIsBounded(t *testing.T) {
	api := sample()
	for i := range 600 {
		name := fmt.Sprintf("DC %03d", i)
		api.presences = append(api.presences, presence(i+1, 64500, name), presence(i+1, 64501, name))
	}
	for limit, want := range map[int]int{0: 100, 100000: 500} {
		out := succeed[facilityList](t, api, "common_facilities",
			args{"asn": 64500, "other_asn": 64501, "limit": limit})
		if out.Total != 600 || len(out.Facilities) != want || !out.Truncated || out.NextOffset != want {
			t.Errorf("limit %d: total %d, listed %d", limit, out.Total, len(out.Facilities))
		}
	}
}

func TestCommonFacilitiesReportsAFailedExistenceCheck(t *testing.T) {
	api := twoSharedFacilities()
	api.namesErr = peeringdb.ErrRateLimited
	fail(t, api, "common_facilities", args{"asn": 64500, "other_asn": 64599}, "rate limit")
}
