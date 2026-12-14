package config

import (
	"os"
	"strconv"
	"time"
)

// Media defaults: WhatsApp's own limit for photos, audio and video is 16 MiB; attachments nobody
// fetched are removed after a day. Documents can be larger, up to MaxMediaBytes.
const (
	DefaultMediaMaxBytes = 16 << 20
	MaxMediaBytes        = 100 << 20
	DefaultMediaTTL      = 24 * time.Hour
)

type Config struct {
	Addr          string
	APIKey        string
	DataDir       string
	LogLevel      string
	WebhookSecret string
	WebhookURL    string
	Cloud         Cloud
	// MediaMaxBytes is 0 when ZYLPHER_MEDIA_MAX_BYTES is invalid; main refuses to start.
	MediaMaxBytes int64
	// MediaTTL is 0 when ZYLPHER_MEDIA_TTL is invalid; main refuses to start.
	MediaTTL time.Duration

	RecordReceivedText bool
	SyncReceivedText   bool
	// HistoryTTL is zero when disabled and negative when the configured value is invalid.
	HistoryTTL time.Duration
}

type Cloud struct {
	Session       string
	GraphVersion  string
	PhoneNumberID string
	AccessToken   string
}

func Load() Config {
	return Config{
		Addr:          env("ZYLPHER_ADDR", "127.0.0.1:7360"),
		APIKey:        os.Getenv("ZYLPHER_API_KEY"),
		DataDir:       env("ZYLPHER_DATA_DIR", "data"),
		LogLevel:      env("ZYLPHER_LOG_LEVEL", "info"),
		WebhookSecret: os.Getenv("ZYLPHER_WEBHOOK_SECRET"),
		WebhookURL:    os.Getenv("ZYLPHER_WEBHOOK_URL"),
		Cloud: Cloud{
			Session:       os.Getenv("ZYLPHER_CLOUD_SESSION"),
			GraphVersion:  os.Getenv("ZYLPHER_CLOUD_GRAPH_VERSION"),
			PhoneNumberID: os.Getenv("ZYLPHER_CLOUD_PHONE_NUMBER_ID"),
			AccessToken:   os.Getenv("ZYLPHER_CLOUD_ACCESS_TOKEN"),
		},
		MediaMaxBytes: mediaMaxBytes(os.Getenv("ZYLPHER_MEDIA_MAX_BYTES")),
		MediaTTL:      mediaTTL(os.Getenv("ZYLPHER_MEDIA_TTL")),

		RecordReceivedText: os.Getenv("ZYLPHER_HISTORY_ENABLED") == "true",
		SyncReceivedText:   os.Getenv("ZYLPHER_HISTORY_SYNC_ENABLED") == "true",
		HistoryTTL:         historyTTL(os.Getenv("ZYLPHER_HISTORY_TTL")),
	}
}

func mediaMaxBytes(value string) int64 {
	if value == "" {
		return DefaultMediaMaxBytes
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 || parsed > MaxMediaBytes {
		return 0
	}
	return parsed
}

func mediaTTL(value string) time.Duration {
	if value == "" {
		return DefaultMediaTTL
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed < time.Minute {
		return 0
	}
	return parsed
}

func historyTTL(value string) time.Duration {
	if value == "" {
		return 0
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || (parsed != 0 && parsed < time.Hour) {
		return -1
	}
	return parsed
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
