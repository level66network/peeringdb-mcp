package tools_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
	"github.com/level66network/peeringdb-mcp/internal/tools"
)

type fakeAPI struct {
	err       error
	networks  map[uint32]peeringdb.Network
	ports     []peeringdb.Port
	presences []peeringdb.Presence
	exchanges []peeringdb.Exchange
	contacts  []peeringdb.Contact
	// facilities are all in PeeringDB, atFacility and carriers belong to
	// facility 4, facilityQuery holds the last facility search.
	facilities    []peeringdb.Facility
	atFacility    []peeringdb.Presence
	carriers      []peeringdb.Carrier
	facilityQuery peeringdb.FacilityQuery
	// netFacilities belong to AS64500, ixFacilities to exchange 1 and
	// atExchanges to facility 4.
	netFacilities []peeringdb.Presence
	ixFacilities  []peeringdb.IXLink
	atExchanges   []peeringdb.Exchange
	// asked holds the AS numbers of the last Networks call.
	asked []uint32
	// requests names the calls of Networks, PortsOfPair and FacilitiesOfPair.
	requests []string
	// namesErr fails only Networks, unfiltered makes the calls for a pair answer
	// with every entry.
	namesErr   error
	unfiltered bool
}

func (f *fakeAPI) Network(_ context.Context, asn uint32) (peeringdb.Network, error) {
	network, found := f.networks[asn]
	if f.err == nil && !found {
		return network, fmt.Errorf("peeringdb net: %w", peeringdb.ErrNotFound)
	}
	return network, f.err
}

func (f *fakeAPI) Networks(_ context.Context, asns []uint32) ([]peeringdb.Network, error) {
	f.asked = asns
	f.requests = append(f.requests, "networks")
	var found []peeringdb.Network
	for _, asn := range asns {
		if network, ok := f.networks[asn]; ok {
			found = append(found, network)
		}
	}
	return found, cmp.Or(f.namesErr, f.err)
}

func (f *fakeAPI) PortsByASN(_ context.Context, asn uint32) ([]peeringdb.Port, error) {
	return f.filter(func(p peeringdb.Port) bool { return p.ASN == asn }), f.err
}

func (f *fakeAPI) PortsOfPair(_ context.Context, asn, other uint32) ([]peeringdb.Port, error) {
	f.requests = append(f.requests, "ports of pair")
	keep := func(p peeringdb.Port) bool { return f.unfiltered || p.ASN == asn || p.ASN == other }
	return f.filter(keep), f.err
}

func (f *fakeAPI) FacilitiesOfPair(_ context.Context, asn, other uint32) ([]peeringdb.Presence, error) {
	f.requests = append(f.requests, "facilities of pair")
	var found []peeringdb.Presence
	for _, p := range f.presences {
		if f.unfiltered || p.ASN == asn || p.ASN == other {
			found = append(found, p)
		}
	}
	return found, f.err
}

func (f *fakeAPI) PortsByIX(_ context.Context, id int) ([]peeringdb.Port, error) {
	return f.filter(func(p peeringdb.Port) bool { return p.IXID == id }), f.err
}

func (f *fakeAPI) filter(keep func(peeringdb.Port) bool) []peeringdb.Port {
	var ports []peeringdb.Port
	for _, port := range f.ports {
		if keep(port) {
			ports = append(ports, port)
		}
	}
	return ports
}

func (f *fakeAPI) Exchange(_ context.Context, id int) (peeringdb.Exchange, error) {
	i := slices.IndexFunc(f.exchanges, func(e peeringdb.Exchange) bool { return e.ID == id })
	if f.err == nil && i < 0 {
		return peeringdb.Exchange{}, fmt.Errorf("peeringdb ix: %w", peeringdb.ErrNotFound)
	}
	if f.err != nil {
		return peeringdb.Exchange{}, f.err
	}
	return f.exchanges[i], nil
}

func (f *fakeAPI) SearchNetworks(_ context.Context, text string) ([]peeringdb.Network, error) {
	var found []peeringdb.Network
	for _, network := range f.networks {
		if contains(network.Name, text) {
			found = append(found, network)
		}
	}
	return found, f.err
}

