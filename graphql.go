package graphql

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/shurcooL/graphql/internal/jsonutil"
)

// Client is a GraphQL client.
type Client struct {
	url        string       // GraphQL server URL.
	httpClient *http.Client // Non-nil.
	options    *clientOptions
}

// NewClient creates a GraphQL client targeting the specified GraphQL server URL.
// If httpClient is nil, then http.DefaultClient is used.
func NewClient(url string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		url:        url,
		httpClient: httpClient,
	}
}

// ClientOptFunc configures a client during construction. Options should not be
// applied to clients that are already in use.
type ClientOptFunc func(*Client)

type clientOptions struct {
	headers map[string]string
	cookies map[string]string
}

// optionsForUpdate returns the client's options, allocating them on first use.
func (c *Client) optionsForUpdate() *clientOptions {
	if c.options == nil {
		c.options = &clientOptions{}
	}
	return c.options
}

// WithHeader sets the given request header on each GraphQL operation.
// The last option for a header name wins, ignoring case.
func WithHeader(name, value string) ClientOptFunc {
	return func(c *Client) {
		options := c.optionsForUpdate()
		if options.headers == nil {
			options.headers = make(map[string]string)
		}
		options.headers[http.CanonicalHeaderKey(name)] = value
	}
}

// WithCookie adds the given cookie to each GraphQL operation.
// The last option for a cookie name wins.
func WithCookie(name, value string) ClientOptFunc {
	return func(c *Client) {
		options := c.optionsForUpdate()
		if options.cookies == nil {
			options.cookies = make(map[string]string)
		}
		options.cookies[name] = value
	}
}

// NewClientWithOptions creates a GraphQL client like NewClient and applies
// the given options in order.
func NewClientWithOptions(url string, httpClient *http.Client, options ...ClientOptFunc) *Client {
	c := NewClient(url, httpClient)
	for _, opt := range options {
		opt(c)
	}
	return c
}

// Query executes a single GraphQL query request,
// with a query derived from q, populating the response into it.
// q should be a pointer to struct that corresponds to the GraphQL schema.
func (c *Client) Query(ctx context.Context, q any, variables map[string]any) error {
	return c.do(ctx, queryOperation, q, variables)
}

// Mutate executes a single GraphQL mutation request,
// with a mutation derived from m, populating the response into it.
// m should be a pointer to struct that corresponds to the GraphQL schema.
func (c *Client) Mutate(ctx context.Context, m any, variables map[string]any) error {
	return c.do(ctx, mutationOperation, m, variables)
}

// do executes a single GraphQL operation.
func (c *Client) do(ctx context.Context, op operationType, v any, variables map[string]any) error {
	var query string
	switch op {
	case queryOperation:
		query = constructQuery(v, variables)
	case mutationOperation:
		query = constructMutation(v, variables)
	}
	in := struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables,omitempty"`
	}{
		Query:     query,
		Variables: variables,
	}
	var buf bytes.Buffer
	err := json.NewEncoder(&buf).Encode(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.options != nil {
		for name, value := range c.options.headers {
			req.Header.Set(name, value)
		}
		for name, value := range c.options.cookies {
			req.AddCookie(&http.Cookie{Name: name, Value: value})
		}
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("non-200 OK status code: %v body: %q", resp.Status, body)
	}
	var out struct {
		Data   *json.RawMessage
		Errors errors
		//Extensions any // Unused.
	}
	err = json.NewDecoder(resp.Body).Decode(&out)
	if err != nil {
		// TODO: Consider including response body in returned error, if deemed helpful.
		return err
	}
	if out.Data != nil {
		err := jsonutil.UnmarshalGraphQL(*out.Data, v)
		if err != nil {
			// TODO: Consider including response body in returned error, if deemed helpful.
			return err
		}
	}
	if len(out.Errors) > 0 {
		return out.Errors
	}
	return nil
}

// errors represents the "errors" array in a response from a GraphQL server.
// If returned via error interface, the slice is expected to contain at least 1 element.
//
// Specification: https://spec.graphql.org/October2021/#sec-Errors.
type errors []struct {
	Message   string
	Locations []struct {
		Line   int
		Column int
	}
}

// Error implements error interface.
func (e errors) Error() string {
	return e[0].Message
}

type operationType uint8

const (
	queryOperation operationType = iota
	mutationOperation
	//subscriptionOperation // Unused.
)
