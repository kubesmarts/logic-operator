package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	logicv1 "github.com/kubesmarts/logic-operator/api/v1"
	"github.com/kubesmarts/logic-operator/api/version"
	appsv1 "k8s.io/api/apps/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

func reconcileAndFetch(ctx context.Context, r *LogicFlowRuntimeReconciler, nn types.NamespacedName) *logicv1.LogicFlowRuntime {
	_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
	Expect(err).NotTo(HaveOccurred())
	var rt logicv1.LogicFlowRuntime
	Expect(k8sClient.Get(ctx, nn, &rt)).To(Succeed())
	return &rt
}

func findEnvVar(envs []corev1.EnvVar, name string) *corev1.EnvVar {
	for i := range envs {
		if envs[i].Name == name {
			return &envs[i]
		}
	}
	return nil
}

func newReconciler() *LogicFlowRuntimeReconciler {
	return &LogicFlowRuntimeReconciler{
		Client: k8sClient,
		Scheme: k8sClient.Scheme(),
	}
}

func createRuntime(ctx context.Context, name string, spec logicv1.LogicFlowRuntimeSpec) types.NamespacedName {
	nn := types.NamespacedName{Name: name, Namespace: testNamespace}
	rt := &logicv1.LogicFlowRuntime{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: testNamespace},
		Spec:       spec,
	}
	Expect(k8sClient.Create(ctx, rt)).To(Succeed())
	return nn
}

func deleteRuntime(ctx context.Context, nn types.NamespacedName) {
	rt := &logicv1.LogicFlowRuntime{}
	err := k8sClient.Get(ctx, nn, rt)
	if errors.IsNotFound(err) {
		return
	}
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient.Delete(ctx, rt)).To(Succeed())
}

func mainContainer(dep *appsv1.Deployment) corev1.Container {
	for _, c := range dep.Spec.Template.Spec.Containers {
		if c.Name == ContainerNameRunner {
			return c
		}
	}
	Fail("container " + ContainerNameRunner + " not found in Deployment")
	return corev1.Container{}
}

func createFlowConfigMap(ctx context.Context, name, runtimeRef, workflowName, workflowVersion string) {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: testNamespace,
			Labels: map[string]string{
				testLabelKeyName:             name,
				testLabelKeyManagedBy:        LabelManagedBy,
				logicv1.LabelRuntimeRef:      runtimeRef,
				logicv1.LabelWorkflowName:    workflowName,
				logicv1.LabelWorkflowVersion: workflowVersion,
			},
		},
		Data: map[string]string{
			workflowName + ".yaml": "document:\n  name: " + workflowName + "\n",
		},
	}
	Expect(k8sClient.Create(ctx, cm)).To(Succeed())
}

func deleteConfigMap(ctx context.Context, name string) {
	cm := &corev1.ConfigMap{}
	nn := types.NamespacedName{Name: name, Namespace: testNamespace}
	err := k8sClient.Get(ctx, nn, cm)
	if errors.IsNotFound(err) {
		return
	}
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient.Delete(ctx, cm)).To(Succeed())
}

func findVolume(dep *appsv1.Deployment, name string) *corev1.Volume {
	for i := range dep.Spec.Template.Spec.Volumes {
		if dep.Spec.Template.Spec.Volumes[i].Name == name {
			return &dep.Spec.Template.Spec.Volumes[i]
		}
	}
	return nil
}

func findVolumeMount(c corev1.Container, name string) *corev1.VolumeMount {
	for i := range c.VolumeMounts {
		if c.VolumeMounts[i].Name == name {
			return &c.VolumeMounts[i]
		}
	}
	return nil
}

func ephemeralSpec() logicv1.LogicFlowRuntimeSpec {
	mode := logicv1.PersistenceModeEphemeral
	return logicv1.LogicFlowRuntimeSpec{
		PersistenceMode: &mode,
	}
}

func persistenceSpec() logicv1.LogicFlowRuntimeSpec {
	mode := logicv1.PersistenceModePlatformDB
	return logicv1.LogicFlowRuntimeSpec{
		PersistenceMode: &mode,
	}
}

func createClusterLogicPlatform(ctx context.Context) {
	// Delete any existing platform with the same name first
	deleteClusterLogicPlatform(ctx)
	clp := &logicv1.ClusterLogicPlatform{
		ObjectMeta: metav1.ObjectMeta{Name: "test-platform"},
		Spec: logicv1.ClusterLogicPlatformSpec{
			TargetNamespace: testNamespace,
			Runtime: &logicv1.RuntimePlatformSpec{
				Persistence: &logicv1.RuntimePersistenceSpec{
					Runtime: logicv1.DatastoreSpec{
						PostgreSQL: &logicv1.PersistencePostgreSQL{
							SecretRef: logicv1.PostgreSQLSecretOptions{Name: "pg-creds"},
							ServiceRef: logicv1.PostgreSQLServiceOptions{
								Name:           "pg",
								DatabaseName:   "logicflow",
								DatabaseSchema: "public",
							},
						},
					},
					Quartz: logicv1.DatastoreSpec{
						PostgreSQL: &logicv1.PersistencePostgreSQL{
							SecretRef: logicv1.PostgreSQLSecretOptions{Name: "pg-creds"},
							ServiceRef: logicv1.PostgreSQLServiceOptions{
								Name:           "pg",
								DatabaseName:   "logicflow",
								DatabaseSchema: "quartz",
							},
						},
					},
				},
			},
		},
	}
	Expect(k8sClient.Create(ctx, clp)).To(Succeed())
}

func deleteClusterLogicPlatform(ctx context.Context) {
	clp := &logicv1.ClusterLogicPlatform{}
	err := k8sClient.Get(ctx, types.NamespacedName{Name: "test-platform"}, clp)
	if errors.IsNotFound(err) {
		return
	}
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient.Delete(ctx, clp)).To(Succeed())
}

func deleteSourceDBSecret(ctx context.Context, secretName string) {
	secret := &corev1.Secret{}
	err := k8sClient.Get(ctx, types.NamespacedName{Name: secretName, Namespace: testNamespace}, secret)
	if errors.IsNotFound(err) {
		return
	}
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient.Delete(ctx, secret)).To(Succeed())
}

func createSourceDBSecret(ctx context.Context) {
	// Delete any existing secret with the same name first
	deleteSourceDBSecret(ctx, "pg-creds")
	sourceSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "pg-creds",
			Namespace: testNamespace,
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"POSTGRESQL_USER":     []byte("postgres"),
			"POSTGRESQL_PASSWORD": []byte("password"),
		},
	}
	Expect(k8sClient.Create(ctx, sourceSecret)).To(Succeed())
}

func listLeases(ctx context.Context, poolName string) []coordinationv1.Lease {
	var list coordinationv1.LeaseList
	err := k8sClient.List(ctx, &list,
		client.InNamespace(testNamespace),
		client.MatchingLabels{LabelDurablePool: poolName},
	)
	Expect(err).NotTo(HaveOccurred())
	return list.Items
}

func deleteLeases(ctx context.Context, poolName string) {
	leases := listLeases(ctx, poolName)
	for i := range leases {
		_ = k8sClient.Delete(ctx, &leases[i])
	}
}

// Unit tests for resolver helpers using fake client (no envtest required)

