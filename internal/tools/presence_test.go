package tools_test

import (
	"slices"
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type rankedList struct {
	Total      int `json:"total"`
	NextOffset int `json:"next_offset"`
	Facilities []struct {
		FacID    int `json:"fac_id"`
		Networks int `json:"networks"`
	} `json:"facilities"`
}

type presenceList struct {
	Name          string `json:"name"`
	Total         int    `json:"total"`
	NextOffset    int    `json:"next_offset"`
	CarriersTotal int    `json:"carriers_total"`
	Carriers      []struct {
		Name string `json:"name"`
	} `json:"carriers"`
	Networks []struct {
		ASN  uint32 `json:"asn"`
		Name string `json:"name"`
	} `json:"networks"`
}

func withFacilities() *fakeAPI {
	api := sample()
	api.facilities = []peeringdb.Facility{
		{ID: 5, Name: "Small DC", City: "Berlin", Country: "DE", Networks: 2},
		{ID: 4, Name: "Big DC", City: "Berlin", Country: "DE", Networks: 90},
	}
	api.atFacility = []peeringdb.Presence{{ASN: 64501}, {ASN: 64500}, {ASN: 64501}}
	api.carriers = []peeringdb.Carrier{{ID: 2, Name: "Zulu Fibre"}, {ID: 1, Name: "Alpha Fibre"}}
	return api
}

func TestSearchFacilitiesRanksByNetworks(t *testing.T) {
	api := withFacilities()
	out := succeed[rankedList](t, api, "search_facilities", args{"city": " Berlin ", "country": "de", "limit": 1})
	if out.Total != 2 || out.NextOffset != 1 || len(out.Facilities) != 1 ||
		out.Facilities[0].FacID != 4 || out.Facilities[0].Networks != 90 {
		t.Errorf("out = %+v", out)
	}
	if want := (peeringdb.FacilityQuery{City: "Berlin", Country: "DE"}); api.facilityQuery != want {
		t.Errorf("query = %+v", api.facilityQuery)
	}
}

func TestSearchFacilitiesNeedsAFilter(t *testing.T) {
	fail(t, withFacilities(), "search_facilities", args{}, "name, city or country")
	fail(t, withFacilities(), "search_facilities", args{"name": "x"}, "at least 2")
	fail(t, withFacilities(), "search_facilities", args{"country": "Germany"}, "two-letter")
}

func TestFacilityPresence(t *testing.T) {
	out := succeed[presenceList](t, withFacilities(), "facility_presence", args{"fac_id": 4})
	if out.Name != "Big DC" || out.CarriersTotal != 2 || out.Total != 2 {
		t.Fatalf("out = %+v", out)
	}
	if out.Carriers[0].Name != "Alpha Fibre" || out.Networks[0].ASN != 64500 || out.Networks[0].Name != "Example Net" {
		t.Errorf("out = %+v", out)
	}
}

func TestFacilityPresencePagesNetworks(t *testing.T) {
	api := withFacilities()
	out := succeed[presenceList](t, api, "facility_presence", args{"fac_id": 4, "limit": 1, "offset": 1})
	if len(out.Networks) != 1 || out.Networks[0].ASN != 64501 || !slices.Equal(api.asked, []uint32{64501}) {
		t.Errorf("out = %+v, asked = %v", out, api.asked)
	}
}

func TestFacilityPresenceOfUnknownFacility(t *testing.T) {
	fail(t, withFacilities(), "facility_presence", args{"fac_id": 99}, "fac_id 99 is not in PeeringDB")
	fail(t, withFacilities(), "facility_presence", args{"fac_id": 0}, "fac_id", "minimum")
}

func TestMembersByCapacity(t *testing.T) {
	out := succeed[struct {
		Members []struct {
			ASN   uint32 `json:"asn"`
			Speed int    `json:"speed_total"`
		} `json:"members"`
	}](t, sample(), "ix_members", args{"ix_id": 1, "sort": "capacity"})
	var order []uint32
	for _, m := range out.Members {
		order = append(order, m.ASN)
	}
	if !slices.Equal(order, []uint32{64500, 64502, 64501}) || out.Members[0].Speed != 410000 {
		t.Errorf("members = %+v", out.Members)
	}
}

func TestMembersSortIsChecked(t *testing.T) {
	fail(t, sample(), "ix_members", args{"ix_id": 1, "sort": "name"}, "sort", "enum")
}
