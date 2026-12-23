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
  hostInput: document.getElementById("host-input"),
  portInput: document.getElementById("port-input"),
  trustProxyInput: document.getElementById("trust-proxy-input"),
  form: document.getElementById("settings-form"),
  settingsMessage: document.getElementById("settings-message"),
  start: document.getElementById("btn-start"),
  stop: document.getElementById("btn-stop"),
  restart: document.getElementById("btn-restart"),
  logout: document.getElementById("btn-logout"),
  loginCard: document.getElementById("login-card"),
  setupCard: document.getElementById("setup-card"),
  app: document.getElementById("app"),
  loginForm: document.getElementById("login-form"),
  loginPassword: document.getElementById("login-password"),
  loginMessage: document.getElementById("login-message"),
  setupForm: document.getElementById("setup-form"),
  setupPassword: document.getElementById("setup-password"),
  setupMessage: document.getElementById("setup-message"),
  passwordForm: document.getElementById("password-form"),
  passwordState: document.getElementById("password-state"),
  passwordMessage: document.getElementById("password-message"),
  currentPassword: document.getElementById("current-password"),
  currentPasswordLabel: document.getElementById("current-password-label"),
  newPassword: document.getElementById("new-password"),
};

let csrfToken = "";
let refreshTimer = null;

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

function show(el, visible) {
  el.classList.toggle("hidden", !visible);
}

function readCookie(name) {
  const parts = document.cookie.split(";").map((part) => part.trim());
  for (const part of parts) {
    if (part.startsWith(`${name}=`)) return decodeURIComponent(part.slice(name.length + 1));
  }
  return "";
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
  if (document.activeElement !== els.hostInput) {
    els.hostInput.value = data.config.host;
  }
  els.trustProxyInput.checked = Boolean(data.config.trust_proxy);

  if (data.config.token_from_env) {
    els.tokenInput.disabled = true;
    els.tokenInput.placeholder = "Set via environment";
    els.tokenState.textContent = "Token set via environment. It is not stored on disk.";
  } else {
    els.tokenInput.disabled = false;
    els.tokenInput.placeholder = "Paste a new token to update";
    els.tokenState.textContent = data.config.token_set
      ? `Token saved (${data.config.token_masked}). Leave the field blank to keep it.`
      : "No token saved yet. Paste your bot token and save.";
  }

  if (data.config.password_from_env) {
    els.passwordForm.classList.add("hidden");
    els.passwordState.textContent = "Password set via environment.";
  } else {
    els.passwordForm.classList.remove("hidden");
    els.currentPasswordLabel.classList.toggle("hidden", !data.config.password_set);
    els.passwordState.textContent = data.config.password_set
      ? "Password is set. Enter the current password to change it."
      : "No password is set. Localhost can be used without logging in until you add one.";
  }
}

async function refreshAuth() {
  const res = await fetch("/api/auth");
  if (!res.ok) throw new Error("Failed to load auth state");
  const data = await res.json();
  csrfToken = data.csrf_token || readCookie("dashboard_csrf");
  return data;
}

async function refresh() {
  const res = await fetch("/api/status");
  if (res.status === 401) {
    showApp(false, true, false);
    return;
  }
  if (!res.ok) throw new Error("Failed to load status");
  render(await res.json());
}

async function post(url, body) {
  const headers = { "X-CSRF-Token": csrfToken || readCookie("dashboard_csrf") };
  if (body) headers["Content-Type"] = "application/json";
  const res = await fetch(url, {
    method: "POST",
    headers,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data;
}

function showApp(appVisible, loginVisible, setupVisible) {
  show(els.app, appVisible);
  show(els.loginCard, loginVisible);
  show(els.setupCard, setupVisible);
  show(els.logout, appVisible && loginVisible === false && !setupVisible && els.logout.dataset.auth === "1");
  show(els.pill, appVisible);
}

async function boot() {
  const auth = await refreshAuth();
  els.logout.dataset.auth = auth.auth_required ? "1" : "0";
  if (auth.setup_required) {
    showApp(false, false, true);
    return;
  }
  if (auth.auth_required && !auth.authenticated) {
    showApp(false, true, false);
    return;
  }
  showApp(true, false, false);
  await refresh();
  if (!refreshTimer) {
    refreshTimer = setInterval(() => {
      refresh().catch(() => {});
    }, 2000);
  }
}

els.loginForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  setMessage(els.loginMessage, "");
  try {
    await post("/api/login", { password: els.loginPassword.value });
    els.loginPassword.value = "";
    await boot();
  } catch (err) {
    setMessage(els.loginMessage, err.message, true);
  }
});

els.setupForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  setMessage(els.setupMessage, "");
  try {
    await post("/api/setup", { password: els.setupPassword.value });
    els.setupPassword.value = "";
    await boot();
  } catch (err) {
    setMessage(els.setupMessage, err.message, true);
  }
});

els.logout.addEventListener("click", async () => {
  try {
    await post("/api/logout");
    await boot();
  } catch (err) {
    setMessage(els.error, err.message, true);
  }
});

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
  const payload = {
    host: els.hostInput.value.trim(),
    port: Number(els.portInput.value),
    trust_proxy: els.trustProxyInput.checked,
  };
  const token = els.tokenInput.value.trim();
  if (token) payload.token = token;
  try {
    const result = await post("/api/settings", payload);
    els.tokenInput.value = "";
    if (result.bind_changed) {
      const next = new URL(window.location.href);
      next.port = String(payload.port);
      setMessage(els.settingsMessage, `Bind settings saved. Reloading…`);
      setTimeout(() => {
        window.location.href = next.toString();
      }, 600);
      return;
    }
    setMessage(els.settingsMessage, "Settings saved.");
    await refresh();
  } catch (err) {
    setMessage(els.settingsMessage, err.message, true);
  }
});

els.passwordForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  setMessage(els.passwordMessage, "");
  try {
    await post("/api/password", {
      current: els.currentPassword.value,
      new: els.newPassword.value,
    });
    els.currentPassword.value = "";
    els.newPassword.value = "";
    setMessage(els.passwordMessage, "Password updated.");
    await boot();
  } catch (err) {
    setMessage(els.passwordMessage, err.message, true);
  }
});

boot().catch((err) => setMessage(els.loginMessage, err.message, true));
