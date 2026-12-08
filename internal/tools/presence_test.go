package tools_test

import (
	"slices"
	"strings"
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
	api.netFacilities = []peeringdb.Presence{presence(9, 64500, "Zulu DC"), presence(4, 64500, "Alpha DC")}
	api.ixFacilities = []peeringdb.IXLink{
		{IXID: 1, FacilityID: 9, Name: "Zulu DC", City: "Berlin", Country: "DE"},
		{IXID: 1, FacilityID: 4, Name: "Alpha DC", City: "Berlin", Country: "DE"},
	}
	api.atExchanges = []peeringdb.Exchange{exchange(2, "Zulu IX", "Berlin"), exchange(1, "Alpha IX", "Berlin")}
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

func TestNetworkFacilities(t *testing.T) {
	out := succeed[facilityList](t, withFacilities(), "network_facilities", args{"asn": 64500})
	want := []listedFacility{{4, "Alpha DC", "Berlin", "DE"}, {9, "Zulu DC", "Berlin", "DE"}}
	if out.ASN != 64500 || out.Total != 2 || !slices.Equal(out.Facilities, want) {
		t.Errorf("out = %+v", out)
	}
	if empty := succeed[facilityList](t, withFacilities(), "network_facilities", args{"asn": 64501}); empty.Total != 0 {
		t.Errorf("empty = %+v", empty)
	}
	fail(t, withFacilities(), "network_facilities", args{"asn": 64599}, "AS64599 is not in PeeringDB")
}

func TestIXFacilities(t *testing.T) {
	out := succeed[facilityList](t, withFacilities(), "ix_facilities", args{"ix_id": 1, "limit": 1})
	if out.Total != 2 || out.NextOffset != 1 || !slices.Equal(out.Facilities, []listedFacility{{4, "Alpha DC", "Berlin", "DE"}}) {
		t.Errorf("out = %+v", out)
	}
	byName := succeed[facilityList](t, withFacilities(), "ix_facilities", args{"name": "Empty IX"})
	if byName.Total != 0 {
		t.Errorf("byName = %+v", byName)
	}
	fail(t, withFacilities(), "ix_facilities", args{"ix_id": 99}, "ix_id 99 is not in PeeringDB")
}

func TestFacilityPresenceListsExchanges(t *testing.T) {
	out := succeed[struct {
		Total     int `json:"exchanges_total"`
		Exchanges []struct {
			IXID int    `json:"ix_id"`
			Name string `json:"name"`
		} `json:"exchanges"`
	}](t, withFacilities(), "facility_presence", args{"fac_id": 4})
	if out.Total != 2 || out.Exchanges[0].Name != "Alpha IX" || out.Exchanges[0].IXID != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestLookupNetworkShowsPeeringTermsAndAge(t *testing.T) {
	api := sample()
	info := api.networks[64500]
	info.Ratio, info.RatioRequired, info.Contracts = "Balanced", true, "Required"
	info.Exchanges, info.Facilities, info.PortsUpdated = 3, 4, "2026-01-02T03:04:05Z"
	api.networks[64500] = info
	text, failed := call(t, api, "lookup_network", args{"asn": 64500})
	for _, part := range []string{
		`"info_ratio":"Balanced"`, `"policy_ratio":true`, `"policy_contracts":"Required"`,
		`"ix_count":3`, `"fac_count":4`, `"netixlan_updated":"2026-01-02T03:04:05Z"`,
	} {
		if failed || !strings.Contains(text, part) {
			t.Errorf("%s lacks %s", text, part)
		}
	}
}
