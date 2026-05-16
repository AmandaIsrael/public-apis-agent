package config

import (
	"errors"
	"os"
	"time"
)

type Config struct {
	Port          string
	GoogleAPIKey  string
	GeminiModel   string
	RegistryPath  string
	LogLevel      string
	AppName       string
	ReadTimeout   time.Duration
	WriteTimeout  time.Duration
	ShutdownGrace time.Duration
	FetchTimeout  time.Duration
}

// LoadFromEnv reads the configuration from environment variables. Only
// GOOGLE_API_KEY is required; the rest fall back to sensible defaults.
func LoadFromEnv() (Config, error) {
	cfg := Config{
		Port:          getEnv("PORT", "8080"),
		GoogleAPIKey:  os.Getenv("GOOGLE_API_KEY"),
		GeminiModel:   getEnv("GEMINI_MODEL", "gemini-2.5-flash-lite"),
		RegistryPath:  getEnv("REGISTRY_PATH", "data/apis.json"),
		LogLevel:      getEnv("LOG_LEVEL", "info"),
		AppName:       getEnv("APP_NAME", "public-apis-agent"),
		ReadTimeout:   getDuration("READ_TIMEOUT", 10*time.Second),
		WriteTimeout:  getDuration("WRITE_TIMEOUT", 60*time.Second),
		ShutdownGrace: getDuration("SHUTDOWN_GRACE", 10*time.Second),
		FetchTimeout:  getDuration("FETCH_TIMEOUT", 15*time.Second),
	}
	if cfg.GoogleAPIKey == "" {
		return Config{}, errors.New("config: GOOGLE_API_KEY is required")
	}
	return cfg, nil
}

func getEnv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func getDuration(key string, def time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
