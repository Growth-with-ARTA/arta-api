// Package config reads the process configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Config holds the settings the API needs today. Add fields together with the
// feature that reads them.
type Config struct {
	Env          string
	Port         string
	DatabaseURL  string
	MaxOpenConns int
	WebOrigins   []string
	// TrustedProxies may set X-Forwarded-For, which the per-IP limits rely on.
	TrustedProxies []string

	// JWTAccessSecret is empty only in development.
	JWTAccessSecret string
	JWTAccessTTL    time.Duration
	JWTRefreshTTL   time.Duration
	// AdminEmail is empty only in development, and then there is no admin.
	AdminEmail string
	// WebBaseURL is where links in emails point, without a trailing slash.
	WebBaseURL               string
	RegistrationEmailsPerDay int

	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     mail.Address

	AI AI
}

// AI is the language model behind Tanya ARTA. Without a Key it is off, and the
// API runs as usual.
type AI struct {
	BaseURL string
	Key     string
	Model   string
	// Providers in the order to try them, as OpenRouter names them.
	Providers []string
	// In US dollars per million tokens. A dearer provider is never used.
	MaxPricePrompt     float64
	MaxPriceCompletion float64

	UserDailyMessages int
	// MonthlyBudget is in US dollars, for all users together.
	MonthlyBudget float64
}

// Production reports whether APP_ENV is "production".
func (c Config) Production() bool { return c.Env == "production" }

// Load builds a Config from getenv (normally os.Getenv).
func Load(getenv func(string) string) (Config, error) {
	get := func(key, fallback string) string {
		if value := strings.TrimSpace(getenv(key)); value != "" {
			return value
		}
		return fallback
	}

	cfg := Config{
		Env:         get("APP_ENV", "development"),
		Port:        get("APP_PORT", "8080"),
		DatabaseURL: get("DATABASE_URL", ""),
	}
	if cfg.Env != "development" && cfg.Env != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env)
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	maxConns, err := strconv.Atoi(get("DATABASE_MAX_OPEN_CONNS", "5"))
	if err != nil || maxConns < 1 {
		return Config{}, errors.New("DATABASE_MAX_OPEN_CONNS must be a positive integer")
	}
	cfg.MaxOpenConns = maxConns

	for _, origin := range strings.Split(get("WEB_ORIGINS", ""), ",") {
		origin = strings.TrimSpace(origin)
		if origin == "" {
			continue
		}
		// Exactly what a browser sends in Origin: scheme://host[:port]. This
		// also rejects "*".
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || origin != u.Scheme+"://"+u.Host {
			return Config{}, fmt.Errorf("WEB_ORIGINS: %q is not an origin like https://example.com", origin)
		}
		cfg.WebOrigins = append(cfg.WebOrigins, origin)
	}
	if cfg.Production() && len(cfg.WebOrigins) == 0 {
		return Config{}, errors.New("WEB_ORIGINS is required in production")
	}

	if err := cfg.loadAuth(get); err != nil {
		return Config{}, err
	}
	if err := cfg.loadAI(get); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) loadAI(get func(key, fallback string) string) error {
	c.AI = AI{
		BaseURL: strings.TrimRight(get("AI_BASE_URL", "https://openrouter.ai/api/v1"), "/"),
		Key:     get("AI_API_KEY", ""),
		Model:   get("AI_MODEL", "deepseek/deepseek-v4.1-flash-1017"),
	}
	u, err := url.Parse(c.AI.BaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && (u.Scheme != "http" || c.Production())) {
		return errors.New("AI_BASE_URL must look like https://openrouter.ai/api/v1")
	}
	for _, provider := range strings.Split(get("AI_PROVIDER_ORDER", "cohere/fp8,cloudflare,inference-net/fp8"), ",") {
		if provider = strings.TrimSpace(provider); provider != "" {
			c.AI.Providers = append(c.AI.Providers, provider)
		}
	}
	if len(c.AI.Providers) == 0 {
		return errors.New("AI_PROVIDER_ORDER must name a provider")
	}
	for _, number := range []struct {
		key, fallback string
		into          *float64
	}{
		{"AI_MAX_PRICE_PROMPT", "0.30", &c.AI.MaxPricePrompt},
		{"AI_MAX_PRICE_COMPLETION", "1.20", &c.AI.MaxPriceCompletion},
		{"AI_GLOBAL_MONTHLY_BUDGET_USD", "5", &c.AI.MonthlyBudget},
	} {
		// Written this way round, NaN fails too.
		if *number.into, err = strconv.ParseFloat(get(number.key, number.fallback), 64); err != nil ||
			!(*number.into > 0 && *number.into <= 1000) {
			return fmt.Errorf("%s must be an amount in US dollars like %s", number.key, number.fallback)
		}
	}
	if c.AI.UserDailyMessages, err = strconv.Atoi(get("AI_USER_DAILY_MESSAGES", "30")); err != nil || c.AI.UserDailyMessages < 1 {
		return errors.New("AI_USER_DAILY_MESSAGES must be a positive integer")
	}
	return nil
}

