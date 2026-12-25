package xray

import (
	"slices"
	"testing"
)

func TestParseBalancerInfo(t *testing.T) {
	out := "  - Selecting Override:\n    1                 \n  - Selects:\n    1   proxy-7       \n"
	if got := parseBalancerInfo(out); !slices.Equal(got, []string{"proxy-7"}) {
		t.Fatalf("got %v", got)
	}
	out = "  - Selecting Override:\n    1   proxy-3\n  - Selects:\n    1   proxy-7\n    2   proxy-3\n"
	if got := parseBalancerInfo(out); !slices.Equal(got, []string{"proxy-3", "proxy-7"}) {
		t.Fatalf("override: got %v", got)
	}
	out = "  - Selecting Override:\n    1                 \n  - Selects:\n    1   🇩🇪 Germany 1  \n"
	if got := parseBalancerInfo(out); !slices.Equal(got, []string{"🇩🇪 Germany 1"}) {
		t.Fatalf("spaces: got %q", got)
	}
	if got := parseBalancerInfo("  - Health:\n    1   proxy-2  120ms\n"); got != nil {
		t.Fatalf("health lines are not picks: %v", got)
	}
}
