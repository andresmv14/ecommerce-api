package model

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "minúsculas y recorte", input: "  Ana@Example.COM ", want: "ana@example.com"},
		{name: "vacío", input: "   ", wantErr: true},
		{name: "sin arroba", input: "ana.example.com", wantErr: true},
		{name: "sin punto en el dominio", input: "ana@localhost", wantErr: true},
		{name: "con nombre delante", input: "Ana <ana@example.com>", wantErr: true},
		{name: "demasiado largo", input: strings.Repeat("a", 250) + "@example.com", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeEmail(tt.input)
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidEmail) {
					t.Fatalf("error = %v, se esperaba ErrInvalidEmail", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if got != tt.want {
				t.Errorf("email = %q, se esperaba %q", got, tt.want)
			}
		})
	}
}

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{name: "válida", password: "contrasena123"},
		{name: "corta", password: "abc123", wantErr: true},
		{name: "sin dígitos", password: "solamenteletras", wantErr: true},
		{name: "sin letras", password: "12345678901", wantErr: true},
		{name: "más de 72 bytes", password: strings.Repeat("a1", 40), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePassword(tt.password)
			if tt.wantErr && !errors.Is(err, ErrWeakPassword) {
				t.Fatalf("error = %v, se esperaba ErrWeakPassword", err)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
		})
	}
}

func TestRoleValid(t *testing.T) {
	if !RoleUser.Valid() || !RoleAdmin.Valid() {
		t.Error("los roles conocidos deben ser válidos")
	}
	if Role("superadmin").Valid() {
		t.Error("un rol inventado no puede ser válido")
	}
}
