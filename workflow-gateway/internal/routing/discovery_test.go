package routing

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPInstanceLocator_Found(t *testing.T) {
	var gotPath string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"applicationId":"app-1","status":"RUNNING"}`))
	}))
	defer ts.Close()

	app, found, err := NewHTTPInstanceLocator().Locate(t.Context(), URL(ts.URL), "ns", "wf", "1.0.0", "id-1")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "app-1", app)
	assert.Equal(t, "/q/flow/ns/wf/1.0.0/discovery/id-1", gotPath)
}

func TestHTTPInstanceLocator_ForwardsAuthorization(t *testing.T) {
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"applicationId":"app-1"}`))
	}))
	defer ts.Close()

	ctx := WithAuthorization(t.Context(), "Bearer key")
	_, found, err := NewHTTPInstanceLocator().Locate(ctx, URL(ts.URL), "ns", "wf", "1.0.0", "id-1")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "Bearer key", gotAuth)
}

func TestHTTPInstanceLocator_NotFound(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	_, found, err := NewHTTPInstanceLocator().Locate(t.Context(), URL(ts.URL), "ns", "wf", "1.0.0", "id-1")
	require.NoError(t, err)
	assert.False(t, found)
}

func TestHTTPInstanceLocator_UnexpectedStatus(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	_, found, err := NewHTTPInstanceLocator().Locate(t.Context(), URL(ts.URL), "ns", "wf", "1.0.0", "id-1")
	require.Error(t, err)
	assert.False(t, found)
}
