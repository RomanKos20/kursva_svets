# syntax=docker/dockerfile:1.7
# Етап 1: збирання статичного бінарного файлу Go.
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
ARG COMMIT=local
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
      -o /out/roombook ./cmd/roombook

# Етап 2: мінімальний образ без оболонки і пакетного менеджера, запуск не від root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/roombook /roombook
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=5s --timeout=3s --start-period=10s --retries=3 CMD ["/roombook", "-healthcheck"]
ENTRYPOINT ["/roombook"]
