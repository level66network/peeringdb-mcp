package tools

import (
	"encoding/json"
	"testing"
)

func TestWithNormalKind(t *testing.T) {
	for given, want := range map[string]string{
		`{"text":"ex","kind":"Exchange"}`:       `{"kind":"exchange","text":"ex"}`,
		`{"text":"ex","kind":""}`:               `{"text":"ex"}`,
		`{"kind":"NETWORK","limit":4294967296}`: `{"kind":"network","limit":4294967296}`,
		// Left as they are.
		`{"text":"ex"}`:  `{"text":"ex"}`,
		`{"kind":null}`:  `{"kind":null}`,
		`{"kind":1}`:     `{"kind":1}`,
		`["kind"]`:       `["kind"]`,
		`null`:           `null`,
		``:               ``,
		`{"kind":"Both"`: `{"kind":"Both"`,
	} {
		if got := withNormalKind(json.RawMessage(given)); string(got) != want {
			t.Errorf("%s became %s, want %s", given, got, want)
		}
	}
}
