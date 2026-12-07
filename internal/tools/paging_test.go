package tools_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type paged struct {
	Total      int    `json:"total"`
	Truncated  bool   `json:"truncated"`
	NextOffset int    `json:"next_offset"`
	Note       string `json:"note"`
	Ports      []struct {
		IXID int `json:"ix_id"`
	} `json:"ports"`
	Members []struct {
		ASN uint32 `json:"asn"`
	} `json:"members"`
}

// manyPorts gives AS64500 a port at each of n exchanges, and exchange 1 a port
// of each of n networks.
func manyPorts(n int) *fakeAPI {
	api := sample()
	api.ports = nil
	for i := range n {
		api.ports = append(api.ports,
			peeringdb.Port{IXID: i + 10, ASN: 64500},
			peeringdb.Port{IXID: 1, ASN: uint32(i + 1)})
	}
	return api
}

func TestNetworkExchangesPagesThroughEveryPort(t *testing.T) {
	api := manyPorts(1100)
	var ids []int
	for offset, calls := 0, 0; calls == 0 || offset > 0; calls++ {
		out := succeed[paged](t, api, "network_exchanges", args{"asn": 64500, "limit": 500, "offset": offset})
		if out.Total != 1100 || out.Truncated != (out.NextOffset > 0) || calls > 2 {
			t.Fatalf("offset %d: %+v", offset, out.NextOffset)
		}
		for _, port := range out.Ports {
			ids = append(ids, port.IXID)
		}
		offset = out.NextOffset
	}
	if len(ids) != 1100 || ids[0] != 10 || ids[1099] != 1109 || !slices.IsSorted(ids) {
		t.Errorf("%d ports listed", len(ids))
	}
}

func TestIXMembersPageAsksOnlyForItsNames(t *testing.T) {
	api := manyPorts(5)
	out := succeed[paged](t, api, "ix_members", args{"ix_id": 1, "limit": 2, "offset": 2})
	if out.Total != 5 || !out.Truncated || out.NextOffset != 4 || len(out.Members) != 2 || out.Members[0].ASN != 3 {
		t.Fatalf("out = %+v", out)
	}
	if !slices.Equal(api.asked, []uint32{3, 4}) {
		t.Errorf("names asked for %v", api.asked)
	}
	out = succeed[paged](t, api, "ix_members", args{"ix_id": 1, "limit": 2, "offset": 4})
	if out.Total != 5 || out.Truncated || out.NextOffset != 0 || out.Note != "" || len(out.Members) != 1 {
		t.Errorf("last page = %+v", out)
	}
}

func TestCutListSaysHowToGetTheRest(t *testing.T) {
	for name, test := range map[string]struct {
		arguments args
		parts     []string
	}{
		"network_exchanges": {args{"asn": 64500, "limit": 2}, []string{"3 more", "offset 2"}},
		"ix_members":        {args{"ix_id": 1, "limit": 2}, []string{"3 more", "offset 2", "asn"}},
		"search":            {args{"text": "net", "limit": 2}, []string{"longer text", "kind", "limit"}},
	} {
		api := manyPorts(5)
		out := succeed[paged](t, api, name, test.arguments)
		for _, part := range test.parts {
			if !strings.Contains(out.Note, part) {
				t.Errorf("%s: note %q lacks %q", name, out.Note, part)
			}
		}
	}
	api := sample()
	api.contacts = make([]peeringdb.Contact, 501)
	if out := succeed[paged](t, api, "network_contacts", args{"asn": 64500}); !strings.Contains(out.Note, "role") {
		t.Errorf("contacts: note %q", out.Note)
	}
}

func TestOffsetPastTheEnd(t *testing.T) {
	for name, arguments := range map[string]args{
		"network_exchanges": {"asn": 64500, "offset": 5},
		"ix_members":        {"ix_id": 1, "offset": 5000000000},
	} {
		api := manyPorts(5)
		out := succeed[paged](t, api, name, arguments)
		if out.Total != 5 || out.Truncated || len(out.Ports)+len(out.Members) != 0 || len(api.asked) != 0 ||
			!strings.Contains(out.Note, "past the last of 5") {
			t.Errorf("%s: %+v", name, out)
		}
		fail(t, api, name, args{"asn": 64500, "ix_id": 1, "offset": -1}, "offset")
	}
}

func TestCompleteListHasNoNote(t *testing.T) {
	for _, name := range []string{"network_exchanges", "ix_members"} {
		out := succeed[map[string]any](t, sample(), name, map[string]args{
			"network_exchanges": {"asn": 64500}, "ix_members": {"ix_id": 1},
		}[name])
		if _, found := out["note"]; found {
			t.Errorf("%s: %v", name, out)
		}
		if _, found := out["next_offset"]; found {
			t.Errorf("%s: %v", name, out)
		}
	}
}
