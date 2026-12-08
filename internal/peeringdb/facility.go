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
	ids := make([]string, len(links))
	for i, link := range links {
		ids[i] = strconv.Itoa(link.CarrierID)
	}
	var carriers []Carrier
	for batch := range slices.Chunk(ids, idBatch) {
		query := url.Values{"id__in": {strings.Join(batch, ",")}, "fields": {"id,name"}}
		found, err := list[Carrier](ctx, c, "carrier", query)
		if err != nil {
			return nil, err
		}
		carriers = append(carriers, found...)
	}
	return carriers, nil
}
