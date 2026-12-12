package api

import (
	"errors"
	"net/http"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/benchmark"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/connection"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/fee"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/holding"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/institution"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/performance"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/profile"
	"github.com/luigimenezes13/OpenFinance/src/internal/portfolio/domain/shared"
	"github.com/luigimenezes13/OpenFinance/src/internal/user"
)

// badRequest is the message of a 400, for a request that cannot be read.
type badRequest string

func (e badRequest) Error() string { return string(e) }

// errorCodes gives the answer of each expected error. Any other is a 500.
var errorCodes = []struct {
	err    error
	status int
	code   string
}{
	{user.ErrInvalidToken, http.StatusUnauthorized, "invalid_token"},
	{user.ErrTokenExpired, http.StatusUnauthorized, "token_expired"},
	{user.ErrEmailNotVerified, http.StatusForbidden, "email_not_verified"},
	{user.ErrEmail, http.StatusUnprocessableEntity, "invalid_email"},
	{user.ErrExternalIdentity, http.StatusUnprocessableEntity, "invalid_external_identity"},

	{ledger.ErrForbidden, http.StatusForbidden, "forbidden"},
	{ledger.ErrCurrency, http.StatusUnprocessableEntity, "invalid_currency"},

	{ledger.ErrAccountID, http.StatusUnprocessableEntity, "invalid_account_id"},
	{ledger.ErrAccountName, http.StatusUnprocessableEntity, "invalid_account_name"},
	{ledger.ErrAccountKind, http.StatusUnprocessableEntity, "invalid_account_kind"},
	{ledger.ErrAccountNotFound, http.StatusNotFound, "account_not_found"},

	{ledger.ErrCategoryID, http.StatusUnprocessableEntity, "invalid_category_id"},
	{ledger.ErrCategoryName, http.StatusUnprocessableEntity, "invalid_category_name"},
	{ledger.ErrCategoryParent, http.StatusUnprocessableEntity, "invalid_category_parent"},
	{ledger.ErrCategoryNotFound, http.StatusNotFound, "category_not_found"},
	{ledger.ErrRuleID, http.StatusUnprocessableEntity, "invalid_category_rule_id"},
	{ledger.ErrRuleKeyword, http.StatusUnprocessableEntity, "invalid_category_keyword"},
	{ledger.ErrRuleNotFound, http.StatusNotFound, "category_rule_not_found"},
	{ledger.ErrDuplicateRule, http.StatusConflict, "duplicate_category_rule"},

	{ledger.ErrTransactionID, http.StatusUnprocessableEntity, "invalid_transaction_id"},
	{ledger.ErrTransactionNotFound, http.StatusNotFound, "transaction_not_found"},
	{ledger.ErrZeroAmount, http.StatusUnprocessableEntity, "zero_amount"},
	{ledger.ErrOccurredAt, http.StatusUnprocessableEntity, "invalid_occurred_at"},
	{ledger.ErrDescription, http.StatusUnprocessableEntity, "invalid_description"},
	{ledger.ErrAssignedBy, http.StatusUnprocessableEntity, "invalid_category_assignment"},
	{ledger.ErrPeriod, http.StatusUnprocessableEntity, "invalid_period"},
	{ledger.ErrPage, http.StatusUnprocessableEntity, "invalid_page"},

	{ledger.ErrNotConnected, http.StatusUnprocessableEntity, "account_not_connected"},
	{ledger.ErrProviderMismatch, http.StatusUnprocessableEntity, "provider_mismatch"},
	{ledger.ErrProviderUnavailable, http.StatusBadGateway, "provider_unavailable"},
	{ledger.ErrConsentExpired, http.StatusConflict, "consent_expired"},
	{ledger.ErrAccountCurrency, http.StatusUnprocessableEntity, "currency_mismatch"},
	{ledger.ErrExternalRef, http.StatusUnprocessableEntity, "invalid_external_ref"},

	{shared.ErrForbidden, http.StatusForbidden, "forbidden"},
	{connection.ErrItemReference, http.StatusUnprocessableEntity, "invalid_item_id"},
	{connection.ErrNotFound, http.StatusNotFound, "connection_not_found"},
	{connection.ErrAlreadyConnected, http.StatusConflict, "connection_already_exists"},
	{connection.ErrProviderMismatch, http.StatusUnprocessableEntity, "provider_mismatch"},
	{holding.ErrConflict, http.StatusConflict, "synchronization_conflict"},
	{institution.ErrItemNotFound, http.StatusUnprocessableEntity, "item_not_found"},
	{institution.ErrConsentExpired, http.StatusConflict, "consent_expired"},
	{institution.ErrProviderUnavailable, http.StatusBadGateway, "provider_unavailable"},
	{shared.ErrDateRange, http.StatusUnprocessableEntity, "invalid_period"},
	{performance.ErrNotTracked, http.StatusNotFound, "portfolio_not_tracked"},
	{benchmark.ErrUnavailable, http.StatusBadGateway, "benchmark_unavailable"},
	{fee.ErrAlreadyAssessed, http.StatusConflict, "fee_already_assessed"},
	{fee.ErrSemesterOpen, http.StatusUnprocessableEntity, "semester_not_closed"},
	{fee.ErrBenchmarkNotPublished, http.StatusUnprocessableEntity, "benchmark_not_published"},
	{fee.ErrSemesterNotTracked, http.StatusUnprocessableEntity, "semester_not_tracked"},
	{errFeatureDisabled, http.StatusNotFound, "feature_disabled"},
	{profile.ErrAnswer, http.StatusUnprocessableEntity, "invalid_investor_profile_answer"},
	{profile.ErrNotAssessed, http.StatusNotFound, "investor_profile_not_found"},
	{profile.ErrExpired, http.StatusUnprocessableEntity, "investor_profile_expired"},

	{suggestion.ErrNotFound, http.StatusNotFound, "suggestion_not_found"},
	{suggestion.ErrNotRecipient, http.StatusNotFound, "suggestion_not_found"},
	{suggestion.ErrAlreadyAnswered, http.StatusConflict, "suggestion_already_answered"},
	{suggestion.ErrExpired, http.StatusConflict, "suggestion_expired"},
	{suggestion.ErrStatus, http.StatusUnprocessableEntity, "invalid_suggestion_status"},
}

// fail answers the request with err. An unexpected error goes to the log, and
// the client never sees its text.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if bad, ok := errors.AsType[badRequest](err); ok {
		writeError(w, http.StatusBadRequest, "bad_request", string(bad))
		return
	}
	for _, e := range errorCodes {
		if errors.Is(err, e.err) {
			writeError(w, e.status, e.code, err.Error())
			return
		}
	}
	s.log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "erro interno")
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	type detail struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	writeJSON(w, status, struct {
		Error detail `json:"error"`
	}{detail{code, message}})
}
