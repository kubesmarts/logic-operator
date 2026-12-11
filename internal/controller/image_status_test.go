package controller

import (
	"context"
	"testing"

	"github.com/onsi/gomega"

	logicv1 "github.com/kubesmarts/logic-operator/api/v1"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const (
	testDigestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testDigestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func TestParseImageDigest(t *testing.T) {
	tests := []struct {
		name    string
		imageID string
		want    string
	}{
		{"docker-pullable", "docker-pullable://quay.io/kubesmarts/img@" + testDigestA, testDigestA},
		{"repo reference", "quay.io/kubesmarts/img@" + testDigestA, testDigestA},
		{"containerd digest only", testDigestA, testDigestA},
		{"scheme with digest only", "containerd://" + testDigestA, testDigestA},
		{"empty", "", ""},
		{"no digest", "docker://abc123", ""},
		{"short digest", "quay.io/img@sha256:abc", ""},
		{"uppercase hex", "quay.io/img@sha256:" + "A" + testDigestA[len("sha256:A"):], ""},
		{"other algorithm", "quay.io/img@sha512:" + testDigestA[len("sha256:"):], ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gomega.NewWithT(t).Expect(parseImageDigest(tt.imageID)).To(gomega.Equal(tt.want))
		})
	}
}

func imagePod(name, container, image, imageID string, ready bool) corev1.Pod {
	return corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: container, Image: image}}},
		Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{
			{Name: container, ImageID: imageID, Ready: ready},
		}},
	}
}

func TestAgreedImageDigest(t *testing.T) {
	const container, image = "app", "repo/app:1"

	t.Run("all pods agree", func(t *testing.T) {
		pods := []corev1.Pod{
			imagePod("a", container, image, "repo/app@"+testDigestA, true),
			imagePod("b", container, image, "docker-pullable://repo/app@"+testDigestA, true),
		}
		gomega.NewWithT(t).Expect(agreedImageDigest(pods, container, image, true)).To(gomega.Equal(testDigestA))
	})
	t.Run("mixed digests are not recorded", func(t *testing.T) {
		pods := []corev1.Pod{
			imagePod("a", container, image, "repo/app@"+testDigestA, true),
			imagePod("b", container, image, "repo/app@"+testDigestB, true),
		}
		gomega.NewWithT(t).Expect(agreedImageDigest(pods, container, image, true)).To(gomega.BeEmpty())
	})
	t.Run("pods of an older image are ignored", func(t *testing.T) {
		pods := []corev1.Pod{
			imagePod("old", container, "repo/app:0", "repo/app@"+testDigestB, true),
			imagePod("new", container, image, "repo/app@"+testDigestA, true),
		}
		gomega.NewWithT(t).Expect(agreedImageDigest(pods, container, image, true)).To(gomega.Equal(testDigestA))
	})
	t.Run("unready pods are ignored when readiness is required", func(t *testing.T) {
		pods := []corev1.Pod{
			imagePod("a", container, image, "repo/app@"+testDigestA, true),
			imagePod("b", container, image, "repo/app@"+testDigestB, false),
		}
		g := gomega.NewWithT(t)
		g.Expect(agreedImageDigest(pods, container, image, true)).To(gomega.Equal(testDigestA))
		g.Expect(agreedImageDigest(pods, container, image, false)).To(gomega.BeEmpty())
	})
	t.Run("terminating pods are ignored", func(t *testing.T) {
		now := metav1.Now()
		terminating := imagePod("a", container, image, "repo/app@"+testDigestB, true)
		terminating.DeletionTimestamp = &now
		pods := []corev1.Pod{terminating, imagePod("b", container, image, "repo/app@"+testDigestA, true)}
		gomega.NewWithT(t).Expect(agreedImageDigest(pods, container, image, true)).To(gomega.Equal(testDigestA))
	})
	t.Run("unparsable imageID yields no digest", func(t *testing.T) {
		pods := []corev1.Pod{imagePod("a", container, image, "docker://abc", true)}
		gomega.NewWithT(t).Expect(agreedImageDigest(pods, container, image, true)).To(gomega.BeEmpty())
	})
	t.Run("no pods", func(t *testing.T) {
		gomega.NewWithT(t).Expect(agreedImageDigest(nil, container, image, true)).To(gomega.BeEmpty())
	})
}

