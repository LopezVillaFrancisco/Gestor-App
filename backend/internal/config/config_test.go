package config

import (
	"strings"
	"testing"
)

func validEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL":      "postgres://user:pass@localhost:5432/finance",
		"SUPABASE_URL":      "https://abc.supabase.co/",
		"ALLOWED_EMAIL":     "Yo@Example.com",
		"CRON_SECRET":       strings.Repeat("x", 32),
		"FINNHUB_API_KEY":   "finnhub-test-key",
		"COINGECKO_API_KEY": "coingecko-test-key",
	}
}

func load(env map[string]string) (*Config, error) {
	return Load(func(k string) string { return env[k] })
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := load(validEnv())
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if cfg.Env != Development || cfg.Port != 8080 {
		t.Errorf("defaults: env=%q port=%d", cfg.Env, cfg.Port)
	}
	if cfg.AllowedEmail != "yo@example.com" {
		t.Errorf("el email debería normalizarse a minúsculas, quedó %q", cfg.AllowedEmail)
	}
	if cfg.SupabaseURL != "https://abc.supabase.co" {
		t.Errorf("la URL de Supabase no debería terminar en barra: %q", cfg.SupabaseURL)
	}
	if cfg.Limits.ReadsPerMinute != 120 || cfg.Limits.AIPerDay != 100 {
		t.Errorf("límites por defecto incorrectos: %+v", cfg.Limits)
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	_, err := load(map[string]string{"PORT": "abc", "CRON_SECRET": "corto"})
	if err == nil {
		t.Fatal("se esperaba error")
	}
	for _, key := range []string{"PORT", "DATABASE_URL", "SUPABASE_URL", "ALLOWED_EMAIL", "CRON_SECRET"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("el error debería mencionar %s:\n%v", key, err)
		}
	}
}

func TestLoadValidation(t *testing.T) {
	tests := []struct {
		name    string
		set     map[string]string
		wantErr string
	}{
		{"bypass prohibido fuera de desarrollo", map[string]string{"APP_ENV": "production", "DEV_AUTH_BYPASS": "1", "CORS_ORIGINS": "https://a.app"}, "DEV_AUTH_BYPASS"},
		{"CORS obligatorio en producción", map[string]string{"APP_ENV": "production"}, "CORS_ORIGINS"},
		{"origen CORS con barra final", map[string]string{"CORS_ORIGINS": "https://a.app/"}, "CORS_ORIGINS"},
		{"entorno desconocido", map[string]string{"APP_ENV": "staging"}, "APP_ENV"},
		{"esquema de base inválido", map[string]string{"DATABASE_URL": "mysql://localhost/db"}, "DATABASE_URL"},
		{"secreto JWT corto", map[string]string{"SUPABASE_JWT_SECRET": "corto"}, "SUPABASE_JWT_SECRET"},
		{"límite menor al mínimo", map[string]string{"LIMIT_READS_PER_MIN": "0"}, "LIMIT_READS_PER_MIN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			for k, v := range tt.set {
				env[k] = v
			}
			_, err := load(env)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("se esperaba un error sobre %s, se obtuvo: %v", tt.wantErr, err)
			}
		})
	}
}

func TestLoadCORSList(t *testing.T) {
	env := validEnv()
	env["CORS_ORIGINS"] = " https://a.app , http://localhost:5173,,"
	cfg, err := load(env)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.CORSOrigins) != 2 || cfg.CORSOrigins[1] != "http://localhost:5173" {
		t.Errorf("orígenes mal parseados: %q", cfg.CORSOrigins)
	}
}
