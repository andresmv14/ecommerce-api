package auth

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// Hasher envuelve bcrypt con el coste configurado.
type Hasher struct {
	cost int

	dummy []byte
}

// NewHasher construye el Hasher. Falla solo si el coste es inválido, lo que

func NewHasher(cost int) (*Hasher, error) {
	dummy, err := bcrypt.GenerateFromPassword([]byte("contraseña-señuelo-no-usada"), cost)
	if err != nil {
		return nil, fmt.Errorf("preparando hash señuelo: %w", err)
	}
	return &Hasher{cost: cost, dummy: dummy}, nil
}

// Hash devuelve el hash bcrypt de una contraseña en claro.
func (h *Hasher) Hash(password string) (string, error) {
	sum, err := bcrypt.GenerateFromPassword([]byte(password), h.cost)
	if err != nil {
		return "", fmt.Errorf("hasheando contraseña: %w", err)
	}
	return string(sum), nil
}

// Compare indica si la contraseña corresponde al hash guardado.
func (h *Hasher) Compare(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// CompareDummy gasta el mismo tiempo que Compare sin verificar nada. Se llama

func (h *Hasher) CompareDummy(password string) {
	bcrypt.CompareHashAndPassword(h.dummy, []byte(password))
}
