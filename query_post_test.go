package graphql_test

import (
	"context"
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Laisky/graphql"
)

const slugQuery = "query($slug:String!){page(slug:$slug){title}}"

type slugFixture struct {
	Page struct {
		Title graphql.String
	} `graphql:"page(slug:$slug)"`
}

type queryWireRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables"`
}

// TestQueryPOSTOnPOSTOnlyEndpoint reproduces the 404 in issue 3 with the
// public client, and asserts a single JSON POST when explicitly configured.
func TestQueryPOSTOnPOSTOnlyEndpoint(t *testing.T) {
	methods := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods <- r.Method
		if r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		if got := r.URL.RawQuery; got != "tenant=demo" {
			t.Errorf("URL query = %q, want only existing tenant parameter", got)
		}
		cookie, err := r.Cookie("fixture")
		if r.Header.Get("X-GraphQL-Test") != "present" || err != nil || cookie.Value != "cookie" {
			t.Error("caller headers or cookies were lost")
		}
		var payload queryWireRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode POST body: %v", err)
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		if payload.Query != slugQuery || !reflect.DeepEqual(payload.Variables, map[string]interface{}{"slug": "a b/世界"}) {
			t.Errorf("POST payload = %#v", payload)
		}
		mustWrite(w, `{"data":{"page":{"title":"found"}}}`)
	}))
	defer server.Close()

	endpoint := server.URL + "/graphql?tenant=demo"
	variables := map[string]interface{}{"slug": graphql.String("a b/世界")}
	var result slugFixture
	err := graphql.NewClient(endpoint, server.Client()).Query(context.Background(), &result, variables)
	if err == nil || !strings.Contains(err.Error(), "404 Not Found") {
		t.Fatalf("default query against POST-only endpoint: got %v, want HTTP 404", err)
	}
	if len(methods) != 1 || <-methods != http.MethodGet {
		t.Fatal("default Query must send a single GET without automatic fallback")
	}

	client := graphql.NewClient(endpoint, server.Client(), graphql.WithQueryPOST(),
		graphql.WithHeader("X-GraphQL-Test", "present"), graphql.WithCookie("fixture", "cookie"))
	if err := client.Query(context.Background(), &result, variables); err != nil {
		t.Fatalf("configured query should work on POST-only endpoint: %v", err)
	}
	if len(methods) != 1 || <-methods != http.MethodPost || result.Page.Title != "found" {
		t.Fatalf("configured Query should send one POST and decode the response: %#v", result)
	}
}

func TestQueryVerbPreservesExistingWireContract(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != method {
					t.Errorf("method = %s, want %s", r.Method, method)
				}
				cookie, err := r.Cookie("fixture")
				if r.Header.Get("X-GraphQL-Test") != "present" || err != nil || cookie.Value != "cookie" {
					t.Error("caller headers or cookies were lost")
				}
				raw, err := ioutil.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read body: %v", err)
				}
				switch method {
				case http.MethodGet:
					if len(raw) != 0 || r.URL.Query().Get("query") != slugQuery ||
						r.URL.Query().Get("variables") != "{\"slug\":\"value\"}\n" {
						t.Errorf("default GET wire changed: url=%s body=%s", r.URL, raw)
					}
					mustWrite(w, `{"data":{"page":{"title":"found"}}}`)
				case http.MethodPost:
					var body queryWireRequest
					if err := json.Unmarshal(raw, &body); err != nil || !strings.HasPrefix(body.Query, "mutation") || r.URL.RawQuery != "" {
						t.Errorf("mutation wire changed: url=%s body=%s err=%v", r.URL, raw, err)
					}
					mustWrite(w, `{"data":{"saved":true}}`)
				}
			}))
			defer server.Close()

			opts := []graphql.ClientOptFunc{graphql.WithHeader("X-GraphQL-Test", "present"), graphql.WithCookie("fixture", "cookie")}
			var vars = map[string]interface{}{"slug": graphql.String("value")}
			if method == http.MethodGet {
				if err := graphql.NewClient(server.URL, server.Client(), opts...).Query(context.Background(), new(slugFixture), vars); err != nil {
					t.Fatal(err)
				}
				return
			}
			var out struct {
				Saved graphql.Boolean `graphql:"saved(slug:$slug)"`
			}
			opts = append(opts, graphql.WithQueryPOST())
			if err := graphql.NewClient(server.URL, server.Client(), opts...).Mutate(context.Background(), &out, vars); err != nil || !out.Saved {
				t.Fatalf("Mutate = %v, %v", out.Saved, err)
			}
		})
	}
}

// TestQueryPOSTRetainsContextAndResponseBudget protects both options at the
// public API and ensures a failed POST is not retried as a GET.
func TestQueryPOSTRetainsContextAndResponseBudget(t *testing.T) {
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "fixture")
	body := &budgetBody{Reader: strings.NewReader(`{"data":{"page":{"title":"` + strings.Repeat("x", 100) + `"}}}`)}
	calls := 0
	client := graphql.NewClient("http://fixture.invalid", &http.Client{Transport: budgetTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodPost || r.Context().Value(contextKey{}) != "fixture" {
			t.Errorf("original method or context lost: %s, %v", r.Method, r.Context().Value(contextKey{}))
		}
		_ = r.Body.Close()
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body}, nil
	})}, graphql.WithQueryPOST(), graphql.WithMaxResponseBytes(40))
	err := client.Query(ctx, new(slugFixture), map[string]interface{}{"slug": graphql.String("fixture")})
	if err == nil || body.read != 40 || body.closed != 1 || calls != 1 {
		t.Fatalf("POST should respect the response budget without fallback: err=%v, calls=%d, bytes=%d, closes=%d", err, calls, body.read, body.closed)
	}
}
