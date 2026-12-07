package domain_test

import (
	"testing"

	"go-auction-scraper/internal/domain"
)

func TestNormalizeAddress(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "strips punctuation and collapses spaces",
			input: "  4 Pineview Drive, Unit #4 - Branford, CT 06405  ",
			want:  "4 pineview drive unit 4 branford ct 06405",
		},
		{
			name:  "empty or whitespace only",
			input: "   \t\n ",
			want:  "",
		},
		{
			name:  "already normalized",
			input: "123 main st hartford 06103",
			want:  "123 main st hartford 06103",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := domain.NormalizeAddress(tc.input)
			if got != tc.want {
				t.Fatalf("NormalizeAddress(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestExistingLeadCache(t *testing.T) {
	cache := domain.NewExistingLeadCache()
	cache.Add(" nnh-cv26-6173171-s ", "4 Pineview Drive, Branford 06405")

	if !cache.Contains("NNH-CV26-6173171-S", "Different Address") {
		t.Fatal("expected docket match to return true")
	}
	if !cache.Contains("OTHER-DOCKET", "4 pineview drive branford, 06405") {
		t.Fatal("expected normalized address match to return true")
	}
	if cache.Contains("NEW-CV26-0000001-S", "99 Oak St, New Haven 06511") {
		t.Fatal("expected unseen lead to return false")
	}
}
