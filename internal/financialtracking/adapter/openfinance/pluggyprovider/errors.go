package pluggyprovider

import (
	"errors"
	"fmt"

	"github.com/luigimenezes13/financial-manager/internal/financialtracking/domain/openfinance"
	"github.com/luigimenezes13/financial-manager/internal/platform/pluggy"
)

// errUntranslatable marks Pluggy data that cannot cross the port as it is: a
// decimal with more than two places, an unknown type or status, a balance
// without updatedAt. It aborts the import of that account instead of letting
// corrupted data in rounded.
var errUntranslatable = errors.New("pluggyprovider: untranslatable provider data")

var portErrors = []struct {
	transport error
	port      error
}{
	{transport: pluggy.ErrUnauthorized, port: openfinance.ErrProviderUnavailable},
	{transport: pluggy.ErrConsentRejected, port: openfinance.ErrConsentExpired},
	{transport: pluggy.ErrForbidden, port: openfinance.ErrProviderUnavailable},
	{transport: pluggy.ErrNotFound, port: openfinance.ErrProviderUnavailable},
	{transport: pluggy.ErrRateLimited, port: openfinance.ErrProviderUnavailable},
	{transport: pluggy.ErrUnavailable, port: openfinance.ErrProviderUnavailable},
}

// translateError keeps the transport detail in the message but lets only the
// port sentinel match errors.Is, so no Pluggy error leaks past the port.
func translateError(err error) error {
	for _, translation := range portErrors {
		if errors.Is(err, translation.transport) {
			return fmt.Errorf("%w: %v", translation.port, err)
		}
	}
	return err
}
