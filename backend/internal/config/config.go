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
