package controller

import (
	"context"
	"testing"

	"github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	logicv1 "github.com/kubesmarts/logic-operator/api/v1"
	"github.com/kubesmarts/logic-operator/api/version"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := logicv1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}
	return scheme
}

func clientKey(obj client.Object) client.ObjectKey {
	return client.ObjectKeyFromObject(obj)
}

func TestComponentLabels(t *testing.T) {
	t.Run("stamps component, part-of and version", func(t *testing.T) {
		g := gomega.NewWithT(t)
		labels := ComponentLabels(ComponentLabelConfig{Component: ComponentGateway, PartOf: "plat", Version: "2.0.0-Alpha4"})
		g.Expect(labels).To(gomega.Equal(map[string]string{
			LabelKeyComponent: ComponentGateway,
			LabelKeyPartOf:    "plat",
			LabelKeyVersion:   "2.0.0-Alpha4",
		}))
	})

	t.Run("omits empty part-of and version", func(t *testing.T) {
		g := gomega.NewWithT(t)
		labels := ComponentLabels(ComponentLabelConfig{Component: ComponentService})
		g.Expect(labels).To(gomega.Equal(map[string]string{LabelKeyComponent: ComponentService}))
	})

	t.Run("custom image stamps the custom version", func(t *testing.T) {
		g := gomega.NewWithT(t)
		labels := ComponentLabels(ComponentLabelConfig{Component: ComponentRunner, Version: "1.4.0", Custom: true})
		g.Expect(labels).To(gomega.HaveKeyWithValue(LabelKeyVersion, LabelVersionCustom))
	})

	t.Run("drops values that are not valid label values", func(t *testing.T) {
		g := gomega.NewWithT(t)
		labels := ComponentLabels(ComponentLabelConfig{
			Component: ComponentDefinition,
			PartOf:    "my runtime",
			Version:   "quay.io/x:1@sha256:abc",
		})
		g.Expect(labels).To(gomega.Equal(map[string]string{LabelKeyComponent: ComponentDefinition}))
	})

	t.Run("every generated value is a valid label value", func(t *testing.T) {
		g := gomega.NewWithT(t)
		plat := &logicv1.ClusterLogicPlatform{ObjectMeta: metav1.ObjectMeta{Name: "plat"}}
		for _, cfg := range []ComponentLabelConfig{
			dataIndexLabelConfig(plat), gatewayLabelConfig(plat), vectorLabelConfig(plat), dbMigratorLabelConfig(plat),
		} {
			for k, v := range ComponentLabels(cfg) {
				g.Expect(validation.IsValidLabelValue(v)).To(gomega.BeEmpty(), k)
			}
			g.Expect(ComponentLabels(cfg)).To(gomega.HaveKey(LabelKeyVersion))
		}
	})
}

func TestWithOperatorVersion(t *testing.T) {
	g := gomega.NewWithT(t)
	in := map[string]string{"a": "b"}
	out := WithOperatorVersion(in)
	g.Expect(out).To(gomega.HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
	g.Expect(out).To(gomega.HaveKeyWithValue("a", "b"))
	g.Expect(in).NotTo(gomega.HaveKey(LabelKeyOperatorVersion), "input must not be mutated")
}

func TestHasUserImage(t *testing.T) {
	cases := map[string]struct {
		app  *logicv1.ApplicationSpec
		want bool
	}{
		"nil":                         {nil, false},
		"empty":                       {&logicv1.ApplicationSpec{}, false},
		"image":                       {&logicv1.ApplicationSpec{Image: "a:1"}, true},
		"container.image":             {&logicv1.ApplicationSpec{Container: logicv1.ContainerSpec{Image: "a:1"}}, true},
		"podTemplate.container.image": {&logicv1.ApplicationSpec{PodTemplate: logicv1.PodTemplateSpec{Container: logicv1.ContainerSpec{Image: "a:1"}}}, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			gomega.NewWithT(t).Expect(hasUserImage(tc.app)).To(gomega.Equal(tc.want))
		})
	}
}

