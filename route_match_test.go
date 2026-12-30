package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/slackmgr/types"
)

// newRouteMatchServer returns a server that answers pings, and handles /mappings/match with handler.
func newRouteMatchServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			w.WriteHeader(http.StatusOK)
			return
		}

		handler(w, r)
	}))
	t.Cleanup(server.Close)

	return server
}

func connectedRouteClient(t *testing.T, url string, opts ...Option) *Client {
	t.Helper()

	c := New(url, opts...)
	if err := c.Connect(context.Background()); err != nil {
		t.Fatalf("connect failed: %v", err)
	}

	t.Cleanup(c.Close)

	return c
}

func TestMatchRoute_Match(t *testing.T) {
	t.Parallel()

	var gotMethod, gotPath, gotRouteKey, gotAlertType, gotAuth string
	var hasAlertType bool

	server := newRouteMatchServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotRouteKey = r.URL.Query().Get("routeKey")
		gotAlertType = r.URL.Query().Get("alertType")
		hasAlertType = r.URL.Query().Has("alertType")
		gotAuth = r.Header.Get("Authorization")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"routeKey":"payments/a&b","alertType":"security","matched":true,"matchType":"prefix","pattern":"payments/",` +
			`"rule":{"name":"payments","description":"Payments","owner":"team-payments","alertType":"security",` +
			`"channel":"C1234567890","channelName":"payments-alerts"}}`))
	})

	c := connectedRouteClient(t, server.URL, WithAuthTokenSource(func(context.Context) (string, error) { return "token", nil }))

	result, err := c.MatchRoute(context.Background(), "payments/a&b", "security")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := &types.RouteMatch{
		RouteKey:  "payments/a&b",
		AlertType: "security",
		Matched:   true,
		MatchType: types.RouteMatchPrefix,
		Pattern:   "payments/",
		Rule: &types.RouteMatchRule{
			Name:        "payments",
			Description: "Payments",
			Owner:       "team-payments",
			AlertType:   "security",
			Channel:     "C1234567890",
			ChannelName: "payments-alerts",
		},
	}

	if !reflect.DeepEqual(want, result) {
		t.Errorf("expected %+v, got %+v", want, result)
	}

	if gotMethod != http.MethodGet || gotPath != "/mappings/match" {
		t.Errorf("expected GET /mappings/match, got %s %s", gotMethod, gotPath)
	}

	if gotRouteKey != "payments/a&b" {
		t.Errorf("expected escaped route key to arrive intact, got %q", gotRouteKey)
	}

	if !hasAlertType || gotAlertType != "security" {
		t.Errorf("expected alertType=security, got %q", gotAlertType)
	}

	if gotAuth != "Bearer token" {
		t.Errorf("expected the token of the token source, got %q", gotAuth)
	}
}

func TestMatchRoute_NoMatch(t *testing.T) {
	t.Parallel()

	var hasAlertType bool

	server := newRouteMatchServer(t, func(w http.ResponseWriter, r *http.Request) {
		hasAlertType = r.URL.Query().Has("alertType")
		_, _ = w.Write([]byte(`{"routeKey":"unknown","alertType":"","matched":false}`))
	})

	c := connectedRouteClient(t, server.URL)

	result, err := c.MatchRoute(context.Background(), "unknown", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Matched || result.Rule != nil || result.MatchType != "" {
		t.Errorf("expected no match, got %+v", result)
	}

	if hasAlertType {
		t.Error("expected no alertType query parameter for an empty alert type")
	}
}

func TestMatchRoute_CustomEndpoint(t *testing.T) {
	t.Parallel()

	var gotPath string

	server := newRouteMatchServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"routeKey":"a","alertType":"","matched":false}`))
	})

	c := connectedRouteClient(t, server.URL, WithMappingsMatchEndpoint("v2/mappings/match"))

	if _, err := c.MatchRoute(context.Background(), "a", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotPath != "/v2/mappings/match" {
		t.Errorf("expected path /v2/mappings/match, got %s", gotPath)
	}
}

