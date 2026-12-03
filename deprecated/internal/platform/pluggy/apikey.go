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

// current returns the cached key, or fetches and caches a new one when there
// is none or it expired. A failed fetch leaves the cache untouched.
func (s *apiKeySource) current(ctx context.Context) (string, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.key != "" && time.Now().Before(s.expiresAt) {
		return s.key, nil
	}
	key, err := s.fetch(ctx)
	if err != nil {
		return "", err
	}
	s.key = key
	s.expiresAt = time.Now().Add(apiKeyLifetime)
	return key, nil
}

// invalidate forgets the key Pluggy refused, unless another request already
// replaced it: a late refusal of the old key says nothing about the new one.
func (s *apiKeySource) invalidate(refused string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.key == refused {
		s.key = ""
	}
}
