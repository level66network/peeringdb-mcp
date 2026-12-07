package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type pairInput struct {
	ASN      uint32 `json:"asn" jsonschema:"AS number of one network as a bare number: 64500, not AS64500"`
	OtherASN uint32 `json:"other_asn" jsonschema:"AS number of the other network as a bare number: 64500, not AS64500"`
}

type pairOutput struct {
	ASN      uint32 `json:"asn"`
	OtherASN uint32 `json:"other_asn"`
	listPage
}

// distinct refuses one network given twice. hint is added to the error.
func (in pairInput) distinct(hint string) error {
	if in.ASN == in.OtherASN {
		return errors.New("asn and other_asn are the same; give two different AS numbers" + hint)
	}
	return nil
}

func (in pairInput) output(shown listPage) pairOutput {
	return pairOutput{ASN: in.ASN, OtherASN: in.OtherASN, listPage: shown}
}

// unlisted returns those of the AS numbers that no item belongs to.
func unlisted[T any](items []T, asnOf func(T) uint32, asns ...uint32) []uint32 {
	return slices.DeleteFunc(asns, func(asn uint32) bool {
		return slices.ContainsFunc(items, func(item T) bool { return asnOf(item) == asn })
	})
}

// requireNetworks asks once whether the networks are in PeeringDB, and names
// those that are not.
func (h handlers) requireNetworks(ctx context.Context, asns []uint32) error {
	if len(asns) == 0 {
		return nil
	}
	found, err := h.api.Networks(ctx, slices.Sorted(slices.Values(asns)))
	if err != nil {
		return err
	}
	unknown := unlisted(found, func(n peeringdb.Network) uint32 { return n.ASN }, slices.Clone(asns)...)
	switch len(unknown) {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("AS%d is not in PeeringDB", unknown[0])
	}
	return fmt.Errorf("AS%d and AS%d are not in PeeringDB", unknown[0], unknown[1])
}
