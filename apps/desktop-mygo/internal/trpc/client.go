package trpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const defaultLambdaPath = "/trpc/lambda"

// TokenSource supplies the access token sent with each tRPC call and
// refreshes it once after a 401 answer. An *auth.Service implements it.
type TokenSource interface {
	// AccessToken returns a currently valid access token.
	AccessToken(ctx context.Context) (string, error)
	// Refresh refreshes the access token after a 401 answer.
	Refresh(ctx context.Context) error
}

// ClientOption configures a Client.
type ClientOption func(*Client)

// Client calls LobeHub's lambda tRPC procedures over HTTP.
type Client struct {
	baseURL    string
	lambdaPath string
	httpClient *http.Client
	header     http.Header
	tokens     TokenSource
}

// NewClient creates a client for the LobeHub server at baseURL (for example
// "https://chat.veryshiny.net"). Procedures are called under /trpc/lambda.
func NewClient(baseURL string, opts ...ClientOption) *Client {
	client := &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		lambdaPath: defaultLambdaPath,
		httpClient: http.DefaultClient,
		header:     make(http.Header),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(client)
		}
	}
	return client
}

// WithHTTPClient sets the HTTP client used for requests.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *Client) {
		if httpClient != nil {
			c.httpClient = httpClient
		}
	}
}

// WithHeader adds a header sent with every request (for example Authorization).
func WithHeader(key, value string) ClientOption {
	return func(c *Client) {
		c.header.Set(key, value)
	}
}

// WithTokenSource makes every call send the access token from source in the
// Oidc-Auth header — the header the server's lambda tRPC reads the OIDC token
// from (LOBE_CHAT_OIDC_AUTH_HEADER) — and as Authorization: Bearer, with one
// token refresh and a retry on a 401 answer. The token is read through source
// for each call, so a refreshed token is used by the retry and by later
// calls.
func WithTokenSource(source TokenSource) ClientOption {
	return func(c *Client) {
		if source != nil {
			c.tokens = source
		}
	}
}

// WithLambdaPath overrides the tRPC lambda path prefix (default "/trpc/lambda").
func WithLambdaPath(lambdaPath string) ClientOption {
	return func(c *Client) {
		if lambdaPath == "" {
			lambdaPath = defaultLambdaPath
		}
		if !strings.HasPrefix(lambdaPath, "/") {
			lambdaPath = "/" + lambdaPath
		}
		c.lambdaPath = strings.TrimRight(lambdaPath, "/")
	}
}

// Call invokes procedure by name with input, encoding the input as superjson.
// Queries use GET with an input query parameter; mutations use POST with a
// superjson JSON body. The superjson result envelope is decoded into Go values
// (time.Time for Dates, Undefined for undefined). A tRPC error envelope is
// returned as *Error.
//
// When the client has a token source, each call sends Oidc-Auth: <access
// token> (what the server's lambda context authenticates OIDC from) and
// Authorization: Bearer <access token>; a 401 answer refreshes the token once
// through the source and retries the call with the refreshed token.
func (c *Client) Call(ctx context.Context, procedure string, input any) (any, error) {
	definition, ok := LookupProcedure(procedure)
	if !ok {
		return nil, fmt.Errorf("trpc: unknown procedure %q", procedure)
	}
	var method string
	switch definition.Kind {
	case KindQuery:
		method = http.MethodGet
	case KindMutation:
		method = http.MethodPost
	case KindSubscription:
		return nil, fmt.Errorf("trpc: subscription %q is not supported (no SSE streaming)", procedure)
	default:
		return nil, fmt.Errorf("trpc: procedure %q has unsupported kind %q", procedure, definition.Kind)
	}
	value, err := c.call(ctx, method, procedure, input)
	if err != nil && c.tokens != nil && ctx.Err() == nil && isUnauthorized(err) {
		if rerr := c.tokens.Refresh(ctx); rerr != nil {
			return nil, rerr
		}
		return c.call(ctx, method, procedure, input)
	}
	return value, err
}

// isUnauthorized reports whether err is a 401 answer: the access token was
// refused.
func isUnauthorized(err error) bool {
	var trpcErr *Error
	return errors.As(err, &trpcErr) && trpcErr.HTTPStatus == http.StatusUnauthorized
}

