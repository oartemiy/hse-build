package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port             string
	DataDir          string
	StoreURL         string
	Timeout          time.Duration
	MaxArtifactBytes int64 // сколько максимум скачиваем из storing
	MaxProjectBytes  int64 // порог правила size_limit
}

func Load() Config {
	timeout, err := time.ParseDuration(getenv("REQUEST_TIMEOUT", "10s"))
	if err != nil {
		timeout = 10 * time.Second
	}
	return Config{
		Port:             getenv("PORT", "8082"),
		DataDir:          getenv("DATA_DIR", "./data/analysis"),
		StoreURL:         getenv("STORE_URL", "http://localhost:8081"),
		Timeout:          timeout,
		MaxArtifactBytes: getMB("MAX_ARTIFACT_MB", 25),
		MaxProjectBytes:  getMB("MAX_PROJECT_MB", 20),
	}
}

func getMB(key string, def int64) int64 {
	mb, err := strconv.ParseInt(getenv(key, ""), 10, 64)
	if err != nil || mb <= 0 {
		mb = def
	}
	return mb << 20
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
