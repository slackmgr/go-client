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
	if c == nil {
		return nil, errors.New("alert client is nil")
	}

	conn := c.conn.Load()
	if conn == nil {
		return nil, errors.New("client not connected - call Connect() first")
	}

	if strings.TrimSpace(routeKey) == "" {
		return nil, errors.New("route key cannot be empty")
	}

	query := url.Values{"routeKey": []string{routeKey}}
	if alertType != "" {
		query.Set("alertType", alertType)
	}

	path := c.options.mappingsMatchEndpoint + "?" + query.Encode()

	ctx, cancel := c.withSendTimeout(ctx)
	defer cancel()

	response, err := c.execute(ctx, conn.client, http.MethodGet, path, nil, true)
	if err != nil {
		return nil, err
	}

	result := &types.RouteMatch{}
	if err := json.Unmarshal(response.Body(), result); err != nil {
		return nil, fmt.Errorf("failed to decode route match response: %w", err)
	}

	return result, nil
}