func TestResolvePlatform_UsesSingletonWhenRefOmitted(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := logicv1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	clp := &logicv1.ClusterLogicPlatform{
		ObjectMeta: metav1.ObjectMeta{Name: "singleton-platform"},
		Spec: logicv1.ClusterLogicPlatformSpec{
			TargetNamespace: "default",
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(clp).
		Build()

	r := &LogicFlowRuntimeReconciler{Client: fakeClient}
	rt := &logicv1.LogicFlowRuntime{
		ObjectMeta: metav1.ObjectMeta{Name: "test-rt", Namespace: "default"},
		Spec: logicv1.LogicFlowRuntimeSpec{
			PlatformRef: nil,
		},
	}

	ctx := context.Background()
	resolved, err := r.resolvePlatform(ctx, rt)

	if err != nil {
		t.Fatalf("resolvePlatform failed: %v", err)
	}
	if resolved == nil {
		t.Fatal("resolvePlatform returned nil platform")
	}
	if resolved.Name != "singleton-platform" {
		t.Errorf("expected platform name 'singleton-platform', got %q", resolved.Name)
	}
}

func TestResolvePlatform_ErrorsWhenNoPlatform(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := logicv1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		Build()

	r := &LogicFlowRuntimeReconciler{Client: fakeClient}
	rt := &logicv1.LogicFlowRuntime{
		ObjectMeta: metav1.ObjectMeta{Name: "test-rt", Namespace: "default"},
		Spec: logicv1.LogicFlowRuntimeSpec{
			PlatformRef: nil,
		},
	}

	ctx := context.Background()
	_, err := r.resolvePlatform(ctx, rt)

	if err == nil {
		t.Fatal("resolvePlatform should have returned an error when no platforms exist")
	}
	if !strings.Contains(err.Error(), "no ClusterLogicPlatform found") {
		t.Errorf("expected 'no ClusterLogicPlatform found' error, got: %v", err)
	}
}

func TestRuntime_EphemeralUsesMinimalImageNoDBEnv(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := logicv1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		Build()

	r := &LogicFlowRuntimeReconciler{Client: fakeClient}
	ctx := context.Background()

	ephemeralMode := logicv1.PersistenceModeEphemeral
	rt := &logicv1.LogicFlowRuntime{
		ObjectMeta: metav1.ObjectMeta{Name: "ephemeral-rt", Namespace: "default"},
		Spec: logicv1.LogicFlowRuntimeSpec{
			PersistenceMode: &ephemeralMode,
			RuntimeSpec: logicv1.RuntimeSpec{
				ApplicationSpec: logicv1.ApplicationSpec{
					Replicas: nil,
				},
			},
		},
	}
	logicv1.ApplyLogicFlowRuntimeDefaults(rt)

	eff, err := r.effectiveRuntimePersistence(ctx, rt)
	if err != nil {
		t.Fatalf("effectiveRuntimePersistence failed: %v", err)
	}
	if eff != nil {
		t.Fatalf("ephemeral runtime should return nil persistence, got %v", eff)
	}

	// Verify the runtime is treated as ephemeral
	if !logicv1.IsEphemeral(rt) {
		t.Fatal("runtime should be ephemeral")
	}
}

func TestRuntime_PlatformDBInheritsRuntimeAndQuartzDatastores(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := logicv1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}

	pgSecret := logicv1.PostgreSQLSecretOptions{
		Name:    "pg-operational-creds",
		UserKey: "user",
	}
	pgService := logicv1.PostgreSQLServiceOptions{
		Name:           "postgres",
		Namespace:      "platform-databases",
		DatabaseName:   "workflows",
		DatabaseSchema: "runtime",
	}

	clp := &logicv1.ClusterLogicPlatform{
		ObjectMeta: metav1.ObjectMeta{Name: "test-platform"},
		Spec: logicv1.ClusterLogicPlatformSpec{
			TargetNamespace: "default",
			Runtime: &logicv1.RuntimePlatformSpec{
				Persistence: &logicv1.RuntimePersistenceSpec{
					Runtime: logicv1.DatastoreSpec{
						PostgreSQL: &logicv1.PersistencePostgreSQL{
							SecretRef:  pgSecret,
							ServiceRef: pgService,
						},
					},
					Quartz: logicv1.DatastoreSpec{
						PostgreSQL: &logicv1.PersistencePostgreSQL{
							SecretRef: logicv1.PostgreSQLSecretOptions{Name: "quartz-creds", PasswordKey: "QUARTZ_PASS"},
							ServiceRef: logicv1.PostgreSQLServiceOptions{
								Name:           "quartz-postgres",
								Namespace:      "scheduler-databases",
								DatabaseName:   "schedulers",
								DatabaseSchema: "quartz_state",
							},
						},
					},
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(clp).
		Build()

	r := &LogicFlowRuntimeReconciler{Client: fakeClient}
	ctx := context.Background()

	platformDBMode := logicv1.PersistenceModePlatformDB
	rt := &logicv1.LogicFlowRuntime{
		ObjectMeta: metav1.ObjectMeta{Name: "platform-db-rt", Namespace: "workflows"},
		Spec: logicv1.LogicFlowRuntimeSpec{
			PersistenceMode: &platformDBMode,
		},
	}

	eff, err := r.effectiveRuntimePersistence(ctx, rt)
	if err != nil {
		t.Fatalf("effectiveRuntimePersistence failed: %v", err)
	}
	if eff == nil {
		t.Fatal("platform DB runtime should return non-nil persistence")
	}
	if eff.Runtime == nil || eff.Runtime.PostgreSQL == nil {
		t.Fatal("effective persistence should have PostgreSQL configured")
	}

	// Verify operational secret is used (DML), not migration secret
	if eff.Runtime.PostgreSQL.SecretRef.Name != "pg-operational-creds" {
		t.Errorf("expected operational secret 'pg-operational-creds', got %q", eff.Runtime.PostgreSQL.SecretRef.Name)
	}
	if eff.Runtime.PostgreSQL.SecretRef.UserKey != "user" {
		t.Errorf("expected UserKey 'user', got %q", eff.Runtime.PostgreSQL.SecretRef.UserKey)
	}

	// Verify service ref is inherited
	if eff.Runtime.PostgreSQL.ServiceRef.Name != "postgres" {
		t.Errorf("expected service name 'postgres', got %q", eff.Runtime.PostgreSQL.ServiceRef.Name)
	}
	if eff.Runtime.PostgreSQL.ServiceRef.Namespace != "platform-databases" {
		t.Errorf("expected service namespace 'platform-databases', got %q", eff.Runtime.PostgreSQL.ServiceRef.Namespace)
	}
	if eff.Runtime.PostgreSQL.ServiceRef.DatabaseName != "workflows" {
		t.Errorf("expected database 'workflows', got %q", eff.Runtime.PostgreSQL.ServiceRef.DatabaseName)
	}
	if eff.Runtime.PostgreSQL.ServiceRef.DatabaseSchema != "runtime" {
		t.Errorf("expected schema 'runtime', got %q", eff.Runtime.PostgreSQL.ServiceRef.DatabaseSchema)
	}
	if eff.Quartz == nil || eff.Quartz.PostgreSQL == nil {
		t.Fatal("effective persistence should include the configured Quartz PostgreSQL datastore")
	}
	if eff.Quartz.PostgreSQL.SecretRef.Name != "quartz-creds" || eff.Quartz.PostgreSQL.SecretRef.PasswordKey != "QUARTZ_PASS" {
		t.Errorf("expected Quartz credentials from quartz-creds/QUARTZ_PASS, got %+v", eff.Quartz.PostgreSQL.SecretRef)
	}
	if eff.Quartz.PostgreSQL.ServiceRef.Namespace != "scheduler-databases" || eff.Quartz.PostgreSQL.ServiceRef.DatabaseSchema != "quartz_state" {
		t.Errorf("expected Quartz service namespace/schema scheduler-databases/quartz_state, got %+v", eff.Quartz.PostgreSQL.ServiceRef)
	}
}

func TestRuntime_PlatformDBWithoutDatastoreReportsActionableCondition(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := logicv1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme failed: %v", err)
	}
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme core types failed: %v", err)
	}
	if err := appsv1.AddToScheme(scheme); err != nil {
		t.Fatalf("AddToScheme apps types failed: %v", err)
	}

	platform := &logicv1.ClusterLogicPlatform{
		ObjectMeta: metav1.ObjectMeta{Name: "test-platform"},
		Spec:       logicv1.ClusterLogicPlatformSpec{TargetNamespace: "platform"},
	}
	mode := logicv1.PersistenceModePlatformDB
	rt := &logicv1.LogicFlowRuntime{
		ObjectMeta: metav1.ObjectMeta{Name: "test-runtime", Namespace: "workflows"},
		Spec:       logicv1.LogicFlowRuntimeSpec{PersistenceMode: &mode},
	}
	fakeClient := fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&logicv1.LogicFlowRuntime{}).
		WithObjects(platform, rt).
		Build()
	r := &LogicFlowRuntimeReconciler{Client: fakeClient, Scheme: scheme}

	_, err := r.Reconcile(context.Background(), reconcile.Request{
		NamespacedName: types.NamespacedName{Name: rt.Name, Namespace: rt.Namespace},
	})
	if err != nil {
		t.Fatalf("Reconcile returned an error: %v", err)
	}

	var reconciled logicv1.LogicFlowRuntime
	if err := fakeClient.Get(context.Background(), client.ObjectKeyFromObject(rt), &reconciled); err != nil {
		t.Fatalf("getting reconciled runtime: %v", err)
	}
	condition := logicv1.FindCondition(reconciled.Status.Conditions, logicv1.ConditionPersistenceReady)
	if condition == nil {
		t.Fatal("expected PersistenceReady condition")
	}
	if condition.Status != metav1.ConditionFalse {
		t.Errorf("PersistenceReady status = %q, want False", condition.Status)
	}
	if condition.Reason != logicv1.ReasonRuntimePersistenceNotConfigured {
		t.Errorf("PersistenceReady reason = %q, want %q", condition.Reason, logicv1.ReasonRuntimePersistenceNotConfigured)
	}
	if !strings.Contains(condition.Message, "test-platform") ||
		!strings.Contains(condition.Message, "spec.runtime.persistence.runtime.postgresql") ||
		!strings.Contains(condition.Message, "spec.persistenceMode to Ephemeral") {
		t.Errorf("PersistenceReady message should explain how to fix the configuration, got %q", condition.Message)
	}
	if reconciled.Status.Phase != logicv1.ApplicationPhasePending {
		t.Errorf("runtime phase = %q, want Pending", reconciled.Status.Phase)
	}

	var deployment appsv1.Deployment
	if err := fakeClient.Get(context.Background(), client.ObjectKeyFromObject(rt), &deployment); !errors.IsNotFound(err) {
		t.Errorf("expected no Deployment for a PlatformDB runtime without datastore config, got error %v", err)
	}
}

var _ = Describe("LogicFlowRuntime Controller", func() {

	Context("Minimal runtime (no persistence, no security)", func() {
		const name = "test-minimal"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should create a Deployment with minimal image and probes", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())

			c := mainContainer(&dep)
			expectedImage := logicv1.ResolveFlowRunnerImage(logicv1.ImageVariantMinimal)
			Expect(c.Image).To(Equal(expectedImage))

			Expect(c.LivenessProbe).NotTo(BeNil())
			Expect(c.LivenessProbe.HTTPGet.Path).To(Equal("/q/health/live"))
			Expect(c.LivenessProbe.HTTPGet.Port.IntValue()).To(Equal(int(logicv1.QuarkusFlowRunnerHTTPPort)))

			Expect(c.ReadinessProbe).NotTo(BeNil())
			Expect(c.ReadinessProbe.HTTPGet.Path).To(Equal("/q/health/ready"))
			Expect(c.ReadinessProbe.HTTPGet.Port.IntValue()).To(Equal(int(logicv1.QuarkusFlowRunnerHTTPPort)))

			Expect(dep.Labels).To(HaveKeyWithValue(testLabelKeyName, name))
			Expect(dep.Labels).To(HaveKeyWithValue(testLabelKeyManagedBy, LabelManagedBy))

			Expect(dep.Spec.Selector.MatchLabels).To(Equal(SelectorLabels(name)))

			secEnv := findEnvVar(c.Env, "QUARKUS_FLOW_RUNNER_SECURITY_TYPE")
			Expect(secEnv).NotTo(BeNil())
			Expect(secEnv.Value).To(Equal("none"))

			Expect(findEnvVar(c.Env, "QUARKUS_DATASOURCE_DB_KIND")).To(BeNil())
		})

		It("should create a Service with port 80 targeting 8080", func() {
			reconcileAndFetch(ctx, r, nn)

			var svc corev1.Service
			Expect(k8sClient.Get(ctx, nn, &svc)).To(Succeed())

			Expect(svc.Spec.Ports).To(HaveLen(1))
			port := svc.Spec.Ports[0]
			Expect(port.Name).To(Equal("http"))
			Expect(port.Protocol).To(Equal(corev1.ProtocolTCP))
			Expect(port.Port).To(Equal(int32(80)))
			Expect(port.TargetPort.IntValue()).To(Equal(int(logicv1.QuarkusFlowRunnerHTTPPort)))

			Expect(svc.Spec.Selector).To(Equal(SelectorLabels(name)))
		})

		It("should set owner references on child resources", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.OwnerReferences).To(HaveLen(1))
			Expect(dep.OwnerReferences[0].APIVersion).To(Equal(logicv1.GroupVersion.String()))
			Expect(dep.OwnerReferences[0].Kind).To(Equal(logicv1.LogicFlowRuntimeKind))
			Expect(dep.OwnerReferences[0].Name).To(Equal(name))
			Expect(dep.OwnerReferences[0].UID).To(Equal(rt.UID))
			Expect(*dep.OwnerReferences[0].Controller).To(BeTrue())
			Expect(*dep.OwnerReferences[0].BlockOwnerDeletion).To(BeTrue())

			var svc corev1.Service
			Expect(k8sClient.Get(ctx, nn, &svc)).To(Succeed())
			Expect(svc.OwnerReferences).To(HaveLen(1))
			Expect(svc.OwnerReferences[0].Kind).To(Equal(logicv1.LogicFlowRuntimeKind))
			Expect(svc.OwnerReferences[0].UID).To(Equal(rt.UID))
		})

		It("should set status fields on first reconcile", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.ObservedGeneration).To(Equal(rt.Generation))
			Expect(rt.Status.DeploymentRef.Name).To(Equal(name))
			Expect(rt.Status.ServiceRef.Name).To(Equal(name))
			Expect(rt.Status.Selector).To(Equal(labels.Set(SelectorLabels(name)).String()))
			Expect(rt.Status.Replicas).To(Equal(int32(0)))
			Expect(rt.Status.ReadyReplicas).To(Equal(int32(0)))

			depCond := meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionDeploymentAvailable)
			Expect(depCond).NotTo(BeNil())
			Expect(depCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(depCond.Reason).To(Equal(logicv1.ReasonDeploymentProgressing))

			svcCond := meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionServiceReady)
			Expect(svcCond).NotTo(BeNil())
			Expect(svcCond.Status).To(Equal(metav1.ConditionTrue))
			Expect(svcCond.Reason).To(Equal(logicv1.ReasonReady))

			Expect(rt.Status.Phase).To(Equal(logicv1.ApplicationPhasePending))
		})
	})
	Context("Component, part-of, version and operator-version labels", func() {
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() { r = newReconciler() })
		AfterEach(func() { deleteRuntime(ctx, nn) })

		It("stamps operator-version on the CR, Deployment and Service but never on the pod template", func() {
			nn = createRuntime(ctx, "test-labels-std", ephemeralSpec())
			rt := reconcileAndFetch(ctx, r, nn)
			Expect(rt.Labels).To(HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
			Expect(rt.Labels).NotTo(HaveKey(LabelKeyManagedBy))
			Expect(rt.Labels).NotTo(HaveKey(LabelKeyComponent))

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			var svc corev1.Service
			Expect(k8sClient.Get(ctx, nn, &svc)).To(Succeed())
			for _, labels := range []map[string]string{dep.Labels, svc.Labels} {
				Expect(labels).To(HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
				Expect(labels).To(HaveKeyWithValue(LabelKeyComponent, ComponentRunner))
				Expect(labels).To(HaveKeyWithValue(LabelKeyVersion, version.GetQuarkusFlowRunnerVersion()))
				Expect(labels).To(HaveKeyWithValue(testLabelKeyName, nn.Name))
				Expect(labels).To(HaveKeyWithValue(testLabelKeyManagedBy, LabelManagedBy))
				// standalone runtime: part-of is omitted
				Expect(labels).NotTo(HaveKey(LabelKeyPartOf))
			}

			podLabels := dep.Spec.Template.Labels
			Expect(podLabels).NotTo(HaveKey(LabelKeyOperatorVersion))
			Expect(podLabels).To(HaveKeyWithValue(LabelKeyComponent, ComponentRunner))
			Expect(podLabels).To(HaveKeyWithValue(LabelKeyVersion, version.GetQuarkusFlowRunnerVersion()))
			Expect(dep.Spec.Selector.MatchLabels).To(Equal(SelectorLabels(nn.Name)))
			Expect(rt.Status.Selector).To(Equal(labels.Set(SelectorLabels(nn.Name)).String()))
		})

		It("keeps the operator-version label off the pod template even when the CR carries it", func() {
			nn = createRuntime(ctx, "test-labels-owner", ephemeralSpec())
			rt := reconcileAndFetch(ctx, r, nn)
			Expect(rt.Labels).To(HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))

			rt = reconcileAndFetch(ctx, r, nn)
			Expect(rt.Labels).To(HaveKeyWithValue(LabelKeyOperatorVersion, version.GetOperatorVersion()))
			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.Spec.Template.Labels).NotTo(HaveKey(LabelKeyOperatorVersion))
		})

		It("stamps the version as custom when the user overrides the image", func() {
			spec := ephemeralSpec()
			spec.Image = "my-registry.io/my-runner:1.0"
			nn = createRuntime(ctx, "test-labels-custom", spec)
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.Labels).To(HaveKeyWithValue(LabelKeyVersion, LabelVersionCustom))
			Expect(dep.Spec.Template.Labels).To(HaveKeyWithValue(LabelKeyVersion, LabelVersionCustom))
		})

		It("resolves the runner image from RELATED_IMAGE_* and keeps the canonical version label", func() {
			const minimalImage = "registry.example.com/runner@sha256:0000000000000000000000000000000000000000000000000000000000000004"
			GinkgoT().Setenv(logicv1.EnvRelatedImageFlowRunnerMinimal, minimalImage)
			nn = createRuntime(ctx, "test-labels-related", ephemeralSpec())
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(mainContainer(&dep).Image).To(Equal(minimalImage))
			Expect(dep.Labels).To(HaveKeyWithValue(LabelKeyVersion, version.GetQuarkusFlowRunnerVersion()))
			Expect(dep.Spec.Template.Labels).To(HaveKeyWithValue(LabelKeyVersion, version.GetQuarkusFlowRunnerVersion()))
			for k, v := range dep.Labels {
				Expect(validation.IsValidLabelValue(v)).To(BeEmpty(), k)
			}
		})

		It("keeps name, instance, managed-by and the selectors unchanged", func() {
			nn = createRuntime(ctx, "test-labels-regression", ephemeralSpec())
			rt := reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			var svc corev1.Service
			Expect(k8sClient.Get(ctx, nn, &svc)).To(Succeed())
			for _, labels := range []map[string]string{dep.Labels, dep.Spec.Template.Labels, svc.Labels} {
				Expect(labels).To(HaveKeyWithValue(testLabelKeyName, nn.Name))
				Expect(labels).To(HaveKeyWithValue(testLabelKeyManagedBy, LabelManagedBy))
			}
			Expect(dep.Spec.Selector.MatchLabels).To(Equal(SelectorLabels(nn.Name)))
			Expect(svc.Spec.Selector).To(Equal(SelectorLabels(nn.Name)))
			Expect(rt.Status.Selector).To(Equal(labels.Set(SelectorLabels(nn.Name)).String()))
		})

		It("uses the user part-of label when the runtime has no platformRef", func() {
			nn = types.NamespacedName{Name: "test-labels-partof", Namespace: testNamespace}
			rt := &logicv1.LogicFlowRuntime{
				ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace, Labels: map[string]string{LabelKeyPartOf: "my-app"}},
				Spec:       ephemeralSpec(),
			}
			Expect(k8sClient.Create(ctx, rt)).To(Succeed())
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.Labels).To(HaveKeyWithValue(LabelKeyPartOf, "my-app"))
			Expect(dep.Spec.Template.Labels).To(HaveKeyWithValue(LabelKeyPartOf, "my-app"))
		})
	})

	Context("Platform runtime defaults", func() {
		const platformName = "test-defaults-platform"
		var r *LogicFlowRuntimeReconciler
		var nn types.NamespacedName

		deletePlatform := func() {
			clp := &logicv1.ClusterLogicPlatform{}
			err := k8sClient.Get(ctx, types.NamespacedName{Name: platformName}, clp)
			if errors.IsNotFound(err) {
				return
			}
			Expect(err).NotTo(HaveOccurred())
			Expect(k8sClient.Delete(ctx, clp)).To(Succeed())
		}

		BeforeEach(func() {
			r = newReconciler()
			deletePlatform()
			clp := &logicv1.ClusterLogicPlatform{
				ObjectMeta: metav1.ObjectMeta{Name: platformName},
				Spec: logicv1.ClusterLogicPlatformSpec{
					TargetNamespace: testNamespace,
					Runtime: &logicv1.RuntimePlatformSpec{
						Defaults: &logicv1.ApplicationDefaultsSpec{
							ImagePullPolicy: corev1.PullAlways,
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("256Mi")},
							},
							PodTemplate: logicv1.PodTemplateDefaultsSpec{
								Metadata: &logicv1.PodTemplateMetadata{Labels: map[string]string{"team": "platform"}},
							},
							Container: logicv1.ContainerDefaultsSpec{
								Env: []logicv1.EnvVarDefault{
									{Name: "PLATFORM_ONLY", Value: "pf"},
									{Name: "SHARED", Value: "pf"},
								},
							},
						},
					},
				},
			}
			Expect(k8sClient.Create(ctx, clp)).To(Succeed())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
			deletePlatform()
		})

		It("should apply the platform defaults to the Deployment", func() {
			spec := ephemeralSpec()
			spec.PlatformRef = &logicv1.PlatformReference{Name: platformName}
			nn = createRuntime(ctx, "test-defaults-applied", spec)

			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			c := mainContainer(&dep)
			Expect(c.ImagePullPolicy).To(Equal(corev1.PullAlways))
			Expect(c.Resources.Requests.Memory().String()).To(Equal("256Mi"))
			Expect(findEnvVar(c.Env, "PLATFORM_ONLY")).NotTo(BeNil())
			Expect(findEnvVar(c.Env, "PLATFORM_ONLY").Value).To(Equal("pf"))
			Expect(dep.Spec.Template.Labels).To(HaveKeyWithValue("team", "platform"))
		})

		It("should let the runtime win over the platform defaults", func() {
			spec := ephemeralSpec()
			spec.PlatformRef = &logicv1.PlatformReference{Name: platformName}
			spec.ImagePullPolicy = corev1.PullNever
			spec.Container.Env = []corev1.EnvVar{{Name: "SHARED", Value: "rt"}}
			nn = createRuntime(ctx, "test-defaults-runtime-wins", spec)

			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			c := mainContainer(&dep)
			Expect(c.ImagePullPolicy).To(Equal(corev1.PullNever))
			shared := 0
			for _, e := range c.Env {
				if e.Name == "SHARED" {
					shared++
					Expect(e.Value).To(Equal("rt"))
				}
			}
			Expect(shared).To(Equal(1))
			Expect(findEnvVar(c.Env, "PLATFORM_ONLY")).NotTo(BeNil())
		})

		It("should not apply any platform defaults without a platformRef", func() {
			nn = createRuntime(ctx, "test-defaults-no-ref", ephemeralSpec())

			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			c := mainContainer(&dep)
			Expect(c.ImagePullPolicy).To(Equal(DefaultImagePullPolicy))
			Expect(findEnvVar(c.Env, "PLATFORM_ONLY")).To(BeNil())
			Expect(dep.Spec.Template.Labels).NotTo(HaveKey("team"))
		})

		It("should fail when the referenced platform does not exist", func() {
			spec := ephemeralSpec()
			spec.PlatformRef = &logicv1.PlatformReference{Name: "does-not-exist"}
			nn = createRuntime(ctx, "test-defaults-missing-platform", spec)

			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})

			Expect(err).To(HaveOccurred())
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})
	})

	Context("With persistence", func() {
		const name = "test-persist"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			createSourceDBSecret(ctx)
			nn = createRuntime(ctx, name, persistenceSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
		})

		It("should create a Deployment with the standard runner image", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			c := mainContainer(&dep)

			expectedImage := logicv1.ResolveFlowRunnerImage(logicv1.ImageVariantStandard)
			Expect(c.Image).To(Equal(expectedImage))
		})

		It("should include persistence environment variables", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			envs := mainContainer(&dep).Env

			schema := findEnvVar(envs, "QUARKUS_HIBERNATE_ORM_DATABASE_DEFAULT_SCHEMA")
			Expect(schema).NotTo(BeNil())
			Expect(schema.Value).To(Equal("public"))

			user := findEnvVar(envs, "QUARKUS_DATASOURCE_USERNAME")
			Expect(user).NotTo(BeNil())
			Expect(user.ValueFrom.SecretKeyRef.Name).To(Equal("pg-creds"))
			Expect(user.ValueFrom.SecretKeyRef.Key).To(Equal("POSTGRESQL_USER"))

			password := findEnvVar(envs, "QUARKUS_DATASOURCE_PASSWORD")
			Expect(password).NotTo(BeNil())
			Expect(password.ValueFrom.SecretKeyRef.Name).To(Equal("pg-creds"))

			jdbcURL := findEnvVar(envs, "QUARKUS_DATASOURCE_JDBC_URL")
			Expect(jdbcURL).NotTo(BeNil())
			Expect(jdbcURL.Value).To(Equal("jdbc:postgresql://pg:5432/logicflow?currentSchema=public"))

			quartzUser := findEnvVar(envs, "QUARKUS_DATASOURCE_FLOW_QUARTZ_USERNAME")
			Expect(quartzUser).NotTo(BeNil())
			Expect(quartzUser.ValueFrom.SecretKeyRef.Name).To(Equal("pg-creds"))

			quartzURL := findEnvVar(envs, "QUARKUS_DATASOURCE_FLOW_QUARTZ_JDBC_URL")
			Expect(quartzURL).NotTo(BeNil())
			Expect(quartzURL.Value).To(Equal("jdbc:postgresql://pg:5432/logicflow?currentSchema=quartz"))
		})
	})

	Context("With API_KEY security", func() {
		const name = "test-apikey"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			mode := logicv1.PersistenceModeEphemeral
			nn = createRuntime(ctx, name, logicv1.LogicFlowRuntimeSpec{
				PersistenceMode: &mode,
				Security: logicv1.RuntimeSecuritySpec{
					Type: logicv1.RuntimeSecurityAPIKey,
					APIKey: &logicv1.APIKeyAuthSpec{
						Keys: []logicv1.APIKeySpec{
							{
								Name:      "svc-key",
								SecretRef: logicv1.SecretKeySelector{Name: "api-secret", Key: "token"},
								Roles:     []logicv1.RuntimeSecurityRole{logicv1.RuntimeSecurityRoleAdmin},
							},
						},
					},
				},
			})
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should include API key security environment variables", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			envs := mainContainer(&dep).Env

			secType := findEnvVar(envs, "QUARKUS_FLOW_RUNNER_SECURITY_TYPE")
			Expect(secType).NotTo(BeNil())
			Expect(secType.Value).To(Equal("api-key"))

			secretEnv := findEnvVar(envs, `QUARKUS_FLOW_RUNNER_SECURITY_API_KEYS__"svc-key"__SECRET`)
			Expect(secretEnv).NotTo(BeNil())
			Expect(secretEnv.ValueFrom.SecretKeyRef.Name).To(Equal("api-secret"))
			Expect(secretEnv.ValueFrom.SecretKeyRef.Key).To(Equal("token"))

			rolesEnv := findEnvVar(envs, `QUARKUS_FLOW_RUNNER_SECURITY_API_KEYS__"svc-key"__ROLES`)
			Expect(rolesEnv).NotTo(BeNil())
			Expect(rolesEnv.Value).To(Equal("flow-admin"))

			nsEnv := findEnvVar(envs, `QUARKUS_FLOW_RUNNER_SECURITY_API_KEYS__"svc-key"__NAMESPACES`)
			Expect(nsEnv).NotTo(BeNil())
			Expect(nsEnv.Value).To(Equal("*"))
		})
	})

	Context("Status derivation with patched Deployment", func() {
		const name = "test-status"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should set Phase=Ready when deployment is available with replicas", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			dep.Status.Replicas = 1
			dep.Status.ReadyReplicas = 1
			dep.Status.Conditions = []appsv1.DeploymentCondition{
				{
					Type:    appsv1.DeploymentAvailable,
					Status:  corev1.ConditionTrue,
					Reason:  "MinimumReplicasAvailable",
					Message: "Deployment has minimum availability.",
				},
			}
			Expect(k8sClient.Status().Update(ctx, &dep)).To(Succeed())

			rt := reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.Replicas).To(Equal(int32(1)))
			Expect(rt.Status.ReadyReplicas).To(Equal(int32(1)))

			depCond := meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionDeploymentAvailable)
			Expect(depCond).NotTo(BeNil())
			Expect(depCond.Status).To(Equal(metav1.ConditionTrue))

			Expect(rt.Status.Phase).To(Equal(logicv1.ApplicationPhaseReady))
		})

		It("should set Phase=Failed on ProgressDeadlineExceeded", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			dep.Status.Conditions = []appsv1.DeploymentCondition{
				{
					Type:    appsv1.DeploymentProgressing,
					Status:  corev1.ConditionFalse,
					Reason:  logicv1.ReasonProgressDeadlineExceeded,
					Message: "timed out",
				},
			}
			Expect(k8sClient.Status().Update(ctx, &dep)).To(Succeed())

			rt := reconcileAndFetch(ctx, r, nn)

			depCond := meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionDeploymentAvailable)
			Expect(depCond).NotTo(BeNil())
			Expect(depCond.Status).To(Equal(metav1.ConditionFalse))
			Expect(depCond.Reason).To(Equal(logicv1.ReasonProgressDeadlineExceeded))

			Expect(rt.Status.Phase).To(Equal(logicv1.ApplicationPhaseFailed))
		})

		It("should propagate Replicas and ReadyReplicas from Deployment status", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			dep.Status.Replicas = 3
			dep.Status.ReadyReplicas = 2
			Expect(k8sClient.Status().Update(ctx, &dep)).To(Succeed())

			rt := reconcileAndFetch(ctx, r, nn)
			Expect(rt.Status.Replicas).To(Equal(int32(3)))
			Expect(rt.Status.ReadyReplicas).To(Equal(int32(2)))
		})
	})

	Context("Idempotency", func() {
		const name = "test-idempotent"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should produce the same result on repeated reconciliation", func() {
			rt1 := reconcileAndFetch(ctx, r, nn)
			phase1 := rt1.Status.Phase
			gen1 := rt1.Status.ObservedGeneration
			condCount1 := len(rt1.Status.Conditions)

			rt2 := reconcileAndFetch(ctx, r, nn)
			Expect(rt2.Status.Phase).To(Equal(phase1))
			Expect(rt2.Status.ObservedGeneration).To(Equal(gen1))
			Expect(rt2.Status.Conditions).To(HaveLen(condCount1))
		})
	})

	Context("CR not found", func() {
		It("should return success for a missing CR", func() {
			r := newReconciler()
			nn := types.NamespacedName{Name: "does-not-exist", Namespace: testNamespace}

			result, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(Equal(reconcile.Result{}))

			var dep appsv1.Deployment
			err = k8sClient.Get(ctx, nn, &dep)
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})
	})

	Context("Spec updates via SSA", func() {
		const name = "test-ssa"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should update the Deployment when spec image changes", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(mainContainer(&dep).Image).To(Equal(logicv1.ResolveFlowRunnerImage(logicv1.ImageVariantMinimal)))

			var rt logicv1.LogicFlowRuntime
			Expect(k8sClient.Get(ctx, nn, &rt)).To(Succeed())
			rt.Spec.Image = "custom-registry/my-runner:2.0"
			Expect(k8sClient.Update(ctx, &rt)).To(Succeed())

			reconcileAndFetch(ctx, r, nn)

			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(mainContainer(&dep).Image).To(Equal("custom-registry/my-runner:2.0"))
		})

		It("should update ObservedGeneration after spec change", func() {
			rt := reconcileAndFetch(ctx, r, nn)
			gen1 := rt.Status.ObservedGeneration

			Expect(k8sClient.Get(ctx, nn, rt)).To(Succeed())
			rt.Spec.Image = "custom-registry/my-runner:3.0"
			Expect(k8sClient.Update(ctx, rt)).To(Succeed())

			rt = reconcileAndFetch(ctx, r, nn)
			Expect(rt.Status.ObservedGeneration).To(BeNumerically(">", gen1))
			Expect(rt.Status.ObservedGeneration).To(Equal(rt.Generation))
		})
	})

	Context("Source path env var", func() {
		const name = "test-source-path"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should always set QUARKUS_FLOW_RUNNER_SOURCE_PATH", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			c := mainContainer(&dep)
			env := findEnvVar(c.Env, "QUARKUS_FLOW_RUNNER_SOURCE_PATH")
			Expect(env).NotTo(BeNil())
			Expect(env.Value).To(Equal(WorkflowMountPath))
		})

		It("should have empty definitions and configMapRefs with no ConfigMaps", func() {
			rt := reconcileAndFetch(ctx, r, nn)
			Expect(rt.Status.Definitions).To(BeEmpty())
			Expect(rt.Status.ConfigMapRefs).To(BeEmpty())
		})
	})

	Context("With one workflow ConfigMap", func() {
		const name = "test-one-cm"
		const cmName = "lfd-payment-processor"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
			createFlowConfigMap(ctx, cmName, name, "payment-processor", "1.0.0")
		})
		AfterEach(func() {
			deleteConfigMap(ctx, cmName)
			deleteRuntime(ctx, nn)
		})

		It("should add a volume for the ConfigMap", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())

			vol := findVolume(&dep, cmName)
			Expect(vol).NotTo(BeNil(), "volume for ConfigMap not found")
			Expect(vol.ConfigMap).NotTo(BeNil())
			Expect(vol.ConfigMap.Name).To(Equal(cmName))
		})

		It("should add a volumeMount for the ConfigMap", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			c := mainContainer(&dep)

			vm := findVolumeMount(c, cmName)
			Expect(vm).NotTo(BeNil(), "volumeMount for ConfigMap not found")
			Expect(vm.MountPath).To(Equal(WorkflowMountPath + "/" + cmName))
			Expect(vm.SubPath).To(BeEmpty())
			Expect(vm.ReadOnly).To(BeTrue())
		})

		It("should populate status.definitions with workflow metadata", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.Definitions).To(HaveLen(1))
			Expect(rt.Status.Definitions[0].Name).To(Equal("payment-processor"))
			Expect(rt.Status.Definitions[0].Version).To(Equal("1.0.0"))
		})

		It("should populate status.configMapRefs", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.ConfigMapRefs).To(HaveLen(1))
			Expect(rt.Status.ConfigMapRefs[0].Name).To(Equal(cmName))
		})
	})

	Context("With multiple workflow ConfigMaps", func() {
		const name = "test-multi-cm"
		const cm1Name = "lfd-order-flow"
		const cm2Name = "lfd-payment-processor"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
			createFlowConfigMap(ctx, cm1Name, name, "order-flow", "2.0.0")
			createFlowConfigMap(ctx, cm2Name, name, "payment-processor", "1.0.0")
		})
		AfterEach(func() {
			deleteConfigMap(ctx, cm1Name)
			deleteConfigMap(ctx, cm2Name)
			deleteRuntime(ctx, nn)
		})

		It("should add volumes sorted by name", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())

			var flowVols []string
			for _, v := range dep.Spec.Template.Spec.Volumes {
				if strings.HasPrefix(v.Name, ConfigMapPrefix) {
					flowVols = append(flowVols, v.Name)
				}
			}
			Expect(flowVols).To(Equal([]string{cm1Name, cm2Name}))
		})

		It("should populate status with all definitions sorted by ConfigMap name", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.Definitions).To(HaveLen(2))
			Expect(rt.Status.Definitions[0].Name).To(Equal("order-flow"))
			Expect(rt.Status.Definitions[1].Name).To(Equal("payment-processor"))
			Expect(rt.Status.ConfigMapRefs).To(HaveLen(2))
			Expect(rt.Status.ConfigMapRefs[0].Name).To(Equal(cm1Name))
			Expect(rt.Status.ConfigMapRefs[1].Name).To(Equal(cm2Name))
		})
	})

	Context("ConfigMap lifecycle", func() {
		const name = "test-cm-lifecycle"
		const cmName = "lfd-lifecycle-wf"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteConfigMap(ctx, cmName)
			deleteRuntime(ctx, nn)
		})

		It("should add volume when ConfigMap appears after initial reconcile", func() {
			rt := reconcileAndFetch(ctx, r, nn)
			Expect(rt.Status.Definitions).To(BeEmpty())

			createFlowConfigMap(ctx, cmName, name, "lifecycle-wf", "1.0.0")
			rt = reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.Definitions).To(HaveLen(1))
			Expect(rt.Status.ConfigMapRefs).To(HaveLen(1))

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(findVolume(&dep, cmName)).NotTo(BeNil())
		})

		It("should remove volume when ConfigMap is deleted", func() {
			createFlowConfigMap(ctx, cmName, name, "lifecycle-wf", "1.0.0")
			rt := reconcileAndFetch(ctx, r, nn)
			Expect(rt.Status.Definitions).To(HaveLen(1))

			deleteConfigMap(ctx, cmName)
			rt = reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.Definitions).To(BeEmpty())
			Expect(rt.Status.ConfigMapRefs).To(BeEmpty())

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(findVolume(&dep, cmName)).To(BeNil())
		})
	})

	Context("ConfigMap with wrong runtime-ref", func() {
		const name = "test-wrong-ref"
		const cmName = "lfd-wrong-ref-wf"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
			createFlowConfigMap(ctx, cmName, "other-runtime", "wrong-ref-wf", "1.0.0")
		})
		AfterEach(func() {
			deleteConfigMap(ctx, cmName)
			deleteRuntime(ctx, nn)
		})

		It("should not include ConfigMap in volumes or status", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.Definitions).To(BeEmpty())
			Expect(rt.Status.ConfigMapRefs).To(BeEmpty())

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(findVolume(&dep, cmName)).To(BeNil())
		})
	})

	Context("Idempotency with ConfigMaps", func() {
		const name = "test-idem-cm"
		const cmName = "lfd-idem-wf"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
			createFlowConfigMap(ctx, cmName, name, "idem-wf", "1.0.0")
		})
		AfterEach(func() {
			deleteConfigMap(ctx, cmName)
			deleteRuntime(ctx, nn)
		})

		It("should produce the same result on repeated reconciliation with ConfigMaps", func() {
			rt1 := reconcileAndFetch(ctx, r, nn)
			Expect(rt1.Status.Definitions).To(HaveLen(1))

			rt2 := reconcileAndFetch(ctx, r, nn)
			Expect(rt2.Status.Definitions).To(HaveLen(1))
			Expect(rt2.Status.Definitions[0].Name).To(Equal(rt1.Status.Definitions[0].Name))
			Expect(rt2.Status.ConfigMapRefs).To(HaveLen(1))
			Expect(rt2.Status.ConfigMapRefs[0].Name).To(Equal(rt1.Status.ConfigMapRefs[0].Name))
		})
	})

	Context("Lease creation with persistence", func() {
		const name = "test-lease"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			createSourceDBSecret(ctx)
			nn = createRuntime(ctx, name, persistenceSpec())
		})
		AfterEach(func() {
			deleteLeases(ctx, name)
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
		})

		It("should create one lease for default replicas", func() {
			reconcileAndFetch(ctx, r, nn)

			leases := listLeases(ctx, name)
			Expect(leases).To(HaveLen(1))
			Expect(leases[0].Name).To(Equal(fmt.Sprintf(LeaseMemberNameFmt, name, 0)))
			Expect(*leases[0].Spec.LeaseDurationSeconds).To(Equal(LeaseDuration))
			Expect(leases[0].Spec.HolderIdentity).To(BeNil())
		})

		It("should set correct labels on leases", func() {
			reconcileAndFetch(ctx, r, nn)

			leases := listLeases(ctx, name)
			Expect(leases[0].Labels).To(HaveKeyWithValue(testLabelKeyManagedBy, DurableManagedByValue))
			Expect(leases[0].Labels).To(HaveKeyWithValue("app.kubernetes.io/component", DurableComponentValue))
			Expect(leases[0].Labels).To(HaveKeyWithValue(LabelDurablePool, name))
			Expect(leases[0].Labels).To(HaveKeyWithValue(LabelDurableIsLeader, "false"))
		})

		It("should set Deployment owner reference on leases", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())

			leases := listLeases(ctx, name)
			Expect(leases[0].OwnerReferences).To(HaveLen(1))
			Expect(leases[0].OwnerReferences[0].Kind).To(Equal("Deployment"))
			Expect(leases[0].OwnerReferences[0].Name).To(Equal(name))
			Expect(leases[0].OwnerReferences[0].UID).To(Equal(dep.UID))
			Expect(*leases[0].OwnerReferences[0].Controller).To(BeFalse())
		})

		It("should set LeaseReady condition and LeaseReplicas", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			Expect(rt.Status.LeaseReplicas).To(Equal(int32(1)))

			leaseCond := meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionLeaseReady)
			Expect(leaseCond).NotTo(BeNil())
			Expect(leaseCond.Status).To(Equal(metav1.ConditionTrue))
		})
	})

	Context("No leases without persistence", func() {
		const name = "test-no-lease"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should not create any leases", func() {
			reconcileAndFetch(ctx, r, nn)

			leases := listLeases(ctx, name)
			Expect(leases).To(BeEmpty())
		})

		It("should not set LeaseReady condition", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			leaseCond := meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionLeaseReady)
			Expect(leaseCond).To(BeNil())
		})
	})

	Context("Lease scaling", func() {
		const name = "test-lease-scale"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			createSourceDBSecret(ctx)
			nn = createRuntime(ctx, name, persistenceSpec())
		})
		AfterEach(func() {
			deleteLeases(ctx, name)
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
		})

		It("should create additional leases on scale up", func() {
			reconcileAndFetch(ctx, r, nn)
			Expect(listLeases(ctx, name)).To(HaveLen(1))

			var rt logicv1.LogicFlowRuntime
			Expect(k8sClient.Get(ctx, nn, &rt)).To(Succeed())
			replicas := int32(3)
			rt.Spec.Replicas = &replicas
			Expect(k8sClient.Update(ctx, &rt)).To(Succeed())

			rt2 := reconcileAndFetch(ctx, r, nn)
			leases := listLeases(ctx, name)
			Expect(leases).To(HaveLen(3))
			Expect(rt2.Status.LeaseReplicas).To(Equal(int32(3)))
		})

		It("should persist leases across scale down", func() {
			var rt logicv1.LogicFlowRuntime
			Expect(k8sClient.Get(ctx, nn, &rt)).To(Succeed())
			replicas := int32(3)
			rt.Spec.Replicas = &replicas
			Expect(k8sClient.Update(ctx, &rt)).To(Succeed())
			reconcileAndFetch(ctx, r, nn)
			Expect(listLeases(ctx, name)).To(HaveLen(3))

			Expect(k8sClient.Get(ctx, nn, &rt)).To(Succeed())
			replicas = int32(1)
			rt.Spec.Replicas = &replicas
			Expect(k8sClient.Update(ctx, &rt)).To(Succeed())

			rt2 := reconcileAndFetch(ctx, r, nn)
			leases := listLeases(ctx, name)
			// Leases persist across scale-down
			Expect(leases).To(HaveLen(3), "all leases should persist across scale-down")
			Expect(rt2.Status.LeaseReplicas).To(Equal(int32(1)))
		})

		It("should not delete a lease held by a running pod on scale down", func() {
			var rt logicv1.LogicFlowRuntime
			Expect(k8sClient.Get(ctx, nn, &rt)).To(Succeed())
			replicas := int32(3)
			rt.Spec.Replicas = &replicas
			Expect(k8sClient.Update(ctx, &rt)).To(Succeed())
			reconcileAndFetch(ctx, r, nn)
			Expect(listLeases(ctx, name)).To(HaveLen(3))

			podName := name + "-pod-survivor"
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name:      podName,
					Namespace: testNamespace,
					Labels:    SelectorLabels(name),
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{Name: "runner", Image: "busybox"}},
				},
			}
			Expect(k8sClient.Create(ctx, pod)).To(Succeed())
			defer func() { _ = k8sClient.Delete(ctx, pod) }()

			lease02Name := fmt.Sprintf(LeaseMemberNameFmt, name, 2)
			var lease02 coordinationv1.Lease
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: lease02Name, Namespace: testNamespace}, &lease02)).To(Succeed())
			lease02.Spec.HolderIdentity = &podName
			Expect(k8sClient.Update(ctx, &lease02)).To(Succeed())

			Expect(k8sClient.Get(ctx, nn, &rt)).To(Succeed())
			replicas = int32(1)
			rt.Spec.Replicas = &replicas
			Expect(k8sClient.Update(ctx, &rt)).To(Succeed())

			reconcileAndFetch(ctx, r, nn)
			leases := listLeases(ctx, name)

			// All leases persist, including held and unheld
			leaseNames := make([]string, len(leases))
			for i := range leases {
				leaseNames[i] = leases[i].Name
			}
			Expect(leaseNames).To(ContainElement(lease02Name), "held lease must persist")

			// All 3 leases persist across scale-down
			Expect(leases).To(HaveLen(3), "all leases should persist across scale-down")
		})
	})

	Context("Lease idempotency", func() {
		const name = "test-lease-idem"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			createSourceDBSecret(ctx)
			nn = createRuntime(ctx, name, persistenceSpec())
		})
		AfterEach(func() {
			deleteLeases(ctx, name)
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
		})

		It("should produce the same leases on repeated reconciliation", func() {
			reconcileAndFetch(ctx, r, nn)
			leases1 := listLeases(ctx, name)
			Expect(leases1).To(HaveLen(1))

			reconcileAndFetch(ctx, r, nn)
			leases2 := listLeases(ctx, name)
			Expect(leases2).To(HaveLen(1))
			Expect(leases2[0].Name).To(Equal(leases1[0].Name))
			Expect(leases2[0].UID).To(Equal(leases1[0].UID))
		})
	})

	Context("Durable env vars on Deployment", func() {
		const name = "test-durable-env"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			nn = createRuntime(ctx, name, persistenceSpec())
		})
		AfterEach(func() {
			deleteLeases(ctx, name)
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
		})

		It("should set durable env vars when persistence is configured", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			c := mainContainer(&dep)

			leader := findEnvVar(c.Env, "QUARKUS_FLOW_DURABLE_KUBE_LEASE_LEADER_ENABLED")
			Expect(leader).NotTo(BeNil())
			Expect(leader.Value).To(Equal("false"))

			pool := findEnvVar(c.Env, "QUARKUS_FLOW_DURABLE_KUBE_POOL_NAME")
			Expect(pool).NotTo(BeNil())
			Expect(pool.Value).To(Equal(name))

			podName := findEnvVar(c.Env, "POD_NAME")
			Expect(podName).NotTo(BeNil())
			Expect(podName.ValueFrom.FieldRef.FieldPath).To(Equal("metadata.name"))

			podNs := findEnvVar(c.Env, "POD_NAMESPACE")
			Expect(podNs).NotTo(BeNil())
			Expect(podNs.ValueFrom.FieldRef.FieldPath).To(Equal("metadata.namespace"))
		})

		It("should not set durable env vars without persistence", func() {
			deleteLeases(ctx, name)

			deleteRuntime(ctx, nn)

			nn = createRuntime(ctx, "test-no-durable-env", ephemeralSpec())
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-no-durable-env", Namespace: testNamespace}, &dep)).To(Succeed())
			c := mainContainer(&dep)

			Expect(findEnvVar(c.Env, "QUARKUS_FLOW_DURABLE_KUBE_LEASE_LEADER_ENABLED")).To(BeNil())
			Expect(findEnvVar(c.Env, "QUARKUS_FLOW_DURABLE_KUBE_POOL_NAME")).To(BeNil())

			deleteRuntime(ctx, types.NamespacedName{Name: "test-no-durable-env", Namespace: testNamespace})
		})
	})

	Context("Deployment strategy with persistence", func() {
		const name = "test-strategy"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			createSourceDBSecret(ctx)
			nn = createRuntime(ctx, name, persistenceSpec())
		})
		AfterEach(func() {
			deleteLeases(ctx, name)
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
		})

		It("should use Recreate strategy for single replica", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.Spec.Strategy.Type).To(Equal(appsv1.RecreateDeploymentStrategyType))
		})

		It("should use RollingUpdate with maxUnavailable=1 for multiple replicas", func() {
			var rt logicv1.LogicFlowRuntime
			Expect(k8sClient.Get(ctx, nn, &rt)).To(Succeed())
			replicas := int32(3)
			rt.Spec.Replicas = &replicas
			Expect(k8sClient.Update(ctx, &rt)).To(Succeed())

			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.Spec.Strategy.Type).To(Equal(appsv1.RollingUpdateDeploymentStrategyType))
			Expect(dep.Spec.Strategy.RollingUpdate).NotTo(BeNil())
			Expect(dep.Spec.Strategy.RollingUpdate.MaxUnavailable.IntValue()).To(Equal(1))
			Expect(dep.Spec.Strategy.RollingUpdate.MaxSurge.IntValue()).To(Equal(1))
		})
	})

	Context("Deployment strategy without persistence", func() {
		const name = "test-no-strategy"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should not override the default strategy", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.Spec.Strategy.Type).To(Equal(appsv1.RollingUpdateDeploymentStrategyType))
		})
	})

	Context("Pod RBAC with persistence", func() {
		const name = "test-rbac"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			createSourceDBSecret(ctx)
			nn = createRuntime(ctx, name, persistenceSpec())
		})
		AfterEach(func() {
			deleteLeases(ctx, name)
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
		})

		It("should create a ServiceAccount", func() {
			reconcileAndFetch(ctx, r, nn)

			var sa corev1.ServiceAccount
			Expect(k8sClient.Get(ctx, nn, &sa)).To(Succeed())
			Expect(sa.OwnerReferences).To(HaveLen(1))
			Expect(sa.OwnerReferences[0].Kind).To(Equal(logicv1.LogicFlowRuntimeKind))
		})

		It("should create a RoleBinding", func() {
			reconcileAndFetch(ctx, r, nn)

			var rb rbacv1.RoleBinding
			rbNN := types.NamespacedName{Name: name + "-durable", Namespace: testNamespace}
			Expect(k8sClient.Get(ctx, rbNN, &rb)).To(Succeed())
			Expect(rb.RoleRef.Name).To(Equal(ClusterRoleDurable))
			Expect(rb.RoleRef.Kind).To(Equal("ClusterRole"))
			Expect(rb.Subjects).To(HaveLen(1))
			Expect(rb.Subjects[0].Name).To(Equal(name))
			Expect(rb.Subjects[0].Kind).To(Equal("ServiceAccount"))
			Expect(rb.OwnerReferences).To(HaveLen(1))
			Expect(rb.OwnerReferences[0].Kind).To(Equal(logicv1.LogicFlowRuntimeKind))
		})

		It("should set serviceAccountName on the Deployment", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.Spec.Template.Spec.ServiceAccountName).To(Equal(name))
		})
	})

	Context("No RBAC without persistence", func() {
		const name = "test-no-rbac"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
		})

		It("should not create ServiceAccount or RoleBinding", func() {
			reconcileAndFetch(ctx, r, nn)

			var sa corev1.ServiceAccount
			err := k8sClient.Get(ctx, nn, &sa)
			Expect(errors.IsNotFound(err)).To(BeTrue())

			var rb rbacv1.RoleBinding
			rbNN := types.NamespacedName{Name: name + "-durable", Namespace: testNamespace}
			err = k8sClient.Get(ctx, rbNN, &rb)
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})

		It("should not set serviceAccountName on the Deployment", func() {
			reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(dep.Spec.Template.Spec.ServiceAccountName).To(BeEmpty())
		})
	})

	Context("DB Secret replication", func() {
		const name = "test-secret-replication"
		const runtimeNamespace = "kube-system" // Use existing namespace different from testNamespace
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler
		const sourceSecretName = "pg-creds"

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			// Create source secret in the platform's target namespace (testNamespace) with custom data
			deleteSourceDBSecret(ctx, sourceSecretName)
			sourceSecret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      sourceSecretName,
					Namespace: testNamespace,
				},
				Type: corev1.SecretTypeOpaque,
				Data: map[string][]byte{
					"POSTGRESQL_USER":     []byte("testuser"),
					"POSTGRESQL_PASSWORD": []byte("testpass"),
				},
			}
			Expect(k8sClient.Create(ctx, sourceSecret)).To(Succeed())
			// Create runtime in kube-system to test cross-namespace secret replication
			nn = types.NamespacedName{Name: name, Namespace: runtimeNamespace}
			rt := &logicv1.LogicFlowRuntime{
				ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: runtimeNamespace},
				Spec:       persistenceSpec(),
			}
			Expect(k8sClient.Create(ctx, rt)).To(Succeed())
		})
		AfterEach(func() {
			deleteLeases(ctx, name)
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
			deleteSourceDBSecret(ctx, sourceSecretName)
			// Clean up replica secret in kube-system
			replicaSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: sourceSecretName, Namespace: runtimeNamespace}}
			_ = k8sClient.Delete(ctx, replicaSecret) // Ignore error if it doesn't exist
		})

		It("should create a replica secret in the runtime's namespace", func() {
			reconcileAndFetch(ctx, r, nn)

			var secret corev1.Secret
			secretNN := types.NamespacedName{Name: sourceSecretName, Namespace: nn.Namespace}
			Expect(k8sClient.Get(ctx, secretNN, &secret)).To(Succeed())
			Expect(secret.Name).To(Equal(sourceSecretName))
			Expect(secret.Data).To(HaveKeyWithValue("POSTGRESQL_USER", []byte("testuser")))
			Expect(secret.Data).To(HaveKeyWithValue("POSTGRESQL_PASSWORD", []byte("testpass")))
		})

		It("should set the correct secret type", func() {
			reconcileAndFetch(ctx, r, nn)

			var secret corev1.Secret
			secretNN := types.NamespacedName{Name: sourceSecretName, Namespace: nn.Namespace}
			Expect(k8sClient.Get(ctx, secretNN, &secret)).To(Succeed())
			Expect(secret.Type).To(Equal(corev1.SecretTypeOpaque))
		})

		It("should set owner reference to the runtime", func() {
			rt := reconcileAndFetch(ctx, r, nn)

			var secret corev1.Secret
			secretNN := types.NamespacedName{Name: sourceSecretName, Namespace: nn.Namespace}
			Expect(k8sClient.Get(ctx, secretNN, &secret)).To(Succeed())
			Expect(secret.OwnerReferences).To(HaveLen(1))
			Expect(secret.OwnerReferences[0].APIVersion).To(Equal(logicv1.GroupVersion.String()))
			Expect(secret.OwnerReferences[0].Kind).To(Equal(logicv1.LogicFlowRuntimeKind))
			Expect(secret.OwnerReferences[0].Name).To(Equal(name))
			Expect(secret.OwnerReferences[0].UID).To(Equal(rt.UID))
			Expect(*secret.OwnerReferences[0].Controller).To(BeTrue())
		})

		It("should label the replica as operator-managed", func() {
			reconcileAndFetch(ctx, r, nn)

			var secret corev1.Secret
			secretNN := types.NamespacedName{Name: sourceSecretName, Namespace: nn.Namespace}
			Expect(k8sClient.Get(ctx, secretNN, &secret)).To(Succeed())
			Expect(secret.Labels).To(HaveKeyWithValue("logic.kubesmarts.org/managed-by", "logic-operator"))
		})

		It("should sync source secret data on reconcile", func() {
			// First reconcile creates the replica
			reconcileAndFetch(ctx, r, nn)

			var secret corev1.Secret
			secretNN := types.NamespacedName{Name: sourceSecretName, Namespace: nn.Namespace}
			Expect(k8sClient.Get(ctx, secretNN, &secret)).To(Succeed())
			Expect(secret.Data["POSTGRESQL_USER"]).To(Equal([]byte("testuser")))

			// Update the source secret
			var sourceSecret corev1.Secret
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: sourceSecretName, Namespace: testNamespace}, &sourceSecret)).To(Succeed())
			sourceSecret.Data["POSTGRESQL_USER"] = []byte("newuser")
			sourceSecret.Data["POSTGRESQL_PASSWORD"] = []byte("newpass")
			Expect(k8sClient.Update(ctx, &sourceSecret)).To(Succeed())

			// Reconcile again - replica should be updated
			reconcileAndFetch(ctx, r, nn)

			Expect(k8sClient.Get(ctx, secretNN, &secret)).To(Succeed())
			Expect(secret.Data["POSTGRESQL_USER"]).To(Equal([]byte("newuser")))
			Expect(secret.Data["POSTGRESQL_PASSWORD"]).To(Equal([]byte("newpass")))
		})

		It("should enqueue runtimes in other namespaces when the platform source secret changes", func() {
			requests := r.mapSecretToRuntimes(ctx, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: sourceSecretName, Namespace: testNamespace},
			})

			Expect(requests).To(ConsistOf(reconcile.Request{NamespacedName: nn}))
		})

		It("should ignore unrelated secrets in the platform namespace", func() {
			requests := r.mapSecretToRuntimes(ctx, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "unrelated-secret", Namespace: testNamespace},
			})

			Expect(requests).To(BeEmpty())
		})
	})

	Context("No DB Secret replication for ephemeral", func() {
		const name = "test-no-secret-ephemeral"
		const sourceSecretName = "pg-creds"
		var nn types.NamespacedName
		var r *LogicFlowRuntimeReconciler

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			// Create source secret
			sourceSecret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{
					Name:      sourceSecretName,
					Namespace: testNamespace,
				},
				Type: corev1.SecretTypeOpaque,
				Data: map[string][]byte{
					"POSTGRESQL_USER":     []byte("testuser"),
					"POSTGRESQL_PASSWORD": []byte("testpass"),
				},
			}
			Expect(k8sClient.Create(ctx, sourceSecret)).To(Succeed())
			nn = createRuntime(ctx, name, ephemeralSpec())
		})
		AfterEach(func() {
			deleteRuntime(ctx, nn)
			deleteClusterLogicPlatform(ctx)
			// Clean up source secret
			sourceSecret := &corev1.Secret{}
			_ = k8sClient.Get(ctx, client.ObjectKey{Name: sourceSecretName, Namespace: testNamespace}, sourceSecret)
			_ = k8sClient.Delete(ctx, sourceSecret)
		})

		It("should not create a replica secret for ephemeral runtime", func() {
			reconcileAndFetch(ctx, r, nn)

			var secret corev1.Secret
			err := k8sClient.Get(ctx, nn, &secret)
			Expect(errors.IsNotFound(err)).To(BeTrue())
		})
	})

	Context("Schema migration gating", func() {
		var r *LogicFlowRuntimeReconciler

		setRuntimeStrategy := func(strategy logicv1.DBMigrationStrategyType) {
			var clp logicv1.ClusterLogicPlatform
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-platform"}, &clp)).To(Succeed())
			clp.Spec.Runtime.Persistence.Runtime.DBMigrationStrategy = strategy
			Expect(k8sClient.Update(ctx, &clp)).To(Succeed())
		}
		setPlatformMigration := func(phase logicv1.MigrationPhase) {
			var clp logicv1.ClusterLogicPlatform
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: "test-platform"}, &clp)).To(Succeed())
			target := flowRunnerMigrationTargets(&clp)[0]
			clp.Status.DBMigrator = &logicv1.DBMigratorStatus{Migrations: []logicv1.DatastoreMigrationStatus{{
				Datastore: target.Datastore, JobRef: buildMigrationJob(&clp, target).Name, Phase: phase, Message: "boom",
			}}}
			Expect(k8sClient.Status().Update(ctx, &clp)).To(Succeed())
		}
		cleanup := func(nn types.NamespacedName) {
			deleteRuntime(ctx, nn)
			dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: nn.Name, Namespace: nn.Namespace}}
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, dep))).To(Succeed())
		}

		BeforeEach(func() {
			r = newReconciler()
			createClusterLogicPlatform(ctx)
			createSourceDBSecret(ctx)
			setRuntimeStrategy(logicv1.DBMigrationStrategyJob)
		})
		AfterEach(func() {
			deleteClusterLogicPlatform(ctx)
		})

		It("should withhold the Deployment until the platform migration completes", func() {
			nn := createRuntime(ctx, "test-migration-gated", persistenceSpec())
			defer cleanup(nn)

			rt := reconcileAndFetch(ctx, r, nn)
			var dep appsv1.Deployment
			Expect(errors.IsNotFound(k8sClient.Get(ctx, nn, &dep))).To(BeTrue())
			cond := meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionDBMigration)
			Expect(cond).NotTo(BeNil())
			Expect(cond.Status).To(Equal(metav1.ConditionFalse))
			Expect(cond.Reason).To(Equal(logicv1.ReasonMigrationJobRunning))

			setPlatformMigration(logicv1.MigrationPhaseSucceeded)
			rt = reconcileAndFetch(ctx, r, nn)
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(meta.IsStatusConditionTrue(rt.Status.Conditions, logicv1.ConditionDBMigration)).To(BeTrue())

			schema := findEnvVar(mainContainer(&dep).Env, "QUARKUS_HIBERNATE_ORM_SCHEMA_MANAGEMENT_STRATEGY")
			Expect(schema).NotTo(BeNil())
			Expect(schema.Value).To(Equal("none"))
		})

		It("should report Failed when the platform migration fails", func() {
			nn := createRuntime(ctx, "test-migration-failed", persistenceSpec())
			defer cleanup(nn)

			setPlatformMigration(logicv1.MigrationPhaseFailed)
			rt := reconcileAndFetch(ctx, r, nn)

			var dep appsv1.Deployment
			Expect(errors.IsNotFound(k8sClient.Get(ctx, nn, &dep))).To(BeTrue())
			Expect(rt.Status.Phase).To(Equal(logicv1.ApplicationPhaseFailed))
		})

		It("should not gate ephemeral runtimes", func() {
			mode := logicv1.PersistenceModeEphemeral
			nn := createRuntime(ctx, "test-migration-ephemeral", logicv1.LogicFlowRuntimeSpec{PersistenceMode: &mode})
			defer cleanup(nn)

			rt := reconcileAndFetch(ctx, r, nn)
			var dep appsv1.Deployment
			Expect(k8sClient.Get(ctx, nn, &dep)).To(Succeed())
			Expect(meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionDBMigration)).To(BeNil())
		})
	})
})

