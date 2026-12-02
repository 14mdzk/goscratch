package config

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all application configuration
type Config struct {
	App           AppConfig           `json:"app"`
	Server        ServerConfig        `json:"server"`
	Database      DatabaseConfig      `json:"database"`
	JWT           JWTConfig           `json:"jwt"`
	CORS          CORSConfig          `json:"cors"`
	Redis         RedisConfig         `json:"redis"`
	RabbitMQ      RabbitMQConfig      `json:"rabbitmq"`
	Queue         QueueConfig         `json:"queue"`
	Storage       StorageConfig       `json:"storage"`
	SSE           SSEConfig           `json:"sse"`
	Audit         AuditConfig         `json:"audit"`
	Authorization AuthorizationConfig `json:"authorization"`
	Worker        WorkerConfig        `json:"worker"`
	Observability ObservabilityConfig `json:"observability"`
	Email         EmailConfig         `json:"email"`
	Notification  NotificationConfig  `json:"notification"`
	RateLimit     RateLimitConfig     `json:"rate_limit"`
	Health        HealthConfig        `json:"health"`
}

type AppConfig struct {
	Name      string `json:"name" env:"APP_NAME"`
	Env       string `json:"env" env:"APP_ENV"`
	LogFormat string `json:"log_format" env:"LOG_FORMAT"`
}

type ServerConfig struct {
	Host           string   `json:"host" env:"SERVER_HOST"`
	Port           int      `json:"port" env:"SERVER_PORT"`
	ReadTimeout    int      `json:"read_timeout" env:"SERVER_READ_TIMEOUT"`
	WriteTimeout   int      `json:"write_timeout" env:"SERVER_WRITE_TIMEOUT"`
	IdleTimeout    int      `json:"idle_timeout" env:"SERVER_IDLE_TIMEOUT"`
	TrustedProxies []string `json:"trusted_proxies" env:"SERVER_TRUSTED_PROXIES"`
	ProxyHeader    string   `json:"proxy_header" env:"SERVER_PROXY_HEADER"`
}

type DatabaseConfig struct {
	Host            string `json:"host" env:"DB_HOST"`
	Port            int    `json:"port" env:"DB_PORT"`
	User            string `json:"user" env:"DB_USER"`
	Password        string `json:"password" env:"DB_PASSWORD"`
	Name            string `json:"name" env:"DB_NAME"`
	SSLMode         string `json:"ssl_mode" env:"DB_SSL_MODE"`
	MaxOpenConns    int    `json:"max_open_conns" env:"DB_MAX_OPEN_CONNS"`
	MaxIdleConns    int    `json:"max_idle_conns" env:"DB_MAX_IDLE_CONNS"`
	ConnMaxLifetime int    `json:"conn_max_lifetime" env:"DB_CONN_MAX_LIFETIME"`
}

// DSN returns the PostgreSQL connection string
func (c DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		c.User, c.Password, c.Host, c.Port, c.Name, c.SSLMode,
	)
}

type JWTConfig struct {
	Secret          string `json:"secret" env:"JWT_SECRET"`
	PreviousSecret  string `json:"previous_secret" env:"JWT_SECRET_PREVIOUS"`
	AccessTokenTTL  int    `json:"access_token_ttl" env:"JWT_ACCESS_TOKEN_TTL"`
	RefreshTokenTTL int    `json:"refresh_token_ttl" env:"JWT_REFRESH_TOKEN_TTL"`
	Issuer          string `json:"issuer" env:"JWT_ISSUER"`
	Audience        string `json:"audience" env:"JWT_AUDIENCE"`
}

type CORSConfig struct {
	AllowOrigins     string `json:"allow_origins" env:"CORS_ALLOW_ORIGINS"`
	AllowMethods     string `json:"allow_methods" env:"CORS_ALLOW_METHODS"`
	AllowHeaders     string `json:"allow_headers" env:"CORS_ALLOW_HEADERS"`
	AllowCredentials bool   `json:"allow_credentials" env:"CORS_ALLOW_CREDENTIALS"`
}

