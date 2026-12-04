# Golang GraphQL Client

![GitHub release](https://img.shields.io/github/release/Laisky/graphql.svg)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Commitizen friendly](https://img.shields.io/badge/commitizen-friendly-brightgreen.svg)](http://commitizen.github.io/cz-cli/)
[![Go Report Card](https://goreportcard.com/badge/github.com/Laisky/graphql)](https://goreportcard.com/report/github.com/Laisky/graphql)
[![GoDoc](https://godoc.org/github.com/Laisky/graphql?status.svg)](https://godoc.org/github.com/Laisky/graphql)
[![Build Status](https://travis-ci.org/Laisky/graphql.svg?branch=master)](https://travis-ci.org/Laisky/graphql)
[![codecov](https://codecov.io/gh/Laisky/graphql/branch/master/graph/badge.svg)](https://codecov.io/gh/Laisky/graphql)

Fully compatible with <https://github.com/shurcooL/graphql>

You can simply replace `github.com/shurcooL/graphql` --> `github.com/Laisky/graphql` to access new features.

> - [GraphQL 学习笔记](https://blog.laisky.com/p/graphql/)

## New Features

### Cache friendly

Queries use HTTP GET by default so they can be cached; mutations always use
HTTP POST. To query an endpoint that requires POST, opt in when creating the
client:

```go
cli := graphql.NewClient(endpoint, httpClient, graphql.WithQueryPOST())
```

With this option, queries send their operation and variables in the JSON body
instead of URL parameters. Any existing endpoint parameters remain unchanged.
The client does not try a different HTTP method when a request fails.

### Set Headers & Cookies

```go
cli := NewClient(
    "url",
    httpClient,
    graphql.WithCookie("cookieName", "cookieVal"),
    graphql.WithHeader("headerName", "headerVal"),
)
```

### Opt-in response reading budget

`graphql.WithMaxResponseBytes(n)` limits the bytes read by the GraphQL decoder
or HTTP error reader from the final response, after transport decompression.
Omit the option or pass a non-positive value for the original unlimited
behavior. A complete JSON value within the budget still succeeds when extra
data follows it. The budget does not apply to redirects, reads by caller redirect
callbacks, or buffering inside a custom HTTP transport.

## Usage

```go
package test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Laisky/graphql"
)

type gcpLockQuery struct {
	Lock struct {
		Name      graphql.String `graphql:"name"`
		ExpiresAt graphql.String `graphql:"expires_at"`
	} `graphql:"Lock(name: $name)"`
}

func TestQueryWithHTTPGet(t *testing.T) {
	ctx := context.Background()
	httpClient := http.DefaultClient
	query := new(gcpLockQuery)
	vars := map[string]interface{}{
		"name": graphql.String("laisky.123"),
	}
	gracli := graphql.NewClient(
		"https://blog.laisky.com/graphql/query/",
		httpClient,
	)
	if err := gracli.Query(ctx, query, vars); err != nil {
		t.Fatalf("%+v", err)
	}

}
```
