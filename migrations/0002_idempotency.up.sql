-- Idempotencia del checkout. El UNIQUE (user_id, key) es el mecanismo real:
-- dos peticiones simultáneas con la misma clave compiten por insertar aquí y
-- solo una gana; la otra recibe 23505, aborta su transacción (deshaciendo la
-- orden que había empezado a crear) y devuelve la respuesta ya guardada.
--
-- La clave se guarda por usuario, no global: dos clientes distintos pueden
-- generar el mismo UUID sin que uno vea la orden del otro.
CREATE TABLE idempotency_keys (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    key        TEXT        NOT NULL,
    order_id   BIGINT      NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    -- Se guarda la respuesta completa y no solo el id: reenviar la petición
    -- devuelve la misma orden sin volver a mirar el resto de las tablas.
    -- JSONB y no BYTEA porque valida que sea JSON y deja inspeccionarla desde
    -- SQL; a cambio normaliza el formato (espacios y orden de claves), que es
    -- irrelevante porque el service la vuelve a deserializar.
    response   JSONB       NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, key)
);
