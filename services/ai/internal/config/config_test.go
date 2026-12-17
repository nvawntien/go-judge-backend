package config

import "testing"

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestLoadDefaultsAndProviderlessMode(t *testing.T) {
	c, err := Load(env(map[string]string{"AI_GATEWAY_URL": "http://envoy:8080/"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8087" || c.GatewayURL != "http://envoy:8080" || c.APIKey != "" || c.Redis.Host != "redis" || c.Redis.Port != 6379 {
		t.Fatalf("%+v", c)
	}
	if c.BaseURL != "https://openrouter.ai/api/v1" || c.EmbeddingModel != "mongodb/voyage-4-lite" || c.ChatModel != "deepseek/deepseek-v4.1-flash-1214" {
		t.Fatalf("%+v", c)
	}
}

func TestLoadRejectsInvalidSettings(t *testing.T) {
	base := map[string]string{"AI_GATEWAY_URL": "http://envoy:8080"}
	cases := map[string]map[string]string{
		"missing gateway":  {},
		"gateway scheme":   {"AI_GATEWAY_URL": "ftp://envoy"},
		"gateway userinfo": {"AI_GATEWAY_URL": "http://user:pw@envoy"},
		"base url":         {"AI_BASE_URL": "not a url"},
		"listen addr":      {"AI_LISTEN_ADDR": "8087"},
		"redis port":       {"REDIS_PORT": "nope"},
	}
	for name, override := range cases {
		values := map[string]string{}
		for k, v := range base {
			values[k] = v
		}
		if name == "missing gateway" {
			delete(values, "AI_GATEWAY_URL")
		}
		for k, v := range override {
			values[k] = v
		}
		if _, err := Load(env(values)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
