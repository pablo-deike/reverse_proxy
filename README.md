# reverseproxy

A reverse proxy in Go that routes incoming requests to a backend based on
the request's Host header, using a static YAML config file.

## Running

```sh
go run ./cmd/proxy -config routes.yaml
```

Edit `routes.yaml` to point each `host` at a real backend `url`. The proxy
listens on `server.listen_addr` (default `:8080`) and forwards requests
whose `Host` header matches a configured route; unmatched hosts get a 404.

Graceful shutdown: send `SIGINT`/`SIGTERM` and the server will finish any
in-flight requests before exiting.

## Config schema

```yaml
server:
  listen_addr: ":8080"          # optional, default ":8080"
  read_header_timeout: "5s"     # optional, default "5s"
  read_timeout: "15s"           # optional, default "15s"
  write_timeout: "30s"          # optional, default "30s"
  idle_timeout: "120s"          # optional, default "120s"

routes:
  - host: api.example.com
    backends:
      - url: "http://127.0.0.1:9001"
```

Each route requires exactly one backend.

## Testing

```sh
go vet ./...
go test ./...
```
