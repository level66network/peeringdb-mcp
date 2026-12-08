// Package tools exposes PeeringDB as MCP tools.
package tools

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type API interface {
	Network(ctx context.Context, asn uint32) (peeringdb.Network, error)
	Networks(ctx context.Context, asns []uint32) ([]peeringdb.Network, error)
	PortsByASN(ctx context.Context, asn uint32) ([]peeringdb.Port, error)
	PortsOfPair(ctx context.Context, asn, other uint32) ([]peeringdb.Port, error)
	PortsByIX(ctx context.Context, ixID int) ([]peeringdb.Port, error)
	FacilitiesOfPair(ctx context.Context, asn, other uint32) ([]peeringdb.Presence, error)
	Exchange(ctx context.Context, id int) (peeringdb.Exchange, error)
	SearchNetworks(ctx context.Context, text string) ([]peeringdb.Network, error)
	SearchExchanges(ctx context.Context, text string) ([]peeringdb.Exchange, error)
	Contacts(ctx context.Context, netID int) ([]peeringdb.Contact, error)
	Facilities(ctx context.Context, query peeringdb.FacilityQuery) ([]peeringdb.Facility, error)
	Facility(ctx context.Context, id int) (peeringdb.Facility, error)
	NetworksAt(ctx context.Context, facID int) ([]peeringdb.Presence, error)
	CarriersAt(ctx context.Context, facID int) ([]peeringdb.Carrier, error)
	ExchangesAt(ctx context.Context, facID int) ([]peeringdb.Exchange, error)
	FacilitiesOfNetwork(ctx context.Context, asn uint32) ([]peeringdb.Presence, error)
	FacilitiesOfExchange(ctx context.Context, ixID int) ([]peeringdb.IXLink, error)
}

type Options struct {
	DisableContacts bool
}

var Names = []string{
	"lookup_network", "network_exchanges", "common_exchanges", "common_facilities", "lookup_ix", "ix_members",
	"search", "search_facilities", "facility_presence", "network_facilities", "ix_facilities",
	"network_contacts",
}

const (
	defaultLimit = 100
	searchLimit  = 20
	maxLimit     = 500
)

type handlers struct{ api API }

func Register(server *mcp.Server, api API, options Options) {
	h := handlers{api: api}
	server.AddReceivingMiddleware(normalizeKind)
	add(server, "lookup_network",
		"One network in PeeringDB by AS number: name, type, website, peering policy, recommended IPv4 and IPv6 "+
			"prefix limits, AS-SET, traffic level and ratio, peering requirements, number of exchanges and facilities, "+
			"and when the data last changed. If you only have a name, use search first. "+
			"For its exchange connections use network_exchanges.",
		h.lookupNetwork)
	add(server, "network_exchanges",
		"The internet exchanges one network is connected to according to PeeringDB, with port speed, peering IP "+
			"addresses and whether it peers with the route server, one entry per port. A cut list gives next_offset; "+
			"pass it as offset for the rest. For the exchanges two networks share use common_exchanges. "+
			"For the networks at one exchange use ix_members.",
		h.networkExchanges)
	addPairTools(server, h)
	add(server, "lookup_ix",
		"One internet exchange in PeeringDB by ix_id or name: name, long name, city, country, website and number "+
			"of member networks. To find exchanges by part of a name use search; to list the members use ix_members.",
		h.lookupIX)
	add(server, "ix_members",
		"The networks connected to one internet exchange according to PeeringDB, with their port speeds and "+
			"peering IP addresses. Give asn to check one network at this exchange; for all exchanges of a network "+
			"use network_exchanges. A cut list gives next_offset; pass it as offset for the rest. "+
			"For only the member count use lookup_ix. For the largest members first, by port capacity at this "+
			"exchange, give sort capacity.",
		h.ixMembers)
	add(server, "search",
		"Search PeeringDB for networks and internet exchanges by name, to get their AS number or ix_id. "+
			"With an AS number or ix_id already known use lookup_network or lookup_ix.",
		h.search)
	addFacilityTools(server, h)
	if !options.DisableContacts {
		add(server, "network_contacts",
			"The contacts of a network that PeeringDB shows to your API key, by AS number: who to reach for "+
				"operations, peering or abuse. For the network's other data use lookup_network.",
			h.networkContacts)
	}
}

