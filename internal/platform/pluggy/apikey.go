package pluggy

import (
	"context"
	"sync"
	"time"
)

// apiKeyLifetime renews the key ten minutes before Pluggy's two-hour expiry,
// so a request never leaves with a key about to die on the way.
const apiKeyLifetime = 110 * time.Minute

// apiKeySource caches the apiKey that POST /auth returns. Concurrent
// requests share one key, and the mutex makes sure only one of them renews
// it. The struct must never be copied: a copied mutex no longer guards the
// original fields, which is why the Client holds it through a pointer.
type apiKeySource struct {
	mutex     sync.Mutex
	key       string
	expiresAt time.Time
	fetch     func(ctx context.Context) (string, error)
}

func (s *apiKeySource) current(ctx context.Context) (string, error) {
	// TODO LUIGI: return the cached key while it is valid. When there is no
	// key yet, or time.Now() is past expiresAt, call s.fetch(ctx), store the
	// new key with expiresAt = now + apiKeyLifetime and return it. Hold
	// s.mutex for the whole method with defer s.mutex.Unlock(), so two
	// concurrent callers do not both hit POST /auth. A fetch error is
	// returned as is and leaves the cache untouched.
	// Guided by TestAPIKeyCache in apikey_test.go.
	return "", nil
}

func (s *apiKeySource) invalidate() {
	// TODO LUIGI: forget the cached key under the mutex, so the next
	// current() fetches a new one. Client.do calls it after a 401 and then
	// retries the request once.
}
