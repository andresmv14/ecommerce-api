package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ecommerce-api/internal/auth"
	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
	"ecommerce-api/internal/service"
)

// Dobles de los servicios: cada método delega en un campo función, así cada
// test define solo el comportamiento que le importa.
type fakeAuth struct {
	register func(ctx context.Context, email, password string) (model.User, error)
	login    func(ctx context.Context, email, password string) (service.Credentials, error)
	profile  func(ctx context.Context, id int64) (model.User, error)
}

func (f fakeAuth) Register(ctx context.Context, email, password string) (model.User, error) {
	return f.register(ctx, email, password)
}

func (f fakeAuth) Login(ctx context.Context, email, password string) (service.Credentials, error) {
	return f.login(ctx, email, password)
}

func (f fakeAuth) Profile(ctx context.Context, id int64) (model.User, error) {
	return f.profile(ctx, id)
}

type fakeCatalog struct {
	list           func(ctx context.Context, q service.ProductQuery) (service.ProductPage, error)
	product        func(ctx context.Context, id int64, includeInactive bool) (model.Product, error)
	createProduct  func(ctx context.Context, p repository.NewProduct) (model.Product, error)
	updateProduct  func(ctx context.Context, id int64, patch repository.ProductPatch) (model.Product, error)
	categories     func(ctx context.Context) ([]model.Category, error)
	createCategory func(ctx context.Context, slug, name string) (model.Category, error)
}

func (f fakeCatalog) ListProducts(ctx context.Context, q service.ProductQuery) (service.ProductPage, error) {
	return f.list(ctx, q)
}

func (f fakeCatalog) Product(ctx context.Context, id int64, includeInactive bool) (model.Product, error) {
	return f.product(ctx, id, includeInactive)
}

func (f fakeCatalog) CreateProduct(ctx context.Context, p repository.NewProduct) (model.Product, error) {
	return f.createProduct(ctx, p)
}

func (f fakeCatalog) UpdateProduct(ctx context.Context, id int64, patch repository.ProductPatch) (model.Product, error) {
	return f.updateProduct(ctx, id, patch)
}

func (f fakeCatalog) Categories(ctx context.Context) ([]model.Category, error) {
	return f.categories(ctx)
}

func (f fakeCatalog) CreateCategory(ctx context.Context, slug, name string) (model.Category, error) {
	return f.createCategory(ctx, slug, name)
}

type fakeCart struct {
	get         func(ctx context.Context, userID int64) (model.Cart, error)
	add         func(ctx context.Context, userID, productID int64, quantity int) (model.Cart, error)
	setQuantity func(ctx context.Context, userID, itemID int64, quantity int) (model.Cart, error)
	remove      func(ctx context.Context, userID, itemID int64) (model.Cart, error)
}

func (f fakeCart) Get(ctx context.Context, userID int64) (model.Cart, error) {
	return f.get(ctx, userID)
}

func (f fakeCart) Add(ctx context.Context, userID, productID int64, quantity int) (model.Cart, error) {
	return f.add(ctx, userID, productID, quantity)
}

func (f fakeCart) SetQuantity(ctx context.Context, userID, itemID int64, quantity int) (model.Cart, error) {
	return f.setQuantity(ctx, userID, itemID, quantity)
}

func (f fakeCart) Remove(ctx context.Context, userID, itemID int64) (model.Cart, error) {
	return f.remove(ctx, userID, itemID)
}

type fakeOrders struct {
	checkout  func(ctx context.Context, userID int64, key string) (model.Order, bool, error)
	list      func(ctx context.Context, userID int64, page, pageSize int) (service.OrderPage, error)
	get       func(ctx context.Context, orderID, requesterID int64, isAdmin bool) (model.Order, error)
	cancel    func(ctx context.Context, orderID, userID int64) (model.Order, error)
	setStatus func(ctx context.Context, orderID int64, next model.OrderStatus) (model.Order, error)
}

func (f fakeOrders) Checkout(ctx context.Context, userID int64, key string) (model.Order, bool, error) {
	return f.checkout(ctx, userID, key)
}

