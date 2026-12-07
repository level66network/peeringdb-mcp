package tools_test

import (
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type portList struct {
	ASN       uint32 `json:"asn"`
	Total     int    `json:"total"`
	Truncated bool   `json:"truncated"`
	Ports     []struct {
		IXID        int    `json:"ix_id"`
		Exchange    string `json:"exchange"`
		Speed       int    `json:"speed"`
		SpeedText   string `json:"speed_text"`
		IPv4        string `json:"ipv4"`
		IPv6        string `json:"ipv6"`
		RouteServer bool   `json:"route_server"`
		Operational bool   `json:"operational"`
	} `json:"ports"`
}

func TestLookupNetwork(t *testing.T) {
	api := sample()
	out := succeed[map[string]any](t, api, "lookup_network", args{"asn": 64500})
	if out["name"] != "Example Net" || out["asn"] != float64(64500) {
		t.Errorf("out = %v", out)
	}
	if _, found := out["id"]; found {
		t.Error("the internal ID is listed")
	}
}

func TestUnknownASN(t *testing.T) {
	for _, name := range []string{"lookup_network", "network_exchanges", "network_contacts"} {
		fail(t, sample(), name, args{"asn": 64599}, "AS64599 is not in PeeringDB")
	}
}

func TestRejectsASNZero(t *testing.T) {
	for _, name := range []string{"lookup_network", "network_exchanges", "network_contacts"} {
		for _, asn := range []int64{0, -1, 1 << 32} {
			fail(t, sample(), name, args{"asn": asn}, "asn", "imum")
		}
	}
	fail(t, sample(), "ix_members", args{"ix_id": 1, "asn": 0}, "asn", "minimum")
}

func TestNetworkExchanges(t *testing.T) {
	out := succeed[portList](t, sample(), "network_exchanges", args{"asn": 64500})
	if out.ASN != 64500 || out.Total != 3 || out.Truncated || len(out.Ports) != 3 {
		t.Fatalf("out = %+v", out)
	}
	first := out.Ports[0]
	if first.IXID != 1 || first.Exchange != "Example-IX Frankfurt" || first.Speed != 400000 || first.SpeedText != "400G" ||
		first.IPv4 != "192.0.2.1" || first.IPv6 != "2001:db8::1" || !first.RouteServer || !first.Operational {
		t.Errorf("first = %+v", first)
	}
	if out.Ports[1].SpeedText != "10G" || out.Ports[2].SpeedText != "2.5G" {
		t.Errorf("ports = %+v", out.Ports)
	}
}

func TestNetworkExchangesLimit(t *testing.T) {
	out := succeed[portList](t, sample(), "network_exchanges", args{"asn": 64500, "limit": 1})
	if out.Total != 3 || !out.Truncated || len(out.Ports) != 1 {
		t.Errorf("out = %+v", out)
	}
	fail(t, sample(), "network_exchanges", args{"asn": 64500, "limit": -1}, "limit")
}

func TestLimitIsCapped(t *testing.T) {
	api := sample()
	api.ports = make([]peeringdb.Port, 600)
	for i := range api.ports {
		api.ports[i] = peeringdb.Port{IXID: i, ASN: 64500}
	}
	for limit, want := range map[int]int{0: 100, 9999: 500} {
		out := succeed[portList](t, api, "network_exchanges", args{"asn": 64500, "limit": limit})
		if out.Total != 600 || len(out.Ports) != want || !out.Truncated {
			t.Errorf("limit %d: total %d, listed %d", limit, out.Total, len(out.Ports))
		}
	}
}

func TestNetworkWithoutExchanges(t *testing.T) {
	api := sample()
	api.ports = nil
	out := succeed[portList](t, api, "network_exchanges", args{"asn": 64500})
	if out.Total != 0 || out.Ports == nil {
		t.Errorf("out = %+v", out)
	}
}
