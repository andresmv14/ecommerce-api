package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"ecommerce-api/internal/auth"
	"ecommerce-api/internal/model"
)

// newAuthService monta el servicio con el coste mínimo de bcrypt: los tests
// no necesitan el coste de producción y con él tardarían segundos.
func newAuthService(t *testing.T, store *fakeStore, admins ...string) *Auth {
	t.Helper()

	hasher, err := auth.NewHasher(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hasher: %v", err)
	}
	tokens := auth.NewManager([]byte("secreto-de-pruebas-con-mas-de-32-bytes"), "test", time.Hour)

	isAdmin := func(email string) bool {
		for _, a := range admins {
			if a == email {
				return true
			}
		}
		return false
	}

	return NewAuth(store, hasher, tokens, isAdmin)
}

func TestRegisterYLogin(t *testing.T) {
	store := newFakeStore()
	svc := newAuthService(t, store)
	ctx := context.Background()

	user, err := svc.Register(ctx, "  Ana@Example.com ", "contrasena123")
	if err != nil {
		t.Fatalf("registro: %v", err)
	}
	if user.Email != "ana@example.com" {
		t.Errorf("email = %q: debería guardarse normalizado", user.Email)
	}
	if user.Role != model.RoleUser {
		t.Errorf("rol = %q, se esperaba user", user.Role)
	}
	if user.PasswordHash == "contrasena123" {
		t.Fatal("la contraseña se guardó en claro")
	}

	creds, err := svc.Login(ctx, "ana@example.com", "contrasena123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if creds.AccessToken == "" || creds.TokenType != "Bearer" {
		t.Errorf("credenciales = %+v", creds)
	}
	if creds.ExpiresIn != int(time.Hour.Seconds()) {
		t.Errorf("expires_in = %d", creds.ExpiresIn)
	}
}

func TestRegisterRechazaDatosInvalidos(t *testing.T) {
	store := newFakeStore()
	svc := newAuthService(t, store)

	tests := []struct {
		name     string
		email    string
		password string
		want     error
	}{
		{name: "email sin arroba", email: "ana", password: "contrasena123", want: model.ErrInvalidEmail},
		{name: "contraseña corta", email: "ana@example.com", password: "corta1", want: model.ErrWeakPassword},
		{name: "contraseña sin números", email: "ana@example.com", password: "solamenteletras", want: model.ErrWeakPassword},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Register(context.Background(), tt.email, tt.password)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, se esperaba %v", err, tt.want)
			}
		})
	}
}

func TestRegisterEmailRepetido(t *testing.T) {
	store := newFakeStore()
	svc := newAuthService(t, store)
	ctx := context.Background()

	if _, err := svc.Register(ctx, "ana@example.com", "contrasena123"); err != nil {
		t.Fatalf("primer registro: %v", err)
	}

	_, err := svc.Register(ctx, "ANA@example.com", "otracontra123")

	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("error = %v, se esperaba ErrEmailTaken", err)
	}
}

func TestLoginCredencialesInvalidas(t *testing.T) {
	store := newFakeStore()
	svc := newAuthService(t, store)
	ctx := context.Background()

	if _, err := svc.Register(ctx, "ana@example.com", "contrasena123"); err != nil {
		t.Fatalf("registro: %v", err)
	}

	tests := []struct {
		name     string
		email    string
		password string
	}{
		{name: "contraseña incorrecta", email: "ana@example.com", password: "equivocada123"},
		{name: "usuario inexistente", email: "otro@example.com", password: "contrasena123"},
		{name: "email mal formado", email: "no-es-un-email", password: "contrasena123"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Login(ctx, tt.email, tt.password)

			if !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("error = %v, se esperaba ErrInvalidCredentials", err)
			}
		})
	}
}

func TestRegisterAsignaRolAdmin(t *testing.T) {
	store := newFakeStore()
	svc := newAuthService(t, store, "jefa@example.com")

	user, err := svc.Register(context.Background(), "jefa@example.com", "contrasena123")
	if err != nil {
		t.Fatalf("registro: %v", err)
	}

	if user.Role != model.RoleAdmin {
		t.Errorf("rol = %q, se esperaba admin", user.Role)
	}
}

func TestProfile(t *testing.T) {
	store := newFakeStore()
	svc := newAuthService(t, store)
	ctx := context.Background()

	user, err := svc.Register(ctx, "ana@example.com", "contrasena123")
	if err != nil {
		t.Fatalf("registro: %v", err)
	}

	got, err := svc.Profile(ctx, user.ID)
	if err != nil {
		t.Fatalf("perfil: %v", err)
	}
	if got.ID != user.ID {
		t.Errorf("id = %d, se esperaba %d", got.ID, user.ID)
	}

	if _, err := svc.Profile(ctx, user.ID+1000); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}
}