func (f fakeOrders) List(ctx context.Context, userID int64, page, pageSize int) (service.OrderPage, error) {
	return f.list(ctx, userID, page, pageSize)
}

func (f fakeOrders) Get(ctx context.Context, orderID, requesterID int64, isAdmin bool) (model.Order, error) {
	return f.get(ctx, orderID, requesterID, isAdmin)
}

func (f fakeOrders) Cancel(ctx context.Context, orderID, userID int64) (model.Order, error) {
	return f.cancel(ctx, orderID, userID)
}

func (f fakeOrders) SetStatus(ctx context.Context, orderID int64, next model.OrderStatus) (model.Order, error) {
	return f.setStatus(ctx, orderID, next)
}

var testTokens = auth.NewManager([]byte("secreto-de-pruebas-con-mas-de-32-bytes"), "test", time.Hour)

// newTestServer monta el router con los dobles indicados.
func newTestServer(deps Deps) http.Handler {
	deps.Tokens = testTokens
	return New(deps).Routes()
}

func tokenFor(t *testing.T, userID int64, role model.Role) string {
	t.Helper()

	raw, _, err := testTokens.NewAccessToken(userID, role)
	if err != nil {
		t.Fatalf("firmando token: %v", err)
	}
	return raw
}

// do lanza una petición contra el router y devuelve la respuesta grabada.
func do(t *testing.T, h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorResponse {
	t.Helper()

	var resp errorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("respuesta de error ilegible (%q): %v", rec.Body.String(), err)
	}
	return resp
}

func TestCheckoutDevuelve201YLocation(t *testing.T) {
	var gotKey string
	srv := newTestServer(Deps{Orders: fakeOrders{
		checkout: func(_ context.Context, userID int64, key string) (model.Order, bool, error) {
			gotKey = key
			return model.Order{ID: 55, UserID: userID, Status: model.StatusPendiente}, false, nil
		},
	}})

	req := httptest.NewRequest(http.MethodPost, "/checkout", nil)
	req.Header.Set("Authorization", "Bearer "+tokenFor(t, 9, model.RoleUser))
	req.Header.Set("Idempotency-Key", "abc-123")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("estado = %d, se esperaba 201: %s", rec.Code, rec.Body)
	}
	if gotKey != "abc-123" {
		t.Errorf("la cabecera Idempotency-Key no llegó al service: %q", gotKey)
	}
	if loc := rec.Header().Get("Location"); loc != "/orders/55" {
		t.Errorf("Location = %q", loc)
	}
	if rec.Header().Get("Idempotency-Replayed") != "" {
		t.Error("una orden nueva no debe marcarse como repetición")
	}
}

func TestCheckoutRepetidoDevuelve200(t *testing.T) {
	srv := newTestServer(Deps{Orders: fakeOrders{
		checkout: func(_ context.Context, userID int64, _ string) (model.Order, bool, error) {
			return model.Order{ID: 55, UserID: userID}, true, nil
		},
	}})

	rec := do(t, srv, http.MethodPost, "/checkout", "", tokenFor(t, 9, model.RoleUser))

	if rec.Code != http.StatusOK {
		t.Fatalf("estado = %d, se esperaba 200", rec.Code)
	}
	if rec.Header().Get("Idempotency-Replayed") != "true" {
		t.Error("falta la cabecera que marca la repetición")
	}
}

func TestCheckoutSinStockDevuelve409ConDetalle(t *testing.T) {
	srv := newTestServer(Deps{Orders: fakeOrders{
		checkout: func(context.Context, int64, string) (model.Order, bool, error) {
			return model.Order{}, false, &service.StockError{
				ProductID: 3, ProductName: "teclado", Requested: 5, Available: 2,
			}
		},
	}})

	rec := do(t, srv, http.MethodPost, "/checkout", "", tokenFor(t, 9, model.RoleUser))

	if rec.Code != http.StatusConflict {
		t.Fatalf("estado = %d, se esperaba 409", rec.Code)
	}
	resp := decodeError(t, rec)
	if resp.Error.Code != "insufficient_stock" {
		t.Errorf("code = %q", resp.Error.Code)
	}
	details, ok := resp.Error.Details.(map[string]any)
	if !ok {
		t.Fatalf("details = %#v", resp.Error.Details)
	}
	if details["available"] != float64(2) || details["requested"] != float64(5) {
		t.Errorf("detalle = %#v", details)
	}
}

