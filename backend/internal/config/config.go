package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

// Config holds all application configuration.
type Config struct {
	Port       string
	DBUser     string
	DBPassword string
	DBName     string
	DBHost     string
	DBPort     string
	UploadDir  string
	JWTSecret  string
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
	
	cfg := &Config{
		Port:       getEnv("PORT", "8080"),
		DBUser:     getEnv("DB_USER", "postgres"),
		DBPassword: getEnv("DB_PASSWORD", ""),
		DBName:     getEnv("DB_NAME", "exim"),
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		UploadDir:  uploadDir,
		JWTSecret:  getEnv("JWT_SECRET", "super-secret-key-2060"),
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
