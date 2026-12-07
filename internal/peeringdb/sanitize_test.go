package peeringdb_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/level66network/peeringdb-mcp/internal/peeringdb"
)

// cleaned returns a name as the client hands it on.
func cleaned(t *testing.T, name string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{"data": []any{map[string]any{"asn": 64500, "name": name}}})
	if err != nil {
		t.Fatal(err)
	}
	client, _, _ := setup(t, string(body))
	network, err := client.Network(keyed("k"), 64500)
	if err != nil {
		t.Fatal(err)
	}
	return network.Name
}

func TestRemovesInvisibleCharacters(t *testing.T) {
	for name, test := range map[string]struct{ given, want string }{
		"C0 and C1 controls":       {"a\x00b\x07c\x1b[31md\x7fe\u009bf", "abc[31mdef"},
		"line breaks become space": {"a\nb\r\tc\u0085d\u2028e\u2029f", "a b  c d e f"},
		"bidirectional controls":   {"a\u061c\u200e\u200f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069b", "ab"},
		"tag characters":           {"a\U000e0001\U000e0069\U000e0067\U000e007f\U000e0000b", "ab"},
		"invisible formatting":     {"a\u00ad\u180e\u200b\u2060\u2063\u206f\ufeff\ufff9b", "ab"},
		"default ignorables":       {"a\u034f\u115f\u1160\u17b4\u3164\uffa0\U000e0fffb", "ab"},
		"joiners between ASCII":    {"a\u200cb\u200dc", "abc"},
		"joiners in a row":         {"क\u094d\u200d\u200d\u200c\u200dष", "क\u094d\u200dष"},
		"joiner at the start":      {"\u200dक", "क"},
		"selectors after ASCII":    {"a\ufe0f\U000e0100b", "ab"},
		"selectors in a row":       {"葛\U000e0100\U000e0101\ufe00\ufe01", "葛\U000e0100"},
		"supplementary selector":   {"é\U000e0141", "é"},
	} {
		if got := cleaned(t, test.given); got != test.want {
			t.Errorf("%s: %+q, want %+q", name, got, test.want)
		}
	}
}

func TestKeepsLegitimateNames(t *testing.T) {
	for _, name := range []string{
		"Example Net (AS64500) - 100% \"IX\" <peering@example.net>",
		"Zürich Åland Łódź São Paulo",
		"Zu\u0308rich",
		"Δίκτυο Сеть רשת شبكة",
		"می\u200cخواهم",
		"क\u094d\u200dष ശ\u0d4dരീ\u200d",
		"日本インターネット 중국\u3000網絡",
		"葛\U000e0100城",
		"\u0600١٢ \u06dd",
		"ᠠ\u180b",
		"IX ❤\ufe0f 🌐",
	} {
		if got := cleaned(t, name); got != name {
			t.Errorf("%+q became %+q", name, got)
		}
	}
}

func TestCapsLength(t *testing.T) {
	exact := strings.Repeat("ü", 512)
	if got := cleaned(t, exact); got != exact {
		t.Errorf("512 characters became %d", utf8.RuneCountInString(got))
	}
	got := cleaned(t, strings.Repeat("ü", 100_000))
	if got != strings.Repeat("ü", 511)+"…" {
		t.Errorf("long name has %d characters", utf8.RuneCountInString(got))
	}
	// Removed characters do not count.
	if got := cleaned(t, strings.Repeat("\u200b", 1000)+exact); got != exact {
		t.Errorf("hidden characters left %d", utf8.RuneCountInString(got))
	}
}

const hostile = "a\x1b\u202e\U000e0041\u200bz"

// hostileRecord fills every text field of a type, found by reflection so that a
// new field is covered too.
func hostileRecord(kind reflect.Type) map[string]any {
	record := map[string]any{}
	for _, field := range reflect.VisibleFields(kind) {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		switch {
		case field.Anonymous:
		case field.Type.Kind() == reflect.String:
			record[name] = hostile
		case field.Type.Kind() == reflect.Slice:
			record[name] = []string{hostile, hostile}
		}
	}
	return record
}

func texts(value reflect.Value) []string {
	switch value.Kind() {
	case reflect.String:
		return []string{value.String()}
	case reflect.Struct:
		var found []string
		for i := range value.NumField() {
			found = append(found, texts(value.Field(i))...)
		}
		return found
	case reflect.Slice:
		var found []string
		for i := range value.Len() {
			found = append(found, texts(value.Index(i))...)
		}
		return found
	}
	return nil
}

func requireClean[T any](t *testing.T, fetch func(*peeringdb.Client) (T, error)) {
	t.Helper()
	var none T
	kind := reflect.TypeOf(none)
	body, err := json.Marshal(map[string]any{"data": []any{hostileRecord(kind)}})
	if err != nil {
		t.Fatal(err)
	}
	client, _, _ := setup(t, string(body))
	// The second answer comes from the cache.
	for range 2 {
		got, err := fetch(client)
		if err != nil {
			t.Fatal(err)
		}
		found := texts(reflect.ValueOf(got))
		if len(found) == 0 {
			t.Fatalf("%s: no text", kind)
		}
		for _, text := range found {
			if text != "az" || strings.ContainsFunc(text, unicode.IsControl) {
				t.Errorf("%s: %+q", kind, text)
			}
		}
	}
}

func first[T any](found []T, err error) (T, error) {
	var none T
	if len(found) == 0 {
		return none, err
	}
	return found[0], err
}

func TestEveryTextFieldIsCleaned(t *testing.T) {
	ctx := keyed("k")
	requireClean(t, func(c *peeringdb.Client) (peeringdb.Network, error) { return c.Network(ctx, 1) })
	requireClean(t, func(c *peeringdb.Client) (peeringdb.Port, error) { return first(c.PortsByASN(ctx, 1)) })
	requireClean(t, func(c *peeringdb.Client) (peeringdb.Exchange, error) { return c.Exchange(ctx, 1) })
	requireClean(t, func(c *peeringdb.Client) (peeringdb.Contact, error) { return first(c.Contacts(ctx, 1)) })
}
