# Flashback

Flashback is a command-line knowledge store.
It captures text, URLs, and commands, extracts structured metadata, and makes everything searchable.

It is designed for developers who want a fast, local, scriptable memory system.
![Demo GIF](demo.gif)

---

## Features

* CLI-first workflow (Cobra)
* Metadata extraction for URLs (OpenGraph, Twitter, JSON-LD)
* AI enrichment using Google Gemini (strict JSON schema)
* Local-first storage backed by Turso with optional bidirectional [Turso Sync](https://docs.turso.tech/sync/usage)
* TUI viewer built with Bubbletea
* Semantic vector search and fast filtering
* Separate metadata table for incremental enrichment

---

## Usage

```bash
flashback help
```

TUI:

```bash
flashback
```

Add entries:

```bash
flashback add kubectl rollout restart deployment web
flashback add https://blog.bytebytego.com/p/understanding-load-balancers
```

Search:

```bash
flashback search load balancer
flashback search kubernetes
```

View and manage entries:

```bash
flashback list
flashback show <id>
flashback remove <id>
```

Sync with Turso Cloud:

```bash
flashback sync
flashback sync status
```

---

## How it works

Flashback processes inputs through a simple pipeline:

1. Detect type (text, URL, code)
2. Scrape metadata (OpenGraph, JSON-LD, fallbacks)
3. Run Gemini enrichment (tags, summary, normalization)
4. Store in SQLite/Turso with structured metadata

All AI output is enforced via JSON schema to ensure deterministic results.

---

## Data model

Each record is stored in the `flashbacks` table.
Metadata is stored separately in the `metadata` table as key/value pairs.
This allows multiple enrichment passes and avoids schema churn.

Example metadata fields:

```
tldr
description
tags (JSON array)
image (url)
```

---

## Configuration

Config file location (`os.UserConfigDir()`):
- Linux: `~/.config/flashback/config.toml`
- macOS: `~/Library/Application Support/flashback/config.toml`

Example `config.toml`:

```toml
show_help = true
api_key = "your-gemini-api-key"
model = "gemini-3.8-flash"
embedding_model = "gemini-embedding-2"
similarity_threshold = 0.35
search_limit = 20

# Optional Turso Sync settings
turso_url = ""
turso_auth_token = ""
auto_sync = true
```

### Turso Sync (Optional)

Flashback supports local-first bidirectional sync via [Turso Sync](https://docs.turso.tech/sync/usage).

1. Create a Turso database and token using the Turso CLI:

```bash
turso db create flashback
turso db show flashback --url
turso db tokens create flashback
```

2. Configure your Turso database URL and auth token in `config.toml`:

```toml
turso_url = "turso://your-db-your-org.turso.io"
turso_auth_token = "your-auth-token"
auto_sync = true
```

Or via environment variables (which take precedence over `config.toml`):

```bash
export TURSO_DATABASE_URL="turso://your-db-your-org.turso.io"
export TURSO_AUTH_TOKEN="your-auth-token"
```

When sync is enabled:
- Synced data is stored separately from local-only `flashback.db` in `flashback-sync.db` (`~/.local/share/flashback/` on Linux, `~/Library/Application Support/flashback/` on macOS, `%LocalAppData%\flashback\` on Windows).
- When `auto_sync = true` (default), reads (`list`, `search`, `show`, and TUI startup) automatically pull remote updates and writes (`add`, `remove`) push local changes, falling back gracefully when offline. Set `auto_sync = false` for manual-only syncing.
- Run manual sync commands anytime:
  - `flashback sync` — pull remote changes and push local changes
  - `flashback sync pull` — pull remote changes only
  - `flashback sync push` — push local changes only
  - `flashback sync status` — inspect WAL size, pending ops, and sync timestamps
  - `flashback sync checkpoint` — compact the local WAL
  - `flashback sync import` — import existing notes from local `flashback.db` (supports `--from <path>` and `--no-push`)
- In the TUI note list, press `S` to trigger a manual sync; the header shows `syncing…`, `synced`, or `offline`.

---

## Install
### Using Homebrew

```bash
brew install yagnikpt/tap/flashback
```

### From source:

```bash
git clone https://github.com/yagnikpt/flashback
cd flashback
make install
```

### Direct Go Install
```bash
go install github.com/yagnikpt/flashback@latest
```

---

## Roadmap

* More site-specific extractors (GitHub, YouTube, Reddit, Medium)
* Configurable metadata schema
* Plugin system for custom enrichers
