# Discord Bot with Local Dashboard

A Windows desktop Discord bot packaged as a single `.exe`. Starting the program launches:

1. The Discord bot
2. A built-in web dashboard on localhost (default [http://127.0.0.1:8080](http://127.0.0.1:8080))

The dashboard shows bot status, lets you set the bot token and port, and can start, stop, or restart the bot. The only slash command right now is `/ping`.

The bot token is stored in a local `config.json` file that is gitignored. It is never committed.

## Get the Windows executable

After this branch is pushed, GitHub Actions builds `discord-bot.exe`:

1. Open the repository on GitHub
2. Open the **Actions** tab
3. Open the latest **Build Windows executable** run
4. Download the **discord-bot-windows-amd64** artifact
5. Unzip it to get `discord-bot.exe`

Tagged releases (`v*`) also attach `discord-bot.exe` as a release asset.

You can also cross-compile the `.exe` from Linux or build it on Windows (see [Build from source](#build-from-source)).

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

## Run the .exe

1. Put `discord-bot.exe` in a folder of its own.
2. Double-click `discord-bot.exe`, or run it from Command Prompt / PowerShell:

```powershell
.\discord-bot.exe
```

On first run the program creates `config.json` next to the executable and starts the dashboard.

Optional flags:

```powershell
.\discord-bot.exe --port 9090
.\discord-bot.exe --config C:\bots\my-bot\config.json
.\discord-bot.exe --no-browser
.\discord-bot.exe --no-autostart
```

| Flag | Meaning |
| --- | --- |
| `--port` | Dashboard port for this run (overrides `config.json`) |
| `--config` | Path to the config file |
| `--no-browser` | Do not open the dashboard automatically |
| `--no-autostart` | Start the dashboard without connecting the bot |

Windows SmartScreen may warn about an unsigned executable. Choose **More info → Run anyway** if you trust this build.

Keep the console window open while the bot is running. Closing it stops the bot and the dashboard.

## Open the dashboard

The dashboard binds to localhost only.

- Default URL: [http://127.0.0.1:8080](http://127.0.0.1:8080)
- If you passed `--port`, use that port instead
- The URL is also printed in the console window

From the dashboard you can:

- See whether the bot is online or offline, its username, servers, uptime, and latency
- Paste or update the bot token
- Change the dashboard port
- Start, stop, or restart the bot

You can also copy `config.example.json` to `config.json` and put the token there before launching:

```json
{
  "token": "YOUR_BOT_TOKEN_HERE",
  "port": 8080
}
```

Do not share `config.json`. It contains the bot token.

## Use `/ping`

After the bot is online and invited with the `applications.commands` scope, type `/ping` in a server channel. The bot replies with `Pong!` and the current gateway latency.

## Build from source

Requires [Go 1.22+](https://go.dev/dl/).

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
internal/bot/            Discord session start/stop/status
internal/commands/       Slash commands (add new ones here)
internal/config/         Local config load/save
internal/dashboard/      Localhost HTTP API
web/                     Embedded dashboard UI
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
  "port": 8080
}
```

The dashboard port can also be set with `--port`. The HTTP server listens on `127.0.0.1` only.
