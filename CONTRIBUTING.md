# Contributing

Thanks for helping improve AiCam.

Before implementing a feature or fix:

1. Confirm the requirement in `docs/prd.md`.
2. Confirm or update the technical approach in `docs/technical-design.md`.
3. Confirm or add matching test cases in `docs/test-cases.md`.
4. Add or update tests before changing behavior.
5. Keep local paths, passwords, private videos, generated databases, thumbnails,
   and model binaries out of Git.

Useful checks:

```bash
go test ./...
npm --prefix web run lint
npm --prefix web run test
npm --prefix web run build
```

The project supports multiple deployment environments through configuration and
environment variables. Do not hard-code personal paths, NAS addresses, or GPU
device assumptions in product code.
