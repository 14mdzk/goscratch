package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validConfigJSON = `{
	"app": {
		"name": "goscratch",
		"env": "development"
	},
	"server": {
		"host": "0.0.0.0",
		"port": 3000,
		"read_timeout": 10,
		"write_timeout": 10,
		"idle_timeout": 30
	},
	"database": {
		"host": "localhost",
		"port": 5432,
		"user": "postgres",
		"password": "secret",
		"name": "goscratch",
		"ssl_mode": "disable",
		"max_open_conns": 25,
		"max_idle_conns": 5,
		"conn_max_lifetime": 300
	},
	"jwt": {
		"secret": "my-jwt-secret",
		"access_token_ttl": 15,
		"refresh_token_ttl": 10080
	},
	"redis": {
		"enabled": true,
		"host": "localhost",
		"port": 6379,
		"password": "",
		"db": 0
	},
	"rabbitmq": {
		"enabled": false,
		"url": "amqp://guest:guest@localhost:5672/"
	},
	"storage": {
		"mode": "local",
		"local": {"base_path": "/tmp/uploads"},
		"s3": {
			"endpoint": "",
			"bucket": "",
			"region": "",
			"access_key": "",
			"secret_key": ""
		}
	},
	"sse": {"enabled": false},
	"audit": {"enabled": false},
	"authorization": {"enabled": false},
	"worker": {
		"in_process": true,
		"concurrency": 5,
		"queue_name": "tasks",
		"exchange": "goscratch"
	},
	"queue": {"backend": ""},
	"observability": {
		"metrics": {"enabled": false, "port": 9090},
		"tracing": {"enabled": false, "endpoint": ""}
	}
}`

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	err := os.WriteFile(path, []byte(content), 0644)
	require.NoError(t, err)
	return path
}

func TestLoad_ValidJSON(t *testing.T) {
	path := writeTempConfig(t, validConfigJSON)
	cfg, err := Load(path)
	require.NoError(t, err)

	assert.Equal(t, "goscratch", cfg.App.Name)
	assert.Equal(t, "development", cfg.App.Env)
	assert.Equal(t, "0.0.0.0", cfg.Server.Host)
	assert.Equal(t, 3000, cfg.Server.Port)
	assert.Equal(t, "localhost", cfg.Database.Host)
	assert.Equal(t, 5432, cfg.Database.Port)
	assert.Equal(t, "postgres", cfg.Database.User)
	assert.Equal(t, "secret", cfg.Database.Password)
	assert.Equal(t, "goscratch", cfg.Database.Name)
	assert.Equal(t, "disable", cfg.Database.SSLMode)
	assert.Equal(t, "my-jwt-secret", cfg.JWT.Secret)
	assert.Equal(t, 15, cfg.JWT.AccessTokenTTL)
	assert.Equal(t, 10080, cfg.JWT.RefreshTokenTTL)
	assert.True(t, cfg.Redis.Enabled)
	assert.Equal(t, 6379, cfg.Redis.Port)
	assert.False(t, cfg.RabbitMQ.Enabled)
	assert.Equal(t, 5, cfg.Worker.Concurrency)
	assert.True(t, cfg.Worker.InProcess)
	assert.Equal(t, "", cfg.Queue.Backend)
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := Load("/nonexistent/path/config.json")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read config file")
}

func TestLoad_InvalidJSON(t *testing.T) {
	path := writeTempConfig(t, `{invalid json}`)
	_, err := Load(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse config file")
}

func TestApplyEnvOverrides_String(t *testing.T) {
	path := writeTempConfig(t, validConfigJSON)
	t.Setenv("APP_NAME", "overridden-name")
	t.Setenv("LOG_FORMAT", "text")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, "overridden-name", cfg.App.Name)
	assert.Equal(t, "text", cfg.App.LogFormat)
}

func TestApplyEnvOverrides_Int(t *testing.T) {
	path := writeTempConfig(t, validConfigJSON)
	t.Setenv("SERVER_PORT", "8080")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 8080, cfg.Server.Port)
}

func TestApplyEnvOverrides_Bool(t *testing.T) {
	path := writeTempConfig(t, validConfigJSON)
	t.Setenv("REDIS_ENABLED", "false")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.False(t, cfg.Redis.Enabled)
}

func TestApplyEnvOverrides_BoolNumeric(t *testing.T) {
	path := writeTempConfig(t, validConfigJSON)
	// JSON has enabled: false for rabbitmq, override with "1"
	t.Setenv("RABBITMQ_ENABLED", "1")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.True(t, cfg.RabbitMQ.Enabled)
}