func (f *fakeAPI) SearchExchanges(_ context.Context, text string) ([]peeringdb.Exchange, error) {
	var found []peeringdb.Exchange
	for _, exchange := range f.exchanges {
		if contains(exchange.Name, text) {
			found = append(found, exchange)
		}
	}
	return found, f.err
}

func (f *fakeAPI) Contacts(_ context.Context, id int) ([]peeringdb.Contact, error) {
	if id != 7 {
		return nil, f.err
	}
	return f.contacts, f.err
}

func (f *fakeAPI) Facilities(_ context.Context, query peeringdb.FacilityQuery) ([]peeringdb.Facility, error) {
	f.facilityQuery = query
	return slices.Clone(f.facilities), f.err
}

func (f *fakeAPI) Facility(_ context.Context, id int) (peeringdb.Facility, error) {
	i := slices.IndexFunc(f.facilities, func(x peeringdb.Facility) bool { return x.ID == id })
	if f.err == nil && i < 0 {
		return peeringdb.Facility{}, fmt.Errorf("peeringdb fac: %w", peeringdb.ErrNotFound)
	}
	if f.err != nil {
		return peeringdb.Facility{}, f.err
	}
	return f.facilities[i], nil
}

func (f *fakeAPI) NetworksAt(_ context.Context, id int) ([]peeringdb.Presence, error) {
	if id != 4 {
		return nil, f.err
	}
	return f.atFacility, f.err
}

func (f *fakeAPI) CarriersAt(_ context.Context, id int) ([]peeringdb.Carrier, error) {
	if id != 4 {
		return nil, f.err
	}
	return slices.Clone(f.carriers), f.err
}

func (f *fakeAPI) FacilitiesOfNetwork(_ context.Context, asn uint32) ([]peeringdb.Presence, error) {
	if asn != 64500 {
		return nil, f.err
	}
	return slices.Clone(f.netFacilities), f.err
}

func (f *fakeAPI) FacilitiesOfExchange(_ context.Context, id int) ([]peeringdb.IXLink, error) {
	if id != 1 {
		return nil, f.err
	}
	return slices.Clone(f.ixFacilities), f.err
}

func (f *fakeAPI) ExchangesAt(_ context.Context, id int) ([]peeringdb.Exchange, error) {
	if id != 4 {
		return nil, f.err
	}
	return slices.Clone(f.atExchanges), f.err
}

func contains(name, text string) bool {
	return strings.Contains(strings.ToLower(name), strings.ToLower(text))
}

func network(id int, asn uint32, name string) peeringdb.Network {
	return peeringdb.Network{ID: id, NetworkInfo: peeringdb.NetworkInfo{ASN: asn, Name: name}}
}

func exchange(id int, name, city string) peeringdb.Exchange {
	return peeringdb.Exchange{ID: id, ExchangeInfo: peeringdb.ExchangeInfo{Name: name, City: city, Country: "DE"}}
}

func sample() *fakeAPI {
	return &fakeAPI{
		networks: map[uint32]peeringdb.Network{
			64500: network(7, 64500, "Example Net"),
			64501: network(8, 64501, "Other Net"),
			64502: network(9, 64502, "Third Net"),
		},
		exchanges: []peeringdb.Exchange{
			exchange(1, "Example-IX Frankfurt", "Frankfurt"),
			exchange(2, "Example-IX Frankfurt Lab", "Frankfurt"),
			exchange(3, "Empty IX", "Berlin"),
		},
		ports: []peeringdb.Port{
			{IXID: 1, Name: "Example-IX Frankfurt", ASN: 64502, Speed: 1000},
			{IXID: 1, Name: "Example-IX Frankfurt", ASN: 64500, Speed: 400000, IPv4: "192.0.2.1", IPv6: "2001:db8::1", RouteServer: true, Operational: true},
			{IXID: 2, Name: "Example-IX Frankfurt Lab", ASN: 64500, Speed: 2500},
			{IXID: 1, Name: "Example-IX Frankfurt", ASN: 64500, Speed: 10000, IPv4: "192.0.2.2"},
			{IXID: 1, Name: "Example-IX Frankfurt", ASN: 64501, Speed: 100},
		},
		contacts: []peeringdb.Contact{
			{Role: "NOC", Name: "Operations", Email: "noc@example.net", Phone: "+1 555 0100"},
			{Role: "Abuse", Email: "abuse@example.net"},
		},
	}
}