func TestResolveImageStatus(t *testing.T) {
	g := gomega.NewWithT(t)

	image, digest := resolveImageStatus("img:1", testDigestA, "img:1", testDigestB)
	g.Expect(image).To(gomega.Equal("img:1"))
	g.Expect(digest).To(gomega.Equal(testDigestB))

	// Nothing observed: the recorded digest is kept for the same image.
	image, digest = resolveImageStatus("img:1", testDigestA, "img:1", "")
	g.Expect(image).To(gomega.Equal("img:1"))
	g.Expect(digest).To(gomega.Equal(testDigestA))

	// Nothing observed for a new image: the old digest would be misleading.
	image, digest = resolveImageStatus("img:1", testDigestA, "img:2", "")
	g.Expect(image).To(gomega.Equal("img:2"))
	g.Expect(digest).To(gomega.BeEmpty())
}

func TestUpdateStatusDeployment_RecordsRuntimeImageAndDigest(t *testing.T) {
	g := gomega.NewWithT(t)
	ctx := context.Background()
	scheme := runtime.NewScheme()
	g.Expect(clientgoscheme.AddToScheme(scheme)).To(gomega.Succeed())
	g.Expect(logicv1.AddToScheme(scheme)).To(gomega.Succeed())
	rt := &logicv1.LogicFlowRuntime{ObjectMeta: metav1.ObjectMeta{Name: "rt", Namespace: "ns"}}
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "rt", Namespace: "ns"},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: ContainerNameRunner, Image: "repo/runner:1"}},
		}}},
	}
	pod := imagePod("rt-pod", ContainerNameRunner, "repo/runner:1", "docker-pullable://repo/runner@"+testDigestA, true)
	pod.Namespace = "ns"
	pod.Labels = SelectorLabels("rt")
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(deployment, &pod).Build()

	r := &LogicFlowRuntimeReconciler{Client: c, Scheme: scheme}
	g.Expect(r.updateStatusDeployment(ctx, rt)).To(gomega.Succeed())
	g.Expect(rt.Status.Image).To(gomega.Equal("repo/runner:1"))
	g.Expect(rt.Status.ImageDigest).To(gomega.Equal(testDigestA))

	// No pod reports a digest anymore: the recorded value is kept.
	g.Expect(c.Delete(ctx, &pod)).To(gomega.Succeed())
	g.Expect(r.updateStatusDeployment(ctx, rt)).To(gomega.Succeed())
	g.Expect(rt.Status.ImageDigest).To(gomega.Equal(testDigestA))
}

