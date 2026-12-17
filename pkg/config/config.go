package config

import (
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

type Config struct {
	App           AppConfig           `mapstructure:"app"`
	Metrics       MetricsConfig       `mapstructure:"metrics"`
	Server        ServerConfig        `mapstructure:"server"`
	Database      DatabaseConfig      `mapstructure:"database"`
	Redis         RedisConfig         `mapstructure:"redis"`
	Logger        LoggerConfig        `mapstructure:"logger"`
	SMTP          SMTPConfig          `mapstructure:"smtp"`
	JWT           JWTConfig           `mapstructure:"jwt"`
	Kafka         KafkaConfig         `mapstructure:"kafka"`
	MinIO         MinIOConfig         `mapstructure:"minio"`
	AuthGRPC      AuthGRPCConfig      `mapstructure:"auth_grpc"`
	ProblemGRPC   ProblemGRPCConfig   `mapstructure:"problem_grpc"`
	JudgeGRPC     JudgeGRPCConfig     `mapstructure:"judge_grpc"`
	Submission    SubmissionConfig    `mapstructure:"submission"`
	RunCode       RunCodeConfig       `mapstructure:"run_code"`
	TestcaseCache TestcaseCacheConfig `mapstructure:"testcase_cache"`
	SSE           SSEConfig           `mapstructure:"sse"`
	AuthAbuse     AuthAbuseConfig     `mapstructure:"auth_abuse"`
}

// AuthAbuseConfig is deliberately owned by Auth although it lives in the
// shared config package. Durations are fixed-window Redis TTLs.
type AuthAbuseConfig struct {
	LoginIPIdentifierLimit     int           `mapstructure:"login_ip_identifier_limit"`
	LoginIdentifierRiskLimit   int           `mapstructure:"login_identifier_risk_limit"`
	LoginIdentifierRiskDelay   time.Duration `mapstructure:"login_identifier_risk_delay"`
	LoginBroadIPLimit          int           `mapstructure:"login_broad_ip_limit"`
	LoginWindow                time.Duration `mapstructure:"login_window"`
	RegisterIPEmailLimit       int           `mapstructure:"register_ip_email_limit"`
	RegisterBroadIPHourlyLimit int           `mapstructure:"register_broad_ip_hourly_limit"`
	RegisterBroadIPDailyLimit  int           `mapstructure:"register_broad_ip_daily_limit"`
	MailHourlyWindow           time.Duration `mapstructure:"mail_hourly_window"`
	MailDailyWindow            time.Duration `mapstructure:"mail_daily_window"`
	ResendAccountHourlyLimit   int           `mapstructure:"resend_account_hourly_limit"`
	ResendAccountDailyLimit    int           `mapstructure:"resend_account_daily_limit"`
	ResendIPAccountLimit       int           `mapstructure:"resend_ip_account_limit"`
	ResendBroadIPHourlyLimit   int           `mapstructure:"resend_broad_ip_hourly_limit"`
	ResendBroadIPDailyLimit    int           `mapstructure:"resend_broad_ip_daily_limit"`
	ForgotAccountHourlyLimit   int           `mapstructure:"forgot_account_hourly_limit"`
	ForgotAccountDailyLimit    int           `mapstructure:"forgot_account_daily_limit"`
	ForgotIPAccountLimit       int           `mapstructure:"forgot_ip_account_limit"`
	ForgotBroadIPHourlyLimit   int           `mapstructure:"forgot_broad_ip_hourly_limit"`
	ForgotBroadIPDailyLimit    int           `mapstructure:"forgot_broad_ip_daily_limit"`
	EmailCooldown              time.Duration `mapstructure:"email_cooldown"`
	TokenIPLimit               int           `mapstructure:"token_ip_limit"`
	TokenWindow                time.Duration `mapstructure:"token_window"`
	RefreshIPLimit             int           `mapstructure:"refresh_ip_limit"`
	RefreshWindow              time.Duration `mapstructure:"refresh_window"`
}

type MetricsConfig struct {
	Port int `mapstructure:"port"`
}

type AppConfig struct {
	FrontendURL string `mapstructure:"frontend_url"`
}

type ServerConfig struct {
	Name     string `mapstructure:"name"`
	Port     int    `mapstructure:"port"`
	GRPCPort int    `mapstructure:"grpc_port"`
	Mode     string `mapstructure:"mode"`
	bindHost string
}

func (s ServerConfig) ListenAddress(port int) string {
	return net.JoinHostPort(s.bindHost, strconv.Itoa(port))
}

type DatabaseConfig struct {
	Host            string `mapstructure:"host"`
	Port            int    `mapstructure:"port"`
	User            string `mapstructure:"user"`
	Password        string `mapstructure:"password"`
	DBName          string `mapstructure:"dbname"`
	SSLMode         string `mapstructure:"sslmode"`
	MaxOpenConns    int    `mapstructure:"max_open_conns"`
	MaxIdleConns    int    `mapstructure:"max_idle_conns"`
	ConnMaxLifetime int    `mapstructure:"conn_max_lifetime"`
}

type RedisConfig struct {
	Username     string        `mapstructure:"username"`
	Host         string        `mapstructure:"host"`
	Port         int           `mapstructure:"port"`
	Password     string        `mapstructure:"password"`
	DB           int           `mapstructure:"db"`
	PoolSize     int           `mapstructure:"pool_size"`
	MinIdleConns int           `mapstructure:"min_idle_conns"`
	DialTimeout  time.Duration `mapstructure:"dial_timeout"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
}

type LoggerConfig struct {
	Service     string `mapstructure:"-"`
	Version     string `mapstructure:"-"`
	Environment string `mapstructure:"environment"`
	Level       string `mapstructure:"level"`
	Filename    string `mapstructure:"filename"`
	MaxSize     int    `mapstructure:"max_size"`
	MaxBackups  int    `mapstructure:"max_backups"`
	MaxAge      int    `mapstructure:"max_age"`
	Compress    bool   `mapstructure:"compress"`
}

type KafkaConfig struct {
	Brokers       string         `mapstructure:"brokers"`
	JobTopic      string         `mapstructure:"job_topic"`
	ResultTopic   string         `mapstructure:"result_topic"`
	DLTTopic      string         `mapstructure:"dlt_topic"`
	ConsumerGroup string         `mapstructure:"consumer_group"`
	TLS           KafkaTLSConfig `mapstructure:"tls"`
}

type KafkaTLSConfig struct {
	Enabled    bool   `mapstructure:"enabled"`
	CAFile     string `mapstructure:"ca_file"`
	CertFile   string `mapstructure:"cert_file"`
	KeyFile    string `mapstructure:"key_file"`
	ServerName string `mapstructure:"server_name"`
}

type MinIOConfig struct {
	Endpoint  string `mapstructure:"endpoint"`
	AccessKey string `mapstructure:"access_key"`
	SecretKey string `mapstructure:"secret_key"`
	UseSSL    bool   `mapstructure:"use_ssl"`
	Bucket    string `mapstructure:"bucket"`
	PublicURL string `mapstructure:"public_url"`
}

type AuthGRPCConfig struct {
	Address string        `mapstructure:"address"`
	Timeout time.Duration `mapstructure:"timeout"`
}

type ProblemGRPCConfig struct {
	Address string        `mapstructure:"address"`
	Timeout time.Duration `mapstructure:"timeout"`
}

type JudgeGRPCConfig struct {
	Address string        `mapstructure:"address"`
	Timeout time.Duration `mapstructure:"timeout"`
}

// SubmissionConfig contains small, service-owned controls for official
// submission intake. It is intentionally separate from queue/worker settings.
type SubmissionConfig struct {
	SubmitCooldown time.Duration `mapstructure:"submit_cooldown"`
}

type RunCodeConfig struct {
	MaxTestCases            int           `mapstructure:"max_testcases"`
	MaxSourceCodeBytes      int           `mapstructure:"max_source_code_bytes"`
	MaxStdinBytes           int           `mapstructure:"max_stdin_bytes"`
	MaxExpectedOutputBytes  int           `mapstructure:"max_expected_output_bytes"`
	MaxCapturedOutputBytes  int           `mapstructure:"max_captured_output_bytes"`
	MaxConcurrentRequests   int           `mapstructure:"max_concurrent_requests"`
	DefaultTimeLimit        time.Duration `mapstructure:"default_time_limit"`
	DefaultMemoryLimitKB    int64         `mapstructure:"default_memory_limit_kb"`
	DefaultOutputLimitBytes int64         `mapstructure:"default_output_limit_bytes"`
	CompileTimeLimit        time.Duration `mapstructure:"compile_time_limit"`
	CompileMemoryLimitKB    int64         `mapstructure:"compile_memory_limit_kb"`
	RequestTimeout          time.Duration `mapstructure:"request_timeout"`
}

// TestcaseCacheConfig controls the optional, derived sandbox-side cache for
// official testcase inputs. It deliberately has no default capacity: enabling
// it requires an explicit, node-sized budget.
type TestcaseCacheConfig struct {
	Enabled         bool          `mapstructure:"enabled"`
	MaxBytes        int64         `mapstructure:"max_bytes"`
	MaxEntries      int           `mapstructure:"max_entries"`
	IdleTTL         time.Duration `mapstructure:"idle_ttl"`
	CleanupInterval time.Duration `mapstructure:"cleanup_interval"`
}

type SSEConfig struct {
	TicketSecret      string        `mapstructure:"ticket_secret"`
	TicketTTL         time.Duration `mapstructure:"ticket_ttl"`
	HeartbeatInterval time.Duration `mapstructure:"heartbeat_interval"`
	AllowedOrigin     string        `mapstructure:"allowed_origin"`
}

type SMTPConfig struct {
	DialIPv4 string        `mapstructure:"dial_ipv4"`
	Host     string        `mapstructure:"host"`
	Port     int           `mapstructure:"port"`
	Username string        `mapstructure:"username"`
	Password string        `mapstructure:"password"`
	Security string        `mapstructure:"security"`
	Timeout  time.Duration `mapstructure:"timeout"`
	FromName string        `mapstructure:"from_name"`
	From     string        `mapstructure:"from"`
}

type JWTConfig struct {
	AccessSecret  string        `mapstructure:"access_secret"`
	RefreshSecret string        `mapstructure:"refresh_secret"`
	AccessTTL     time.Duration `mapstructure:"access_ttl"`
	RefreshTTL    time.Duration `mapstructure:"refresh_ttl"`
}

func LoadConfig(path string) (*Config, error) {
	v := viper.New()
	v.AddConfigPath(path)
	v.SetConfigName("config")
	v.SetConfigType("yaml")

	v.SetDefault("logger.environment", "unknown")
	v.SetDefault("metrics.port", 9400)
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	for _, key := range []string{
		"smtp.dial_ipv4",
		"kafka.brokers",
		"kafka.tls.enabled",
		"kafka.tls.ca_file",
		"kafka.tls.cert_file",
		"kafka.tls.key_file",
		"kafka.tls.server_name",
	} {
		if err := v.BindEnv(key); err != nil {
			return nil, err
		}
	}

	if err := v.ReadInConfig(); err != nil {
		return nil, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// LoadServerConfig keeps host-side development listeners on loopback.
func LoadServerConfig() (*Config, error) {
	local := os.Getenv("ASTRACODE_LOCAL_CONFIG")
	if local == "" {
		return LoadConfig("/app/config")
	}
	cfg, err := LoadConfig(local)
	if err != nil {
		return nil, err
	}
	cfg.Server.bindHost = "127.0.0.1"
	return cfg, nil
}
