# Discord Bot with Dashboard

A Discord bot packaged as a single executable for Windows and Linux. Starting the program launches:

1. The Discord bot
2. A built-in web dashboard (default [http://127.0.0.1:8080](http://127.0.0.1:8080))

The dashboard shows bot status, lets you set the bot token, bind address, and port, and can start, stop, or restart the bot. The only slash command right now is `/ping`.

The bot token is never committed. It can live in a local gitignored `config.json`, or in the `DISCORD_BOT_TOKEN` environment variable.

## Get the executables

GitHub Actions builds both binaries on every push:

1. Open the repository on GitHub
2. Open the **Actions** tab
3. Open the latest **Build executables** run
4. Download one of:
   - **discord-bot-windows-amd64** → `discord-bot.exe`
   - **discord-bot-linux-amd64** → `discord-bot-linux-amd64`

Tagged releases (`v*`) attach both files as release assets.

## Create a Discord application and bot token

1. Open the [Discord Developer Portal](https://discord.com/developers/applications) and sign in.
2. Click **New Application**, give it a name, and create it.
3. Open the **Bot** tab and click **Add Bot** (or **Reset Token** if a bot already exists).
4. Click **Reset Token** / **Copy** and keep the token private. Anyone with the token can control the bot.
5. Under **Privileged Gateway Intents**, leave everything **off**. This bot only needs the default Guilds intent, which is not privileged.
6. Open **OAuth2 → URL Generator**:
   - Scopes: `bot` and `applications.commands`
   - Bot permissions: none are required for `/ping`. You can leave permissions empty.
7. Copy the generated URL, open it in a browser, and invite the bot to your server.

Invite URL format:

```text
https://discord.com/oauth2/authorize?client_id=YOUR_CLIENT_ID&permissions=0&scope=bot%20applications.commands
```

Replace `YOUR_CLIENT_ID` with the Application ID from **General Information**.

## Run on Windows

1. Put `discord-bot.exe` in a folder of its own.
2. Double-click `discord-bot.exe`, or run it from Command Prompt / PowerShell:

```powershell
.\discord-bot.exe
```

On first run the program creates `config.json` next to the executable and starts the dashboard.

```powershell
.\discord-bot.exe --port 9090
.\discord-bot.exe --host 127.0.0.1 --port 8080
.\discord-bot.exe --config C:\bots\my-bot\config.json
.\discord-bot.exe --no-browser
.\discord-bot.exe --no-autostart
```

Windows SmartScreen may warn about an unsigned executable. Choose **More info → Run anyway** if you trust this build.

Keep the console window open while the bot is running. Closing it stops the bot and the dashboard.

## Run on Linux for remote testing

Use this when the bot should stay up on a Linux server and you will open the dashboard from another device over Tailscale or a playit.gg tunnel.

1. Download `discord-bot-linux-amd64` and make it executable:

```bash
chmod +x discord-bot-linux-amd64
sudo mkdir -p /opt/discord-bot
sudo mv discord-bot-linux-amd64 /opt/discord-bot/discord-bot
```

2. Create an environment file. Prefer environment variables on a server so the token is never written to `config.json`:

```bash
sudo cp deploy/discord-bot.env.example /etc/discord-bot.env
sudo chmod 600 /etc/discord-bot.env
sudo editor /etc/discord-bot.env
```

```bash
DISCORD_BOT_TOKEN=your-bot-token
DASHBOARD_PASSWORD=choose-a-long-password
DASHBOARD_HOST=0.0.0.0
DASHBOARD_PORT=8080
DASHBOARD_TRUST_PROXY=0
```

`DASHBOARD_HOST=0.0.0.0` makes the dashboard reachable on the machine's Tailscale or LAN address. A password is required whenever the bind address is not loopback.

3. Run it in the foreground to confirm it starts:

```bash
set -a
source /etc/discord-bot.env
set +a
/opt/discord-bot/discord-bot --config /opt/discord-bot/config.json --no-browser
```

4. Open the dashboard from another device:

- Tailscale: `http://<tailscale-ip>:8080`
- playit.gg: the public tunnel URL that forwards to port `8080`

Log in with `DASHBOARD_PASSWORD`.

If the tunnel or a reverse proxy terminates HTTPS, set `DASHBOARD_TRUST_PROXY=1` or pass `--trust-proxy`. The dashboard then honors `X-Forwarded-Proto` when deciding whether the session cookie should be marked `Secure`.

### systemd service

```bash
sudo useradd --system --home /opt/discord-bot --shell /usr/sbin/nologin discord-bot
sudo chown -R discord-bot:discord-bot /opt/discord-bot
sudo cp deploy/discord-bot.service /etc/systemd/system/discord-bot.service
sudo systemctl daemon-reload
sudo systemctl enable --now discord-bot
sudo systemctl status discord-bot
```

The unit file is in `deploy/discord-bot.service`. It reads `/etc/discord-bot.env` and starts the bot with `--no-browser`.

## Environment variables and flags

Flags override environment variables, which override `config.json`.

| Name | Flag | Purpose |
| --- | --- | --- |
| `DISCORD_BOT_TOKEN` | | Bot token. Takes precedence over `config.json`. Never written to disk or logs. |
| `DASHBOARD_HOST` | `--host` | Bind address. Default `127.0.0.1`. |
| `DASHBOARD_PORT` | `--port` | Dashboard port. Default `8080`. |
| `DASHBOARD_PASSWORD` | | Dashboard password. Hashed in memory and never written to disk. |
| `DASHBOARD_TRUST_PROXY` | `--trust-proxy` | Honor `X-Forwarded-Proto` / `X-Forwarded-For`. |
| | `--config` | Path to `config.json`. |
| | `--no-browser` | Do not open a browser. |
| | `--no-autostart` | Start the dashboard without connecting the bot. |

When the token comes from `DISCORD_BOT_TOKEN`, the dashboard shows **Token set via environment** and will not save a token to disk.

## Open the dashboard

- Default URL: [http://127.0.0.1:8080](http://127.0.0.1:8080)
- If you bind to `0.0.0.0`, open `http://<server-ip>:8080` from your other device
- The listen address is printed at startup

From the dashboard you can:

- See whether the bot is online or offline, its username, servers, uptime, and latency
- Paste or update the bot token, unless it is set via environment
- Change the bind address, port, and reverse-proxy setting
- Set or change the dashboard password, unless it is set via environment
- Start, stop, or restart the bot

Localhost (`127.0.0.1`) can be used without a password until you set one. Any non-loopback bind address requires a password.

You can also copy `config.example.json` to `config.json` and edit it before launching:

```json
{
  "token": "YOUR_BOT_TOKEN_HERE",
  "host": "127.0.0.1",
  "port": 8080,
  "trust_proxy": false
}
```

Do not share `config.json` or `/etc/discord-bot.env`. They can contain secrets.

## Use `/ping`

After the bot is online and invited with the `applications.commands` scope, type `/ping` in a server channel. The bot replies with `Pong!` and the current gateway latency.

## Build from source

Requires [Go 1.22+](https://go.dev/dl/).

### Linux amd64

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/discord-bot-linux-amd64 ./cmd/bot
```

### Cross-compile a Windows `.exe` from Linux or macOS

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/discord-bot.exe ./cmd/bot
```

Or:

```bash
./scripts/build-windows.sh
```

### Build on Windows

```powershell
go build -trimpath -ldflags="-s -w" -o dist\discord-bot.exe .\cmd\bot
```

### Run from source

```bash
go run ./cmd/bot --no-browser
```

### Tests

```bash
go test ./...
go vet ./...
```

## Project layout

```text
cmd/bot/                 Program entry point
internal/auth/           Password hashing, sessions, login rate limiting
internal/bot/            Discord session start/stop/status
internal/commands/       Slash commands (add new ones here)
internal/config/         Config file, flags, and environment overrides
internal/dashboard/      Dashboard HTTP API and login
web/                     Embedded dashboard UI
deploy/                  systemd unit and env-file example
config.example.json      Example config without a real token
```

To add another slash command later:

1. Create a new file in `internal/commands/` that returns a `commands.Command`
2. Append it to `All()` in `internal/commands/command.go`

## Configuration

`config.json` (created automatically, gitignored):

```json
{
  "token": "",
  "host": "127.0.0.1",
  "port": 8080,
  "trust_proxy": false
}
```

If you set a dashboard password in the UI, only an argon2id hash is stored in `config.json`. Environment variables still win over this file.