// AccessTokenDuration returns the access token TTL as time.Duration (in minutes)
func (c JWTConfig) AccessTokenDuration() time.Duration {
	return time.Duration(c.AccessTokenTTL) * time.Minute
}

// RefreshTokenDuration returns the refresh token TTL as time.Duration (in minutes)
func (c JWTConfig) RefreshTokenDuration() time.Duration {
	return time.Duration(c.RefreshTokenTTL) * time.Minute
}

type RedisConfig struct {
	Enabled  bool   `json:"enabled" env:"REDIS_ENABLED"`
	Host     string `json:"host" env:"REDIS_HOST"`
	Port     int    `json:"port" env:"REDIS_PORT"`
	Password string `json:"password" env:"REDIS_PASSWORD"`
	DB       int    `json:"db" env:"REDIS_DB"`
}

// Addr returns the Redis address
func (c RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

type RabbitMQConfig struct {
	// Enabled is a deprecated alias: when queue.backend is unset, true
	// selects the rabbitmq backend and false selects goroutine. Prefer
	// setting queue.backend explicitly.
	Enabled       bool   `json:"enabled" env:"RABBITMQ_ENABLED"`
	URL           string `json:"url" env:"RABBITMQ_URL"`
	PrefetchCount int    `json:"prefetch_count" env:"RABBITMQ_PREFETCH_COUNT"`
}

type StorageConfig struct {
	Mode  string       `json:"mode" env:"STORAGE_MODE"` // "local", "s3", "both"
	Local LocalStorage `json:"local"`
	S3    S3Storage    `json:"s3"`
}

type LocalStorage struct {
	BasePath string `json:"base_path" env:"STORAGE_LOCAL_PATH"`
}

type S3Storage struct {
	Endpoint  string `json:"endpoint" env:"S3_ENDPOINT"`
	Bucket    string `json:"bucket" env:"S3_BUCKET"`
	Region    string `json:"region" env:"S3_REGION"`
	AccessKey string `json:"access_key" env:"S3_ACCESS_KEY"`
	SecretKey string `json:"secret_key" env:"S3_SECRET_KEY"`
}

type SSEConfig struct {
	Enabled              bool   `json:"enabled" env:"SSE_ENABLED"`
	Backend              string `json:"backend" env:"SSE_BACKEND"`
	RedisChannel         string `json:"redis_channel" env:"SSE_REDIS_CHANNEL"`
	HeartbeatIntervalSec int    `json:"heartbeat_interval_sec" env:"SSE_HEARTBEAT_INTERVAL_SEC"`
}

// Validate checks the SSE configuration for consistency when SSE is enabled.
func (c SSEConfig) Validate(redisEnabled bool) error {
	if !c.Enabled {
		return nil
	}
	switch c.Backend {
	case "", "memory":
		return nil
	case "redis":
		if !redisEnabled {
			return fmt.Errorf("sse.backend=\"redis\" requires redis.enabled=true: set REDIS_ENABLED=true or use SSE_BACKEND=memory")
		}
		return nil
	default:
		return fmt.Errorf("unsupported sse.backend %q: must be \"memory\" or \"redis\"", c.Backend)
	}
}

// HeartbeatInterval returns the SSE keep-alive ping interval, defaulting to 30s.
func (c SSEConfig) HeartbeatInterval() time.Duration {
	if c.HeartbeatIntervalSec <= 0 {
		return 30 * time.Second
	}
	return time.Duration(c.HeartbeatIntervalSec) * time.Second
}

type AuditConfig struct {
	Enabled bool `json:"enabled" env:"AUDIT_ENABLED"`
}

type AuthorizationConfig struct {
	Enabled bool `json:"enabled" env:"AUTHORIZATION_ENABLED"`
}

type WorkerConfig struct {
	// InProcess runs job consumption inside the API process. Required with
	// the goroutine backend, forbidden with the rabbitmq backend (see
	// ValidateQueueWorker); the old worker.enabled key is deleted.
	InProcess   bool   `json:"in_process" env:"WORKER_IN_PROCESS"`
	Concurrency int    `json:"concurrency" env:"WORKER_CONCURRENCY"`
	QueueName   string `json:"queue_name" env:"WORKER_QUEUE_NAME"`
	Exchange    string `json:"exchange" env:"WORKER_EXCHANGE"`
}

type ObservabilityConfig struct {
	Metrics MetricsConfig `json:"metrics"`
	Tracing TracingConfig `json:"tracing"`
}

type MetricsConfig struct {
	Enabled bool `json:"enabled" env:"METRICS_ENABLED"`
	Port    int  `json:"port" env:"METRICS_PORT"`
}

type TracingConfig struct {
	Enabled  bool   `json:"enabled" env:"TRACING_ENABLED"`
	Endpoint string `json:"endpoint" env:"TRACING_ENDPOINT"`
	Insecure bool   `json:"insecure" env:"TRACING_INSECURE"`
}

type EmailConfig struct {
	Enabled  bool   `json:"enabled" env:"EMAIL_ENABLED"`
	Host     string `json:"host" env:"EMAIL_HOST"`
	Port     int    `json:"port" env:"EMAIL_PORT"`
	Username string `json:"username" env:"EMAIL_USERNAME"`
	Password string `json:"password" env:"EMAIL_PASSWORD"`
	From     string `json:"from" env:"EMAIL_FROM"`
}

type NotificationConfig struct {
	Enabled    bool   `json:"enabled" env:"NOTIFICATION_ENABLED"`
	WebhookURL string `json:"webhook_url" env:"NOTIFICATION_WEBHOOK_URL"`
}

// Validate checks the notification configuration for internal consistency.
func (c NotificationConfig) Validate() error {
	if c.Enabled && c.WebhookURL == "" {
		return fmt.Errorf("notification.webhook_url is required when notification is enabled: set NOTIFICATION_WEBHOOK_URL or disable NOTIFICATION_ENABLED")
	}
	return nil
}

type RateLimitConfig struct {
	Enabled   bool `json:"enabled" env:"RATE_LIMIT_ENABLED"`
	Max       int  `json:"max" env:"RATE_LIMIT_MAX"`
	WindowSec int  `json:"window_sec" env:"RATE_LIMIT_WINDOW_SEC"`
}

type HealthConfig struct {
	// ReadinessTimeout is the total budget for all parallel readiness sub-checks.
	// Zero value defaults to 2s. Set via HEALTH_READINESS_TIMEOUT_SEC (integer seconds).
	ReadinessTimeoutSec int `json:"readiness_timeout_sec" env:"HEALTH_READINESS_TIMEOUT_SEC"`
}

// ReadinessTimeout returns the configured timeout as a duration, defaulting to 2s.
func (c HealthConfig) ReadinessTimeout() time.Duration {
	if c.ReadinessTimeoutSec <= 0 {
		return 2 * time.Second
	}
	return time.Duration(c.ReadinessTimeoutSec) * time.Second
}

// Load reads configuration from JSON file and applies environment variable overrides
func Load(path string) (*Config, error) {
	_ = godotenv.Load() // Load .env file if it exists (silently ignore if missing)

	cfg := &Config{}

	// Read JSON config file
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Apply environment variable overrides
	applyEnvOverrides(cfg)

	return cfg, nil
}

// applyEnvOverrides recursively applies environment variable overrides to config struct
func applyEnvOverrides(cfg interface{}) {
	v := reflect.ValueOf(cfg)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}

	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		fieldType := t.Field(i)

		// Handle nested structs
		if field.Kind() == reflect.Struct {
			applyEnvOverrides(field.Addr().Interface())
			continue
		}

		// Get env tag
		envTag := fieldType.Tag.Get("env")
		if envTag == "" {
			continue
		}

		// Get environment variable value
		envValue := os.Getenv(envTag)
		if envValue == "" {
			continue
		}

		// Set field value based on type
		if !field.CanSet() {
			continue
		}

		switch field.Kind() {
		case reflect.String:
			field.SetString(envValue)
		case reflect.Int, reflect.Int64:
			if intVal, err := strconv.ParseInt(envValue, 10, 64); err == nil {
				field.SetInt(intVal)
			}
		case reflect.Bool:
			field.SetBool(strings.ToLower(envValue) == "true" || envValue == "1")
		case reflect.Slice:
			if field.Type().Elem().Kind() == reflect.String {
				parts := strings.Split(envValue, ",")
				result := make([]string, 0, len(parts))
				for _, p := range parts {
					if v := strings.TrimSpace(p); v != "" {
						result = append(result, v)
					}
				}
				field.Set(reflect.ValueOf(result))
			}
		}
	}
}

