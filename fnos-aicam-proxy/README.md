# fnOS AiCam TCP Proxy

Minimal raw TCP proxy for exposing an AiCam service through a fnOS package.

Default route:

```text
client -> fnOS:9087 -> fnos-aicam-proxy -> 192.168.50.157:9087
```

## Config

```yaml
listen_host: 0.0.0.0
listen_port: 9087
upstream_host: 192.168.50.157
upstream_port: 9087
```

## Build

```bash
go test ./...
scripts/build-fnos-fpk.sh
```

The proxy is deliberately not HTTP-aware. It does not terminate TLS, add auth, parse requests, or inspect payloads.
