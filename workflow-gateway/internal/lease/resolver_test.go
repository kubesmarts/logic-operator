package lease

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestResolverPodFor(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, coordinationv1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))

	newClient := func(objs ...runtime.Object) *fake.ClientBuilder {
		return fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(objs...)
	}

	t.Run("lease holder pod exists with an IP", func(t *testing.T) {
		lease := leaseWithHolder("default", "test-lease", "pod-1")
		pod := podWithIP("default", "pod-1", "10.244.0.22")
		resolver := NewResolver(newClient(lease, pod).Build())

		addr, found, err := resolver.PodFor(context.Background(), "default", "test-lease")

		require.NoError(t, err)
		assert.True(t, found)
		assert.Equal(t, "10.244.0.22", addr)
	})

	t.Run("lease holder pod exists but has no IP yet", func(t *testing.T) {
		lease := leaseWithHolder("default", "test-lease", "pod-1")
		pod := podWithIP("default", "pod-1", "")
		resolver := NewResolver(newClient(lease, pod).Build())

		addr, found, err := resolver.PodFor(context.Background(), "default", "test-lease")

		require.NoError(t, err)
		assert.False(t, found)
		assert.Empty(t, addr)
	})

	t.Run("lease holder pod does not exist", func(t *testing.T) {
		lease := leaseWithHolder("default", "test-lease", "gone-pod")
		resolver := NewResolver(newClient(lease).Build())

		addr, found, err := resolver.PodFor(context.Background(), "default", "test-lease")

		require.NoError(t, err)
		assert.False(t, found)
		assert.Empty(t, addr)
	})

	t.Run("lease does not exist", func(t *testing.T) {
		resolver := NewResolver(newClient().Build())

		addr, found, err := resolver.PodFor(context.Background(), "default", "nonexistent")

		require.NoError(t, err)
		assert.False(t, found)
		assert.Equal(t, "", addr)
	})

	t.Run("lease exists but holder identity is nil", func(t *testing.T) {
		lease := &coordinationv1.Lease{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: "default",
				Name:      "test-lease",
			},
			Spec: coordinationv1.LeaseSpec{
				HolderIdentity: nil,
			},
		}
		resolver := NewResolver(newClient(lease).Build())

		addr, found, err := resolver.PodFor(context.Background(), "default", "test-lease")

		require.NoError(t, err)
		assert.False(t, found)
		assert.Equal(t, "", addr)
	})
}

func leaseWithHolder(namespace, name, holder string) *coordinationv1.Lease {
	return &coordinationv1.Lease{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: namespace,
			Name:      name,
		},
		Spec: coordinationv1.LeaseSpec{
			HolderIdentity: &holder,
		},
	}
}

func podWithIP(namespace, name, ip string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: namespace,
			Name:      name,
		},
		Status: corev1.PodStatus{
			PodIP: ip,
		},
	}
}