func connect(t *testing.T, api tools.API, options tools.Options) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "server", Version: "0"}, nil)
	tools.Register(server, api, options)
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := server.Connect(context.Background(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(context.Background(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// call runs a tool and returns its text, and whether it is an error.
func call(t *testing.T, api tools.API, name string, arguments map[string]any) (string, bool) {
	t.Helper()
	result, err := connect(t, api, tools.Options{}).CallTool(context.Background(),
		&mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	return result.Content[0].(*mcp.TextContent).Text, result.IsError
}

func succeed[T any](t *testing.T, api tools.API, name string, arguments map[string]any) T {
	t.Helper()
	text, failed := call(t, api, name, arguments)
	if failed {
		t.Fatalf("%s: %s", name, text)
	}
	var out T
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func fail(t *testing.T, api tools.API, name string, arguments map[string]any, want ...string) {
	t.Helper()
	text, failed := call(t, api, name, arguments)
	if !failed {
		t.Fatalf("%s %v succeeded: %s", name, arguments, text)
	}
	for _, part := range want {
		if !strings.Contains(text, part) {
			t.Errorf("%s %v: %q lacks %q", name, arguments, text, part)
		}
	}
}

type args = map[string]any

// calls holds one valid call per tool.
var calls = map[string]args{
	"lookup_network":     {"asn": 64500},
	"network_exchanges":  {"asn": 64500},
	"common_exchanges":   {"asn": 64500, "other_asn": 64501},
	"common_facilities":  {"asn": 64500, "other_asn": 64501},
	"lookup_ix":          {"ix_id": 1},
	"ix_members":         {"name": "Empty IX"},
	"search":             {"text": "net"},
	"network_contacts":   {"asn": 64500},
	"search_facilities":  {"city": "Berlin"},
	"facility_presence":  {"fac_id": 4},
	"network_facilities": {"asn": 64500},
	"ix_facilities":      {"ix_id": 1},
}

func TestEveryToolIsListedAndReadOnly(t *testing.T) {
	result, err := connect(t, sample(), tools.Options{}).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range result.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked read-only", tool.Name)
		}
	}
	want := slices.Sorted(slices.Values(tools.Names))
	if !slices.Equal(slices.Sorted(slices.Values(names)), want) || len(want) != len(calls) {
		t.Errorf("tools = %v", names)
	}
}

func TestDisableContactsRemovesTool(t *testing.T) {
	result, err := connect(t, sample(), tools.Options{DisableContacts: true}).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 11 || slices.ContainsFunc(result.Tools, func(tool *mcp.Tool) bool { return tool.Name == "network_contacts" }) {
		t.Errorf("tools = %d", len(result.Tools))
	}
}

func TestNoKeyExplainsHowToSetIt(t *testing.T) {
	for name, arguments := range calls {
		api := &fakeAPI{err: fmt.Errorf("peeringdb: %w", peeringdb.ErrNoKey)}
		fail(t, api, name, arguments, "X-PeeringDB-API-Key", "PEERINGDB_API_KEY")
	}
}

func TestRateLimitedMessage(t *testing.T) {
	for name, arguments := range calls {
		api := &fakeAPI{err: fmt.Errorf("peeringdb: %w", peeringdb.ErrRateLimited)}
		fail(t, api, name, arguments, "rate limit", "try again")
	}
}

func TestRejectedKeyMessage(t *testing.T) {
	for name, arguments := range calls {
		api := &fakeAPI{err: fmt.Errorf("peeringdb: %w", peeringdb.ErrKeyRejected)}
		fail(t, api, name, arguments, "rejected the API key")
	}
}
