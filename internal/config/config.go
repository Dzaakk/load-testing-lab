package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"
)

const (
	defaultAppPort           = "8080"
	defaultDBPort            = "5432"
	defaultDBSSLMode         = "disable"
	defaultDBMaxConns        = int32(20)
	defaultDBMinConns        = int32(2)
	defaultDBMaxConnLifetime = 30 * time.Minute
	defaultHTTPReadTimeout   = 5 * time.Second
	defaultHTTPWriteTimeout  = 10 * time.Second
	defaultHTTPIdleTimeout   = 60 * time.Second
	defaultShutdownTimeout   = 10 * time.Second
	defaultLogLevel          = "info"
)

type Config struct {
	App      AppConfig
	Database DatabaseConfig
	HTTP     HTTPConfig
	LogLevel string
}

type AppConfig struct {
	Port string
}

func (c AppConfig) Address() string {
	return net.JoinHostPort("", c.Port)
}

type DatabaseConfig struct {
	Host            string
	Port            string
	Name            string
	User            string
	Password        string
	SSLMode         string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
}

func (c DatabaseConfig) URL() string {
	return (&url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.User, c.Password),
		Host:     net.JoinHostPort(c.Host, c.Port),
		Path:     c.Name,
		RawQuery: "sslmode=" + c.SSLMode,
	}).String()
}

type HTTPConfig struct {
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
}

func Load() (Config, error) {
	var cfg Config
	var err error

	cfg.App.Port = envOrDefault("APP_PORT", defaultAppPort)
	cfg.Database.Host = os.Getenv("DB_HOST")
	cfg.Database.Port = envOrDefault("DB_PORT", defaultDBPort)
	cfg.Database.Name = os.Getenv("DB_NAME")
	cfg.Database.User = os.Getenv("DB_USER")
	cfg.Database.Password = os.Getenv("DB_PASSWORD")
	cfg.Database.SSLMode = envOrDefault("DB_SSLMODE", defaultDBSSLMode)
	cfg.LogLevel = envOrDefault("LOG_LEVEL", defaultLogLevel)

	if cfg.Database.MaxConns, err = envInt32("DB_MAX_CONNS", defaultDBMaxConns); err != nil {
		return Config{}, err
	}
	if cfg.Database.MinConns, err = envInt32("DB_MIN_CONNS", defaultDBMinConns); err != nil {
		return Config{}, err
	}
	if cfg.Database.MaxConnLifetime, err = envDuration("DB_MAX_CONN_LIFETIME", defaultDBMaxConnLifetime); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.ReadTimeout, err = envDuration("HTTP_READ_TIMEOUT", defaultHTTPReadTimeout); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.WriteTimeout, err = envDuration("HTTP_WRITE_TIMEOUT", defaultHTTPWriteTimeout); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.IdleTimeout, err = envDuration("HTTP_IDLE_TIMEOUT", defaultHTTPIdleTimeout); err != nil {
		return Config{}, err
	}
	if cfg.HTTP.ShutdownTimeout, err = envDuration("HTTP_SHUTDOWN_TIMEOUT", defaultShutdownTimeout); err != nil {
		return Config{}, err
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	for name, value := range map[string]string{
		"DB_HOST": c.Database.Host,
		"DB_NAME": c.Database.Name,
		"DB_USER": c.Database.User,
	} {
		if value == "" {
			return fmt.Errorf("%s is required", name)
		}
	}
	if c.Database.MaxConns <= 0 {
		return errors.New("DB_MAX_CONNS must be greater than zero")
	}
	if c.Database.MinConns < 0 || c.Database.MinConns > c.Database.MaxConns {
		return errors.New("DB_MIN_CONNS must be between zero and DB_MAX_CONNS")
	}
	switch c.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return errors.New("LOG_LEVEL must be one of debug, info, warn, or error")
	}
	return nil
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func envInt32(name string, fallback int32) (int32, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return int32(parsed), nil
}

func envDuration(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", name)
	}
	return parsed, nil
}
