package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubesmarts/logic-operator/workflow-gateway/internal"
	"github.com/kubesmarts/logic-operator/workflow-gateway/internal/definitions"
	"github.com/kubesmarts/logic-operator/workflow-gateway/internal/routing"
)

// helpers

func newTestServer(routes map[internal.WorkflowKey]routing.URL) *Server {
	resolver := routing.NewResolver(routing.NewExecutionEndpointStore(), routing.NewInstanceStore(), nil)
	if routes != nil {
		resolver.UpdateExecutionEndpoints(routes)
	}
	return New(DefaultConfig(), resolver, definitions.NewReader(nil, nil, definitions.NewDefinitionStore()), nil, nil)
}

// mockUpstreamServer creates a test HTTP server that mimics the quarkus-flow runner behavior.
func mockUpstreamServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path

		// Async exec (Quarkus Flow 1.4+ defaults to async; the deprecated wait param is never sent).
		if (path == "/q/flow/exec/demo/hello" || path == "/q/flow/exec/demo/hello/1.0.0") && r.Method == http.MethodPost {
			if r.URL.Query().Has("wait") {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"workflowApplicationId": "test-pod",
				"instanceId":            "test-instance-123",
				"status":                "RUNNING",
			})
			return
		}

		// Sync exec: dedicated /sync path.
		if (path == "/q/flow/exec/demo/hello/sync" || path == "/q/flow/exec/demo/hello/1.0.0/sync") && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"result": "workflow output",
			})
			return
		}

		// Instance operations: /q/flow/exec/{namespace}/{name}/{version}/{instanceId}/{operation}
		// or /q/flow/exec/{namespace}/{name}/{instanceId}/{operation}
		if (path == "/q/flow/exec/demo/hello/test-instance-123/suspend" ||
			path == "/q/flow/exec/demo/hello/1.0.0/test-instance-123/suspend") && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "suspended"})
			return
		}

		w.WriteHeader(http.StatusNotFound)
	}))
}

func newTestServerWithUpstream(routes map[internal.WorkflowKey]routing.URL, upstream *httptest.Server) *Server {
	resolver := routing.NewResolver(routing.NewExecutionEndpointStore(), routing.NewInstanceStore(), nil)
	if routes != nil {
		// Replace URLs with upstream server URL
		updatedRoutes := make(map[internal.WorkflowKey]routing.URL)
		for k := range routes {
			updatedRoutes[k] = routing.URL(upstream.URL)
		}
		resolver.UpdateExecutionEndpoints(updatedRoutes)
	}
	return New(DefaultConfig(), resolver, definitions.NewReader(nil, nil, definitions.NewDefinitionStore()), nil, nil)
}

// Definitions

func TestListDefinitions_Empty(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodGet, "/v1/definitions", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
	assert.JSONEq(t, "[]", w.Body.String())
}

