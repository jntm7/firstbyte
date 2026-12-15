# FirstByte

A self-hostable daily news digest. Read in your terminal or receive it in your inbox every morning.

FirstByte aggregates RSS, Atom, and JSON Feeds, renders them in the terminal or an interactive reader, and sends a daily HTML email digest.

## Install

Install via Homebrew (macOS / Linux):

```bash
brew install jntm7/tap/firstbyte
```

Or install with Go:

```bash
go install github.com/jntm7/firstbyte@latest
```

Or build from a local clone:

```bash
go install .
# or: go build -o firstbyte .
```

## Quick Start

Run the interactive setup wizard to create `config.yaml`:

```bash
firstbyte init
```

Or copy the example files manually:

```bash
cp config.example.yaml config.yaml
cp .env.example .env
```

- `config.yaml`: RSS/Atom/JSON Feed sources, filters, and optional email settings.
- `.env`: `SMTP_USER` and `SMTP_PASSWORD` (only required for email delivery).

When run from any directory, FirstByte resolves config in order: `--config` flag, `FIRSTBYTE_CONFIG`, `./config.yaml`, then your OS user config directory (`~/Library/Application Support/firstbyte/config.yaml` on macOS, `~/.config/firstbyte/config.yaml` on Linux). Relative `seen.json` and `.env` paths resolve beside `config.yaml`.

## CLI Usage

```bash
firstbyte fetch                           # Styled terminal digest
firstbyte fetch --per-source 2 --limit 10 # Cap per source and total articles
firstbyte fetch --source "Hacker News"    # Filter by source name (comma-separated)
firstbyte fetch --format json             # Output JSON (text, md, or json)
firstbyte fetch --all --headlines         # Include seen articles, headlines only

firstbyte read                            # Interactive Bubble Tea TUI reader
firstbyte read --all                      # Browse including previously seen articles

firstbyte sources                         # List configured sources (--format json supported)
firstbyte sources add "Lobsters" https://lobste.rs/rss --max 3
firstbyte sources disable "Lobsters"      # Disable without deleting
firstbyte sources enable "Lobsters"       # Re-enable a source
firstbyte sources remove "Lobsters"       # Delete a source (alias: rm)
firstbyte send                            # Fetch and send the HTML email digest
firstbyte send --dry-run                  # Preview HTML email on stdout
firstbyte test                            # Verify SMTP credentials
firstbyte init                            # Interactive config wizard
```

Running `firstbyte` with no subcommand (or legacy `--dry-run`, `--test`, `--init` flags) preserves the default email-digest behavior for cron jobs and Docker.

All config values can also be overridden via environment variables:

```bash
MAX_AGE=48h EMAIL_TO=me@example.com firstbyte send
```

## Deploy on a server

Cross-compile for Linux, copy files, and set up cron (the email template is embedded in the binary):

```bash
GOOS=linux GOARCH=amd64 go build -o firstbyte .
scp firstbyte config.yaml .env root@server:/opt/firstbyte/
```

On the server:

```bash
cd /opt/firstbyte && ./firstbyte
echo '0 8 * * * cd /opt/firstbyte && ./firstbyte' | crontab -
```

## Default Sources

- Hacker News
- GitHub Blog
- Lobsters
- OpenAI Blog
- Engadget
- Wired
- The Verge
- Ars Technica
- TNW
- Electrek
- TechCrunch

## Deploy with Docker

```bash
docker compose run --rm firstbyte
```
