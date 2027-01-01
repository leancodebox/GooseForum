<div align="center">
  <img src="resource/static/pic/icon_300.webp?t=1788958424" width="140"/>
  <h1>GooseForum</h1>
  <p>A forum for conversations, shared knowledge, and lasting communities.</p>

  <p>
    <a href="https://github.com/leancodebox/GooseForum/releases"><img src="https://img.shields.io/github/release/leancodebox/GooseForum.svg" alt="GitHub release"></a>
    <a href="https://github.com/avelino/awesome-go"><img src="https://awesome.re/mentioned-badge-flat.svg" alt="Mentioned in Awesome Go"></a>
    <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.27.4+-blue.svg" alt="Go version"></a>
    <a href="https://tailwindcss.com"><img src="https://img.shields.io/badge/TailwindCSS-4-blue.svg" alt="TailwindCSS"></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/leancodebox/GooseForum.svg" alt="License"></a>
    <a href="https://github.com/leancodebox/GooseForum/stargazers"><img src="https://img.shields.io/github/stars/leancodebox/GooseForum.svg?style=social" alt="GitHub stars"></a>
  </p>

  <p><a href="README_ZH.md">中文</a> | <a href="README.md">English</a></p>
</div>

![GooseForum interface preview](https://github.com/leancodebox/assert/blob/main/gooseforum-readme-poster.webp?raw=true)

GooseForum is an open-source, self-hosted forum for community discussions, Q&A, and knowledge sharing.

[Try the demo](https://gooseforum.online/) · [Download the latest release](https://github.com/leancodebox/GooseForum/releases)

## Our Philosophy

**GooseForum is an approach to building communities, not a blueprint for what they should look like.**

We believe a great forum should need few dependencies, work well out of the box, and give each community room to grow on its own terms.

## Features

- **Discussions and Q&A** — Write Markdown topics and replies, and upload attachments. In Q&A categories, accept replies as answers and filter topics by solved status.
- **Community interaction** — Follow conversations through notifications, private messages, and profiles. The public site adapts to desktop and mobile and serves HTML pages directly.
- **Community administration** — Configure categories, roles, and access permissions, and manage registration, content, and accounts from the admin console. Two-factor authentication is supported.
- **Site appearance** — Customize your logo, brand copy, and footer, and preview and publish light and dark themes in the theme workbench.
- **Self-hosting** — A single executable bundles the frontend. Use SQLite with scheduled backups, or configure MySQL or PostgreSQL.

## Quick Start

### Download and Run

Download the archive for your operating system and CPU architecture from [GitHub Releases](https://github.com/leancodebox/GooseForum/releases). The following example uses Linux x86-64.

```bash
tar -zxvf GooseForum_Linux_x86_64.tar.gz
chmod +x ./GooseForum
./GooseForum serve
```

Open [http://localhost:5234](http://localhost:5234). On a fresh installation, the first account registered becomes the administrator and can open `/admin`.

### Build from Source

Requirements:

- Go 1.27.4 or later, as specified in [go.mod](go.mod)
- Node.js 24, with the exact version in [resource/.node-version](resource/.node-version)
- pnpm, with the exact version in the `packageManager` field of [resource/package.json](resource/package.json)

```bash
git clone https://github.com/leancodebox/GooseForum.git
cd GooseForum

pnpm --dir resource install --frozen-lockfile
pnpm --dir resource build
go build -ldflags="-w -s" -o GooseForum .
./GooseForum serve
```

### Configuration

GooseForum creates `config.toml` on first startup. The default database is SQLite.

```toml
[app]
env = "production"

[server]
port = 5234
url = "http://localhost"

[db.default]
connection = "sqlite"
path = "./storage/database/sqlite.db"
```

For production, serve the forum over HTTPS behind a reverse proxy, set `server.url` to the full public URL, and back up `config.toml` alongside the databases. Manage site settings such as registration and mail in the admin console. See the [configuration guide](docs/configuration.md) for database connections, backups, and security.

### Admin Commands

```bash
./GooseForum migrate
./GooseForum set-user-admin <userId>
./GooseForum set-user-password <userId> <password>
```

## Local Development

The backend uses Go, Fiber v3, and GORM. The public site and admin console use React, TypeScript, Vite, and Tailwind CSS. Go serves both page data and HTML.

Install the frontend dependencies first. On a fresh checkout, run `go run . --help` to generate `config.toml`, then set `env = "local"` under `[app]`. Run these commands from the repository root in separate terminals.

```bash
# Terminal 1: run the Go backend with hot reload
air

# Terminal 2: start Vite
pnpm --dir resource dev
```

Open [http://localhost:3011](http://localhost:3011) for the public site or visit `/admin` on the same port for the admin console. Vite proxies backend requests to `http://127.0.0.1:5234` by default.

## Project Structure

| Directory | Purpose |
| --- | --- |
| `app/` | HTTP routes, services, data models, and CLI |
| `resource/apps/web/` | Public site and admin entry points |
| `resource/packages/` | Frontend packages for the default theme, client, runtime, and shared UI |
| `resource/templates/` | Go HTML templates |
| `docs/` | Configuration and feature documentation |

## Documentation

- [Documentation index (Chinese)](docs/README.md)
- [Configuration](docs/configuration.md)
- [Frontend workspace](resource/README.md)
- [Registration controls](docs/registration-controls.md)
- [Two-factor authentication](docs/two-factor-authentication.md)

## License

MIT License. See [LICENSE](LICENSE).
