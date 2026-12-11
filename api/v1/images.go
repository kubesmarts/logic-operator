package v1

import (
	"os"
	"strings"

	"github.com/kubesmarts/logic-operator/api/version"
)

const (
	// EnvRelatedImageDataIndex overrides the default Data Index image.
	EnvRelatedImageDataIndex = "RELATED_IMAGE_LOGIC_DATA_INDEX"
	// EnvRelatedImageWorkflowGateway overrides the default Workflow Gateway image.
	EnvRelatedImageWorkflowGateway = "RELATED_IMAGE_WORKFLOW_GATEWAY"
	// EnvRelatedImageDBMigrator overrides the default DB migrator image.
	EnvRelatedImageDBMigrator = "RELATED_IMAGE_LOGIC_DB_MIGRATOR"
	// EnvRelatedImageVector overrides the default Vector image.
	EnvRelatedImageVector = "RELATED_IMAGE_VECTOR"
	// EnvRelatedImageFlowRunnerMinimal overrides the default minimal flow runner image.
	EnvRelatedImageFlowRunnerMinimal = "RELATED_IMAGE_LOGIC_FLOW_RUNNER_MINIMAL"
	// EnvRelatedImageFlowRunnerStandard overrides the default standard flow runner image.
	EnvRelatedImageFlowRunnerStandard = "RELATED_IMAGE_LOGIC_FLOW_RUNNER_STANDARD"
)

// resolveImage returns the value of envVar when set and non-empty, otherwise the fallback.
func resolveImage(envVar, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(envVar)); v != "" {
		return v
	}
	return fallback
}

// ResolveDataIndexImage returns the Data Index image from RELATED_IMAGE_LOGIC_DATA_INDEX or the built-in default.
func ResolveDataIndexImage() string {
	return resolveImage(EnvRelatedImageDataIndex, version.DefaultDataIndexFallbackImage())
}

// ResolveVectorImage returns the Vector image from RELATED_IMAGE_VECTOR or the built-in default.
func ResolveVectorImage() string {
	return resolveImage(EnvRelatedImageVector, version.DefaultVectorFallbackImage())
}

// ResolveGatewayImage returns the Workflow Gateway image from RELATED_IMAGE_WORKFLOW_GATEWAY or the built-in default.
func ResolveGatewayImage() string {
	return resolveImage(EnvRelatedImageWorkflowGateway, version.DefaultWorkflowGatewayFallbackImage())
}

// ResolveDBMigratorImage returns the DB migrator image from RELATED_IMAGE_LOGIC_DB_MIGRATOR or the built-in default.
func ResolveDBMigratorImage() string {
	return resolveImage(EnvRelatedImageDBMigrator, version.DefaultDBMigratorFallbackImage())
}

// ResolveFlowRunnerImage returns the flow runner image for the given variant
// (ImageVariantStandard or ImageVariantMinimal) from its RELATED_IMAGE_* variable or the built-in default.
// Any variant other than ImageVariantStandard resolves to the minimal image.
func ResolveFlowRunnerImage(variant string) string {
	if variant == ImageVariantStandard {
		return resolveImage(EnvRelatedImageFlowRunnerStandard, version.DefaultFlowRunnerStandardFallbackImage())
	}
	return resolveImage(EnvRelatedImageFlowRunnerMinimal, version.DefaultFlowRunnerMinimalFallbackImage())
}
