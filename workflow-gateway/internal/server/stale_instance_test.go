package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubesmarts/logic-operator/workflow-gateway/internal"
	"github.com/kubesmarts/logic-operator/workflow-gateway/internal/dataindex"
	"github.com/kubesmarts/logic-operator/workflow-gateway/internal/definitions"
	"github.com/kubesmarts/logic-operator/workflow-gateway/internal/platform"
	"github.com/kubesmarts/logic-operator/workflow-gateway/internal/routing"
)

// dataIndexReturning serves a getWorkflowInstance response; a nil instance means "not found".
func dataIndexReturning(t *testing.T, instance map[string]any) *dataindex.Client {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"getWorkflowInstance": instance}})
	}))
	t.Cleanup(ts.Close)
	store := platform.NewPlatformStore()
	store.SetEndpoint(ts.URL)
	return dataindex.NewClient(store)
}

// noPods reports every lease as having no holder, so cached instances fall through to the Service.
type noPods struct{}

func (noPods) PodFor(context.Context, string, string) (string, bool, error) { return "", false, nil }

// staleTestServer routes demo/hello/1.0.0 to runnerURL and uses di as Data Index client.
func staleTestServer(runnerURL string, di *dataindex.Client) *Server {
	resolver := routing.NewResolver(routing.NewExecutionEndpointStore(), routing.NewInstanceStore(), noPods{})
	resolver.UpdateExecutionEndpoints(map[internal.WorkflowKey]routing.URL{
		{Namespace: "demo", Name: "hello", Version: "1.0.0"}: routing.URL(runnerURL),
	})
	return New(DefaultConfig(), resolver, definitions.NewReader(nil, nil, definitions.NewDefinitionStore()), di, nil)
}

func cancelRequest(srv *Server) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo/hello/1.0.0/instance/inst-1/cancel", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	return w
}

// closedRunnerURL returns the URL of a server that is no longer accepting connections.
func closedRunnerURL() string {
	ts := httptest.NewServer(http.NotFoundHandler())
	ts.Close()
	return ts.URL
}

func notFoundRunner(t *testing.T) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(ts.Close)
	return ts
}