func TestPlatformLabelConfigs_CustomImage(t *testing.T) {
	custom := logicv1.ApplicationSpec{PodTemplate: logicv1.PodTemplateSpec{Container: logicv1.ContainerSpec{Image: "a:1"}}}
	plat := &logicv1.ClusterLogicPlatform{ObjectMeta: metav1.ObjectMeta{Name: "plat"}}

	t.Run("no override uses the canonical version", func(t *testing.T) {
		g := gomega.NewWithT(t)
		plat := plat.DeepCopy()
		plat.Spec.DataIndex = &logicv1.DataIndexSpec{}
		plat.Spec.Gateway = &logicv1.WorkflowGatewaySpec{}
		plat.Spec.Vector = &logicv1.VectorSpec{}
		plat.Spec.DBMigrator = &logicv1.DBMigratorSpec{}
		g.Expect(ComponentLabels(dataIndexLabelConfig(plat))).To(gomega.HaveKeyWithValue(LabelKeyVersion, version.GetDataIndexVersion()))
		g.Expect(ComponentLabels(gatewayLabelConfig(plat))).To(gomega.HaveKeyWithValue(LabelKeyVersion, version.GetWorkflowGatewayVersion()))
		g.Expect(ComponentLabels(vectorLabelConfig(plat))).To(gomega.HaveKeyWithValue(LabelKeyVersion, version.GetVectorVersion()))
		g.Expect(ComponentLabels(dbMigratorLabelConfig(plat))).To(gomega.HaveKeyWithValue(LabelKeyVersion, version.GetDBMigratorVersion()))
	})

	t.Run("override stamps custom on every component", func(t *testing.T) {
		g := gomega.NewWithT(t)
		plat := plat.DeepCopy()
		plat.Spec.DataIndex = &logicv1.DataIndexSpec{Application: custom}
		plat.Spec.Gateway = &logicv1.WorkflowGatewaySpec{Application: custom}
		plat.Spec.Vector = &logicv1.VectorSpec{Application: custom}
		plat.Spec.DBMigrator = &logicv1.DBMigratorSpec{Application: custom}
		for _, cfg := range []ComponentLabelConfig{
			dataIndexLabelConfig(plat), gatewayLabelConfig(plat), vectorLabelConfig(plat), dbMigratorLabelConfig(plat),
		} {
			g.Expect(ComponentLabels(cfg)).To(gomega.HaveKeyWithValue(LabelKeyVersion, LabelVersionCustom))
			g.Expect(ComponentLabels(cfg)).To(gomega.HaveKeyWithValue(LabelKeyPartOf, "plat"))
		}
	})
}

func TestRunnerLabelConfig_PartOf(t *testing.T) {
	newRT := func() *logicv1.LogicFlowRuntime {
		rt := &logicv1.LogicFlowRuntime{}
		rt.Name = testRuntimeName
		return rt
	}

	t.Run("platformRef always wins", func(t *testing.T) {
		g := gomega.NewWithT(t)
		rt := newRT()
		rt.Labels = map[string]string{LabelKeyPartOf: "user"}
		rt.Spec.PlatformRef = &logicv1.PlatformReference{Name: "plat"}
		g.Expect(ComponentLabels(runnerLabelConfig(rt, &rt.Spec.ApplicationSpec))).To(gomega.HaveKeyWithValue(LabelKeyPartOf, "plat"))
	})

	t.Run("user part-of is the fallback", func(t *testing.T) {
		g := gomega.NewWithT(t)
		rt := newRT()
		rt.Labels = map[string]string{LabelKeyPartOf: "user"}
		g.Expect(ComponentLabels(runnerLabelConfig(rt, &rt.Spec.ApplicationSpec))).To(gomega.HaveKeyWithValue(LabelKeyPartOf, "user"))
	})

	t.Run("standalone omits part-of", func(t *testing.T) {
		g := gomega.NewWithT(t)
		rt := newRT()
		g.Expect(ComponentLabels(runnerLabelConfig(rt, &rt.Spec.ApplicationSpec))).NotTo(gomega.HaveKey(LabelKeyPartOf))
	})

	t.Run("version is the runner version, custom on image override", func(t *testing.T) {
		g := gomega.NewWithT(t)
		rt := newRT()
		g.Expect(ComponentLabels(runnerLabelConfig(rt, &rt.Spec.ApplicationSpec))).
			To(gomega.HaveKeyWithValue(LabelKeyVersion, version.GetQuarkusFlowRunnerVersion()))
		effective := logicv1.ApplicationSpec{Container: logicv1.ContainerSpec{Image: "a:1"}}
		g.Expect(ComponentLabels(runnerLabelConfig(rt, &effective))).
			To(gomega.HaveKeyWithValue(LabelKeyVersion, LabelVersionCustom))
	})
}

