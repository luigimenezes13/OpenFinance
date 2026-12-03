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
	{"categories", categorySteps},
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

var categorySteps = []step{
	{name: "list without categories", as: "ana.categories", request: "GET /v1/categories"},

	{name: "create", as: "ana.categories", request: "POST /v1/categories", body: `{"name":" Casa "}`, save: map[string]string{"home": "id"}},
	{name: "create with null parent", as: "ana.categories", request: "POST /v1/categories", body: `{"name":"Alimentação","parent_id":null}`, save: map[string]string{"food": "id"}},
	{name: "create inside another", as: "ana.categories", request: "POST /v1/categories", body: `{"name":"Aluguel","parent_id":"{home}"}`, save: map[string]string{"rent": "id"}},
	{name: "create with an unknown parent", as: "ana.categories", request: "POST /v1/categories", body: `{"name":"Viagem","parent_id":"` + unknownID + `"}`},
	{name: "create for another user inside a category of the first", as: "bia.categories", request: "POST /v1/categories", body: `{"name":"Bia","parent_id":"{home}"}`, save: map[string]string{"other": "id"}},
	{name: "create without body", as: "ana.categories", request: "POST /v1/categories", changed: true},
	{name: "create without name", as: "ana.categories", request: "POST /v1/categories", body: `{"parent_id":"1"}`, changed: true},
	{name: "create with a blank name", as: "ana.categories", request: "POST /v1/categories", body: `{"name":" "}`},
	{name: "create with a bad parent", as: "ana.categories", request: "POST /v1/categories", body: `{"name":"x","parent_id":"1"}`},
	{name: "create with an empty parent", as: "ana.categories", request: "POST /v1/categories", body: `{"name":"x","parent_id":""}`},
	{name: "create with a zero parent", as: "ana.categories", request: "POST /v1/categories", body: `{"name":" ","parent_id":"` + zeroID + `"}`},

	{name: "rename", as: "ana.categories", request: "PATCH /v1/categories/{food}", body: `{"name":" Comida "}`},
	{name: "rename a category with a parent", as: "ana.categories", request: "PATCH /v1/categories/{rent}", body: `{"name":"Aluguel e condomínio"}`},
	{name: "rename without name", as: "ana.categories", request: "PATCH /v1/categories/{food}", body: `{"name":""}`, changed: true},
	{name: "rename to a blank name", as: "ana.categories", request: "PATCH /v1/categories/{food}", body: `{"name":" "}`},
	{name: "rename a category of another user", as: "bia.categories", request: "PATCH /v1/categories/{food}", body: `{"name":" "}`},
	{name: "rename an unknown category", as: "ana.categories", request: "PATCH /v1/categories/" + unknownID, body: `{"name":" "}`},
	{name: "rename the zero id", as: "ana.categories", request: "PATCH /v1/categories/" + zeroID, body: `{"name":" "}`},
	{name: "rename with a bad id", as: "ana.categories", request: "PATCH /v1/categories/1", body: `{`},

	{name: "move", as: "ana.categories", request: "PUT /v1/categories/{food}/parent", body: `{"parent_id":"{home}"}`},
	{name: "move into itself", as: "ana.categories", request: "PUT /v1/categories/{food}/parent", body: `{"parent_id":"{food}"}`},
	{name: "move into a child", as: "ana.categories", request: "PUT /v1/categories/{home}/parent", body: `{"parent_id":"{rent}"}`},
	{name: "move to an unknown parent", as: "ana.categories", request: "PUT /v1/categories/{rent}/parent", body: `{"parent_id":"` + unknownID + `"}`},
	{name: "move to a zero parent", as: "ana.categories", request: "PUT /v1/categories/{rent}/parent", body: `{"parent_id":"` + zeroID + `"}`},
	{name: "move to a bad parent", as: "ana.categories", request: "PUT /v1/categories/{rent}/parent", body: `{"parent_id":"1"}`},
	{name: "move without body", as: "ana.categories", request: "PUT /v1/categories/{rent}/parent", changed: true},
	{name: "move a category of another user", as: "bia.categories", request: "PUT /v1/categories/{rent}/parent", body: `{"parent_id":"{rent}"}`},
	{name: "move a category of another user to a zero parent", as: "bia.categories", request: "PUT /v1/categories/{rent}/parent", body: `{"parent_id":"` + zeroID + `"}`},
	{name: "move an unknown category", as: "ana.categories", request: "PUT /v1/categories/" + unknownID + "/parent", body: `{}`},
	{name: "move the zero id", as: "ana.categories", request: "PUT /v1/categories/" + zeroID + "/parent", body: `{"parent_id":"` + zeroID + `"}`},
	{name: "move with a bad id", as: "ana.categories", request: "PUT /v1/categories/1/parent", body: `{}`},
	{name: "list after the moves", as: "ana.categories", request: "GET /v1/categories"},
	{name: "move to the root", as: "ana.categories", request: "PUT /v1/categories/{food}/parent", body: `{"parent_id":null}`},
	{name: "move to the root without the field", as: "ana.categories", request: "PUT /v1/categories/{home}/parent", body: `{}`},
	{name: "list after moving to the root", as: "ana.categories", request: "GET /v1/categories", changed: true},
	{name: "move back", as: "ana.categories", request: "PUT /v1/categories/{food}/parent", body: `{"parent_id":"{home}"}`},
	{name: "move back the other", as: "ana.categories", request: "PUT /v1/categories/{home}/parent", body: `{"parent_id":"{rent}"}`},

	{name: "add rule", as: "ana.categories", request: "POST /v1/categories/{food}/rules", body: `{"keyword":" Uber Eats "}`, save: map[string]string{"uber": "rules.0.id"}},
	{name: "add rule that sorts first", as: "ana.categories", request: "POST /v1/categories/{food}/rules", body: `{"keyword":"IFOOD"}`, save: map[string]string{"ifood": "rules.1.id"}},
	{name: "add rule in another case", as: "ana.categories", request: "POST /v1/categories/{food}/rules", body: `{"keyword":"ifood"}`},
	{name: "add the same rule", as: "ana.categories", request: "POST /v1/categories/{food}/rules", body: `{"keyword":"IFOOD "}`},
	{name: "add the same rule to another category", as: "ana.categories", request: "POST /v1/categories/{home}/rules", body: `{"keyword":"IFOOD"}`},
	{name: "add rule without keyword", as: "ana.categories", request: "POST /v1/categories/{food}/rules", body: `{}`, changed: true},
	{name: "add rule without body", as: "ana.categories", request: "POST /v1/categories/{food}/rules", changed: true},
	{name: "add a blank rule", as: "ana.categories", request: "POST /v1/categories/{food}/rules", body: `{"keyword":" "}`},
	{name: "add rule to a category of another user", as: "bia.categories", request: "POST /v1/categories/{food}/rules", body: `{"keyword":" "}`},
	{name: "add rule to an unknown category", as: "ana.categories", request: "POST /v1/categories/" + unknownID + "/rules", body: `{"keyword":" "}`},
	{name: "add rule to the zero id", as: "ana.categories", request: "POST /v1/categories/" + zeroID + "/rules", body: `{"keyword":" "}`},
	{name: "add rule with a bad id", as: "ana.categories", request: "POST /v1/categories/1/rules", body: `{}`},
	{name: "list with rules", as: "ana.categories", request: "GET /v1/categories"},

	{name: "remove rule", as: "ana.categories", request: "DELETE /v1/categories/{food}/rules/{uber}"},
	{name: "remove the same rule", as: "ana.categories", request: "DELETE /v1/categories/{food}/rules/{uber}"},
	{name: "remove a rule of another category", as: "ana.categories", request: "DELETE /v1/categories/{home}/rules/{ifood}"},
	{name: "remove the zero rule", as: "ana.categories", request: "DELETE /v1/categories/{food}/rules/" + zeroID},
	{name: "remove a rule of another user", as: "bia.categories", request: "DELETE /v1/categories/{food}/rules/" + zeroID},
	{name: "remove a rule of an unknown category", as: "ana.categories", request: "DELETE /v1/categories/" + unknownID + "/rules/{ifood}"},
	{name: "remove a rule of the zero id", as: "ana.categories", request: "DELETE /v1/categories/" + zeroID + "/rules/{ifood}"},
	{name: "remove with a bad category id", as: "ana.categories", request: "DELETE /v1/categories/1/rules/2"},
	{name: "remove with a bad rule id", as: "ana.categories", request: "DELETE /v1/categories/{food}/rules/2"},

	{name: "rename keeps the rules", as: "ana.categories", request: "PATCH /v1/categories/{food}", body: `{"name":"Restaurantes"}`},
	{name: "move keeps the rules", as: "ana.categories", request: "PUT /v1/categories/{food}/parent", body: `{"parent_id":"{home}"}`},
	{name: "list", as: "ana.categories", request: "GET /v1/categories"},
	{name: "list of another user", as: "bia.categories", request: "GET /v1/categories"},
}
