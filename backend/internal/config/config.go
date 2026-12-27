package config

import (
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all application configuration.
type Config struct {
	Port            string
	DBUser          string
	DBPassword      string
	DBName          string
	DBHost          string
	DBPort          string
	UploadDir       string
	JWTSecret       string
	Terminal49Keys  []string
	UseSimulator    bool
	AISStreamAPIKey string
	AirLabsAPIKey   string
	RedisURL        string

	// Cloudflare R2
	R2AccountID  string
	R2AccessKey  string
	R2SecretKey  string
	R2BucketName string
	R2PublicURL  string

	UseAsyncQueue bool
}

// Load reads configuration from .env and environment variables.
func Load() *Config {
	cwd, _ := os.Getwd()
	log.Printf("Current Working Directory: %s", cwd)

	envPaths := []string{".env", "../.env", "../../.env"}
	for _, p := range envPaths {
		if err := godotenv.Load(p); err == nil {
			log.Printf("Successfully loaded environment from: %s", p)
			break
		}
	}

	uploadDir := getEnv("UPLOAD_DIR", "uploads")
	// If it's a relative path, we might want to ensure it's handled consistently
	// For now, let's keep it but ensure the service knows where to find it.

	// Parse comma-separated Terminal49 keys
	t49KeysRaw := getEnv("TERMINAL49_API_KEYS", "")
	var t49Keys []string
	if t49KeysRaw != "" {
		t49Keys = strings.Split(t49KeysRaw, ",")
	}

	cfg := &Config{
		Port:            getEnv("PORT", "8080"),
		DBUser:          getEnv("DB_USER", "postgres"),
		DBPassword:      getEnv("DB_PASSWORD", ""),
		DBName:          getEnv("DB_NAME", "exim"),
		DBHost:          getEnv("DB_HOST", "localhost"),
		DBPort:          getEnv("DB_PORT", "5432"),
		UploadDir:       uploadDir,
		JWTSecret:       getEnv("JWT_SECRET", "super-secret-key-2060"),
		Terminal49Keys:  t49Keys,
		UseSimulator:    getEnv("USE_SIMULATOR", "true") == "true",
		AISStreamAPIKey: getEnv("AISSTREAM_API_KEY", ""),
		AirLabsAPIKey:   getEnv("AIRLABS_API_KEY", ""),
		RedisURL:        getEnv("REDIS_URL", ""),

		R2AccountID:   getEnv("R2_ACCOUNT_ID", ""),
		R2AccessKey:   getEnv("R2_ACCESS_KEY_ID", ""),
		R2SecretKey:   getEnv("R2_SECRET_ACCESS_KEY", ""),
		R2BucketName:  getEnv("R2_BUCKET_NAME", "revoxim-tracks"),
		R2PublicURL:   getEnv("R2_PUBLIC_URL", "https://pub-c78248578c7c42efa40a82cbfaab553a.r2.dev"),
		UseAsyncQueue: getEnv("USE_ASYNC_QUEUE", "false") == "true",
	}
	log.Printf("Config loaded: Port=%s, UploadDir=%s (Relative to CWD: %s)", cfg.Port, cfg.UploadDir, cwd)
	return cfg
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}
