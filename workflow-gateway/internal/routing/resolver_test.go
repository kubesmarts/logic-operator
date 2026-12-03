package routing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kubesmarts/logic-operator/workflow-gateway/internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakePodResolver is a test implementation of PodResolver.
type fakePodResolver struct {
	pods map[string]string // leaseID -> podURL
}

func newFakePodResolver(pods map[string]string) *fakePodResolver {
	return &fakePodResolver{pods: pods}
}

func (f *fakePodResolver) PodFor(_ context.Context, _, leaseID string) (string, bool, error) {
	if pod, ok := f.pods[leaseID]; ok {
		return pod, true, nil
	}
	return "", false, nil
}

func TestResolveExecution_WithVersion_Hit(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(nil)
	resolver := NewResolver(endpoints, instances, pods)

	key := internal.WorkflowKey{Namespace: "default", Name: "hello", Version: "1.0"}
	endpoints.Replace(map[internal.WorkflowKey]URL{key: "https://hello.example.com"})

	url, err := resolver.ResolveExecutionEndpoint("default", "hello", "1.0")
	require.NoError(t, err)
	assert.Equal(t, URL("https://hello.example.com"), url)
}

func TestResolveExecution_WithVersion_Miss(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(nil)
	resolver := NewResolver(endpoints, instances, pods)

	url, err := resolver.ResolveExecutionEndpoint("default", "hello", "1.0")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrWorkflowNotFound))
	assert.Empty(t, url)
}

func TestResolveExecution_Latest_Hit(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(nil)
	resolver := NewResolver(endpoints, instances, pods)

	key := internal.WorkflowKey{Namespace: "default", Name: "hello", Version: "2.0"}
	endpoints.Replace(map[internal.WorkflowKey]URL{key: "https://hello.example.com"})

	url, err := resolver.ResolveExecutionEndpoint("default", "hello", "")
	require.NoError(t, err)
	assert.Equal(t, URL("https://hello.example.com"), url)
}

func TestResolveExecution_Latest_Miss(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(nil)
	resolver := NewResolver(endpoints, instances, pods)

	url, err := resolver.ResolveExecutionEndpoint("default", "missing", "")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrWorkflowNotFound))
	assert.Empty(t, url)
}

func TestResolveInstance_CachedAndPodFound(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(map[string]string{"default/my-lease": "10.1.2.3"})
	resolver := NewResolver(endpoints, instances, pods)

	// Cache the instance
	resolver.CacheInstance("instance-1", "default/my-lease")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, URL("http://10.1.2.3:8080"), dest.URL)
	assert.Equal(t, DestinationPod, dest.Kind)
}

func TestResolveInstance_CachedPodIsIPv6_BracketedInURL(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(map[string]string{"default/my-lease": "fd00::10"})
	resolver := NewResolver(endpoints, instances, pods)

	resolver.CacheInstance("instance-1", "default/my-lease")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, URL("http://[fd00::10]:8080"), dest.URL)
	assert.Equal(t, DestinationPod, dest.Kind)
}

func TestResolveInstance_CachedHolderIsNotAnIP_FallsBackToService(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(map[string]string{"default/my-lease": "hello-runtime-78bccb6cf8-6wv2c"})
	resolver := NewResolver(endpoints, instances, pods)

	key := internal.WorkflowKey{Namespace: "default", Name: "hello", Version: "1.0"}
	endpoints.Replace(map[internal.WorkflowKey]URL{key: "https://hello.example.com"})
	resolver.CacheInstance("instance-1", "default/my-lease")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, URL("https://hello.example.com"), dest.URL)
	assert.Equal(t, DestinationService, dest.Kind)
}

func TestResolveInstance_NotCached_FallsBackToService(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(nil)
	resolver := NewResolver(endpoints, instances, pods)

	key := internal.WorkflowKey{Namespace: "default", Name: "hello", Version: "1.0"}
	endpoints.Replace(map[internal.WorkflowKey]URL{key: "https://hello.example.com"})

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "", "unknown-instance")
	require.NoError(t, err)
	assert.Equal(t, URL("https://hello.example.com"), dest.URL)
	assert.Equal(t, DestinationService, dest.Kind)
}

