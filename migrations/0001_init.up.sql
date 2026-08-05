CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    email         TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    role          TEXT        NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin')),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE categories (
    id   BIGSERIAL PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL
);

-- Los importes van en centavos (BIGINT). NUMERIC serviría, pero obligaría a
-- decidir el redondeo en cada operación; con enteros el redondeo es explícito
-- y ocurre en un solo lugar del código.
CREATE TABLE products (
    id          BIGSERIAL PRIMARY KEY,
    sku         TEXT        NOT NULL UNIQUE,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    price_cents BIGINT      NOT NULL CHECK (price_cents >= 0),
    -- El CHECK es la garantía final de que el inventario nunca queda negativo,
    -- pase lo que pase con la lógica de la aplicación.
    stock       INTEGER     NOT NULL CHECK (stock >= 0),
    category_id BIGINT      REFERENCES categories (id) ON DELETE SET NULL,
    image_urls  TEXT[]      NOT NULL DEFAULT '{}',
    active      BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX products_category_idx ON products (category_id) WHERE active;

-- Un carrito abierto por usuario: el UNIQUE permite crearlo con
-- INSERT ... ON CONFLICT DO NOTHING sin carreras entre peticiones paralelas.
CREATE TABLE carts (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT      NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- UNIQUE (cart_id, product_id): agregar dos veces el mismo producto suma
-- cantidades en la línea existente en vez de duplicarla.
CREATE TABLE cart_items (
    id         BIGSERIAL PRIMARY KEY,
    cart_id    BIGINT      NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    product_id BIGINT      NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    quantity   INTEGER     NOT NULL CHECK (quantity > 0),
    added_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (cart_id, product_id)
);

CREATE TABLE orders (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT      NOT NULL REFERENCES users (id),
    status         TEXT        NOT NULL CHECK (status IN ('pendiente', 'pagada', 'enviada', 'entregada', 'cancelada')),
    subtotal_cents BIGINT      NOT NULL CHECK (subtotal_cents >= 0),
    tax_cents      BIGINT      NOT NULL CHECK (tax_cents >= 0),
    shipping_cents BIGINT      NOT NULL CHECK (shipping_cents >= 0),
    total_cents    BIGINT      NOT NULL CHECK (total_cents >= 0),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- El historial se pide siempre por usuario y del más reciente al más antiguo.
CREATE INDEX orders_user_created_idx ON orders (user_id, created_at DESC);

-- product_name y unit_price_cents son una copia deliberada: la orden es un
-- documento histórico y no puede cambiar si luego se edita el producto.
CREATE TABLE order_items (
    id               BIGSERIAL PRIMARY KEY,
    order_id         BIGINT  NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id       BIGINT  NOT NULL REFERENCES products (id),
    product_name     TEXT    NOT NULL,
    unit_price_cents BIGINT  NOT NULL CHECK (unit_price_cents >= 0),
    quantity         INTEGER NOT NULL CHECK (quantity > 0)
);

CREATE INDEX order_items_order_idx ON order_items (order_id);
