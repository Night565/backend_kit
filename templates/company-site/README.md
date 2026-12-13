# Starter application template

Copy this directory into a new repository to get a ready composition root for
`backend_kit` modules.

```bash
cp -R templates/company-site ../my-site
cd ../my-site
```

Then:

1. Replace the module path in `go.mod` and in all imports
   (`github.com/Night565/backend_kit/templates/company-site/...`).
2. Keep the `require github.com/Night565/backend_kit` line and run `go mod tidy`.
3. Adjust `config.yaml`, run migrations with `go run ./cmd/migrate up`, create the
   first admin with `cmd/users`, and grant permissions with `cmd/access`.
4. Replace the demo `migrations/00001_init.sql` with your own application
   migrations. Module migrations stay owned by their modules.

The template intentionally mirrors the demo application: it wires Core
middleware, Auth, Access, Media, Forms, Content, Catalog, Cart, Orders, SEO and
Notifications without copying their internals. Remove modules you do not use from
`internal/bootstrap/bootstrap.go`, `internal/httpapi/router.go` and
`config.yaml`.
