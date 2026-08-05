# Compilación en una imagen con toolchain y ejecución en una sin ella: la
# imagen final no lleva compilador ni código fuente.
FROM golang:1.26-alpine AS build

WORKDIR /src

# Las dependencias se descargan en una capa aparte para que un cambio en el
# código no invalide la caché de módulos.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO_ENABLED=0 produce un binario estático que corre en una imagen sin libc.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bin/api ./cmd/api

FROM alpine:3.22

# Los certificados hacen falta si la base de datos exige TLS (sslmode=require).
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 api

COPY --from=build /bin/api /usr/local/bin/api

# Sin root: si alguien escapa del proceso, no encuentra un usuario privilegiado.
USER api
EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/api"]
