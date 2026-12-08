package tools_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/level66network/peeringdb-mcp/internal/tools"
)

type property struct {
	Description string   `json:"description"`
	Minimum     *float64 `json:"minimum"`
	Maximum     *float64 `json:"maximum"`
	Enum        []string `json:"enum"`
}

type listedTool struct {
	Description string
	InputSchema struct {
		Properties map[string]property `json:"properties"`
	}
}

func listTools(t *testing.T, options tools.Options) map[string]listedTool {
	t.Helper()
	result, err := connect(t, sample(), options).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]listedTool{}
	for _, tool := range result.Tools {
		var schema listedTool
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &schema.InputSchema); err != nil {
			t.Fatal(err)
		}
		schema.Description = tool.Description
		listed[tool.Name] = schema
	}
	return listed
}

func bound(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func TestSchemasCarryRanges(t *testing.T) {
	// The bounds of every numeric argument. Nil means there is none.
	want := map[string][2]any{
		"asn":       {1.0, 4294967295.0},
		"other_asn": {1.0, 4294967295.0},
		"ix_id":     {0.0, nil},
		"fac_id":    {1.0, nil},
		"limit":     {0.0, nil},
		"offset":    {0.0, nil},
	}
	seen := 0
	for name, tool := range listTools(t, tools.Options{}) {
		for argument, p := range tool.InputSchema.Properties {
			bounds, numeric := want[argument]
			if !numeric {
				continue
			}
			seen++
			if bound(p.Minimum) != bounds[0] || bound(p.Maximum) != bounds[1] {
				t.Errorf("%s %s: minimum %v, maximum %v", name, argument, bound(p.Minimum), bound(p.Maximum))
			}
		}
	}
	if seen != 30 {
		t.Errorf("numeric arguments = %d", seen)
	}
}

func TestArgumentsAreDescribed(t *testing.T) {
	listed := listTools(t, tools.Options{})
	for name, fallback := range map[string]string{
		"network_exchanges": "default 100", "common_exchanges": "default 100", "common_facilities": "default 100",
		"ix_members": "default 100", "search": "default 20",
		"search_facilities": "default 20", "facility_presence": "default 100",
		"network_facilities": "default 100", "ix_facilities": "default 100",
	} {
		text := listed[name].InputSchema.Properties["limit"].Description
		for _, part := range []string{"1-500", "larger values are reduced to 500", fallback} {
			if !strings.Contains(text, part) {
				t.Errorf("%s limit: %q lacks %q", name, text, part)
			}
		}
	}
	for _, name := range []string{
		"network_exchanges", "common_exchanges", "common_facilities", "ix_members", "search_facilities", "facility_presence",
		"network_facilities", "ix_facilities",
	} {
		if text := listed[name].InputSchema.Properties["offset"].Description; !strings.Contains(text, "next_offset") {
			t.Errorf("%s offset: %q", name, text)
		}
		if !strings.Contains(listed[name].Description, "next_offset") {
			t.Errorf("%s: %q", name, listed[name].Description)
		}
	}
	for _, name := range []string{"common_exchanges", "common_facilities"} {
		if text := listed[name].InputSchema.Properties["other_asn"].Description; !strings.Contains(text, "64500, not AS64500") {
			t.Errorf("%s other_asn: %q", name, text)
		}
	}
	for _, name := range []string{
		"lookup_network", "network_exchanges", "common_exchanges", "common_facilities", "ix_members", "network_contacts",
		"network_facilities",
	} {
		if text := listed[name].InputSchema.Properties["asn"].Description; !strings.Contains(text, "64500, not AS64500") {
			t.Errorf("%s asn: %q", name, text)
		}
	}
	if kind := listed["search"].InputSchema.Properties["kind"]; !slices.Equal(kind.Enum, []string{"network", "exchange"}) {
		t.Errorf("kind enum = %v", kind.Enum)
	}
	role := listed["network_contacts"].InputSchema.Properties["role"]
	for _, part := range []string{"Abuse", "Maintenance", "Policy", "Technical", "NOC", "Public Relations", "Sales"} {
		if !strings.Contains(role.Description, part) {
			t.Errorf("role: %q lacks %q", role.Description, part)
		}
	}
	if role.Enum != nil {
		t.Errorf("role enum = %v", role.Enum)
	}
}

func TestDescriptionsSayWhichToolToUse(t *testing.T) {
	others := map[string][]string{
		"lookup_network":     {"search", "network_exchanges"},
		"network_exchanges":  {"ix_members", "common_exchanges"},
		"common_exchanges":   {"network_exchanges", "common_facilities"},
		"common_facilities":  {"common_exchanges", "data centres", "cross-connect"},
		"lookup_ix":          {"search", "ix_members"},
		"ix_members":         {"network_exchanges", "lookup_ix", "capacity"},
		"search":             {"lookup_network", "lookup_ix"},
		"network_contacts":   {"lookup_network"},
		"search_facilities":  {"facility_presence", "data centres"},
		"facility_presence":  {"search_facilities", "common_facilities", "carriers", "exchanges"},
		"network_facilities": {"common_facilities", "network_exchanges"},
		"ix_facilities":      {"ix_members", "facility_presence"},
	}
	for name, tool := range listTools(t, tools.Options{}) {
		for _, part := range append([]string{"PeeringDB"}, others[name]...) {
			if !strings.Contains(tool.Description, part) {
				t.Errorf("%s: %q lacks %q", name, tool.Description, part)
			}
		}
	}
	for name, tool := range listTools(t, tools.Options{DisableContacts: true}) {
		if strings.Contains(tool.Description, "network_contacts") {
			t.Errorf("%s names a tool that is off: %q", name, tool.Description)
		}
	}
}

func TestLenientArgumentsStayValid(t *testing.T) {
	for name, arguments := range map[string][]args{
		"search": {
			{"text": "ex", "kind": ""},
			{"text": "ex", "kind": "Exchange"},
			{"text": "ex", "kind": "NETWORK"},
			{"text": "ex", "limit": 0},
			{"text": "ex", "limit": 100000},
		},
		"network_exchanges": {{"asn": 64500, "limit": 0}, {"asn": 64500, "limit": 501}},
		"lookup_ix":         {{"ix_id": 0, "name": "Empty IX"}},
		"ix_members":        {{"ix_id": 0, "name": "Empty IX", "asn": nil, "limit": 501}},
		"network_contacts":  {{"asn": 64500, "role": "noc"}, {"asn": 64500, "role": ""}, {"asn": 64500, "role": "Unlisted"}},
	} {
		for _, given := range arguments {
			if text, failed := call(t, sample(), name, given); failed {
				t.Errorf("%s %v: %s", name, given, text)
			}
		}
	}
}

func TestEmptyKindSearchesBoth(t *testing.T) {
	out := succeed[searchResult](t, sample(), "search", args{"text": "ex", "kind": ""})
	if out.NetworksTotal != 1 || out.ExchangesTotal != 2 {
		t.Errorf("out = %+v", out)
	}
}

func TestSchemaRejectsOutOfRange(t *testing.T) {
	fail(t, sample(), "search", args{"text": "ex", "limit": -1}, "limit", "minimum")
	fail(t, sample(), "lookup_ix", args{"ix_id": -1}, "ix_id", "minimum")
	fail(t, sample(), "search", args{"text": "ex", "kind": 1}, "kind")
	fail(t, sample(), "search", args{"text": "ex", "kind": "facility"}, "kind", "enum")
}