func TestApplyEnvOverrides_QueueBackend(t *testing.T) {
	path := writeTempConfig(t, validConfigJSON)
	t.Setenv("QUEUE_BACKEND", "rabbitmq")
	t.Setenv("WORKER_IN_PROCESS", "false")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, "rabbitmq", cfg.Queue.Backend)
	assert.False(t, cfg.Worker.InProcess)

	backend, err := cfg.ResolveQueueBackend()
	require.NoError(t, err)
	assert.Equal(t, QueueBackendRabbitMQ, backend)
}

func TestEnvVarsTakePrecedence(t *testing.T) {
	path := writeTempConfig(t, validConfigJSON)
	t.Setenv("DB_HOST", "remotehost")
	t.Setenv("DB_PORT", "9999")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, "remotehost", cfg.Database.Host)
	assert.Equal(t, 9999, cfg.Database.Port)
}

func TestIsDevelopment(t *testing.T) {
	cfg := &Config{App: AppConfig{Env: "development"}}
	assert.True(t, cfg.IsDevelopment())
	assert.False(t, cfg.IsProduction())
}

func TestIsProduction(t *testing.T) {
	cfg := &Config{App: AppConfig{Env: "production"}}
	assert.True(t, cfg.IsProduction())
	assert.False(t, cfg.IsDevelopment())
}

func TestDSN(t *testing.T) {
	db := DatabaseConfig{
		Host:     "localhost",
		Port:     5432,
		User:     "postgres",
		Password: "secret",
		Name:     "mydb",
		SSLMode:  "disable",
	}
	expected := "postgres://postgres:secret@localhost:5432/mydb?sslmode=disable"
	assert.Equal(t, expected, db.DSN())
}

func TestRedisAddr(t *testing.T) {
	r := RedisConfig{Host: "localhost", Port: 6379}
	assert.Equal(t, "localhost:6379", r.Addr())
}

func TestValidate_RejectsPlaceholderJWTSecret(t *testing.T) {
	cfg := &Config{JWT: JWTConfig{Secret: PlaceholderJWTSecret}}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "JWT_SECRET")
	assert.Contains(t, err.Error(), "placeholder")
}

func TestValidate_RejectsShortJWTSecret(t *testing.T) {
	cfg := &Config{JWT: JWTConfig{Secret: "too-short"}}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "JWT_SECRET")
}

func TestValidate_RejectsEmptyJWTSecret(t *testing.T) {
	cfg := &Config{JWT: JWTConfig{Secret: ""}}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "JWT_SECRET")
}

func TestValidate_AcceptsLongUniqueJWTSecret(t *testing.T) {
	// 32 bytes, not the placeholder, with non-empty issuer and audience.
	cfg := &Config{JWT: JWTConfig{
		Secret:   "a-32-byte-real-secret-xxxxxxxxxx",
		Issuer:   "goscratch",
		Audience: "goscratch-api",
	}}
	require.Len(t, cfg.JWT.Secret, MinJWTSecretLen)
	require.NoError(t, cfg.Validate())
}

func TestValidate_RejectsPlaceholderPreviousSecret(t *testing.T) {
	cfg := &Config{JWT: JWTConfig{
		Secret:         "a-32-byte-real-secret-xxxxxxxxxx",
		PreviousSecret: PlaceholderJWTSecret,
		Issuer:         "goscratch",
		Audience:       "goscratch-api",
	}}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "JWT_SECRET_PREVIOUS")
}

func TestValidate_RejectsShortPreviousSecret(t *testing.T) {
	cfg := &Config{JWT: JWTConfig{
		Secret:         "a-32-byte-real-secret-xxxxxxxxxx",
		PreviousSecret: "too-short",
		Issuer:         "goscratch",
		Audience:       "goscratch-api",
	}}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "JWT_SECRET_PREVIOUS")
}

func TestValidate_AcceptsValidPreviousSecret(t *testing.T) {
	cfg := &Config{JWT: JWTConfig{
		Secret:         "a-32-byte-real-secret-xxxxxxxxxx",
		PreviousSecret: "a-32-byte-old-secret-yyyyyyyyyyy",
		Issuer:         "goscratch",
		Audience:       "goscratch-api",
	}}
	require.NoError(t, cfg.Validate())
}

func TestValidate_RejectsEnabledNotificationWithoutWebhookURL(t *testing.T) {
	cfg := &Config{
		JWT: JWTConfig{
			Secret:   "a-32-byte-real-secret-xxxxxxxxxx",
			Issuer:   "goscratch",
			Audience: "goscratch-api",
		},
		Notification: NotificationConfig{Enabled: true},
	}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NOTIFICATION_WEBHOOK_URL")
}

