package tools

import (
	"context"
	"slices"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type commonInput struct {
	pairInput
	Limit  int `json:"limit,omitempty" jsonschema:"most exchanges to list, 1-500, larger values are reduced to 500, default 100 (also for 0)"`
	Offset int `json:"offset,omitempty" jsonschema:"exchanges to skip: the next_offset of a cut answer; default 0"`
}

type commonOutput struct {
	pairOutput
	Exchanges []commonExchange `json:"exchanges"`
}

type commonExchange struct {
	IXID       int           `json:"ix_id"`
	Name       string        `json:"name"`
	Ports      []portDetails `json:"ports" jsonschema:"ports of asn"`
	OtherPorts []portDetails `json:"other_ports" jsonschema:"ports of other_asn"`
}

func (h handlers) commonExchanges(ctx context.Context, in commonInput) (commonOutput, error) {
	var none commonOutput
	if err := in.distinct(", or use network_exchanges for one network"); err != nil {
		return none, err
	}
	ports, err := h.api.PortsOfPair(ctx, in.ASN, in.OtherASN)
	if err != nil {
		return none, err
	}
	portASN := func(p peeringdb.Port) uint32 { return p.ASN }
	if err := h.requireNetworks(ctx, unlisted(ports, portASN, in.ASN, in.OtherASN)); err != nil {
		return none, err
	}
	shared := sharedExchanges(ports, in.ASN, in.OtherASN)
	listed, shown := paginate(shared, in.Offset, bounded(in.Limit, defaultLimit), "")
	return commonOutput{pairOutput: in.output(shown), Exchanges: listed}, nil
}

// sharedExchanges lists the exchanges where both networks have a port, in the
// order of portsByName.
func sharedExchanges(ports []peeringdb.Port, asn, other uint32) []commonExchange {
	var exchanges []commonExchange
	index := map[int]int{}
	for _, port := range portsByName(ports) {
		if port.ASN != asn && port.ASN != other {
			continue
		}
		i, found := index[port.IXID]
		if !found {
			i, index[port.IXID] = len(exchanges), len(exchanges)
			exchanges = append(exchanges, commonExchange{IXID: port.IXID, Name: port.Name})
		}
		if port.ASN == asn {
			exchanges[i].Ports = append(exchanges[i].Ports, details(port))
		} else {
			exchanges[i].OtherPorts = append(exchanges[i].OtherPorts, details(port))
		}
	}
	return slices.DeleteFunc(exchanges, func(e commonExchange) bool {
		return len(e.Ports) == 0 || len(e.OtherPorts) == 0
	})
}
