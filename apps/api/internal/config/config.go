// Package config loads runtime settings from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds the API runtime settings.
type Config struct {
	Env      string
	Port     int
	MongoURI string
	MongoDB  string
}

// Load reads the configuration from the environment, applying defaults
// that work for local development.
func Load() (Config, error) {
	port, err := strconv.Atoi(getenv("PORT", "8080"))
	if err != nil || port <= 0 || port > 65535 {
		return Config{}, fmt.Errorf("invalid PORT %q", os.Getenv("PORT"))
	}

	return Config{
		Env:      getenv("APP_ENV", "development"),
		Port:     port,
		MongoURI: getenv("MONGO_URI", "mongodb://localhost:27017/?directConnection=true"),
		MongoDB:  getenv("MONGO_DB", "solosprint"),
	}, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