// PlaceholderJWTSecret is the insecure placeholder shipped in
// config/config.default.json. Any deployment using this value (or any secret
// shorter than MinJWTSecretLen) is rejected at startup.
const (
	PlaceholderJWTSecret = "your-super-secret-key-change-in-production"
	MinJWTSecretLen      = 32
)

// Validate enforces secure-defaults invariants on the loaded configuration.
// It MUST be called before any adapter is constructed.
func (c *Config) Validate() error {
	if c.JWT.Secret == "" {
		return fmt.Errorf("jwt.secret is required: set the JWT_SECRET env override to a value of at least %d bytes", MinJWTSecretLen)
	}
	if c.JWT.Secret == PlaceholderJWTSecret {
		return fmt.Errorf("jwt.secret is the committed placeholder %q: set the JWT_SECRET env override to a real value of at least %d bytes", PlaceholderJWTSecret, MinJWTSecretLen)
	}
	if len(c.JWT.Secret) < MinJWTSecretLen {
		return fmt.Errorf("jwt.secret is %d bytes; minimum is %d: set the JWT_SECRET env override to a longer value", len(c.JWT.Secret), MinJWTSecretLen)
	}
	// An overlap-rotation previous secret must satisfy the same rules as the
	// main secret. Empty disables rotation. Equal-to-current is tolerated
	// (behaves as unset).
	if c.JWT.PreviousSecret != "" {
		if c.JWT.PreviousSecret == PlaceholderJWTSecret {
			return fmt.Errorf("jwt.previous_secret is the committed placeholder %q: set the JWT_SECRET_PREVIOUS env override to a real value of at least %d bytes", PlaceholderJWTSecret, MinJWTSecretLen)
		}
		if len(c.JWT.PreviousSecret) < MinJWTSecretLen {
			return fmt.Errorf("jwt.previous_secret is %d bytes; minimum is %d: set the JWT_SECRET_PREVIOUS env override to a longer value", len(c.JWT.PreviousSecret), MinJWTSecretLen)
		}
	}
	if c.JWT.Issuer == "" {
		return fmt.Errorf("jwt.issuer is required: set JWT_ISSUER to the service identifier (e.g. \"goscratch\")")
	}
	if c.JWT.Audience == "" {
		return fmt.Errorf("jwt.audience is required: set JWT_AUDIENCE to the expected audience (e.g. \"goscratch-api\")")
	}
	if err := c.Notification.Validate(); err != nil {
		return err
	}
	if err := c.SSE.Validate(c.Redis.Enabled); err != nil {
		return err
	}
	return nil
}

// IsDevelopment returns true if the app is running in development mode
func (c *Config) IsDevelopment() bool {
	return c.App.Env == "development"
}

// IsProduction returns true if the app is running in production mode
func (c *Config) IsProduction() bool {
	return c.App.Env == "production"
}
