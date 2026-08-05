package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
	"ecommerce-api/internal/service"
)

// newRequest y serve permiten armar peticiones con cabeceras a medida, que es
// lo único que el atajo do no cubre.
func newRequest(method, path, body string) *http.Request {
	return httptest.NewRequest(method, path, strings.NewReader(body))
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestRutasDelCarrito(t *testing.T) {
	cart := model.Cart{ID: 1, UserID: 7, Items: []model.CartItem{{ID: 3, ProductID: 2, Quantity: 1}}}
	var gotQuantity int
	var gotItemID int64

	srv := newTestServer(Deps{Cart: fakeCart{
		get: func(context.Context, int64) (model.Cart, error) { return cart, nil },
		setQuantity: func(_ context.Context, _, itemID int64, quantity int) (model.Cart, error) {
			gotItemID, gotQuantity = itemID, quantity
			return cart, nil
		},
		remove: func(_ context.Context, _, itemID int64) (model.Cart, error) {
			gotItemID = itemID
			return model.Cart{}, nil
		},
	}})
	token := tokenFor(t, 7, model.RoleUser)

	if rec := do(t, srv, http.MethodGet, "/cart", "", token); rec.Code != http.StatusOK {
		t.Errorf("GET /cart = %d", rec.Code)
	}

	rec := do(t, srv, http.MethodPatch, "/cart/items/3", `{"quantity":4}`, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH = %d: %s", rec.Code, rec.Body)
	}
	if gotItemID != 3 || gotQuantity != 4 {
		t.Errorf("item = %d, cantidad = %d", gotItemID, gotQuantity)
	}

	if rec := do(t, srv, http.MethodPatch, "/cart/items/3", `{}`, token); rec.Code != http.StatusBadRequest {
		t.Errorf("PATCH sin quantity = %d, se esperaba 400", rec.Code)
	}

	if rec := do(t, srv, http.MethodDelete, "/cart/items/3", "", token); rec.Code != http.StatusOK {
		t.Errorf("DELETE = %d", rec.Code)
	}
}

func TestRutasDeOrdenes(t *testing.T) {
	order := model.Order{ID: 12, UserID: 7, Status: model.StatusPendiente}
	var gotAdmin bool

	srv := newTestServer(Deps{Orders: fakeOrders{
		list: func(_ context.Context, _ int64, page, pageSize int) (service.OrderPage, error) {
			return service.OrderPage{Orders: []model.Order{order}, Page: page, PageSize: pageSize, Total: 1}, nil
		},
		get: func(_ context.Context, _, _ int64, isAdmin bool) (model.Order, error) {
			gotAdmin = isAdmin
			return order, nil
		},
		cancel: func(context.Context, int64, int64) (model.Order, error) {
			cancelada := order
			cancelada.Status = model.StatusCancelada
			return cancelada, nil
		},
	}})

	rec := do(t, srv, http.MethodGet, "/orders?page=2&page_size=5", "", tokenFor(t, 7, model.RoleUser))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /orders = %d", rec.Code)
	}
	var page service.OrderPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("respuesta ilegible: %v", err)
	}
	if page.Page != 2 || page.PageSize != 5 {
		t.Errorf("paginación = %+v", page)
	}

	if rec := do(t, srv, http.MethodGet, "/orders/12", "", tokenFor(t, 7, model.RoleUser)); rec.Code != http.StatusOK {
		t.Errorf("GET /orders/12 = %d", rec.Code)
	}
	if gotAdmin {
		t.Error("un usuario normal no debe llegar al service marcado como admin")
	}
	if rec := do(t, srv, http.MethodGet, "/orders/12", "", tokenFor(t, 1, model.RoleAdmin)); rec.Code != http.StatusOK {
		t.Errorf("GET /orders/12 como admin = %d", rec.Code)
	}
	if !gotAdmin {
		t.Error("el rol admin debe llegar al service")
	}

	rec = do(t, srv, http.MethodPost, "/orders/12/cancel", "", tokenFor(t, 7, model.RoleUser))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST cancel = %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), string(model.StatusCancelada)) {
		t.Errorf("la respuesta debería traer la orden cancelada: %s", rec.Body)
	}
}

