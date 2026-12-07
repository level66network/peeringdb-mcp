package peeringdb

import (
	"reflect"
	"testing"
)

func TestCleanReachesNestedValues(t *testing.T) {
	type inner struct{ Text string }
	value := struct {
		Pointer *inner
		Nil     *inner
		Array   [1]inner
		Lists   [][]string
		Map     map[string]string
		Any     any
	}{
		Pointer: &inner{"a\u200b"},
		Array:   [1]inner{{"b\u200b"}},
		Lists:   [][]string{{"c\u200b"}},
		Map:     map[string]string{"k": "d\u200b"},
		Any:     "e\u200b",
	}
	clean(reflect.ValueOf(&value))
	if value.Pointer.Text != "a" || value.Array[0].Text != "b" || value.Lists[0][0] != "c" {
		t.Errorf("value = %+v", value)
	}
	// Containers that are not walked are emptied rather than passed on.
	if value.Map != nil || value.Any != nil {
		t.Errorf("unwalked: %v, %v", value.Map, value.Any)
	}
}
