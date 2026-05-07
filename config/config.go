package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

type ServerConfig struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type LLMConfig struct {
	BaseURL   string `yaml:"base_url"`
	AuthToken string `yaml:"auth_token"`
	Model     string `yaml:"model"`
}

type TavilyConfig struct {
	APIKey string `yaml:"api_key"`
}

type OpenMAICConfig struct {
	BaseURL    string `yaml:"base_url"`
	AccessCode string `yaml:"access_code"`
}

type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type AgentConfig struct {
	MaxToolIterations   int     `yaml:"max_tool_iterations"`
	ContextWindowTokens int     `yaml:"context_window_tokens"`
	MaxToolResultChars  int     `yaml:"max_tool_result_chars"`
	MaxTokens           int     `yaml:"max_tokens"`
	Temperature         float64 `yaml:"temperature"`
	Timezone            string  `yaml:"timezone"`
}

type AppConfig struct {
	Server  ServerConfig  `yaml:"server"`
	LLM     LLMConfig     `yaml:"llm"`
	Tavily  TavilyConfig  `yaml:"tavily"`
	OpenMAIC OpenMAICConfig `yaml:"openmaic"`
	Redis   RedisConfig   `yaml:"redis"`
	Agent   AgentConfig   `yaml:"agent"`
}

func LoadConfig(path string) (*AppConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	content := os.Expand(string(data), func(key string) string {
		return os.Getenv(key)
	})

	var cfg AppConfig
	if err := yaml.Unmarshal([]byte(content), &cfg); err != nil {
		return nil, err
	}

	cfg.LLM.AuthToken = os.ExpandEnv(cfg.LLM.AuthToken)
	cfg.Tavily.APIKey = os.ExpandEnv(cfg.Tavily.APIKey)
	cfg.OpenMAIC.AccessCode = os.ExpandEnv(cfg.OpenMAIC.AccessCode)
	cfg.Redis.Password = os.ExpandEnv(cfg.Redis.Password)

	if cfg.Agent.MaxToolIterations == 0 {
		cfg.Agent.MaxToolIterations = 50
	}
	if cfg.Agent.ContextWindowTokens == 0 {
		cfg.Agent.ContextWindowTokens = 65536
	}
	if cfg.Agent.MaxToolResultChars == 0 {
		cfg.Agent.MaxToolResultChars = 16000
	}
	if cfg.Agent.MaxTokens == 0 {
		cfg.Agent.MaxTokens = 8192
	}
	if cfg.Agent.Temperature == 0 {
		cfg.Agent.Temperature = 0.3
	}
	if cfg.Agent.Timezone == "" {
		cfg.Agent.Timezone = "Asia/Shanghai"
	}
	if cfg.Server.Host == "" {
		cfg.Server.Host = "127.0.0.1"
	}
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 18902
	}
	if cfg.Redis.Addr == "" {
		cfg.Redis.Addr = "localhost:6379"
	}

	return &cfg, nil
}

func LoadConfigWithEnv(path string) (*AppConfig, error) {
	cfg, err := LoadConfig(path)
	if err != nil {
		return nil, err
	}

	if v := os.Getenv("ANTHROPIC_AUTH_TOKEN"); v != "" {
		cfg.LLM.AuthToken = v
	}
	if v := os.Getenv("ANTHROPIC_BASE_URL"); v != "" {
		cfg.LLM.BaseURL = v
	}
	if v := os.Getenv("ANTHROPIC_MODEL"); v != "" {
		cfg.LLM.Model = v
	}
	if v := os.Getenv("TAVILY_API_KEY"); v != "" {
		cfg.Tavily.APIKey = v
	}
	if v := os.Getenv("REDIS_ADDR"); v != "" {
		cfg.Redis.Addr = v
	}
	if v := os.Getenv("REDIS_PASSWORD"); v != "" {
		cfg.Redis.Password = v
	}

	return cfg, nil
}