func TestRutasDeAdminDelCatalogo(t *testing.T) {
	var gotProduct repository.NewProduct
	var gotPatch repository.ProductPatch
	var gotIncludeInactive bool

	srv := newTestServer(Deps{Catalog: fakeCatalog{
		createProduct: func(_ context.Context, p repository.NewProduct) (model.Product, error) {
			gotProduct = p
			return model.Product{ID: 9, SKU: p.SKU, Name: p.Name, Active: p.Active}, nil
		},
		updateProduct: func(_ context.Context, id int64, patch repository.ProductPatch) (model.Product, error) {
			gotPatch = patch
			return model.Product{ID: id}, nil
		},
		list: func(_ context.Context, q service.ProductQuery) (service.ProductPage, error) {
			gotIncludeInactive = q.IncludeInactive
			return service.ProductPage{Products: []model.Product{}}, nil
		},
		categories: func(context.Context) ([]model.Category, error) {
			return []model.Category{{ID: 1, Slug: "teclados", Name: "Teclados"}}, nil
		},
		createCategory: func(_ context.Context, slug, name string) (model.Category, error) {
			return model.Category{ID: 2, Slug: slug, Name: name}, nil
		},
	}})
	admin := tokenFor(t, 1, model.RoleAdmin)

	rec := do(t, srv, http.MethodPost, "/admin/products",
		`{"sku":"TEC-1","name":"Teclado","price_cents":19900,"stock":5,"image_urls":["https://cdn.example.com/a.jpg"]}`, admin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /admin/products = %d: %s", rec.Code, rec.Body)
	}

	if !gotProduct.Active || gotProduct.SKU != "TEC-1" || len(gotProduct.ImageURLs) != 1 {
		t.Errorf("producto = %+v", gotProduct)
	}
	if loc := rec.Header().Get("Location"); loc != "/products/9" {
		t.Errorf("Location = %q", loc)
	}

	inactivo := `{"active":false,"sku":"TEC-2","name":"Retirado"}`
	if rec := do(t, srv, http.MethodPost, "/admin/products", inactivo, admin); rec.Code != http.StatusCreated {
		t.Fatalf("POST inactivo = %d: %s", rec.Code, rec.Body)
	}
	if gotProduct.Active {
		t.Error("active:false debe respetarse")
	}

	rec = do(t, srv, http.MethodPatch, "/admin/products/9", `{"price_cents":25000}`, admin)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH = %d: %s", rec.Code, rec.Body)
	}
	if gotPatch.PriceCents == nil || *gotPatch.PriceCents != 25_000 {
		t.Errorf("patch = %+v", gotPatch)
	}

	if gotPatch.Name != nil || gotPatch.Stock != nil || gotPatch.Active != nil {
		t.Errorf("el patch inventó campos: %+v", gotPatch)
	}

	if rec := do(t, srv, http.MethodGet, "/admin/products", "", admin); rec.Code != http.StatusOK {
		t.Errorf("GET /admin/products = %d", rec.Code)
	}
	if !gotIncludeInactive {
		t.Error("el listado de admin debe incluir los productos retirados")
	}

	if rec := do(t, srv, http.MethodGet, "/categories", "", ""); rec.Code != http.StatusOK {
		t.Errorf("GET /categories = %d", rec.Code)
	}
	rec = do(t, srv, http.MethodPost, "/admin/categories", `{"slug":"mouses","name":"Mouses"}`, admin)
	if rec.Code != http.StatusCreated {
		t.Errorf("POST /admin/categories = %d: %s", rec.Code, rec.Body)
	}
}

func TestRutasDeAutenticacion(t *testing.T) {
	user := model.User{ID: 7, Email: "ana@example.com", Role: model.RoleUser, PasswordHash: "no-debe-salir"}

	srv := newTestServer(Deps{Auth: fakeAuth{
		register: func(context.Context, string, string) (model.User, error) { return user, nil },
		login: func(context.Context, string, string) (service.Credentials, error) {
			return service.Credentials{AccessToken: "token", TokenType: "Bearer", ExpiresIn: 3600, User: user}, nil
		},
		profile: func(context.Context, int64) (model.User, error) { return user, nil },
	}})

	rec := do(t, srv, http.MethodPost, "/auth/register",
		`{"email":"ana@example.com","password":"contrasena123"}`, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("registro = %d: %s", rec.Code, rec.Body)
	}

	if strings.Contains(rec.Body.String(), "no-debe-salir") {
		t.Error("la respuesta filtra el hash de la contraseña")
	}

	if rec := do(t, srv, http.MethodPost, "/auth/login", `{"email":"ana@example.com","password":"x"}`, ""); rec.Code != http.StatusOK {
		t.Errorf("login = %d", rec.Code)
	}

	rec = do(t, srv, http.MethodGet, "/me", "", tokenFor(t, 7, model.RoleUser))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /me = %d", rec.Code)
	}
	if rec := do(t, srv, http.MethodGet, "/me", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /me sin token = %d, se esperaba 401", rec.Code)
	}
}

func TestContenidoNoJSONYCuerpoEnorme(t *testing.T) {
	srv := newTestServer(Deps{Auth: fakeAuth{
		register: func(context.Context, string, string) (model.User, error) { return model.User{}, nil },
	}})

	req := newRequest(http.MethodPost, "/auth/register", `{"email":"a@b.com","password":"contrasena123"}`)
	req.Header.Set("Content-Type", "text/plain")
	rec := serve(srv, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("estado = %d, se esperaba 415", rec.Code)
	}

	enorme := `{"email":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	if rec := do(t, srv, http.MethodPost, "/auth/register", enorme, ""); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("estado = %d, se esperaba 413", rec.Code)
	}
}

func TestPanicEnUnHandlerNoTumbaElServidor(t *testing.T) {
	srv := newTestServer(Deps{Auth: fakeAuth{
		register: func(context.Context, string, string) (model.User, error) {
			panic("algo se rompió muy adentro")
		},
	}})

	rec := do(t, srv, http.MethodPost, "/auth/register",
		`{"email":"ana@example.com","password":"contrasena123"}`, "")

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("estado = %d, se esperaba 500", rec.Code)
	}

	if strings.Contains(rec.Body.String(), "se rompió") {
		t.Error("la respuesta filtra el detalle del panic")
	}
}