func TestDefinitionAndServiceLabels(t *testing.T) {
	t.Run("definition", func(t *testing.T) {
		g := gomega.NewWithT(t)
		def := &logicv1.LogicFlowDefinition{}
		def.Spec.RuntimeRef.Name = testRuntimeName
		g.Expect(definitionLabels(def, "1.0.0")).To(gomega.Equal(map[string]string{
			LabelKeyComponent: ComponentDefinition,
			LabelKeyPartOf:    testRuntimeName,
			LabelKeyVersion:   "1.0.0",
		}))
	})

	t.Run("service has no version and the target runtime as part-of", func(t *testing.T) {
		g := gomega.NewWithT(t)
		svc := &logicv1.LogicFlowService{}
		svc.Name = "svc"
		svc.Labels = map[string]string{LabelKeyVersion: "user", LabelKeyComponent: "user"}
		rt := &logicv1.LogicFlowRuntime{}
		rt.Name = testRuntimeName
		labels := serviceLabels(svc, rt)
		g.Expect(labels).To(gomega.HaveKeyWithValue(LabelKeyComponent, ComponentService))
		g.Expect(labels).To(gomega.HaveKeyWithValue(LabelKeyPartOf, testRuntimeName))
		g.Expect(labels).To(gomega.HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
		g.Expect(labels).NotTo(gomega.HaveKey(LabelKeyVersion))
		g.Expect(labels).To(gomega.HaveKeyWithValue(testLabelKeyName, "svc"))
		g.Expect(labels).To(gomega.HaveKeyWithValue(testLabelKeyManagedBy, LabelManagedBy))
	})
}

func TestEnsureOperatorVersionLabel(t *testing.T) {
	ctx := context.Background()

	t.Run("stamps the label and keeps the user labels", func(t *testing.T) {
		g := gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{ObjectMeta: metav1.ObjectMeta{Name: "rt", Namespace: testNamespace, Labels: map[string]string{testLabelTeam: "a"}}}
		c := fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(rt).Build()
		g.Expect(ensureOperatorVersionLabel(ctx, c, rt)).To(gomega.Succeed())

		var got logicv1.LogicFlowRuntime
		g.Expect(c.Get(ctx, clientKey(rt), &got)).To(gomega.Succeed())
		g.Expect(got.Labels).To(gomega.HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
		g.Expect(got.Labels).To(gomega.HaveKeyWithValue(testLabelTeam, "a"))
		g.Expect(got.Labels).NotTo(gomega.HaveKey(LabelKeyManagedBy))
		g.Expect(got.Labels).NotTo(gomega.HaveKey(LabelKeyComponent))
		g.Expect(got.Labels).NotTo(gomega.HaveKey(LabelKeyVersion))
	})

	t.Run("overwrites a stale or user-set value", func(t *testing.T) {
		g := gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{ObjectMeta: metav1.ObjectMeta{Name: "rt", Namespace: testNamespace, Labels: map[string]string{LabelKeyOperatorVersion: "old"}}}
		c := fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(rt).Build()
		g.Expect(ensureOperatorVersionLabel(ctx, c, rt)).To(gomega.Succeed())
		g.Expect(rt.Labels).To(gomega.HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
	})

	t.Run("does not write when already stamped", func(t *testing.T) {
		g := gomega.NewWithT(t)
		rt := &logicv1.LogicFlowRuntime{ObjectMeta: metav1.ObjectMeta{Name: "rt", Namespace: testNamespace, Labels: map[string]string{LabelKeyOperatorVersion: version.GetOperatorVersion()}}}
		c := fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(rt).Build()
		var before logicv1.LogicFlowRuntime
		g.Expect(c.Get(ctx, clientKey(rt), &before)).To(gomega.Succeed())
		g.Expect(ensureOperatorVersionLabel(ctx, c, rt)).To(gomega.Succeed())
		var after logicv1.LogicFlowRuntime
		g.Expect(c.Get(ctx, clientKey(rt), &after)).To(gomega.Succeed())
		g.Expect(after.ResourceVersion).To(gomega.Equal(before.ResourceVersion))
	})

	t.Run("cluster-scoped platform", func(t *testing.T) {
		g := gomega.NewWithT(t)
		plat := &logicv1.ClusterLogicPlatform{ObjectMeta: metav1.ObjectMeta{Name: "plat"}}
		c := fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(plat).Build()
		g.Expect(ensureOperatorVersionLabel(ctx, c, plat)).To(gomega.Succeed())
		var got logicv1.ClusterLogicPlatform
		g.Expect(c.Get(ctx, clientKey(plat), &got)).To(gomega.Succeed())
		g.Expect(got.Labels).To(gomega.HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
	})
}

func TestObjectLabelsVersusPodLabels(t *testing.T) {
	g := gomega.NewWithT(t)
	cfg := ComponentLabelConfig{Component: ComponentRunner, PartOf: "plat", Version: "1.4.0"}
	base := map[string]string{testLabelKeyName: "x", LabelKeyComponent: "stale"}

	pod := withComponentLabels(base, cfg)
	g.Expect(pod).To(gomega.HaveKeyWithValue(LabelKeyComponent, ComponentRunner), "component labels win")
	g.Expect(pod).NotTo(gomega.HaveKey(LabelKeyOperatorVersion))

	obj := objectLabels(base, cfg)
	g.Expect(obj).To(gomega.HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
	g.Expect(obj).To(gomega.HaveKeyWithValue(LabelKeyComponent, ComponentRunner))
}

func TestRunnerLabelConfig_CustomImageAfterPlatformDefaultsMerge(t *testing.T) {
	defaults := &logicv1.ApplicationDefaultsSpec{ImagePullPolicy: "Always"}
	rt := &logicv1.LogicFlowRuntime{}
	rt.Name = testRuntimeName

	cases := map[string]struct {
		app  logicv1.ApplicationSpec
		want bool
	}{
		"no image":                    {logicv1.ApplicationSpec{}, false},
		"image":                       {logicv1.ApplicationSpec{Image: testImageTop}, true},
		"container.image":             {logicv1.ApplicationSpec{Container: logicv1.ContainerSpec{Image: testImageContainer}}, true},
		"podTemplate.container.image": {logicv1.ApplicationSpec{PodTemplate: logicv1.PodTemplateSpec{Container: logicv1.ContainerSpec{Image: testImageBase}}}, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			effective, _, err := mergeApplicationDefaults(&tc.app, defaults)
			g.Expect(err).NotTo(gomega.HaveOccurred())
			g.Expect(runnerLabelConfig(rt, &effective).Custom).To(gomega.Equal(tc.want))
			want := version.GetQuarkusFlowRunnerVersion()
			if tc.want {
				want = LabelVersionCustom
			}
			g.Expect(ComponentLabels(runnerLabelConfig(rt, &effective))).To(gomega.HaveKeyWithValue(LabelKeyVersion, want))
		})
	}
}

// A RELATED_IMAGE_* value, typically a digest-pinned reference, never leaks into the labels.
func TestComponentLabels_IgnoreRelatedImageEnv(t *testing.T) {
	const pinned = "registry.example.com/img@" + testDigestA
	for _, env := range []string{
		logicv1.EnvRelatedImageDataIndex, logicv1.EnvRelatedImageWorkflowGateway, logicv1.EnvRelatedImageDBMigrator,
		logicv1.EnvRelatedImageVector, logicv1.EnvRelatedImageFlowRunnerMinimal, logicv1.EnvRelatedImageFlowRunnerStandard,
	} {
		t.Setenv(env, pinned)
	}
	g := gomega.NewWithT(t)
	plat := &logicv1.ClusterLogicPlatform{ObjectMeta: metav1.ObjectMeta{Name: "plat"}}
	rt := &logicv1.LogicFlowRuntime{}
	rt.Name = testRuntimeName

	want := map[string]string{
		ComponentDataIndex:  version.GetDataIndexVersion(),
		ComponentGateway:    version.GetWorkflowGatewayVersion(),
		ComponentVector:     version.GetVectorVersion(),
		ComponentDBMigrator: version.GetDBMigratorVersion(),
		ComponentRunner:     version.GetQuarkusFlowRunnerVersion(),
	}
	for _, cfg := range []ComponentLabelConfig{
		dataIndexLabelConfig(plat), gatewayLabelConfig(plat), vectorLabelConfig(plat), dbMigratorLabelConfig(plat),
		runnerLabelConfig(rt, &rt.Spec.ApplicationSpec),
	} {
		labels := ComponentLabels(cfg)
		g.Expect(labels).To(gomega.HaveKeyWithValue(LabelKeyVersion, want[cfg.Component]), cfg.Component)
		for k, v := range labels {
			g.Expect(validation.IsValidLabelValue(v)).To(gomega.BeEmpty(), k)
		}
	}
}