func TestSetMigrationCondition(t *testing.T) {
	type platformOpt func(*logicv1.ClusterLogicPlatform)
	newEff := func(opts ...platformOpt) *runtimePersistenceConfig {
		clp := testMigrationPlatform(testDatastore("runtime", logicv1.DBMigrationStrategyJob), logicv1.DatastoreSpec{})
		for _, opt := range opts {
			opt(clp)
		}
		return &runtimePersistenceConfig{Platform: clp, Runtime: &clp.Spec.Runtime.Persistence.Runtime}
	}
	withRuntimeMigration := func(phase logicv1.MigrationPhase, currentJob bool) platformOpt {
		return func(clp *logicv1.ClusterLogicPlatform) {
			jobRef := "outdated-job"
			if currentJob {
				jobRef = buildMigrationJob(clp, flowRunnerMigrationTargets(clp)[0]).Name
			}
			clp.Status.DBMigrator = &logicv1.DBMigratorStatus{Migrations: []logicv1.DatastoreMigrationStatus{
				{Datastore: MigrationStreamRuntime, JobRef: jobRef, Phase: phase, Message: "connection refused"},
			}}
		}
	}
	serviceStrategy := func(clp *logicv1.ClusterLogicPlatform) {
		clp.Spec.Runtime.Persistence.Runtime.DBMigrationStrategy = logicv1.DBMigrationStrategyService
	}
	failedDataIndex := func(clp *logicv1.ClusterLogicPlatform) {
		ds := testDatastore("data_index", logicv1.DBMigrationStrategyJob)
		clp.Spec.DataIndex = &logicv1.DataIndexSpec{Persistence: &ds}
		clp.Status.DBMigrator.Migrations = append(clp.Status.DBMigrator.Migrations, logicv1.DatastoreMigrationStatus{
			Datastore: MigrationStreamDataIndex, JobRef: "di-job", Phase: logicv1.MigrationPhaseFailed,
		})
	}

	tests := []struct {
		name        string
		eff         *runtimePersistenceConfig
		wantRollout bool
		wantReason  string
	}{
		{name: "ephemeral", eff: nil, wantRollout: true},
		{name: "service strategy", eff: newEff(serviceStrategy), wantRollout: true},
		{name: "job not started", eff: newEff(), wantReason: logicv1.ReasonMigrationJobRunning},
		{name: "job running", eff: newEff(withRuntimeMigration(logicv1.MigrationPhaseRunning, true)), wantReason: logicv1.ReasonMigrationJobRunning},
		{name: "outdated job succeeded", eff: newEff(withRuntimeMigration(logicv1.MigrationPhaseSucceeded, false)), wantReason: logicv1.ReasonMigrationJobRunning},
		{name: "job succeeded", eff: newEff(withRuntimeMigration(logicv1.MigrationPhaseSucceeded, true)), wantRollout: true, wantReason: logicv1.ReasonReady},
		{name: "job failed", eff: newEff(withRuntimeMigration(logicv1.MigrationPhaseFailed, true)), wantReason: logicv1.ReasonMigrationJobFailed},
		{name: "data index failure does not gate", eff: newEff(withRuntimeMigration(logicv1.MigrationPhaseSucceeded, true), failedDataIndex), wantRollout: true, wantReason: logicv1.ReasonReady},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewWithT(t)
			rt := &logicv1.LogicFlowRuntime{}
			logicv1.SetCondition(&rt.Status.Conditions, logicv1.ConditionDBMigration, metav1.ConditionTrue, 1, logicv1.ReasonReady, "")

			g.Expect(setMigrationCondition(rt, tt.eff)).To(Equal(tt.wantRollout))
			cond := meta.FindStatusCondition(rt.Status.Conditions, logicv1.ConditionDBMigration)
			if tt.wantReason == "" {
				g.Expect(cond).To(BeNil())
				return
			}
			g.Expect(cond).NotTo(BeNil())
			g.Expect(cond.Reason).To(Equal(tt.wantReason))
		})
	}
}
