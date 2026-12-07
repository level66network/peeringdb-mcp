package tools

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

type contactsInput struct {
	ASN  uint32 `json:"asn" jsonschema:"AS number of the network as a bare number: 64500, not AS64500"`
	Role string `json:"role,omitempty" jsonschema:"only this role, in any case: Abuse, Maintenance, Policy, Technical, NOC, Public Relations or Sales"`
}

type contactsOutput struct {
	ASN uint32 `json:"asn"`
	page
	Contacts []peeringdb.Contact `json:"contacts"`
	Note     string              `json:"note,omitempty"`
}

func (h handlers) networkContacts(ctx context.Context, in contactsInput) (contactsOutput, error) {
	var none contactsOutput
	network, err := h.network(ctx, in.ASN)
	if err != nil {
		return none, err
	}
	contacts, err := h.api.Contacts(ctx, network.ID)
	if err != nil {
		return none, err
	}
	role := strings.TrimSpace(in.Role)
	matching := slices.DeleteFunc(slices.Clone(contacts), func(c peeringdb.Contact) bool {
		return role != "" && !strings.EqualFold(c.Role, role)
	})
	listed, shown := cut(matching, maxLimit)
	out := contactsOutput{ASN: in.ASN, page: shown, Contacts: listed}
	switch {
	case len(listed) == 0:
		out.Note = "PeeringDB returned no matching contact for this API key"
	case shown.Truncated:
		out.Note = fmt.Sprintf("only the first %d are listed: give role to narrow the list", maxLimit)
	}
	return out, nil
}
