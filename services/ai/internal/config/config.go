// Package config reads the AI service process configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	sharedconfig "go-judge-system/pkg/config"
)

const (
	defaultListenAddr     = ":8087"
	defaultBaseURL        = "https://openrouter.ai/api/v1"
	defaultEmbeddingModel = "mongodb/voyage-4-lite"
	defaultChatModel      = "deepseek/deepseek-v4.1-flash-1214"
)

type Config struct {
	Addr string
	// GatewayURL is the internal Envoy base URL used for user-scoped reads.
	GatewayURL string
	// BaseURL includes /v1. Providers are disabled while APIKey is empty.
	BaseURL        string
	APIKey         string
	EmbeddingModel string
	ChatModel      string
	VectorDBURL    string
	Redis          sharedconfig.RedisConfig
}

// Load validates the environment. Missing provider settings are not an error:
// the assistant then serves keyword search results only.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Addr:           valueOr(getenv("AI_LISTEN_ADDR"), defaultListenAddr),
		APIKey:         strings.TrimSpace(getenv("AI_API_KEY")),
		EmbeddingModel: valueOr(getenv("AI_EMBEDDING_MODEL"), defaultEmbeddingModel),
		ChatModel:      valueOr(getenv("AI_CHAT_MODEL"), defaultChatModel),
		VectorDBURL:    vectorDBURL(getenv),
	}
	var err error
	if c.GatewayURL, err = baseURL("AI_GATEWAY_URL", getenv("AI_GATEWAY_URL")); err != nil {
		return Config{}, err
	}
	if c.BaseURL, err = baseURL("AI_BASE_URL", valueOr(getenv("AI_BASE_URL"), defaultBaseURL)); err != nil {
		return Config{}, err
	}
	if _, port, err := net.SplitHostPort(c.Addr); err != nil || port == "" {
		return Config{}, errors.New("invalid AI_LISTEN_ADDR")
	}
	if c.Redis, err = redisConfig(getenv); err != nil {
		return Config{}, err
	}
	return c, nil
}

func redisConfig(getenv func(string) string) (sharedconfig.RedisConfig, error) {
	port, err := strconv.Atoi(valueOr(getenv("REDIS_PORT"), "6379"))
	if err != nil || port < 1 || port > 65535 {
		return sharedconfig.RedisConfig{}, errors.New("invalid REDIS_PORT")
	}
	db, err := strconv.Atoi(valueOr(getenv("REDIS_DB"), "0"))
	if err != nil || db < 0 {
		return sharedconfig.RedisConfig{}, errors.New("invalid REDIS_DB")
	}
	return sharedconfig.RedisConfig{
		Host: valueOr(getenv("REDIS_HOST"), "redis"), Port: port, Password: getenv("REDIS_PASSWORD"), DB: db,
		PoolSize: 5, MinIdleConns: 1,
		DialTimeout: 5 * time.Second, ReadTimeout: 2 * time.Second, WriteTimeout: 2 * time.Second,
	}, nil
}

func baseURL(name, raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%s must be an absolute http(s) URL without credentials, query or fragment", name)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func valueOr(value, fallback string) string {
	if value = strings.TrimSpace(value); value != "" {
		return value
	}
	return fallback
}

func vectorDBURL(getenv func(string) string) string {
	if dsn := strings.TrimSpace(getenv("AI_VECTOR_DB_URL")); dsn != "" {
		return dsn
	}
	host := strings.TrimSpace(getenv("AI_VECTOR_DB_HOST"))
	if host == "" {
		return ""
	}
	u := url.URL{
		Scheme: "postgres", Host: host, Path: "/ai",
		User: url.UserPassword("ai", getenv("AI_VECTOR_DB_PASSWORD")),
		RawQuery: "sslmode=disable",
	}
	return u.String()
}