func TestValidate_AcceptsEnabledNotificationWithWebhookURL(t *testing.T) {
	cfg := &Config{
		JWT: JWTConfig{
			Secret:   "a-32-byte-real-secret-xxxxxxxxxx",
			Issuer:   "goscratch",
			Audience: "goscratch-api",
		},
		Notification: NotificationConfig{Enabled: true, WebhookURL: "https://hooks.example.com/notify"},
	}
	require.NoError(t, cfg.Validate())
}

func TestValidate_RejectsEmptyIssuer(t *testing.T) {
	cfg := &Config{JWT: JWTConfig{
		Secret:   "a-32-byte-real-secret-xxxxxxxxxx",
		Issuer:   "",
		Audience: "goscratch-api",
	}}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "jwt.issuer")
}

func TestValidate_RejectsEmptyAudience(t *testing.T) {
	cfg := &Config{JWT: JWTConfig{
		Secret:   "a-32-byte-real-secret-xxxxxxxxxx",
		Issuer:   "goscratch",
		Audience: "",
	}}
	err := cfg.Validate()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "jwt.audience")
}

func TestJWTDurations(t *testing.T) {
	j := JWTConfig{
		AccessTokenTTL:  15,
		RefreshTokenTTL: 10080,
	}
	assert.Equal(t, "15m0s", j.AccessTokenDuration().String())
	assert.Equal(t, "168h0m0s", j.RefreshTokenDuration().String())
}

func TestLoad_TracingInsecureEnvOverride(t *testing.T) {
	path := writeTempConfig(t, validConfigJSON)

	t.Setenv("TRACING_INSECURE", "true")
	cfg, err := Load(path)
	require.NoError(t, err)
	assert.True(t, cfg.Observability.Tracing.Insecure)

	t.Setenv("TRACING_INSECURE", "false")
	cfg, err = Load(path)
	require.NoError(t, err)
	assert.False(t, cfg.Observability.Tracing.Insecure)
}

func TestValidate_SSEConfig(t *testing.T) {
	baseJWT := JWTConfig{
		Secret:   "a-32-byte-real-secret-xxxxxxxxxx",
		Issuer:   "goscratch",
		Audience: "goscratch-api",
	}

	t.Run("disabled_ignores_backend", func(t *testing.T) {
		cfg := &Config{
			JWT: baseJWT,
			SSE: SSEConfig{Enabled: false, Backend: "redis"},
		}
		require.NoError(t, cfg.Validate())
	})

	t.Run("enabled_memory_ok_without_redis", func(t *testing.T) {
		cfg := &Config{
			JWT: baseJWT,
			SSE: SSEConfig{Enabled: true, Backend: "memory"},
		}
		require.NoError(t, cfg.Validate())
	})

	t.Run("enabled_redis_requires_redis_enabled", func(t *testing.T) {
		cfg := &Config{
			JWT:   baseJWT,
			Redis: RedisConfig{Enabled: false},
			SSE:   SSEConfig{Enabled: true, Backend: "redis"},
		}
		err := cfg.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "REDIS_ENABLED=true")
	})

	t.Run("enabled_redis_with_redis_enabled_ok", func(t *testing.T) {
		cfg := &Config{
			JWT:   baseJWT,
			Redis: RedisConfig{Enabled: true},
			SSE:   SSEConfig{Enabled: true, Backend: "redis"},
		}
		require.NoError(t, cfg.Validate())
	})

	t.Run("unsupported_backend_rejected", func(t *testing.T) {
		cfg := &Config{
			JWT: baseJWT,
			SSE: SSEConfig{Enabled: true, Backend: "kafka"},
		}
		err := cfg.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unsupported sse.backend")
	})
}

func TestSSE_HeartbeatIntervalAndEnvOverrides(t *testing.T) {
	assert.Equal(t, 30, int(SSEConfig{}.HeartbeatInterval().Seconds()))
	assert.Equal(t, 30, int(SSEConfig{HeartbeatIntervalSec: -5}.HeartbeatInterval().Seconds()))
	assert.Equal(t, 15, int(SSEConfig{HeartbeatIntervalSec: 15}.HeartbeatInterval().Seconds()))

	path := writeTempConfig(t, validConfigJSON)
	t.Setenv("SSE_ENABLED", "true")
	t.Setenv("SSE_BACKEND", "redis")
	t.Setenv("SSE_REDIS_CHANNEL", "custom:sse:v1")
	t.Setenv("SSE_HEARTBEAT_INTERVAL_SEC", "45")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.True(t, cfg.SSE.Enabled)
	assert.Equal(t, "redis", cfg.SSE.Backend)
	assert.Equal(t, "custom:sse:v1", cfg.SSE.RedisChannel)
	assert.Equal(t, 45, cfg.SSE.HeartbeatIntervalSec)
}
