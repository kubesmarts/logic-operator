package routing

import (
	"context"
	"errors"
	"net"
	"strconv"
	"time"

	logf "sigs.k8s.io/controller-runtime/pkg/log"

	logicv1 "github.com/kubesmarts/logic-operator/api/v1"
	"github.com/kubesmarts/logic-operator/workflow-gateway/internal"
)

// ErrWorkflowNotFound is returned when no endpoint matches the workflow identity.
var ErrWorkflowNotFound = errors.New("workflow not found in routing table")

// DestinationKind distinguishes a pod-specific target from a service target.
type DestinationKind int

const (
	DestinationService DestinationKind = iota
	DestinationPod
)

// Destination is the resolved target for an instance operation.
type Destination struct {
	URL  URL
	Kind DestinationKind
	// Version is the workflow version to address on the runner. It is the
	// concrete version found by discovery when the client omitted it, so the
	// runner does not apply its "latest version" lookup to an older instance.
	Version string
}

// PodResolver resolves a lease to the address of the pod currently holding it
// (a pod IP). found is false (with nil error) when the lease is absent or has
// no reachable holder, signalling the caller to fall back to service routing.
type PodResolver interface {
	PodFor(ctx context.Context, namespace, leaseID string) (podAddr string, found bool, err error)
}

// InstanceLocator asks a runtime where a workflow instance lives.
// found is false (with nil error) when the runtime does not know the instance.
type InstanceLocator interface {
	Locate(ctx context.Context, runtimeURL URL, namespace, name, version, instanceID string) (applicationID string, found bool, err error)
}

// Resolver resolves workflow and instance requests to upstream URLs.
type Resolver struct {
	endpoints  *ExecutionEndpointStore
	instances  *InstanceStore
	pods       PodResolver
	locator    InstanceLocator
	runnerPort int
	// discoveryBudget bounds the total time spent probing versions for one lookup.
	discoveryBudget time.Duration
}

// Option configures a Resolver.
type Option func(*Resolver)

// WithRunnerPort overrides the shared Quarkus Flow runner HTTP port used when
// building pod URLs. Integration tests set it to a mapped container port.
func WithRunnerPort(port int) Option {
	return func(r *Resolver) { r.runnerPort = port }
}

// WithInstanceLocator overrides the default HTTP runner discovery client.
// Unit tests use it to inject a fake.
func WithInstanceLocator(l InstanceLocator) Option {
	return func(r *Resolver) { r.locator = l }
}

