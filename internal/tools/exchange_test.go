package tools_test

import (
	"slices"
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type memberList struct {
	IXID      int    `json:"ix_id"`
	Exchange  string `json:"exchange"`
	Total     int    `json:"total"`
	Truncated bool   `json:"truncated"`
	Members   []struct {
		ASN   uint32 `json:"asn"`
		Name  string `json:"name"`
		Ports []struct {
			SpeedText string `json:"speed_text"`
			IPv4      string `json:"ipv4"`
		} `json:"ports"`
	} `json:"members"`
}

func TestLookupIX(t *testing.T) {
	for want, arguments := range map[string]args{
		"Example-IX Frankfurt":     {"ix_id": 1},
		"Example-IX Frankfurt Lab": {"name": "example-ix frankfurt lab"},
		"Empty IX":                 {"name": "Empty"},
	} {
		out := succeed[map[string]any](t, sample(), "lookup_ix", arguments)
		if out["name"] != want || out["country"] != "DE" {
			t.Errorf("%v: %v", arguments, out)
		}
	}
	out := succeed[map[string]any](t, sample(), "lookup_ix", args{"name": "example-ix frankfurt"})
	if out["ix_id"] != float64(1) || out["city"] != "Frankfurt" {
		t.Errorf("exact name among several matches: %v", out)
	}
	fail(t, sample(), "lookup_ix", args{}, "ix_id or name")
	fail(t, sample(), "lookup_ix", args{"name": "  "}, "ix_id or name")
	fail(t, sample(), "lookup_ix", args{"ix_id": 99}, "ix_id 99 is not in PeeringDB")
	fail(t, sample(), "lookup_ix", args{"name": "nowhere"}, "no exchange matches", "hyphens")
}

func TestIXIDWinsOverName(t *testing.T) {
	for _, name := range []string{"lookup_ix", "ix_members"} {
		out := succeed[map[string]any](t, sample(), name, args{"ix_id": 3, "name": "Example-IX Frankfurt"})
		if out["ix_id"] != float64(3) {
			t.Errorf("%s: %v", name, out)
		}
	}
}

func TestIXByNameAmbiguousListsCandidates(t *testing.T) {
	fail(t, sample(), "lookup_ix", args{"name": "Example-IX"},
		"ix_id 1: Example-IX Frankfurt (Frankfurt, DE)", "ix_id 2: Example-IX Frankfurt Lab")
	api := sample()
	api.exchanges = nil
	for id := range 15 {
		api.exchanges = append(api.exchanges, exchange(id+1, "Same IX", "Berlin"))
	}
	text, _ := call(t, api, "ix_members", args{"name": "Same IX"})
	if want := "ix_id 10:"; !contains(text, want) || contains(text, "ix_id 11:") || !contains(text, "15 exchanges") {
		t.Errorf("text = %s", text)
	}
}

func TestIXMembersGroupsPortsAndTruncates(t *testing.T) {
	api := sample()
	out := succeed[memberList](t, api, "ix_members", args{"ix_id": 1, "limit": 2})
	if out.IXID != 1 || out.Total != 3 || !out.Truncated || len(out.Members) != 2 {
		t.Fatalf("out = %+v", out)
	}
	first := out.Members[0]
	if first.ASN != 64500 || first.Name != "Example Net" || len(first.Ports) != 2 || out.Members[1].ASN != 64501 {
		t.Errorf("members = %+v", out.Members)
	}
	if first.Ports[0].SpeedText != "400G" || first.Ports[1].IPv4 != "192.0.2.2" {
		t.Errorf("ports = %+v", first.Ports)
	}
	if !slices.Equal(api.asked, []uint32{64500, 64501}) {
		t.Errorf("names asked for %v", api.asked)
	}
}

func TestLargeExchangeIsBounded(t *testing.T) {
	api := sample()
	api.ports = nil
	for asn := range 1200 {
		api.ports = append(api.ports, peeringdb.Port{IXID: 1, ASN: uint32(asn + 1)})
	}
	out := succeed[memberList](t, api, "ix_members", args{"ix_id": 1})
	if out.Total != 1200 || !out.Truncated || len(out.Members) != 100 || len(api.asked) != 100 {
		t.Errorf("total %d, listed %d, names %d", out.Total, len(out.Members), len(api.asked))
	}
}

func TestIXMembersFilterByASN(t *testing.T) {
	out := succeed[memberList](t, sample(), "ix_members", args{"name": "Example-IX Frankfurt", "asn": 64501})
	if out.Total != 1 || out.Truncated || out.Exchange != "Example-IX Frankfurt" || out.Members[0].ASN != 64501 {
		t.Errorf("out = %+v", out)
	}
	out = succeed[memberList](t, sample(), "ix_members", args{"ix_id": 1, "asn": 64599})
	if out.Total != 0 || out.Members == nil {
		t.Errorf("absent member: %+v", out)
	}
}

func TestIXWithoutMembers(t *testing.T) {
	if out := succeed[memberList](t, sample(), "ix_members", args{"ix_id": 3}); out.Total != 0 || out.Members == nil {
		t.Errorf("out = %+v", out)
	}
	fail(t, sample(), "ix_members", args{"ix_id": 99}, "ix_id 99 is not in PeeringDB")
}
