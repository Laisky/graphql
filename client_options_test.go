package graphql_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shurcooL/graphql"
)

// Retain the exact exported function type and Client comparability.
var _ func(string, *http.Client) *graphql.Client = graphql.NewClient
var _ = map[graphql.Client]struct{}{}

func TestClientRequestOptions(t *testing.T) {
	tests := []struct {
		name                   string
		construct              func(string, *http.Client) *graphql.Client
		wantHeader, wantCookie string
	}{
		{name: "legacy", construct: graphql.NewClient},
		{name: "options", construct: func(url string, client *http.Client) *graphql.Client {
			return graphql.NewClientWithOptions(url, client,
				graphql.WithHeader("x-test", "replaced"),
				graphql.WithHeader("X-Test", "custom"),
				graphql.WithCookie("test", "replaced"),
				graphql.WithCookie("test", "custom"))
		}, wantHeader: "custom", wantCookie: "custom"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			type request struct {
				method, contentType, header, cookie string
				cookieCount                         int
			}
			requests := make(chan request, 2)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got := request{method: r.Method, contentType: r.Header.Get("Content-Type"), header: r.Header.Get("X-Test")}
				for _, cookie := range r.Cookies() {
					if cookie.Name == "test" {
						got.cookie = cookie.Value
						got.cookieCount++
					}
				}
				requests <- got
				fmt.Fprint(w, "{\"data\":{\"value\":\"ok\"}}")
			}))
			defer server.Close()
			client := tc.construct(server.URL, server.Client())
			for _, do := range []func(context.Context, any, map[string]any) error{client.Query, client.Mutate} {
				var result struct{ Value graphql.String }
				if err := do(context.Background(), &result, nil); err != nil {
					t.Fatal(err)
				}
				if result.Value != "ok" {
					t.Errorf("response = %q, want ok", result.Value)
				}
				got := <-requests
				want := request{method: "POST", contentType: "application/json", header: tc.wantHeader, cookie: tc.wantCookie}
				if tc.wantCookie != "" {
					want.cookieCount = 1
				}
				if got != want {
					t.Errorf("request = %+v, want %+v", got, want)
				}
			}
		})
	}
}
