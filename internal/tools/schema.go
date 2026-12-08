package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// inputSchema is the schema of In with the allowed values of its arguments. It
// panics if In has none, as mcp.AddTool does.
func inputSchema[In any]() *jsonschema.Schema {
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic(fmt.Sprintf("input schema: %v", err))
	}
	for name, property := range schema.Properties {
		constrain(name, property)
	}
	return schema
}

// constrain goes by the name of an argument, which means the same in every tool.
// A limit has no maximum: larger ones are reduced.
func constrain(name string, property *jsonschema.Schema) {
	switch name {
	case "asn", "other_asn":
		property.Minimum, property.Maximum = jsonschema.Ptr(1.0), jsonschema.Ptr(float64(math.MaxUint32))
	case "ix_id", "limit", "offset":
		property.Minimum = jsonschema.Ptr(0.0)
	case "fac_id":
		property.Minimum = jsonschema.Ptr(1.0)
	case "sort":
		property.Enum = []any{sortASN, sortCapacity}
	case "kind":
		property.Enum = []any{kindNetwork, kindExchange}
	}
}

// normalizeKind rewrites the kind of a search before it is checked against the
// schema, so that any case is accepted and an empty one means both.
func normalizeKind(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, request mcp.Request) (mcp.Result, error) {
		call, isCall := request.(*mcp.CallToolRequest)
		if !isCall || call.Params.Name != "search" {
			return next(ctx, method, request)
		}
		params, changed := *call.Params, *call
		params.Arguments = withNormalKind(params.Arguments)
		changed.Params = &params
		return next(ctx, method, &changed)
	}
}

// withNormalKind returns arguments without a text as kind unchanged, for the
// schema to judge.
func withNormalKind(raw json.RawMessage) json.RawMessage {
	var arguments map[string]json.RawMessage
	// A pointer tells a null, which the schema refuses, from an empty text.
	var kind *string
	if json.Unmarshal(raw, &arguments) != nil || json.Unmarshal(arguments["kind"], &kind) != nil || kind == nil {
		return raw
	}
	if *kind == "" {
		delete(arguments, "kind")
	} else if lower, err := json.Marshal(strings.ToLower(*kind)); err == nil {
		arguments["kind"] = lower
	}
	changed, err := json.Marshal(arguments)
	if err != nil {
		return raw
	}
	return changed
}
