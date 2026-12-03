//go:build devauth

package api

// scripts are independent of each other, so each one has its own users.
var scripts = []struct {
	name  string
	steps []step
}{
	{"routes", routeSteps},
	{"user", userSteps},
	{"accounts", accountSteps},
}

const (
	zeroID    = "00000000-0000-0000-0000-000000000000"
	unknownID = "11111111-1111-4111-8111-111111111111"
)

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

var accountSteps = []step{
	{name: "list without accounts", as: "ana.accounts", request: "GET /v1/accounts"},

	{
		name: "create", as: "ana.accounts", request: "POST /v1/accounts",
		body: `{"name":"  Conta & <salário>  ","kind":"checking","currency":"BRL"}`,
		save: map[string]string{"checking": "id"},
	},
	{
		name: "create with an unknown field and more data after the object", as: "ana.accounts", request: "POST /v1/accounts",
		body: `{"name":"Cartão","kind":"credit_card","currency":"USD","balance":10} {"name":1}`,
		save: map[string]string{"card": "id"},
	},
	{
		name: "create for another user", as: "bia.accounts", request: "POST /v1/accounts",
		body: `{"name":"Reserva","kind":"savings","currency":"BRL"}`,
		save: map[string]string{"savings": "id"},
	},
	{name: "create without body", as: "ana.accounts", request: "POST /v1/accounts", changed: true},
	{name: "create with broken JSON", as: "ana.accounts", request: "POST /v1/accounts", body: `{"name":`, changed: true},
	{name: "create with null", as: "ana.accounts", request: "POST /v1/accounts", body: `null`, changed: true},
	{name: "create with a number as name", as: "ana.accounts", request: "POST /v1/accounts", body: `{"name":1,"kind":"checking","currency":"BRL"}`, changed: true},
	{name: "create without name", as: "ana.accounts", request: "POST /v1/accounts", body: `{"kind":"checking","currency":"BRL"}`, changed: true},
	{name: "create with an empty name", as: "ana.accounts", request: "POST /v1/accounts", body: `{"name":"","kind":"checking","currency":"BRL"}`, changed: true},
	{name: "create without kind", as: "ana.accounts", request: "POST /v1/accounts", body: `{"name":"Conta","currency":"BRL"}`, changed: true},
	{name: "create without currency", as: "ana.accounts", request: "POST /v1/accounts", body: `{"name":"Conta","kind":"checking"}`, changed: true},
	{name: "create with a blank name", as: "ana.accounts", request: "POST /v1/accounts", body: `{"name":"   ","kind":"checking","currency":"BRL"}`},
	{name: "create with an unknown kind", as: "ana.accounts", request: "POST /v1/accounts", body: `{"name":"   ","kind":"Checking","currency":"EUR"}`},
	{name: "create with an unknown currency", as: "ana.accounts", request: "POST /v1/accounts", body: `{"name":"   ","kind":"checking","currency":"brl"}`},
	{name: "create without credential", request: "POST /v1/accounts", body: `{`},

	{name: "list", as: "ana.accounts", request: "GET /v1/accounts"},
	{name: "list of another user", as: "bia.accounts", request: "GET /v1/accounts"},

	{name: "read", as: "ana.accounts", request: "GET /v1/accounts/{checking}"},
	{name: "read by urn", as: "ana.accounts", request: "GET /v1/accounts/urn:uuid:{checking}"},
	{name: "read from another user", as: "bia.accounts", request: "GET /v1/accounts/{checking}"},
	{name: "read an unknown account", as: "ana.accounts", request: "GET /v1/accounts/" + unknownID},
	{name: "read the zero id", as: "ana.accounts", request: "GET /v1/accounts/" + zeroID},
	{name: "read with a bad id", as: "ana.accounts", request: "GET /v1/accounts/1"},

	{name: "rename", as: "ana.accounts", request: "PATCH /v1/accounts/{checking}", body: `{"name":" Conta corrente "}`},
	{name: "rename to the same name", as: "ana.accounts", request: "PATCH /v1/accounts/{checking}", body: `{"name":"Conta corrente"}`},
	{name: "rename to a blank name", as: "ana.accounts", request: "PATCH /v1/accounts/{checking}", body: `{"name":" "}`},
	{name: "rename without name", as: "ana.accounts", request: "PATCH /v1/accounts/{checking}", body: `{}`, changed: true},
	{name: "rename with broken JSON", as: "ana.accounts", request: "PATCH /v1/accounts/{checking}", body: `[]`, changed: true},
	{name: "rename an account of another user", as: "bia.accounts", request: "PATCH /v1/accounts/{checking}", body: `{"name":" "}`},
	{name: "rename an unknown account", as: "ana.accounts", request: "PATCH /v1/accounts/" + unknownID, body: `{"name":" "}`},
	{name: "rename the zero id", as: "ana.accounts", request: "PATCH /v1/accounts/" + zeroID, body: `{"name":" "}`},
	{name: "rename with a bad id", as: "ana.accounts", request: "PATCH /v1/accounts/1", body: `{`},
	{name: "read after the rename", as: "ana.accounts", request: "GET /v1/accounts/{checking}"},

	{
		name: "connect to a provider",
		exec: `UPDATE accounts SET source_provider = 'mock', source_provider_account_id = 'accounts-card', balance_amount = -12345 WHERE id = '{card}'`,
	},
	{name: "read a connected account", as: "ana.accounts", request: "GET /v1/accounts/{card}"},
	{name: "rename a connected account", as: "ana.accounts", request: "PATCH /v1/accounts/{card}", body: `{"name":"Nubank"}`},
	{name: "list with a connected account", as: "ana.accounts", request: "GET /v1/accounts"},
}