func TestMatchRoute_APIError(t *testing.T) {
	t.Parallel()

	server := newRouteMatchServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"Forbidden: the config:read scope is required"}`))
	})

	c := connectedRouteClient(t, server.URL)

	result, err := c.MatchRoute(context.Background(), "a", "")
	if result != nil {
		t.Errorf("expected nil result, got %+v", result)
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %v", err)
	}

	if apiErr.StatusCode != http.StatusForbidden || apiErr.Method != http.MethodGet {
		t.Errorf("unexpected API error: %+v", apiErr)
	}

	if !strings.Contains(apiErr.Message, "config:read") {
		t.Errorf("expected the error message of the response, got %q", apiErr.Message)
	}
}

func TestMatchRoute_Retries(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32

	server := newRouteMatchServer(t, func(w http.ResponseWriter, _ *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}

		_, _ = w.Write([]byte(`{"routeKey":"a","alertType":"","matched":false}`))
	})

	c := connectedRouteClient(t, server.URL, WithRetryCount(1), WithRetryBackoff(100*time.Millisecond, 100*time.Millisecond))

	if _, err := c.MatchRoute(context.Background(), "a", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if attempts.Load() != 2 {
		t.Errorf("expected 2 attempts, got %d", attempts.Load())
	}
}

func TestMatchRoute_InvalidResponse(t *testing.T) {
	t.Parallel()

	server := newRouteMatchServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`not json`))
	})

	c := connectedRouteClient(t, server.URL)

	_, err := c.MatchRoute(context.Background(), "a", "")
	if err == nil || !strings.Contains(err.Error(), "failed to decode route match response") {
		t.Errorf("expected decode error, got %v", err)
	}
}

func TestMatchRoute_TokenSourceError(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server := newRouteMatchServer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	})

	c := connectedRouteClient(t, server.URL, WithAuthTokenSource(func(context.Context) (string, error) {
		return "", errors.New("identity provider down")
	}))

	_, err := c.MatchRoute(context.Background(), "a", "")
	if err == nil || !strings.Contains(err.Error(), "identity provider down") {
		t.Errorf("expected token source error, got %v", err)
	}

	if calls.Load() != 0 {
		t.Errorf("expected no request, got %d", calls.Load())
	}
}

func TestMatchRoute_InvalidInput(t *testing.T) {
	t.Parallel()

	server := newRouteMatchServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	connected := connectedRouteClient(t, server.URL)

	var nilClient *Client

	tests := []struct {
		name     string
		client   *Client
		routeKey string
		wantErr  string
	}{
		{name: "nil client", client: nilClient, routeKey: "a", wantErr: "alert client is nil"},
		{name: "not connected", client: New("http://example.com"), routeKey: "a", wantErr: "client not connected - call Connect() first"},
		{name: "empty route key", client: connected, routeKey: "", wantErr: "route key cannot be empty"},
		{name: "blank route key", client: connected, routeKey: "  ", wantErr: "route key cannot be empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result, err := tt.client.MatchRoute(context.Background(), tt.routeKey, "")
			if result != nil {
				t.Errorf("expected nil result, got %+v", result)
			}

			if err == nil || err.Error() != tt.wantErr {
				t.Errorf("expected error %q, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestResolveRoute(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		alertType string
		response  string
		want      *types.RouteResolution
	}{
		{
			name:      "route",
			alertType: "security",
			response: `{"routeKey":"payments/a&b","alertType":"security","route":{"name":"PAY","owner":"team-payments","domain":"Commerce"},"matchType":"prefix",` +
				`"key":"payments","fallback":false,"channelType":"security","channel":"C1234567890","channelName":"payments-security"}`,
			want: &types.RouteResolution{
				RouteKey: "payments/a&b", AlertType: "security", Route: &types.RouteResolutionRoute{Name: "PAY", Owner: "team-payments", Domain: "Commerce"},
				MatchType: types.RouteKeyMatchPrefix, Key: "payments", ChannelType: "security", Channel: "C1234567890", ChannelName: "payments-security",
			},
		},
		{
			name:     "fallback",
			response: `{"routeKey":"payments/a&b","alertType":"","fallback":true,"channelType":"default","channel":"C1234567890"}`,
			want: &types.RouteResolution{
				RouteKey: "payments/a&b", Fallback: true, ChannelType: types.DefaultChannelType, Channel: "C1234567890",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var gotPath, gotRouteKey, gotAlertType string

			server := newRouteMatchServer(t, func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotRouteKey = r.URL.Query().Get("routeKey")
				gotAlertType = r.URL.Query().Get("alertType")
				_, _ = w.Write([]byte(tt.response))
			})

			result, err := connectedRouteClient(t, server.URL).ResolveRoute(context.Background(), "payments/a&b", tt.alertType)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(tt.want, result) {
				t.Errorf("expected %+v, got %+v", tt.want, result)
			}

			if gotPath != "/routes/match" || gotRouteKey != "payments/a&b" || gotAlertType != tt.alertType {
				t.Errorf("unexpected request: path %q, route key %q, alert type %q", gotPath, gotRouteKey, gotAlertType)
			}
		})
	}
}

func TestResolveRoute_CustomEndpoint(t *testing.T) {
	t.Parallel()

	var gotPath string

	server := newRouteMatchServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{}`))
	})

	c := connectedRouteClient(t, server.URL, WithRoutesMatchEndpoint("v2/routes/match"))

	if _, err := c.ResolveRoute(context.Background(), "a", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotPath != "/v2/routes/match" {
		t.Errorf("expected path /v2/routes/match, got %s", gotPath)
	}
}

func TestResolveRoute_NotConfigured(t *testing.T) {
	t.Parallel()

	server := newRouteMatchServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"The server is not configured with routes"}`))
	})

	result, err := connectedRouteClient(t, server.URL).ResolveRoute(context.Background(), "a", "")
	if result != nil {
		t.Errorf("expected nil result, got %+v", result)
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("expected *APIError with status 404, got %v", err)
	}
}

func TestResolveRoute_InvalidInput(t *testing.T) {
	t.Parallel()

	var nilClient *Client

	if _, err := nilClient.ResolveRoute(context.Background(), "a", ""); err == nil {
		t.Error("expected error for nil client")
	}

	if _, err := New("http://example.com").ResolveRoute(context.Background(), "a", ""); err == nil {
		t.Error("expected error for client that is not connected")
	}
}
