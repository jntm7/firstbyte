# FirstByte

<!-- markdownlint-disable-next-line MD033 -->
<div align="center">

  [![FirstByte](https://github.com/user-attachments/assets/95ca2809-99b8-4d69-aec6-820f122c95b1)](https://firstbyte.jntam.ca)

  ![License](https://img.shields.io/github/license/jntm7/firstbyte)
  ![Release](https://img.shields.io/github/v/release/jntm7/firstbyte?color=2dd4bf)
  ![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
  ![Homebrew](https://img.shields.io/badge/Homebrew-jntm7%2Ftap-FBB040?logo=homebrew&logoColor=white)
  ![Bubble Tea](https://img.shields.io/badge/TUI-Bubble%20Tea-FF75B5)
  
  [Website](https://firstbyte.jntam.ca) · [Newsletter](https://buttondown.com/firstbyte) · [Docs](https://firstbyte.jntam.ca/docs)

</div>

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

View the full command, flag, and TUI keybinding [documentation](https://firstbyte.jntam.ca/docs).

```bash
firstbyte fetch                                   # Styled terminal digest
firstbyte fetch --per-source 2 --limit 10         # Cap per source and total articles
firstbyte fetch --source "Hacker News"            # Filter by source name (comma-separated)
firstbyte fetch --format json                     # Output JSON (text, md, or json)
firstbyte fetch --all --headlines                 # Include seen articles, headlines only

firstbyte read                                    # Interactive TUI reader
firstbyte read --all                              # Browse including previously seen articles

firstbyte sources                                 # List configured sources
firstbyte sources add "Lobsters" https://lobste.rs/rss --max 3     # Add a source with max_articles 3
firstbyte sources disable "Lobsters"              # Disable a source
firstbyte sources enable "Lobsters"               # Re-enable a source
firstbyte sources remove "Lobsters"               # Delete a source
firstbyte send                                    # Fetch and send the HTML email digest
firstbyte send --dry-run                          # Preview HTML email on stdout
firstbyte test                                    # Verify SMTP credentials
firstbyte init                                    # Interactive config wizard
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

18 tech feeds are bundled by default (add or remove any RSS, Atom, or JSON Feed with `firstbyte sources` or `config.yaml`):

| | | |
| --- | --- | --- |
| [Hacker News](https://news.ycombinator.com) | [Ars Technica](https://arstechnica.com) | [BetaKit](https://betakit.com) |
| [Lobsters](https://lobste.rs) | [Hackaday](https://hackaday.com) | [Engadget](https://www.engadget.com) |
| [Wired](https://www.wired.com) | [The Verge](https://www.theverge.com) | [TNW](https://thenextweb.com) |
| [Electrek](https://electrek.co) | [TechCrunch](https://techcrunch.com) | [The Register](https://www.theregister.com) |
| [404 Media](https://www.404media.co) | [IEEE Spectrum](https://spectrum.ieee.org) | [Daring Fireball](https://daringfireball.net) |
| [MIT Tech Review](https://www.technologyreview.com) | [GitHub Blog](https://github.blog) | [OpenAI News](https://openai.com/news) |

## Deploy with Docker

```bash
docker compose run --rm firstbyte
```
