# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.12.0] - 2026-12-30

### Added
- `ResolveRoute` returns the optional domain of the route (`Route.Domain`). Requires core v0.51.0 or later: it is empty with older servers

### Changed
- Requires `github.com/slackmgr/types` v0.27.0. Alert clients need no changes. Applications that also use the database types in `types` must upgrade `core`, since the types moved there in v0.26.0

## [0.11.0] - 2026-12-28

### Added
- `ResolveRoute(ctx, routeKey, alertType)`: returns the route that a route key belongs to, and the channel for the alert type (`types.RouteResolution`), using `GET /routes/match` of the API. Requires core v0.48.0 or later, configured with routes: other servers answer 404. `MatchRoute` works with both configuration formats
- `WithRoutesMatchEndpoint`: the endpoint path used by `ResolveRoute` (default `routes/match`)

### Changed
- Requires `github.com/slackmgr/types` v0.24.0

## [0.10.0] - 2026-12-02

### Added
- `MatchRoute` results include `Pattern`: the exact value, prefix or regular expression of the rule that matched the route key (requires core v0.36.0 or later; empty with older servers)

### Changed
- Requires `github.com/slackmgr/types` v0.17.0

## [0.9.0] - 2026-12-02

### Added
- `MatchRoute(ctx, routeKey, alertType)`: returns the routing rule (`types.RouteMatch`, including the optional owner) that alerts with the route key are routed by, using `GET /mappings/match` of the API (requires the config:read scope). Retried and time limited like `Send`
- `WithMappingsMatchEndpoint`: the endpoint path used by `MatchRoute` (default `mappings/match`)

### Changed
- Requires `github.com/slackmgr/types` v0.16.0

## [0.8.0] - 2026-11-24

### Changed
- `Connect` and `Ping` no longer call the `WithAuthTokenSource` function, since the ping endpoint of the API is public. `Connect` no longer fails when the identity provider is unavailable; a failing token source surfaces at the first send instead

### Fixed
- An empty token from `WithAuthTokenSource` fails the send with `ErrEmptyAuthToken`, without retries. Before, the request was sent without an `Authorization` header

## [0.7.0] - 2026-11-24

### Added
- `WithAuthTokenSource(func(ctx context.Context) (string, error))`: gets the `Authorization` token before every attempt (including retries), for expiring tokens such as OAuth2/OIDC access tokens, e.g. from a `golang.org/x/oauth2` token source. An error fails the send without retries. Mutually exclusive with `WithAuthToken` and `WithBasicAuth`
- README: Authentication section (API keys and OAuth2/OIDC access tokens)

### Changed
- Bumped `github.com/slackmgr/types` to v0.15.0 (adds the REST API authentication types; no changes to `Alert`)

## [0.6.1] - 2026-11-15

### Changed
- Bumped `github.com/slackmgr/types` to v0.13.0: alerts are sent without zero-valued fields (e.g. no empty strings for unset `severity` or webhook `buttonStyle`). The API treats a missing field like the zero value, so this works with all API versions

## [0.6.0] - 2026-11-13

### Removed
- **Breaking:** Client-side rate limit pacing (`WithRateLimitPacing`, `APIError.NotSent`). Its model of the API's rate limiter could not be accurate (other senders, route key mapping, multiple API instances), and since the API accepts or rejects a request as a whole, a 429 is safe to retry. The client now relies on the `Retry-After` header of 429 responses

### Changed
- `Retry-After` waits get a random extra of up to 20%, so that concurrent requests rejected together do not all retry at the same moment
- `WithSendTimeout` also limits `Connect` and `Ping` when the context has no deadline
- When the context is done while waiting for a retry (backoff or `Retry-After`), the error wraps both the error of the previous attempt and the context error, and `SendWithResponse` returns the metadata of the previous response. Previously, a cancelled backoff returned only the previous error
- A `Retry-After` shorter than the initial backoff of `WithRetryBackoff` (e.g. `0`, or a date in the past) waits the initial backoff, instead of retrying right away
- The HTTP transport has the settings of `http.DefaultTransport`: dial and TLS handshake timeouts, and HTTP/2 (also with `WithTLSConfig`). The client uses a copy of the `WithTLSConfig` config
- `Connect` rejects a base URL that is not an absolute `http` or `https` URL
- `Close` and `RestyClient` are safe to call on a nil client; `Connect` returns an error for one
- Docs: corrected the descriptions of when retrying stops early, which retries use backoff, and the errors returned when a wait would pass the context deadline

