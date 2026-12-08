package peeringdb

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// FacilityQuery filters facilities. Empty fields are not filtered on.
type FacilityQuery struct {
	Name    string
	City    string
	Country string
}

func (c *Client) Facilities(ctx context.Context, wanted FacilityQuery) ([]Facility, error) {
	query := url.Values{"fields": {"id,name,city,country,net_count,carrier_count,ix_count"}}
	for filter, value := range map[string]string{
		"name_search": wanted.Name, "city__contains": wanted.City, "country": wanted.Country,
	} {
		if value != "" {
			query.Set(filter, value)
		}
	}
	return list[Facility](ctx, c, "fac", query)
}

func (c *Client) Facility(ctx context.Context, id int) (Facility, error) {
	return one[Facility](ctx, c, "fac", url.Values{"id": {strconv.Itoa(id)}})
}

// NetworksAt lists the presences at a facility, with only the AS number.
func (c *Client) NetworksAt(ctx context.Context, facID int) ([]Presence, error) {
	query := url.Values{"fac_id": {strconv.Itoa(facID)}, "fields": {"local_asn"}}
	return list[Presence](ctx, c, "netfac", query)
}

// CarriersAt lists the carriers at a facility. PeeringDB links them by ID only,
// so their names take further requests.
func (c *Client) CarriersAt(ctx context.Context, facID int) ([]Carrier, error) {
	query := url.Values{"fac_id": {strconv.Itoa(facID)}, "fields": {"carrier_id"}}
	links, err := list[struct {
		CarrierID int `json:"carrier_id"`
	}](ctx, c, "carrierfac", query)
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(links))
	for i, link := range links {
		ids[i] = link.CarrierID
	}
	return byID[Carrier](ctx, c, "carrier", ids, "id,name")
}

// FacilitiesOfNetwork lists the facilities a network is present in.
func (c *Client) FacilitiesOfNetwork(ctx context.Context, asn uint32) ([]Presence, error) {
	query := url.Values{"net__asn": {strconv.FormatUint(uint64(asn), 10)}, "fields": {"fac_id,name,city,country"}}
	return list[Presence](ctx, c, "netfac", query)
}

func (c *Client) FacilitiesOfExchange(ctx context.Context, ixID int) ([]IXLink, error) {
	return list[IXLink](ctx, c, "ixfac", url.Values{"ix_id": {strconv.Itoa(ixID)}})
}

// ExchangesAt lists the exchanges in a facility. PeeringDB links them by ID only,
// so their names take further requests.
func (c *Client) ExchangesAt(ctx context.Context, facID int) ([]Exchange, error) {
	links, err := list[IXLink](ctx, c, "ixfac", url.Values{"fac_id": {strconv.Itoa(facID)}})
	if err != nil {
		return nil, err
	}
	ids := make([]int, len(links))
	for i, link := range links {
		ids[i] = link.IXID
	}
	return byID[Exchange](ctx, c, "ix", ids, "id,name,city,country")
}

// byID fetches the objects with these IDs, in batches.
func byID[T any](ctx context.Context, c *Client, resource string, ids []int, fields string) ([]T, error) {
	var all []T
	for batch := range slices.Chunk(ids, idBatch) {
		numbers := make([]string, len(batch))
		for i, id := range batch {
			numbers[i] = strconv.Itoa(id)
		}
		query := url.Values{"id__in": {strings.Join(numbers, ",")}, "fields": {fields}}
		found, err := list[T](ctx, c, resource, query)
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	return all, nil
}
