package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"ecommerce-api/internal/model"
)

const productColumns = `p.id, p.sku, p.name, p.description, p.price_cents, p.stock,
	p.category_id, COALESCE(c.name, ''), p.image_urls, p.active, p.created_at, p.updated_at`

// ListCategories devuelve todas las categorías ordenadas por nombre.
func (q *queries) ListCategories(ctx context.Context) ([]model.Category, error) {
	rows, err := q.db.Query(ctx, "SELECT id, slug, name FROM categories ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("listando categorías: %w", err)
	}
	defer rows.Close()

	categories := []model.Category{}
	for rows.Next() {
		var c model.Category
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name); err != nil {
			return nil, fmt.Errorf("leyendo categoría: %w", err)
		}
		categories = append(categories, c)
	}
	return categories, rows.Err()
}

// CreateCategory da de alta una categoría.
func (q *queries) CreateCategory(ctx context.Context, slug, name string) (model.Category, error) {
	var c model.Category
	err := q.db.QueryRow(ctx,
		"INSERT INTO categories (slug, name) VALUES ($1, $2) RETURNING id, slug, name",
		slug, name).Scan(&c.ID, &c.Slug, &c.Name)
	if err != nil {
		if pgErrorCode(err) == sqlStateUniqueViolation {
			return model.Category{}, ErrSlugTaken
		}
		return model.Category{}, fmt.Errorf("insertando categoría: %w", err)
	}
	return c, nil
}

// ListProducts devuelve una página del catálogo y el total de coincidencias.
//
// COUNT(*) OVER() calcula el total en la misma pasada que la página: dos
// consultas separadas podrían ver estados distintos si alguien inserta entre
// una y otra, y la paginación se volvería inconsistente.
func (q *queries) ListProducts(ctx context.Context, filter model.ProductFilter) ([]model.Product, int, error) {
	rows, err := q.db.Query(ctx, `
		SELECT `+productColumns+`, COUNT(*) OVER() AS total
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE ($1::text = '' OR c.slug = $1::text)
		  AND ($2::text = '' OR p.name ILIKE '%' || $2::text || '%')
		  AND (NOT $3::boolean OR p.active)
		ORDER BY p.id
		LIMIT $4 OFFSET $5`,
		filter.CategorySlug, filter.Query, filter.OnlyActive, filter.Page.Size, filter.Page.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("listando productos: %w", err)
	}
	defer rows.Close()

	products := []model.Product{}
	total := 0
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.Description, &p.PriceCents, &p.Stock,
			&p.CategoryID, &p.Category, &p.ImageURLs, &p.Active, &p.CreatedAt, &p.UpdatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("leyendo producto: %w", err)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("recorriendo productos: %w", err)
	}
	return products, total, nil
}

// ProductByID devuelve un producto con el nombre de su categoría.
func (q *queries) ProductByID(ctx context.Context, id int64) (model.Product, error) {
	row := q.db.QueryRow(ctx, `
		SELECT `+productColumns+`
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.id = $1`, id)

	p, err := scanProduct(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Product{}, ErrNotFound
	}
	if err != nil {
		return model.Product{}, fmt.Errorf("buscando producto: %w", err)
	}
	return p, nil
}

// CreateProduct da de alta un producto del catálogo.
func (q *queries) CreateProduct(ctx context.Context, p NewProduct) (model.Product, error) {
	images := p.ImageURLs
	if images == nil {
		images = []string{}
	}

	var id int64
	err := q.db.QueryRow(ctx, `
		INSERT INTO products (sku, name, description, price_cents, stock, category_id, image_urls, active)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`,
		p.SKU, p.Name, p.Description, p.PriceCents, p.Stock, p.CategoryID, images, p.Active).Scan(&id)
	if err != nil {
		switch pgErrorCode(err) {
		case sqlStateUniqueViolation:
			return model.Product{}, ErrSKUTaken
		case sqlStateForeignKeyViolation:
			return model.Product{}, ErrInvalidCategory
		}
		return model.Product{}, fmt.Errorf("insertando producto: %w", err)
	}

	return q.ProductByID(ctx, id)
}