func TestResolveInstance_PodLookupReturnsNotFound_FallsBackToService(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(map[string]string{}) // No pods; all lookups return found=false
	resolver := NewResolver(endpoints, instances, pods)

	key := internal.WorkflowKey{Namespace: "default", Name: "hello", Version: "1.0"}
	endpoints.Replace(map[internal.WorkflowKey]URL{key: "https://hello.example.com"})

	// Cache the instance with a lease, but the pod won't be found
	resolver.CacheInstance("instance-1", "default/my-lease")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, URL("https://hello.example.com"), dest.URL)
	assert.Equal(t, DestinationService, dest.Kind)
}

func TestResolveInstance_NoServiceEndpoint_ReturnsError(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(nil)
	resolver := NewResolver(endpoints, instances, pods)

	dest, err := resolver.ResolveInstance(context.Background(), "default", "missing", "", "unknown-instance")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrWorkflowNotFound))
	assert.Empty(t, dest.URL)
}

func TestCacheAndRemoveInstance(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(nil)
	resolver := NewResolver(endpoints, instances, pods)

	resolver.CacheInstance("instance-1", "default/lease-1")
	leaseID, ok := instances.Lookup("instance-1")
	require.True(t, ok)
	assert.Equal(t, "default/lease-1", leaseID)

	resolver.RemoveInstance("instance-1")
	_, ok = instances.Lookup("instance-1")
	assert.False(t, ok)
}

func TestUpdateAndSnapshotExecutionEndpoints(t *testing.T) {
	endpoints := NewExecutionEndpointStore()
	instances := NewInstanceStore()
	pods := newFakePodResolver(nil)
	resolver := NewResolver(endpoints, instances, pods)

	endpointMap := map[internal.WorkflowKey]URL{
		{Namespace: "ns1", Name: "a", Version: "1.0"}: "http://a.example.com",
		{Namespace: "ns1", Name: "b", Version: "2.0"}: "http://b.example.com",
	}
	resolver.UpdateExecutionEndpoints(endpointMap)

	snap := resolver.ExecutionEndpointsSnapshot()
	require.Equal(t, 2, len(snap))
	// Snapshot is sorted
	assert.Equal(t, "a", snap[0].Name)
	assert.Equal(t, "b", snap[1].Name)
}

// fakeLocator is a test implementation of InstanceLocator.
type fakeLocator struct {
	apps  map[string]string // version/instanceID -> applicationID
	err   error
	block bool // wait for ctx cancellation, like a hung runner
	calls []string
	urls  []URL
}

func (f *fakeLocator) Locate(ctx context.Context, runtimeURL URL, _, _, version, instanceID string) (string, bool, error) {
	f.calls = append(f.calls, version+"/"+instanceID)
	f.urls = append(f.urls, runtimeURL)
	if f.block {
		<-ctx.Done()
		return "", false, ctx.Err()
	}
	if f.err != nil {
		return "", false, f.err
	}
	app, ok := f.apps[version+"/"+instanceID]
	return app, ok, nil
}

func newDiscoveryResolver(pods map[string]string, locator InstanceLocator, versions ...string) (*Resolver, *InstanceStore) {
	endpoints := map[internal.WorkflowKey]URL{}
	for _, v := range versions {
		endpoints[internal.WorkflowKey{Namespace: "default", Name: "hello", Version: v}] = "http://hello.default"
	}
	instances := NewInstanceStore()
	resolver := NewResolver(NewExecutionEndpointStore(), instances, newFakePodResolver(pods), WithInstanceLocator(locator))
	resolver.UpdateExecutionEndpoints(endpoints)
	return resolver, instances
}

