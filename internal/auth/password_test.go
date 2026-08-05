package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHasher(t *testing.T) {
	h, err := NewHasher(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hasher: %v", err)
	}

	hash, err := h.Hash("contrasena123")
	if err != nil {
		t.Fatalf("hasheando: %v", err)
	}
	if hash == "contrasena123" {
		t.Fatal("el hash es la contraseña en claro")
	}

	if !h.Compare(hash, "contrasena123") {
		t.Error("la contraseña correcta debería validar")
	}
	if h.Compare(hash, "otra-contrasena") {
		t.Error("una contraseña incorrecta no debe validar")
	}

	otro, err := h.Hash("contrasena123")
	if err != nil {
		t.Fatalf("hasheando de nuevo: %v", err)
	}

	if otro == hash {
		t.Error("dos hashes de la misma contraseña no deberían ser iguales")
	}

	if h.Compare("no-es-un-hash", "contrasena123") {
		t.Error("un hash mal formado no puede validar")
	}
}

func TestNewHasherRechazaCosteInvalido(t *testing.T) {
	if _, err := NewHasher(bcrypt.MaxCost + 1); err == nil {
		t.Fatal("un coste fuera de rango debería fallar al construir, no en el primer login")
	}
}

func TestCompareDummyNoValidaNada(t *testing.T) {
	h, err := NewHasher(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hasher: %v", err)
	}

	h.CompareDummy("cualquier-cosa")
}