// loadAuth reads what registration, sessions and mail need. Development falls
// back to docker-compose.yml; production has to say everything itself.
func (c *Config) loadAuth(get func(key, fallback string) string) error {
	if c.Production() {
		for _, key := range []string{
			"TRUSTED_PROXIES", "JWT_ACCESS_SECRET", "ADMIN_EMAIL", "WEB_BASE_URL",
			"SMTP_HOST", "SMTP_USERNAME", "SMTP_PASSWORD", "SMTP_FROM",
		} {
			if get(key, "") == "" {
				return fmt.Errorf("%s is required in production", key)
			}
		}
	}

	for _, proxy := range strings.Split(get("TRUSTED_PROXIES", ""), ",") {
		if proxy = strings.TrimSpace(proxy); proxy == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(proxy)
		if err != nil || prefix.Bits() == 0 {
			return fmt.Errorf("TRUSTED_PROXIES: %q is not a network like 172.18.0.0/16", proxy)
		}
		c.TrustedProxies = append(c.TrustedProxies, proxy)
	}

	c.JWTAccessSecret = get("JWT_ACCESS_SECRET", "")
	if c.JWTAccessSecret != "" && len(c.JWTAccessSecret) < 32 {
		return errors.New("JWT_ACCESS_SECRET must have at least 32 characters")
	}
	var err error
	if c.JWTAccessTTL, err = positiveDuration(get, "JWT_ACCESS_TTL", "15m"); err != nil {
		return err
	}
	if c.JWTRefreshTTL, err = positiveDuration(get, "JWT_REFRESH_TTL", "720h"); err != nil {
		return err
	}

	c.AdminEmail = get("ADMIN_EMAIL", "")
	c.WebBaseURL = strings.TrimRight(get("WEB_BASE_URL", "http://localhost:8081"), "/")
	if u, err := url.Parse(c.WebBaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Fragment != "" || u.RawQuery != "" {
		return errors.New("WEB_BASE_URL must look like https://example.com")
	}
	if c.RegistrationEmailsPerDay, err = strconv.Atoi(get("REGISTRATION_EMAILS_PER_DAY", "30")); err != nil || c.RegistrationEmailsPerDay < 1 {
		return errors.New("REGISTRATION_EMAILS_PER_DAY must be a positive integer")
	}

	c.SMTPHost = get("SMTP_HOST", "127.0.0.1")
	if c.SMTPPort, err = strconv.Atoi(get("SMTP_PORT", "1025")); err != nil || c.SMTPPort < 1 || c.SMTPPort > 65535 {
		return errors.New("SMTP_PORT must be a port number")
	}
	c.SMTPUsername = get("SMTP_USERNAME", "")
	c.SMTPPassword = get("SMTP_PASSWORD", "")
	from, err := mail.ParseAddress(get("SMTP_FROM", "ARTA <noreply@arta.invalid>"))
	if err != nil {
		return errors.New("SMTP_FROM must look like ARTA <name@example.com>")
	}
	c.SMTPFrom = *from
	return nil
}

func positiveDuration(get func(key, fallback string) string, key, fallback string) (time.Duration, error) {
	d, err := time.ParseDuration(get(key, fallback))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a duration like %s", key, fallback)
	}
	return d, nil
}
