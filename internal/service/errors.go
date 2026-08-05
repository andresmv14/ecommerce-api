package service

import (
	"errors"
	"fmt"

	"ecommerce-api/internal/model"
)

var (
	// ErrEmailTaken indica un registro con un correo ya existente.
	ErrEmailTaken = errors.New("email ya registrado")
	// ErrInvalidCredentials es el único error del login: correo inexistente y

	ErrInvalidCredentials = errors.New("credenciales inválidas")
	// ErrNotFound cubre cualquier recurso inexistente o ajeno al solicitante.
	ErrNotFound = errors.New("recurso no encontrado")
	// ErrEmptyCart impide cerrar una compra sin artículos.
	ErrEmptyCart = errors.New("el carrito está vacío")
	// ErrInsufficientStock indica que no hay unidades suficientes.
	ErrInsufficientStock = errors.New("stock insuficiente")
	// ErrProductUnavailable indica un producto retirado del catálogo.
	ErrProductUnavailable = errors.New("producto no disponible")
	// ErrInvalidTransition indica un cambio de estado que la máquina de

	ErrInvalidTransition = errors.New("transición de estado inválida")
	// ErrInvalidQuantity indica una cantidad fuera de rango.
	ErrInvalidQuantity = errors.New("cantidad inválida")
	// ErrInvalidProduct indica datos de producto inválidos al crearlo o editarlo.
	ErrInvalidProduct = errors.New("datos de producto inválidos")
	// ErrSKUTaken indica un SKU ya usado por otro producto.
	ErrSKUTaken = errors.New("sku ya registrado")
	// ErrSlugTaken indica un slug de categoría ya usado.
	ErrSlugTaken = errors.New("slug de categoría ya registrado")
	// ErrInvalidIdempotencyKey indica una clave de idempotencia mal formada.
	ErrInvalidIdempotencyKey = errors.New("clave de idempotencia inválida")
)

// StockError detalla qué producto se quedó corto y por cuánto. El cliente

type StockError struct {
	ProductID   int64
	ProductName string
	Requested   int
	Available   int
}

func (e *StockError) Error() string {
	return fmt.Sprintf("stock insuficiente de %q: pedidas %d, disponibles %d",
		e.ProductName, e.Requested, e.Available)
}

// Unwrap permite tratarlo con errors.Is(err, ErrInsufficientStock) allí donde

func (e *StockError) Unwrap() error { return ErrInsufficientStock }

// TransitionError describe una transición de estado rechazada.
type TransitionError struct {
	From    model.OrderStatus
	To      model.OrderStatus
	Allowed []model.OrderStatus
}

func (e *TransitionError) Error() string {
	if len(e.Allowed) == 0 {
		return fmt.Sprintf("una orden %q ya no puede cambiar de estado", e.From)
	}
	return fmt.Sprintf("no se puede pasar de %q a %q; desde %q solo se admite %v",
		e.From, e.To, e.From, e.Allowed)
}

// Unwrap conecta con ErrInvalidTransition, que es lo que el handler traduce a 422.
func (e *TransitionError) Unwrap() error { return ErrInvalidTransition }
