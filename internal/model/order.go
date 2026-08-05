package model

import "time"

// OrderStatus es el estado de una orden. Los valores son los que se guardan en

type OrderStatus string

const (
	StatusPendiente OrderStatus = "pendiente"
	StatusPagada    OrderStatus = "pagada"
	StatusEnviada   OrderStatus = "enviada"
	StatusEntregada OrderStatus = "entregada"
	StatusCancelada OrderStatus = "cancelada"
)

var transitions = map[OrderStatus][]OrderStatus{
	StatusPendiente: {StatusPagada, StatusCancelada},
	StatusPagada:    {StatusEnviada, StatusCancelada},
	StatusEnviada:   {StatusEntregada},
	StatusEntregada: {},
	StatusCancelada: {},
}

// Valid indica si el estado es uno de los conocidos.
func (s OrderStatus) Valid() bool {
	_, ok := transitions[s]
	return ok
}

// CanTransitionTo dice si el paso de un estado a otro es legal. Volver al

func (s OrderStatus) CanTransitionTo(next OrderStatus) bool {
	for _, allowed := range transitions[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// NextStates devuelve los estados alcanzables desde s, para poder incluirlos

func (s OrderStatus) NextStates() []OrderStatus {
	allowed := transitions[s]
	out := make([]OrderStatus, len(allowed))
	copy(out, allowed)
	return out
}

// RestoresStock indica si pasar a este estado devuelve unidades al inventario.

func (s OrderStatus) RestoresStock() bool { return s == StatusCancelada }

// OrderItem es una línea de una orden. Copia nombre y precio del producto en

type OrderItem struct {
	ID          int64  `json:"id"`
	ProductID   int64  `json:"product_id"`
	ProductName string `json:"product_name"`
	UnitCents   int64  `json:"unit_price_cents"`
	Quantity    int    `json:"quantity"`
	LineCents   int64  `json:"line_total_cents"`
}

// Order es una orden de compra con su desglose y sus líneas.
type Order struct {
	ID        int64       `json:"id"`
	UserID    int64       `json:"user_id"`
	Status    OrderStatus `json:"status"`
	Totals    Totals      `json:"totals"`
	Items     []OrderItem `json:"items"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}
