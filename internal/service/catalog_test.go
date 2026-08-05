package service

import (
	"context"
	"errors"
	"testing"

	"ecommerce-api/internal/repository"
)

func TestCreateProductValidaEntrada(t *testing.T) {
	svc := NewCatalog(newFakeStore())

	valid := repository.NewProduct{SKU: "TEC-1", Name: "Teclado", PriceCents: 1_000, Stock: 3, Active: true}

	tests := []struct {
		name    string
		product repository.NewProduct
	}{
		{name: "sin sku", product: repository.NewProduct{Name: "Teclado", PriceCents: 1}},
		{name: "sin nombre", product: repository.NewProduct{SKU: "TEC-1", PriceCents: 1}},
		{name: "precio negativo", product: repository.NewProduct{SKU: "TEC-1", Name: "Teclado", PriceCents: -1}},
		{name: "stock negativo", product: repository.NewProduct{SKU: "TEC-1", Name: "Teclado", Stock: -1}},
		{
			name:    "imagen con esquema peligroso",
			product: repository.NewProduct{SKU: "TEC-1", Name: "Teclado", ImageURLs: []string{"javascript:alert(1)"}},
		},
		{
			name:    "imagen sin host",
			product: repository.NewProduct{SKU: "TEC-1", Name: "Teclado", ImageURLs: []string{"https://"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.CreateProduct(context.Background(), tt.product)
			if !errors.Is(err, ErrInvalidProduct) {
				t.Fatalf("error = %v, se esperaba ErrInvalidProduct", err)
			}
		})
	}

	if _, err := svc.CreateProduct(context.Background(), valid); err != nil {
		t.Fatalf("el producto válido debería aceptarse: %v", err)
	}
}

func TestCreateProductSKURepetido(t *testing.T) {
	svc := NewCatalog(newFakeStore())
	ctx := context.Background()
	product := repository.NewProduct{SKU: "TEC-1", Name: "Teclado", PriceCents: 1_000, Active: true}

	if _, err := svc.CreateProduct(ctx, product); err != nil {
		t.Fatalf("primer alta: %v", err)
	}

	_, err := svc.CreateProduct(ctx, product)

	if !errors.Is(err, ErrSKUTaken) {
		t.Fatalf("error = %v, se esperaba ErrSKUTaken", err)
	}
}

func TestProductoInactivoNoApareceEnElCatalogoPublico(t *testing.T) {
	store := newFakeStore()
	svc := NewCatalog(store)
	ctx := context.Background()

	product := store.addProduct("descatalogado", 1_000, 1)
	p := store.products[product.ID]
	p.Active = false
	store.products[product.ID] = p

	if _, err := svc.Product(ctx, product.ID, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}
	if _, err := svc.Product(ctx, product.ID, true); err != nil {
		t.Errorf("el admin sí debe verlo: %v", err)
	}

	page, err := svc.ListProducts(ctx, ProductQuery{})
	if err != nil {
		t.Fatalf("listando: %v", err)
	}
	if page.Total != 0 {
		t.Errorf("el catálogo público no debe incluir productos retirados: %+v", page)
	}

	adminPage, err := svc.ListProducts(ctx, ProductQuery{IncludeInactive: true})
	if err != nil {
		t.Fatalf("listando como admin: %v", err)
	}
	if adminPage.Total != 1 {
		t.Errorf("el panel debe verlo: %+v", adminPage)
	}
}

func TestListProductsNormalizaLaPaginacion(t *testing.T) {
	store := newFakeStore()
	svc := NewCatalog(store)
	for i := range 5 {
		store.addProduct(string(rune('a'+i)), 1_000, 1)
	}

	tests := []struct {
		name         string
		query        ProductQuery
		wantPage     int
		wantPageSize int
		wantItems    int
	}{
		{name: "valores por defecto", query: ProductQuery{}, wantPage: 1, wantPageSize: defaultPageSize, wantItems: 5},
		{name: "página negativa", query: ProductQuery{Page: -3}, wantPage: 1, wantPageSize: defaultPageSize, wantItems: 5},
		{name: "tamaño excesivo se recorta", query: ProductQuery{PageSize: 5_000}, wantPage: 1, wantPageSize: maxPageSize, wantItems: 5},
		{name: "segunda página", query: ProductQuery{Page: 2, PageSize: 2}, wantPage: 2, wantPageSize: 2, wantItems: 2},
		{name: "página vacía más allá del final", query: ProductQuery{Page: 99, PageSize: 2}, wantPage: 99, wantPageSize: 2, wantItems: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := svc.ListProducts(context.Background(), tt.query)
			if err != nil {
				t.Fatalf("listando: %v", err)
			}
			if page.Page != tt.wantPage || page.PageSize != tt.wantPageSize {
				t.Errorf("paginación = (%d, %d), se esperaba (%d, %d)",
					page.Page, page.PageSize, tt.wantPage, tt.wantPageSize)
			}
			if len(page.Products) != tt.wantItems {
				t.Errorf("productos = %d, se esperaban %d", len(page.Products), tt.wantItems)
			}
			if page.Total != 5 {
				t.Errorf("total = %d, se esperaba 5", page.Total)
			}
		})
	}
}

func TestCreateCategoryValidaElSlug(t *testing.T) {
	svc := NewCatalog(newFakeStore())
	ctx := context.Background()

	for _, slug := range []string{"Con Mayúsculas", "con espacios", "acentuada-ñ", "-guion-inicial", ""} {
		if _, err := svc.CreateCategory(ctx, slug, "Nombre"); !errors.Is(err, ErrInvalidProduct) {
			t.Errorf("slug %q: error = %v, se esperaba ErrInvalidProduct", slug, err)
		}
	}

	category, err := svc.CreateCategory(ctx, "  Perifericos-Gamer ", "Periféricos gamer")
	if err != nil {
		t.Fatalf("alta válida: %v", err)
	}
	if category.Slug != "perifericos-gamer" {
		t.Errorf("slug = %q: debería normalizarse", category.Slug)
	}

	if _, err := svc.CreateCategory(ctx, "perifericos-gamer", "Otro"); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("error = %v, se esperaba ErrSlugTaken", err)
	}
}

func TestUpdateProduct(t *testing.T) {
	store := newFakeStore()
	svc := NewCatalog(store)
	ctx := context.Background()
	product := store.addProduct("teclado", 1_000, 5)

	nuevoPrecio := int64(2_500)
	updated, err := svc.UpdateProduct(ctx, product.ID, repository.ProductPatch{PriceCents: &nuevoPrecio})
	if err != nil {
		t.Fatalf("editando: %v", err)
	}
	if updated.PriceCents != 2_500 {
		t.Errorf("precio = %d, se esperaba 2500", updated.PriceCents)
	}

	if updated.Stock != 5 || updated.Name != "teclado" {
		t.Errorf("el PATCH arrastró otros campos: %+v", updated)
	}

	negativo := int64(-1)
	if _, err := svc.UpdateProduct(ctx, product.ID, repository.ProductPatch{PriceCents: &negativo}); !errors.Is(err, ErrInvalidProduct) {
		t.Errorf("error = %v, se esperaba ErrInvalidProduct", err)
	}
	if _, err := svc.UpdateProduct(ctx, 9999, repository.ProductPatch{PriceCents: &nuevoPrecio}); !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, se esperaba ErrNotFound", err)
	}
}
