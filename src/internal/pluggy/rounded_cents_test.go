package pluggy

import (
	"encoding/json"
	"math/big"
	"testing"
)

func TestRoundedCents(t *testing.T) {
	tests := []struct {
		name string
		in   json.Number
		want int64
	}{
		{"should keep a value with two places", "1359.39", 135939},
		{"should keep a whole value", "1500", 150000},
		{"should round down below the half", "10.0049", 1000},
		{"should round up above the half", "10.0051", 1001},
		{"should round a half up to the even cent", "10.015", 1002},
		{"should round a half down to the even cent", "10.025", 1002},
		{"should round up a half followed by more digits", "10.02501", 1003},
		{"should ignore trailing zeros after a half", "10.02500", 1002},
		{"should round a negative value by its magnitude", "-10.0051", -1001},
		{"should round a tiny value to zero", "0.004", 0},
		{"should carry into the whole part", "9.999", 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := roundedCents(tt.in)
			if err != nil || got != tt.want {
				t.Errorf("roundedCents(%s) = %d, %v, want %d, nil", tt.in, got, err, tt.want)
			}
		})
	}
}

func TestRoundedCentsRefuses(t *testing.T) {
	for _, in := range []json.Number{
		"", "-", ".5", "5.", ".123", "1.2.3", "1e3", "1.5e-7", "1.23e4", "12,505", "abc", "--5.123", "1.2-3", "1.23-",
		"92233720368547758.075",
	} {
		t.Run("should refuse "+string(in), func(t *testing.T) {
			if got, err := roundedCents(in); err == nil {
				t.Errorf("roundedCents(%q) = %d, nil, want an error", in, got)
			}
		})
	}
}

// FuzzRoundedCents compares roundedCents with exact arithmetic rounded half
// to even.
func FuzzRoundedCents(f *testing.F) {
	for _, s := range []string{"1500", "10.015", "10.025", "-10.0051", "9.999", "1.5e-7", "92233720368547758.075"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got, err := roundedCents(json.Number(s))
		if err != nil {
			return
		}
		exact, ok := new(big.Rat).SetString(s)
		if !ok {
			t.Fatalf("roundedCents(%q) = %d, want an error", s, got)
		}
		exact.Mul(exact, big.NewRat(100, 1))
		distance := new(big.Rat).Sub(exact, new(big.Rat).SetInt64(got))
		distance.Abs(distance)
		half := big.NewRat(1, 2)
		if distance.Cmp(half) > 0 || distance.Cmp(half) == 0 && got%2 != 0 {
			t.Errorf("roundedCents(%q) = %d, want %s rounded half to even", s, got, exact.FloatString(4))
		}
	})
}