func (c *Client) call(ctx context.Context, method, procedure string, input any) (any, error) {
	endpoint, err := c.endpointURL(procedure)
	if err != nil {
		return nil, err
	}
	var body []byte
	if input != nil {
		body, err = MarshalSuperJSON(input)
		if err != nil {
			return nil, fmt.Errorf("trpc: encode input for %s: %w", procedure, err)
		}
	}
	var bodyReader io.Reader
	if method == http.MethodGet {
		if body != nil {
			query := endpoint.Query()
			query.Set("input", string(body))
			endpoint.RawQuery = query.Encode()
		}
	} else if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), bodyReader)
	if err != nil {
		return nil, fmt.Errorf("trpc: build request for %s: %w", procedure, err)
	}
	for key, values := range c.header {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	if c.tokens != nil {
		token, err := c.tokens.AccessToken(ctx)
		if err != nil {
			return nil, err
		}
		if token != "" {
			request.Header.Set("Oidc-Auth", token)
			request.Header.Set("Authorization", "Bearer "+token)
		}
	}
	if method != http.MethodGet && request.Header.Get("Content-Type") == "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("trpc: call %s: %w", procedure, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("trpc: read response for %s: %w", procedure, err)
	}
	return decodeResponse(response.StatusCode, responseBody)
}

func (c *Client) endpointURL(procedure string) (*url.URL, error) {
	if c.baseURL == "" {
		return nil, fmt.Errorf("trpc: client base URL is empty")
	}
	parsed, err := url.Parse(c.baseURL)
	if err != nil {
		return nil, fmt.Errorf("trpc: invalid base URL %q: %w", c.baseURL, err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("trpc: base URL %q must include scheme and host", c.baseURL)
	}
	lambdaPath := c.lambdaPath
	if lambdaPath == "" {
		lambdaPath = defaultLambdaPath
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + lambdaPath + "/" + procedure
	parsed.RawPath = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed, nil
}

func decodeResponse(statusCode int, body []byte) (any, error) {
	var envelope struct {
		Result *struct {
			Data json.RawMessage `json:"data"`
		} `json:"result"`
		Error json.RawMessage `json:"error"`
	}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &envelope); err != nil {
			if statusCode < 200 || statusCode >= 300 {
				return nil, &Error{HTTPStatus: statusCode, Message: strings.TrimSpace(string(body))}
			}
			return nil, fmt.Errorf("trpc: invalid JSON response (HTTP %d): %w", statusCode, err)
		}
	}
	if len(envelope.Error) > 0 && !bytes.Equal(bytes.TrimSpace(envelope.Error), []byte("null")) {
		return nil, decodeErrorEnvelope(envelope.Error, statusCode)
	}
	if envelope.Result == nil || len(envelope.Result.Data) == 0 {
		if statusCode < 200 || statusCode >= 300 {
			message := strings.TrimSpace(string(body))
			if message == "" {
				message = http.StatusText(statusCode)
			}
			return nil, &Error{HTTPStatus: statusCode, Message: message}
		}
		return nil, fmt.Errorf("trpc: malformed response (HTTP %d): missing result.data", statusCode)
	}
	value, err := UnmarshalSuperJSON(envelope.Result.Data)
	if err != nil {
		return nil, fmt.Errorf("trpc: decode result envelope: %w", err)
	}
	return value, nil
}

func decodeErrorEnvelope(raw json.RawMessage, statusCode int) *Error {
	shape := raw
	var wrapper struct {
		JSON json.RawMessage `json:"json"`
	}
	if err := json.Unmarshal(raw, &wrapper); err == nil && len(wrapper.JSON) > 0 && !bytes.Equal(bytes.TrimSpace(wrapper.JSON), []byte("null")) {
		shape = wrapper.JSON
	}
	var payload struct {
		Message string `json:"message"`
		Data    struct {
			Code       string `json:"code"`
			HTTPStatus int    `json:"httpStatus"`
			Path       string `json:"path"`
		} `json:"data"`
	}
	_ = json.Unmarshal(shape, &payload)
	err := &Error{
		Message:    payload.Message,
		Code:       payload.Data.Code,
		HTTPStatus: payload.Data.HTTPStatus,
		Path:       payload.Data.Path,
	}
	if err.HTTPStatus == 0 {
		err.HTTPStatus = statusCode
	}
	if err.Message == "" {
		err.Message = http.StatusText(err.HTTPStatus)
	}
	return err
}
