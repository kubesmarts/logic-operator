package routing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const discoveryTimeout = 3 * time.Second

type authKey struct{}

// WithAuthorization returns a context carrying the caller's Authorization header
// value, which the locator forwards so discovery works when runner security is on.
func WithAuthorization(ctx context.Context, value string) context.Context {
	return context.WithValue(ctx, authKey{}, value)
}

// HTTPInstanceLocator implements InstanceLocator against the Quarkus Flow
// runner discovery endpoint:
// GET /q/flow/{namespace}/{name}/{version}/discovery/{instanceId}.
type HTTPInstanceLocator struct {
	http *http.Client
}

func NewHTTPInstanceLocator() *HTTPInstanceLocator {
	return &HTTPInstanceLocator{http: &http.Client{Timeout: discoveryTimeout}}
}

type discoveryResponse struct {
	ApplicationID string `json:"applicationId"`
}

// Locate returns the applicationId of the runner shard owning the instance.
// A 404 from the runner means the instance is unknown or already terminated.
func (l *HTTPInstanceLocator) Locate(ctx context.Context, runtimeURL URL, namespace, name, version, instanceID string) (string, bool, error) {
	target := fmt.Sprintf("%s/q/flow/%s/%s/%s/discovery/%s", runtimeURL,
		url.PathEscape(namespace), url.PathEscape(name), url.PathEscape(version), url.PathEscape(instanceID))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", false, err
	}
	if auth, _ := ctx.Value(authKey{}).(string); auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := l.http.Do(req)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = resp.Body.Close() }()

	switch resp.StatusCode {
	case http.StatusOK:
		var body discoveryResponse
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return "", false, fmt.Errorf("invalid discovery response: %w", err)
		}
		return body.ApplicationID, body.ApplicationID != "", nil
	case http.StatusNotFound:
		return "", false, nil
	default:
		return "", false, fmt.Errorf("discovery returned status %d", resp.StatusCode)
	}
}
