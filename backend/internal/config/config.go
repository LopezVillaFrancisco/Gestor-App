// Package config carga y valida la configuración de la API desde variables de entorno.
//
// Se valida todo al arrancar: si falta algo, la API no levanta y el error lista cada problema,
// en vez de fallar más tarde en la primera request que lo necesite.
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Env es el entorno de ejecución.
type Env string

const (
	Development Env = "development"
	Test        Env = "test"
	Production  Env = "production"
)

// Config es la configuración completa de la API.
type Config struct {
	Env  Env
	Port int

	// DatabaseURL es la conexión de la app. En Supabase: el pooler en modo transacción (puerto 6543).
	DatabaseURL string

	// SupabaseURL es la URL del proyecto (https://<ref>.supabase.co). De acá salen el issuer de los JWT
	// y el endpoint JWKS con las claves públicas.
	SupabaseURL string
	// SupabaseJWTSecret es opcional: solo para proyectos que todavía firman los JWT con HS256 (legacy).
	SupabaseJWTSecret string
	// AllowedEmail es el único usuario autorizado: la app es de uso personal.
	AllowedEmail string

	// CORSOrigins son los orígenes desde los que la SPA puede llamar a la API.
	CORSOrigins []string

	// CronSecret protege los endpoints que dispara el scheduler.
	CronSecret string

	// DevAuthBypass saltea la autenticación. Solo se permite en desarrollo.
	DevAuthBypass bool

	Limits Limits
	Market Market
	AI     AI
}

// AI configura el asistente con Gemini (Google AI Studio). Sin clave, el asistente queda apagado.
type AI struct {
	GeminiAPIKey string
	Model        string
	// WebSearch activa la búsqueda en Google. No entra en el plan gratis de la API.
	WebSearch bool
}

// Market es la configuración de los proveedores de cotizaciones. Los cupos por minuto están por
// debajo de los planes gratis a propósito: el límite lo controla la API antes de llamar.
type Market struct {
	FinnhubAPIKey   string
	CoinGeckoAPIKey string

	Data912PerMinute  int
	Data912TTLOpen    time.Duration // con el mercado abierto
	Data912TTLClosed  time.Duration // con el mercado cerrado
	FinnhubPerMinute  int
	FinnhubTTLOpen    time.Duration
	FinnhubTTLClosed  time.Duration
	FinnhubDocsTTL    time.Duration // perfil y noticias
	CoinGeckoPerMin   int
	CoinGeckoTTL      time.Duration
	DolarAPIPerMinute int
	DolarAPITTL       time.Duration
	ArgDatosPerMinute int

	HTTPMaxRetries int
	HTTPBaseDelay  time.Duration
	HTTPMaxDelay   time.Duration
	HTTPTimeout    time.Duration

	// ProviderCallRetention es cuánto se guarda el registro de llamadas a proveedores.
	ProviderCallRetention time.Duration
}

// Limits son los topes de uso por usuario. Cada uno se puede sobrescribir por variable de entorno.
type Limits struct {
	ReadsPerMinute  int
	WritesPerMinute int
	AIPerMinute     int
	AIPerDay        int
}

// IsProduction indica si la API corre en producción.
func (c *Config) IsProduction() bool { return c.Env == Production }