### Fixed
- The `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` environment variables were ignored
- `DefaultRetryCondition` retried errors that cannot succeed: server certificate verification failures, and a server that does not speak TLS
- Exceeding `WithMaxRedirects` (including any redirect with `WithMaxRedirects(0)`) returned an error that was retried. The redirect response is now returned as an `APIError` with its 3xx status, which is not retried
- `WithMaxRedirects(n)` followed only `n-1` redirects
- A huge `Retry-After` value overflowed, so the client retried immediately and `APIError.RetryAfter` was negative. `Retry-After` is now capped at 24 hours

## [0.5.1] - 2026-11-12

### Changed
- `Connect` can be called again after it fails, e.g. once the API is available. Previously, a failed `Connect` returned the same error forever
- Docs: the `Retry-After` header is honoured for any response that has it, not only 429; `WithRetryBackoff` waits are jittered between 50% and 100% of the backoff; corrected the `ResponseMetadata` and `APIError` docs

### Fixed
- `DefaultRetryCondition` did not retry attempts that exceeded `WithTimeout`, as their error matches `context.DeadlineExceeded`
- Rate limit pacing kept the tokens of attempts without a response (e.g. connection refused while the API restarts), so retries were delayed by the time to refill them, or not sent at all
- After a failed `Connect`, `Send` and `Ping` still sent requests
- Data race between `Connect` and concurrent `Send`, `Ping`, `Close` or `RestyClient` calls

## [0.5.0] - 2026-11-12

### Added
- `APIError`: typed error for non-2xx responses, with status code, message, `Retry-After` wait and number of attempts
- `ErrRateLimited`: matches an `APIError` with status 429 via `errors.Is`
- `WithSendTimeout(time.Duration)`: maximum total time of `Send`/`SendWithResponse`, including retries and waits, when the context has no deadline (default 2m, 0 disables). Previously, a send without a context deadline could block for several minutes
- `WithRetryBackoff(initial, max time.Duration)`: backoff for retries of 5xx responses and connection errors, replacing `WithRetryWaitTime` and `WithRetryMaxWaitTime`
- `WithRetryCondition(func(statusCode int, err error) bool)` and `DefaultRetryCondition`: retry condition without resty types, replacing `WithRetryPolicy` and `DefaultRetryPolicy`
- `WithMaxRateLimitWait(time.Duration)`: longest wait because of the rate limit, i.e. a 429's `Retry-After` or client-side pacing (default 1m, 1s–10min)
- Client-side rate limit pacing (`WithRateLimitPacing`, enabled by default): the client mirrors the API's per-channel token buckets from the `RateLimit-Policy` and `RateLimit-*` headers and waits before sending requests that would be rejected with 429. If the wait exceeds `WithMaxRateLimitWait` or the context deadline, it returns an `APIError` with `NotSent` set, without sending

### Changed
- The retry condition is only called for failed attempts (error or non-2xx response). Previously, as a resty retry condition, it was also called for successful responses
- Retries are handled by the client instead of resty. Requests made directly on `RestyClient()` are no longer retried
- The client stops retrying when the requested `Retry-After` exceeds `WithMaxRateLimitWait`, or when the next wait would pass the context deadline
- Clarified the docs of `WithRetryCount` and the retry options: backoff only applies to retries of 5xx responses and connection errors, 429 retries wait for `Retry-After`
- Connection refused is now retried by `DefaultRetryCondition`, as it is what clients typically get while the API restarts or is redeployed
- The default `User-Agent` is `slack-manager-go-client/<module version>` (from the build info, `dev` if unknown), instead of the fixed `slack-manager-go-client/1.0`
- Lint: check the format strings of `types.Logger` methods

