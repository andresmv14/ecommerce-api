package model

import "time"

// CartItem es una línea del carrito. Guarda solo la cantidad: el precio se lee

type CartItem struct {
	ID          int64     `json:"id"`
	ProductID   int64     `json:"product_id"`
	ProductName string    `json:"product_name"`
	UnitCents   int64     `json:"unit_price_cents"`
	Quantity    int       `json:"quantity"`
	Stock       int       `json:"stock"`
	LineCents   int64     `json:"line_total_cents"`
	AddedAt     time.Time `json:"added_at"`
}

// Cart es el carrito de un usuario con sus totales ya calculados.
type Cart struct {
	ID     int64      `json:"id"`
	UserID int64      `json:"user_id"`
	Items  []CartItem `json:"items"`
	Totals Totals     `json:"totals"`
}

// MaxQuantityPerItem acota la cantidad por línea. Sin tope, un cliente podría

const MaxQuantityPerItem = 100