func TestResolveInstance_CacheMiss_DiscoveryRoutesToPodAndCaches(t *testing.T) {
	locator := &fakeLocator{apps: map[string]string{"1.0/instance-1": "app-1"}}
	resolver, instances := newDiscoveryResolver(map[string]string{"app-1": "10.0.0.1"}, locator, "1.0")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "1.0", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, Destination{URL: "http://10.0.0.1:8080", Kind: DestinationPod, Version: "1.0"}, dest)

	cached, ok := instances.Lookup("instance-1")
	require.True(t, ok)
	assert.Equal(t, "app-1", cached)
}

func TestResolveInstance_CacheHit_SkipsDiscovery(t *testing.T) {
	locator := &fakeLocator{}
	resolver, _ := newDiscoveryResolver(map[string]string{"app-1": "10.0.0.1"}, locator, "1.0")
	resolver.CacheInstance("instance-1", "app-1")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "1.0", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, DestinationPod, dest.Kind)
	assert.Empty(t, locator.calls)
}

func TestResolveInstance_NoVersion_DiscoveryFindsOlderVersion(t *testing.T) {
	locator := &fakeLocator{apps: map[string]string{"1.0/instance-1": "app-1"}}
	resolver, _ := newDiscoveryResolver(map[string]string{"app-1": "10.0.0.1"}, locator, "1.0", "2.0")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, DestinationPod, dest.Kind)
	assert.Equal(t, "1.0", dest.Version, "runner must be addressed with the discovered version, not latest")
	assert.Equal(t, []string{"1.0/instance-1"}, locator.calls)
}

func TestResolveInstance_DiscoveryNotFound_FallsBackToService(t *testing.T) {
	locator := &fakeLocator{}
	resolver, instances := newDiscoveryResolver(nil, locator, "1.0")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "1.0", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, Destination{URL: "http://hello.default", Kind: DestinationService, Version: "1.0"}, dest)
	_, cached := instances.Lookup("instance-1")
	assert.False(t, cached)
}

func TestResolveInstance_DiscoveryError_FallsBackToService(t *testing.T) {
	locator := &fakeLocator{err: errors.New("boom")}
	resolver, _ := newDiscoveryResolver(nil, locator, "1.0")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "1.0", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, DestinationService, dest.Kind)
}

func TestResolveInstance_DiscoveredLeaseWithoutPod_FallsBackToService(t *testing.T) {
	locator := &fakeLocator{apps: map[string]string{"1.0/instance-1": "app-1"}}
	resolver, _ := newDiscoveryResolver(nil, locator, "1.0")

	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "1.0", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, DestinationService, dest.Kind)
}

func TestResolveInstance_Discovery_ProbesEachVersionOnItsOwnEndpoint(t *testing.T) {
	locator := &fakeLocator{}
	resolver, _ := newDiscoveryResolver(nil, locator)
	resolver.UpdateExecutionEndpoints(map[internal.WorkflowKey]URL{
		{Namespace: "default", Name: "hello", Version: "1.0"}: "http://runtime-v1",
		{Namespace: "default", Name: "hello", Version: "2.0"}: "http://runtime-v2",
	})

	_, err := resolver.ResolveInstance(context.Background(), "default", "hello", "", "instance-1")
	require.NoError(t, err)
	assert.Equal(t, []URL{"http://runtime-v1", "http://runtime-v2"}, locator.urls)
}

func TestResolveInstance_Discovery_SharesOneTimeBudgetAcrossVersions(t *testing.T) {
	locator := &fakeLocator{block: true}
	resolver, _ := newDiscoveryResolver(nil, locator, "1.0", "2.0", "3.0")
	resolver.discoveryBudget = 50 * time.Millisecond

	start := time.Now()
	dest, err := resolver.ResolveInstance(context.Background(), "default", "hello", "", "instance-1")
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Equal(t, DestinationService, dest.Kind, "must still fall back to the Service")
	assert.Less(t, elapsed, 150*time.Millisecond, "budget is per lookup, not per version")
}
