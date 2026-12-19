package ytcli

import (
	"reflect"
	"testing"
)

func TestPeriodValuesUseWriteablePresentation(t *testing.T) {
	for _, test := range []struct {
		input, presentation string
	}{
		{"0m", "0m"},
		{"45m", "45m"},
		{"1h", "1h"},
		{"1h30m", "1h 30m"},
		{"26h15m", "26h 15m"},
	} {
		value, err := ParseScalarValue("period", test.input)
		if err != nil {
			t.Fatalf("period %q: %v", test.input, err)
		}
		want := map[string]any{"$type": "PeriodValue", "presentation": test.presentation}
		if !reflect.DeepEqual(value, want) {
			t.Errorf("period %q produced %#v, want %#v", test.input, value, want)
		}
	}
}