func TestDBMigrator_RecordsImageAndDigest(t *testing.T) {
	g := gomega.NewWithT(t)
	ctx := context.Background()
	comp, c := newDBMigratorComponent(t)
	plat := testMigrationPlatform(testDatastore("runtime", logicv1.DBMigrationStrategyJob), logicv1.DatastoreSpec{})

	g.Expect(comp.Reconcile(ctx, plat)).To(gomega.Succeed())
	jobs := listMigrationJobs(t, c)
	g.Expect(jobs).To(gomega.HaveLen(1))
	wantImage := containerImage(&jobs[0].Spec.Template.Spec, MigrationContainerName)
	g.Expect(wantImage).NotTo(gomega.BeEmpty())

	g.Expect(comp.UpdateStatus(ctx, plat)).To(gomega.Succeed())
	g.Expect(plat.Status.DBMigrator.Migrations).To(gomega.HaveLen(1))
	g.Expect(plat.Status.DBMigrator.Migrations[0].Image).To(gomega.Equal(wantImage))
	g.Expect(plat.Status.DBMigrator.Migrations[0].ImageDigest).To(gomega.BeEmpty())

	finishMigrationJob(t, c, &jobs[0], true, "")
	pod := &corev1.Pod{}
	g.Expect(c.Get(ctx, client.ObjectKey{Namespace: jobs[0].Namespace, Name: jobs[0].Name + "-pod"}, pod)).To(gomega.Succeed())
	podStatus := pod.Status
	podStatus.ContainerStatuses[0].ImageID = "docker-pullable://repo/migrator@" + testDigestA
	pod.Spec.Containers = []corev1.Container{{Name: MigrationContainerName, Image: wantImage}}
	g.Expect(c.Update(ctx, pod)).To(gomega.Succeed())
	pod.Status = podStatus
	g.Expect(c.Status().Update(ctx, pod)).To(gomega.Succeed())

	g.Expect(comp.UpdateStatus(ctx, plat)).To(gomega.Succeed())
	g.Expect(plat.Status.DBMigrator.Migrations[0].Phase).To(gomega.Equal(logicv1.MigrationPhaseSucceeded))
	g.Expect(plat.Status.DBMigrator.Migrations[0].ImageDigest).To(gomega.Equal(testDigestA))

	// The Job and its pods are gone after the TTL: the recorded digest survives.
	g.Expect(c.Delete(ctx, pod)).To(gomega.Succeed())
	g.Expect(c.Delete(ctx, &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: jobs[0].Name, Namespace: jobs[0].Namespace}})).To(gomega.Succeed())
	g.Expect(comp.UpdateStatus(ctx, plat)).To(gomega.Succeed())
	g.Expect(plat.Status.DBMigrator.Migrations[0].ImageDigest).To(gomega.Equal(testDigestA))
	g.Expect(plat.Status.DBMigrator.Migrations[0].Image).To(gomega.Equal(wantImage))

	// A new image creates a new Job: the digest of the previous one is reset.
	plat.Spec.DBMigrator = &logicv1.DBMigratorSpec{Application: logicv1.ApplicationSpec{Image: "repo/migrator:next"}}
	g.Expect(comp.UpdateStatus(ctx, plat)).To(gomega.Succeed())
	g.Expect(plat.Status.DBMigrator.Migrations[0].Image).To(gomega.Equal("repo/migrator:next"))
	g.Expect(plat.Status.DBMigrator.Migrations[0].ImageDigest).To(gomega.BeEmpty())
}

