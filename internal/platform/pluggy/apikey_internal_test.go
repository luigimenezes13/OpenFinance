package pluggy

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyExpiry(t *testing.T) {
	t.Parallel()

	t.Run("should keep the apiKey until its lifetime ends and then fetch a new one", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			fetches := 0
			source := &apiKeySource{fetch: func(context.Context) (string, error) {
				fetches++
				return fmt.Sprintf("key-%d", fetches), nil
			}}

			first, err := source.current(t.Context())
			require.NoError(t, err)
			time.Sleep(apiKeyLifetime - time.Second)
			stillCached, err := source.current(t.Context())
			require.NoError(t, err)
			time.Sleep(time.Second)
			renewed, err := source.current(t.Context())
			require.NoError(t, err)

			assert.Equal(t, "key-1", first)
			assert.Equal(t, "key-1", stillCached)
			assert.Equal(t, "key-2", renewed)
		})
	})

	t.Run("should return the fetch error and try again on the next call", func(t *testing.T) {
		t.Parallel()

		errFetch := errors.New("fetch failed")
		answers := []error{errFetch, nil}
		source := &apiKeySource{fetch: func(context.Context) (string, error) {
			err := answers[0]
			answers = answers[1:]
			return "key-1", err
		}}

		_, firstErr := source.current(t.Context())
		key, secondErr := source.current(t.Context())

		require.ErrorIs(t, firstErr, errFetch)
		require.NoError(t, secondErr)
		assert.Equal(t, "key-1", key)
	})
}
