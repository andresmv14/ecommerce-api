// Package handler expone la API HTTP: rutas, decodificación de peticiones y

package handler

import (
	"context"
	"net/http"

	"ecommerce-api/internal/auth"
	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
	"ecommerce-api/internal/service"
)

// AuthService son los casos de uso de autenticación que necesita la API.
type AuthService interface {
	Register(ctx context.Context, email, password string) (model.User, error)
	Login(ctx context.Context, email, password string) (service.Credentials, error)
	Profile(ctx context.Context, id int64) (model.User, error)
}

// CatalogService son los casos de uso del catálogo.
type CatalogService interface {
	ListProducts(ctx context.Context, q service.ProductQuery) (service.ProductPage, error)
	Product(ctx context.Context, id int64, includeInactive bool) (model.Product, error)
	CreateProduct(ctx context.Context, p repository.NewProduct) (model.Product, error)
	UpdateProduct(ctx context.Context, id int64, patch repository.ProductPatch) (model.Product, error)
	Categories(ctx context.Context) ([]model.Category, error)
	CreateCategory(ctx context.Context, slug, name string) (model.Category, error)
}

// CartService son los casos de uso del carrito.
type CartService interface {
	Get(ctx context.Context, userID int64) (model.Cart, error)
	Add(ctx context.Context, userID, productID int64, quantity int) (model.Cart, error)
	SetQuantity(ctx context.Context, userID, itemID int64, quantity int) (model.Cart, error)
	Remove(ctx context.Context, userID, itemID int64) (model.Cart, error)
}

// OrderService son los casos de uso de checkout e historial.
type OrderService interface {
	Checkout(ctx context.Context, userID int64, idempotencyKey string) (model.Order, bool, error)
	List(ctx context.Context, userID int64, page, pageSize int) (service.OrderPage, error)
	Get(ctx context.Context, orderID, requesterID int64, isAdmin bool) (model.Order, error)
	Cancel(ctx context.Context, orderID, userID int64) (model.Order, error)
	SetStatus(ctx context.Context, orderID int64, next model.OrderStatus) (model.Order, error)
}

// Deps son las dependencias del servidor HTTP. Son interfaces y no structs

type Deps struct {
	Auth    AuthService
	Catalog CatalogService
	Cart    CartService
	Orders  OrderService
	Tokens  *auth.Manager

	Ping func(ctx context.Context) error
}

// Server agrupa las dependencias de los handlers.
type Server struct {
	deps Deps
}

// New construye el servidor HTTP.
func New(deps Deps) *Server { return &Server{deps: deps} }

// Routes devuelve el handler con todas las rutas registradas.

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	requireAuth := authenticate(s.deps.Tokens)
	requireAdmin := requireRole(model.RoleAdmin)

	mux.HandleFunc("GET /health", s.handleHealth)

	mux.HandleFunc("POST /auth/register", s.handleRegister)
	mux.HandleFunc("POST /auth/login", s.handleLogin)
	mux.Handle("GET /me", chain(http.HandlerFunc(s.handleMe), requireAuth))

	mux.HandleFunc("GET /categories", s.handleListCategories)
	mux.HandleFunc("GET /products", s.handleListProducts)
	mux.HandleFunc("GET /products/{id}", s.handleGetProduct)

	mux.Handle("GET /cart", chain(http.HandlerFunc(s.handleGetCart), requireAuth))
	mux.Handle("POST /cart/items", chain(http.HandlerFunc(s.handleAddCartItem), requireAuth))
	mux.Handle("PATCH /cart/items/{id}", chain(http.HandlerFunc(s.handleUpdateCartItem), requireAuth))
	mux.Handle("DELETE /cart/items/{id}", chain(http.HandlerFunc(s.handleDeleteCartItem), requireAuth))

	mux.Handle("POST /checkout", chain(http.HandlerFunc(s.handleCheckout), requireAuth))
	mux.Handle("GET /orders", chain(http.HandlerFunc(s.handleListOrders), requireAuth))
	mux.Handle("GET /orders/{id}", chain(http.HandlerFunc(s.handleGetOrder), requireAuth))
	mux.Handle("POST /orders/{id}/cancel", chain(http.HandlerFunc(s.handleCancelOrder), requireAuth))

	mux.Handle("POST /admin/categories", chain(http.HandlerFunc(s.handleCreateCategory), requireAuth, requireAdmin))
	mux.Handle("POST /admin/products", chain(http.HandlerFunc(s.handleCreateProduct), requireAuth, requireAdmin))
	mux.Handle("PATCH /admin/products/{id}", chain(http.HandlerFunc(s.handleUpdateProduct), requireAuth, requireAdmin))
	mux.Handle("GET /admin/products", chain(http.HandlerFunc(s.handleListProductsAdmin), requireAuth, requireAdmin))
	mux.Handle("PATCH /admin/orders/{id}/status", chain(http.HandlerFunc(s.handleUpdateOrderStatus), requireAuth, requireAdmin))

	return chain(mux, recoverPanic, logRequests)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if s.deps.Ping != nil {
		if err := s.deps.Ping(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "database_unavailable", "la base de datos no responde")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