// UpdateProduct aplica una edición parcial. COALESCE deja intactas las
// columnas cuyo parámetro llega NULL, así que un PATCH con un solo campo no
// arrastra los demás.
func (q *queries) UpdateProduct(ctx context.Context, id int64, patch ProductPatch) (model.Product, error) {
	var images []string
	if patch.ImageURLs != nil {
		images = *patch.ImageURLs
		if images == nil {
			images = []string{}
		}
	}

	tag, err := q.db.Exec(ctx, `
		UPDATE products SET
			name        = COALESCE($2::text, name),
			description = COALESCE($3::text, description),
			price_cents = COALESCE($4::bigint, price_cents),
			stock       = COALESCE($5::integer, stock),
			category_id = COALESCE($6::bigint, category_id),
			image_urls  = COALESCE($7::text[], image_urls),
			active      = COALESCE($8::boolean, active),
			updated_at  = now()
		WHERE id = $1`,
		id, patch.Name, patch.Description, patch.PriceCents, patch.Stock, patch.CategoryID, images, patch.Active)
	if err != nil {
		if pgErrorCode(err) == sqlStateForeignKeyViolation {
			return model.Product{}, ErrInvalidCategory
		}
		return model.Product{}, fmt.Errorf("actualizando producto: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.Product{}, ErrNotFound
	}

	return q.ProductByID(ctx, id)
}

// LockProductsForUpdate bloquea las filas de los productos indicados hasta el
// final de la transacción.
//
// El ORDER BY id no es cosmético: PostgreSQL toma los bloqueos en el orden en
// que el plan entrega las filas, así que ordenando siempre por el mismo
// criterio dos checkouts que compartan productos los bloquean en el mismo
// orden y no pueden quedarse en deadlock esperándose mutuamente.
func (q *queries) LockProductsForUpdate(ctx context.Context, ids []int64) (map[int64]model.Product, error) {
	rows, err := q.db.Query(ctx, `
		SELECT id, sku, name, description, price_cents, stock, category_id, image_urls, active, created_at, updated_at
		FROM products
		WHERE id = ANY($1::bigint[])
		ORDER BY id
		FOR UPDATE`, ids)
	if err != nil {
		return nil, fmt.Errorf("bloqueando productos: %w", err)
	}
	defer rows.Close()

	locked := make(map[int64]model.Product, len(ids))
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.Description, &p.PriceCents, &p.Stock,
			&p.CategoryID, &p.ImageURLs, &p.Active, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, fmt.Errorf("leyendo producto bloqueado: %w", err)
		}
		locked[p.ID] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorriendo productos bloqueados: %w", err)
	}
	return locked, nil
}

// AdjustStock suma delta al inventario. Si el resultado fuera negativo salta
// el CHECK (stock >= 0) de la tabla y se devuelve ErrOutOfStock: la base
// impide el sobreventa aunque la validación previa fallara.
func (q *queries) AdjustStock(ctx context.Context, productID int64, delta int) error {
	tag, err := q.db.Exec(ctx,
		"UPDATE products SET stock = stock + $2, updated_at = now() WHERE id = $1",
		productID, delta)
	if err != nil {
		if pgErrorCode(err) == sqlStateCheckViolation {
			return fmt.Errorf("%w: producto %d", ErrOutOfStock, productID)
		}
		return fmt.Errorf("ajustando stock: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func scanProduct(row pgx.Row) (model.Product, error) {
	var p model.Product
	err := row.Scan(&p.ID, &p.SKU, &p.Name, &p.Description, &p.PriceCents, &p.Stock,
		&p.CategoryID, &p.Category, &p.ImageURLs, &p.Active, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}
