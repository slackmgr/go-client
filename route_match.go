package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/slackmgr/types"
)

// MatchRoute returns the routing rule that alerts with the given route key and alert type are routed by, as
// determined by the routing rules of the Slack Manager (GET /mappings/match). alertType may be empty. Use it to
// find the owner of a route key: [types.RouteMatchRule.Owner], and the value of the rule that matched it:
// [types.RouteMatch.Pattern].
//
// No matching rule is not an error: the result then has Matched false and no Rule. Note that a rule can match
// and still have no owner, and that a [types.RouteMatchAll] match means a catch-all rule matched, so the route
// key is typically not explicitly owned by anyone.
//
// [Client.Connect] must be called first. The request needs the config:read scope when the API requires
// authentication. Like [Client.Send], it is retried (see [WithRetryCount]) and limited to [WithSendTimeout]
// when ctx has no deadline. A non-2xx response is returned as an [*APIError]; a server without the endpoint
// answers 404.
func (c *Client) MatchRoute(ctx context.Context, routeKey, alertType string) (*types.RouteMatch, error) {
	result := &types.RouteMatch{}

	if err := c.lookupRoute(ctx, func(o *Options) string { return o.mappingsMatchEndpoint }, routeKey, alertType, result); err != nil {
		return nil, err
	}

	return result, nil
}

// ResolveRoute returns the route that a route key belongs to, and the channel that alerts with the route key and
// alert type are sent to (GET /routes/match). alertType may be empty. Use it to find the owner of a route key:
// [types.RouteResolutionRoute.Owner].
//
// It is only available when the Slack Manager (core v0.48.0 or later) is configured with routes. Otherwise, the
// server answers 404, which is returned as an [*APIError]. [Client.MatchRoute] works with both routes and routing
// rules.
//
// No matching route is not an error: the result then has no Route, and the channel is a fallback channel. A route
// can also have no channel for the alert type, in which case Route is set and Fallback is true.
//
// Connecting, authentication, retries and timeouts work as for [Client.MatchRoute].
func (c *Client) ResolveRoute(ctx context.Context, routeKey, alertType string) (*types.RouteResolution, error) {
	result := &types.RouteResolution{}

	if err := c.lookupRoute(ctx, func(o *Options) string { return o.routesMatchEndpoint }, routeKey, alertType, result); err != nil {
		return nil, err
	}

	return result, nil
}

// lookupRoute sends a GET request with the route key and alert type to an endpoint, and decodes the response into
// result.
func (c *Client) lookupRoute(ctx context.Context, endpoint func(*Options) string, routeKey, alertType string, result any) error {
	if c == nil {
		return errors.New("alert client is nil")
	}

	conn := c.conn.Load()
	if conn == nil {
		return errors.New("client not connected - call Connect() first")
	}

	if strings.TrimSpace(routeKey) == "" {
		return errors.New("route key cannot be empty")
	}

	query := url.Values{"routeKey": []string{routeKey}}
	if alertType != "" {
		query.Set("alertType", alertType)
	}

	path := endpoint(c.options) + "?" + query.Encode()

	ctx, cancel := c.withSendTimeout(ctx)
	defer cancel()

	response, err := c.execute(ctx, conn.client, http.MethodGet, path, nil, true)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(response.Body(), result); err != nil {
		return fmt.Errorf("failed to decode route match response: %w", err)
	}

	return nil
}
