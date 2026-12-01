package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port            string
	StoreURL        string
	AnalysisURL     string
	StoreTimeout    time.Duration // загрузка файла может быть долгой
	AnalysisTimeout time.Duration
	MaxUploadBytes  int64
}

func Load() Config {
	mb, err := strconv.ParseInt(getenv("MAX_UPLOAD_MB", "25"), 10, 64)
	if err != nil || mb <= 0 {
		mb = 25
	}
	return Config{
		Port:            getenv("PORT", "8080"),
		StoreURL:        getenv("STORE_URL", "http://localhost:8081"),
		AnalysisURL:     getenv("ANALYSIS_URL", "http://localhost:8082"),
		StoreTimeout:    getDuration("STORE_TIMEOUT", 30*time.Second),
		AnalysisTimeout: getDuration("ANALYSIS_TIMEOUT", 15*time.Second),
		MaxUploadBytes:  mb << 20,
	}
}

func getDuration(key string, def time.Duration) time.Duration {
	d, err := time.ParseDuration(getenv(key, ""))
	if err != nil || d <= 0 {
		return def
	}
	return d
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