// TestPlatformComponents_RecordImageAndDigest covers the status entries of Data Index, Gateway and Vector.
func TestPlatformComponents_RecordImageAndDigest(t *testing.T) {
	const ns = "platform-ns"
	newPlatform := func() *logicv1.ClusterLogicPlatform {
		return &logicv1.ClusterLogicPlatform{
			ObjectMeta: metav1.ObjectMeta{Name: "plat", UID: "uid-1", Generation: 1},
			Spec: logicv1.ClusterLogicPlatformSpec{
				TargetNamespace: ns,
				DataIndex:       &logicv1.DataIndexSpec{},
				Gateway:         &logicv1.WorkflowGatewaySpec{},
				Vector:          &logicv1.VectorSpec{},
			},
		}
	}
	podSpec := func(container, image string) corev1.PodTemplateSpec {
		return corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: container, Image: image}}}}
	}

	components := []struct {
		name      string
		workload  func(plat *logicv1.ClusterLogicPlatform, image string) client.Object
		workName  func(plat *logicv1.ClusterLogicPlatform) string
		container string
		update    func(ctx context.Context, c *ClusterLogicPlatformReconciler, plat *logicv1.ClusterLogicPlatform) error
		observed  func(plat *logicv1.ClusterLogicPlatform) (string, string)
	}{
		{
			name:      "data index",
			workName:  dataIndexNameCLP,
			container: ContainerNameDataIndex,
			workload: func(plat *logicv1.ClusterLogicPlatform, image string) client.Object {
				return &appsv1.Deployment{
					ObjectMeta: metav1.ObjectMeta{Name: dataIndexNameCLP(plat), Namespace: ns},
					Spec:       appsv1.DeploymentSpec{Template: podSpec(ContainerNameDataIndex, image)},
				}
			},
			update: func(ctx context.Context, r *ClusterLogicPlatformReconciler, plat *logicv1.ClusterLogicPlatform) error {
				return (&dataIndexComponent{r}).updateDataIndexStatusDeployment(ctx, plat)
			},
			observed: func(plat *logicv1.ClusterLogicPlatform) (string, string) {
				return plat.Status.DataIndex.Service.Image, plat.Status.DataIndex.Service.ImageDigest
			},
		},
		{
			name:      "gateway",
			workName:  workflowGatewayNameCLP,
			container: GatewayContainerName,
			workload: func(plat *logicv1.ClusterLogicPlatform, image string) client.Object {
				return &appsv1.Deployment{
					ObjectMeta: metav1.ObjectMeta{Name: workflowGatewayNameCLP(plat), Namespace: ns},
					Spec:       appsv1.DeploymentSpec{Template: podSpec(GatewayContainerName, image)},
				}
			},
			update: func(ctx context.Context, r *ClusterLogicPlatformReconciler, plat *logicv1.ClusterLogicPlatform) error {
				return (&workflowGatewayComponent{r}).updateWorkflowGatewayStatus(ctx, plat)
			},
			observed: func(plat *logicv1.ClusterLogicPlatform) (string, string) {
				return plat.Status.Gateway.Image, plat.Status.Gateway.ImageDigest
			},
		},
		{
			name:      "vector",
			workName:  vectorNameCLP,
			container: ContainerNameVector,
			workload: func(plat *logicv1.ClusterLogicPlatform, image string) client.Object {
				return &appsv1.DaemonSet{
					ObjectMeta: metav1.ObjectMeta{Name: vectorNameCLP(plat), Namespace: ns},
					Spec:       appsv1.DaemonSetSpec{Template: podSpec(ContainerNameVector, image)},
				}
			},
			update: func(ctx context.Context, r *ClusterLogicPlatformReconciler, plat *logicv1.ClusterLogicPlatform) error {
				return (&vectorComponent{r}).updateVectorStatus(ctx, plat)
			},
			observed: func(plat *logicv1.ClusterLogicPlatform) (string, string) {
				return plat.Status.Vector.Image, plat.Status.Vector.ImageDigest
			},
		},
	}

	for _, tc := range components {
		t.Run(tc.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			ctx := context.Background()
			plat := newPlatform()
			plat.Status.DataIndex = &logicv1.DataIndexStatus{}
			scheme := runtime.NewScheme()
			g.Expect(clientgoscheme.AddToScheme(scheme)).To(gomega.Succeed())
			g.Expect(logicv1.AddToScheme(scheme)).To(gomega.Succeed())

			const image = "repo/component:1"
			pod := func(name, imageID string) *corev1.Pod {
				p := imagePod(name, tc.container, image, imageID, true)
				p.Namespace = ns
				p.Labels = SelectorLabels(tc.workName(plat))
				return &p
			}
			podA := pod("a", "docker-pullable://repo/component@"+testDigestA)
			c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(tc.workload(plat, image), podA).Build()
			r := &ClusterLogicPlatformReconciler{Client: c, Scheme: scheme}

			// The image comes from the workload, the digest from the pods.
			g.Expect(tc.update(ctx, r, plat)).To(gomega.Succeed())
			gotImage, gotDigest := tc.observed(plat)
			g.Expect(gotImage).To(gomega.Equal(image))
			g.Expect(gotDigest).To(gomega.Equal(testDigestA))

			// Mixed digests during a rollout: the previous value is kept.
			g.Expect(c.Create(ctx, pod("b", "repo/component@"+testDigestB))).To(gomega.Succeed())
			g.Expect(tc.update(ctx, r, plat)).To(gomega.Succeed())
			_, gotDigest = tc.observed(plat)
			g.Expect(gotDigest).To(gomega.Equal(testDigestA))

			// No pod left: the recorded digest survives for the same image.
			g.Expect(c.DeleteAllOf(ctx, &corev1.Pod{}, client.InNamespace(ns))).To(gomega.Succeed())
			g.Expect(tc.update(ctx, r, plat)).To(gomega.Succeed())
			_, gotDigest = tc.observed(plat)
			g.Expect(gotDigest).To(gomega.Equal(testDigestA))

			// A new image without observed pods drops the stale digest.
			const next = "repo/component:2"
			g.Expect(c.Delete(ctx, tc.workload(plat, image))).To(gomega.Succeed())
			g.Expect(c.Create(ctx, tc.workload(plat, next))).To(gomega.Succeed())
			g.Expect(tc.update(ctx, r, plat)).To(gomega.Succeed())
			gotImage, gotDigest = tc.observed(plat)
			g.Expect(gotImage).To(gomega.Equal(next))
			g.Expect(gotDigest).To(gomega.BeEmpty())
		})
	}
}
