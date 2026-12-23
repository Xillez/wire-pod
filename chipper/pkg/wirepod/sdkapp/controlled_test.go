package sdkapp

import "testing"

func TestParseDurationScalar(t *testing.T) {
	ok := map[string]float32{"": 1, "1": 1, "0.5": 0.5, "1.6": 1.6, "3": 3}
	for in, want := range ok {
		if got, err := parseDurationScalar(in); err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"0.49", "3.01", "-1", "NaN", "nan", "Inf", "abc", "1,5"} {
		if _, err := parseDurationScalar(in); err == nil {
			t.Errorf("%q: accepted, want error", in)
		}
	}
}
