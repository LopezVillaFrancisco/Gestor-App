package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const allowed = "yo@example.com"

// fakeSupabase levanta un servidor con el endpoint JWKS, como el de un proyecto real.
type fakeSupabase struct {
	url string
	key *ecdsa.PrivateKey
}

func newFakeSupabase(t *testing.T) *fakeSupabase {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := key.PublicKey.ECDH()
	if err != nil {
		t.Fatal(err)
	}
	raw := pub.Bytes() // 0x04 || X (32 bytes) || Y (32 bytes)
	b64 := base64.RawURLEncoding.EncodeToString
	jwks, _ := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "kid": "k1",
		"x": b64(raw[1:33]), "y": b64(raw[33:]),
	}}})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(jwks)
	}))
	t.Cleanup(srv.Close)
	return &fakeSupabase{url: srv.URL, key: key}
}

func (f *fakeSupabase) token(t *testing.T, mutate func(jwt.MapClaims)) string {
	t.Helper()
	c := jwt.MapClaims{
		"sub":   "user-1",
		"email": "Yo@Example.com",
		"role":  "authenticated",
		"aud":   "authenticated",
		"iss":   f.url + "/auth/v1",
		"exp":   time.Now().Add(time.Hour).Unix(),
	}
	if mutate != nil {
		mutate(c)
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, c)
	tok.Header["kid"] = "k1"
	s, err := tok.SignedString(f.key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newVerifier(t *testing.T, f *fakeSupabase, hsSecret string) *SupabaseVerifier {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	v, err := NewSupabaseVerifier(ctx, Options{SupabaseURL: f.url, AllowedEmail: allowed, HS256Secret: hsSecret})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVerify(t *testing.T) {
	f := newFakeSupabase(t)
	v := newVerifier(t, f, "")
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	tests := []struct {
		name    string
		token   string
		wantErr error
	}{
		{"válido", f.token(t, nil), nil},
		{"vencido", f.token(t, func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }), ErrInvalidToken},
		{"sin vencimiento", f.token(t, func(c jwt.MapClaims) { delete(c, "exp") }), ErrInvalidToken},
		{"otro proyecto", f.token(t, func(c jwt.MapClaims) { c["iss"] = "https://otro.supabase.co/auth/v1" }), ErrInvalidToken},
		{"audiencia anon", f.token(t, func(c jwt.MapClaims) { c["aud"] = "anon" }), ErrInvalidToken},
		{"rol anon", f.token(t, func(c jwt.MapClaims) { c["role"] = "anon" }), ErrInvalidToken},
		{"email no autorizado", f.token(t, func(c jwt.MapClaims) { c["email"] = "otro@example.com" }), ErrForbidden},
		{"sin email", f.token(t, func(c jwt.MapClaims) { delete(c, "email") }), ErrForbidden},
		{"basura", "no-es-un-jwt", ErrInvalidToken},
		{"firmado con otra clave", func() string {
			tok := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
				"sub": "x", "email": allowed, "role": "authenticated", "aud": "authenticated",
				"iss": f.url + "/auth/v1", "exp": time.Now().Add(time.Hour).Unix(),
			})
			tok.Header["kid"] = "k1"
			s, _ := tok.SignedString(other)
			return s
		}(), ErrInvalidToken},
		{"HS256 sin secreto configurado", hsToken(t, f.url, "un-secreto-cualquiera-de-32-caracteres!!"), ErrInvalidToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := v.Verify(context.Background(), tt.token)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("error inesperado: %v", err)
				}
				if u.ID != "user-1" || u.Email != allowed {
					t.Errorf("usuario = %+v", u)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, se esperaba %v", err, tt.wantErr)
			}
		})
	}
}

func hsToken(t *testing.T, issuer, secret string) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub": "user-1", "email": allowed, "role": "authenticated", "aud": "authenticated",
		"iss": issuer + "/auth/v1", "exp": time.Now().Add(time.Hour).Unix(),
	})
	s, err := tok.SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerifyLegacyHS256(t *testing.T) {
	f := newFakeSupabase(t)
	secret := "un-secreto-cualquiera-de-32-caracteres!!"
	v := newVerifier(t, f, secret)

	if _, err := v.Verify(context.Background(), hsToken(t, f.url, secret)); err != nil {
		t.Fatalf("HS256 con el secreto correcto debería validar: %v", err)
	}
	if _, err := v.Verify(context.Background(), hsToken(t, f.url, strings.Repeat("z", 40))); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("HS256 con otro secreto debería fallar: %v", err)
	}
	// Con HS256 habilitado, ES256 sigue funcionando.
	if _, err := v.Verify(context.Background(), f.token(t, nil)); err != nil {
		t.Fatalf("ES256 debería seguir validando: %v", err)
	}
}

func TestRequireMiddleware(t *testing.T) {
	f := newFakeSupabase(t)
	v := newVerifier(t, f, "")

	h := Require(v)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(MustUser(r.Context()).Email))
	}))

	tests := []struct {
		name       string
		header     string
		wantStatus int
	}{
		{"sin header", "", http.StatusUnauthorized},
		{"esquema incorrecto", "Basic abc", http.StatusUnauthorized},
		{"token inválido", "Bearer xyz", http.StatusUnauthorized},
		{"usuario no autorizado", "Bearer " + f.token(t, func(c jwt.MapClaims) { c["email"] = "otro@x.com" }), http.StatusForbidden},
		{"válido", "bearer " + f.token(t, nil), http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
			if tt.header != "" {
				r.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, se esperaba %d (%s)", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantStatus == http.StatusOK && rec.Body.String() != allowed {
				t.Errorf("el handler no recibió el usuario: %q", rec.Body)
			}
		})
	}
}
