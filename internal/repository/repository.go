// Package repository define el contrato de persistencia y lo implementa sobre

package repository

import (
	"context"
	"errors"

	"ecommerce-api/internal/model"
)

var (
	// ErrNotFound indica que la fila buscada no existe.
	ErrNotFound = errors.New("registro no encontrado")
	// ErrEmailTaken indica un alta con un correo ya registrado.
	ErrEmailTaken = errors.New("email ya registrado")
	// ErrSKUTaken indica un producto con un SKU ya usado.
	ErrSKUTaken = errors.New("sku ya registrado")
	// ErrSlugTaken indica una categoría con un slug ya usado.
	ErrSlugTaken = errors.New("slug de categoría ya registrado")
	// ErrDuplicateIdempotencyKey lo devuelve SaveIdempotentResponse cuando otra

	ErrDuplicateIdempotencyKey = errors.New("clave de idempotencia duplicada")
	// ErrInvalidCategory indica una categoría inexistente en un producto.
	ErrInvalidCategory = errors.New("categoría inexistente")
	// ErrOutOfStock lo devuelve AdjustStock cuando el descuento dejaría el

	ErrOutOfStock = errors.New("stock insuficiente")
)

// NewProduct son los datos para dar de alta un producto.
type NewProduct struct {
	SKU         string
	Name        string
	Description string
	PriceCents  int64
	Stock       int
	CategoryID  *int64
	ImageURLs   []string
	Active      bool
}

// ProductPatch describe una edición parcial: los campos nil se dejan como

type ProductPatch struct {
	Name        *string
	Description *string
	PriceCents  *int64
	Stock       *int
	CategoryID  *int64
	ImageURLs   *[]string
	Active      *bool
}

// NewOrderItem es una línea de una orden a punto de crearse, con el precio ya

type NewOrderItem struct {
	ProductID   int64
	ProductName string
	UnitCents   int64
	Quantity    int
}

// NewOrder son los datos para crear una orden completa.
type NewOrder struct {
	UserID int64
	Status model.OrderStatus
	Totals model.Totals
	Items  []NewOrderItem
}

// UserRepository persiste usuarios.
type UserRepository interface {
	CreateUser(ctx context.Context, email, passwordHash string, role model.Role) (model.User, error)
	UserByEmail(ctx context.Context, email string) (model.User, error)
	UserByID(ctx context.Context, id int64) (model.User, error)
}

// CatalogRepository persiste categorías y productos.
type CatalogRepository interface {
	ListCategories(ctx context.Context) ([]model.Category, error)
	CreateCategory(ctx context.Context, slug, name string) (model.Category, error)
	ListProducts(ctx context.Context, filter model.ProductFilter) ([]model.Product, int, error)
	ProductByID(ctx context.Context, id int64) (model.Product, error)
	CreateProduct(ctx context.Context, p NewProduct) (model.Product, error)
	UpdateProduct(ctx context.Context, id int64, patch ProductPatch) (model.Product, error)

	LockProductsForUpdate(ctx context.Context, ids []int64) (map[int64]model.Product, error)

	AdjustStock(ctx context.Context, productID int64, delta int) error
}

// CartRepository persiste el carrito de cada usuario.
type CartRepository interface {
	EnsureCart(ctx context.Context, userID int64) (int64, error)
	CartItems(ctx context.Context, cartID int64) ([]model.CartItem, error)

	AddToCart(ctx context.Context, cartID, productID int64, quantity int) (int, error)
	SetCartItemQuantity(ctx context.Context, cartID, itemID int64, quantity int) (model.CartItem, error)
	DeleteCartItem(ctx context.Context, cartID, itemID int64) error
	ClearCart(ctx context.Context, cartID int64) error
}

// OrderRepository persiste órdenes y sus líneas.
type OrderRepository interface {
	CreateOrder(ctx context.Context, o NewOrder) (model.Order, error)
	OrderByID(ctx context.Context, id int64) (model.Order, error)

	LockOrderForUpdate(ctx context.Context, id int64) (model.Order, error)
	OrdersByUser(ctx context.Context, userID int64, page model.Page) ([]model.Order, int, error)
	UpdateOrderStatus(ctx context.Context, id int64, status model.OrderStatus) error
}

// IdempotencyRepository guarda las respuestas de checkout por clave.
type IdempotencyRepository interface {
	IdempotentResponse(ctx context.Context, userID int64, key string) ([]byte, error)
	SaveIdempotentResponse(ctx context.Context, userID int64, key string, orderID int64, response []byte) error
}

// Querier reúne todas las operaciones de lectura y escritura. Lo implementan

type Querier interface {
	UserRepository
	CatalogRepository
	CartRepository
	OrderRepository
	IdempotencyRepository
}

// Store es el Querier de nivel superior: además sabe abrir transacciones.
type Store interface {
	Querier

	RunInTx(ctx context.Context, fn func(ctx context.Context, q Querier) error) error
}
