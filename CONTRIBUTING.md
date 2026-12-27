# Contributing & Building File Browser

Contributions, bug reports, and security/dependency fixes are welcome! This fork prioritizes staying lightweight, fast, minimal, and 100% backward-compatible with existing `filebrowser.db` (BoltDB) schemas and `FB_*` configuration.

## Project Structure

The backend is written in [Go](https://golang.org/), and the frontend (in [`frontend/`](frontend)) is written in [Vue.js](https://vuejs.org/).

```bash
git clone https://github.com/mehulboricha/filebrowser.git
cd filebrowser
```

## Build

You can build both frontend and backend using [Taskfile](https://taskfile.dev/):

```bash
task build
```

Or build the multi-arch Docker image directly:

```bash
docker buildx build -f Dockerfile.ghcr --platform linux/arm64 -t filebrowser:local --load .
```

## Development

### Frontend

```bash
cd frontend
pnpm install --frozen-lockfile
pnpm run dev      # dev server
pnpm run build    # production build (embedded into Go binary)
pnpm run test     # Vitest unit tests
```

### Backend

```bash
go mod download
go vet ./...
go test ./...
go build .
```

## Documentation

Documentation lives in [`docs/`](docs/README.md) as Markdown. The CLI reference in [`docs/cli/`](docs/cli) can be regenerated with:

```bash
task docs:cli:generate
```

## Translations

Locale files live in [`frontend/src/i18n`](frontend/src/i18n) and can be updated directly via pull requests.

## Authentication Provider

To build a new authentication provider, implement the [Auther interface](https://github.com/mehulboricha/filebrowser/blob/master/auth/auth.go):

```go
type Auther interface {
    Auth(r *http.Request, s *users.Storage, root string) (*users.User, error)
}
```

1. Add the implementation under [`auth/`](https://github.com/mehulboricha/filebrowser/blob/master/auth).
2. Register flags in [`cmd/config.go`](https://github.com/mehulboricha/filebrowser/blob/master/cmd/config.go).
3. Wire it into [`storage/bolt/auth.go`](https://github.com/mehulboricha/filebrowser/blob/master/storage/bolt/auth.go).
