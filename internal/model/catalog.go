package model

import "time"

// Category agrupa productos del catálogo. Slug es lo que viaja en el filtro

type Category struct {
	ID   int64  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Product es un artículo del catálogo.

type Product struct {
	ID          int64     `json:"id"`
	SKU         string    `json:"sku"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PriceCents  int64     `json:"price_cents"`
	Stock       int       `json:"stock"`
	CategoryID  *int64    `json:"category_id,omitempty"`
	Category    string    `json:"category,omitempty"`
	ImageURLs   []string  `json:"image_urls"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Page describe el tramo de catálogo pedido. Se resuelve en el service para

type Page struct {
	Number int
	Size   int
}

// Offset traduce la página a la cláusula OFFSET de SQL.
func (p Page) Offset() int { return (p.Number - 1) * p.Size }

// ProductFilter son los criterios de búsqueda del catálogo. Un campo vacío

type ProductFilter struct {
	CategorySlug string
	Query        string
	OnlyActive   bool
	Page         Page
}
