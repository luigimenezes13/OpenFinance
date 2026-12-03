//go:build devauth

package api

// scripts are independent of each other, so each one has its own users.
var scripts = []struct {
	name  string
	steps []step
}{
	{"routes", routeSteps},
	{"user", userSteps},
}

var routeSteps = []step{
	{name: "health", request: "GET /healthz"},
	{name: "unknown route", request: "GET /v1/unknown", changed: true},
	{name: "method that the route lacks", as: "ana.routes", request: "DELETE /v1/me", changed: true},
	{name: "HEAD of a read route", as: "ana.routes", request: "HEAD /v1/me", changed: true},
	{name: "HEAD without credential", request: "HEAD /v1/me", changed: true},
	{name: "slash at the end", as: "ana.routes", request: "GET /v1/me/", changed: true},
}

var userSteps = []step{
	{name: "no credential", request: "GET /v1/me"},
	{name: "scheme only", header: "Bearer", request: "GET /v1/me"},
	{name: "another scheme", header: "Basic ana@example.com", request: "GET /v1/me"},
	{name: "token is not an e-mail", header: "Bearer ana", request: "GET /v1/me"},
	{name: "invalid e-mail", header: "Bearer ana@example", request: "GET /v1/me"},
	{name: "first access", as: "ana.user", request: "GET /v1/me"},
	{name: "second access", as: "ana.user", request: "GET /v1/me"},
	{name: "scheme in lower case and spaces", header: "bearer   ana.user@example.com ", request: "GET /v1/me"},
	{name: "another user", as: "bia.user", request: "GET /v1/me"},
	{name: "e-mail in capitals is another subject", as: "Ana.User", request: "GET /v1/me"},
	{name: "avatar that is not a web address", header: "Bearer ana%zz@example.com", request: "GET /v1/me"},
}
