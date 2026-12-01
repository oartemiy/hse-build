package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port           string
	DataDir        string
	MaxUploadBytes int64
}

func Load() Config {
	mb, err := strconv.ParseInt(getenv("MAX_UPLOAD_MB", "25"), 10, 64)
	if err != nil || mb <= 0 {
		mb = 25
	}
	return Config{
		Port:           getenv("PORT", "8081"),
		DataDir:        getenv("DATA_DIR", "./data/storing"),
		MaxUploadBytes: mb << 20,
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
