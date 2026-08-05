package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/service"
)

// maxBodyBytes limita el cuerpo de las peticiones: ningún endpoint de esta API
// recibe documentos grandes y así un cliente no puede agotar memoria.
const maxBodyBytes = 64 << 10 // 64 KiB

// errorResponse es el formato único de error de la API. Code es estable y
// pensado para que el cliente lo compare; Message es para humanos; Details
// aparece solo cuando hay algo accionable (qué producto se quedó sin stock,
// por ejemplo).
type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details any    `json:"details,omitempty"`
	} `json:"error"`
}

// stockDetails acompaña al error de stock insuficiente para que el cliente
// pueda corregir el carrito sin adivinar.
type stockDetails struct {
	ProductID   int64  `json:"product_id"`
	ProductName string `json:"product_name"`
	Requested   int    `json:"requested"`
	Available   int    `json:"available"`
}

// transitionDetails enumera los estados a los que sí se podía pasar.
type transitionDetails struct {
	From    model.OrderStatus   `json:"from"`
	To      model.OrderStatus   `json:"to"`
	Allowed []model.OrderStatus `json:"allowed"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Error("escribiendo respuesta", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var resp errorResponse
	resp.Error.Code = code
	resp.Error.Message = message
	writeJSON(w, status, resp)
}

func writeErrorDetails(w http.ResponseWriter, status int, code, message string, details any) {
	var resp errorResponse
	resp.Error.Code = code
	resp.Error.Message = message
	resp.Error.Details = details
	writeJSON(w, status, resp)
}

// writeServiceError traduce los errores del dominio a códigos HTTP. Es el
// único sitio donde se hace esa traducción: así ningún endpoint inventa su
// propio código para el mismo problema.
func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	var stockErr *service.StockError
	if errors.As(err, &stockErr) {
		writeErrorDetails(w, http.StatusConflict, "insufficient_stock", stockErr.Error(),
			stockDetails{
				ProductID:   stockErr.ProductID,
				ProductName: stockErr.ProductName,
				Requested:   stockErr.Requested,
				Available:   stockErr.Available,
			})
		return
	}

	var transitionErr *service.TransitionError
	if errors.As(err, &transitionErr) {
		writeErrorDetails(w, http.StatusUnprocessableEntity, "invalid_transition", transitionErr.Error(),
			transitionDetails{From: transitionErr.From, To: transitionErr.To, Allowed: transitionErr.Allowed})
		return
	}

	switch {
	case errors.Is(err, service.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "el recurso no existe")
	case errors.Is(err, service.ErrInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "email o contraseña incorrectos")
	case errors.Is(err, service.ErrEmailTaken):
		writeError(w, http.StatusConflict, "email_taken", "ese email ya está registrado")
	case errors.Is(err, service.ErrSKUTaken):
		writeError(w, http.StatusConflict, "sku_taken", "ese sku ya está registrado")
	case errors.Is(err, service.ErrSlugTaken):
		writeError(w, http.StatusConflict, "slug_taken", "esa categoría ya existe")
	case errors.Is(err, model.ErrInvalidEmail):
		writeError(w, http.StatusBadRequest, "invalid_email", "el email no tiene un formato válido")
	case errors.Is(err, model.ErrWeakPassword):
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
	case errors.Is(err, service.ErrEmptyCart):
		writeError(w, http.StatusUnprocessableEntity, "empty_cart", "no se puede pagar un carrito vacío")
	case errors.Is(err, service.ErrInvalidTransition):
		writeError(w, http.StatusUnprocessableEntity, "invalid_transition", err.Error())
	case errors.Is(err, service.ErrProductUnavailable):
		writeError(w, http.StatusConflict, "product_unavailable", err.Error())
	case errors.Is(err, service.ErrInvalidQuantity):
		writeError(w, http.StatusBadRequest, "invalid_quantity", err.Error())
	case errors.Is(err, service.ErrInvalidProduct):
		writeError(w, http.StatusBadRequest, "invalid_product", err.Error())
	case errors.Is(err, service.ErrInvalidIdempotencyKey):
		writeError(w, http.StatusBadRequest, "invalid_idempotency_key", err.Error())
	default:

		slog.Error("error no controlado", "método", r.Method, "ruta", r.URL.Path, "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "error interno")
	}
}

// decodeJSON lee y valida el cuerpo JSON. Rechaza campos desconocidos para
// avisar de errores de cliente en vez de ignorarlos en silencio (p. ej.
// "cantidad" en lugar de "quantity").
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type",
			"el Content-Type debe ser application/json")
		return false
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "cuerpo demasiado grande")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid_json", "cuerpo JSON inválido")
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "se esperaba un único objeto JSON")
		return false
	}

	return true
}

// pathID lee un identificador numérico de la ruta. Devuelve false y responde
// 404 si no es un entero positivo: un id imposible no puede existir.
func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "not_found", "el recurso no existe")
		return 0, false
	}
	return id, true
}

// itoa formatea un identificador para componer cabeceras Location.
func itoa(id int64) string { return strconv.FormatInt(id, 10) }

// queryInt lee un entero de la query string. Un valor no numérico se trata
// como ausente: la paginación no es sitio para responder 400.
func queryInt(r *http.Request, name string, def int) int {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}