// addFacilityTools registers the tools about one data centre or a place.
func addFacilityTools(server *mcp.Server, h handlers) {
	add(server, "search_facilities",
		"Facilities (data centres) in PeeringDB by name, city or country, those with the most networks first, "+
			"with the number of networks, carriers and internet exchanges at each. Use it to find the important "+
			"data centres of a place or to get a fac_id for facility_presence. "+
			"A cut list gives next_offset; pass it as offset for the rest.",
		h.searchFacilities)
	add(server, "facility_presence",
		"Who is present at one facility according to PeeringDB, by fac_id: all carriers (fibre and transport "+
			"providers), all internet exchanges and the networks, by AS number. Get the fac_id from search_facilities; for the facilities "+
			"two networks share use common_facilities. A cut list of networks gives next_offset; pass it as "+
			"offset for the rest.",
		h.facilityPresence)
	add(server, "network_facilities",
		"The facilities (data centres) one network is listed as present in, according to PeeringDB, by AS number. "+
			"For those two networks share use common_facilities; for its exchange ports use network_exchanges. "+
			"A cut list gives next_offset; pass it as offset for the rest.",
		h.networkFacilities)
	add(server, "ix_facilities",
		"The facilities (data centres) where one internet exchange is present according to PeeringDB, by ix_id or "+
			"name: where you can connect to it. For its members use ix_members; for what else is in one of these "+
			"facilities use facility_presence. A cut list gives next_offset; pass it as offset for the rest.",
		h.ixFacilities)
}

// addPairTools registers the tools that compare two networks.
func addPairTools(server *mcp.Server, h handlers) {
	add(server, "common_exchanges",
		"The internet exchanges where two networks both have ports according to PeeringDB, by their AS numbers, "+
			"with the ports of each network. Use it for where two networks meet, instead of comparing two lists; "+
			"for all exchanges of one network use network_exchanges, for shared data centres common_facilities. "+
			"A cut list gives next_offset; pass it as offset for the rest.",
		h.commonExchanges)
	add(server, "common_facilities",
		"The facilities (data centres) where two networks are both listed as present in PeeringDB, by their AS "+
			"numbers: where they could cross-connect, not whether they are connected. Use it for private "+
			"interconnection in a building; for the internet exchanges where both have ports use common_exchanges. "+
			"A cut list gives next_offset; pass it as offset for the rest.",
		h.commonFacilities)
}

func add[In, Out any](server *mcp.Server, name, description string, handler func(context.Context, In) (Out, error)) {
	tool := &mcp.Tool{
		Name:        name,
		Description: description,
		InputSchema: inputSchema[In](),
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}
	mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		out, err := handler(ctx, in)
		return nil, out, explain(err)
	})
}

func explain(err error) error {
	switch {
	case errors.Is(err, peeringdb.ErrNoKey):
		return errors.New("no PeeringDB API key. Create one in your profile on https://www.peeringdb.com " +
			"(read-only is recommended), then send it in the X-PeeringDB-API-Key header (HTTP) " +
			"or set PEERINGDB_API_KEY (stdio)")
	case errors.Is(err, peeringdb.ErrKeyRejected):
		return errors.New("PeeringDB rejected the API key. Check that it is complete and still active")
	case errors.Is(err, peeringdb.ErrRateLimited):
		return errors.New("PeeringDB rate limit reached, try again in a minute")
	}
	return err
}

// bounded applies the default and the largest limit. The schema refuses negative
// ones.
func bounded(limit, fallback int) int {
	if limit == 0 {
		return fallback
	}
	return min(limit, maxLimit)
}

type page struct {
	Total     int  `json:"total"`
	Truncated bool `json:"truncated"`
}

// cut never returns nil, which would not match the output schema.
func cut[T any](items []T, limit int) ([]T, page) {
	listed := items[:min(len(items), limit)]
	return append([]T{}, listed...), page{Total: len(items), Truncated: len(items) > limit}
}
