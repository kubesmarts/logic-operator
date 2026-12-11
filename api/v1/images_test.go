package v1

import (
	"os"
	"testing"

	"github.com/kubesmarts/logic-operator/api/version"
)

func TestResolveImages(t *testing.T) {
	tests := []struct {
		name     string
		envVar   string
		resolve  func() string
		fallback string
	}{
		{"data index", EnvRelatedImageDataIndex, ResolveDataIndexImage, version.DefaultDataIndexFallbackImage()},
		{"vector", EnvRelatedImageVector, ResolveVectorImage, version.DefaultVectorFallbackImage()},
		{"gateway", EnvRelatedImageWorkflowGateway, ResolveGatewayImage, version.DefaultWorkflowGatewayFallbackImage()},
		{"db migrator", EnvRelatedImageDBMigrator, ResolveDBMigratorImage, version.DefaultDBMigratorFallbackImage()},
		{"runner minimal", EnvRelatedImageFlowRunnerMinimal, func() string { return ResolveFlowRunnerImage(ImageVariantMinimal) }, version.DefaultFlowRunnerMinimalFallbackImage()},
		{"runner standard", EnvRelatedImageFlowRunnerStandard, func() string { return ResolveFlowRunnerImage(ImageVariantStandard) }, version.DefaultFlowRunnerStandardFallbackImage()},
	}

	for _, tt := range tests {
		t.Run(tt.name+"/env var wins over fallback", func(t *testing.T) {
			const pinned = "registry.example.com/img@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
			t.Setenv(tt.envVar, pinned)
			if got := tt.resolve(); got != pinned {
				t.Errorf("got %q, want %q", got, pinned)
			}
		})
		t.Run(tt.name+"/unset falls back", func(t *testing.T) {
			t.Setenv(tt.envVar, "")
			if err := os.Unsetenv(tt.envVar); err != nil {
				t.Fatal(err)
			}
			if got := tt.resolve(); got != tt.fallback {
				t.Errorf("got %q, want %q", got, tt.fallback)
			}
		})
		t.Run(tt.name+"/empty or blank falls back", func(t *testing.T) {
			for _, v := range []string{"", "   "} {
				t.Setenv(tt.envVar, v)
				if got := tt.resolve(); got != tt.fallback {
					t.Errorf("env %q: got %q, want %q", v, got, tt.fallback)
				}
			}
		})
	}
}

func TestResolveFlowRunnerImage_VariantSelection(t *testing.T) {
	t.Setenv(EnvRelatedImageFlowRunnerMinimal, "example.com/runner:min")
	t.Setenv(EnvRelatedImageFlowRunnerStandard, "example.com/runner:std")

	if got := ResolveFlowRunnerImage(ImageVariantMinimal); got != "example.com/runner:min" {
		t.Errorf("minimal = %q", got)
	}
	if got := ResolveFlowRunnerImage(ImageVariantStandard); got != "example.com/runner:std" {
		t.Errorf("standard = %q", got)
	}
	if got := ResolveFlowRunnerImage("other"); got != "example.com/runner:min" {
		t.Errorf("unknown variant should resolve to minimal, got %q", got)
	}
}