func TestCheckoutSinTokenDevuelve401(t *testing.T) {
	llamado := false
	srv := newTestServer(Deps{Orders: fakeOrders{
		checkout: func(context.Context, int64, string) (model.Order, bool, error) {
			llamado = true
			return model.Order{}, false, nil
		},
	}})

	rec := do(t, srv, http.MethodPost, "/checkout", "", "")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("estado = %d, se esperaba 401", rec.Code)
	}
	if llamado {
		t.Error("el handler protegido no debería ejecutarse sin token")
	}
	if rec.Header().Get("WWW-Authenticate") == "" {
		t.Error("un 401 debe llevar WWW-Authenticate")
	}
}

func TestTransicionInvalidaDevuelve422(t *testing.T) {
	srv := newTestServer(Deps{Orders: fakeOrders{
		setStatus: func(context.Context, int64, model.OrderStatus) (model.Order, error) {
			return model.Order{}, &service.TransitionError{
				From: model.StatusEntregada, To: model.StatusPendiente, Allowed: nil,
			}
		},
	}})

	rec := do(t, srv, http.MethodPatch, "/admin/orders/1/status",
		`{"status":"pendiente"}`, tokenFor(t, 1, model.RoleAdmin))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("estado = %d, se esperaba 422: %s", rec.Code, rec.Body)
	}
	if code := decodeError(t, rec).Error.Code; code != "invalid_transition" {
		t.Errorf("code = %q", code)
	}
}

func TestRutaDeAdminConRolUserDevuelve403(t *testing.T) {
	llamado := false
	srv := newTestServer(Deps{Orders: fakeOrders{
		setStatus: func(context.Context, int64, model.OrderStatus) (model.Order, error) {
			llamado = true
			return model.Order{}, nil
		},
	}})

	rec := do(t, srv, http.MethodPatch, "/admin/orders/1/status",
		`{"status":"pagada"}`, tokenFor(t, 1, model.RoleUser))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("estado = %d, se esperaba 403", rec.Code)
	}
	if llamado {
		t.Error("el handler de admin no debería ejecutarse con rol user")
	}
}

func TestCuerpoJSONInvalido(t *testing.T) {
	srv := newTestServer(Deps{Cart: fakeCart{
		add: func(context.Context, int64, int64, int) (model.Cart, error) {
			return model.Cart{}, nil
		},
	}})
	token := tokenFor(t, 1, model.RoleUser)

	tests := []struct {
		name string
		body string
		code int
	}{
		{name: "json roto", body: `{"product_id":`, code: http.StatusBadRequest},
		{name: "campo desconocido", body: `{"product_id":1,"cantidad":2}`, code: http.StatusBadRequest},
		{name: "dos objetos", body: `{"product_id":1}{"product_id":2}`, code: http.StatusBadRequest},
		{name: "sin product_id", body: `{"quantity":2}`, code: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, srv, http.MethodPost, "/cart/items", tt.body, token)
			if rec.Code != tt.code {
				t.Fatalf("estado = %d, se esperaba %d: %s", rec.Code, tt.code, rec.Body)
			}
		})
	}
}

func TestAgregarAlCarritoAsumeUnaUnidad(t *testing.T) {
	var gotQuantity int
	srv := newTestServer(Deps{Cart: fakeCart{
		add: func(_ context.Context, _, _ int64, quantity int) (model.Cart, error) {
			gotQuantity = quantity
			return model.Cart{}, nil
		},
	}})

	rec := do(t, srv, http.MethodPost, "/cart/items", `{"product_id":3}`, tokenFor(t, 1, model.RoleUser))

	if rec.Code != http.StatusCreated {
		t.Fatalf("estado = %d, se esperaba 201: %s", rec.Code, rec.Body)
	}
	if gotQuantity != 1 {
		t.Errorf("cantidad = %d, se esperaba 1", gotQuantity)
	}
}