func NewResolver(endpoints *ExecutionEndpointStore, instances *InstanceStore, pods PodResolver, opts ...Option) *Resolver {
	r := &Resolver{
		endpoints:  endpoints,
		instances:  instances,
		pods:       pods,
		locator:    NewHTTPInstanceLocator(),
		runnerPort: int(logicv1.QuarkusFlowRunnerHTTPPort),

		discoveryBudget: discoveryTimeout,
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// UpdateExecutionEndpoints atomically replaces the execution endpoint table.
func (r *Resolver) UpdateExecutionEndpoints(endpoints map[internal.WorkflowKey]URL) {
	r.endpoints.Replace(endpoints)
}

// ExecutionEndpointsSnapshot returns a sorted snapshot of the endpoint table.
func (r *Resolver) ExecutionEndpointsSnapshot() []ExecutionEndpoint {
	return r.endpoints.Snapshot()
}

// ResolveExecutionEndpoint returns the execution endpoint URL for a workflow.
// version may be empty to resolve the latest.
func (r *Resolver) ResolveExecutionEndpoint(namespace, name, version string) (URL, error) {
	if version != "" {
		url, ok := r.endpoints.Lookup(internal.WorkflowKey{Namespace: namespace, Name: name, Version: version})
		if !ok {
			return "", ErrWorkflowNotFound
		}
		return url, nil
	}
	url, ok := r.endpoints.LookupLatest(namespace, name)
	if !ok {
		return "", ErrWorkflowNotFound
	}
	return url, nil
}

// ResolveInstance returns the destination for an instance operation.
// Order: instance cache -> runner discovery -> lease->pod, then service routing.
// version may be empty, in which case every known version of the workflow is
// asked during discovery.
func (r *Resolver) ResolveInstance(ctx context.Context, namespace, name, version, instanceID string) (Destination, error) {
	if leaseID, ok := r.instances.Lookup(instanceID); ok {
		if dest, found := r.podDestination(ctx, namespace, leaseID, version); found {
			return dest, nil
		}
	}
	url, err := r.ResolveExecutionEndpoint(namespace, name, version)
	if err != nil {
		return Destination{}, err
	}
	if dest, found := r.discover(ctx, namespace, name, version, instanceID); found {
		return dest, nil
	}
	return Destination{URL: url, Kind: DestinationService, Version: version}, nil
}

func (r *Resolver) podDestination(ctx context.Context, namespace, leaseID, version string) (Destination, bool) {
	addr, found, err := r.pods.PodFor(ctx, namespace, leaseID)
	if err != nil {
		logf.FromContext(ctx).WithName("routing").Info("failed to resolve lease holder pod",
			"namespace", namespace, "lease", leaseID, "error", err.Error())
		return Destination{}, false
	}
	if !found {
		logf.FromContext(ctx).WithName("routing").V(1).Info("lease has no holder pod; falling back to service routing",
			"namespace", namespace, "lease", leaseID)
		return Destination{}, false
	}
	// Only an IP literal is routable: a bare pod name has no DNS record
	// (pod records are IP-keyed; name-based records need hostname/subdomain
	// opt-in). Anything else falls back to service routing.
	if net.ParseIP(addr) == nil {
		logf.FromContext(ctx).WithName("routing").Info("lease holder address is not a pod IP; falling back to service routing",
			"namespace", namespace, "lease", leaseID, "address", addr)
		return Destination{}, false
	}
	podURL := URL("http://" + net.JoinHostPort(addr, strconv.Itoa(r.runnerPort)))
	return Destination{URL: podURL, Kind: DestinationPod, Version: version}, true
}

// discover asks the runtime serving each candidate version where the instance
// lives and caches the answer. A version is served by a single runtime, so each
// probe targets that version's own endpoint. The whole search shares one time
// budget. It reports found only when the instance's lease holder resolves to a
// pod; every other outcome falls back to service routing.
func (r *Resolver) discover(ctx context.Context, namespace, name, version, instanceID string) (Destination, bool) {
	ctx, cancel := context.WithTimeout(ctx, r.discoveryBudget)
	defer cancel()
	versions := []string{version}
	if version == "" {
		versions = r.endpoints.Versions(namespace, name)
	}
	for _, v := range versions {
		runtimeURL, err := r.ResolveExecutionEndpoint(namespace, name, v)
		if err != nil {
			continue
		}
		applicationID, found, err := r.locator.Locate(ctx, runtimeURL, namespace, name, v, instanceID)
		if err != nil {
			logf.FromContext(ctx).WithName("routing").V(1).Info("instance discovery failed", "instanceId", instanceID, "version", v, "error", err.Error())
			continue
		}
		if !found {
			continue
		}
		r.instances.Set(instanceID, applicationID)
		return r.podDestination(ctx, namespace, applicationID, v)
	}
	return Destination{}, false
}

// CachedLease returns the cached leaseID for an instance, if any.
// Exported because it is used by unit tests.
func (r *Resolver) CachedLease(instanceID string) (string, bool) {
	return r.instances.Lookup(instanceID)
}

// CacheInstance stores the instanceID -> leaseID mapping.
func (r *Resolver) CacheInstance(instanceID, leaseID string) {
	r.instances.Set(instanceID, leaseID)
}

// RemoveInstance deletes an instance from the cache.
func (r *Resolver) RemoveInstance(instanceID string) {
	r.instances.Remove(instanceID)
}
