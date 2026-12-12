package shared_test

import (
	"errors"
	"testing"

	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
)

func mustRate(rate shared.Rate, err error) shared.Rate {
	if err != nil {
		panic(err)
	}
	return rate
}

func TestRateText(t *testing.T) {
	tests := []struct {
		name string
		rate shared.Rate
		want string
	}{
		{"should write zero with eight places", shared.ZeroRate(), "0.00000000"},
		{"should write the zero value as zero", shared.Rate{}, "0.00000000"},
		{"should write one percent as 0.01", mustRate(shared.NewRate(1, 100)), "0.01000000"},
		{"should write a whole number", mustRate(shared.NewRate(3, 1)), "3.00000000"},
		{"should round 1/3 down to 0.33333333", mustRate(shared.NewRate(1, 3)), "0.33333333"},
		{"should round 2/3 up to 0.66666667", mustRate(shared.NewRate(2, 3)), "0.66666667"},
		{"should round the half 0.000000125 to the even 0.00000012", mustRate(shared.NewRate(125, 1_000_000_000)), "0.00000012"},
		{"should round the half 0.000000135 to the even 0.00000014", mustRate(shared.NewRate(135, 1_000_000_000)), "0.00000014"},
		{"should round just above the half 0.0000001250001 up", mustRate(shared.ParseRate("0.0000001250001")), "0.00000013"},
		{"should write a negative rate", mustRate(shared.NewRate(-1, 3)), "-0.33333333"},
		{"should round the negative half -0.000000125 to the even -0.00000012", mustRate(shared.NewRate(-125, 1_000_000_000)), "-0.00000012"},
		{"should write a negative rate that rounds to zero without the sign", mustRate(shared.NewRate(-1, 1_000_000_000)), "0.00000000"},
		{"should write -1.5 with the sign before the whole part", mustRate(shared.NewRate(-3, 2)), "-1.50000000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rate.String(); got != tt.want {
				t.Errorf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseRate(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    shared.Rate
		wantErr error
	}{
		{"should read a decimal exactly", "0.050788", mustRate(shared.NewRate(50788, 1_000_000)), nil},
		{"should read a whole number", "2", mustRate(shared.NewRate(2, 1)), nil},
		{"should read a negative decimal", "-0.5", mustRate(shared.NewRate(-1, 2)), nil},
		{"should refuse a fraction", "1/3", shared.Rate{}, shared.ErrRate},
		{"should refuse an exponent", "1e-3", shared.Rate{}, shared.ErrRate},
		{"should refuse a comma", "0,05", shared.Rate{}, shared.ErrRate},
		{"should refuse an empty text", "", shared.Rate{}, shared.ErrRate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := shared.ParseRate(tt.text)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ParseRate(%q) error = %v, want %v", tt.text, err, tt.wantErr)
			}
			if !got.Equal(tt.want) {
				t.Errorf("ParseRate(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestParsePercentage(t *testing.T) {
	t.Run("should read 0.050788 percent as 50788/100000000", func(t *testing.T) {
		got := mustRate(shared.ParsePercentage("0.050788"))
		if want := mustRate(shared.NewRate(50788, 100_000_000)); !got.Equal(want) {
			t.Errorf("ParsePercentage(0.050788) = %v, want %v", got, want)
		}
	})
	t.Run("should refuse a text that is not a decimal", func(t *testing.T) {
		if _, err := shared.ParsePercentage("abc"); !errors.Is(err, shared.ErrRate) {
			t.Errorf("ParsePercentage(abc) error = %v, want ErrRate", err)
		}
	})
}

func TestNewRate(t *testing.T) {
	t.Run("should refuse a zero denominator", func(t *testing.T) {
		if _, err := shared.NewRate(1, 0); !errors.Is(err, shared.ErrRate) {
			t.Errorf("NewRate(1, 0) error = %v, want ErrRate", err)
		}
	})
}

func TestRateArithmetic(t *testing.T) {
	half := mustRate(shared.NewRate(1, 2))
	third := mustRate(shared.NewRate(1, 3))
	tests := []struct {
		name string
		got  shared.Rate
		want shared.Rate
	}{
		{"should add 1/2 + 1/3 = 5/6", half.Add(third), mustRate(shared.NewRate(5, 6))},
		{"should subtract 1/2 - 1/3 = 1/6", half.Subtract(third), mustRate(shared.NewRate(1, 6))},
		{"should multiply 1/2 x 1/3 = 1/6", half.Multiply(third), mustRate(shared.NewRate(1, 6))},
		{"should leave 1/2 as it was after the operations", half, mustRate(shared.NewRate(2, 4))},
		{"should treat the zero value as zero", shared.Rate{}.Add(third), third},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !tt.got.Equal(tt.want) {
				t.Errorf("got %v, want %v", tt.got, tt.want)
			}
		})
	}
	t.Run("should give a copy of the ratio, so changing it changes nothing", func(t *testing.T) {
		ratio := half.Ratio()
		ratio.SetInt64(7)
		if !half.Equal(mustRate(shared.NewRate(1, 2))) {
			t.Errorf("half = %v after changing its ratio, want 1/2", half)
		}
	})
}

func TestRateDivide(t *testing.T) {
	t.Run("should divide 1.05 / 1.10 = 21/22", func(t *testing.T) {
		got, err := mustRate(shared.ParseRate("1.05")).Divide(mustRate(shared.ParseRate("1.10")))
		if err != nil || !got.Equal(mustRate(shared.NewRate(21, 22))) {
			t.Errorf("Divide() = %v, %v, want 21/22", got.Ratio(), err)
		}
	})
	t.Run("should refuse to divide by zero", func(t *testing.T) {
		if _, err := shared.OneRate().Divide(shared.ZeroRate()); !errors.Is(err, shared.ErrRate) {
			t.Errorf("Divide(0) error = %v, want ErrRate", err)
		}
	})
}

func TestRateComparison(t *testing.T) {
	tests := []struct {
		name        string
		rate        shared.Rate
		other       shared.Rate
		wantGreater bool
		wantLess    bool
	}{
		{"should tell 1.10 is greater than 1.05", mustRate(shared.ParseRate("1.10")), mustRate(shared.ParseRate("1.05")), true, false},
		{"should tell 1.05 is less than 1.10", mustRate(shared.ParseRate("1.05")), mustRate(shared.ParseRate("1.10")), false, true},
		{"should tell 1.1 is neither greater nor less than 11/10", mustRate(shared.ParseRate("1.1")), mustRate(shared.NewRate(11, 10)), false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rate.IsGreaterThan(tt.other); got != tt.wantGreater {
				t.Errorf("IsGreaterThan() = %v, want %v", got, tt.wantGreater)
			}
			if got := tt.rate.IsLessThan(tt.other); got != tt.wantLess {
				t.Errorf("IsLessThan() = %v, want %v", got, tt.wantLess)
			}
		})
	}
	t.Run("should tell a positive rate", func(t *testing.T) {
		if !mustRate(shared.NewRate(1, 1000)).IsPositive() || shared.ZeroRate().IsPositive() || mustRate(shared.NewRate(-1, 2)).IsPositive() {
			t.Error("IsPositive() is wrong")
		}
	})
}

func TestRateExact(t *testing.T) {
	tests := []struct {
		name string
		rate shared.Rate
		want string
	}{
		{"should write 1/3 as a fraction, without rounding", mustRate(shared.NewRate(1, 3)), "1/3"},
		{"should write 1.10 as 11/10", mustRate(shared.ParseRate("1.10")), "11/10"},
		{"should write a whole number without a denominator", mustRate(shared.NewRate(2, 1)), "2"},
		{"should write the zero value as 0", shared.Rate{}, "0"},
		{"should write a negative fraction", mustRate(shared.NewRate(-1, 3)), "-1/3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.rate.Exact()
			if got != tt.want {
				t.Errorf("Exact() = %q, want %q", got, tt.want)
			}
			back, err := shared.ParseExactRate(got)
			if err != nil || !back.Equal(tt.rate) {
				t.Errorf("ParseExactRate(%q) = %v, %v, want %v", got, back.Ratio(), err, tt.rate.Ratio())
			}
		})
	}
}

func TestParseExactRate(t *testing.T) {
	tests := []struct {
		name string
		text string
	}{
		{"should refuse a decimal, which is not the exact form", "1.5"},
		{"should refuse a zero denominator", "1/0"},
		{"should refuse a negative denominator", "1/-3"},
		{"should refuse an empty text", ""},
		{"should refuse an exponent", "1e3"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := shared.ParseExactRate(tt.text); !errors.Is(err, shared.ErrRate) {
				t.Errorf("ParseExactRate(%q) error = %v, want ErrRate", tt.text, err)
			}
		})
	}
}
