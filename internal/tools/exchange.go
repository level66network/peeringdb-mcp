package tools

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

const (
	maxCandidates = 10
	sortASN       = "asn"
	sortCapacity  = "capacity"
)

type ixInput struct {
	IXID int    `json:"ix_id,omitempty" jsonschema:"PeeringDB ID of the exchange, as search returns it; 0 or left out to use name"`
	Name string `json:"name,omitempty" jsonschema:"name of the exchange, ignored if ix_id is given"`
}

type ixOutput struct {
	IXID int `json:"ix_id"`
	peeringdb.ExchangeInfo
}

type membersInput struct {
	ixInput
	ASN    *uint32 `json:"asn,omitempty" jsonschema:"list only this network, given as a bare AS number: 64500, not AS64500"`
	Sort   string  `json:"sort,omitempty" jsonschema:"asn (default) or capacity: most port capacity at this exchange first"`
	Limit  int     `json:"limit,omitempty" jsonschema:"most members to list, 1-500, larger values are reduced to 500, default 100 (also for 0)"`
	Offset int     `json:"offset,omitempty" jsonschema:"members to skip: the next_offset of a cut answer; default 0"`
}

type membersOutput struct {
	IXID     int    `json:"ix_id"`
	Exchange string `json:"exchange,omitempty"`
	listPage
	Members []member `json:"members"`
}

type member struct {
	ASN  uint32 `json:"asn"`
	Name string `json:"name"`
	// Speed is in Mbit/s.
	Speed int           `json:"speed_total"`
	Ports []portDetails `json:"ports"`
}

func (h handlers) findExchange(ctx context.Context, name string) (peeringdb.Exchange, error) {
	var none peeringdb.Exchange
	name = strings.TrimSpace(name)
	if name == "" {
		return none, errors.New("give ix_id or name")
	}
	matches, err := h.api.SearchExchanges(ctx, name)
	if err != nil {
		return none, err
	}
	exact := slices.DeleteFunc(slices.Clone(matches), func(e peeringdb.Exchange) bool {
		return !strings.EqualFold(e.Name, name)
	})
	switch {
	case len(matches) == 0:
		return none, fmt.Errorf("no exchange matches %q; %s", name, spellingNote)
	case len(matches) == 1:
		return matches[0], nil
	case len(exact) == 1:
		return exact[0], nil
	}
	candidates := make([]string, 0, maxCandidates)
	for _, e := range matches[:min(len(matches), maxCandidates)] {
		candidates = append(candidates, fmt.Sprintf("ix_id %d: %s (%s, %s)", e.ID, e.Name, e.City, e.Country))
	}
	return none, fmt.Errorf("%d exchanges match %q, give the ix_id of one:\n%s",
		len(matches), name, strings.Join(candidates, "\n"))
}

func (h handlers) exchange(ctx context.Context, id int) (peeringdb.Exchange, error) {
	exchange, err := h.api.Exchange(ctx, id)
	if errors.Is(err, peeringdb.ErrNotFound) {
		return exchange, fmt.Errorf("exchange with ix_id %d is not in PeeringDB", id)
	}
	return exchange, err
}

func (h handlers) lookupIX(ctx context.Context, in ixInput) (ixOutput, error) {
	var found peeringdb.Exchange
	var err error
	if in.IXID > 0 {
		found, err = h.exchange(ctx, in.IXID)
	} else {
		found, err = h.findExchange(ctx, in.Name)
	}
	return ixOutput{IXID: found.ID, ExchangeInfo: found.ExchangeInfo}, err
}

// ports returns the ports of an exchange that must exist.
func (h handlers) ports(ctx context.Context, ixID int) ([]peeringdb.Port, error) {
	ports, err := h.api.PortsByIX(ctx, ixID)
	// Only an empty list leaves open whether the exchange exists.
	if err == nil && len(ports) == 0 {
		_, err = h.exchange(ctx, ixID)
	}
	return ports, err
}

// byASN groups ports by network. An AS number of zero keeps every network.
func byASN(ports []peeringdb.Port, only uint32) map[uint32][]portDetails {
	grouped := map[uint32][]portDetails{}
	for _, port := range ports {
		if only == 0 || port.ASN == only {
			grouped[port.ASN] = append(grouped[port.ASN], details(port))
		}
	}
	return grouped
}

func (h handlers) ixMembers(ctx context.Context, in membersInput) (membersOutput, error) {
	var none membersOutput
	// An AS number of zero, which the schema refuses, stands for none.
	var only uint32
	if in.ASN != nil {
		only = *in.ASN
	}
	out := membersOutput{IXID: in.IXID}
	if in.IXID == 0 {
		found, err := h.findExchange(ctx, in.Name)
		if err != nil {
			return none, err
		}
		out.IXID, out.Exchange = found.ID, found.Name
	}
	ports, err := h.ports(ctx, out.IXID)
	if err != nil {
		return none, err
	}
	grouped := byASN(ports, only)
	listed, shown := paginate(ordered(grouped, in.Sort), in.Offset,
		bounded(in.Limit, defaultLimit), ", or give asn for one network")
	out.listPage = shown
	out.Members, err = h.members(ctx, listed, grouped)
	return out, err
}

// ordered lists the networks by AS number, or by capacity, largest first.
func ordered(ports map[uint32][]portDetails, by string) []uint32 {
	asns := slices.Sorted(maps.Keys(ports))
	if by == sortCapacity {
		slices.SortStableFunc(asns, func(a, b uint32) int { return cmp.Compare(capacity(ports[b]), capacity(ports[a])) })
	}
	return asns
}

func capacity(ports []portDetails) int {
	total := 0
	for _, port := range ports {
		total += port.Speed
	}
	return total
}

func (h handlers) members(ctx context.Context, asns []uint32, ports map[uint32][]portDetails) ([]member, error) {
	names, err := h.names(ctx, asns)
	if err != nil {
		return nil, err
	}
	members := make([]member, len(asns))
	for i, asn := range asns {
		members[i] = member{ASN: asn, Name: names[asn], Speed: capacity(ports[asn]), Ports: ports[asn]}
	}
	return members, nil
}
