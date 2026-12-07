"use strict";

const themeKey = "looptender-studio-theme";
const themes = ["system", "light", "dark"];
const themeNames = { system: "System", light: "Light", dark: "Dark" };
const api = new URL("../api/v2/", document.baseURI);
const finished = new Set(["done", "succeeded"]);

function applyTheme(theme) {
  const root = document.documentElement;
  if (theme === "system") {
    root.removeAttribute("data-theme");
  } else {
    root.setAttribute("data-theme", theme);
  }
  const button = document.getElementById("theme");
  if (button) {
    button.textContent = themeNames[theme];
    button.setAttribute("aria-label", `Theme: ${themeNames[theme]}`);
  }
}

function storedTheme() {
  try {
    const value = localStorage.getItem(themeKey);
    return themes.includes(value) ? value : "system";
  } catch {
    return "system";
  }
}

function cycleTheme() {
  const next = themes[(themes.indexOf(storedTheme()) + 1) % themes.length];
  try {
    localStorage.setItem(themeKey, next);
  } catch {}
  applyTheme(next);
}

function swapBoard(html) {
  const board = document.getElementById("board");
  const open = new Set(
    [...board.querySelectorAll("details[open]")].map((d) => d.id),
  );
  const active = document.activeElement;
  const focusKey =
    active && board.contains(active) && active.dataset.key
      ? `[data-key="${CSS.escape(active.dataset.key)}"][data-action="${CSS.escape(active.dataset.action || "")}"]`
      : null;
  board.innerHTML = html;
  for (const id of open) {
    const details = document.getElementById(id);
    if (details) details.open = true;
  }
  if (focusKey) {
    const again = board.querySelector(focusKey);
    if (again) again.focus();
  }
}

async function refreshBoard() {
  const response = await fetch("board", { credentials: "same-origin" });
  if (response.ok) swapBoard(await response.text());
}

function setLive(state, text) {
  const live = document.getElementById("live");
  live.dataset.state = state;
  live.textContent = text;
}

const reconnect = { delay: 1000, max: 60000 };

function connect() {
  const source = new EventSource("events");
  source.addEventListener("open", () => {
    reconnect.delay = 1000;
    setLive("live", "live");
  });
  source.addEventListener("board", (event) => {
    setLive("live", "live");
    swapBoard(event.data);
  });
  source.addEventListener("error", () => {
    setLive("off", "reconnecting");
    if (source.readyState === EventSource.CLOSED) {
      setTimeout(connect, reconnect.delay);
      reconnect.delay = Math.min(reconnect.delay * 2, reconnect.max);
    }
  });
}

function formatPart(part) {
  if (part.at) {
    const at = new Date(part.at);
    if (part.f === "date") return at.toLocaleDateString();
    if (part.f === "datetime") return at.toLocaleString();
    return at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
  }
  return part.t || "";
}

async function readReply(response) {
  if (!response.ok) {
    const text = (await response.text()).trim();
    return {
      result: {
        outcome: "error",
        text: text || `The request was refused (HTTP ${response.status}).`,
      },
    };
  }
  return response.json();
}

async function post(path, action, form) {
  const response = await fetch(new URL(path, api), {
    method: "POST",
    credentials: "same-origin",
    headers: {
      "Content-Type": "application/json",
      "X-Keepgoing-Form": form,
    },
    body: JSON.stringify({ action }),
  });
  return readReply(response);
}

const review = {
  dialog: null,
  key: "",
  action: "",
  loop: "",
  preview: null,
  mode: "confirm",
};

function reviewParts() {
  return {
    title: document.getElementById("review-title"),
    lines: document.getElementById("review-lines"),
    result: document.getElementById("review-result"),
    confirm: document.getElementById("review-confirm"),
  };
}

function showLines(lines) {
  const list = reviewParts().lines;
  list.replaceChildren(
    ...lines.map((line) => {
      const item = document.createElement("li");
      item.textContent = line.map(formatPart).join("");
      return item;
    }),
  );
}

function showResult(result) {
  const parts = reviewParts();
  parts.result.dataset.outcome = result.outcome;
  parts.result.textContent = result.text;
  if (result.retry || result.outcome === "review_again") {
    review.mode = "prepare";
    parts.confirm.textContent = "Review again";
    parts.confirm.hidden = false;
    parts.confirm.disabled = false;
  } else {
    parts.confirm.hidden = true;
  }
}

function showMessage(text) {
  const toast = document.getElementById("toast");
  toast.textContent = text;
  setTimeout(() => {
    if (toast.textContent === text) toast.textContent = "";
  }, 6000);
}

async function prepare() {
  const parts = reviewParts();
  review.preview = null;
  review.mode = "confirm";
  parts.title.textContent = `${review.action === "resume" ? "Resume" : review.action} ${review.loop}`;
  parts.result.textContent = "";
  delete parts.result.dataset.outcome;
  showLines([[{ t: "Reviewing…" }]]);
  parts.confirm.hidden = false;
  parts.confirm.disabled = true;
  parts.confirm.textContent = "Confirm";
  try {
    const infoResponse = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!infoResponse.ok) {
      showLines([]);
      showResult((await readReply(infoResponse)).result);
      return;
    }
    const info = await infoResponse.json();
    if (info.changes === "off" || !info.form) {
      showLines([]);
      showResult({ outcome: "refused", text: "This panel is read-only." });
      return;
    }
    const reply = await post(
      `loops/${encodeURIComponent(review.key)}/prepare`,
      review.action,
      info.form,
    );
    if (reply.preview) {
      review.preview = reply.preview;
      parts.title.textContent = reply.preview.title;
      showLines(reply.preview.lines || []);
      parts.confirm.textContent = reply.preview.confirm || "Confirm";
      parts.confirm.disabled = false;
      parts.confirm.focus();
      return;
    }
    showLines([]);
    showResult(reply.result);
  } catch {
    showLines([]);
    showResult({ outcome: "error", text: "Looptender did not answer." });
  }
}

async function confirmChange() {
  const parts = reviewParts();
  if (review.mode === "prepare" || !review.preview) {
    await prepare();
    return;
  }
  parts.confirm.disabled = true;
  try {
    const reply = await post(
      `loops/${encodeURIComponent(review.key)}/confirm`,
      review.action,
      review.preview.form,
    );
    review.preview = null;
    const result = reply.result || {
      outcome: "error",
      text: "Looptender gave no result.",
    };
    if (finished.has(result.outcome)) {
      review.dialog.close();
      showMessage(result.text);
      await refreshBoard();
      return;
    }
    showResult(result);
  } catch {
    showResult({
      outcome: "uncertain",
      text: "Looptender did not answer; check the loop before trying again.",
    });
  }
}

function openReview(button) {
  review.key = button.dataset.key;
  review.action = button.dataset.action;
  review.loop = button.dataset.loop || "";
  review.dialog.showModal();
  prepare();
}

document.addEventListener("DOMContentLoaded", () => {
  applyTheme(storedTheme());
  review.dialog = document.getElementById("review");
  document.getElementById("theme").addEventListener("click", cycleTheme);
  document
    .getElementById("review-cancel")
    .addEventListener("click", () => review.dialog.close());
  document
    .getElementById("review-confirm")
    .addEventListener("click", confirmChange);
  document.getElementById("board").addEventListener("click", (event) => {
    const button = event.target.closest("button[data-action]");
    if (button) openReview(button);
  });
  connect();
});