func TestListDefinitions_ReturnsCatalog(t *testing.T) {
	srv := newTestServer(nil)
	srv.definitions.Store().Replace([]internal.WorkflowKey{
		{Namespace: "demo", Name: "hello", Version: "1.0.0"},
		{Namespace: "prod", Name: "order", Version: "2.0.0"},
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/definitions", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	var defs []definitionResource
	err := json.Unmarshal(w.Body.Bytes(), &defs)
	assert.NoError(t, err)
	assert.Len(t, defs, 2)
	assert.Equal(t, []internal.WorkflowKey{
		{Namespace: "demo", Name: "hello", Version: "1.0.0"},
		{Namespace: "prod", Name: "order", Version: "2.0.0"},
	}, []internal.WorkflowKey{defs[0].WorkflowKey, defs[1].WorkflowKey})
}

func TestListDefinitions_ReturnsHATEOASLinks(t *testing.T) {
	srv := newTestServer(nil)
	key := internal.WorkflowKey{Namespace: "demo", Name: "hello", Version: "1.0.0"}
	srv.resolver.UpdateExecutionEndpoints(map[internal.WorkflowKey]routing.URL{key: "http://hello.default"})
	srv.definitions.Store().Replace([]internal.WorkflowKey{key})
	req := httptest.NewRequest(http.MethodGet, "/v1/definitions", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	var defs []definitionResource
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &defs))
	require.Len(t, defs, 1)
	assert.Equal(t, key, defs[0].WorkflowKey)
	assert.Equal(t, "/v1/definitions/demo/hello/1.0.0", defs[0].Links["self"].Href)
	assert.Equal(t, "/v1/runtime/demo/hello/1.0.0", defs[0].Links["execute"].Href)
	assert.Equal(t, http.MethodPost, defs[0].Links["execute"].Method)
	assert.Equal(t, "executeWorkflowVersioned", defs[0].Links["execute"].OperationID)
	assert.Equal(t, "/v1/runtime/demo/hello/1.0.0/sync", defs[0].Links["executeSync"].Href)
	assert.Equal(t, "/v1/instances/?name=hello&namespace=demo&version=1.0.0", defs[0].Links["instances"].Href)
	assert.Equal(t, "/v1/instances/{id}", defs[0].Links["instance"].Href)
	assert.True(t, defs[0].Links["instance"].Templated)
	assert.Equal(t, "/v1/runtime/demo/hello/1.0.0/instance/{id}/suspend", defs[0].Links["suspend"].Href)
	assert.Equal(t, "/v1/runtime/demo/hello/1.0.0/instance/{id}/resume", defs[0].Links["resume"].Href)
	assert.Equal(t, "/v1/runtime/demo/hello/1.0.0/instance/{id}/cancel", defs[0].Links["cancel"].Href)
}

func TestListDefinitions_DoesNotExposeURL(t *testing.T) {
	srv := newTestServer(map[internal.WorkflowKey]routing.URL{
		{Namespace: "demo", Name: "hello", Version: "1.0.0"}: routing.URL("https://hello.example.com"),
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/definitions", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.NotContains(t, w.Body.String(), "hello.example.com")
}

func TestGetDefinition_NotFound(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodGet, "/v1/definitions/demo/hello/1.0.0", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	// FetchDefinition returns 404 when definition not found in cache
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// Instances

func TestListInstances_EndpointNotDiscovered(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodGet, "/v1/instances", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

func TestGetInstance_EndpointNotDiscovered(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodGet, "/v1/instances/01ARZ3NDEKTSV4RRFFQ69G5FAV", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

// Runtime — unknown workflow returns 404

func TestExecute_UnknownWorkflow_Returns404(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo/missing", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestExecuteVersioned_UnknownWorkflow_Returns404(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo/missing/1.0.0", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestSuspend_UnknownWorkflow_Returns404(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo/missing/instance/abc123/suspend", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// Runtime — known workflow proxies to upstream

func TestExecuteAsync_KnownWorkflow_Returns202(t *testing.T) {
	upstream := mockUpstreamServer()
	defer upstream.Close()
	srv := newTestServerWithUpstream(map[internal.WorkflowKey]routing.URL{
		{Namespace: "demo", Name: "hello", Version: "1.0.0"}: routing.URL(""),
	}, upstream)
	req := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo/hello", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusAccepted, w.Code)
	var resp map[string]interface{}
	_ = json.NewDecoder(w.Body).Decode(&resp)
	assert.NotNil(t, resp["instanceId"])
	assert.NotNil(t, resp["workflowApplicationId"])
}

func TestExecuteAsyncVersioned_KnownWorkflow_Returns202(t *testing.T) {
	upstream := mockUpstreamServer()
	defer upstream.Close()
	srv := newTestServerWithUpstream(map[internal.WorkflowKey]routing.URL{
		{Namespace: "demo", Name: "hello", Version: "1.0.0"}: routing.URL(""),
	}, upstream)
	req := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo/hello/1.0.0", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusAccepted, w.Code)
}

func TestExecuteSync_KnownWorkflow_Returns200(t *testing.T) {
	upstream := mockUpstreamServer()
	defer upstream.Close()
	srv := newTestServerWithUpstream(map[internal.WorkflowKey]routing.URL{
		{Namespace: "demo", Name: "hello", Version: "1.0.0"}: routing.URL(""),
	}, upstream)
	req := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo/hello/sync", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	var resp map[string]interface{}
	_ = json.NewDecoder(w.Body).Decode(&resp)
	assert.Equal(t, "workflow output", resp["result"])
}

// Routing disambiguation: literal "instance" must NOT be treated as {version}

func TestSuspend_LiteralInstanceNotVersion(t *testing.T) {
	// If chi incorrectly matched "instance" as {version}, routing.Resolve would
	// call Lookup with version="instance" and find nothing → 404. With correct
	// routing it calls LookupLatest and routes to suspend endpoint.
	upstream := mockUpstreamServer()
	defer upstream.Close()
	srv := newTestServerWithUpstream(map[internal.WorkflowKey]routing.URL{
		{Namespace: "demo", Name: "hello", Version: "1.0.0"}: routing.URL(""),
	}, upstream)
	req := httptest.NewRequest(http.MethodPost, "/v1/runtime/demo/hello/instance/test-instance-123/suspend", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	// 200 = suspend succeeded. 404 = routing bug.
	assert.Equal(t, http.StatusOK, w.Code)
}

// OpenAPI

func TestOpenAPIEndpoint_Returns200(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodGet, "/v1/openapi.json", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
}

func TestOpenAPIEndpoint_ValidJSON(t *testing.T) {
	srv := newTestServer(nil)
	req := httptest.NewRequest(http.MethodGet, "/v1/openapi.json", nil)
	w := httptest.NewRecorder()
	srv.router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	var doc map[string]any
	err := json.Unmarshal(w.Body.Bytes(), &doc)
	assert.NoError(t, err, "response must be valid JSON")
	assert.Equal(t, "3.0.3", doc["openapi"], "spec version must be 3.0.3")
}
