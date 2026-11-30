# syntax=docker/dockerfile:1

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/rutas-mid ./cmd/rutas-mid

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/rutas-mid /rutas-mid
USER nonroot
# Sin esto el proceso escucha en 127.0.0.1 y el puerto publicado rechaza las conexiones.
ENV HTTP_ADDR=:8082
EXPOSE 8082
ENTRYPOINT ["/rutas-mid"]
