package drift_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/drift"
)

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func share(text string) drift.Share { return must(drift.ParseShare(text)) }

func classDrift(class drift.AssetClass, current, target, difference string) drift.ClassDrift {
	return drift.NewClassDrift(class, share(current), share(target), share(difference))
}

func codesOf(classes drift.Classes) []string {
	codes := []string{}
	classes.Each(func(c drift.ClassDrift) { codes = append(codes, c.Class().Code()) })
	return codes
}

func TestParseShare(t *testing.T) {
	for text, want := range map[string]string{"0.45000000": "9/20", "-0.20000000": "-1/5", "0": "0/1", "0.123456789": "123456789/1000000000"} {
		t.Run("should read the decimal "+text+" exactly", func(t *testing.T) {
			if got := share(text).Ratio().String(); got != want {
				t.Errorf("ParseShare(%q) = %s, want %s", text, got, want)
			}
		})
	}
	for _, text := range []string{"", "0,45", "4.5e-1", "abc"} {
		t.Run("should refuse what is not a plain decimal, such as "+text, func(t *testing.T) {
			if _, err := drift.ParseShare(text); !errors.Is(err, drift.ErrShare) {
				t.Errorf("ParseShare(%q) error = %v, want %v", text, err, drift.ErrShare)
			}
		})
	}
	t.Run("should take percentage points as a share of a hundred", func(t *testing.T) {
		if got := drift.PercentagePoints(10).Ratio().FloatString(2); got != "0.10" {
			t.Errorf("PercentagePoints(10) = %s, want 0.10", got)
		}
	})
	t.Run("should keep its ratio from changes to a copy", func(t *testing.T) {
		got := share("0.5")
		got.Ratio().SetInt64(9)
		if got.Ratio().FloatString(1) != "0.5" {
			t.Errorf("Ratio() = %s, want 0.5", got.Ratio().FloatString(1))
		}
	})
}

func TestParseAssetClassAndRiskProfile(t *testing.T) {
	t.Run("should know every asset class and risk profile Portfolio compares", func(t *testing.T) {
		for _, code := range []string{"fixed_income", "funds", "variable_income", "other"} {
			if got := must(drift.ParseAssetClass(code)).Code(); got != code {
				t.Errorf("ParseAssetClass(%q) = %q", code, got)
			}
		}
		for _, code := range []string{"conservative", "moderate", "bold"} {
			if got := must(drift.ParseRiskProfile(code)).Code(); got != code {
				t.Errorf("ParseRiskProfile(%q) = %q", code, got)
			}
		}
	})
	t.Run("should refuse an asset class it does not know", func(t *testing.T) {
		if _, err := drift.ParseAssetClass("crypto"); !errors.Is(err, drift.ErrAssetClass) {
			t.Errorf("ParseAssetClass() error = %v, want %v", err, drift.ErrAssetClass)
		}
	})
	t.Run("should refuse a risk profile it does not know", func(t *testing.T) {
		if _, err := drift.ParseRiskProfile("reckless"); !errors.Is(err, drift.ErrRiskProfile) {
			t.Errorf("ParseRiskProfile() error = %v, want %v", err, drift.ErrRiskProfile)
		}
	})
}

func TestAllocation(t *testing.T) {
	threshold := drift.PercentagePoints(10)
	tests := []struct {
		name     string
		classes  []drift.ClassDrift
		beyond   []string
		farthest string
	}{
		{
			name: "should keep the classes more than the threshold away, above or below the reference",
			classes: []drift.ClassDrift{
				classDrift(drift.FixedIncome, "0.55", "0.60", "-0.05"),
				classDrift(drift.Funds, "0.45", "0.20", "0.25"),
				classDrift(drift.VariableIncome, "0", "0.20", "-0.20"),
				classDrift(drift.Other, "0", "0", "0"),
			},
			beyond:   []string{"funds", "variable_income"},
			farthest: "funds",
		},
		{
			name: "should keep no class exactly at the threshold",
			classes: []drift.ClassDrift{
				classDrift(drift.FixedIncome, "0.50", "0.60", "-0.10"),
				classDrift(drift.Funds, "0.30", "0.20", "0.10"),
			},
			beyond: []string{},
		},
		{
			name: "should take the first class as the farthest when two are as far",
			classes: []drift.ClassDrift{
				classDrift(drift.FixedIncome, "0.35", "0.60", "-0.25"),
				classDrift(drift.Funds, "0.45", "0.20", "0.25"),
			},
			beyond:   []string{"fixed_income", "funds"},
			farthest: "fixed_income",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocation := drift.NewAllocation(drift.Moderate, tt.classes...)

			beyond := allocation.Beyond(threshold)

			if diff := cmp.Diff(tt.beyond, codesOf(beyond)); diff != "" {
				t.Errorf("Beyond() mismatch (-want +got):\n%s", diff)
			}
			if beyond.IsEmpty() != (len(tt.beyond) == 0) {
				t.Errorf("IsEmpty() = %v with %d classes", beyond.IsEmpty(), len(tt.beyond))
			}
			if tt.farthest != "" && beyond.Farthest().Class().Code() != tt.farthest {
				t.Errorf("Farthest() = %s, want %s", beyond.Farthest().Class(), tt.farthest)
			}
		})
	}
	t.Run("should keep the risk profile it was measured against", func(t *testing.T) {
		if got := drift.NewAllocation(drift.Bold).RiskProfile(); got != drift.Bold {
			t.Errorf("RiskProfile() = %v, want bold", got)
		}
	})
}
