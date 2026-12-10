// Package config loads runtime settings from environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Config holds the API runtime settings.
type Config struct {
	Env      string
	Port     int
	MongoURI string
	MongoDB  string
	// WebOrigins are the web app origins allowed to open the events
	// WebSocket, such as http://localhost:3000.
	WebOrigins []string
}

// Load reads the configuration from the environment, applying defaults
// that work for local development.
func Load() (Config, error) {
	port, err := strconv.Atoi(getenv("PORT", "8080"))
	if err != nil || port <= 0 || port > 65535 {
		return Config{}, fmt.Errorf("invalid PORT %q", os.Getenv("PORT"))
	}

	origins, err := parseOrigins(getenv("WEB_ORIGINS", "http://localhost:3000"))
	if err != nil {
		return Config{}, err
	}

	return Config{
		Env:        getenv("APP_ENV", "development"),
		Port:       port,
		MongoURI:   getenv("MONGO_URI", "mongodb://localhost:27017/?directConnection=true"),
		MongoDB:    getenv("MONGO_DB", "solosprint"),
		WebOrigins: origins,
	}, nil
}

// parseOrigins reads a comma-separated list of origins: a scheme and a
// host with an optional port, nothing else.
func parseOrigins(list string) ([]string, error) {
	var out []string
	for _, s := range strings.Split(list, ",") {
		s = strings.TrimSuffix(strings.TrimSpace(s), "/")
		if s == "" {
			continue
		}
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return nil, fmt.Errorf("invalid WEB_ORIGINS entry %q: want an origin such as https://app.example.com", s)
		}
		out = append(out, u.Scheme+"://"+u.Host)
	}
	return out, nil
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
