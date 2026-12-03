package pluggy

import (
	"encoding/json"
	"time"
)

// Account is the wire shape of GET /accounts/{id}, limited to the fields the
// translators read. Money stays json.Number so no float64 touches it.
type Account struct {
	ID           string      `json:"id"`
	Type         string      `json:"type"`
	Balance      json.Number `json:"balance"`
	CurrencyCode string      `json:"currencyCode"`
	UpdatedAt    time.Time   `json:"updatedAt"`
}

// Transaction is the wire shape of an item of GET /v2/transactions, limited
// to the fields the translators read. A field the OAS declares nullable is a
// pointer, so absent and empty stay distinguishable.
type Transaction struct {
	ID                      string       `json:"id"`
	Description             string       `json:"description"`
	CurrencyCode            string       `json:"currencyCode"`
	Amount                  json.Number  `json:"amount"`
	AmountInAccountCurrency *json.Number `json:"amountInAccountCurrency"`
	Date                    time.Time    `json:"date"`
	Type                    string       `json:"type"`
	Status                  string       `json:"status"`
	ProviderID              *string      `json:"providerId"`
}

type transactionPage struct {
	Results []Transaction `json:"results"`
	Next    *string       `json:"next"`
}

type authRequest struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

type authResponse struct {
	APIKey string `json:"apiKey"`
}

type errorResponse struct {
	CodeDescription string `json:"codeDescription"`
}
