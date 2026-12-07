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
  for (const button of document.querySelectorAll("[data-theme-toggle]")) {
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

function view() {
  return document.body.dataset.view || "overview";
}

function liveQuery(url) {
  const params = new URLSearchParams({ view: view() });
  const loop = new URL(url, document.baseURI).searchParams.get("loop");
  if (loop && view() === "overview") params.set("loop", loop);
  return params.toString();
}

function applyMeta(meta) {
  if (!meta) return;
  for (const [name, value] of [
    ["needs", meta.dataset.needs],
    ["due", meta.dataset.due],
  ]) {
    const badge = document.querySelector(`[data-badge="${name}"]`);
    if (!badge) continue;
    badge.querySelector("[data-badge-count]").textContent = value;
    badge.hidden = value === "0" || !value;
  }
  for (const read of document.querySelectorAll("[data-read]")) {
    read.textContent = `read ${meta.dataset.read} ago`;
  }
}

function swapBoard(html) {
  const board = document.getElementById("board");
  const next = document.createElement("template");
  next.innerHTML = html;
  const meta = next.content.getElementById("board-meta");
  applyMeta(meta);
  if (board.dataset.live !== "true") {
    const old = document.getElementById("board-meta");
    if (old && meta) old.replaceWith(meta);
    return;
  }
  const open = new Set(
    [...board.querySelectorAll("details[open]")].map((d) => d.id),
  );
  const active = document.activeElement;
  let focusKey = null;
  if (active && board.contains(active)) {
    if (active.dataset.key) {
      focusKey = `[data-key="${CSS.escape(active.dataset.key)}"][data-action="${CSS.escape(active.dataset.action || "")}"]`;
    } else if (active.id) {
      focusKey = `#${CSS.escape(active.id)}`;
    } else if (active.matches("a[data-nav]")) {
      focusKey = `a[data-nav][href="${CSS.escape(active.getAttribute("href"))}"]`;
    }
  }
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
  const response = await fetch(`board?${liveQuery(location.href)}`, {
    credentials: "same-origin",
  });
  if (response.ok) swapBoard(await response.text());
}

function setLive(state, text) {
  for (const live of document.querySelectorAll("[data-live-state]")) {
    live.dataset.state = state;
    live.textContent = text;
  }
}

const shownPage = { at: "" };

const reconnect = { delay: 1000, max: 60000, source: null };

function connect() {
  if (reconnect.source) reconnect.source.close();
  const source = new EventSource(`events?${liveQuery(location.href)}`);
  reconnect.source = source;
  source.addEventListener("open", () => {
    reconnect.delay = 1000;
    setLive("live", "live");
  });
  source.addEventListener("board", (event) => {
    setLive("live", "live");
    swapBoard(event.data);
  });
  source.addEventListener("error", () => {
    if (reconnect.source !== source) return;
    setLive("off", "reconnecting");
    if (source.readyState === EventSource.CLOSED) {
      setTimeout(() => {
        if (reconnect.source === source) connect();
      }, reconnect.delay);
      reconnect.delay = Math.min(reconnect.delay * 2, reconnect.max);
    }
  });
}

async function navigate(href, push) {
  const target = new URL(href, location.href);
  const closing = document.querySelector(".loop-detail")?.dataset.key;
  const response = await fetch(`board?${liveQuery(target)}`, {
    credentials: "same-origin",
  });
  if (!response.ok) {
    location.href = target.href;
    return;
  }
  swapBoard(await response.text());
  if (push) history.pushState(null, "", target.pathname + target.search);
  shownPage.at = target.pathname + target.search;
  connect();
  const title = document.getElementById("loop-title");
  if (title) {
    title.focus();
  } else {
    const key = closing;
    const link = key
      ? document.querySelector(`a.loop-link[href="?loop=${CSS.escape(key)}"]`)
      : null;
    (link || document.getElementById("board")).focus();
  }
}

function closeOverlay() {
  if (location.hash === "#ask") {
    location.hash = "board";
    return true;
  }
  const close = document.querySelector(".loop-detail [data-close]");
  if (close) {
    navigate(close.getAttribute("href"), true);
    return true;
  }
  return false;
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
  if (document.body.dataset.mode === "remote") {
    const key = encodeURIComponent(button.dataset.key || "");
    const target = `../loops/${key}#${button.dataset.action}`;
    location.assign(new URL(target, document.baseURI));
    return;
  }
  review.key = button.dataset.key;
  review.action = button.dataset.action;
  review.loop = button.dataset.loop || "";
  review.dialog.showModal();
  prepare();
}

async function detectMode() {
  try {
    const response = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!response.ok) return;
    const info = await response.json();
    if (info.changes !== "remote") return;
    document.body.dataset.mode = "remote";
    for (const chip of document.querySelectorAll("[data-mode-chip]")) {
      chip.hidden = false;
    }
  } catch {}
}

document.addEventListener("DOMContentLoaded", () => {
  applyTheme(storedTheme());
  detectMode();
  review.dialog = document.getElementById("review");
  for (const button of document.querySelectorAll("[data-theme-toggle]")) {
    button.addEventListener("click", cycleTheme);
  }
  document
    .getElementById("review-cancel")
    .addEventListener("click", () => review.dialog.close());
  document
    .getElementById("review-confirm")
    .addEventListener("click", confirmChange);
  document.getElementById("board").addEventListener("click", (event) => {
    const button = event.target.closest("button[data-action]");
    if (button) {
      openReview(button);
      return;
    }
    const link = event.target.closest("a[data-nav]");
    if (
      link &&
      view() === "overview" &&
      !event.metaKey &&
      !event.ctrlKey &&
      !event.shiftKey &&
      event.button === 0
    ) {
      event.preventDefault();
      navigate(link.getAttribute("href"), true);
    }
  });
  shownPage.at = location.pathname + location.search;
  window.addEventListener("popstate", () => {
    const now = location.pathname + location.search;
    if (now === shownPage.at) return;
    navigate(location.href, false);
  });
  document.addEventListener("keydown", (event) => {
    if (
      event.key === "Escape" &&
      !review.dialog.open &&
      !document.querySelector(":popover-open") &&
      closeOverlay()
    ) {
      event.preventDefault();
    }
  });
  window.addEventListener("hashchange", () => {
    if (location.hash === "#ask") {
      const close = document.querySelector("#ask .ask-close");
      if (close && close.offsetParent) close.focus();
    }
  });
  connect();
});
