<p align="center">
  <img src="./branding/banner.png" width="550"/>
</p>

# File Browser

A lightweight, actively maintained fork of [`filebrowser/filebrowser`](https://github.com/filebrowser/filebrowser) focused on security dependency updates, bug fixes, and multi-architecture Docker builds for Raspberry Pi (`linux/arm64` and `linux/arm/v7`).

File Browser provides a web-based file management interface within a specified directory to upload, delete, preview, share, and edit your files.

## Quick Start (Docker)

Pre-built multi-arch images (`linux/arm64` for Raspberry Pi 4 and `linux/arm/v7` for Raspberry Pi 2) are published to GitHub Container Registry and run as non-root `1000:1000`:

```bash
docker pull ghcr.io/mehulboricha/filebrowser:latest

mkdir -p srv config database
chown -R 1000:1000 srv config database

docker run -d \
  --name filebrowser \
  --user 1000:1000 \
  -p 8080:80 \
  -v "$PWD/srv:/srv" \
  -v "$PWD/config:/config" \
  -v "$PWD/database:/database" \
  ghcr.io/mehulboricha/filebrowser:latest
```

See [compose.yaml](compose.yaml) for a Docker Compose example.

## Security & Hardening

- **Put it behind a reverse proxy** that terminates TLS if exposed beyond your local network.
- **Keep command execution disabled** (`--disable-exec=true` is the default).
- **Run unprivileged in a container** (`1000:1000`) with only the directory you intend to serve mounted into `/srv`.
- **Stateless JWT sessions:** Issued JWTs remain valid until expiry; use short token lifetimes or proxy auth when needed.

See [SECURITY.md](SECURITY.md) for reporting security issues.

## Documentation & Contributing

- Documentation: [`docs/`](docs/README.md)
- Building & Contributing: [CONTRIBUTING.md](CONTRIBUTING.md)
- Issues & Pull Requests are welcome! Please open an [issue](https://github.com/mehulboricha/filebrowser/issues) or [pull request](https://github.com/mehulboricha/filebrowser/pulls).

## License

[Apache License 2.0](LICENSE) © File Browser Contributors
