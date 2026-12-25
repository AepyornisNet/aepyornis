package config

import (
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/AepyornisNet/aepyornis/pkg/model"
	"github.com/spf13/viper"
)

var (
	jwtSecretMu   sync.Mutex
	dsnPasswordRe = regexp.MustCompile(`(?i)(\bpassword\s*=\s*)('([^'\\]|\\.)*'|[^\s]+)`)
)

type Config struct {
	model.Config `mapstructure:",squash"`
}

func NewConfig() (*Config, error) {
	c := &Config{}

	if err := c.Load(); err != nil {
		return nil, err
	}

	return c, nil
}

func (c *Config) GetDatabaseConfig() *model.Config {
	return &c.Config
}

func (c *Config) Load() error {
	viper.SetConfigName("workout-tracker")
	viper.AddConfigPath(".")
	viper.SetEnvPrefix("WT")

	viper.SetDefault("host", "")
	viper.SetDefault("bind", "[::]:8080")
	viper.SetDefault("web_root", "")
	viper.SetDefault("logging", true)
	viper.SetDefault("debug", false)
	viper.SetDefault("dev", false)
	viper.SetDefault("offline", false)
	viper.SetDefault("database_driver", "postgres")
	viper.SetDefault("dsn", "host=localhost user=postgres password=postgres dbname=workout_tracker port=5432 sslmode=disable")
	viper.SetDefault("registration_disabled", false)
	viper.SetDefault("socials_disabled", false)
	viper.SetDefault("worker_delay_seconds", 60)
	viper.SetDefault("auto_import_enabled", false)
	viper.SetDefault("activity_pub_active", false)
	viper.SetDefault("activity_pub_allow_private_ips", false)
	viper.SetDefault("activity_pub_authorized_fetch", false)
	viper.SetDefault("activity_pub_allowlist_mode", false)
	viper.SetDefault("instance_name", "")
	viper.SetDefault("instance_description", "")
	viper.SetDefault("fediverse_login_enabled", false)
	viper.SetDefault("auto_activate_users", false)
	viper.SetDefault("access_token_ttl_minutes", 15)
	viper.SetDefault("refresh_token_ttl_days", 90)
	viper.SetDefault("hammerhead_client_id", "")
	viper.SetDefault("hammerhead_client_secret", "")
	viper.SetDefault("hammerhead_redirect_uri", "")
	viper.SetDefault("hammerhead_webhook_secret", "")
	viper.SetDefault("vapid_public_key", "")
	viper.SetDefault("vapid_private_key", "")
	viper.SetDefault("mailjet_public_key", "")
	viper.SetDefault("mailjet_private_key", "")
	viper.SetDefault("mail_sender_name", "")
	viper.SetDefault("mail_sender_address", "")
	viper.SetDefault("smtp_host", "")
	viper.SetDefault("admin_email", "")
	viper.SetDefault("legal_notice_path", "")
	viper.SetDefault("privacy_path", "")

	for _, envVar := range []string{
		"host",
		"bind",
		"web_root",
		"jwt_encryption_key",
		"jwt_encryption_key_file",
		"logging",
		"offline",
		"debug",
		"dev",
		"database_driver",
		"dsn",
		"dsn_file",
		"registration_disabled",
		"socials_disabled",
		"worker_delay_seconds",
		"auto_import_enabled",
		"activity_pub_active",
		"activity_pub_allow_private_ips",
		"activity_pub_authorized_fetch",
		"activity_pub_allowlist_mode",
		"instance_name",
		"instance_description",
		"fediverse_login_enabled",
		"auto_activate_users",
		"access_token_ttl_minutes",
		"refresh_token_ttl_days",
		"hammerhead_client_id",
		"hammerhead_client_secret",
		"hammerhead_redirect_uri",
		"hammerhead_webhook_secret",
		"vapid_public_key",
		"vapid_private_key",
		"mailjet_public_key",
		"mailjet_private_key",
		"mail_sender_name",
		"mail_sender_address",
		"smtp_host",
		"admin_email",
		"legal_notice_path",
		"privacy_path",
	} {
		if err := viper.BindEnv(envVar); err != nil {
			return err
		}
	}

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return err
		}
	}

	if err := viper.Unmarshal(c); err != nil {
		return err
	}

	if !c.Dev && strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "development") {
		c.Dev = true
	}

	// Eagerly resolve the JWT secret at startup so concurrent handlers and
	// consumers (such as OAuth state signing) never observe an empty key.
	_ = c.JWTSecret()

	return nil
}

// ApplyUserConfig merges database-stored UserConfig values onto zero-valued fields.
func (c *Config) ApplyUserConfig(dbCfg *model.Config) {
	if dbCfg == nil {
		return
	}
	c.CopyFrom(dbCfg)
}

// Reset reloads environment and file configuration.
func (c *Config) Reset() error {
	return c.Load()
}

func (c *Config) SetDSN(logger *slog.Logger) {
	if c.DSN != "" || c.DSNFile == "" {
		return
	}

	if logger != nil {
		logger.Info("reading DSNFile", "file", c.DSNFile)
	}

	dsn, err := os.ReadFile(c.DSNFile)
	if err != nil {
		if logger != nil {
			logger.Error("could not read DSN file", "error", err)
		}
		return
	}

	c.DSN = strings.TrimSpace(string(dsn))
}

// RedactedDSN returns the database DSN with any embedded password masked for safe logging.
func (c *Config) RedactedDSN() string {
	dsn := strings.TrimSpace(c.DSN)
	if dsn == "" {
		return ""
	}
	if strings.Contains(dsn, "://") {
		if u, err := url.Parse(dsn); err == nil {
			if u.User != nil {
				if _, hasPass := u.User.Password(); hasPass {
					u.User = url.UserPassword(u.User.Username(), "REDACTED")
				}
			}
			return u.String()
		}
	}
	return dsnPasswordRe.ReplaceAllString(dsn, "${1}REDACTED")
}

func generateCryptoSecret(numBytes int) string {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

func (c *Config) JWTSecret() []byte {
	jwtSecretMu.Lock()
	defer jwtSecretMu.Unlock()

	if c.JWTEncryptionKey != "" {
		return []byte(c.JWTEncryptionKey)
	}

	if c.JWTEncryptionKeyFile != "" {
		key, err := os.ReadFile(c.JWTEncryptionKeyFile)
		if err == nil {
			trimmed := strings.TrimSpace(string(key))
			if trimmed != "" {
				c.JWTEncryptionKey = trimmed
				return []byte(c.JWTEncryptionKey)
			}
		}
	}

	c.JWTEncryptionKey = generateCryptoSecret(32)

	return []byte(c.JWTEncryptionKey)
}

func (c *Config) AvailableNotificationProviders() []string {
	providers := []string{"database"}

	hasMailjetCredentials := c.MailjetPrivateKey != "" && c.MailjetPublicKey != ""
	if (hasMailjetCredentials || c.SmtpHost != "") && c.MailSenderAddress != "" && c.MailSenderName != "" {
		providers = append(providers, "mail")
	}

	if c.VapidPrivateKey != "" && c.VapidPublicKey != "" {
		providers = append(providers, "webpush")
	}

	return providers
}
