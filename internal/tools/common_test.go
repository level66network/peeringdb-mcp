package tools_test

import (
	"slices"
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type commonList struct {
	ASN        uint32 `json:"asn"`
	OtherASN   uint32 `json:"other_asn"`
	Total      int    `json:"total"`
	Truncated  bool   `json:"truncated"`
	NextOffset int    `json:"next_offset"`
	Note       string `json:"note"`
	Exchanges  []struct {
		IXID       int          `json:"ix_id"`
		Name       string       `json:"name"`
		Ports      []listedPort `json:"ports"`
		OtherPorts []listedPort `json:"other_ports"`
	} `json:"exchanges"`
}

type listedPort struct {
	Speed       int    `json:"speed"`
	SpeedText   string `json:"speed_text"`
	IPv4        string `json:"ipv4"`
	IPv6        string `json:"ipv6"`
	RouteServer bool   `json:"route_server"`
	Operational bool   `json:"operational"`
}

// twoShared has two exchanges with both networks, listed by PeeringDB against
// the order of their names, and one with only the first network.
func twoShared() *fakeAPI {
	api := sample()
	api.ports = []peeringdb.Port{
		{IXID: 9, Name: "Zulu IX", ASN: 64501, Speed: 100},
		{IXID: 9, Name: "Zulu IX", ASN: 64500, Speed: 1000},
		{IXID: 5, Name: "Alone IX", ASN: 64500, Speed: 1000},
		{IXID: 4, Name: "Alpha IX", ASN: 64500, Speed: 400000, IPv4: "192.0.2.1", IPv6: "2001:db8::1", RouteServer: true, Operational: true},
		{IXID: 4, Name: "Alpha IX", ASN: 64501, Speed: 10000, IPv4: "192.0.2.9"},
		{IXID: 4, Name: "Alpha IX", ASN: 64500, Speed: 10000, IPv4: "192.0.2.2"},
	}
	return api
}

func TestCommonExchanges(t *testing.T) {
	api := twoShared()
	out := succeed[commonList](t, api, "common_exchanges", args{"asn": 64500, "other_asn": 64501})
	if out.ASN != 64500 || out.OtherASN != 64501 || out.Total != 2 || out.Truncated || out.Note != "" || len(out.Exchanges) != 2 {
		t.Fatalf("out = %+v", out)
	}
	alpha, zulu := out.Exchanges[0], out.Exchanges[1]
	if alpha.IXID != 4 || alpha.Name != "Alpha IX" || zulu.IXID != 9 || zulu.Name != "Zulu IX" {
		t.Errorf("exchanges = %+v", out.Exchanges)
	}
	want := listedPort{Speed: 400000, SpeedText: "400G", IPv4: "192.0.2.1", IPv6: "2001:db8::1", RouteServer: true, Operational: true}
	if len(alpha.Ports) != 2 || alpha.Ports[0] != want || alpha.Ports[1].IPv4 != "192.0.2.2" {
		t.Errorf("ports = %+v", alpha.Ports)
	}
	if len(alpha.OtherPorts) != 1 || alpha.OtherPorts[0].IPv4 != "192.0.2.9" {
		t.Errorf("other ports = %+v", alpha.OtherPorts)
	}
	// Both networks have ports, so their existence is not in question.
	if !slices.Equal(api.requests, []string{"ports of pair"}) {
		t.Errorf("requests = %v", api.requests)
	}
}

func TestCommonExchangesSidesFollowTheArguments(t *testing.T) {
	out := succeed[commonList](t, twoShared(), "common_exchanges", args{"asn": 64501, "other_asn": 64500})
	if out.ASN != 64501 || out.Total != 2 || len(out.Exchanges[0].Ports) != 1 || len(out.Exchanges[0].OtherPorts) != 2 {
		t.Errorf("out = %+v", out)
	}
}

func TestNoCommonExchange(t *testing.T) {
	// 64502 has no ports here, but is in PeeringDB.
	api := twoShared()
	out := succeed[commonList](t, api, "common_exchanges", args{"asn": 64500, "other_asn": 64502})
	if out.Total != 0 || out.Truncated || out.Exchanges == nil {
		t.Errorf("out = %+v", out)
	}
	if !slices.Equal(api.requests, []string{"ports of pair", "networks"}) || !slices.Equal(api.asked, []uint32{64502}) {
		t.Errorf("requests = %v, asked %v", api.requests, api.asked)
	}
}

func TestCommonExchangesNamesUnknownNetworks(t *testing.T) {
	fail(t, twoShared(), "common_exchanges", args{"asn": 64500, "other_asn": 64599}, "AS64599 is not in PeeringDB")
	fail(t, twoShared(), "common_exchanges", args{"asn": 64599, "other_asn": 64500}, "AS64599 is not in PeeringDB")
	api := twoShared()
	fail(t, api, "common_exchanges", args{"asn": 64599, "other_asn": 64598},
		"AS64599 and AS64598 are not in PeeringDB")
	if !slices.Equal(api.requests, []string{"ports of pair", "networks"}) {
		t.Errorf("requests = %v", api.requests)
	}
}

func TestCommonExchangesRefusesOneNetworkTwice(t *testing.T) {
	api := twoShared()
	fail(t, api, "common_exchanges", args{"asn": 64500, "other_asn": 64500},
		"two different AS numbers", "network_exchanges")
	if len(api.requests) != 0 {
		t.Errorf("requests = %v", api.requests)
	}
}

func TestCommonExchangesArguments(t *testing.T) {
	fail(t, sample(), "common_exchanges", args{"asn": 64500}, "other_asn")
	for _, asn := range []int64{0, -1, 1 << 32} {
		fail(t, sample(), "common_exchanges", args{"asn": 64500, "other_asn": asn}, "other_asn", "imum")
		fail(t, sample(), "common_exchanges", args{"asn": asn, "other_asn": 64500}, "asn", "imum")
	}
}

func TestCommonExchangesPages(t *testing.T) {
	first := succeed[commonList](t, twoShared(), "common_exchanges",
		args{"asn": 64500, "other_asn": 64501, "limit": 1})
	if first.Total != 2 || !first.Truncated || first.NextOffset != 1 || len(first.Exchanges) != 1 || first.Exchanges[0].IXID != 4 {
		t.Fatalf("first = %+v", first)
	}
	rest := succeed[commonList](t, twoShared(), "common_exchanges",
		args{"asn": 64500, "other_asn": 64501, "limit": 1, "offset": first.NextOffset})
	if rest.Total != 2 || rest.Truncated || rest.NextOffset != 0 || len(rest.Exchanges) != 1 || rest.Exchanges[0].IXID != 9 {
		t.Errorf("rest = %+v", rest)
	}
}

func TestCommonExchangesIgnoresOtherNetworks(t *testing.T) {
	api := twoShared()
	api.unfiltered = true
	api.ports = append(api.ports, peeringdb.Port{IXID: 4, Name: "Alpha IX", ASN: 64502, IPv4: "192.0.2.50"})
	out := succeed[commonList](t, api, "common_exchanges", args{"asn": 64500, "other_asn": 64501})
	if out.Total != 2 || len(out.Exchanges[0].Ports) != 2 || len(out.Exchanges[0].OtherPorts) != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestCommonExchangesReportsAFailedExistenceCheck(t *testing.T) {
	api := twoShared()
	api.namesErr = peeringdb.ErrRateLimited
	fail(t, api, "common_exchanges", args{"asn": 64500, "other_asn": 64599}, "rate limit")
}
