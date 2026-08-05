package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"ecommerce-api/internal/model"
)

// Estos tests comprueban el SQL contra un PostgreSQL real. Sin
// TEST_DATABASE_URL se saltan, para que el repo pase `go test ./...` en una
// máquina sin base de datos.
func newTestStore(t *testing.T) *Postgres {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no está definida: se omite el test de integración")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	store, err := Open(ctx, dsn, 5)
	if err != nil {
		t.Fatalf("conectando: %v", err)
	}
	t.Cleanup(store.Close)

	if err := Migrate(ctx, store); err != nil {
		t.Fatalf("migrando: %v", err)
	}
	if _, err := store.pool.Exec(ctx, `TRUNCATE idempotency_keys, order_items, orders,
		cart_items, carts, products, categories, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("limpiando: %v", err)
	}

	return store
}

func TestMigrateEsIdempotente(t *testing.T) {
	store := newTestStore(t)

	if err := Migrate(context.Background(), store); err != nil {
		t.Fatalf("segunda migración: %v", err)
	}
}

func TestUsuarios(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	user, err := store.CreateUser(ctx, "ana@example.com", "hash", model.RoleAdmin)
	if err != nil {
		t.Fatalf("creando usuario: %v", err)
	}
	if user.ID == 0 || user.Role != model.RoleAdmin || user.CreatedAt.IsZero() {
		t.Errorf("usuario = %+v", user)
	}

	if _, err := store.CreateUser(ctx, "ana@example.com", "hash", model.RoleUser); !errors.Is(err, ErrEmailTaken) {
		t.Errorf("error = %v, se esperaba ErrEmailTaken", err)
	}

	byEmail, err := store.UserByEmail(ctx, "ana@example.com")
	if err != nil || byEmail.ID != user.ID {
		t.Errorf("UserByEmail = (%+v, %v)", byEmail, err)
	}
	byID, err := store.UserByID(ctx, user.ID)
	if err != nil || byID.Email != user.Email {
		t.Errorf("UserByID = (%+v, %v)", byID, err)
	}

	if _, err := store.UserByEmail(ctx, "nadie@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}
	if _, err := store.UserByID(ctx, 99_999); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}
}

func TestCatalogo(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	categoria, err := store.CreateCategory(ctx, "teclados", "Teclados")
	if err != nil {
		t.Fatalf("creando categoría: %v", err)
	}
	if _, err := store.CreateCategory(ctx, "teclados", "Otro"); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("error = %v, se esperaba ErrSlugTaken", err)
	}

	teclado, err := store.CreateProduct(ctx, NewProduct{
		SKU: "TEC-1", Name: "Teclado mecánico", Description: "switches azules",
		PriceCents: 199_900, Stock: 4, CategoryID: &categoria.ID,
		ImageURLs: []string{"https://cdn.example.com/tec-1.jpg"}, Active: true,
	})
	if err != nil {
		t.Fatalf("creando producto: %v", err)
	}
	if teclado.Category != "Teclados" || len(teclado.ImageURLs) != 1 {
		t.Errorf("producto = %+v", teclado)
	}

	if _, err := store.CreateProduct(ctx, NewProduct{SKU: "TEC-1", Name: "Repetido"}); !errors.Is(err, ErrSKUTaken) {
		t.Errorf("error = %v, se esperaba ErrSKUTaken", err)
	}
	inexistente := int64(9_999)
	if _, err := store.CreateProduct(ctx, NewProduct{SKU: "X-1", Name: "Sin categoría válida", CategoryID: &inexistente}); !errors.Is(err, ErrInvalidCategory) {
		t.Errorf("error = %v, se esperaba ErrInvalidCategory", err)
	}

	if _, err := store.CreateProduct(ctx, NewProduct{SKU: "MOU-1", Name: "Mouse gamer", PriceCents: 49_900, Stock: 10, Active: true}); err != nil {
		t.Fatalf("creando mouse: %v", err)
	}
	if _, err := store.CreateProduct(ctx, NewProduct{SKU: "OLD-1", Name: "Descatalogado", PriceCents: 1, Stock: 1, Active: false}); err != nil {
		t.Fatalf("creando producto inactivo: %v", err)
	}

	page := model.Page{Number: 1, Size: 10}
	tests := []struct {
		name   string
		filter model.ProductFilter
		want   int
	}{
		{name: "solo activos", filter: model.ProductFilter{OnlyActive: true, Page: page}, want: 2},
		{name: "incluyendo inactivos", filter: model.ProductFilter{Page: page}, want: 3},
		{name: "por categoría", filter: model.ProductFilter{CategorySlug: "teclados", OnlyActive: true, Page: page}, want: 1},
		{name: "por categoría inexistente", filter: model.ProductFilter{CategorySlug: "sillas", Page: page}, want: 0},
		{name: "por texto sin distinguir mayúsculas", filter: model.ProductFilter{Query: "GAMER", Page: page}, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			products, total, err := store.ListProducts(ctx, tt.filter)
			if err != nil {
				t.Fatalf("listando: %v", err)
			}
			if total != tt.want || len(products) != tt.want {
				t.Errorf("resultados = %d (total %d), se esperaban %d", len(products), total, tt.want)
			}
		})
	}

	primera, total, err := store.ListProducts(ctx, model.ProductFilter{Page: model.Page{Number: 1, Size: 2}})
	if err != nil {
		t.Fatalf("primera página: %v", err)
	}
	if len(primera) != 2 || total != 3 {
		t.Errorf("primera página = %d elementos, total %d", len(primera), total)
	}
	segunda, total, err := store.ListProducts(ctx, model.ProductFilter{Page: model.Page{Number: 2, Size: 2}})
	if err != nil {
		t.Fatalf("segunda página: %v", err)
	}
	if len(segunda) != 1 || total != 3 {
		t.Errorf("segunda página = %d elementos, total %d", len(segunda), total)
	}

	nombre := "Teclado mecánico retroiluminado"
	actualizado, err := store.UpdateProduct(ctx, teclado.ID, ProductPatch{Name: &nombre})
	if err != nil {
		t.Fatalf("editando: %v", err)
	}
	if actualizado.Name != nombre {
		t.Errorf("nombre = %q", actualizado.Name)
	}

	if actualizado.PriceCents != 199_900 || actualizado.Stock != 4 || len(actualizado.ImageURLs) != 1 {
		t.Errorf("el PATCH pisó campos que no venía a tocar: %+v", actualizado)
	}
	if _, err := store.UpdateProduct(ctx, 99_999, ProductPatch{Name: &nombre}); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}

	if err := store.AdjustStock(ctx, teclado.ID, -2); err != nil {
		t.Fatalf("descontando stock: %v", err)
	}

	if err := store.AdjustStock(ctx, teclado.ID, -99); !errors.Is(err, ErrOutOfStock) {
		t.Errorf("error = %v, se esperaba ErrOutOfStock", err)
	}
	if err := store.AdjustStock(ctx, 99_999, -1); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}

	categorias, err := store.ListCategories(ctx)
	if err != nil || len(categorias) != 1 {
		t.Errorf("categorías = (%+v, %v)", categorias, err)
	}
	if _, err := store.ProductByID(ctx, 99_999); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}
}

func TestCarrito(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	user, err := store.CreateUser(ctx, "ana@example.com", "hash", model.RoleUser)
	if err != nil {
		t.Fatalf("creando usuario: %v", err)
	}
	product, err := store.CreateProduct(ctx, NewProduct{SKU: "TEC-1", Name: "Teclado", PriceCents: 1_000, Stock: 9, Active: true})
	if err != nil {
		t.Fatalf("creando producto: %v", err)
	}

	cartID, err := store.EnsureCart(ctx, user.ID)
	if err != nil {
		t.Fatalf("creando carrito: %v", err)
	}

	again, err := store.EnsureCart(ctx, user.ID)
	if err != nil || again != cartID {
		t.Fatalf("EnsureCart = (%d, %v), se esperaba %d", again, err, cartID)
	}

	if _, err := store.AddToCart(ctx, cartID, product.ID, 2); err != nil {
		t.Fatalf("agregando: %v", err)
	}
	total, err := store.AddToCart(ctx, cartID, product.ID, 3)
	if err != nil {
		t.Fatalf("agregando de nuevo: %v", err)
	}
	if total != 5 {
		t.Errorf("cantidad acumulada = %d, se esperaba 5", total)
	}

	items, err := store.CartItems(ctx, cartID)
	if err != nil {
		t.Fatalf("leyendo carrito: %v", err)
	}
	if len(items) != 1 || items[0].LineCents != 5_000 || items[0].Stock != 9 {
		t.Fatalf("líneas = %+v", items)
	}

	updated, err := store.SetCartItemQuantity(ctx, cartID, items[0].ID, 1)
	if err != nil {
		t.Fatalf("cambiando cantidad: %v", err)
	}
	if updated.Quantity != 1 || updated.LineCents != 1_000 {
		t.Errorf("línea = %+v", updated)
	}

	if _, err := store.SetCartItemQuantity(ctx, cartID+1_000, items[0].ID, 4); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}

	if err := store.DeleteCartItem(ctx, cartID, items[0].ID); err != nil {
		t.Fatalf("borrando línea: %v", err)
	}
	if err := store.DeleteCartItem(ctx, cartID, items[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}

	if _, err := store.AddToCart(ctx, cartID, product.ID, 1); err != nil {
		t.Fatalf("agregando tras borrar: %v", err)
	}
	if err := store.ClearCart(ctx, cartID); err != nil {
		t.Fatalf("vaciando: %v", err)
	}
	items, err = store.CartItems(ctx, cartID)
	if err != nil || len(items) != 0 {
		t.Errorf("carrito tras vaciar = (%+v, %v)", items, err)
	}
}

func TestOrdenes(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	user, err := store.CreateUser(ctx, "ana@example.com", "hash", model.RoleUser)
	if err != nil {
		t.Fatalf("creando usuario: %v", err)
	}
	product, err := store.CreateProduct(ctx, NewProduct{SKU: "TEC-1", Name: "Teclado", PriceCents: 10_000, Stock: 20, Active: true})
	if err != nil {
		t.Fatalf("creando producto: %v", err)
	}

	totals := model.Totals{SubtotalCents: 20_000, TaxCents: 3_200, ShippingCents: 9_900, TotalCents: 33_100}
	totals.Total = model.FormatCents(totals.TotalCents)

	var creadas []model.Order
	for range 3 {
		order, err := store.CreateOrder(ctx, NewOrder{
			UserID: user.ID, Status: model.StatusPendiente, Totals: totals,
			Items: []NewOrderItem{{ProductID: product.ID, ProductName: "Teclado", UnitCents: 10_000, Quantity: 2}},
		})
		if err != nil {
			t.Fatalf("creando orden: %v", err)
		}
		creadas = append(creadas, order)
	}

	first := creadas[0]
	if first.Totals != totals || len(first.Items) != 1 || first.Items[0].LineCents != 20_000 {
		t.Errorf("orden = %+v", first)
	}

	stored, err := store.OrderByID(ctx, first.ID)
	if err != nil {
		t.Fatalf("leyendo orden: %v", err)
	}
	if len(stored.Items) != 1 || stored.Items[0].ProductName != "Teclado" {
		t.Errorf("líneas = %+v", stored.Items)
	}

	page, total, err := store.OrdersByUser(ctx, user.ID, model.Page{Number: 1, Size: 2})
	if err != nil {
		t.Fatalf("historial: %v", err)
	}
	if total != 3 || len(page) != 2 {
		t.Fatalf("historial = %d de %d", len(page), total)
	}

	if page[0].ID != creadas[2].ID || len(page[0].Items) != 1 {
		t.Errorf("primera orden del historial = %+v", page[0])
	}

	if err := store.UpdateOrderStatus(ctx, first.ID, model.StatusPagada); err != nil {
		t.Fatalf("cambiando estado: %v", err)
	}
	reloaded, err := store.OrderByID(ctx, first.ID)
	if err != nil {
		t.Fatalf("releyendo: %v", err)
	}
	if reloaded.Status != model.StatusPagada {
		t.Errorf("estado = %q", reloaded.Status)
	}
	if !reloaded.UpdatedAt.After(first.UpdatedAt) {
		t.Error("updated_at debería avanzar al cambiar el estado")
	}

	if err := store.UpdateOrderStatus(ctx, 99_999, model.StatusPagada); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}
	if _, err := store.OrderByID(ctx, 99_999); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}
}

func TestIdempotencia(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	user, err := store.CreateUser(ctx, "ana@example.com", "hash", model.RoleUser)
	if err != nil {
		t.Fatalf("creando usuario: %v", err)
	}
	order, err := store.CreateOrder(ctx, NewOrder{UserID: user.ID, Status: model.StatusPendiente})
	if err != nil {
		t.Fatalf("creando orden: %v", err)
	}

	if _, err := store.IdempotentResponse(ctx, user.ID, "clave"); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}

	payload := []byte(`{"id":1,"status":"pendiente"}`)
	if err := store.SaveIdempotentResponse(ctx, user.ID, "clave", order.ID, payload); err != nil {
		t.Fatalf("guardando: %v", err)
	}

	got, err := store.IdempotentResponse(ctx, user.ID, "clave")
	if err != nil {
		t.Fatalf("leyendo: %v", err)
	}
	// JSONB normaliza el formato al guardar, así que se compara el contenido y
	// no los bytes: lo que importa es que el service pueda deserializarlo.
	var guardado map[string]any
	if err := json.Unmarshal(got, &guardado); err != nil {
		t.Fatalf("respuesta ilegible (%s): %v", got, err)
	}
	if guardado["id"] != float64(1) || guardado["status"] != "pendiente" {
		t.Errorf("respuesta = %s", got)
	}

	if err := store.SaveIdempotentResponse(ctx, user.ID, "clave", order.ID, payload); !errors.Is(err, ErrDuplicateIdempotencyKey) {
		t.Errorf("error = %v, se esperaba ErrDuplicateIdempotencyKey", err)
	}
}

func TestRunInTxDeshaceLosCambios(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()

	product, err := store.CreateProduct(ctx, NewProduct{SKU: "TEC-1", Name: "Teclado", PriceCents: 1_000, Stock: 5, Active: true})
	if err != nil {
		t.Fatalf("creando producto: %v", err)
	}

	fallo := errors.New("algo salió mal a mitad")
	err = store.RunInTx(ctx, func(ctx context.Context, q Querier) error {
		if err := q.AdjustStock(ctx, product.ID, -3); err != nil {
			return err
		}
		return fallo
	})

	if !errors.Is(err, fallo) {
		t.Fatalf("error = %v, se esperaba el propio de fn", err)
	}

	after, err := store.ProductByID(ctx, product.ID)
	if err != nil {
		t.Fatalf("releyendo producto: %v", err)
	}
	if after.Stock != 5 {
		t.Errorf("stock = %d: el rollback debería haber deshecho el descuento", after.Stock)
	}
}
