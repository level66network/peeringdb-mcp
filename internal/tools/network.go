package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type networkInput struct {
	ASN uint32 `json:"asn" jsonschema:"AS number of the network as a bare number: 64500, not AS64500"`
}

type exchangesInput struct {
	ASN    uint32 `json:"asn" jsonschema:"AS number of the network as a bare number: 64500, not AS64500"`
	Limit  int    `json:"limit,omitempty" jsonschema:"most ports to list, 1-500, larger values are reduced to 500, default 100 (also for 0)"`
	Offset int    `json:"offset,omitempty" jsonschema:"ports to skip: the next_offset of a cut answer; default 0"`
}

type exchangesOutput struct {
	ASN uint32 `json:"asn"`
	listPage
	Ports []exchangePort `json:"ports"`
}

type exchangePort struct {
	IXID     int    `json:"ix_id"`
	Exchange string `json:"exchange"`
	portDetails
}

type portDetails struct {
	Speed       int    `json:"speed" jsonschema:"in Mbit/s"`
	SpeedText   string `json:"speed_text"`
	IPv4        string `json:"ipv4"`
	IPv6        string `json:"ipv6"`
	RouteServer bool   `json:"route_server"`
	Operational bool   `json:"operational"`
}

func details(port peeringdb.Port) portDetails {
	return portDetails{
		Speed: port.Speed, SpeedText: speedText(port.Speed), IPv4: port.IPv4, IPv6: port.IPv6,
		RouteServer: port.RouteServer, Operational: port.Operational,
	}
}

func speedText(mbits int) string {
	value, unit := float64(mbits), "M"
	switch {
	case mbits <= 0:
		return ""
	case mbits >= 1_000_000:
		value, unit = value/1_000_000, "T"
	case mbits >= 1000:
		value, unit = value/1000, "G"
	}
	return strconv.FormatFloat(value, 'f', -1, 64) + unit
}

func (h handlers) network(ctx context.Context, asn uint32) (peeringdb.Network, error) {
	network, err := h.api.Network(ctx, asn)
	if errors.Is(err, peeringdb.ErrNotFound) {
		return network, fmt.Errorf("AS%d is not in PeeringDB", asn)
	}
	return network, err
}

func (h handlers) lookupNetwork(ctx context.Context, in networkInput) (peeringdb.NetworkInfo, error) {
	network, err := h.network(ctx, in.ASN)
	info := network.NetworkInfo
	info.Types = append([]string{}, info.Types...)
	return info, err
}

// portsByName sorts by exchange name and keeps the order of PeeringDB among the
// ports of one exchange.
func portsByName(ports []peeringdb.Port) []peeringdb.Port {
	return slices.SortedStableFunc(slices.Values(ports), func(a, b peeringdb.Port) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.IXID, b.IXID))
	})
}

func (h handlers) networkExchanges(ctx context.Context, in exchangesInput) (exchangesOutput, error) {
	var none exchangesOutput
	ports, err := h.api.PortsByASN(ctx, in.ASN)
	if err != nil {
		return none, err
	}
	// Only an empty list leaves open whether the network exists.
	if len(ports) == 0 {
		if _, err := h.network(ctx, in.ASN); err != nil {
			return none, err
		}
	}
	listed, shown := paginate(portsByName(ports), in.Offset, bounded(in.Limit, defaultLimit), "")
	out := exchangesOutput{ASN: in.ASN, listPage: shown, Ports: make([]exchangePort, len(listed))}
	for i, port := range listed {
		out.Ports[i] = exchangePort{IXID: port.IXID, Exchange: port.Name, portDetails: details(port)}
	}
	return out, nil
}