func TestCatalogoEsPublicoYPaginado(t *testing.T) {
	var gotQuery service.ProductQuery
	srv := newTestServer(Deps{Catalog: fakeCatalog{
		list: func(_ context.Context, q service.ProductQuery) (service.ProductPage, error) {
			gotQuery = q
			return service.ProductPage{Products: []model.Product{}, Page: q.Page, PageSize: 20}, nil
		},
	}})

	rec := do(t, srv, http.MethodGet, "/products?category=teclados&page=3&page_size=5&q=mecanico", "", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("estado = %d, se esperaba 200", rec.Code)
	}
	if gotQuery.Category != "teclados" || gotQuery.Page != 3 || gotQuery.PageSize != 5 || gotQuery.Search != "mecanico" {
		t.Errorf("filtros = %+v", gotQuery)
	}
	if gotQuery.IncludeInactive {
		t.Error("el catálogo público no debe incluir productos retirados")
	}
}

func TestProductoInexistenteDevuelve404(t *testing.T) {
	srv := newTestServer(Deps{Catalog: fakeCatalog{
		product: func(context.Context, int64, bool) (model.Product, error) {
			return model.Product{}, service.ErrNotFound
		},
	}})

	tests := []struct {
		name string
		path string
	}{
		{name: "id inexistente", path: "/products/999"},
		{name: "id no numérico", path: "/products/abc"},
		{name: "id negativo", path: "/products/-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, srv, http.MethodGet, tt.path, "", "")
			if rec.Code != http.StatusNotFound {
				t.Fatalf("estado = %d, se esperaba 404", rec.Code)
			}
		})
	}
}

func TestErroresDeServicioTraducidos(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code int
		body string
	}{
		{name: "email repetido", err: service.ErrEmailTaken, code: http.StatusConflict, body: "email_taken"},
		{name: "credenciales", err: service.ErrInvalidCredentials, code: http.StatusUnauthorized, body: "invalid_credentials"},
		{name: "email inválido", err: model.ErrInvalidEmail, code: http.StatusBadRequest, body: "invalid_email"},
		{name: "contraseña débil", err: model.ErrWeakPassword, code: http.StatusBadRequest, body: "weak_password"},
		{name: "no encontrado", err: service.ErrNotFound, code: http.StatusNotFound, body: "not_found"},
		{name: "error interno", err: errors.New("la base explotó"), code: http.StatusInternalServerError, body: "internal_error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newTestServer(Deps{Auth: fakeAuth{
				register: func(context.Context, string, string) (model.User, error) {
					return model.User{}, tt.err
				},
			}})

			rec := do(t, srv, http.MethodPost, "/auth/register",
				`{"email":"ana@example.com","password":"contrasena123"}`, "")

			if rec.Code != tt.code {
				t.Fatalf("estado = %d, se esperaba %d", rec.Code, tt.code)
			}
			if code := decodeError(t, rec).Error.Code; code != tt.body {
				t.Errorf("code = %q, se esperaba %q", code, tt.body)
			}
			if tt.code == http.StatusInternalServerError && strings.Contains(rec.Body.String(), "explotó") {
				t.Error("un error interno no debe filtrar su mensaje original")
			}
		})
	}
}

func TestHealth(t *testing.T) {
	sano := newTestServer(Deps{Ping: func(context.Context) error { return nil }})
	if rec := do(t, sano, http.MethodGet, "/health", "", ""); rec.Code != http.StatusOK {
		t.Errorf("estado = %d, se esperaba 200", rec.Code)
	}

	caido := newTestServer(Deps{Ping: func(context.Context) error { return errors.New("sin conexión") }})
	if rec := do(t, caido, http.MethodGet, "/health", "", ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("estado = %d, se esperaba 503", rec.Code)
	}
}

func TestRutasDesconocidas(t *testing.T) {
	srv := newTestServer(Deps{})

	if rec := do(t, srv, http.MethodGet, "/no-existe", "", ""); rec.Code != http.StatusNotFound {
		t.Errorf("ruta inexistente: estado = %d, se esperaba 404", rec.Code)
	}

	if rec := do(t, srv, http.MethodDelete, "/health", "", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("método incorrecto: estado = %d, se esperaba 405", rec.Code)
	}
}