// Load lee la configuración usando getenv (normalmente os.Getenv; en tests, un map).
func Load(getenv func(string) string) (*Config, error) {
	l := loader{getenv: getenv}

	cfg := &Config{
		Env:               Env(l.str("APP_ENV", string(Development))),
		Port:              l.int("PORT", 8080, 1),
		DatabaseURL:       l.url("DATABASE_URL", "postgres", "postgresql"),
		SupabaseURL:       strings.TrimRight(l.url("SUPABASE_URL", "https", "http"), "/"),
		SupabaseJWTSecret: l.optional("SUPABASE_JWT_SECRET"),
		AllowedEmail:      l.email("ALLOWED_EMAIL"),
		CORSOrigins:       l.list("CORS_ORIGINS"),
		CronSecret:        l.secret("CRON_SECRET", 32),
		DevAuthBypass:     l.optional("DEV_AUTH_BYPASS") == "1",
		Limits: Limits{
			ReadsPerMinute:  l.int("LIMIT_READS_PER_MIN", 120, 1),
			WritesPerMinute: l.int("LIMIT_WRITES_PER_MIN", 60, 1),
			AIPerMinute:     l.int("LIMIT_AI_PER_MIN", 6, 1),
			AIPerDay:        l.int("LIMIT_AI_PER_DAY", 100, 1),
		},
		AI: AI{
			GeminiAPIKey: l.optional("GEMINI_API_KEY"),
			Model:        l.str("GEMINI_MODEL", "gemini-3.5-flash"),
			WebSearch:    l.optional("GEMINI_WEB_SEARCH") == "1",
		},
		Market: Market{
			FinnhubAPIKey:   l.secret("FINNHUB_API_KEY", 10),
			CoinGeckoAPIKey: l.secret("COINGECKO_API_KEY", 10),

			Data912PerMinute:  l.int("LIMIT_DATA912_PER_MIN", 10, 1),
			Data912TTLOpen:    l.seconds("CACHE_DATA912_MARKET_SEC", 5*60, 30),
			Data912TTLClosed:  l.seconds("CACHE_DATA912_CLOSED_SEC", 60*60, 60),
			FinnhubPerMinute:  l.int("LIMIT_FINNHUB_PER_MIN", 30, 1),
			FinnhubTTLOpen:    l.seconds("CACHE_FINNHUB_PRICE_MARKET_SEC", 15*60, 60),
			FinnhubTTLClosed:  l.seconds("CACHE_FINNHUB_PRICE_CLOSED_SEC", 60*60, 60),
			FinnhubDocsTTL:    l.seconds("CACHE_FINNHUB_DOCS_SEC", 60*60, 60),
			CoinGeckoPerMin:   l.int("LIMIT_COINGECKO_PER_MIN", 15, 1),
			CoinGeckoTTL:      l.seconds("CACHE_COINGECKO_SEC", 10*60, 60),
			DolarAPIPerMinute: l.int("LIMIT_DOLARAPI_PER_MIN", 10, 1),
			DolarAPITTL:       l.seconds("CACHE_DOLARAPI_SEC", 15*60, 60),
			ArgDatosPerMinute: l.int("LIMIT_ARGENTINADATOS_PER_MIN", 10, 1),

			HTTPMaxRetries: l.int("HTTP_MAX_RETRIES", 3, 0),
			HTTPBaseDelay:  time.Duration(l.int("HTTP_BASE_DELAY_MS", 400, 50)) * time.Millisecond,
			HTTPMaxDelay:   time.Duration(l.int("HTTP_MAX_DELAY_MS", 4000, 100)) * time.Millisecond,
			HTTPTimeout:    time.Duration(l.int("HTTP_TIMEOUT_MS", 6000, 500)) * time.Millisecond,

			ProviderCallRetention: time.Duration(l.int("PROVIDER_CALL_RETENTION_DAYS", 30, 1)) * 24 * time.Hour,
		},
	}

	switch cfg.Env {
	case Development, Test, Production:
	default:
		l.fail("APP_ENV", "debe ser development, test o production")
	}
	if cfg.DevAuthBypass && cfg.Env != Development {
		l.fail("DEV_AUTH_BYPASS", "solo se permite con APP_ENV=development")
	}
	if cfg.SupabaseJWTSecret != "" && len(cfg.SupabaseJWTSecret) < 32 {
		l.fail("SUPABASE_JWT_SECRET", "debe tener al menos 32 caracteres")
	}
	if cfg.IsProduction() && len(cfg.CORSOrigins) == 0 {
		l.fail("CORS_ORIGINS", "es obligatorio en producción (ej. https://mi-app.vercel.app)")
	}
	for _, o := range cfg.CORSOrigins {
		if u, err := url.Parse(o); err != nil || u.Scheme == "" || u.Host == "" || u.Path != "" {
			l.fail("CORS_ORIGINS", fmt.Sprintf("%q no es un origen válido (esquema://host[:puerto], sin barra final)", o))
		}
	}

	if len(l.errs) > 0 {
		lines := make([]string, len(l.errs))
		for i, e := range l.errs {
			lines[i] = "  - " + e.Error()
		}
		return nil, errors.New("configuración inválida (ver .env.example):\n" + strings.Join(lines, "\n"))
	}
	return cfg, nil
}

// loader acumula errores para reportarlos todos juntos.
type loader struct {
	getenv func(string) string
	errs   []error
}

func (l *loader) fail(key, msg string) {
	l.errs = append(l.errs, fmt.Errorf("%s: %s", key, msg))
}

func (l *loader) optional(key string) string { return strings.TrimSpace(l.getenv(key)) }

func (l *loader) str(key, def string) string {
	if v := l.optional(key); v != "" {
		return v
	}
	return def
}

func (l *loader) required(key string) string {
	v := l.optional(key)
	if v == "" {
		l.fail(key, "falta")
	}
	return v
}

func (l *loader) int(key string, def, minimum int) int {
	raw := l.optional(key)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < minimum {
		l.fail(key, fmt.Sprintf("%q no es un entero válido (mínimo %d)", raw, minimum))
		return def
	}
	return n
}

func (l *loader) seconds(key string, def, minimum int) time.Duration {
	return time.Duration(l.int(key, def, minimum)) * time.Second
}

func (l *loader) url(key string, schemes ...string) string {
	v := l.required(key)
	if v == "" {
		return ""
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" {
		l.fail(key, "no es una URL válida")
		return v
	}
	for _, s := range schemes {
		if u.Scheme == s {
			return v
		}
	}
	l.fail(key, fmt.Sprintf("el esquema debe ser uno de %v", schemes))
	return v
}

func (l *loader) email(key string) string {
	v := strings.ToLower(l.required(key))
	if v == "" {
		return ""
	}
	if a, err := mail.ParseAddress(v); err != nil || a.Address != v {
		l.fail(key, "no es un email válido")
	}
	return v
}

func (l *loader) secret(key string, minLen int) string {
	v := l.required(key)
	if v != "" && len(v) < minLen {
		l.fail(key, fmt.Sprintf("debe tener al menos %d caracteres", minLen))
	}
	return v
}

func (l *loader) list(key string) []string {
	var out []string
	for _, p := range strings.Split(l.optional(key), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
