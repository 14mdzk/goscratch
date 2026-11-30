package observability

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInitTracer(t *testing.T) {
	t.Run("disabled_returns_noop_shutdown", func(t *testing.T) {
		shutdown, err := InitTracer(context.Background(), TracerConfig{
			ServiceName: "goscratch-test",
			Enabled:     false,
		})
		require.NoError(t, err)
		require.NotNil(t, shutdown)
		assert.NotNil(t, GetTracer())
		require.NoError(t, shutdown(context.Background()))
	})

	t.Run("enabled_insecure_plaintext_initializes", func(t *testing.T) {
		shutdown, err := InitTracer(context.Background(), TracerConfig{
			ServiceName:    "goscratch-test",
			ServiceVersion: "test",
			Environment:    "test",
			Endpoint:       "localhost:4318",
			Enabled:        true,
			Insecure:       true,
		})
		require.NoError(t, err)
		require.NotNil(t, shutdown)
		assert.NotNil(t, GetTracer())
		require.NoError(t, shutdown(context.Background()))
	})

	t.Run("enabled_tls_initializes", func(t *testing.T) {
		shutdown, err := InitTracer(context.Background(), TracerConfig{
			ServiceName:    "goscratch-test",
			ServiceVersion: "test",
			Environment:    "production",
			Endpoint:       "otel.example.com:4318",
			Enabled:        true,
			Insecure:       false,
		})
		require.NoError(t, err)
		require.NotNil(t, shutdown)
		assert.NotNil(t, GetTracer())
		require.NoError(t, shutdown(context.Background()))
	})
}
