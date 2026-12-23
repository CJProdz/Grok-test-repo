const els = {
  pill: document.getElementById("status-pill"),
  username: document.getElementById("bot-username"),
  uptime: document.getElementById("bot-uptime"),
  latency: document.getElementById("bot-latency"),
  guilds: document.getElementById("bot-guilds"),
  guildList: document.getElementById("guild-list"),
  error: document.getElementById("bot-error"),
  tokenInput: document.getElementById("token-input"),
  tokenState: document.getElementById("token-state"),
  portInput: document.getElementById("port-input"),
  form: document.getElementById("settings-form"),
  settingsMessage: document.getElementById("settings-message"),
  start: document.getElementById("btn-start"),
  stop: document.getElementById("btn-stop"),
  restart: document.getElementById("btn-restart"),
};

function formatUptime(seconds) {
  if (!seconds) return "—";
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = seconds % 60;
  if (h > 0) return `${h}h ${m}m ${s}s`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

function setMessage(el, text, isError) {
  el.textContent = text || "";
  el.classList.toggle("hidden", !text);
  el.classList.toggle("error", Boolean(isError));
}

function render(data) {
  const bot = data.bot || {};
  const state = bot.state || "offline";
  els.pill.textContent = state.charAt(0).toUpperCase() + state.slice(1);
  els.pill.className = `pill pill-${state === "online" || state === "starting" ? state : "offline"}`;
  els.username.textContent = bot.username || "—";
  els.uptime.textContent = state === "online" ? formatUptime(bot.uptime_seconds) : "—";
  els.latency.textContent = state === "online" ? `${bot.latency_ms} ms` : "—";
  els.guilds.textContent = String(bot.guild_count ?? 0);
  els.guildList.innerHTML = "";
  (bot.guilds || []).forEach((guild) => {
    const item = document.createElement("li");
    item.textContent = guild.name || guild.id;
    els.guildList.appendChild(item);
  });
  setMessage(els.error, bot.error || "", true);

  if (document.activeElement !== els.portInput) {
    els.portInput.value = data.config.port;
  }
  els.tokenState.textContent = data.config.token_set
    ? `Token saved (${data.config.token_masked}). Leave the field blank to keep it.`
    : "No token saved yet. Paste your bot token and save.";
}

async function refresh() {
  const res = await fetch("/api/status");
  if (!res.ok) throw new Error("Failed to load status");
  render(await res.json());
}

async function post(url, body) {
  const res = await fetch(url, {
    method: "POST",
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data;
}

els.start.addEventListener("click", async () => {
  try {
    await post("/api/bot/start");
    await refresh();
  } catch (err) {
    setMessage(els.error, err.message, true);
  }
});

els.stop.addEventListener("click", async () => {
  try {
    await post("/api/bot/stop");
    await refresh();
  } catch (err) {
    setMessage(els.error, err.message, true);
  }
});

els.restart.addEventListener("click", async () => {
  try {
    await post("/api/bot/restart");
    await refresh();
  } catch (err) {
    setMessage(els.error, err.message, true);
  }
});

els.form.addEventListener("submit", async (event) => {
  event.preventDefault();
  setMessage(els.settingsMessage, "");
  const payload = { port: Number(els.portInput.value) };
  const token = els.tokenInput.value.trim();
  if (token) payload.token = token;
  try {
    const result = await post("/api/settings", payload);
    els.tokenInput.value = "";
    if (result.port_changed && result.dashboard_url) {
      setMessage(els.settingsMessage, `Port saved. Opening ${result.dashboard_url}…`);
      setTimeout(() => {
        window.location.href = result.dashboard_url;
      }, 600);
      return;
    }
    setMessage(els.settingsMessage, "Settings saved.");
    await refresh();
  } catch (err) {
    setMessage(els.settingsMessage, err.message, true);
  }
});

refresh().catch((err) => setMessage(els.error, err.message, true));
setInterval(() => {
  refresh().catch(() => {});
}, 2000);
