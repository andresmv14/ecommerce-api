package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"ecommerce-api/internal/model"
)

var testSecret = []byte("secreto-de-pruebas-con-mas-de-32-bytes")

func newTestManager() *Manager {
	return NewManager(testSecret, "test", 15*time.Minute)
}

func TestTokenValido(t *testing.T) {
	tm := newTestManager()

	raw, expiresAt, err := tm.NewAccessToken(7, model.RoleAdmin)
	if err != nil {
		t.Fatalf("firmando: %v", err)
	}
	if !expiresAt.After(time.Now()) {
		t.Error("el token nace ya expirado")
	}

	claims, err := tm.Parse(raw)
	if err != nil {
		t.Fatalf("parseando: %v", err)
	}

	userID, err := claims.UserID()
	if err != nil {
		t.Fatalf("subject: %v", err)
	}
	if userID != 7 {
		t.Errorf("user id = %d, se esperaba 7", userID)
	}
	if claims.Role != model.RoleAdmin {
		t.Errorf("rol = %q, se esperaba admin", claims.Role)
	}
}

func TestTokenExpirado(t *testing.T) {
	pasado := time.Now().Add(-2 * time.Hour)
	viejo := newTestManager().WithClock(func() time.Time { return pasado })

	raw, _, err := viejo.NewAccessToken(1, model.RoleUser)
	if err != nil {
		t.Fatalf("firmando: %v", err)
	}

	_, err = newTestManager().Parse(raw)

	if !errors.Is(err, ErrExpired) {
		t.Fatalf("error = %v, se esperaba ErrExpired", err)
	}
}

func TestTokenRechazado(t *testing.T) {
	tm := newTestManager()
	valido, _, err := tm.NewAccessToken(1, model.RoleUser)
	if err != nil {
		t.Fatalf("firmando: %v", err)
	}

	otroSecreto, _, err := NewManager([]byte("otro-secreto-distinto-de-32-bytes-o-mas"), "test", time.Hour).
		NewAccessToken(1, model.RoleUser)
	if err != nil {
		t.Fatalf("firmando con otro secreto: %v", err)
	}

	otroEmisor, _, err := NewManager(testSecret, "otra-api", time.Hour).NewAccessToken(1, model.RoleUser)
	if err != nil {
		t.Fatalf("firmando con otro emisor: %v", err)
	}

	tests := []struct {
		name  string
		token string
	}{
		{name: "vacío", token: ""},
		{name: "no es un jwt", token: "esto.no.es"},
		{name: "firma alterada", token: valido[:len(valido)-3] + "aaa"},
		{name: "firmado con otro secreto", token: otroSecreto},
		{name: "de otro emisor", token: otroEmisor},
		{name: "algoritmo none", token: tokenAlgNone(t)},
		{name: "rol desconocido", token: tokenConRol(t, "superadmin")},
		{name: "subject no numérico", token: tokenConSubject(t, "ana")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tm.Parse(tt.token); !errors.Is(err, ErrInvalid) {
				t.Fatalf("error = %v, se esperaba ErrInvalid", err)
			}
		})
	}
}

func TestPayloadReescritoNoPasa(t *testing.T) {
	tm := newTestManager()
	raw, _, err := tm.NewAccessToken(1, model.RoleUser)
	if err != nil {
		t.Fatalf("firmando: %v", err)
	}

	partes := strings.Split(raw, ".")
	payload, err := base64.RawURLEncoding.DecodeString(partes[1])
	if err != nil {
		t.Fatalf("decodificando payload: %v", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatalf("payload: %v", err)
	}
	claims["role"] = string(model.RoleAdmin)
	modificado, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("serializando: %v", err)
	}
	partes[1] = base64.RawURLEncoding.EncodeToString(modificado)

	if _, err := tm.Parse(strings.Join(partes, ".")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("error = %v, se esperaba ErrInvalid", err)
	}
}

// tokenAlgNone fabrica un token sin firma, el ataque clásico contra
// implementaciones que no fijan el algoritmo esperado.
func tokenAlgNone(t *testing.T) string {
	t.Helper()

	claims := Claims{
		Role: model.RoleAdmin,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "1",
			Issuer:    "test",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("firmando con alg=none: %v", err)
	}
	return raw
}

func tokenConRol(t *testing.T, role string) string {
	t.Helper()
	return firmar(t, Claims{
		Role: model.Role(role),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: "1", Issuer: "test", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	})
}

func tokenConSubject(t *testing.T, subject string) string {
	t.Helper()
	return firmar(t, Claims{
		Role: model.RoleUser,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: subject, Issuer: "test", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	})
}

func firmar(t *testing.T, claims Claims) string {
	t.Helper()

	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(testSecret)
	if err != nil {
		t.Fatalf("firmando: %v", err)
	}
	return raw
}
