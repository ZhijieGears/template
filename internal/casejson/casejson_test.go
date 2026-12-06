package casejson

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDecodeKeepsNumberText(t *testing.T) {
	var got map[string]any
	if err := Decode([]byte(`{"a": 1.10, "b": "1.10", "c": [2.50]}`), &got); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"a": json.Number("1.10"), "b": "1.10", "c": []any{json.Number("2.50")}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v", got)
	}
}

func TestSameComparesNumbersByValue(t *testing.T) {
	want := map[string]any{"sum": json.Number("1.10"), "big": json.Number("9007199254740993"), "list": []any{json.Number("2"), "x"}}
	for _, c := range []struct {
		name string
		got  string
		same bool
	}{
		{"same value, other text", `{"sum": 1.1, "big": 9007199254740993, "list": [2.0, "x"]}`, true},
		{"other value", `{"sum": 1.11, "big": 9007199254740993, "list": [2, "x"]}`, false},
		{"beyond float64", `{"sum": 1.10, "big": 9007199254740992, "list": [2, "x"]}`, false},
		{"string, not number", `{"sum": "1.10", "big": 9007199254740993, "list": [2, "x"]}`, false},
		{"extra field", `{"sum": 1.10, "big": 9007199254740993, "list": [2, "x"], "more": 1}`, false},
	} {
		var got map[string]any
		if err := Decode([]byte(c.got), &got); err != nil {
			t.Fatal(err)
		}
		if Same(got, want) != c.same {
			t.Errorf("%s: Same = %v, want %v", c.name, !c.same, c.same)
		}
	}
}

func TestEqualGoValuesAsJSON(t *testing.T) {
	for _, c := range []struct {
		name      string
		got, want any
		equal     bool
	}{
		{"float and number text", map[string]any{"sum": 1.1}, map[string]any{"sum": json.Number("1.10")}, true},
		{"int64 beyond float64", map[string]any{"big": int64(9007199254740993)}, map[string]any{"big": json.Number("9007199254740992")}, false},
		{"struct and map", struct {
			Sum float64 `json:"sum"`
		}{1.1}, map[string]any{"sum": json.Number("1.1")}, true},
	} {
		if got := Equal(c.got, c.want); got != c.equal {
			t.Errorf("%s: Equal = %v, want %v", c.name, got, c.equal)
		}
	}
}
