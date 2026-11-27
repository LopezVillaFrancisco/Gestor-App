// Package auth verifica los access tokens que emite Supabase Auth.
//
// El login lo hace la SPA directo contra Supabase; la API solo recibe el JWT en el header
// Authorization y lo valida localmente con las claves públicas del proyecto (JWKS), sin llamar a
// Supabase en cada request. Como la app es personal, además del token válido se exige que el email
// sea el autorizado (ALLOWED_EMAIL).
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"

	"github.com/LopezVillaFrancisco/finance-tracker-go/backend/internal/httpx"
)

// User es el usuario autenticado de la request.
type User struct {
	ID    string
	Email string
}

var (
	// ErrInvalidToken: token ausente, mal firmado, vencido o de otro proyecto.
	ErrInvalidToken = errors.New("token inválido")
	// ErrForbidden: token válido, pero de un usuario no autorizado.
	ErrForbidden = errors.New("usuario no autorizado")
)

// Verifier valida tokens. Es una interfaz para poder reemplazarlo en tests de handlers.
type Verifier interface {
	Verify(ctx context.Context, token string) (User, error)
}

// Options configura el verificador de Supabase.
type Options struct {
	// SupabaseURL es https://<ref>.supabase.co (sin barra final).
	SupabaseURL string
	// AllowedEmail es el único email autorizado (en minúsculas).
	AllowedEmail string
	// HS256Secret es opcional: el "JWT secret" legacy, para proyectos que no migraron a claves asimétricas.
	HS256Secret string
	// Keyfunc reemplaza al JWKS remoto (tests). Si es nil se usa el endpoint JWKS del proyecto.
	Keyfunc jwt.Keyfunc
}

// SupabaseVerifier valida JWT de Supabase Auth.
type SupabaseVerifier struct {
	parser       *jwt.Parser
	keyfunc      jwt.Keyfunc
	allowedEmail string
}

// claims son los campos del access token de Supabase que usa la API.
type claims struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	jwt.RegisteredClaims
}

// NewSupabaseVerifier crea el verificador. Con JWKS remoto, las claves se descargan y se refrescan
// en segundo plano hasta que se cancele ctx.
func NewSupabaseVerifier(ctx context.Context, opts Options) (*SupabaseVerifier, error) {
	if opts.SupabaseURL == "" || opts.AllowedEmail == "" {
		return nil, errors.New("auth: faltan SupabaseURL o AllowedEmail")
	}

	remote := opts.Keyfunc
	if remote == nil {
		jwks, err := keyfunc.NewDefaultCtx(ctx, []string{opts.SupabaseURL + "/auth/v1/.well-known/jwks.json"})
		if err != nil {
			return nil, fmt.Errorf("auth: JWKS: %w", err)
		}
		remote = jwks.Keyfunc
	}

	// Supabase firma con ES256 (claves nuevas) o RS256; HS256 solo si se configuró el secreto legacy.
	methods := []string{"ES256", "RS256"}
	if opts.HS256Secret != "" {
		methods = append(methods, "HS256")
	}
	secret := []byte(opts.HS256Secret)

	kf := func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); ok {
			// El parser ya rechazó HS256 si no está habilitado: acá solo llega con secreto configurado.
			return secret, nil
		}
		return remote(t)
	}

	return &SupabaseVerifier{
		parser: jwt.NewParser(
			jwt.WithValidMethods(methods),
			jwt.WithIssuer(opts.SupabaseURL+"/auth/v1"),
			jwt.WithAudience("authenticated"),
			jwt.WithExpirationRequired(),
			jwt.WithLeeway(30*time.Second),
		),
		keyfunc:      kf,
		allowedEmail: strings.ToLower(opts.AllowedEmail),
	}, nil
}

// Verify valida firma, issuer, audiencia y vencimiento, y que el usuario sea el autorizado.
func (v *SupabaseVerifier) Verify(_ context.Context, token string) (User, error) {
	var c claims
	if _, err := v.parser.ParseWithClaims(token, &c, v.keyfunc); err != nil {
		return User{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	if c.Subject == "" || c.Role != "authenticated" {
		return User{}, fmt.Errorf("%w: sin sub o rol inesperado", ErrInvalidToken)
	}
	email := strings.ToLower(c.Email)
	if email == "" || email != v.allowedEmail {
		return User{}, ErrForbidden
	}
	return User{ID: c.Subject, Email: email}, nil
}

type ctxKey struct{}

// WithUser guarda el usuario en el contexto.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// UserFrom devuelve el usuario autenticado, si lo hay.
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// MustUser devuelve el usuario o hace panic. Solo para handlers montados detrás de Require.
func MustUser(ctx context.Context) User {
	u, ok := UserFrom(ctx)
	if !ok {
		panic("auth: handler sin middleware de autenticación")
	}
	return u
}

// Require exige un Bearer token válido. Responde 401 si falta o es inválido y 403 si el usuario no
// está autorizado.
func Require(v Verifier) httpx.Middleware {
	return func(next http.Handler) http.Handler {
		return httpx.HandlerFunc(func(w http.ResponseWriter, r *http.Request) error {
			token, ok := bearerToken(r)
			if !ok {
				return httpx.Unauthorized("Iniciá sesión para continuar.")
			}
			u, err := v.Verify(r.Context(), token)
			switch {
			case errors.Is(err, ErrForbidden):
				return httpx.Forbidden("Tu usuario no tiene acceso a esta app.")
			case err != nil:
				return httpx.Unauthorized("Tu sesión venció o no es válida. Volvé a iniciar sesión.")
			}
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
			return nil
		})
	}
}

// DevBypass autentica todas las requests como un usuario fijo. Solo para desarrollo local sin
// Supabase: config.Load impide activarlo fuera de APP_ENV=development.
func DevBypass(email string) httpx.Middleware {
	u := User{ID: "00000000-0000-0000-0000-000000000000", Email: email}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
		})
	}
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}
