"use strict";

const themeKey = "looptender-studio-theme";
const themes = ["system", "light", "dark"];
const themeNames = { system: "System", light: "Light", dark: "Dark" };
const api = new URL("../api/v2/", document.baseURI);
const finished = new Set(["done", "succeeded"]);
const navigable = new Set(["overview", "work", "skills"]);
const remoteLoopActions = new Set(["pause", "stop", "resume"]);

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
  const search = new URL(url, document.baseURI).searchParams;
  const loop = search.get("loop");
  if (loop && view() === "overview") params.set("loop", loop);
  if (view() === "work") {
    for (const name of ["filter", "loop", "lane", "report"]) {
      const value = search.get(name);
      if (value) params.set(name, value);
    }
  }
  if (view() === "skills") {
    for (const name of ["filter", "q", "skill"]) {
      const value = search.get(name);
      if (value) params.set(name, value);
    }
  }
  return params.toString();
}

function applyMeta(meta) {
  if (!meta) return;
  for (const [name, value] of [
    ["needs", meta.dataset.needs],
    ["due", meta.dataset.due],
    ["work", meta.dataset.work],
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

function swapBoard(html, force = false) {
  const board = document.getElementById("board");
  const next = document.createElement("template");
  next.innerHTML = html;
  const meta = next.content.getElementById("board-meta");
  applyMeta(meta);
  if (!force && board.dataset.live !== "true") {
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
    } else if (active.dataset.accountAction && active.dataset.accountId) {
      focusKey = `[data-account-action="${CSS.escape(active.dataset.accountAction)}"][data-account-id="${CSS.escape(active.dataset.accountId)}"]`;
    } else if (active.dataset.accountAction) {
      focusKey = `[data-account-action="${CSS.escape(active.dataset.accountAction)}"]`;
    } else if (active.dataset.move && active.dataset.accountId) {
      focusKey = `[data-move="${CSS.escape(active.dataset.move)}"][data-account-id="${CSS.escape(active.dataset.accountId)}"]`;
    } else if (active.matches("[data-reserve-slider]") && active.dataset.accountId) {
      focusKey = `[data-reserve-slider][data-account-id="${CSS.escape(active.dataset.accountId)}"]`;
    } else if (active.id) {
      focusKey = `#${CSS.escape(active.id)}`;
    } else if (active.matches("a[data-nav]")) {
      focusKey = `a[data-nav][href="${CSS.escape(active.getAttribute("href"))}"]`;
    }
  }
  clearDragState();
  board.innerHTML = html;
  for (const id of open) {
    const details = document.getElementById(id);
    if (details) details.open = true;
  }
  if (focusKey) {
    const again = board.querySelector(focusKey);
    if (again) again.focus();
  }
  askDecorateAccounts();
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
  swapBoard(await response.text(), true);
  if (push) history.pushState(null, "", target.pathname + target.search);
  shownPage.at = target.pathname + target.search;
  if (view() !== "skills") {
    connect();
  }
  const title = document.getElementById("loop-title");
  if (title) {
    title.focus();
  } else if (view() !== "skills") {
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

function parseReplyBody(raw) {
  if (!raw) return null;
  try {
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === "object" ? parsed : null;
  } catch {
    return null;
  }
}

async function readReply(response) {
  const raw = (await response.text()).trim();
  const data = parseReplyBody(raw);
  if (!response.ok) {
    if (data && data.result && typeof data.result === "object") {
      return data;
    }
    const outcome =
      (data && data.outcome) || (response.status === 403 ? "refused" : "error");
    const hasDetail = Boolean(
      data &&
        (data.reason ||
          data.detail ||
          (Array.isArray(data.lines) && data.lines.length > 0)),
    );
    const text =
      (data && (data.text || data.error || data.message)) ||
      (data ? "" : raw);
    return {
      result: {
        outcome,
        text: text || (hasDetail ? "" : `The request was refused (HTTP ${response.status}).`),
        reason: (data && data.reason) || "",
        detail: (data && data.detail) || "",
        lines: data && Array.isArray(data.lines) ? data.lines : undefined,
      },
    };
  }
  return (
    data || {
      result: { outcome: "error", text: "Looptender gave an empty reply." },
    }
  );
}

async function post(path, payload, form) {
  const response = await fetch(new URL(path, api), {
    method: "POST",
    credentials: "same-origin",
    headers: {
      "Content-Type": "application/json",
      "X-Keepgoing-Form": form,
    },
    body: JSON.stringify(payload),
  });
  return readReply(response);
}

const review = {
  dialog: null,
  scope: "loop",
  key: "",
  action: "",
  loop: "",
  title: "",
  payload: null,
  preview: null,
  mode: "confirm",
};

const reviewActionTitles = {
  resume: "Resume",
  pause: "Pause",
  stop: "Stop",
  own: "Pin to own list",
  follow_standard: "Follow default order",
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

function isBareOutcomeText(text, outcome) {
  const normalized = text.toLowerCase().replace(/[.!:\s]+$/g, "");
  if (!normalized) return true;
  const normalizedOutcome = String(outcome || "")
    .toLowerCase()
    .replace(/_/g, " ");
  return (
    normalized === normalizedOutcome ||
    normalized === "refused" ||
    normalized === "failed" ||
    normalized === "error"
  );
}

function formatResultText(result) {
  const outcome = (result && result.outcome) || "error";
  const text = String((result && result.text) || "").trim();
  const detail = String(
    (result && (result.reason || result.detail || result.message || result.error)) || "",
  ).trim();
  const lines = Array.isArray(result && result.lines)
    ? result.lines
        .map((line) =>
          (Array.isArray(line) ? line.map(formatPart).join("") : String(line || "")).trim(),
        )
        .filter(Boolean)
    : [];
  const parts = [];
  if (text && !isBareOutcomeText(text, outcome)) {
    parts.push(text);
  }
  if (detail && !parts.some((p) => p.includes(detail))) {
    parts.push(detail);
  }
  for (const line of lines) {
    if (!parts.some((p) => p.includes(line))) {
      parts.push(line);
    }
  }
  if (parts.length > 0) {
    return parts.join("\n");
  }
  if (outcome === "refused") {
    return "The change was refused.";
  }
  return text || "Looptender did not complete the change.";
}

function showResult(result) {
  const parts = reviewParts();
  const normalized = result && typeof result === "object" ? result : { outcome: "error" };
  parts.result.dataset.outcome = normalized.outcome || "error";
  parts.result.textContent = formatResultText(normalized);
  if (normalized.retry || normalized.outcome === "review_again") {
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
  parts.title.textContent =
    review.title ||
    `${reviewActionTitles[review.action] || review.action} ${review.loop}`.trim();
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
    const preparePath =
      review.scope === "accounts"
        ? "accounts/prepare"
        : `loops/${encodeURIComponent(review.key)}/prepare`;
    const prepareBody =
      review.scope === "accounts"
        ? { action: review.action, ...(review.payload || {}) }
        : { action: review.action };
    const reply = await post(preparePath, prepareBody, info.form);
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
    showResult(reply.result || reply);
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
    const confirmPath =
      review.scope === "accounts"
        ? "accounts/confirm"
        : `loops/${encodeURIComponent(review.key)}/confirm`;
    const reply = await post(
      confirmPath,
      { action: review.action },
      review.preview.form,
    );
    review.preview = null;
    const result = reply.result || (reply.outcome ? reply : {
      outcome: "error",
      text: "Looptender gave no result.",
    });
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
      text: "Looptender did not answer; check before trying again.",
    });
  }
}

function openReview(button) {
  if (document.body.dataset.mode === "remote") {
    const action = button.dataset.action || "";
    if (!remoteLoopActions.has(action)) return;
    const key = encodeURIComponent(button.dataset.key || "");
    const target = `../loops/${key}#${encodeURIComponent(action)}`;
    location.assign(new URL(target, document.baseURI));
    return;
  }
  review.scope = "loop";
  review.key = button.dataset.key;
  review.action = button.dataset.action;
  review.loop = button.dataset.loop || "";
  review.title = "";
  review.payload = null;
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

function openAccountReview(action, payload, title) {
  if (document.body.dataset.mode === "remote") return;
  review.scope = "accounts";
  review.key = "";
  review.action = action;
  review.loop = "";
  review.title = title;
  review.payload = payload;
  review.dialog.showModal();
  prepare();
}

function accountRowIDs() {
  return [...document.querySelectorAll("#board table.accounts tbody tr[data-account-id]")]
    .map((row) => row.dataset.accountId)
    .filter(Boolean);
}

function moveAccountOrder(id, direction) {
  const ids = accountRowIDs();
  const index = ids.indexOf(id);
  if (index < 0) return;
  const target = direction === "up" ? index - 1 : index + 1;
  if (target < 0 || target >= ids.length) return;
  const next = [...ids];
  [next[index], next[target]] = [next[target], next[index]];
  openAccountReview("set_account_order", { ids: next }, "Save account priority order");
}

function reorderAccountRows(sourceID, targetID) {
  const ids = accountRowIDs();
  const from = ids.indexOf(sourceID);
  const to = ids.indexOf(targetID);
  if (from < 0 || to < 0 || from === to) return;
  const next = [...ids];
  const [moved] = next.splice(from, 1);
  next.splice(to, 0, moved);
  openAccountReview("set_account_order", { ids: next }, "Save account priority order");
}

let draggedAccountID = "";

function clearDragState() {
  draggedAccountID = "";
  for (const row of document.querySelectorAll("#board table.accounts tbody tr")) {
    row.classList.remove("dragging", "drag-over");
    row.draggable = false;
    delete row.dataset.dragArmed;
  }
}

function filterSkillsLive(board, rawQuery) {
  const needle = String(rawQuery || "").trim().toLowerCase();
  const items = [...board.querySelectorAll(".skill-list li.skill")];
  let shown = 0;
  for (const item of items) {
    const haystack = (item.dataset.search || item.textContent || "").toLowerCase();
    const match = !needle || haystack.includes(needle);
    item.hidden = !match;
    if (match) shown += 1;
  }
  const badge = board.querySelector("[data-skills-count]");
  if (badge) {
    const totalMatch = badge.textContent.match(/of\s+(\d+)/);
    const total = totalMatch ? totalMatch[1] : String(items.length);
    badge.textContent = `${shown} of ${total}`;
  }
  const empty = board.querySelector("[data-skills-empty]");
  if (empty) {
    empty.hidden = shown > 0;
  }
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
  const board = document.getElementById("board");
  board.addEventListener("click", (event) => {
    const button = event.target.closest("button[data-action]");
    if (button) {
      openReview(button);
      return;
    }
    const accountButton = event.target.closest("button[data-account-action]");
    if (accountButton) {
      const action = accountButton.dataset.accountAction;
      if (action === "set_default_route_order") {
        const enabled = accountButton.dataset.next === "true";
        openAccountReview(
          action,
          { enabled },
          enabled ? "Enable default route order" : "Disable default route order",
        );
        return;
      }
      if (action === "set_account_reserve") {
        const control = accountButton.closest(".reserve-control");
        const slider = control && control.querySelector("[data-reserve-slider]");
        if (!slider) return;
        const reservePercent = Number(slider.value);
        openAccountReview(
          action,
          { account: accountButton.dataset.accountId, reservePercent },
          `Change personal usage reserve for ${accountButton.dataset.accountLabel || accountButton.dataset.accountId}`,
        );
        return;
      }
    }
    const moveButton = event.target.closest("button[data-move]");
    if (moveButton && !moveButton.disabled) {
      moveAccountOrder(moveButton.dataset.accountId, moveButton.dataset.move);
      return;
    }
    const link = event.target.closest("a[data-nav]");
    if (
      link &&
      navigable.has(view()) &&
      !event.metaKey &&
      !event.ctrlKey &&
      !event.shiftKey &&
      event.button === 0
    ) {
      event.preventDefault();
      navigate(link.getAttribute("href"), true);
    }
  });
  board.addEventListener("input", (event) => {
    const skillInput = event.target.closest("[data-skills-search]");
    if (skillInput) {
      filterSkillsLive(board, skillInput.value);
      return;
    }
    const slider = event.target.closest("[data-reserve-slider]");
    if (!slider) return;
    const control = slider.closest(".reserve-control");
    if (!control) return;
    const output = control.querySelector("[data-reserve-value]");
    const save = control.querySelector('[data-account-action="set_account_reserve"]');
    if (output) output.textContent = `${slider.value}%`;
    if (save) save.hidden = Number(slider.value) === Number(slider.dataset.saved);
  });
  board.addEventListener("submit", (event) => {
    const form = event.target.closest("[data-skills-search-form]");
    if (!form || view() !== "skills") return;
    event.preventDefault();
    const params = new URLSearchParams(new FormData(form));
    for (const [k, v] of [...params.entries()]) {
      if (!String(v).trim()) params.delete(k);
    }
    const qs = params.toString();
    navigate(qs ? `skills?${qs}` : "skills", true);
  });
  board.addEventListener("pointerdown", (event) => {
    const handle = event.target.closest(".drag-handle");
    if (!handle || document.body.dataset.mode === "remote") return;
    const row = handle.closest("table.accounts tbody tr[data-account-id]");
    if (row) {
      row.dataset.dragArmed = "true";
      row.draggable = true;
    }
  });
  document.addEventListener("pointerup", () => {
    if (!draggedAccountID) clearDragState();
  });
  board.addEventListener("dragstart", (event) => {
    const row = event.target.closest("table.accounts tbody tr[data-account-id]");
    const handle = event.target.closest(".drag-handle");
    if (
      document.body.dataset.mode === "remote" ||
      !row ||
      (!handle && row.dataset.dragArmed !== "true") ||
      event.target.closest("input, button, a, label")
    ) {
      event.preventDefault();
      return;
    }
    draggedAccountID = row.dataset.accountId || "";
    if (!draggedAccountID) return;
    row.classList.add("dragging");
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = "move";
      event.dataTransfer.setData("text/plain", draggedAccountID);
      if (typeof event.dataTransfer.setDragImage === "function") {
        event.dataTransfer.setDragImage(row, 16, 16);
      }
    }
  });
  board.addEventListener("dragover", (event) => {
    if (!draggedAccountID) return;
    const row = event.target.closest("table.accounts tbody tr[data-account-id]");
    if (!row || row.dataset.accountId === draggedAccountID) return;
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = "move";
    for (const other of board.querySelectorAll("table.accounts tbody tr.drag-over")) {
      if (other !== row) other.classList.remove("drag-over");
    }
    row.classList.add("drag-over");
  });
  board.addEventListener("dragleave", (event) => {
    const row = event.target.closest("table.accounts tbody tr[data-account-id]");
    if (row && !row.contains(event.relatedTarget)) {
      row.classList.remove("drag-over");
    }
  });
  board.addEventListener("drop", (event) => {
    if (!draggedAccountID) return;
    const row = event.target.closest("table.accounts tbody tr[data-account-id]");
    const sourceID = draggedAccountID;
    clearDragState();
    if (!row) return;
    event.preventDefault();
    const targetID = row.dataset.accountId || "";
    if (targetID && targetID !== sourceID) {
      reorderAccountRows(sourceID, targetID);
    }
  });
  board.addEventListener("dragend", clearDragState);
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

const askKey = "looptender-ask-conversation";
const askCompanies = {
  "claude-code": "Anthropic",
  codex: "OpenAI",
  antigravity: "Google",
  cursor: "xAI",
};
const askOutcomes = {
  limit: "All Ask routes are at a limit.",
  refused: "The provider refused this question.",
  unknown: "Ask could not answer.",
  tool_cap: "Ask reached its limit of reads for one question.",
  time_cap: "Ask stopped: the question took too long.",
  stopped: "Stopped.",
  unavailable: "Ask could not use this route.",
};
const ask = { info: null, settings: null, settingsError: "", conv: "", source: null, pending: false };

function askEl(id) {
  return document.getElementById(id);
}

function modelLabel(model) {
  const words = String(model || "")
    .toLowerCase()
    .replace(/^claude-/, "")
    .split("-")
    .filter(Boolean);
  const name = words.filter((w) => !/^[0-9]/.test(w)).map((w) => w[0].toUpperCase() + w.slice(1));
  const version = words.filter((w) => /^[0-9]/.test(w));
  const out = name.join(" ") + (version.length ? ` ${version.join(".")}` : "");
  return out.trim() || model;
}

function clockText(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

function askStoredConversation() {
  try {
    return sessionStorage.getItem(askKey) || "";
  } catch {
    return "";
  }
}

function askRemember(conv) {
  ask.conv = conv;
  try {
    if (conv) sessionStorage.setItem(askKey, conv);
    else sessionStorage.removeItem(askKey);
  } catch {}
}

async function askFetch(path, body) {
  const options = { credentials: "same-origin", headers: { Accept: "application/json" } };
  if (body !== undefined) {
    options.method = "POST";
    options.headers["Content-Type"] = "application/json";
    options.headers["X-Keepgoing-Form"] = (ask.info && ask.info.form) || "";
    options.body = JSON.stringify(body);
  }
  const response = await fetch(new URL(path, api), options);
  const raw = (await response.text()).trim();
  const data = parseReplyBody(raw);
  const error =
    (data &&
      (data.error ||
        data.reason ||
        data.detail ||
        data.message ||
        (data.result && formatResultText(data.result)))) ||
    (!response.ok && !data ? raw : "");
  return { ok: response.ok, status: response.status, data, error };
}

function askSetState(text, live) {
  askEl("ask-state-text").textContent = text;
  document.querySelector("#ask .ask-state").dataset.state = live || "off";
}

function askEnableInput(on) {
  askEl("ask-input").disabled = !on;
  askEl("ask-send").disabled = !on;
}

async function askRefresh() {
  const reply = await askFetch("").catch(() => null);
  ask.info = reply && reply.ok ? reply.data : null;
  const state = ask.info && ask.info.ask;
  const settingsButton = askEl("ask-settings-open");
  if (!state) {
    askSetState("Ask is not available in this session", "unavailable");
    askEnableInput(false);
    settingsButton.hidden = true;
    askEl("ask-setup").hidden = true;
    askEl("ask-privacy").hidden = true;
    return;
  }
  settingsButton.hidden = false;
  const route = state.route || "";
  const texts = {
    off: "Ask is off · choose a route",
    no_route: "Ask cannot reach its route · check settings",
    ready: route ? `Ready · ${route}` : "Ready",
    answering: "Answering…",
    at_limit: "Ask is at its limit",
  };
  askSetState(texts[state.state] || state.state, state.state);
  askEnableInput(state.state === "ready" && !ask.pending);
  if (state.state === "off") {
    await askOpenSettings(true);
  }
  await askLoadSettings();
  askDecorateAccounts();
}

async function askLoadSettings() {
  const reply = await askFetch("ask/settings").catch(() => null);
  if (!reply || !reply.ok) {
    ask.settings = null;
    if (reply && !reply.ok) {
      ask.settingsError =
        reply.error ||
        (reply.status === 403
          ? "Ask settings require a person's local session."
          : `Could not load Ask settings (HTTP ${reply.status}).`);
    } else {
      ask.settingsError = "Could not load Ask settings.";
    }
    return;
  }
  ask.settingsError = "";
  ask.settings = reply.data;
  const privacy = askEl("ask-privacy");
  const first = ask.settings.config.routes[0];
  if (first) {
    const choice = ask.settings.choices.find((c) => c.account === first.account);
    const company = choice ? askCompanies[choice.provider] || "the account's provider" : "the account's provider";
    privacy.textContent = `Answers come from ${modelLabel(first.model)} · ${choice ? choice.label : first.account}. Questions and what Ask reads go to ${company}.`;
    privacy.hidden = false;
  } else {
    privacy.hidden = true;
  }
}

function askOption(select, value, text, selected) {
  const option = document.createElement("option");
  option.value = value;
  option.textContent = text;
  option.selected = Boolean(selected);
  select.append(option);
}

function askFillModels() {
  const s = ask.settings;
  const account = askEl("ask-account").value;
  const choice = s.choices.find((c) => c.account === account);
  const routes = s.config.routes;
  const current = routes[0] && routes[0].account === account ? routes[0].model : "";
  const larger = routes[1] && routes[1].account === account ? routes[1].model : "";
  const suggested = s.suggested && s.suggested.account === account ? s.suggested.model : "";
  const model = askEl("ask-model");
  const largerSelect = askEl("ask-larger");
  model.replaceChildren();
  largerSelect.replaceChildren();
  askOption(largerSelect, "", "no larger model", !larger);
  for (const m of (choice && choice.models) || []) {
    askOption(model, m, modelLabel(m) + (m === suggested ? " (suggested)" : ""), m === (current || suggested));
    askOption(largerSelect, m, modelLabel(m), m === larger);
  }
}

async function askOpenSettings(open) {
  const setup = askEl("ask-setup");
  const button = askEl("ask-settings-open");
  if (!open) {
    setup.hidden = true;
    button.setAttribute("aria-expanded", "false");
    return;
  }
  await askLoadSettings();
  const s = ask.settings;
  if (!s) {
    if (ask.settingsError) {
      askEl("ask-account").replaceChildren();
      askEl("ask-model").replaceChildren();
      askEl("ask-larger").replaceChildren();
      askEl("ask-setup-note").textContent = ask.settingsError;
      askEl("ask-save").disabled = true;
      askEl("ask-turn-off").hidden = true;
      askEl("ask-setup-result").textContent = "";
      setup.hidden = false;
      button.setAttribute("aria-expanded", "true");
    }
    return;
  }
  const account = askEl("ask-account");
  account.replaceChildren();
  const chosen = (s.config.routes[0] && s.config.routes[0].account) || (s.suggested && s.suggested.account) || "";
  const usable = s.choices.filter((c) => c.supported);
  for (const c of usable) {
    const room = c.weeklyRemainingPercent == null ? "" : ` · ${Math.round(c.weeklyRemainingPercent)}% of the week left`;
    askOption(account, c.account, `${c.label}${room}`, c.account === chosen);
  }
  const held = s.choices.filter((c) => !c.supported).map((c) => c.label);
  askEl("ask-setup-note").textContent = usable.length
    ? held.length
      ? `Ask cannot answer on ${held.join(", ")} yet.`
      : ""
    : "No account Ask can answer on is set up yet. Add one in Accounts.";
  askFillModels();
  askEl("ask-cap-calls").value = s.config.caps.toolCalls;
  askEl("ask-cap-seconds").value = s.config.caps.seconds;
  askEl("ask-cap-day").value = s.config.caps.perDay;
  askEl("ask-dontkeep").checked = s.config.retention.dontKeep;
  const on = s.config.routes.length > 0;
  askEl("ask-save").textContent = on ? "Save" : "Turn on";
  askEl("ask-save").disabled = usable.length === 0;
  askEl("ask-turn-off").hidden = !on;
  askEl("ask-setup-result").textContent = "";
  setup.hidden = false;
  button.setAttribute("aria-expanded", "true");
}

async function askSaveSettings(routes) {
  const s = ask.settings;
  const config = {
    routes,
    caps: {
      toolCalls: Number(askEl("ask-cap-calls").value),
      seconds: Number(askEl("ask-cap-seconds").value),
      perDay: Number(askEl("ask-cap-day").value),
    },
    retention: {
      days: s.config.retention.days,
      conversations: s.config.retention.conversations,
      dontKeep: askEl("ask-dontkeep").checked,
    },
  };
  const reply = await askFetch("ask/settings", { config });
  askEl("ask-setup-result").textContent = reply.ok
    ? "Saved."
    : (reply.data && reply.data.error) || `Not saved (HTTP ${reply.status}).`;
  if (reply.ok) {
    if (config.retention.dontKeep) askClearLog();
    await askOpenSettings(false);
    await askRefresh();
  }
}

function askRoutesFromForm() {
  const account = askEl("ask-account").value;
  const model = askEl("ask-model").value;
  if (!account || !model) return null;
  const suggested = ask.settings.suggested;
  const effort = suggested && suggested.account === account && suggested.model === model ? suggested.effort : "";
  const routes = [{ account, model, effort }];
  const larger = askEl("ask-larger").value;
  if (larger && larger !== model) routes.push({ account, model: larger });
  return routes;
}

function askClearLog() {
  askEl("ask-log").replaceChildren();
  askRemember("");
}

function askPartNode(part) {
  if (part.loop) {
    const a = document.createElement("a");
    a.href = `./?loop=${encodeURIComponent(part.loop)}`;
    a.className = "ask-ref";
    a.textContent = part.loop;
    return a;
  }
  if (part.record) {
    const a = document.createElement("a");
    a.href = `memory?record=${encodeURIComponent(part.record)}`;
    a.className = "ask-ref mono";
    a.textContent = part.record;
    return a;
  }
  if (part.account) {
    const span = document.createElement("span");
    span.className = "ask-ref";
    span.textContent = part.account;
    return span;
  }
  return document.createTextNode(part.t || "");
}

function askTurnNode(ex) {
  let item = document.querySelector(`#ask-log [data-exchange="${CSS.escape(ex.id)}"]`);
  if (!item) {
    item = document.createElement("li");
    item.className = "ask-turn";
    item.dataset.exchange = ex.id;
    askEl("ask-log").append(item);
  }
  item.replaceChildren();
  const q = document.createElement("p");
  q.className = "ask-q";
  q.textContent = ex.question;
  item.append(q);
  const a = document.createElement("div");
  a.className = "ask-a";
  if (ex.outcome === "answering") {
    a.textContent = "Reading…";
    a.dataset.state = "answering";
  } else if (ex.outcome === "answered" && ex.answer) {
    a.append(...ex.answer.parts.map(askPartNode));
  } else {
    a.dataset.state = "problem";
    let text = askOutcomes[ex.outcome] || "Ask could not answer.";
    if (ex.outcome === "limit" && ex.limitResetsAt) text += ` The first resets at ${clockText(ex.limitResetsAt)}.`;
    if (ex.outcome === "unknown" && ex.errorClass) text += ` (${ex.errorClass})`;
    a.textContent = text;
  }
  item.append(a);
  if (ex.outcome === "answered" && ex.answer) {
    const sources = document.createElement("ul");
    sources.className = "ask-sources";
    sources.setAttribute("aria-label", "Sources");
    const list = ex.answer.sources.length ? ex.answer.sources : [null];
    for (const src of list) {
      const li = document.createElement("li");
      li.className = "chip";
      li.textContent = src ? `${src.label} · read ${clockText(src.readAt)}` : "no source";
      sources.append(li);
    }
    item.append(sources);
  }
  if (ex.outcome !== "answering") {
    const meta = document.createElement("p");
    meta.className = "ask-meta";
    if (ex.route && ex.route.model) {
      meta.append(document.createTextNode(`${modelLabel(ex.route.model)} · ${ex.route.label || ex.route.account}`));
    }
    const routes = ask.settings ? ask.settings.config.routes : [];
    if (routes.length > (ex.routeIndex || 0) + 1) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "btn quiet";
      button.dataset.larger = ex.id;
      button.textContent = "Ask a larger model";
      meta.append(button);
    }
    item.append(meta);
  }
  item.scrollIntoView({ block: "nearest" });
}

function askWatch(conv) {
  if (ask.source) ask.source.close();
  const source = new EventSource(new URL(`ask/${encodeURIComponent(conv)}/events`, api), { withCredentials: true });
  ask.source = source;
  source.addEventListener("conversation", (event) => {
    const c = JSON.parse(event.data);
    for (const ex of c.exchanges) askTurnNode(ex);
    const last = c.exchanges[c.exchanges.length - 1];
    if (!last || last.outcome !== "answering") askFinish();
  });
  source.addEventListener("exchange", (event) => {
    askTurnNode(JSON.parse(event.data));
    askFinish();
  });
  source.addEventListener("error", () => {
    if (source.readyState === EventSource.CLOSED) askFinish();
  });
}

function askFinish() {
  if (ask.source) {
    ask.source.close();
    ask.source = null;
  }
  ask.pending = false;
  askEl("ask-stop").hidden = true;
  askRefresh();
}

async function askSend(body) {
  ask.pending = true;
  askEnableInput(false);
  let reply = await askFetch("ask", body);
  if (reply.status === 404 && body.conversation) {
    askClearLog();
    delete body.conversation;
    reply = await askFetch("ask", body);
  }
  if (!reply.ok) {
    ask.pending = false;
    askSetState((reply.data && reply.data.error) || `Ask refused the question (HTTP ${reply.status}).`, "problem");
    askEnableInput(Boolean(ask.info && ask.info.ask && ask.info.ask.state === "ready"));
    return false;
  }
  askRemember(reply.data.conversation);
  askSetState("Answering…", "answering");
  askEl("ask-stop").hidden = false;
  askWatch(reply.data.conversation);
  return true;
}

function askDecorateAccounts() {
  if (view() !== "accounts" || !ask.info || !ask.info.ask) return;
  askFetch("ask").then((reply) => {
    if (!reply.ok) return;
    for (const old of document.querySelectorAll(".ask-use")) old.remove();
    for (const c of reply.data.byAccount || []) {
      const row = document.querySelector(`tr[data-account="${CSS.escape(c.label || "")}"] th`);
      if (!row) continue;
      const use = document.createElement("span");
      use.className = "ask-use";
      use.textContent = `Ask · ${c.questions} ${c.questions === 1 ? "question" : "questions"} today`;
      row.append(use);
    }
  });
}

function askInit() {
  const form = askEl("ask-form");
  if (!form) return;
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const input = askEl("ask-input");
    const question = input.value.trim();
    if (!question || ask.pending) return;
    const body = { question };
    if (ask.conv) body.conversation = ask.conv;
    if (await askSend(body)) input.value = "";
  });
  askEl("ask-stop").addEventListener("click", () => {
    if (ask.conv) askFetch(`ask/${encodeURIComponent(ask.conv)}/stop`, {});
  });
  askEl("ask-log").addEventListener("click", (event) => {
    const button = event.target.closest("button[data-larger]");
    if (button && ask.conv && !ask.pending) askSend({ conversation: ask.conv, larger: button.dataset.larger });
  });
  askEl("ask-settings-open").addEventListener("click", () => {
    askOpenSettings(askEl("ask-setup").hidden);
  });
  askEl("ask-account").addEventListener("change", askFillModels);
  askEl("ask-setup").addEventListener("submit", (event) => {
    event.preventDefault();
    const routes = askRoutesFromForm();
    if (routes) askSaveSettings(routes);
  });
  askEl("ask-turn-off").addEventListener("click", () => askSaveSettings([]));
  askEl("ask-clear").addEventListener("click", async () => {
    const reply = await askFetch("ask/clear", {});
    askEl("ask-setup-result").textContent = reply.ok ? "History cleared." : "History could not be cleared.";
    if (reply.ok) askClearLog();
  });
  ask.conv = askStoredConversation();
  askRefresh().then(() => {
    if (ask.conv && ask.info && ask.info.ask) {
      askFetch(`ask/${encodeURIComponent(ask.conv)}`).then((reply) => {
        if (!reply.ok) {
          askRemember("");
          return;
        }
        for (const ex of reply.data.exchanges) askTurnNode(ex);
        const last = reply.data.exchanges[reply.data.exchanges.length - 1];
        if (last && last.outcome === "answering") {
          ask.pending = true;
          askEnableInput(false);
          askEl("ask-stop").hidden = false;
          askWatch(ask.conv);
        }
      });
    }
  });
}

document.addEventListener("DOMContentLoaded", askInit);
