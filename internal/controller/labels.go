package controller

import (
	"context"
	"maps"

	logicv1 "github.com/kubesmarts/logic-operator/api/v1"
	"github.com/kubesmarts/logic-operator/api/version"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	LabelKeyComponent       = "app.kubernetes.io/component"
	LabelKeyPartOf          = "app.kubernetes.io/part-of"
	LabelKeyVersion         = "app.kubernetes.io/version"
	LabelKeyOperatorVersion = "logic.kubesmarts.org/operator-version"

	// LabelVersionCustom is the version stamped on workloads running a user-provided image.
	LabelVersionCustom = "custom"

	ComponentDataIndex  = "data-index"
	ComponentGateway    = "gateway"
	ComponentVector     = "vector"
	ComponentDBMigrator = "db-migrator"
	ComponentRunner     = "runner"
	ComponentDefinition = "definition"
	ComponentService    = "service"
)

// ComponentLabelConfig describes the component, part-of and version labels of one object.
type ComponentLabelConfig struct {
	Component string // one of the Component* constants
	PartOf    string // empty means omit the label
	Version   string // canonical version from api/version, or workflow version for LFD; empty means omit
	Custom    bool   // true when the user overrides the image; Version is then stamped as "custom"
}

// ComponentLabels returns component, part-of and version. Safe for pod templates.
// Empty values and values that are not valid label values are omitted.
func ComponentLabels(cfg ComponentLabelConfig) map[string]string {
	labels := make(map[string]string, 3)
	put := func(key, value string) {
		if value != "" && len(validation.IsValidLabelValue(value)) == 0 {
			labels[key] = value
		}
	}
	put(LabelKeyComponent, cfg.Component)
	put(LabelKeyPartOf, cfg.PartOf)
	if cfg.Custom {
		put(LabelKeyVersion, LabelVersionCustom)
	} else {
		put(LabelKeyVersion, cfg.Version)
	}
	return labels
}

// WithOperatorVersion returns a copy of labels plus logic.kubesmarts.org/operator-version.
// For top-level object metadata only, never for pod templates.
func WithOperatorVersion(labels map[string]string) map[string]string {
	result := make(map[string]string, len(labels)+1)
	maps.Copy(result, labels)
	result[LabelKeyOperatorVersion] = version.GetOperatorVersion()
	return result
}

// withComponentLabels merges base with the component labels, which win. Safe for pod templates.
func withComponentLabels(base map[string]string, cfg ComponentLabelConfig) map[string]string {
	return MergeMaps(base, ComponentLabels(cfg))
}

// objectLabels returns the labels of a top-level object: base, component labels and operator-version.
func objectLabels(base map[string]string, cfg ComponentLabelConfig) map[string]string {
	return WithOperatorVersion(withComponentLabels(base, cfg))
}

// hasUserImage reports whether the user set an image at any level of the
// podTemplate.container.image > container.image > image precedence.
func hasUserImage(app *logicv1.ApplicationSpec) bool {
	return app != nil &&
		(app.PodTemplate.Container.Image != "" || app.Container.Image != "" || app.Image != "")
}

func dataIndexLabelConfig(plat *logicv1.ClusterLogicPlatform) ComponentLabelConfig {
	cfg := ComponentLabelConfig{Component: ComponentDataIndex, PartOf: plat.Name, Version: version.GetDataIndexVersion()}
	if plat.Spec.DataIndex != nil {
		cfg.Custom = hasUserImage(&plat.Spec.DataIndex.Application)
	}
	return cfg
}

func gatewayLabelConfig(plat *logicv1.ClusterLogicPlatform) ComponentLabelConfig {
	cfg := ComponentLabelConfig{Component: ComponentGateway, PartOf: plat.Name, Version: version.GetWorkflowGatewayVersion()}
	if plat.Spec.Gateway != nil {
		cfg.Custom = hasUserImage(&plat.Spec.Gateway.Application)
	}
	return cfg
}

func vectorLabelConfig(plat *logicv1.ClusterLogicPlatform) ComponentLabelConfig {
	cfg := ComponentLabelConfig{Component: ComponentVector, PartOf: plat.Name, Version: version.GetVectorVersion()}
	if plat.Spec.Vector != nil {
		cfg.Custom = hasUserImage(&plat.Spec.Vector.Application)
	}
	return cfg
}

func dbMigratorLabelConfig(plat *logicv1.ClusterLogicPlatform) ComponentLabelConfig {
	cfg := ComponentLabelConfig{Component: ComponentDBMigrator, PartOf: plat.Name, Version: version.GetDBMigratorVersion()}
	if plat.Spec.DBMigrator != nil {
		cfg.Custom = hasUserImage(&plat.Spec.DBMigrator.Application)
	}
	return cfg
}

// runnerLabelConfig builds the labels of a runtime workload. app is the effective ApplicationSpec
// (after the platform-defaults merge). part-of is the platformRef name, else the user's CR label.
func runnerLabelConfig(rt *logicv1.LogicFlowRuntime, app *logicv1.ApplicationSpec) ComponentLabelConfig {
	partOf := rt.Labels[LabelKeyPartOf]
	if rt.Spec.PlatformRef != nil && rt.Spec.PlatformRef.Name != "" {
		partOf = rt.Spec.PlatformRef.Name
	}
	return ComponentLabelConfig{
		Component: ComponentRunner,
		PartOf:    partOf,
		Version:   version.GetQuarkusFlowRunnerVersion(),
		Custom:    hasUserImage(app),
	}
}

// definitionLabels returns the component labels of the ConfigMap of a LogicFlowDefinition.
func definitionLabels(def *logicv1.LogicFlowDefinition, workflowVersion string) map[string]string {
	return ComponentLabels(ComponentLabelConfig{
		Component: ComponentDefinition,
		PartOf:    def.Spec.RuntimeRef.Name,
		Version:   workflowVersion,
	})
}

// serviceLabels returns the object labels of the networking resources of a LogicFlowService.
// A LogicFlowService has no version label.
func serviceLabels(svc *logicv1.LogicFlowService, rt *logicv1.LogicFlowRuntime) map[string]string {
	return objectLabels(ChildLabels(svc), ComponentLabelConfig{
		Component: ComponentService,
		PartOf:    rt.Name,
	})
}

// ensureOperatorVersionLabel stamps logic.kubesmarts.org/operator-version on a user-owned CR.
// It must run before the in-memory object is defaulted, since the patch response replaces it.
func ensureOperatorVersionLabel(ctx context.Context, c client.Client, obj client.Object) error {
	if obj.GetDeletionTimestamp() != nil || obj.GetLabels()[LabelKeyOperatorVersion] == version.GetOperatorVersion() {
		return nil
	}
	original, ok := obj.DeepCopyObject().(client.Object)
	if !ok {
		return nil
	}
	labels := make(map[string]string, len(obj.GetLabels())+1)
	maps.Copy(labels, obj.GetLabels())
	labels[LabelKeyOperatorVersion] = version.GetOperatorVersion()
	obj.SetLabels(labels)
	return c.Patch(ctx, obj, client.MergeFrom(original))
}
