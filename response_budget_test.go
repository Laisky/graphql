package graphql_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Laisky/graphql"
)

type budgetTransport func(*http.Request) (*http.Response, error)

func (rt budgetTransport) RoundTrip(req *http.Request) (*http.Response, error) { return rt(req) }

type budgetBody struct {
	io.Reader
	read, closed int
}

func (b *budgetBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err
}

func (b *budgetBody) Close() error {
	b.closed++
	return nil
}

func TestClientResponseReadBudget(t *testing.T) {
	const limit = 1 << 20
	const start, end = `{"data":{"name":"`, `"}}`
	reply := func(size int) string {
		return start + strings.Repeat("x", size-len(start)-len(end)) + end
	}
	for _, test := range []struct {
		name     string
		status   int
		body     string
		options  []graphql.ClientOptFunc
		wantRead int // Negative skips an exact count for a valid prefix.
		wantErr  bool
	}{
		{"default accepts large reply", http.StatusOK, reply(limit + 1), nil, limit + 1, false},
		{"zero is unlimited", http.StatusOK, reply(limit + 1), []graphql.ClientOptFunc{graphql.WithMaxResponseBytes(1), graphql.WithMaxResponseBytes(0)}, limit + 1, false},
		{"negative is unlimited", http.StatusOK, reply(limit + 1), []graphql.ClientOptFunc{graphql.WithMaxResponseBytes(-1)}, limit + 1, false},
		{"exactly at limit", http.StatusOK, reply(limit), []graphql.ClientOptFunc{graphql.WithMaxResponseBytes(limit)}, limit, false},
		{"one byte over", http.StatusOK, reply(limit + 1), []graphql.ClientOptFunc{graphql.WithMaxResponseBytes(limit)}, limit, true},
		{"accepts complete prefix", http.StatusOK, reply(256) + strings.Repeat(" ", 2*limit), []graphql.ClientOptFunc{graphql.WithMaxResponseBytes(limit)}, -1, false},
		{"limits error text", http.StatusBadGateway, strings.Repeat("A", limit+1), []graphql.ClientOptFunc{graphql.WithMaxResponseBytes(limit)}, limit, true},
		{"default preserves full error", http.StatusBadGateway, strings.Repeat("A", limit+1), nil, limit + 1, true},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			t.Run(test.name+"/"+method, func(t *testing.T) {
				body := &budgetBody{Reader: strings.NewReader(test.body)}
				resp := &http.Response{StatusCode: test.status, Status: fmt.Sprint(test.status), Body: body, Header: http.Header{}}
				client := graphql.NewClient("http://fixture.invalid/graphql", &http.Client{
					Transport: budgetTransport(func(r *http.Request) (*http.Response, error) {
						if r.Method != method {
							t.Errorf("request method = %s, want %s", r.Method, method)
						}
						if r.Body != nil {
							_ = r.Body.Close()
						}
						return resp, nil
					}),
				}, test.options...)
				var data struct{ Name graphql.String }
				var err error
				if method == http.MethodGet {
					err = client.Query(context.Background(), &data, nil)
				} else {
					err = client.Mutate(context.Background(), &data, nil)
				}
				if (err != nil) != test.wantErr {
					t.Fatalf("response success = %t, want %t", err == nil, !test.wantErr)
				}
				if test.wantRead >= 0 && body.read != test.wantRead {
					t.Errorf("bytes read = %d, want %d", body.read, test.wantRead)
				}
				if test.wantRead < 0 && body.read > limit {
					t.Errorf("complete prefix read %d bytes, above %d", body.read, limit)
				}
				if test.status != http.StatusOK && strings.Count(err.Error(), "A") != test.wantRead {
					t.Errorf("error text does not contain exactly the bytes read")
				}
				if body.closed != 1 || resp.Body != body {
					t.Errorf("original body not preserved and closed exactly once (closes=%d)", body.closed)
				}
				if !test.wantErr && data.Name == "" {
					t.Error("successful response did not decode GraphQL data")
				}
			})
		}
	}
}
