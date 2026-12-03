package lease

import (
	"context"
	"fmt"

	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kubesmarts/logic-operator/workflow-gateway/internal/routing"
)

// Resolver resolves a workflow instance's lease to the pod holding it.
// It implements routing.PodResolver.
type Resolver struct {
	reader client.Reader
}

// compile-time check that Resolver satisfies the port.
var _ routing.PodResolver = (*Resolver)(nil)

// NewResolver builds a Resolver on the given reader. An uncached API reader
// is preferred: lease holder and pod IP are point-in-time routing state, and
// a cached client would require a synced informer (list/watch RBAC) per type.
func NewResolver(c client.Reader) *Resolver {
	return &Resolver{reader: c}
}

// PodFor returns the pod IP of the lease holder in namespace. The holder
// identity is a pod name, and a bare pod name is not routable (cluster DNS
// only publishes service and IP-keyed pod records), so the Pod is looked up
// and addressed by its IP.
// Returns ("", false, nil) when the lease or holder pod is absent, the holder
// identity is empty, or the pod has no IP yet (pending), which signals the
// caller to fall back to service routing. Returns an error only on unexpected
// Kubernetes API failures.
func (r *Resolver) PodFor(ctx context.Context, namespace, leaseID string) (string, bool, error) {
	lease := &coordinationv1.Lease{}
	key := types.NamespacedName{Namespace: namespace, Name: leaseID}
	if err := r.reader.Get(ctx, key, lease); err != nil {
		if apierrors.IsNotFound(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("failed to get lease %s/%s: %w", namespace, leaseID, err)
	}
	if lease.Spec.HolderIdentity == nil || *lease.Spec.HolderIdentity == "" {
		return "", false, nil
	}
	pod := &corev1.Pod{}
	podKey := types.NamespacedName{Namespace: namespace, Name: *lease.Spec.HolderIdentity}
	if err := r.reader.Get(ctx, podKey, pod); err != nil {
		if apierrors.IsNotFound(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("failed to get holder pod %s/%s: %w", namespace, *lease.Spec.HolderIdentity, err)
	}
	if pod.Status.PodIP == "" {
		return "", false, nil
	}
	return pod.Status.PodIP, true, nil
}
