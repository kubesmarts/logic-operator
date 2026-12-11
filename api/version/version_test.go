package version

import (
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/util/validation"
)

func TestVersionsAreValidLabelValues(t *testing.T) {
	versions := map[string]string{
		"operator":        GetOperatorVersion(),
		"dataIndex":       GetDataIndexVersion(),
		"workflowGateway": GetWorkflowGatewayVersion(),
		"quarkusFlow":     GetQuarkusFlowRunnerVersion(),
		"dbMigrator":      GetDBMigratorVersion(),
		"vector":          GetVectorVersion(),
	}
	for name, v := range versions {
		if errs := validation.IsValidLabelValue(v); len(errs) > 0 {
			t.Errorf("%s version %q is not a valid label value: %v", name, v, errs)
		}
		for _, flavor := range []string{DataIndexImageFlavor, "minimal", "standard", "distroless"} {
			if strings.Contains(v, flavor) {
				t.Errorf("%s version %q must not carry the image flavor %q", name, v, flavor)
			}
		}
	}
}

func TestVectorImageIsLinked(t *testing.T) {
	if GetOperatorVersion() == "unknown" {
		t.Skip("version ldflags not set; run through the Makefile")
	}
	if img := GetVectorImage(); img == "" || img == "unknown" {
		t.Errorf("vector image must be linked via ldflags, got %q", img)
	}
}

func TestFallbackImages(t *testing.T) {
	if got, want := DefaultDataIndexFallbackImage(), dataIndexRepository+":"+GetDataIndexVersion()+"-postgresql"; got != want {
		t.Errorf("data index fallback = %q, want %q", got, want)
	}
	if got, want := DefaultWorkflowGatewayFallbackImage(), workflowGatewayRepository+":"+GetWorkflowGatewayVersion(); got != want {
		t.Errorf("gateway fallback = %q, want %q", got, want)
	}
	if got, want := DefaultDBMigratorFallbackImage(), dbMigratorRepository+":"+GetDBMigratorVersion(); got != want {
		t.Errorf("db migrator fallback = %q, want %q", got, want)
	}
	if got, want := DefaultFlowRunnerMinimalFallbackImage(), flowRunnerRepository+":"+GetQuarkusFlowRunnerVersion()+"-minimal"; got != want {
		t.Errorf("minimal runner fallback = %q, want %q", got, want)
	}
	if got, want := DefaultFlowRunnerStandardFallbackImage(), flowRunnerRepository+":"+GetQuarkusFlowRunnerVersion()+"-standard"; got != want {
		t.Errorf("standard runner fallback = %q, want %q", got, want)
	}
	if got, want := DefaultVectorFallbackImage(), GetVectorImage(); got != want {
		t.Errorf("vector fallback = %q, want %q", got, want)
	}
}