### Deprecated
- `WithRetryWaitTime` and `WithRetryMaxWaitTime`: use `WithRetryBackoff`
- `WithRetryPolicy`: use `WithRetryCondition`
- `DefaultRetryPolicy`: use `DefaultRetryCondition`

### Fixed
- `Retry-After` waits were capped by `WithRetryMaxWaitTime` (default 3s), so the client retried before the rate limit window opened and used up its retries on certain 429s
- A `Retry-After` date in the past made the client wait the full max wait instead of retrying immediately

## [0.4.0] - 2026-11-05

### Added
- `WithAlertClient(string)`: sets `Alert.Client` (the monitoring tool or integration, used by Slack Manager for grouping, filtering and reporting) on every sent alert that has no client. The caller's alerts are never modified. Values longer than `types.MaxClientLength` (100) characters are rejected by `Connect`

### Changed
- Bump `github.com/slackmgr/types` to v0.11.0 (adds `Alert.Client`)

## [0.3.3] - 2026-11-03

### Changed

- Bump `github.com/slackmgr/types` to v0.10.0 (adds `WebhookResult` and `WebhookResponse` for webhook receiver feedback)

## [0.3.2] - 2026-11-03

### Changed

- Bump `github.com/slackmgr/types` to v0.9.0 (adds `Webhook.AfterClick` for webhook post-click state)

## [0.3.1] - 2026-10-30

### Changed

- Bump `github.com/slackmgr/types` to v0.8.0

## [0.3.0] - 2026-10-21

### Added

- Deprecated `Client.SendAlert` and `Client.SendAlerts` methods, wrapping `Client.Send`, for compatibility with the legacy client library
- README section on migrating from the legacy client library

### Changed

- Minimum Go version is now 1.26
- Update GitHub Actions to latest versions (`actions/checkout` v7.0.1, `actions/setup-go` v7.0.0, `github/codeql-action` v4.39.0, `golangci/golangci-lint-action` v9.3.0)
- CI and code scanning workflows read the Go version (major.minor) from `go.mod` and install the latest patch release (`check-latest: true`), so all jobs, including gosec and both govulncheck runs, use the same Go version
- Bump `github.com/slackmgr/types` dependency to v0.7.1
- Use `errors.AsType` in `DefaultRetryPolicy` (no behaviour change)
- Disable the `exhaustruct_v5` linter (renamed in golangci-lint 2.15), matching the existing `exhaustruct` exclusion

## [0.2.8] - 2026-05-11

### Changed

- Bump `github.com/slackmgr/types` dependency to v0.6.1

## [0.2.7] - 2026-05-08

### Changed

- Bump `github.com/slackmgr/types` dependency to v0.5.2

## [0.2.6] - 2026-05-07

### Changed

- Bump `github.com/slackmgr/types` dependency to v0.5.1

## [0.2.5] - 2026-05-06

### Changed

- Bump `github.com/slackmgr/types` dependency to v0.5.0

## [0.2.4] - 2026-04-14

### Changed

- Bump `github.com/slackmgr/types` dependency to v0.4.1

## [0.2.3] - 2026-02-26

### Changed

- Bump `github.com/slackmgr/types` dependency to v0.4.0
- Bump `golang.org/x/net` to v0.51.0

## [0.2.2] - 2026-02-23

### Added

- `SendWithResponse` method returning `*ResponseMetadata` (StatusCode, Duration, Headers) alongside the error
- `ResponseMetadata` type for inspecting HTTP response details such as status code, round-trip duration, and response headers

### Changed

- `Send` now delegates to `SendWithResponse`, removing duplicated validation and marshalling logic

## [0.2.1] - 2026-02-23

### Fixed

- Do not retry permanent connection failures in `DefaultRetryPolicy`

## [0.2.0] - 2026-02-19

### Changed

- Rename Go module from `github.com/peteraglen/slack-manager-go-client` to `github.com/slackmgr/go-client`
- Rename types dependency from `github.com/peteraglen/slack-manager-common` to `github.com/slackmgr/types` and bump to v0.3.0

## [0.1.1] - 2026-02-19

### Added

