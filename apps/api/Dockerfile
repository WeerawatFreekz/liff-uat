# One image, three binaries: the compose file picks api, worker or logkeeper.
# The full version on purpose: security fixes in Go arrive by raising it here,
# also on a server that still has an older golang image.
FROM golang:1.26.12-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/logkeeper ./cmd/logkeeper

# Distroless: no shell or package manager, runs as non-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /out/worker /out/logkeeper /app/
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/api"]
