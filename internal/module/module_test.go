package module

import (
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/fatih/color"
)

const (
	redCode    = "\x1b[31m"
	greenCode  = "\x1b[32m"
	yellowCode = "\x1b[33m"
)

func TestFormatNameUsesDocumentedColorLegend(t *testing.T) {
	enableColor(t)

	tests := []struct {
		name     string
		from     string
		to       string
		wantCode string
	}{
		{
			name:     "minor update",
			from:     "v1.2.3",
			to:       "v1.3.0",
			wantCode: yellowCode,
		},
		{
			name:     "patch update",
			from:     "v1.2.3",
			to:       "v1.2.4",
			wantCode: greenCode,
		},
		{
			name:     "prerelease update",
			from:     "v1.2.3",
			to:       "v1.2.4-rc.1",
			wantCode: redCode,
		},
		{
			name:     "v0 minor update",
			from:     "v0.1.0",
			to:       "v0.2.0",
			wantCode: yellowCode,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mod := testModule(t, tt.from, tt.to)
			got := mod.FormatName(len(mod.Name))
			if !strings.Contains(got, tt.wantCode) {
				t.Fatalf("FormatName() = %q, want ANSI code %q", got, tt.wantCode)
			}
		})
	}
}

func TestFormatToHighlightsChangedSegments(t *testing.T) {
	enableColor(t)

	tests := []struct {
		name         string
		from         string
		to           string
		wantCode     string
		unwantedCode string
	}{
		{
			name:         "minor update",
			from:         "v1.2.3",
			to:           "v1.3.0",
			wantCode:     yellowCode,
			unwantedCode: greenCode,
		},
		{
			name:     "patch update",
			from:     "v1.2.3",
			to:       "v1.2.4",
			wantCode: greenCode,
		},
		{
			name:     "prerelease update",
			from:     "v1.2.3",
			to:       "v1.2.4-rc.1",
			wantCode: redCode,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mod := testModule(t, tt.from, tt.to)
			got := mod.FormatTo()
			if !strings.Contains(got, tt.wantCode) {
				t.Fatalf("FormatTo() = %q, want ANSI code %q", got, tt.wantCode)
			}
			if tt.unwantedCode != "" && strings.Contains(got, tt.unwantedCode) {
				t.Fatalf("FormatTo() = %q, did not expect ANSI code %q", got, tt.unwantedCode)
			}
		})
	}
}

func enableColor(t *testing.T) {
	t.Helper()

	t.Setenv("NO_COLOR", "")
	noColor := color.NoColor
	color.NoColor = false
	t.Cleanup(func() {
		color.NoColor = noColor
	})
}

func testModule(t *testing.T, from, to string) Module {
	t.Helper()

	fromVersion, err := semver.NewVersion(from)
	if err != nil {
		t.Fatalf("semver.NewVersion(%q) error = %v", from, err)
	}
	toVersion, err := semver.NewVersion(to)
	if err != nil {
		t.Fatalf("semver.NewVersion(%q) error = %v", to, err)
	}

	return Module{
		Name: "github.com/acme/lib",
		From: fromVersion,
		To:   toVersion,
	}
}