- README.md with installation, usage, configuration, and build documentation
- CHANGELOG.md
- CI workflow (GitHub Actions) with test, lint, and security scan jobs
- Package-level doc comment (`doc.go`) for pkg.go.dev
- Go doc comments on all public symbols with cross-references

### Changed

- Switch from LGPL-3.0 to MIT License
- Expand CLAUDE.md with tagging/release process and README sync guidance
- Bump `slack-manager-common` dependency to v0.2.1
- Bump `resty` to v2.17.2 and `golang.org/x/net` to v0.50.0
- Move CI workflow to `.github/workflows/` (was `workflows/`)

## [0.1.0] - 2026-01-21

### Added

- HTTP transport configuration options: `WithMaxIdleConns`, `WithMaxConnsPerHost`,
  `WithIdleConnTimeout`, `WithDisableKeepAlive`, `WithTLSConfig`, `WithMaxRedirects`
- Endpoint configuration options: `WithAlertsEndpoint`, `WithPingEndpoint`
- `Ping` method for checking API connectivity after initial connect
- `Close` method for releasing idle connections
- `RestyClient` method for advanced access to the underlying resty client
- `Retry-After` header support for rate-limit-aware retries
- Comprehensive unit tests using `httptest`
- CLAUDE.md with project guidance and build configuration

### Fixed

- Context propagation through all requests
- Error wrapping with `%w` for chain inspection
- URL sanitization to prevent credential leaking in error messages
- Options validation consolidated into `Options.Validate()`

### Changed

- Bump `slack-manager-common` dependency

## [0.0.2] - 2025-12-29

### Added

- MIT License (subsequently changed — see v0.1.x unreleased)

### Changed

- Update `slack-manager-common` dependency

## [0.0.1] - 2024-05-30

### Added

- Initial implementation: `Client`, `New`, `Connect`, `Send`
- Functional options pattern for configuration
- `DefaultRetryPolicy` with retry on 429/5xx, skip on DNS and context errors
- `RequestLogger` interface and `NoopLogger` default
- `WithRetryCount`, `WithRetryWaitTime`, `WithRetryMaxWaitTime` options
- `WithAuthToken`, `WithAuthScheme`, `WithBasicAuth` options
- `WithTimeout`, `WithUserAgent`, `WithRequestHeader` options
- `WithRequestLogger`, `WithRetryPolicy` options

[Unreleased]: https://github.com/slackmgr/go-client/compare/v0.12.0...HEAD
[0.12.0]: https://github.com/slackmgr/go-client/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/slackmgr/go-client/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/slackmgr/go-client/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/slackmgr/go-client/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/slackmgr/go-client/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/slackmgr/go-client/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/slackmgr/go-client/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/slackmgr/go-client/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/slackmgr/go-client/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/slackmgr/go-client/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/slackmgr/go-client/compare/v0.3.3...v0.4.0
[0.3.3]: https://github.com/slackmgr/go-client/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/slackmgr/go-client/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/slackmgr/go-client/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/slackmgr/go-client/compare/v0.2.8...v0.3.0
[0.2.8]: https://github.com/slackmgr/go-client/compare/v0.2.7...v0.2.8
[0.2.7]: https://github.com/slackmgr/go-client/compare/v0.2.6...v0.2.7
[0.2.6]: https://github.com/slackmgr/go-client/compare/v0.2.5...v0.2.6
[0.2.5]: https://github.com/slackmgr/go-client/compare/v0.2.4...v0.2.5
[0.2.4]: https://github.com/slackmgr/go-client/compare/v0.2.3...v0.2.4
[0.2.3]: https://github.com/slackmgr/go-client/compare/v0.2.2...v0.2.3
[0.2.2]: https://github.com/slackmgr/go-client/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/slackmgr/go-client/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/slackmgr/go-client/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/slackmgr/go-client/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/slackmgr/go-client/compare/v0.0.2...v0.1.0
[0.0.2]: https://github.com/slackmgr/go-client/compare/v0.0.1...v0.0.2
[0.0.1]: https://github.com/slackmgr/go-client/releases/tag/v0.0.1