func TestInstanceOp_RunnerUnreachable_Terminated_Returns405WithMetadata(t *testing.T) {
	di := dataIndexReturning(t, map[string]any{"id": "inst-1", "status": "COMPLETED"})
	w := cancelRequest(staleTestServer(closedRunnerURL(), di))

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Equal(t, http.MethodGet, w.Header().Get("Allow"))
	var body struct {
		Instance dataindex.WorkflowInstance `json:"instance"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Equal(t, "inst-1", body.Instance.ID)
	assert.Equal(t, "COMPLETED", body.Instance.Status)
}

func TestInstanceOp_RunnerUnreachable_Active_Returns503(t *testing.T) {
	di := dataIndexReturning(t, map[string]any{"id": "inst-1", "status": "RUNNING"})
	w := cancelRequest(staleTestServer(closedRunnerURL(), di))

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), "RUNNING")
}

func TestInstanceOp_RunnerUnreachable_UnknownInstance_Returns404(t *testing.T) {
	di := dataIndexReturning(t, nil)
	w := cancelRequest(staleTestServer(closedRunnerURL(), di))

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestInstanceOp_RunnerUnreachable_NoDataIndex_Returns502(t *testing.T) {
	w := cancelRequest(staleTestServer(closedRunnerURL(), nil))

	assert.Equal(t, http.StatusBadGateway, w.Code)
}

func TestInstanceOp_Runner404_Terminated_Returns405(t *testing.T) {
	di := dataIndexReturning(t, map[string]any{"id": "inst-1", "status": "FAULTED"})
	w := cancelRequest(staleTestServer(notFoundRunner(t).URL, di))

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Contains(t, w.Body.String(), "FAULTED")
}

func TestInstanceOp_Runner404_Active_Returns503(t *testing.T) {
	di := dataIndexReturning(t, map[string]any{"id": "inst-1", "status": "RUNNING"})
	w := cancelRequest(staleTestServer(notFoundRunner(t).URL, di))

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Contains(t, w.Body.String(), "does not know the instance")
	assert.Contains(t, w.Body.String(), "RUNNING")
}

func TestInstanceOp_Runner404_NoDataIndex_KeepsRunnerResponse(t *testing.T) {
	w := cancelRequest(staleTestServer(notFoundRunner(t).URL, nil))

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestInstanceOp_FaultedInstance_405IncludesErrorDetail(t *testing.T) {
	di := dataIndexReturning(t, map[string]any{
		"id": "inst-1", "status": "FAULTED",
		"error": map[string]any{"type": "runtime", "title": "boom", "status": 500, "detail": "task failed"},
	})
	w := cancelRequest(staleTestServer(closedRunnerURL(), di))

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	var body struct {
		Instance dataindex.WorkflowInstance `json:"instance"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.NotNil(t, body.Instance.Error)
	assert.Equal(t, "task failed", body.Instance.Error.Detail)
}

// cachedStaleServer is staleTestServer with inst-1 already cached.
func cachedStaleServer(runnerURL string, di *dataindex.Client) *Server {
	srv := staleTestServer(runnerURL, di)
	srv.resolver.CacheInstance("inst-1", "app-1")
	return srv
}

func isCached(srv *Server) bool {
	_, ok := srv.resolver.CachedLease("inst-1")
	return ok
}

func TestInstanceOp_CacheEviction(t *testing.T) {
	tests := []struct {
		name       string
		runnerURL  func(t *testing.T) string
		instance   map[string]any
		wantStatus int
		wantCached bool
	}{
		{"terminated instance is evicted", func(t *testing.T) string { return notFoundRunner(t).URL },
			map[string]any{"id": "inst-1", "status": "COMPLETED"}, http.StatusMethodNotAllowed, false},
		{"unknown instance is evicted", func(t *testing.T) string { return notFoundRunner(t).URL },
			nil, http.StatusNotFound, false},
		{"runner no longer knows active instance is evicted", func(t *testing.T) string { return notFoundRunner(t).URL },
			map[string]any{"id": "inst-1", "status": "RUNNING"}, http.StatusServiceUnavailable, false},
		{"unreachable runner keeps the lease for failover", func(*testing.T) string { return closedRunnerURL() },
			map[string]any{"id": "inst-1", "status": "RUNNING"}, http.StatusServiceUnavailable, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := cachedStaleServer(tc.runnerURL(t), dataIndexReturning(t, tc.instance))
			require.True(t, isCached(srv))

			w := cancelRequest(srv)

			assert.Equal(t, tc.wantStatus, w.Code)
			assert.Equal(t, tc.wantCached, isCached(srv))
		})
	}
}

func TestInstanceOp_Runner404_UnknownInstance_Returns404Json(t *testing.T) {
	di := dataIndexReturning(t, nil)
	w := cancelRequest(staleTestServer(notFoundRunner(t).URL, di))

	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.JSONEq(t, `{"error":"instance not found"}`, w.Body.String())
}

func TestInstanceOp_RunnerSuccess_PassesThrough(t *testing.T) {
	runner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer runner.Close()
	di := dataIndexReturning(t, map[string]any{"id": "inst-1", "status": "COMPLETED"})
	w := cancelRequest(staleTestServer(runner.URL, di))

	assert.Equal(t, http.StatusOK, w.Code)
}

// The gateway must address the 1.4.0 runner without the deprecated wait param,
// using /sync for blocking execution, and must not forward client query strings.
func TestExecute_DoesNotSendWaitAndUsesSyncPath(t *testing.T) {
	var gotAsync, gotSync string
	runner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/q/flow/exec/demo/hello/1.0.0/sync" {
			gotSync = r.URL.RawQuery
			_, _ = w.Write([]byte(`{}`))
			return
		}
		gotAsync = r.URL.RawQuery
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"instanceId":"i","workflowApplicationId":"p"}`))
	}))
	defer runner.Close()
	srv := staleTestServer(runner.URL, nil)

	for _, path := range []string{"/v1/runtime/demo/hello/1.0.0?wait=true", "/v1/runtime/demo/hello/1.0.0/sync?wait=false"} {
		w := httptest.NewRecorder()
		srv.router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		require.Less(t, w.Code, 300, path)
	}
	assert.Empty(t, gotAsync)
	assert.Empty(t, gotSync)
}
