package pluggy

import (
	"encoding/json"
	"fmt"
	"math/big"
	"testing"
)

func TestCents(t *testing.T) {
	tests := []struct {
		in   json.Number
		want int64
	}{
		{"1500", 150000},
		{"75.5", 7550},
		{"10.00", 1000},
		{"0.07", 7},
		{"0", 0},
		{"-42.31", -4231},
		{"-0.50", -50},
		{"92233720368547758.07", 9223372036854775807},
	}
	for _, tt := range tests {
		got, err := cents(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("cents(%s) = %d, %v, want %d, nil", tt.in, got, err, tt.want)
		}
	}
}

func TestCentsRefuses(t *testing.T) {
	for _, in := range []json.Number{
		"", "-", ".5", "5.", "0.001", "1.2.3", "1e3", "12,50", "1_000", "abc",
		"--5", "+5", "1.-5", "1.+5", "92233720368547758.08",
	} {
		if got, err := cents(in); err == nil {
			t.Errorf("cents(%q) = %d, nil, want an error", in, got)
		}
	}
}

// FuzzCents compares cents with exact arithmetic, and checks that the value
// written back is the same.
func FuzzCents(f *testing.F) {
	for _, s := range []string{"1500", "75.5", "-42.31", "-0.50", "0.001", "1e3", "--5", "1.-5", "92233720368547758.08"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got, err := cents(json.Number(s))
		if err != nil {
			return
		}
		want, ok := new(big.Rat).SetString(s)
		if !ok {
			t.Fatalf("cents(%q) = %d, want an error", s, got)
		}
		want.Mul(want, big.NewRat(100, 1))
		if want.Cmp(new(big.Rat).SetInt64(got)) != 0 {
			t.Errorf("cents(%q) = %d, want %v", s, got, want)
		}

		sign, n := "", got
		if n < 0 {
			sign, n = "-", -n
		}
		text := json.Number(fmt.Sprintf("%s%d.%02d", sign, n/100, n%100))
		if back, err := cents(text); err != nil || back != got {
			t.Errorf("cents(%q) = %d, %v, want %d, nil", text, back, err, got)
		}
	})
}
