"use strict";

const themeKey = "looptender-studio-theme";
const themes = ["system", "light", "dark"];
const themeNames = { system: "System", light: "Light", dark: "Dark" };
const api = new URL("../api/v2/", document.baseURI);
let canMove = false;
const finished = new Set(["done", "succeeded"]);
const closedQuestions = new Set(["question_changed", "as_limit_not_offered", "window_reset"]);
const autosave = { entries: new Map(), holding: false, deferred: null };
const navigable = new Set(["overview", "work", "skills"]);
const remoteLoopActions = new Set(["pause", "stop", "resume"]);

function applyTheme(theme) {
  const root = document.documentElement;
  if (theme === "system") {
    root.removeAttribute("data-theme");
  } else {
    root.setAttribute("data-theme", theme);
  }
  for (const name of document.querySelectorAll("[data-theme-toggle] [data-theme-name]")) {
    name.textContent = themeNames[theme];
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
  if (view() === "accounts") {
    const account = search.get("account");
    if (account) params.set("account", account);
  }
  if (view() === "skills") {
    for (const name of ["filter", "q", "route", "skill"]) {
      const value = search.get(name);
      if (value) params.set(name, value);
    }
  }
  return params.toString();
}

function applyMeta(meta) {
  if (!meta) return;
  noteNotices(meta);
  for (const [name, value] of [
    ["due", meta.dataset.due],
    ["work", meta.dataset.work],
  ]) {
    const badge = document.querySelector(`[data-badge="${name}"]`);
    if (!badge) continue;
    const unknown = value === "unknown";
    badge.querySelector("[data-badge-count]").textContent = unknown ? "?" : value;
    badge.hidden = value === "0" || !value;
    if (name !== "due") continue;
    badge.classList.toggle("unknown", unknown);
    badge.classList.toggle("attn", !unknown);
    badge.querySelector("[data-badge-words]").textContent = unknown ? " due items could not be read" : " due";
    if (unknown) badge.title = "Due items could not be read.";
    else badge.removeAttribute("title");
  }
}

function swapBoard(html, force = false) {
  if (autosave.holding) {
    autosave.deferred = { html, force: force || Boolean(autosave.deferred && autosave.deferred.force) };
    return;
  }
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
    if (active.dataset.asLimit) {
      focusKey = `[data-as-limit="${CSS.escape(active.dataset.asLimit)}"]`;
    } else if (active.dataset.key && active.dataset.route) {
      focusKey = `[data-key="${CSS.escape(active.dataset.key)}"][data-route="${CSS.escape(active.dataset.route)}"]`;
    } else if (active.dataset.key) {
      focusKey = `[data-key="${CSS.escape(active.dataset.key)}"][data-action="${CSS.escape(active.dataset.action || "")}"]:not([data-as-limit])`;
    } else if (active.matches("[data-account-connect]")) {
      focusKey = "[data-account-connect]";
    } else if (active.matches("[data-account-refresh]") && active.dataset.accountId) {
      focusKey = `[data-account-refresh][data-account-id="${CSS.escape(active.dataset.accountId)}"]`;
    } else if (active.dataset.accountAction && active.dataset.accountId) {
      focusKey = `[data-account-action="${CSS.escape(active.dataset.accountAction)}"][data-account-id="${CSS.escape(active.dataset.accountId)}"]`;
    } else if (active.dataset.accountAction) {
      focusKey = `[data-account-action="${CSS.escape(active.dataset.accountAction)}"]`;
    } else if (active.dataset.move && active.dataset.accountId) {
      focusKey = `[data-move="${CSS.escape(active.dataset.move)}"][data-account-id="${CSS.escape(active.dataset.accountId)}"]`;
    } else if (active.matches("[data-reserve-slider]") && active.dataset.accountId) {
      focusKey = `[data-reserve-slider][data-account-id="${CSS.escape(active.dataset.accountId)}"]`;
    } else if (active.matches("[data-account-selected] > th")) {
      focusKey = "[data-account-selected] > th";
    } else if (active.id) {
      focusKey = `#${CSS.escape(active.id)}`;
    } else if (active.matches("a[data-nav]")) {
      focusKey = `a[data-nav][href="${CSS.escape(active.getAttribute("href"))}"]`;
    }
  }
  const wtInput = board.querySelector("[data-wt-input]");
  if (wtInput) {
    workChat.draftText = wtInput.value;
  }
  clearDragState();
  const previous = board.querySelector("[data-loop-diagnostics]");
  const scrollTop = previous?.closest(".loop-detail").scrollTop;
  board.innerHTML = html;
  syncDeviceActivity();
  syncMenuLoginAsk();
  syncLoopDiagnostics(previous);
  syncCarryOn();
  if (previous?.isConnected) previous.closest(".loop-detail").scrollTop = scrollTop;
  mountWorkTable();
  if (view() === "skills") mountSkills();
  mountMovePicks();
  showLocalTimes();
  for (const id of open) {
    const details = document.getElementById(id);
    if (details) details.open = true;
  }
  workChatSync();
  workDiffSync();
  workCheckpointSync();
  if (view() === "overview") {
    loadApprovals();
  }
  limitSummarySync();
  autosaveSync();
  syncDeviceName();
  if (focusKey) {
    const again = board.querySelector(focusKey);
    if (view() === "work" && (!again || again.disabled || again.closest("[hidden]"))) {
      const fallback = again?.closest("tr:not([hidden])")?.querySelector(".loop-link");
      (fallback || board.querySelector(".filters [aria-current]") || board).focus();
    } else if (again) again.focus({ preventScroll: Boolean(previous?.contains(again)) });
  }
  askDecorateAccounts();
  syncSheetModal();
}

function setupReadingSpace() {
  const rail = document.querySelector("#reading-divider");
  if (!rail) return;
  const desktop = window.matchMedia("(min-width: 1180px)");
  const sizeKey = "looptender-studio-reading-width";
  const hideKey = "looptender-studio-hide-ask";
  const body = document.body;
  const askPanel = document.getElementById("ask");
  const close = askPanel.querySelector(".ask-close");
  let preferred = 0;
  let hidden = false;
  try {
    const stored = Number(localStorage.getItem(sizeKey));
    if (stored >= 310 && stored <= 820) preferred = stored;
    hidden = localStorage.getItem(hideKey) === "yes";
  } catch {}

  function paint(width = preferred) {
    const max = Math.min(820, Math.floor(window.innerWidth * 0.47), window.innerWidth - 858);
    const normal = Math.max(320, Math.min(380, Math.round(window.innerWidth * 0.26)));
    const value = Math.max(310, Math.min(max, Math.round(width || normal)));
    body.style.setProperty("--reading-space", value + "px");
    rail.setAttribute("aria-valuemax", String(Math.max(310, max)));
    rail.setAttribute("aria-valuenow", String(value));
    rail.setAttribute("aria-valuetext", value + " pixels");
  }

  function choose(width) {
    paint(width);
    preferred = width ? Number(rail.getAttribute("aria-valuenow")) : 0;
    try { localStorage.setItem(sizeKey, String(preferred)); } catch {}
  }

  function collapse(next) {
    hidden = next;
    body.classList.toggle("ask-collapsed", next);
    try { localStorage.setItem(hideKey, next ? "yes" : "no"); } catch {}
  }

  rail.hidden = false;
  paint();
  if (location.hash === "#ask") hidden = false;
  body.classList.toggle("ask-collapsed", hidden);
  window.addEventListener("resize", () => paint());
  rail.addEventListener("pointerdown", (event) => {
    if (event.isPrimary && event.button === 0) rail.setPointerCapture(event.pointerId);
  });
  rail.addEventListener("pointermove", (event) => {
    if (rail.hasPointerCapture(event.pointerId)) paint(window.innerWidth - event.clientX);
  });
  rail.addEventListener("pointerup", (event) => {
    if (rail.hasPointerCapture(event.pointerId)) choose(window.innerWidth - event.clientX);
  });
  rail.addEventListener("pointercancel", () => paint());
  rail.addEventListener("dblclick", () => choose(0));
  rail.addEventListener("keydown", (event) => {
    const size = Number(rail.getAttribute("aria-valuenow"));
    const values = { ArrowLeft: size + 24, ArrowRight: size - 24, Home: 310, End: 820, Enter: 0 };
    if (!Object.hasOwn(values, event.key)) return;
    event.preventDefault();
    choose(values[event.key]);
  });
  close.addEventListener("click", (event) => {
    if (!desktop.matches) return;
    event.preventDefault();
    if (location.hash === "#ask") history.replaceState(null, "", location.pathname + location.search);
    collapse(true);
    document.querySelector(".ask-open")?.focus({ preventScroll: true });
  });
  window.addEventListener("hashchange", () => {
    if (desktop.matches && location.hash === "#ask") {
      collapse(false);
      close.focus({ preventScroll: true });
    }
  });
}

function setupNavMore() {
  const nav = document.querySelector("nav.side");
  const button = nav && nav.querySelector(".nav-more");
  if (!button) return;
  nav.dataset.more = "";
  const setOpen = (open) => {
    if (open) nav.dataset.moreOpen = "";
    else delete nav.dataset.moreOpen;
    button.setAttribute("aria-expanded", open ? "true" : "false");
  };
  button.addEventListener("click", () => setOpen(!("moreOpen" in nav.dataset)));
  nav.addEventListener("click", (event) => {
    if (event.target.closest(".nav-extra a")) setOpen(false);
  });
  document.addEventListener("click", (event) => {
    if ("moreOpen" in nav.dataset && !nav.contains(event.target)) setOpen(false);
  });
  nav.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && "moreOpen" in nav.dataset) {
      event.stopPropagation();
      setOpen(false);
      button.focus();
    }
  });
  nav.addEventListener("focusout", (event) => {
    if ("moreOpen" in nav.dataset && event.relatedTarget && !nav.contains(event.relatedTarget)) setOpen(false);
  });
}

function setupNavLabels() {
  const nav = document.querySelector("nav.side");
  if (!nav) return;
  const place = (link) => {
    const box = link.getBoundingClientRect();
    link.style.setProperty("--nav-label-at", `${box.top + box.height / 2}px`);
  };
  const placeFor = (event) => {
    const link = event.target.closest(".side-nav a");
    if (link) place(link);
  };
  nav.addEventListener("pointerover", placeFor);
  nav.addEventListener("focusin", placeFor);
  const placeShown = () => nav.querySelectorAll(".side-nav a:hover, .side-nav a:focus-visible").forEach(place);
  nav.addEventListener("scroll", placeShown, { passive: true });
  window.addEventListener("resize", placeShown);
}

function syncScrollCue(box) {
  const room = box.scrollWidth - box.clientWidth;
  const scrollable = room > 1 && getComputedStyle(box).overflowX !== "visible";
  const before = Math.abs(box.scrollLeft);
  const after = room - before;
  box.toggleAttribute("data-cue-end", scrollable && after > 1);
  box.toggleAttribute("data-cue-start", scrollable && before > 1);
  box.style.setProperty("--cue-end", `${Math.round(Math.min(72, Math.max(16, after)))}px`);
  box.style.setProperty("--cue-start", `${Math.round(Math.min(72, Math.max(16, before)))}px`);
}

function syncScrollCues() {
  for (const box of document.querySelectorAll(".scroll")) syncScrollCue(box);
}

function revealAccountControl(event) {
  const target = event.target;
  const cell = target.closest("table.accounts tr > :not(:first-child)");
  const box = cell?.closest(".scroll");
  if (!box?.scrollLeft || !target.matches(":focus-visible")) return;
  const name = cell.parentElement.cells[0].getBoundingClientRect();
  const control = target.getBoundingClientRect();
  const rtl = getComputedStyle(box).direction === "rtl";
  const gap = rtl ? name.left - control.right : control.left - name.right;
  if (gap < 6) box.scrollLeft += rtl ? 6 - gap : gap - 6;
}

function setupScrollCues() {
  document.addEventListener("focusin", revealAccountControl);
  let queued = false;
  const queue = () => {
    if (queued) return;
    queued = true;
    requestAnimationFrame(() => {
      queued = false;
      syncScrollCues();
    });
  };
  document.addEventListener(
    "scroll",
    (event) => {
      if (event.target instanceof Element && event.target.matches(".scroll")) syncScrollCue(event.target);
    },
    true,
  );
  window.addEventListener("resize", queue);
  const board = document.getElementById("board");
  if (board) new MutationObserver(queue).observe(board, { childList: true, subtree: true });
  queue();
}

const boardVersion = { seq: 0 };

async function refreshBoard() {
  const seq = ++boardVersion.seq;
  const response = await fetch(`board?${liveQuery(shownPage.at)}`, {
    credentials: "same-origin",
  });
  if (!response.ok) return;
  const html = await response.text();
  if (seq === boardVersion.seq) swapBoard(html);
}

const liveness = { state: "connecting", lastBoard: Date.now(), stallAfter: 45000 };

function liveAge(ms) {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  return `${Math.floor(s / 3600)}h`;
}

function renderLive() {
  const since = Date.now() - liveness.lastBoard;
  let state = liveness.state;
  if (state === "live" && since >= liveness.stallAfter) {
    state = "stalled";
  }
  let short = "";
  let detail = "";
  if (state === "off" || state === "stalled") {
    short = since >= 60000 ? `Not updating · ${liveAge(since)}` : "Not updating";
    detail = state === "off"
      ? "Reconnecting; if this stays, check that Looptender is running, then reload the page."
      : "Updates have stopped; reload the page.";
  }
  for (const live of document.querySelectorAll("[data-live-state]")) {
    live.dataset.state = state;
    if (!short) {
      if (live.firstChild) live.replaceChildren();
      live.removeAttribute("title");
      continue;
    }
    const title = `Last read ${liveAge(since)} ago. ${detail}`;
    if (live.title !== title) live.title = title;
    let text = live.querySelector(".live-text");
    if (!text) {
      const mark = document.createElement("span");
      mark.className = "live-mark";
      mark.setAttribute("aria-hidden", "true");
      text = document.createElement("span");
      text.className = "live-text";
      const more = document.createElement("span");
      more.className = "visually-hidden live-detail";
      const reload = document.createElement("button");
      reload.type = "button";
      reload.className = "btn quiet small live-reload";
      reload.textContent = "Reload";
      reload.addEventListener("click", () => location.reload());
      live.replaceChildren(mark, text, more, reload);
    }
    if (text.textContent !== short) text.textContent = short;
    const more = live.querySelector(".live-detail");
    if (more.textContent !== `. ${detail}`) more.textContent = `. ${detail}`;
  }
}

function setLive(state) {
  if (state === "live") liveness.lastBoard = Date.now();
  liveness.state = state;
  renderLive();
}

setInterval(renderLive, 5000);

const shownPage = { at: "" };

const pageIntent = { seq: 0, address: "", recovering: false };

function beginPageIntent() {
  if (pageIntent.recovering) window.stop();
  pageIntent.recovering = false;
  return ++pageIntent.seq;
}

function cancelPageIntent() {
  pageIntent.seq++;
}

function commitPageIntent(target, push) {
  if (push) history.pushState(null, "", target.pathname + target.search);
  shownPage.at = target.pathname + target.search;
  pageIntent.address = shownPage.at;
}

function recoverPage(target, push) {
  cancelPageIntent();
  pageIntent.recovering = true;
  if (push) location.assign(target.href);
  else location.reload();
}

async function readPage(url, seq, target, push) {
  let html = null;
  try {
    const response = await fetch(url, { credentials: "same-origin" });
    if (response.ok) html = await response.text();
  } catch {}
  if (seq !== pageIntent.seq) return null;
  if (html === null) recoverPage(target, push);
  return html;
}

function syncMemorySelection(recordId) {
  for (const item of document.querySelectorAll(".mem-l [data-record]")) {
    const selected = Boolean(recordId) && item.dataset.record === recordId;
    item.classList.toggle("selected", selected);
    const link = item.querySelector("a[data-memory-record]");
    if (link) {
      if (selected) link.setAttribute("aria-current", "true");
      else link.removeAttribute("aria-current");
    }
  }
}

async function openMemoryRecord(href, push, opener) {
  const target = new URL(href, location.href);
  const seq = beginPageIntent();
  const fragURL = new URL("memory/record", location.href);
  fragURL.search = target.search;
  if (!fragURL.searchParams.get("record") && fragURL.searchParams.get("q")) {
    const first = document.querySelector(".results .result[data-record]")?.dataset.record;
    if (first) fragURL.searchParams.set("record", first);
  }
  const html = await readPage(fragURL, seq, target, push);
  if (html === null) return;
  const parsed = new DOMParser().parseFromString(html, "text/html");
  const nextAside = parsed.querySelector("aside.mem-r");
  const currentAside = document.querySelector("aside.mem-r");
  if (!nextAside || !currentAside) {
    recoverPage(target, push);
    return;
  }
  const listPosition = opener?.closest(".mem-l") ? window.scrollY : null;
  const imported = document.importNode(nextAside, true);
  currentAside.replaceWith(imported);
  imported.scrollTop = 0;
  if (window.matchMedia("(max-width: 1100px)").matches) {
    const back = el("button", "btn quiet small", "Back to list");
    back.type = "button";
    back.classList.add("memory-back");
    back.addEventListener("click", () => {
      if (listPosition !== null && opener.isConnected) {
        opener.focus({ preventScroll: true });
        window.scrollTo(0, listPosition);
        const box = opener.getBoundingClientRect();
        if (box.bottom < 70 || box.top > window.innerHeight - 80) opener.scrollIntoView({ block: "center" });
        return;
      }
      const selected = document.querySelector(".mem-l a[aria-current=true]");
      const target = selected || document.getElementById("memory-q");
      target?.focus();
      target?.scrollIntoView({ block: "center" });
    });
    imported.prepend(back);
    imported.focus({ preventScroll: true });
    imported.scrollIntoView({ block: "start" });
  }
  const recordId = imported.dataset.recordId || fragURL.searchParams.get("record") || "";
  syncMemorySelection(recordId);
  commitPageIntent(target, push);
}

const reconnect = { delay: 1000, max: 60000, source: null };

function connect() {
  if (reconnect.source) reconnect.source.close();
  const source = new EventSource(`events?${liveQuery(shownPage.at)}`);
  reconnect.source = source;
  source.addEventListener("open", () => {
    reconnect.delay = 1000;
    setLive("live");
  });
  source.addEventListener("board", (event) => {
    boardVersion.seq++;
    setLive("live");
    swapBoard(event.data);
  });
  source.addEventListener("error", () => {
    if (reconnect.source !== source) return;
    setLive("off");
    if (source.readyState === EventSource.CLOSED) {
      setTimeout(() => {
        if (reconnect.source === source) connect();
      }, reconnect.delay);
      reconnect.delay = Math.min(reconnect.delay * 2, reconnect.max);
    }
  });
}

const sheetState = { opener: null, inert: [] };

function sheetIsModal(layer) {
  const scrim = layer?.querySelector(":scope > .scrim");
  return Boolean(scrim) && getComputedStyle(scrim).display !== "none";
}

function syncSheetModal() {
  for (const node of sheetState.inert) node.inert = false;
  sheetState.inert = [];
  const layer = document.querySelector(".loop-layer");
  const sheet = layer?.querySelector(".loop-detail");
  if (!sheet) return;
  if (!sheetIsModal(layer)) {
    sheet.removeAttribute("role");
    sheet.removeAttribute("aria-modal");
    return;
  }
  sheet.setAttribute("role", "dialog");
  sheet.setAttribute("aria-modal", "true");
  for (let node = layer; node && node !== document.body; node = node.parentElement) {
    for (const sibling of node.parentElement.children) {
      if (sibling !== node) inertOutsideSheet(sibling);
    }
  }
}

const sheetKeepsLive = "[data-live-state]";

function inertOutsideSheet(node) {
  if (node.inert || node.matches("dialog, script, template, #toast")) return;
  if (node.matches(sheetKeepsLive)) return;
  if (node.querySelector(sheetKeepsLive)) {
    for (const child of node.children) inertOutsideSheet(child);
    return;
  }
  node.inert = true;
  sheetState.inert.push(node);
}

function setupSheetModal() {
  syncSheetModal();
  window.matchMedia("(min-width: 1180px)").addEventListener("change", syncSheetModal);
}

async function navigate(href, push) {
  const target = new URL(href, location.href);
  const closing = document.querySelector(".loop-detail")?.dataset.key;
  const workOpener = document.querySelector(".work-table tr.selected .loop-link")?.getAttribute("href");
  clearLoopDiagnostics();
  const seq = beginPageIntent();
  const skillQuery = document.querySelector("#skills-q")?.value;
  const html = await readPage(`board?${liveQuery(target)}`, seq, target, push);
  if (html === null) return;
  boardVersion.seq++;
  swapBoard(html, true);
  if (view() === "skills" && target.searchParams.has("skill")) {
    const query = document.querySelector("#skills-q");
    if (query && skillQuery && !target.searchParams.has("q")) {
      query.value = skillQuery;
      filterSkillsLive(document.getElementById("board"), skillQuery);
    }
    document.getElementById("skill-detail-title")?.focus();
  }
  commitPageIntent(target, push);
  syncLoopDiagnostics();
  if (view() !== "skills") {
    connect();
  }
  const title = document.getElementById("loop-title");
  if (title) {
    title.focus();
  } else if (view() !== "skills") {
    const key = closing;
    const opener = key && sheetState.opener
      ? document.querySelector(`#board a[data-nav][href="${CSS.escape(sheetState.opener)}"]`)
      : null;
    const workLink = workOpener && document.querySelector(`.work-table .loop-link[href="${CSS.escape(workOpener)}"]`);
    const workFocus = workLink?.closest("[hidden]") ? document.getElementById("work-show-hidden") : workLink;
    const link = workFocus || opener || (key
      ? document.querySelector(`a.loop-link[href="?loop=${CSS.escape(key)}"]`)
      : null);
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

function showLocalTimes() {
  for (const time of document.querySelectorAll("time[data-local-time]")) {
    const at = new Date(time.dateTime);
    if (!Number.isNaN(at.getTime())) time.textContent = at.toLocaleString([], { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
  }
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

async function readDoc(path, complete) {
  let response;
  try {
    response = await fetch(new URL(path, api), { credentials: "same-origin", headers: { Accept: "application/json" } });
  } catch {
    return { reason: "Looptender did not answer." };
  }
  if (!response.ok) return { reason: `HTTP ${response.status}` };
  let doc = null;
  try {
    doc = await response.json();
  } catch {}
  return doc && [1, 2].includes(doc.schemaVersion) && complete(doc)
    ? { doc }
    : { reason: "The answer is in a form this Studio does not read." };
}

async function readSessionInfo() {
  try {
    const response = await fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
    return response.ok ? await response.json() : null;
  } catch {
    return null;
  }
}

function readFailedLine(line, { reason, at, retry }) {
  const p = el("p", "error-line", line);
  p.dataset.readFailed = "";
  p.setAttribute("role", "alert");
  if (at) p.append(` Not current. Last read ${liveAge(Date.now() - at)} ago.`);
  const again = el("a", "open-link", "Try again");
  again.setAttribute("href", "");
  again.addEventListener("click", (event) => {
    event.preventDefault();
    retry();
  });
  p.append(" ", again);
  if (reason) p.append(" ", el("span", "sub", reason));
  return p;
}

function showReadFailed(root, line, refresh) {
  const old = root.parentElement.querySelector(":scope > [data-read-failed]");
  const focused = Boolean(old && old.contains(document.activeElement));
  old?.remove();
  if (line) root.before(line);
  if (focused) (line ? line.querySelector("a") : document.querySelector(refresh))?.focus();
}

function drawnReadAt(root) {
  return root.dataset.readAge ? performance.timeOrigin - Number(root.dataset.readAge) * 1000 : 0;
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
  attempt: null,
  dialog: null,
  scope: "loop",
  key: "",
  action: "",
  loop: "",
  title: "",
  payload: null,
  preparePath: "",
  confirmPath: "",
  prepareBody: null,
  confirmBody: null,
  presenceNote: "",
  changeSummary: "",
  onConfirmed: null,
  onConflict: null,
  titlePrefix: "",
  remedyInfo: null,
  preview: null,
  workLoop: "",
  workLane: "",
  workReply: null,
  workFormHeader: "",
  workRemote: false,
  mode: "confirm",
  reauthTimer: null,
  reauthOwner: null,
  reauthGen: 0,
  reauthPending: false,
  connectProviders: null,
};

const reviewActionTitles = {
  resume: "Resume",
  pause: "Pause",
  stop: "Stop",
  ignore: "Archive",
  unignore: "Unarchive",
  archive: "Archive",
  unarchive: "Unarchive",
  own: "Pin to own list",
  follow_standard: "Follow default order",
  move: "Move",
  move_to: "Move",
  renew_person_moves: "Renew person moves for",
};

function reviewParts() {
  return {
    title: document.getElementById("review-title"),
    subtitle: document.getElementById("review-subtitle"),
    summary: document.getElementById("review-summary"),
    lines: document.getElementById("review-lines"),
    details: document.getElementById("review-details"),
    detailsLines: document.getElementById("review-details-lines"),
    presence: document.getElementById("review-presence"),
    reauth: document.getElementById("review-reauth"),
    remedy: document.getElementById("review-remedy"),
    connect: document.getElementById("review-connect"),
    result: document.getElementById("review-result"),
    confirm: document.getElementById("review-confirm"),
  };
}

function reviewBody() {
  return document.getElementById("review-body");
}

function updateReviewCue() {
  if (!review.dialog || !review.dialog.open) return;
  const body = reviewBody();
  const more = document.getElementById("review-more");
  const below = body.scrollHeight - body.clientHeight - body.scrollTop > 2;
  let text = "";
  if (below) {
    const fold = body.getBoundingClientRect().bottom;
    const caveats = [...body.querySelectorAll("#review-lines > [data-caveat], #review-at-limit-loops > [data-caveat]")].filter(
      (line) => line.getBoundingClientRect().bottom > fold + 1,
    ).length;
    text = caveats ? `${caveats} ${caveats === 1 ? "caveat" : "caveats"} below` : "More below";
  }
  body.tabIndex = body.scrollHeight > body.clientHeight + 2 ? 0 : -1;
  if (more.textContent !== text) {
    more.textContent = text;
    document.getElementById("review-read-status").textContent = text || "End of the review.";
  }
  if (more.hidden === !below) return;
  const focused = document.activeElement === more;
  more.hidden = !below;
  for (const id of ["review-cancel", "review-confirm"]) {
    const button = document.getElementById(id);
    if (below) button.setAttribute("aria-describedby", "review-more");
    else button.removeAttribute("aria-describedby");
  }
  if (focused && !below) body.focus({ preventScroll: true });
}

function scrollReviewByKey(event) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  const page = Math.max(40, reviewBody().clientHeight - 40);
  const step = { ArrowDown: 40, ArrowUp: -40, PageDown: page, PageUp: -page }[event.key];
  if (!step) return;
  event.preventDefault();
  reviewBody().scrollBy({ top: step });
}

function setupReviewCue() {
  const dialog = review.dialog;
  document.getElementById("review-more").addEventListener("click", showMoreOfReview);
  dialog.querySelector(".dialog-actions").addEventListener("keydown", scrollReviewByKey);
  reviewBody().addEventListener("scroll", updateReviewCue, { passive: true });
  dialog.addEventListener("close", () => {
    document.getElementById("review-more").hidden = true;
    document.getElementById("review-more").textContent = "";
    document.getElementById("review-read-status").textContent = "";
  });
  window.addEventListener("resize", updateReviewCue);
  new MutationObserver(updateReviewCue).observe(dialog, {
    subtree: true,
    childList: true,
    characterData: true,
    attributes: true,
    attributeFilter: ["hidden", "open"],
  });
}

function showMoreOfReview() {
  const body = reviewBody();
  body.scrollBy({ top: Math.max(40, body.clientHeight - 40) });
}

function revealInReview(element) {
  requestAnimationFrame(() => {
    if (element.textContent && review.dialog.open) element.scrollIntoView({ block: "nearest" });
  });
}

function safeHTTPSURL(raw) {
  if (typeof raw !== "string" || !raw.trim()) return "";
  try {
    const u = new URL(raw);
    return u.protocol === "https:" ? u.href : "";
  } catch {
    return "";
  }
}

function stopReauthPolling() {
  review.reauthGen += 1;
  if (review.reauthTimer) {
    clearTimeout(review.reauthTimer);
    review.reauthTimer = null;
  }
  review.reauthOwner = null;
}

function setReviewCancelText(text) {
  const button = document.getElementById("review-cancel");
  if (button) button.textContent = text;
}

function connectAttemptPath(owner, verb) {
  return owner && owner.kind === "connect" ? `accounts/connect/${verb}` : `accounts/reauth/${verb}`;
}

function connectAttemptBody(owner) {
  if (owner && owner.kind === "connect") {
    return { provider: owner.provider, attemptId: owner.attemptId };
  }
  return { account: owner.account, attemptId: owner.attemptId };
}

async function requestReauthCancellation(owner, { manual = false } = {}) {
  const { attemptId, form } = owner;
  const reply = await post(connectAttemptPath(owner, "cancel"), connectAttemptBody(owner), form);
  const { connect, result } = reply;
  if (result?.outcome === "refused" || reply.outcome === "refused") {
    return { outcome: "refused", text: "The request to cancel sign-in was refused." };
  }
  if (connect?.id === attemptId) {
    if (["connected", "completed", "succeeded", "done"].includes(connect.state)) {
      return { outcome: "done", text: "Sign-in already completed.", connect };
    }
    if (["cancelled", "canceled"].includes(connect.state) &&
      (!result || finished.has(result.outcome)) && (!reply.outcome || finished.has(reply.outcome))) {
      const text = manual && typeof result?.text === "string" && result.text.trim()
        ? result.text
        : "Sign-in cancelled.";
      return { outcome: "done", text, connect };
    }
  }
  return { outcome: "uncertain", text: "The sign-in status is unknown. Check the account before trying again." };
}

async function cancelDismissedReauth(owner) {
  let message;
  try {
    message = (await requestReauthCancellation(owner)).text;
  } catch {
    message = owner && owner.kind === "connect"
      ? "Could not cancel the sign-in. Starting Connect account… again replaces it."
      : "Could not cancel the sign-in. Starting Re-auth… again replaces it.";
  }
  if (!review.dialog.open && review.attempt === owner.attempt) showMessage(message);
}

function clearReauthBox() {
  const owner = review.reauthOwner;
  if (review.reauthPending && owner) cancelDismissedReauth(owner);
  review.reauthPending = false;
  stopReauthPolling();
  setReviewCancelText("Cancel");
  const box = document.getElementById("review-reauth");
  if (box) {
    box.hidden = true;
    box.replaceChildren();
  }
}

function renderLinesInto(list, lines) {
  if (!list) return;
  const items = Array.isArray(lines) ? lines : [];
  list.replaceChildren(
    ...items.map((line) => {
      const item = document.createElement("li");
      item.textContent = Array.isArray(line) ? line.map(formatPart).join("") : String(line || "");
      if (item.textContent.includes("\n")) {
        item.className = "review-line-block";
        item.tabIndex = 0;
      }
      return item;
    }),
  );
  list.hidden = items.length === 0;
}

function showLines(lines) {
  const parts = reviewParts();
  renderLinesInto(parts.lines, lines);
}

function reviewedLoop(row) {
  const { doc, dir } = routesState;
  const choice = (Array.isArray(dir?.loops) ? dir.loops : []).find((loop) => loop.key === row.key);
  const listed = (Array.isArray(doc?.loops) ? doc.loops : []).find((loop) => loop.key === row.key);
  return {
    title: choice?.title || listed?.name || row.loop || "Unnamed loop",
    detail: choice?.detail || "",
  };
}

function reviewAtLimitRow(row, index) {
  const line = row?.atLimit?.text ? row.atLimit : null;
  if (!line && !row?.text) return null;
  const { title, detail } = reviewedLoop(row);
  const item = el("li");
  const name = el("span", "review-at-limit-loop", title);
  if (detail) name.append(" ", el("span", "review-at-limit-detail", detail));
  item.append(name);
  if (line) {
    const outcome = el("span", "at-limit");
    outcome.append(...atLimitParts(line, `review-at-limit-note-${index}`, `About what ${title} does at a limit`));
    item.append(outcome);
  } else {
    item.dataset.caveat = "true";
    item.append(el("span", "review-at-limit-problem", row.text));
  }
  return item;
}

function showLoopsAtLimit(rows) {
  const items = (Array.isArray(rows) ? rows : []).map(reviewAtLimitRow).filter(Boolean);
  document.getElementById("review-at-limit-loops").replaceChildren(...items);
  document.getElementById("review-at-limit").hidden = items.length === 0;
}

function showPreviewDetails(summary, lines, details, caveats, loopsAtLimit) {
  const parts = reviewParts();
  showLoopsAtLimit(loopsAtLimit);
  if (parts.summary) {
    const text = String(summary || "").trim();
    parts.summary.textContent = text;
    parts.summary.hidden = !text;
  }
  renderLinesInto(parts.lines, lines);
  for (const at of Array.isArray(caveats) ? caveats : []) {
    const line = parts.lines.children[at];
    if (line) line.dataset.caveat = "true";
  }
  if (parts.details && parts.detailsLines) {
    const items = Array.isArray(details) ? details : [];
    renderLinesInto(parts.detailsLines, items);
    parts.details.open = false;
    parts.details.hidden = items.length === 0;
  }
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
  revealInReview(parts.result);
  if (closedQuestions.has(normalized.code)) {
    parts.confirm.hidden = true;
    refreshBoard().catch(() => {});
  } else if (normalized.retry || normalized.outcome === "review_again") {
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

function beginReviewAttempt() {
  const attempt = {};
  review.attempt = attempt;
  return () => review.dialog.open && review.attempt === attempt;
}

function reloadAfterConflict(result) {
  if (review.scope !== "proposal" || !review.onConflict || !result || result.outcome !== "conflict") return;
  reviewParts().confirm.hidden = true;
  review.onConflict();
}

function reviewInfo() {
  return fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
}

async function prepare(infoRequest) {
  if (review.scope === "work_action") {
    await workActionPrepare();
    return;
  }
  const current = beginReviewAttempt();
  const parts = reviewParts();
  clearReauthBox();
  hideSwitchingRemedy();
  hideConnectForm();
  review.preview = null;
  review.mode = "confirm";
  parts.title.textContent =
    review.title ||
    `${reviewActionTitles[review.action] || review.action} ${review.loop}`.trim();
  showReviewSubtitle(parts, review.scope === "loop" ? review.internalName : "");
  parts.result.textContent = "";
  delete parts.result.dataset.outcome;
  clearHoldReview(review.action === "pause" || review.action === "stop");
  if (parts.presence) {
    parts.presence.textContent = "";
    parts.presence.hidden = true;
  }
  showPreviewDetails("", [[{ t: "Reviewing…" }]], []);
  reviewBody().scrollTop = 0;
  parts.confirm.hidden = false;
  parts.confirm.disabled = true;
  parts.confirm.textContent = "Confirm";
  try {
    const infoResponse = await (infoRequest || reviewInfo());
    if (!current()) return;
    if (!infoResponse.ok) {
      showPreviewDetails("", [], []);
      const reply = await readReply(infoResponse);
      if (current()) showResult(reply.result);
      return;
    }
    const info = await infoResponse.json();
    if (!current()) return;
    if (info.changes === "off" || !info.form) {
      showPreviewDetails("", [], []);
      showResult({ outcome: "refused", text: changeUnavailableMessage(info) });
      return;
    }
    if (
      review.scope === "accounts" &&
      review.action === "pause_usage_updates" &&
      ((info.changes && info.changes !== "all") || info.person === false)
    ) {
      showPreviewDetails("", [], []);
      showResult({
        outcome: "refused",
        text:
          info.changes === "remote"
            ? "Pausing automatic usage updates requires a local person session."
            : "Only a person's local Studio session with changes enabled can pause automatic usage updates.",
      });
      return;
    }
    if (
      review.scope === "accounts" &&
      accountHoldTitles[review.action] &&
      ((info.changes && info.changes !== "all") || info.person === false)
    ) {
      showPreviewDetails("", [], []);
      showResult({
        outcome: "refused",
        text: "Only a person's local Studio session with changes enabled can change an account hold.",
      });
      return;
    }
    if (
      review.scope === "accounts" &&
      review.action === "remove" &&
      ((info.changes && info.changes !== "all") || info.person === false)
    ) {
      showPreviewDetails("", [], []);
      showResult({
        outcome: "refused",
        text:
          info.changes === "remote"
            ? "Removing an account requires a local person session."
            : "Only a person's local Studio session with changes enabled can remove an account.",
      });
      return;
    }
    if (
      review.scope === "accounts" &&
      review.action === "connect_another_account" &&
      ((info.changes && info.changes !== "all") || info.person === false)
    ) {
      showPreviewDetails("", [], []);
      showResult({
        outcome: "refused",
        text:
          info.changes === "remote"
            ? "Connecting an account requires a local person session."
            : "Only a person's local Studio session with changes enabled can connect an account.",
      });
      return;
    }
    const preparePath =
      review.scope === "proposal"
        ? review.preparePath
        : review.scope === "accounts"
          ? "accounts/prepare"
          : `loops/${encodeURIComponent(review.key)}/prepare`;
    const prepareBody =
      review.scope === "proposal"
        ? review.prepareBody
        : review.scope === "accounts"
          ? { action: review.action, ...(review.payload || {}) }
          : { action: review.action, ...(review.payload || {}) };
    const reply = await post(preparePath, prepareBody, info.form);
    if (!current()) return;
    if (reply.preview) {
      if (review.scope === "accounts" && review.action === "reauth") {
        const { account } = prepareBody;
        const { attemptId } = reply.preview;
        if (typeof account !== "string" || !account.trim() ||
          typeof attemptId !== "string" || !attemptId.trim()) {
          showPreviewDetails("", [], []);
          showResult({ outcome: "refused", text: "This review is missing the account or sign-in attempt." });
          return;
        }
        review.reauthOwner = { account, attemptId, form: info.form };
      } else if (review.scope === "accounts" && review.action === "connect_another_account") {
        const { provider } = prepareBody;
        const { attemptId } = reply.preview;
        if (typeof provider !== "string" || !provider.trim() ||
          typeof attemptId !== "string" || !attemptId.trim()) {
          showPreviewDetails("", [], []);
          showResult({ outcome: "refused", text: "This review is missing the provider or sign-in attempt." });
          return;
        }
        review.reauthOwner = { kind: "connect", provider, attemptId, form: info.form };
      }
      review.preview = reply.preview;
      parts.title.textContent = (review.titlePrefix || "") + withLoopTitle(reply.preview.title);
      const changeSummary = review.scope === "proposal" ? review.changeSummary : "";
      showPreviewDetails(
        [changeSummary, reply.preview.summary].filter(Boolean).join(" "),
        preparePath === "skills/prepare"
          ? [...(reply.preview.lines || []), "Proposed SKILL.md", prepareBody.content]
          : reply.preview.lines || [],
        reply.preview.details || [],
        reply.preview.caveats,
        preparePath === "routes/prepare" && review.action === "add" ? reply.preview.loopsAtLimit : [],
      );
      if (parts.presence) {
        const note = String(review.presenceNote || "").trim();
        parts.presence.textContent = note;
        parts.presence.hidden = !note;
      }
      parts.confirm.textContent = reply.preview.confirm || "Confirm";
      clipHoldName(reply.preview.action);
      parts.confirm.disabled = false;
      if (review.scope === "proposal" && review.focusCancel) {
        const cancel = document.getElementById("review-cancel");
        if (cancel) cancel.focus();
      } else {
        parts.confirm.focus();
      }
      return;
    }
    showPreviewDetails("", [], []);
    const result = reply.result || reply;
    showResult(result);
    reloadAfterConflict(result);
    if (review.scope === "accounts" && review.action === "set_subscription_switching") {
      showSwitchingRemedy(result && result.outcome, result);
    } else if (review.scope === "accounts" && review.action === "set_default_login" && result && result.outcome === "choose_default_login") {
      showSwitchingRemedy("choose_default_login", result);
    } else if (review.scope === "accounts" && review.action === "add_default_login" && result && result.outcome === "name_refused") {
      showSwitchingRemedy("needs_default_login");
    } else if (
      review.scope === "accounts" &&
      review.action === "connect_another_account" &&
      result &&
      result.outcome === "refused" &&
      Array.isArray(review.connectProviders) &&
      review.connectProviders.length > 0
    ) {
      showConnectForm();
    }
  } catch {
    if (!current()) return;
    showPreviewDetails("", [], []);
    showResult({ outcome: "error", text: "Looptender did not answer." });
  }
}

const switchingRemedies = {
  needs_default_login: {
    action: "add_default_login",
    button: "Add to Accounts",
    title: "Step 1 of 2 · Default Claude Code login",
    named: true,
  },
  choose_default_login: {
    action: "set_default_login",
    button: "Use this account",
    title: "Default Claude Code login",
    named: true,
    change: true,
  },
  needs_router_set: {
    action: "add_to_router_set",
    button: "Add it to the router's set",
    title: "Add this account to the router's set",
    named: false,
  },
};

function hideSwitchingRemedy() {
  const box = document.getElementById("review-remedy");
  if (!box) return;
  box.hidden = true;
  delete box.dataset.outcome;
}

function hideConnectForm() {
  const form = document.getElementById("review-connect");
  if (!form) return;
  form.hidden = true;
}

function showConnectForm() {
  const form = document.getElementById("review-connect");
  if (!form) return;
  const parts = reviewParts();
  form.hidden = false;
  review.mode = "connect_input";
  parts.confirm.textContent = "Review…";
  parts.confirm.hidden = false;
  parts.confirm.disabled = false;
  const label = document.getElementById("review-connect-label");
  if (label) label.focus();
}

function parseConnectProviders(raw) {
  const value = String(raw || "").trim();
  if (!value) return [];
  const out = [];
  for (const part of value.split(",")) {
    const idx = part.indexOf(":");
    if (idx <= 0) continue;
    const id = part.slice(0, idx).trim();
    const name = part.slice(idx + 1).trim() || id;
    if (id) out.push({ id, name });
  }
  return out;
}

function openConnectAccountReview(providers) {
  if (document.body.dataset.mode === "remote") return;
  if (
    document.body.dataset.person === "false" ||
    (document.body.dataset.changes && document.body.dataset.changes !== "all")
  ) {
    return;
  }
  const list = Array.isArray(providers) ? providers.filter((p) => p && p.id) : [];
  if (list.length === 0) return;
  beginReviewAttempt();
  clearReauthBox();
  hideSwitchingRemedy();
  hideConnectForm();
  review.scope = "accounts";
  review.key = "accounts";
  review.action = "connect_another_account";
  review.loop = "";
  review.internalName = "";
  review.title = "Connect account";
  review.titlePrefix = "";
  review.payload = null;
  review.preview = null;
  review.preparePath = "";
  review.confirmPath = "";
  review.prepareBody = null;
  review.confirmBody = null;
  review.presenceNote = "";
  review.onConfirmed = null;
  review.connectProviders = list;
  review.mode = "connect_input";
  const parts = reviewParts();
  parts.title.textContent = "Connect account";
  showReviewSubtitle(parts, "");
  showPreviewDetails("", [], []);
  parts.result.textContent = "";
  delete parts.result.dataset.outcome;
  clearHoldReview(false);
  if (parts.presence) {
    parts.presence.textContent = "";
    parts.presence.hidden = true;
  }
  const select = document.getElementById("review-connect-provider");
  if (select) {
    select.replaceChildren(
      ...list.map((p) => {
        const opt = document.createElement("option");
        opt.value = p.id;
        opt.textContent = p.name || p.id;
        return opt;
      }),
    );
    select.value = list[0].id;
  }
  const label = document.getElementById("review-connect-label");
  if (label) label.value = "";
  if (parts.connect) parts.connect.hidden = false;
  parts.confirm.textContent = "Review…";
  parts.confirm.hidden = false;
  parts.confirm.disabled = false;
  if (!review.dialog.open) review.dialog.showModal();
  if (list.length > 1 && select) select.focus();
  else if (label) label.focus();
}

function submitConnectAccountInput(event) {
  if (event) event.preventDefault();
  const select = document.getElementById("review-connect-provider");
  const labelInput = document.getElementById("review-connect-label");
  const provider = select ? String(select.value || "").trim() : "";
  const label = labelInput ? String(labelInput.value || "").trim() : "";
  if (!provider) {
    showResult({ outcome: "refused", text: "Choose a provider." });
    showConnectForm();
    if (select) select.focus();
    return;
  }
  if (!label) {
    showResult({ outcome: "refused", text: "Enter an account label." });
    showConnectForm();
    if (labelInput) labelInput.focus();
    return;
  }
  if (new TextEncoder().encode(label).length > 120) {
    showResult({ outcome: "refused", text: "Shorten the account label to 120 UTF-8 bytes or fewer." });
    showConnectForm();
    if (labelInput) labelInput.focus();
    return;
  }
  review.payload = { provider, label };
  review.title = `Connect ${label}`;
  hideConnectForm();
  prepare();
}

function suggestedLoginName() {
  const taken = new Set(
    [...document.querySelectorAll("#board tr[data-account]")].map((row) => row.dataset.account),
  );
  let name = "Default login";
  for (let n = 2; taken.has(name); n += 1) name = `Default login ${n}`;
  return name;
}

const remedyNew = "new";

function remedyPick() {
  const picked = document.querySelector('#review-remedy-options input[name="default-login"]:checked');
  return picked ? picked.value : "";
}

function showRemedyPick() {
  const pick = remedyPick();
  const choices = (review.remedyInfo && review.remedyInfo.choices) || [];
  const change = Boolean(review.remedyInfo && review.remedyInfo.change);
  const isNew = !change && (!choices.length || pick === remedyNew);
  const field = document.getElementById("review-remedy-field");
  field.hidden = !isNew;
  const only = document.getElementById("review-remedy-only");
  const go = document.getElementById("review-remedy-go");
  if (change || (pick && pick !== remedyNew)) {
    only.textContent = "Not checked · adds no account";
    go.textContent = "Use this account";
  } else {
    only.textContent = isNew ? "Adds it to Accounts · no sign-in" : "";
    go.textContent = isNew ? "Add to Accounts" : "Continue";
  }
  only.hidden = !only.textContent;
}

function renderRemedyChoices(choices, withNew) {
  const options = document.getElementById("review-remedy-options");
  options.replaceChildren();
  const add = (value, text) => {
    const label = document.createElement("label");
    label.className = "review-remedy-option";
    const input = document.createElement("input");
    input.type = "radio";
    input.name = "default-login";
    input.value = value;
    input.addEventListener("change", showRemedyPick);
    label.append(input, document.createTextNode(text));
    options.append(label);
  };
  for (const c of choices) add(c.id, c.label);
  if (withNew) add(remedyNew, "New account");
}

function showSwitchingRemedy(outcome, result) {
  const remedy = switchingRemedies[outcome];
  const box = document.getElementById("review-remedy");
  if (!remedy || !box) return;
  box.dataset.outcome = outcome;
  const parts = reviewParts();
  const name = document.getElementById("review-remedy-name");
  if (remedy.named && result && result.text) {
    const lines = Array.isArray(result.lines) ? result.lines.map(String) : [];
    const choices = Array.isArray(result.choices)
      ? result.choices.filter((c) => c && typeof c.id === "string" && typeof c.label === "string")
      : [];
    review.remedyInfo = { why: result.text, note: lines.filter(Boolean).join("\n"), choices, change: Boolean(remedy.change) };
    parts.result.textContent = "";
    delete parts.result.dataset.outcome;
    renderRemedyChoices(choices, !remedy.change);
  }
  const info = (remedy.named && review.remedyInfo) || { why: "", note: "", choices: [] };
  if (remedy.named) parts.title.textContent = remedy.title;
  const choosing = remedy.named && info.choices.length > 0;
  const fieldset = document.getElementById("review-remedy-choices");
  const question = document.getElementById("review-remedy-question");
  const why = document.getElementById("review-remedy-why");
  fieldset.hidden = !choosing;
  question.textContent = choosing ? info.why : "";
  why.textContent = choosing ? "" : info.why;
  why.hidden = choosing || !info.why;
  for (const el of [question, why]) {
    if (info.note) el.title = info.note;
    else el.removeAttribute("title");
  }
  document.getElementById("review-remedy-next").hidden = !remedy.named || Boolean(remedy.change);
  name.required = remedy.named && !remedy.change;
  if (remedy.named && !name.value) name.value = suggestedLoginName();
  box.hidden = false;
  if (remedy.named) {
    showRemedyPick();
  } else {
    document.getElementById("review-remedy-field").hidden = true;
    document.getElementById("review-remedy-only").hidden = true;
    document.getElementById("review-remedy-go").textContent = remedy.button;
  }
  if (choosing) {
    const checked = document.querySelector('#review-remedy-options input[name="default-login"]:checked');
    (checked || document.querySelector('#review-remedy-options input[name="default-login"]')).focus();
  } else if (remedy.named) {
    name.focus();
    name.select();
  } else {
    document.getElementById("review-remedy-go").focus();
  }
}

function startSwitchingRemedy(event) {
  event.preventDefault();
  const box = document.getElementById("review-remedy");
  const remedy = box && switchingRemedies[box.dataset.outcome];
  if (!remedy) return;
  const payload = {};
  if (remedy.named) {
    const choices = (review.remedyInfo && review.remedyInfo.choices) || [];
    const pick = choices.length ? remedyPick() : remedy.change ? "" : remedyNew;
    if (!pick) {
      showResult({ outcome: "name_refused", text: remedy.change ? "Pick an account." : "Pick an account or New account." });
      document.querySelector('#review-remedy-options input[name="default-login"]').focus();
      return;
    }
    if (pick === remedyNew) {
      const name = document.getElementById("review-remedy-name");
      const value = name.value.trim();
      const problem = !value
        ? "Enter a name."
        : new TextEncoder().encode(value).length > 120
          ? "The name can be at most 120 bytes; a letter outside English can take two to four."
          : "";
      if (problem) {
        showResult({ outcome: "name_refused", text: problem });
        name.focus();
        return;
      }
      payload.label = value;
    } else {
      payload.account = pick;
    }
  }
  review.action = remedy.action;
  review.payload = payload;
  review.title = remedy.title;
  if (remedy.change) {
    review.titlePrefix = "";
    review.onConfirmed = null;
    prepare();
    return;
  }
  review.titlePrefix = remedy.named ? "Step 1 of 2 · " : "";
  const step = remedy.named ? "Step 2 of 2 · " : "";
  review.onConfirmed = (_, { active }) => {
    if (!active) return;
    openAccountReview("set_subscription_switching", { enabled: true }, `${step}Turn on subscription switching`);
    review.titlePrefix = step;
  };
  prepare();
}

function showReviewSubtitle(parts, name) {
  if (!parts.subtitle) return;
  parts.subtitle.textContent = name ? `Loop name: ${name}` : "";
  parts.subtitle.hidden = !name;
}

function clearHoldReview(hold) {
  review.dialog.classList.toggle("review-hold", hold);
  review.dialog.classList.remove("review-tight", "review-cut");
  reviewParts().title.removeAttribute("aria-label");
}

function cutMiddle(element) {
  const full = element.textContent;
  const fits = () => element.scrollHeight <= element.clientHeight + 2;
  if (fits()) return false;
  const show = (head, tail) => {
    element.textContent = `${head.trimEnd()} … ${tail.trimStart()}`.trim();
    return fits();
  };
  const words = full.split(/(?<=\s)/);
  for (const least of [2, 1]) {
    for (let keep = words.length - 1; keep >= 2 * least; keep--) {
      for (let tail = Math.ceil(keep / 2); tail <= keep - least; tail++) {
        const head = words.slice(0, keep - tail).join("");
        const end = words.slice(words.length - tail).join("");
        if (/[\p{L}\p{N}]/u.test(head.slice(head.trimEnd().lastIndexOf(" ") + 1)) && show(head, end)) {
          element.setAttribute("aria-label", full);
          return true;
        }
      }
    }
  }
  const letters = Array.from(full);
  let low = 0;
  let high = letters.length - 1;
  while (low < high) {
    const keep = Math.ceil((low + high) / 2);
    const tail = Math.ceil(keep / 2);
    if (show(letters.slice(0, keep - tail).join(""), letters.slice(-tail).join(""))) low = keep;
    else high = keep - 1;
  }
  const tail = Math.ceil(low / 2);
  show(letters.slice(0, low - tail).join(""), tail ? letters.slice(-tail).join("") : "");
  element.setAttribute("aria-label", full);
  return true;
}

function clipHoldName(action) {
  const hold = action === "pause" || action === "stop";
  clearHoldReview(hold);
  if (!hold) return;
  const parts = reviewParts();
  const title = parts.title.textContent;
  updateReviewCue();
  const last = parts.lines.lastElementChild;
  const tight = Boolean(last) && last.getBoundingClientRect().bottom > reviewBody().getBoundingClientRect().bottom;
  review.dialog.classList.toggle("review-tight", tight);
  const full = [];
  if (cutMiddle(parts.title)) {
    full.push(title);
    if (review.scope === "loop" && parts.subtitle && (review.internalName || review.key)) {
      parts.subtitle.textContent = review.internalName ? `Loop name: ${review.internalName}` : `Loop id: ${review.key}`;
      parts.subtitle.hidden = false;
      review.dialog.classList.add("review-cut");
    }
  }
  if (parts.subtitle && !parts.subtitle.hidden && (!parts.subtitle.clientHeight || parts.subtitle.scrollWidth > parts.subtitle.clientWidth + 2)) full.push(parts.subtitle.textContent);
  for (const text of full.reverse()) {
    const item = document.createElement("li");
    item.textContent = text;
    parts.detailsLines.prepend(item);
    parts.details.hidden = false;
  }
}

function withLoopTitle(text) {
  const value = String(text || "");
  const name = review.internalName;
  if (review.scope !== "loop" || !name || !review.loop || name === review.loop) return value;
  const token = /[A-Za-z0-9_.-]/;
  let out = "";
  let from = 0;
  for (let at = value.indexOf(name); at !== -1; at = value.indexOf(name, at + 1)) {
    const before = at === 0 ? "" : value[at - 1];
    const after = value[at + name.length] || "";
    const afterWord = after === "." ? value[at + name.length + 1] || "" : after;
    if (at < from || (before && token.test(before)) || (afterWord && token.test(afterWord))) continue;
    out += value.slice(from, at) + review.loop;
    from = at + name.length;
  }
  return out + value.slice(from);
}

async function confirmChange() {
  if (review.scope === "work_action") {
    await workActionConfirm();
    return;
  }
  if (review.mode === "connect_input") {
    submitConnectAccountInput();
    return;
  }
  const parts = reviewParts();
  if (review.mode === "prepare" || !review.preview) {
    await prepare();
    return;
  }
  const current = beginReviewAttempt();
  const { attempt, scope, action, key, reauthOwner, onConfirmed } = review;
  const movePick = action === "move_to" && moveChoices.get(key)?.pick;
  parts.confirm.disabled = true;
  try {
    const confirmPath =
      review.scope === "proposal"
        ? review.confirmPath
        : review.scope === "accounts"
          ? "accounts/confirm"
          : `loops/${encodeURIComponent(review.key)}/confirm`;
    const confirmBody =
      review.scope === "proposal"
        ? review.confirmBody
        : review.scope === "loop"
          ? { action: review.action, ...(review.payload?.asLimit ? {} : review.payload || {}) }
          : { action: review.action };
    const reply = await post(
      confirmPath,
      confirmBody,
      review.preview.form,
    );
    const active = current();
    if (active) review.preview = null;
    if (scope === "accounts" && (action === "reauth" || action === "connect_another_account") && reply.connect) {
      if (!reauthOwner || reply.connect.id !== reauthOwner.attemptId) {
        if (active) showResult({ outcome: "uncertain", text: "The sign-in attempt does not match this review." });
        return;
      }
      const owner = { ...reauthOwner, attempt };
      if (active) {
        startReauthStatus(owner, reply.connect, reply.result);
      } else if (["waiting", "pending", "running"].includes(reply.connect.state)) {
        await cancelDismissedReauth(owner);
      }
      return;
    }
    const result = reply.result || (reply.outcome ? reply : {
      outcome: "error",
      text: "Looptender gave no result.",
    });
    if (finished.has(result.outcome) || (scope === "accounts" && result.outcome === "added_not_in_set")) {
      if (movePick && moveChoices.get(key)?.pick === movePick) moveChoices.delete(key);
      if (active) {
        review.onConfirmed = null;
        review.dialog.close();
      }
      if (typeof onConfirmed === "function") onConfirmed(result, { active, latest: review.attempt === attempt });
      if (review.attempt === attempt) showMessage(withLoopTitle(result.text));
      await refreshBoard();
      return;
    }
    if (active) {
      showResult(result);
      reloadAfterConflict(result);
    }
  } catch {
    if (!current()) return;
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
  review.internalName = button.dataset.internalName || "";
  review.title = "";
  review.titlePrefix = "";
  review.payload = button.dataset.asLimit
    ? { asLimit: button.dataset.asLimit }
    : button.dataset.route
    ? { route: button.dataset.route }
    : button.dataset.way
      ? { way: button.dataset.way }
      : button.dataset.action === "move_to"
        ? moveToPayload(button)
        : null;
  if (review.payload === false) return;
  review.preparePath = "";
  review.confirmPath = "";
  review.prepareBody = null;
  review.confirmBody = null;
  review.presenceNote = "";
  review.onConfirmed = null;
  openChangeReview();
}

async function openChangeReview() {
  let infoRequest;
  if (document.body.dataset.changes === "off") {
    const opener = document.activeElement;
    const attempt = {};
    review.attempt = attempt;
    infoRequest = reviewInfo();
    const info = await infoRequest.then((response) => response.ok ? response.clone().json() : null).catch(() => null);
    if (review.attempt !== attempt || document.activeElement !== opener) return;
    if (info?.changes === "off") {
      const about = document.getElementById("access-about");
      if (about.matches(":popover-open")) about.hidePopover();
      showAccess(info);
      about.showModal();
      return;
    }
  }
  review.dialog.showModal();
  prepare(infoRequest);
}

function changeUnavailableMessage(info) {
  if (info.changes === "off" && document.body.dataset.changes === "off") {
    return "Changes are off. Choose Read-only to see how to turn them on.";
  }
  if (info.changes === "off") return "Changes are off in this session.";
  if (info.changes === "remote") return "This change is unavailable in a remote session.";
  if (info.changes === "controls" && info.person === true) return "Studio couldn’t prepare this change with Loop controls.";
  if (info.changes === "controls" || info.changes === "all") return "Studio couldn’t prepare this change. Reload and try again.";
  return "Studio couldn’t check access. Reload and try again.";
}

function accessLimit(info) {
  if (info.changes === "remote") return null;
  if (info.changes === "off") {
    return { label: "Read-only", what: "This session shows everything and changes nothing.", reason: info.reason };
  }
  const controls = info.changes === "controls";
  if (!controls && info.changes !== "all") {
    return {
      label: "Access unknown",
      what: "This Studio does not recognize this session's access, so some actions may be refused.",
      reason: info.person === true ? "" : info.nonPersonReason,
    };
  }
  const controlsOnly = "Account and route management is off.";
  if (info.person !== true) {
    return {
      label: "Limited session",
      what: `Some actions are refused in this session.${controls ? ` ${controlsOnly}` : ""}`,
      reason: info.nonPersonReason || "Looptender does not count this session as a person's.",
      stuck: true,
    };
  }
  if (controls) {
    return { label: "Loop controls", what: "You can pause, stop and resume loops. You can start coordinators and lanes after review. To archive or move loops, go away or change accounts, routes, schedules or general settings, switch to full access." };
  }
  return null;
}

function reasonSentence(reason) {
  const text = typeof reason === "string" ? reason.trim() : "";
  if (!text) return "";
  return text[0].toUpperCase() + text.slice(1) + (/[.!?]$/.test(text) ? "" : ".");
}

function showAccess(info) {
  const limit = accessLimit(info);
  const about = document.getElementById("access-about");
  if (limit) {
    const reason = reasonSentence(limit.reason);
    about.querySelector("[data-access-label]").textContent = limit.label;
    about.querySelector("[data-access-what]").textContent = limit.what;
    about.querySelector("[data-access-reason]").textContent = reason;
    about.querySelector("[data-access-reason]").hidden = !reason;
    about.querySelector("[data-access-restart]").hidden = Boolean(limit.stuck);
    about.querySelector("[data-access-stuck]").hidden = !limit.stuck;
  }
  for (const button of document.querySelectorAll("[data-access-open]")) {
    button.hidden = !limit;
    if (!limit) continue;
    button.textContent = limit.label;
    button.setAttribute("aria-label", `${limit.label}: what this session can do and how to switch`);
  }
}

async function detectMode() {
  try {
    const response = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!response.ok) return;
    const info = await response.json();
    if (info.changes) {
      document.body.dataset.changes = info.changes;
    }
    showAccess(info);
    await identifiersReady;
    syncLoopDiagnostics();
    deviceName.local = Boolean(info.changes) && info.changes !== "remote";
    syncDeviceName();
    syncCarryOn();
    syncDeviceActivity();
    if (info.changes === "remote") {
      document.body.dataset.mode = "remote";
      for (const chip of document.querySelectorAll("[data-mode-chip]")) {
        chip.hidden = false;
      }
      Object.assign(menuLoginAsk, { person: false, known: true });
      syncMenuLoginAsk();
      return;
    }
    if (!info.person || info.changes === "off") {
      document.body.dataset.person = "false";
    } else {
      delete document.body.dataset.person;
    }
    canMove = info.person === true && info.changes === "all";
    Object.assign(menuLoginAsk, { person: canMove, known: true });
    syncMenuLoginAsk();
    if (info.person === true && info.changes !== "off") document.body.dataset.answers = "true";
    else delete document.body.dataset.answers;
    mountMovePicks();
    if (view() === "skills" && canMove && info.form) {
      const inventory = await fetch(new URL("skills", api), { credentials: "same-origin" });
      if (inventory.ok && (await inventory.json()).documents === true) {
        skillDocuments = true;
        mountSkills();
      }
    }
  } catch {}
}

function mountMovePicks() {
  if (!canMove) return;
  for (const pick of document.querySelectorAll("#board template[data-move-pick], #board template[data-open-pick]")) {
    pick.replaceWith(pick.content.cloneNode(true));
  }
  for (const note of document.querySelectorAll("#board [data-session-readonly]")) {
    note.remove();
  }
  for (const handBack of document.querySelectorAll('#board .ld-actions-main [data-action="open_hand_back"]')) {
    for (const other of handBack.parentElement.querySelectorAll(".btn.primary")) {
      if (other === handBack) continue;
      other.style.transition = "none";
      other.classList.remove("primary");
      void other.offsetWidth;
      other.style.removeProperty("transition");
    }
  }
}

const moveChoices = new Map();
const moveChoicesFresh = 60000;
const providerNames = { "claude-code": "Claude Code", codex: "Codex" };

function moveNote(box, text) {
  const note = document.createElement("p");
  note.className = "ld-move-note";
  note.textContent = text;
  box.replaceChildren(note);
}

async function loadMoveChoices(box) {
  const key = box.dataset.key || "";
  const cached = moveChoices.get(key);
  if (cached && Date.now() - cached.at < moveChoicesFresh) {
    renderMoveChoices(box, cached);
    return;
  }
  moveNote(box, "Reading BB's models…");
  try {
    const infoResponse = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    const info = infoResponse.ok ? await infoResponse.json() : {};
    if (!info.form) {
      moveNote(box, changeUnavailableMessage(info));
      return;
    }
    const reply = await post(
      `loops/${encodeURIComponent(key)}/prepare`,
      { action: "move_to_options" },
      info.form,
    );
    if (!reply.moveChoices) {
      moveNote(box, (reply.result && reply.result.text) || "Looptender gave no choices.");
      return;
    }
    const entry = { at: Date.now(), choices: reply.moveChoices, pick: null };
    moveChoices.set(key, entry);
    renderMoveChoices(box, entry);
  } catch {
    moveNote(box, "Looptender did not answer; close and open this again.");
  }
}

function defaultMovePick(choices) {
  const current = choices.current || {};
  const provider = (choices.providers || []).find(
    (p) => p.id !== current.provider && p.available && (p.models || []).length,
  );
  if (!provider) return null;
  const model = provider.models.find((m) => m.default) || provider.models[0];
  return { provider: provider.id, model: model.id, reasoning: defaultEffort(model, current.reasoning) };
}

function defaultEffort(model, preferred) {
  const efforts = model.efforts || [];
  if (!efforts.length) return "";
  if (preferred && efforts.includes(preferred)) return preferred;
  if (efforts.includes("medium")) return "medium";
  return efforts[0];
}

function moveSelect(id, label, options, value) {
  const field = document.createElement("div");
  field.className = "ld-move-field";
  const labelEl = document.createElement("label");
  labelEl.className = "ld-move-label";
  labelEl.htmlFor = id;
  labelEl.textContent = label;
  const select = document.createElement("select");
  select.id = id;
  for (const [optionValue, text] of options) {
    const option = document.createElement("option");
    option.value = optionValue;
    option.textContent = text;
    option.selected = optionValue === value;
    select.append(option);
  }
  field.append(labelEl, select);
  return [field, select];
}

function renderMoveChoices(box, entry) {
  const choices = entry.choices;
  const current = choices.current || {};
  const key = box.dataset.key || "";
  const others = (choices.providers || []).filter((p) => p.id !== current.provider);
  if (!entry.pick) entry.pick = defaultMovePick(choices);
  const pick = entry.pick;
  box.replaceChildren();
  const now = document.createElement("p");
  now.className = "ld-move-note";
  now.textContent = `Now on ${providerNames[current.provider] || current.provider}${current.model ? ` · ${current.model}` : ""}${current.reasoning ? ` · ${current.reasoning}` : ""}`;
  box.append(now);
  if (others.length) {
    const group = document.createElement("fieldset");
    const legend = document.createElement("legend");
    legend.textContent = "Provider";
    group.append(legend);
    for (const provider of others) {
      const label = document.createElement("label");
      label.className = "ld-move-choice";
      const radio = document.createElement("input");
      radio.type = "radio";
      radio.name = `move-provider-${key}`;
      radio.value = provider.id;
      radio.checked = Boolean(pick) && provider.id === pick.provider;
      radio.disabled = !provider.available || !(provider.models || []).length;
      radio.dataset.moveField = "provider";
      label.append(radio, providerNames[provider.id] || provider.id);
      if (radio.disabled) {
        const why = document.createElement("span");
        why.className = "ld-move-mode";
        why.textContent = provider.available ? "no models listed" : "BB's list can't be read";
        label.append(why);
      }
      group.append(label);
    }
    box.append(group);
  }
  if (!pick) {
    const none = document.createElement("p");
    none.className = "ld-move-note";
    none.textContent = others.length
      ? "BB lists no model for another provider now."
      : "No other provider is offered.";
    box.append(none);
    return;
  }
  const provider = others.find((p) => p.id === pick.provider);
  const model = provider.models.find((m) => m.id === pick.model) || provider.models[0];
  const [modelField, modelSelect] = moveSelect(
    `move-model-${key}`,
    "Model",
    provider.models.map((m) => [m.id, m.name && m.name !== m.id ? `${m.name} (${m.id})` : m.id]),
    model.id,
  );
  modelSelect.dataset.moveField = "model";
  box.append(modelField);
  if ((model.efforts || []).length) {
    const [effortField, effortSelect] = moveSelect(
      `move-effort-${key}`,
      "Effort",
      model.efforts.map((e) => [e, e]),
      pick.reasoning,
    );
    effortSelect.dataset.moveField = "reasoning";
    box.append(effortField);
  }
  const go = document.createElement("button");
  go.type = "button";
  go.className = "btn";
  go.dataset.action = "move_to";
  go.dataset.key = key;
  go.dataset.loop = box.dataset.loop || "";
  if (box.dataset.internalName) go.dataset.internalName = box.dataset.internalName;
  go.textContent = "Review move…";
  box.append(go);
}

function changeMoveChoice(field) {
  const box = field.closest("[data-move-choices]");
  const entry = box && moveChoices.get(box.dataset.key || "");
  if (!entry || !entry.pick) return;
  const current = entry.choices.current || {};
  const which = field.dataset.moveField;
  if (which === "provider") {
    const provider = entry.choices.providers.find((p) => p.id === field.value);
    const model = provider.models.find((m) => m.default) || provider.models[0];
    entry.pick = { provider: provider.id, model: model.id, reasoning: defaultEffort(model, current.reasoning) };
  } else if (which === "model") {
    const provider = entry.choices.providers.find((p) => p.id === entry.pick.provider);
    const model = provider.models.find((m) => m.id === field.value);
    entry.pick = { ...entry.pick, model: model.id, reasoning: defaultEffort(model, entry.pick.reasoning || current.reasoning) };
  } else if (which === "reasoning") {
    entry.pick = { ...entry.pick, reasoning: field.value };
  }
  renderMoveChoices(box, entry);
  const again = box.querySelector(`[data-move-field="${CSS.escape(which)}"]${which === "provider" ? ":checked" : ""}`);
  if (again) again.focus();
}

function moveToPayload(button) {
  const entry = moveChoices.get(button.dataset.key || "");
  if (!entry || !entry.pick) return false;
  const payload = { provider: entry.pick.provider, model: entry.pick.model };
  if (entry.pick.reasoning) payload.reasoning = entry.pick.reasoning;
  return payload;
}

const accountHoldTitles = {
  clear_account_hold: "Clear the hold on",
  clear_provider_restriction: "Clear the hold on",
  narrow_provider_restriction: "Hold only the refused account of",
};

function accountHoldPayload(action, data) {
  if (action === "clear_account_hold") return { account: data.accountId };
  if (action === "clear_provider_restriction") return { provider: data.accountProvider };
  return { provider: data.accountProvider, account: data.accountId };
}

function openAccountReview(action, payload, title) {
  if (document.body.dataset.mode === "remote") return;
  if (
    (action === "remove" || action === "pause_usage_updates" || accountHoldTitles[action]) &&
    (document.body.dataset.person === "false" ||
      (document.body.dataset.changes && document.body.dataset.changes !== "all"))
  ) {
    return;
  }
  review.scope = "accounts";
  review.key = "";
  review.action = action;
  review.loop = "";
  review.title = title;
  review.payload = payload;
  review.preparePath = "";
  review.confirmPath = "";
  review.prepareBody = null;
  review.confirmBody = null;
  review.presenceNote = "";
  review.onConfirmed = null;
  review.titlePrefix = "";
  if (action === "set_subscription_switching") {
    review.remedyInfo = null;
    const name = document.getElementById("review-remedy-name");
    if (name && !review.dialog.open) name.value = "";
  }
  openChangeReview();
}

function apiRelPath(path) {
  const value = String(path || "");
  return value.startsWith("api/v2/") ? value.slice(7) : value;
}

function accountRowIDs() {
  const strip = document.querySelector("#board [data-account-order]");
  return strip ? strip.dataset.accountOrder.split(",").filter(Boolean) : [];
}

function accountGroupIDs(id) {
  const row = document.querySelector(`#board table.accounts tr[data-account-id="${CSS.escape(id)}"]`);
  if (!row) return [];
  return [...row.closest("tbody").querySelectorAll("tr[data-account-id]")].map((r) => r.dataset.accountId);
}

function changeAccountPlace(id, move) {
  const group = accountGroupIDs(id);
  const next = move([...group], group.indexOf(id));
  if (!next) return;
  const ids = accountRowIDs();
  if (group.some((member) => !ids.includes(member))) return;
  changeAccountOrder(id, ids.map((entry) => (group.includes(entry) ? next.shift() : entry)));
}

function moveAccountOrder(id, direction) {
  changeAccountPlace(id, (group, index) => {
    const target = direction === "up" ? index - 1 : index + 1;
    if (index < 0 || target < 0 || target >= group.length) return null;
    [group[index], group[target]] = [group[target], group[index]];
    return group;
  });
}

function reorderAccountRows(sourceID, targetID) {
  changeAccountPlace(sourceID, (group, from) => {
    const to = group.indexOf(targetID);
    if (from < 0 || to < 0 || from === to) return null;
    const [moved] = group.splice(from, 1);
    group.splice(to, 0, moved);
    return group;
  });
}

function accountOrderLinked() {
  const routing = document.querySelector("#board [data-default-route-order]");
  return !routing || routing.dataset.defaultRouteOrder !== "false";
}

function changeAccountOrder(movedID, ids) {
  if (document.body.dataset.mode === "remote") return;
  if (accountOrderLinked()) {
    openAccountReview("set_account_order", { ids }, "Save account priority order");
    return;
  }
  const entry = autosaveEntry("order", accountRowIDs().join(","));
  entry.where = movedID;
  entry.want = ids.join(",");
  const active = document.activeElement;
  showAccountOrder(ids);
  if (active && active.isConnected && document.activeElement !== active) active.focus();
  runAutosave(entry, {
    action: "set_account_order",
    payload: (value) => ({ ids: value.split(",") }),
    show: (value) => showAccountOrder(value.split(",")),
  });
}

function showAccountOrder(ids) {
  const strip = document.querySelector("#board [data-account-order]");
  if (!strip) return;
  strip.dataset.accountOrder = ids.join(",");
  for (const tbody of document.querySelectorAll("#board table.accounts tbody")) {
    const rows = new Map(
      [...tbody.querySelectorAll("tr[data-account-id]")].map((row) => [row.dataset.accountId, row]),
    );
    const slots = [...rows.values()].map((row) => {
      const mark = document.createComment("");
      row.replaceWith(mark);
      return mark;
    });
    const placed = ids.filter((id) => rows.has(id));
    for (const id of rows.keys()) if (!placed.includes(id)) placed.push(id);
    slots.forEach((mark, i) => mark.replaceWith(rows.get(placed[i])));
    const all = [...tbody.querySelectorAll("tr")];
    all.forEach((row, i) => {
      const up = row.querySelector('[data-move="up"]');
      const down = row.querySelector('[data-move="down"]');
      if (up) up.disabled = i === 0;
      if (down) down.disabled = i === all.length - 1;
    });
  }
}

function releaseAutosaveHold() {
  if (!autosave.holding) return;
  autosave.holding = false;
  const deferred = autosave.deferred;
  autosave.deferred = null;
  if (deferred) setTimeout(() => swapBoard(deferred.html, deferred.force));
}

function autosaveEntry(key, saved) {
  let entry = autosave.entries.get(key);
  if (!entry) {
    entry = { key, saved, want: saved, busy: false, state: "", label: "", reason: "", where: "", timer: null };
    autosave.entries.set(key, entry);
  }
  return entry;
}

function autosaveStateElement(entry) {
  if (entry.key === "order") {
    if (!entry.where) return null;
    return document.querySelector(
      `#board tr[data-account-id="${CSS.escape(entry.where)}"] [data-autosave-state="order"]`,
    );
  }
  const slider = reserveSlider(entry.key.slice("reserve:".length));
  return slider && slider.closest(".reserve-control").querySelector('[data-autosave-state="reserve"]');
}

function showAutosaveState(entry) {
  if (entry.key === "order") {
    for (const el of document.querySelectorAll('#board [data-autosave-state="order"]')) {
      if (el.dataset.state) {
        el.textContent = "";
        delete el.dataset.state;
        el.removeAttribute("title");
      }
    }
  }
  const el = autosaveStateElement(entry);
  if (!el) return;
  el.textContent = entry.label;
  if (entry.reason) {
    const why = document.createElement("span");
    why.className = "visually-hidden";
    why.textContent = `: ${entry.reason}`;
    el.append(why);
    el.title = entry.reason;
  } else {
    el.removeAttribute("title");
  }
  if (entry.state) el.dataset.state = entry.state;
  else delete el.dataset.state;
}

function setAutosaveState(entry, state, label, reason = "") {
  clearTimeout(entry.timer);
  entry.state = state;
  entry.label = label;
  entry.reason = reason;
  showAutosaveState(entry);
  if (state === "saved") {
    entry.timer = setTimeout(() => {
      if (entry.state !== "saved") return;
      setAutosaveState(entry, "", "");
    }, 4000);
  }
}

function autosaveShortReason(result) {
  const text = String((result && (result.text || result.reason)) || "");
  if (/only a person/i.test(text)) return "Person only";
  if (/read-only/i.test(text)) return "Read-only";
  if (result && result.outcome === "review_again") return "Changed";
  if (result && result.outcome === "uncertain") return "No answer";
  return "Not saved";
}

async function autosaveRequest(action, payload, superseded) {
  let stage = "prepare";
  try {
    const infoResponse = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!infoResponse.ok) return { result: (await readReply(infoResponse)).result };
    const info = await infoResponse.json();
    if (info.changes === "off" || info.changes === "remote" || !info.form) {
      return { result: { outcome: "refused", text: changeUnavailableMessage(info) } };
    }
    const prepared = await post("accounts/prepare", { action, ...payload }, info.form);
    if (!prepared.preview) {
      const result = prepared.result || prepared;
      return { ok: result.outcome === "unchanged", result };
    }
    if (superseded()) return { superseded: true };
    stage = "confirm";
    const confirmed = await post("accounts/confirm", { action }, prepared.preview.form);
    const result = confirmed.result || (confirmed.outcome ? confirmed : { outcome: "error", text: "Looptender gave no result." });
    return { ok: finished.has(result.outcome), result };
  } catch {
    return {
      result:
        stage === "confirm"
          ? { outcome: "uncertain", text: "Looptender did not answer; the value shown is read again." }
          : { outcome: "error", text: "Looptender did not answer. Nothing was changed." },
    };
  }
}

async function runAutosave(entry, spec) {
  if (entry.busy) return;
  entry.busy = true;
  let failed = null;
  try {
    while (entry.want !== entry.saved) {
      const target = entry.want;
      failed = null;
      setAutosaveState(entry, "saving", "Saving…");
      const reply = await autosaveRequest(spec.action, spec.payload(target), () => entry.want !== target);
      if (reply.superseded) continue;
      if (reply.ok) {
        entry.saved = target;
        continue;
      }
      failed = reply.result;
      if (entry.want === target) entry.want = entry.saved;
    }
  } finally {
    entry.busy = false;
  }
  if (failed) {
    spec.show(entry.saved);
    setAutosaveState(entry, "failed", autosaveShortReason(failed), failed.text || failed.reason || "Not saved.");
  } else {
    setAutosaveState(entry, "saved", "Saved");
  }
  await refreshBoard();
}

function reserveSlider(accountID) {
  return document.querySelector(`#board [data-reserve-slider][data-account-id="${CSS.escape(accountID)}"]`);
}

function showReserveValue(slider, value) {
  slider.value = value;
  const output = slider.closest(".reserve-control")?.querySelector("[data-reserve-value]");
  if (output) output.textContent = `${slider.value}%`;
}

function saveReserve(slider) {
  if (document.body.dataset.mode === "remote") return;
  const id = slider.dataset.accountId;
  if (!id) return;
  const entry = autosaveEntry(`reserve:${id}`, String(slider.dataset.saved));
  entry.want = String(slider.value);
  runAutosave(entry, {
    action: "set_account_reserve",
    payload: (value) => ({ account: id, reservePercent: Number(value) }),
    show: (value) => {
      const current = reserveSlider(id);
      if (current) showReserveValue(current, value);
    },
  });
}

function autosaveSync() {
  for (const entry of autosave.entries.values()) {
    if (entry.key === "order") {
      if (entry.busy) showAccountOrder(entry.want.split(","));
      else entry.saved = entry.want = accountRowIDs().join(",");
    } else {
      const slider = reserveSlider(entry.key.slice("reserve:".length));
      if (!slider) continue;
      if (entry.busy) showReserveValue(slider, entry.want);
      else entry.saved = entry.want = String(slider.dataset.saved);
    }
    showAutosaveState(entry);
  }
}

const workStorage = "studio.work.v1";
const workLimit = 512;
const workOpaque = (key) => typeof key === "string" && /^[a-f0-9]{32}$/.test(key);

function readWorkPreferences() {
  const prefs = { hidden: new Map(), order: [], temporary: false };
  let raw;
  try {
    raw = localStorage.getItem(workStorage);
  } catch {
    prefs.temporary = true;
  }
  if (!raw || raw.length > 65536) return prefs;
  try {
    const { hidden, order } = JSON.parse(raw);
    if (Array.isArray(hidden) && hidden.length <= workLimit && hidden.every((pair) =>
      Array.isArray(pair) && pair.length === 2 && pair.every(workOpaque))) {
      prefs.hidden = new Map(hidden);
    }
    if (Array.isArray(order) && order.length <= workLimit && order.every(workOpaque)) {
      prefs.order = [...new Set(order)];
    }
  } catch {}
  return prefs;
}

function saveWorkPreferences(prefs) {
  while (prefs.hidden.size > workLimit) prefs.hidden.delete(prefs.hidden.keys().next().value);
  prefs.order = prefs.order.slice(-workLimit);
  if (prefs.temporary) return;
  try {
    localStorage.setItem(workStorage, JSON.stringify({ hidden: [...prefs.hidden], order: prefs.order }));
  } catch {
    prefs.temporary = true;
  }
}

function workRows(table, prefs) {
  const groups = [];
  const items = new Map();
  let changed = false;
  for (const body of table.tBodies) {
    const blocks = [];
    groups.push(blocks);
    let block;
    for (const row of body.rows) {
      const link = row.querySelector("[data-work-order]");
      if (!link) {
        if (block) block.tail.push(row);
        continue;
      }
      const { workOrder: key, workState: state, cleanup } = link.dataset;
      const coord = row.classList.contains("coord");
      const peers = coord ? blocks : block.lanes;
      const item = { row, link, key, state, cleanup, peers, auto: peers.length, lanes: [], tail: [] };
      if (coord) block = item;
      peers.push(item);
      items.set(row, item);
      if (prefs.hidden.has(key) && prefs.hidden.get(key) !== state) {
        prefs.hidden.delete(key);
        changed = true;
      }
      item.hidden = prefs.hidden.has(key);
    }
  }
  if (changed) saveWorkPreferences(prefs);
  return { groups, items };
}

function workSort(peers, ranks) {
  const ranked = peers.filter((item) => ranks.has(item.key));
  ranked.sort((a, b) => ranks.get(a.key) - ranks.get(b.key));
  let next = 0;
  for (const [i, item] of peers.entries()) {
    if (ranks.has(item.key)) peers[i] = ranked[next++];
  }
}

function moveWorkItem(from, to, prefs) {
  if (!from || !to || from === to || from.peers !== to.peers || to.row.hidden || from.row.hidden) return false;
  const peers = from.peers;
  const index = peers.indexOf(to);
  peers.splice(peers.indexOf(from), 1);
  peers.splice(index, 0, from);
  const keys = new Set(peers.map((item) => item.key).filter(workOpaque));
  prefs.order = prefs.order.filter((key) => !keys.has(key));
  if (peers.some((item, i) => item.auto !== i)) prefs.order.push(...keys);
  return true;
}

let workPrefs;
let workReveal = false;
let workExpanded = "";
let clearWorkDrag = () => {};

function mountWorkTable() {
  clearWorkDrag();
  clearWorkDrag = () => {};
  const table = document.querySelector("#board .work-table");
  if (!table) return;
  const prefs = workPrefs ??= readWorkPreferences();
  const { groups, items } = workRows(table, prefs);
  const tools = document.querySelector("[data-work-tools]");
  const control = (name) => document.getElementById("work-" + name);
  const show = control("show-hidden");
  const restore = control("restore");
  const reset = control("reset");
  const count = document.querySelector(".filters [aria-current] b");
  const all = [...items.values()];
  const sets = [...groups, ...groups.flat().map((block) => block.lanes)];
  const ranks = new Map(prefs.order.map((key, i) => [key, i]));
  for (const peers of sets) workSort(peers, ranks);

  function arrange() {
    for (const blocks of groups) {
      for (const block of blocks) {
        const body = block.row.parentElement;
        body.append(block.row, ...block.lanes.map((lane) => lane.row), ...block.tail);
      }
    }
  }

  if (!tools) {
    workReveal = false;
    workExpanded = "";
    if (ranks.size) arrange();
    return;
  }

  function update(message) {
    const hidden = all.filter((item) => item.hidden);
    if (!hidden.length) workReveal = false;
    show.hidden = restore.hidden = !hidden.length;
    show.textContent = workReveal ? "Collapse hidden" : "Show hidden (" + hidden.length + ")";
    show.setAttribute("aria-expanded", String(workReveal));
    reset.hidden = !prefs.order.length && !sets.some((peers) => peers.some((item, i) => item.auto !== i));
    for (const kind of ["failed", "settled"]) {
      const button = control("hide-" + kind);
      const candidates = all.filter((item) => item.cleanup === kind && !item.hidden && !item.selected);
      button.hidden = !candidates.length;
      button.textContent = "Hide " + kind + " (" + candidates.length + ")";
      button.onclick = () => hide(candidates, true);
    }
    for (const item of all) {
      item.row.hidden = item.hidden && !workReveal && !item.selected;
      if (item.hide) {
        item.hide.hidden = item.selected && !item.hidden;
        item.hide.textContent = item.hidden ? "Restore" : "Hide";
        item.hide.setAttribute("aria-label", item.hide.textContent + " " + item.name);
        item.row.classList.toggle("work-restorable", item.hidden);
      }
    }
    for (const peers of sets) {
      const visible = peers.filter((item) => !item.row.hidden);
      for (const [i, item] of visible.entries()) {
        if (!item.grip) continue;
        item.grip.hidden = visible.length < 2;
        const expanded = !item.grip.hidden && item.grip.id === workExpanded;
        item.grip.setAttribute("aria-expanded", String(expanded));
        item.up.hidden = item.down.hidden = !expanded;
        item.up.disabled = i === 0;
        item.down.disabled = i === visible.length - 1;
      }
    }
    count.textContent = String(all.filter((item) => !item.row.hidden).length);
    tools.hidden = !tools.querySelector("button:not([hidden])");
    const local = prefs.temporary ? "Only in this tab" : "Only in this browser";
    control("local").textContent = all.some((item) => !item.key && (item.hidden || item.peers.indexOf(item) !== item.auto))
      ? local + " · Lanes without stable IDs reset on refresh" : local;
    if (message) control("update").textContent = message;
  }

  function hide(rows, value, focus) {
    for (const item of rows) {
      item.hidden = value;
      if (!workOpaque(item.key) || !workOpaque(item.state)) continue;
      if (value) prefs.hidden.set(item.key, item.state);
      else prefs.hidden.delete(item.key);
    }
    if (value) workReveal = false;
    saveWorkPreferences(prefs);
    update(rows.length + (value ? " hidden from All" : " restored"));
    if (value) (focus || show).focus();
    else rows[0].link.focus();
  }

  function move(item, target) {
    if (!moveWorkItem(item, target, prefs)) return;
    saveWorkPreferences(prefs);
    arrange();
    const position = item.peers.filter((peer) => !peer.row.hidden).indexOf(item) + 1;
    update(item.name + " moved to position " + position);
    item.grip.focus();
  }

  function step(item, delta) {
    const visible = item.peers.filter((peer) => !peer.row.hidden);
    move(item, visible[visible.indexOf(item) + delta]);
  }

  function button(item, action, label) {
    const node = el("button", "btn quiet ghost", label);
    node.type = "button";
    node.id = "work-" + action + "-" + (item.key || "current-" + item.auto + "-" + item.row.rowIndex);
    node.dataset.workAction = action;
    node.setAttribute("aria-label", label + " " + item.name);
    return node;
  }

  for (const item of all) {
    item.name = [item.link.textContent, item.row.querySelector(".coord-sub")?.textContent].filter(Boolean).join(", ").trim();
    item.selected = item.row.classList.contains("selected");
    if (item.cleanup) {
      item.hide = button(item, "hide", "Hide");
      item.hide.onclick = () => {
        const next = item.peers.find((peer) => peer !== item && !peer.hidden && peer.row.rowIndex > item.row.rowIndex);
        hide([item], !item.hidden, next?.link);
      };
      item.row.querySelector(".state").append(item.hide);
    }
    if (item.peers.length < 2) continue;
    item.grip = button(item, "grip", "Move");
    item.grip.className = "work-grip";
    item.grip.textContent = "⋮⋮";
    item.grip.draggable = true;
    item.grip.title = "Drag to reorder, tap for controls or use the arrow keys";
    item.grip.setAttribute("aria-keyshortcuts", "ArrowUp ArrowDown");
    item.grip.setAttribute("aria-description", item.grip.title);
    item.grip.onclick = () => {
      workExpanded = workExpanded === item.grip.id ? "" : item.grip.id;
      update();
    };
    item.up = button(item, "up", "Move up");
    item.down = button(item, "down", "Move down");
    item.up.onclick = () => step(item, -1);
    item.down.onclick = () => step(item, 1);
    item.link.before(item.grip, item.up, item.down);
  }
  show.onclick = () => {
    workReveal = !workReveal;
    update();
  };
  restore.onclick = () => hide(all.filter((item) => item.hidden), false);
  reset.onclick = () => {
    prefs.order = [];
    for (const peers of sets) peers.sort((a, b) => a.auto - b.auto);
    saveWorkPreferences(prefs);
    arrange();
    update("Automatic order restored");
    table.querySelector(".loop-link").focus();
  };
  if (ranks.size) arrange();
  update();

  const at = (event) => items.get(event.target.closest("tr"));
  let source, marker;
  clearWorkDrag = () => {
    source?.row.classList.remove("work-dragging");
    marker?.classList.remove("work-before", "work-after");
    source = marker = null;
  };
  table.addEventListener("keydown", (event) => {
    const item = at(event);
    if (!item?.grip) return;
    if (event.key === "Escape" && (source || workExpanded)) {
      clearWorkDrag();
      workExpanded = "";
      update();
      item.grip.focus();
    } else if (event.target === item.grip && ["ArrowUp", "ArrowDown"].includes(event.key)) {
      step(item, event.key === "ArrowUp" ? -1 : 1);
    } else return;
    event.preventDefault();
    event.stopPropagation();
  });
  table.addEventListener("dragstart", (event) => {
    const item = at(event);
    if (!item || event.target !== item.grip) return;
    event.stopPropagation();
    clearWorkDrag();
    source = item;
    source.row.classList.add("work-dragging");
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", "");
  });
  table.addEventListener("dragover", (event) => {
    if (!source) return;
    marker?.classList.remove("work-before", "work-after");
    const target = at(event);
    if (target?.peers !== source.peers || target === source) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    const after = source.row.rowIndex < target.row.rowIndex;
    const end = target.tail.at(-1) || target.lanes.findLast((lane) => !lane.row.hidden)?.row || target.row;
    marker = after ? end : target.row;
    marker.classList.add(after ? "work-after" : "work-before");
  });
  table.addEventListener("dragleave", (event) => {
    if (!table.contains(event.relatedTarget)) marker?.classList.remove("work-before", "work-after");
  });
  table.addEventListener("drop", (event) => {
    if (!source) return;
    event.preventDefault();
    const from = source;
    clearWorkDrag();
    move(from, at(event));
  });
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

function setupListSplit(grid, key, normal) {
  const grip = grid.querySelector(".split-grip");
  const resize = (percent, save) => {
    const value = Math.round(Math.max(30, Math.min(65, percent)));
    grid.style.setProperty("--list-size", value + "%");
    grip.setAttribute("aria-valuenow", value);
    if (save) {
      try { localStorage.setItem(key, String(value)); } catch {}
    }
  };
  let initial = normal;
  try {
    const stored = Number(localStorage.getItem(key));
    if (stored >= 30 && stored <= 65) initial = stored;
  } catch {}
  resize(initial, false);
  grip.hidden = false;
  grip.addEventListener("pointerdown", (event) => {
    if (event.button !== 0 || !event.isPrimary) return;
    initial = Number(grip.getAttribute("aria-valuenow"));
    grip.setPointerCapture(event.pointerId);
  });
  grip.addEventListener("pointermove", (event) => {
    if (!grip.hasPointerCapture(event.pointerId)) return;
    const box = grid.getBoundingClientRect();
    if (box.width) resize(100 * (event.clientX - box.left - grip.offsetWidth / 2) / box.width, false);
  });
  grip.addEventListener("pointercancel", () => resize(initial, false));
  grip.addEventListener("pointerup", (event) => {
    if (grip.hasPointerCapture(event.pointerId)) resize(Number(grip.getAttribute("aria-valuenow")), true);
  });
  grip.addEventListener("dblclick", () => resize(normal, true));
  grip.addEventListener("keydown", (event) => {
    const value = Number(grip.getAttribute("aria-valuenow"));
    const sizes = { ArrowLeft: value - 3, ArrowRight: value + 3, Home: 30, End: 65, Enter: normal };
    if (!Object.hasOwn(sizes, event.key)) return;
    event.preventDefault();
    resize(sizes[event.key], true);
  });
}

let skillDocuments = false;

function mountSkills() {
  const page = document.querySelector(".skills-page");
  if (!page) return;
  const grid = page.querySelector(".skills-grid");
  if (grid && grid.querySelector(".split-grip").hidden) {
    setupListSplit(grid, "looptender-studio-skill-list-percent", 45);
    const back = grid.querySelector("[data-skill-back]");
    back.hidden = false;
    back.onclick = () => (grid.querySelector(".skill:not([hidden]) .selected") || page.querySelector("#skills-q")).focus();
  }
  const create = page.querySelector("[data-skill-new]");
  if (!create || !skillDocuments || !create.hidden) return;
  page.querySelector("[data-skill-locked]").hidden = true;
  create.hidden = false;
  create.onclick = () => editSkill();
  if (!grid) return;
  const reader = grid.querySelector(".skill-reader");
  const output = reader.querySelector("pre");
  const status = reader.querySelector("[data-skill-result]");
  const edit = reader.querySelector("[data-skill-edit]");
  const overview = grid.querySelector("[data-skill-overview]");
  let current = null;
  function clear() {
    current = null;
    edit.hidden = output.hidden = true;
    edit.onclick = null;
    output.textContent = "";
    status.textContent = "";
    grid.querySelector("[aria-pressed=true]")?.setAttribute("aria-pressed", "false");
  }
  reader.querySelector("[data-skill-close]").onclick = () => {
    const opener = current?.opener;
    clear();
    reader.hidden = true;
    overview.hidden = false;
    opener?.focus();
  };
  for (const button of grid.querySelectorAll("[data-skill-open]")) {
    button.hidden = false;
    button.setAttribute("aria-pressed", "false");
    button.onclick = async () => {
      clear();
      const attempt = { opener: button };
      current = attempt;
      button.setAttribute("aria-pressed", "true");
      const name = grid.querySelector("#skill-detail-title").textContent;
      const { location, digest } = button.dataset;
      const source = { name, location, digest };
      overview.hidden = true;
      reader.hidden = false;
      reader.querySelector("[data-skill-source]").textContent = location + " · SKILL.md";
      status.textContent = "Reading instructions…";
      reader.querySelector("[data-skill-close]").focus();
      try {
        const response = await fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
        if (!response.ok) throw new Error();
        const info = await response.json();
        if (!reader.isConnected || current !== attempt) return;
        if (!info.person || info.changes !== "all" || !info.form) throw new Error();
        const doc = await post("skills/read", source, info.form);
        if (!reader.isConnected || current !== attempt) return;
        if (doc.schemaVersion !== 1 || typeof doc.content !== "string" || !/^sha256:[0-9a-f]{64}$/.test(doc.revision)) {
          status.textContent = doc.result?.text || "This copy could not be read. Refresh the list and try again.";
          return;
        }
        output.textContent = doc.content;
        output.hidden = false;
        output.scrollTop = 0;
        if (doc.editable === true && doc.revision) {
          edit.hidden = false;
          edit.onclick = () => editSkill({ ...source, revision: doc.revision }, doc.content);
          status.textContent = "";
        } else {
          status.textContent = doc.reason || "Read-only copy. Only personal skills can be edited here.";
        }
      } catch {
        if (current === attempt) status.textContent = "Could not open this copy. Check your local session and try again.";
      }
    };
  }
}

function editSkill(source = null, original = "") {
  const dialog = document.getElementById("skill-editor");
  const form = dialog.querySelector("form");
  const name = form.querySelector("#skill-name");
  const description = form.querySelector("#skill-description");
  const folder = form.querySelector("#skill-folder");
  const text = form.querySelector("#skill-text");
  const create = !source;
  form.reset();
  for (const field of [text, name, description]) {
    field.setCustomValidity("");
    field.oninput = () => field.setCustomValidity("");
  }
  dialog.querySelector("h2").textContent = create ? "New skill" : "Edit " + source.name;
  form.querySelector(".skill-create").hidden = !create;
  name.disabled = description.disabled = folder.disabled = !create;
  form.querySelector("[for=skill-text]").textContent = create ? "Instructions" : "SKILL.md";
  form.querySelector("#skill-editor-note").textContent = create
    ? "Studio adds the name and description to SKILL.md. Review the destination before saving."
    : "Only the copy in " + source.location + " will change. Keep the name and description at the top.";
  text.value = original;
  const initial = text.value;
  const dirty = () => text.value !== initial || (create && (name.value || description.value));
  const leave = (event) => {
    if (dirty()) {
      event.preventDefault();
      event.returnValue = true;
    }
  };
  window.addEventListener("beforeunload", leave);
  dialog.oncancel = (event) => {
    if (dirty() && !window.confirm("Discard your unsaved skill changes?")) event.preventDefault();
  };
  form.querySelector("[data-skill-cancel]").onclick = () => {
    if (!dirty() || window.confirm("Discard your unsaved skill changes?")) dialog.close();
  };
  dialog.onclose = () => {
    window.removeEventListener("beforeunload", leave);
    form.reset();
    form.onsubmit = dialog.oncancel = dialog.onclose = null;
    form.querySelector("[data-skill-cancel]").onclick = null;
  };
  form.onsubmit = (event) => {
    event.preventDefault();
    text.setCustomValidity(text.value.trim() ? "" : "Enter instructions.");
    if (create) {
      name.setCustomValidity(["managed", "synced"].includes(name.value) ? "This folder name is reserved." : "");
      description.setCustomValidity(description.value.trim() ? "" : "Enter a description.");
    }
    if (!form.reportValidity()) return;
    const body = create ? {
      action: "create", name: name.value, folder: folder.value,
      content: "---\nname: " + name.value + "\ndescription: " + JSON.stringify(description.value.trim()) + "\n---\n\n" + text.value + "\n",
    } : { action: "edit", ...source, content: original.includes("\r\n") ? text.value.replaceAll("\n", "\r\n") : text.value };
    if (new TextEncoder().encode(body.content).length > 65536) {
      text.setCustomValidity("Keep the full file under 64 KiB, including its name and description.");
      text.reportValidity();
      return;
    }
    openStudioActionReview({
      action: body.action, title: "Review skill changes", focusCancel: true,
      preparePath: "skills/prepare", confirmPath: "skills/confirm",
      prepareBody: body, confirmBody: body,
      onConfirmed: (_, { active }) => {
        if (!active || !dialog.open) return;
        dialog.close();
        const search = document.getElementById("skills-q");
        if (search) search.value = "";
        navigate("skills?skill=" + encodeURIComponent(body.name), true);
      },
    });
  };
  dialog.showModal();
  (create ? name : text).focus();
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

function revealSelectedAccount() {
  if (location.hash) return;
  const row = document.querySelector("[data-account-selected]");
  if (!row) return;
  row.scrollIntoView({ block: "center", inline: "nearest" });
  row.querySelector('th[scope="row"]')?.focus({ preventScroll: true });
}

document.addEventListener("DOMContentLoaded", () => {
  applyTheme(storedTheme());
  if (view() === "skills") mountSkills();
  detectMode();
  review.dialog = document.getElementById("review");
  review.dialog.addEventListener("close", () => {
    if (review.dialog.open) return;
    if (review.preparePath === "skills/prepare") {
      showPreviewDetails("", [], []);
      review.prepareBody = review.confirmBody = review.onConfirmed = null;
    }
    clearReauthBox();
    hideSwitchingRemedy();
    hideConnectForm();
  });
  document.getElementById("review-remedy").addEventListener("submit", startSwitchingRemedy);
  document.getElementById("review-connect").addEventListener("submit", submitConnectAccountInput);
  for (const button of document.querySelectorAll("[data-theme-toggle]")) {
    button.addEventListener("click", cycleTheme);
  }
  setupNavMore();
  setupNavLabels();
  setupReadingSpace();
  window.addEventListener("pagehide", clearLoopDiagnostics);
  window.addEventListener("pagehide", clearDeviceActivity);
  window.addEventListener("pageshow", syncDeviceActivity);
  window.addEventListener("pagehide", clearMenuLoginAsk);
  window.addEventListener("pageshow", syncMenuLoginAsk);
  window.addEventListener("pageshow", syncIdentifierPreference);
  window.addEventListener("storage", (event) => {
    if (!event.key || event.key === identifiersKey) syncIdentifierPreference();
  });
  document.addEventListener("click", (event) => {
    const root = event.target.closest("[data-loop-diagnostics]");
    if (!root) return;
    if (event.target.id === "loop-diagnostics-read") readLoopDiagnostics(root);
    if (event.target.id === "loop-diagnostics-hide") {
      clearLoopDiagnostics();
      root.querySelector("#loop-diagnostics-read").focus();
    }
  });
  const memory = document.querySelector(".mem-grid");
  if (memory) setupListSplit(memory, "looptender-studio-memory-list-percent", 55);
  setupScrollCues();
  setupSheetModal();
  mountWorkTable();
  window.addEventListener("blur", () => clearWorkDrag());
  window.addEventListener("pagehide", () => clearWorkDrag());
  document.addEventListener("dragend", () => clearWorkDrag());
  document
    .getElementById("review-cancel")
    .addEventListener("click", () => review.dialog.close());
  document
    .getElementById("review-confirm")
    .addEventListener("click", confirmChange);
  setupReviewCue();
  const board = document.getElementById("board");
  board.addEventListener(
    "toggle",
    (event) => {
      const details = event.target;
      if (!(details instanceof HTMLDetailsElement) || !details.open || !details.matches("[data-move-provider]")) return;
      const box = details.querySelector("[data-move-choices]");
      if (box) loadMoveChoices(box);
    },
    true,
  );
  board.addEventListener("change", (event) => {
    const field = event.target.closest("[data-move-field]");
    if (field) changeMoveChoice(field);
  });
  board.addEventListener("click", (event) => {
    const wtTab = event.target.closest("button[data-wt-tab]");
    if (wtTab) {
      workDiffSetTab(wtTab.dataset.wtTab);
      return;
    }
    const wdRefresh = event.target.closest("button[data-wd-refresh]");
    if (wdRefresh) {
      if (workDiff.loop && workDiff.lane) {
        workDiffFetch(workDiff.loop, workDiff.lane, workDiff.gen);
      }
      return;
    }
    const wtDecision = event.target.closest("button[data-wt-decision]");
    if (wtDecision) {
      const section = wtDecision.closest("[data-work-transcript]");
      if (!section) return;
      const requestId = wtDecision.dataset.requestId || "";
      const action = wtDecision.dataset.wtDecision;
      const card = wtDecision.closest("[data-wt-pending-card]");
      const checked = card ? card.querySelector('input[type="radio"]:checked') : null;
      const optionId = checked ? checked.value : workChat.selectedOptions.get(requestId) || "";
      const payload = { action, requestId };
      if (optionId) payload.optionId = optionId;
      openWorkActionReview(section.dataset.loop, section.dataset.lane, payload);
      return;
    }
    const wtQueue = event.target.closest('button[data-wt-submit="queue"]');
    if (wtQueue) {
      const section = wtQueue.closest("[data-work-transcript]");
      if (!section) return;
      const input = section.querySelector("[data-wt-input]");
      const text = input ? input.value.trim() : "";
      if (!text) {
        if (input) input.focus();
        showMessage("Enter a message before queueing.");
        return;
      }
      openWorkActionReview(section.dataset.loop, section.dataset.lane, { action: "queue", text });
      return;
    }
    const wtInterrupt = event.target.closest("button[data-wt-interrupt]");
    if (wtInterrupt) {
      const section = wtInterrupt.closest("[data-work-transcript]");
      if (!section) return;
      openWorkActionReview(section.dataset.loop, section.dataset.lane, { action: "interrupt" });
      return;
    }
    const newLaneButton = event.target.closest("button[data-work-new-open]");
    if (newLaneButton) {
      openWorkNewDialog(newLaneButton.dataset.parent || "");
      return;
    }
    const newCoordButton = event.target.closest("button[data-work-coord-open]");
    if (newCoordButton) {
      openWorkCoordDialog();
      return;
    }
    const copyName = event.target.closest("button[data-copy-loop-name]");
    if (copyName) {
      copyLoopName(copyName);
      return;
    }
    const copySessionID = event.target.closest("button[data-copy-session-id]");
    if (copySessionID) {
      copySessionIdentifier(copySessionID);
      return;
    }
    const copyTextButton = event.target.closest("button[data-copy-text]");
    if (copyTextButton) {
      copyPlainText(copyTextButton);
      return;
    }
    const copyCommand = event.target.closest("button[data-copy-command]");
    if (copyCommand) {
      copySessionCommand(copyCommand);
      return;
    }
    const button = event.target.closest("button[data-action]");
    if (button) {
      openReview(button);
      return;
    }
    const refreshBtn = event.target.closest("button[data-account-refresh]");
    if (refreshBtn) {
      refreshAccountQuota(refreshBtn);
      return;
    }
    const checkBtn = event.target.closest("button[data-account-check]");
    if (checkBtn) {
      checkAccountSignIn(checkBtn);
      return;
    }
    const connectButton = event.target.closest("button[data-account-connect]");
    if (connectButton) {
      const providers = parseConnectProviders(connectButton.dataset.connectProviders);
      if (providers.length > 0) openConnectAccountReview(providers);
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
      if (action === "set_account_order") {
        openAccountReview(action, { ids: accountRowIDs() }, "Use the account order for the default route order");
        return;
      }
      if (action === "set_subscription_switching") {
        const enabled = accountButton.dataset.next === "true";
        openAccountReview(
          action,
          { enabled },
          enabled ? "Turn on subscription switching" : "Turn off subscription switching",
        );
        return;
      }
      if (action === "refresh_quota") {
        const account = accountButton.dataset.accountId;
        const label = accountButton.dataset.accountLabel || account;
        openAccountReview(action, { account }, `Refresh quota for ${label}`);
        return;
      }
      if (action === "set_default_login") {
        openAccountReview(action, {}, "Change the default login");
        return;
      }
      if (action === "clear_default_login") {
        const account = accountButton.dataset.accountId;
        const label = accountButton.dataset.accountLabel || account;
        openAccountReview(action, { account }, `Clear the default login mark on ${label}`);
        return;
      }
      if (action === "reauth") {
        const account = accountButton.dataset.accountId;
        const label = accountButton.dataset.accountLabel || account;
        openAccountReview(action, { account }, `Re-authenticate ${label}`);
        return;
      }
      if (action === "review_selection") {
        const account = accountButton.dataset.accountId;
        const label = accountButton.dataset.accountLabel || account;
        openAccountReview(action, { account }, `Review selection for ${label}`);
        return;
      }
      if (action === "pause_usage_updates") {
        const account = accountButton.dataset.accountId;
        const label = accountButton.dataset.accountLabel || account;
        openAccountReview(action, { account }, `Pause usage updates for ${label}`);
        return;
      }
      if (accountHoldTitles[action]) {
        openAccountReview(
          action,
          accountHoldPayload(action, accountButton.dataset),
          `${accountHoldTitles[action]} ${accountButton.dataset.accountLabel}`,
        );
        return;
      }
      if (action === "remove") {
        const account = accountButton.dataset.accountId;
        const label = accountButton.dataset.accountLabel || account;
        openAccountReview(action, { account }, `Remove ${label} from catalog`);
        return;
      }
      if (["use_current_program", "keep_usage_updated", "check_sign_in"].includes(action)) {
        const account = accountButton.dataset.accountId;
        openAccountReview(action, { account }, accountButton.getAttribute("aria-label"));
        return;
      }
    }
    const moveButton = event.target.closest("button[data-move]");
    if (moveButton && !moveButton.disabled) {
      moveAccountOrder(moveButton.dataset.accountId, moveButton.dataset.move);
      return;
    }
    const memLink = event.target.closest("a[data-memory-record]");
    if (
      memLink &&
      view() === "memory" &&
      !event.metaKey &&
      !event.ctrlKey &&
      !event.shiftKey &&
      !event.altKey &&
      event.button === 0
    ) {
      event.preventDefault();
      openMemoryRecord(memLink.getAttribute("href"), true, memLink);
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
      if (!link.closest(".loop-layer")) sheetState.opener = link.getAttribute("href");
      navigate(link.getAttribute("href"), true);
    }
  });
  board.addEventListener("input", (event) => {
    const wtInput = event.target.closest("[data-wt-input]");
    if (wtInput) {
      workChat.draftRevision += 1;
      workChat.draftText = wtInput.value;
      return;
    }
    const skillInput = event.target.closest("[data-skills-search]");
    if (skillInput) {
      filterSkillsLive(board, skillInput.value);
      return;
    }
    const slider = event.target.closest("[data-reserve-slider]");
    if (!slider) return;
    showReserveValue(slider, slider.value);
  });
  board.addEventListener("change", (event) => {
    const slider = event.target.closest("[data-reserve-slider]");
    if (slider) saveReserve(slider);
  });
  board.addEventListener("submit", (event) => {
    const wtForm = event.target.closest("[data-wt-form]");
    if (wtForm) {
      event.preventDefault();
      const section = wtForm.closest("[data-work-transcript]");
      if (!section) return;
      const input = wtForm.querySelector("[data-wt-input]");
      const text = input ? input.value.trim() : "";
      if (!text) {
        if (input) input.focus();
        showMessage("Enter a message before replying.");
        return;
      }
      openWorkActionReview(section.dataset.loop, section.dataset.lane, { action: "reply", text });
      return;
    }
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
    if (event.target.closest("[data-reserve-slider]")) autosave.holding = true;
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
    releaseAutosaveHold();
  });
  document.addEventListener("pointercancel", releaseAutosaveHold);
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
    if (!accountGroupIDs(draggedAccountID).includes(row.dataset.accountId)) return;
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
  board.addEventListener("change", (event) => {
    const opt = event.target.closest("input[data-wt-option]");
    if (opt && opt.checked && opt.dataset.requestId) {
      workChat.selectedOptions.set(opt.dataset.requestId, opt.value);
    }
  });
  board.addEventListener(
    "toggle",
    (event) => {
      const details = event.target;
      if (details && details.matches && details.matches("details[data-wt-detail]")) {
        const key = details.dataset.wtDetail;
        if (details.open) workChat.expandedKeys.add(key);
        else workChat.expandedKeys.delete(key);
      }
    },
    true,
  );
  board.addEventListener("keydown", (event) => {
    const tab = event.target.closest('[role="tab"][data-wt-tab]');
    if (!tab) return;
    const list = tab.closest('[role="tablist"]');
    if (!list) return;
    const tabs = [...list.querySelectorAll('[role="tab"][data-wt-tab]')];
    const index = tabs.indexOf(tab);
    if (index < 0) return;
    let next = -1;
    if (event.key === "ArrowRight") next = (index + 1) % tabs.length;
    else if (event.key === "ArrowLeft") next = (index - 1 + tabs.length) % tabs.length;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = tabs.length - 1;
    if (next >= 0) {
      event.preventDefault();
      workDiffSetTab(tabs[next].dataset.wtTab);
      tabs[next].focus();
    }
  });
  board.addEventListener("dragend", clearDragState);
  shownPage.at = location.pathname + location.search;
  pageIntent.address = shownPage.at;
  window.addEventListener("beforeunload", cancelPageIntent);
  window.addEventListener("pageshow", (event) => {
    if (event.persisted && location.pathname + location.search !== shownPage.at) location.reload();
  });
  window.addEventListener("popstate", () => {
    const now = location.pathname + location.search;
    const moved = now !== pageIntent.address;
    pageIntent.address = now;
    if (now === shownPage.at) {
      if (moved) {
        beginPageIntent();
        syncLoopDiagnostics();
      }
      return;
    }
    if (view() === "memory") {
      const prev = new URL(shownPage.at, location.href);
      const curr = new URL(location.href);
      if (
        prev.pathname === curr.pathname &&
        prev.searchParams.get("project") === curr.searchParams.get("project") &&
        prev.searchParams.get("q") === curr.searchParams.get("q")
      ) {
        openMemoryRecord(location.href, false);
        return;
      }
      recoverPage(curr, false);
      return;
    }
    navigate(location.href, false);
  });
  document.addEventListener("keydown", (event) => {
    const workDialog = document.getElementById("work-new-dialog");
    const coordDialog = document.getElementById("work-coord-dialog");
    const schedDialog = document.getElementById("sched-add-dialog");
    if (
      event.key === "Escape" &&
      !review.dialog.open &&
      !document.getElementById("access-about").open &&
      !document.getElementById("lp-review")?.open &&
      !document.getElementById("lp-edit")?.open &&
      !(workDialog && workDialog.open) &&
      !(coordDialog && coordDialog.open) &&
      !(schedDialog && schedDialog.open) &&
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
  revealSelectedAccount();
  connect();
  workChatSync();
  workDiffSync();
  workCheckpointSync();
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
const ask = { info: null, settings: null, settingsError: "", conv: "", source: null, pending: false, proposals: new Map(), cards: new Map(), fresh: new Set(), setups: new Map() };
const askPathPattern = /^api\/v2\/(loops\/[A-Za-z0-9][A-Za-z0-9_-]{0,63}|accounts|away|schedules|settings|routes)\/(prepare|confirm)$/;
const askKindActions = {
  loop: { pause: "loops", stop: "loops", resume: "loops", follow_standard: "loops", own: "loops", set_send_allowance: "routes", step_off: "routes", step_on: "routes" },
  account: { set_account_reserve: "accounts", set_default_route_order: "accounts" },
  away: { end: "away" },
  schedule: { disable: "schedules" },
  settings: { set_menu_start_at_login: "settings" },
  loops: { pause: "loops" },
};
const askLoopsMax = 16;
const askAllLoops = { prepare: "api/v2/loops/all/prepare", confirm: "api/v2/loops/all/confirm" };

function askPathOf(path, step, family) {
  const m = typeof path === "string" ? askPathPattern.exec(path) : null;
  return Boolean(m) && m[2] === step && m[1].split("/")[0] === family;
}

function validAskProposal(p) {
  if (!p || typeof p !== "object" || Array.isArray(p)) return false;
  const actions = Object.hasOwn(askKindActions, p.kind) ? askKindActions[p.kind] : null;
  const family = actions && typeof p.action === "string" && Object.hasOwn(actions, p.action) ? actions[p.action] : "";
  if (!family) return false;
  if (typeof p.title !== "string" || !p.title) return false;
  if (!askPathOf(p.preparePath, "prepare", family) || !askPathOf(p.confirmPath, "confirm", family)) return false;
  if (p.kind === "settings" && p.prepareBody?.enabled !== false) return false;
  if (!p.prepareBody || typeof p.prepareBody !== "object" || Array.isArray(p.prepareBody)) return false;
  if (!p.confirmBody || typeof p.confirmBody !== "object" || Array.isArray(p.confirmBody)) return false;
  const forAll = p.preparePath === askAllLoops.prepare || p.confirmPath === askAllLoops.confirm;
  if (p.kind !== "loops") return !forAll && p.loops === undefined;
  return p.preparePath === askAllLoops.prepare && p.confirmPath === askAllLoops.confirm && validAskLoops(p);
}

function validAskLoops(p) {
  if (!Array.isArray(p.loops) || p.loops.length < 2 || p.loops.length > askLoopsMax) return false;
  const keys = [];
  for (const loop of p.loops) {
    if (!loop || typeof loop !== "object" || Array.isArray(loop)) return false;
    if (typeof loop.key !== "string" || !askLoopKeyPattern.test(loop.key) || keys.includes(loop.key)) return false;
    if (typeof loop.name !== "string" || !loop.name) return false;
    keys.push(loop.key);
  }
  const { only } = p.prepareBody;
  if (p.prepareBody.action !== "pause" || p.confirmBody.action !== "pause") return false;
  return Array.isArray(only) && only.length === keys.length && only.every((key, i) => key === keys[i]);
}

function askLoopsTicked(proposal, state) {
  if (!Array.isArray(proposal.loops)) return [];
  if (!state.ticked) state.ticked = new Set(proposal.loops.map((loop) => loop.key));
  return proposal.loops.filter((loop) => state.ticked.has(loop.key)).map((loop) => loop.key);
}

function askPrepareBody(proposal, state) {
  return proposal.kind === "loops" ? { ...proposal.prepareBody, only: askLoopsTicked(proposal, state) } : proposal.prepareBody;
}

function askLoopTicks(exID, proposal, state) {
  const ticked = askLoopsTicked(proposal, state);
  const set = el("fieldset", "ask-prepare-loops");
  set.append(el("legend", "", "Loops to pause"));
  for (const loop of proposal.loops) {
    const label = el("label", "ask-prepare-loop");
    const box = document.createElement("input");
    box.type = "checkbox";
    box.checked = ticked.includes(loop.key);
    box.disabled = state.phase === "saving";
    box.dataset.askTick = loop.key;
    box.dataset.askExchange = exID;
    label.append(box, el("span", "", loop.name));
    set.append(label);
  }
  return set;
}

function askCardTick(box) {
  const exID = box.dataset.askExchange;
  const proposal = ask.proposals.get(exID);
  if (!proposal || proposal.kind !== "loops") return;
  const state = askCardState(exID);
  if (state.phase === "saving" || (state.phase === "ended" && state.outcome === "confirmed")) return;
  askLoopsTicked(proposal, state);
  if (box.checked) state.ticked.add(box.dataset.askTick);
  else state.ticked.delete(box.dataset.askTick);
  const reviewing = state.phase === "review" || state.phase === "loading";
  if (reviewing) {
    clearTimeout(state.timer);
    state.attempt += 1;
    state.phase = "idle";
    state.preview = null;
  }
  if (reviewing && state.ticked.size > 0) askCardPrepare(exID);
  else askCardRender(exID);
}

const askOpenPages = { overview: "./", work: "work", accounts: "accounts", routes: "routes", memory: "memory", skills: "skills", schedules: "schedules", settings: "settings" };
const askOpenSections = {
  overview: { needs_you: "h-review", loops: "h-loops", usage: "h-usage" },
  accounts: { order: "h-route-order", holds: "h-account-holds" },
  routes: { fallbacks: "h-routes-standard", loops: "h-routes-loops", timing: "h-routes-timing" },
  memory: { due: "h-due", decisions: "h-decisions", shared_rules: "h-shared" },
  settings: { notices: "h-notifications", identifiers: "h-identifiers", start_at_login: "h-menu" },
};
const askOpenLoopPages = new Set(["work", "routes"]);
const askLoopKeyPattern = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;

function askOpenAddress(o) {
  if (!o || typeof o !== "object" || Array.isArray(o)) return "";
  if (typeof o.page !== "string" || !Object.hasOwn(askOpenPages, o.page)) return "";
  if (typeof o.title !== "string" || !o.title) return "";
  const url = new URL(askOpenPages[o.page], document.baseURI);
  if (o.loop !== undefined) {
    if (typeof o.loop !== "string" || !askLoopKeyPattern.test(o.loop) || !askOpenLoopPages.has(o.page)) return "";
    url.searchParams.set("loop", o.loop);
  }
  if (o.section !== undefined) {
    const sections = askOpenSections[o.page] || {};
    if (typeof o.section !== "string" || !Object.hasOwn(sections, o.section)) return "";
    url.hash = sections[o.section];
  }
  return url.href;
}

function askOpenNode(o) {
  const line = el("p", "ask-open");
  const link = el("a", "btn small", o.title);
  link.href = askOpenAddress(o);
  line.append(link);
  return line;
}

const askEnded = {
  confirmed: { chip: "Confirmed", tone: "good", text: "Confirmed on this device." },
  cancelled: { chip: "Not changed", tone: "muted", text: "Cancelled. Nothing changed." },
  refused: { chip: "Not changed", tone: "muted", text: "Refused. Nothing changed." },
  changed: { chip: "Not changed", tone: "attn", text: "This changed since it was shown. Nothing changed." },
  uncertain: { chip: "Not known", tone: "attn", text: "Looptender did not answer. Check before trying again." },
  expired: { chip: "Not changed", tone: "muted", text: "This review expired. Nothing changed." },
  fixed: { chip: "Not changed", tone: "muted", text: "" },
};

function askCardState(exID, prepared) {
  if (!ask.cards.has(exID)) {
    const state = { phase: "idle", outcome: "", note: "", at: "", preview: null, attempt: 0, timer: 0, ticked: null, access: null, unrecorded: false };
    if (prepared && typeof prepared === "object" && Object.hasOwn(askEnded, prepared.outcome) && prepared.outcome !== "expired" && prepared.outcome !== "fixed") {
      state.phase = "ended";
      state.outcome = prepared.outcome;
      state.at = typeof prepared.at === "string" ? prepared.at : "";
      askOutcomeKept(exID, null);
    } else if (askOutcomeKept(exID)) {
      state.phase = "ended";
      state.outcome = "uncertain";
      state.note = askUnrecorded;
    }
    ask.cards.set(exID, state);
  }
  return ask.cards.get(exID);
}

const askUnrecorded = "The last result of this card could not be recorded, so its state is not known. Check before trying again.";
const askOutcomeWaits = [1000, 4000, 15000];

function askOutcomeKept(exID, value) {
  const key = `looptender.ask.outcome.${ask.conv}.${exID}`;
  try {
    if (value === undefined) return ask.conv ? sessionStorage.getItem(key) || "" : "";
    if (value === null) sessionStorage.removeItem(key);
    else if (ask.conv) sessionStorage.setItem(key, value);
  } catch {}
  return "";
}

async function askRecordOutcome(conv, exID, outcome, attempt) {
  const state = askCardState(exID);
  if (conv !== ask.conv || state.phase !== "ended" || state.outcome !== outcome) return;
  askOutcomeKept(exID, outcome);
  let recorded = false;
  try {
    recorded = (await askFetch(`ask/${encodeURIComponent(conv)}/outcome`, { exchange: exID, outcome })).ok;
  } catch {}
  if (conv !== ask.conv || state.phase !== "ended" || state.outcome !== outcome) return;
  if (recorded) {
    askOutcomeKept(exID, null);
    return;
  }
  if (attempt < askOutcomeWaits.length) {
    setTimeout(() => askRecordOutcome(conv, exID, outcome, attempt + 1), askOutcomeWaits[attempt]);
    return;
  }
  state.unrecorded = true;
  askCardRender(exID);
}

function askAnnounce(text) {
  const live = askEl("ask-card-live");
  if (!live) return;
  live.textContent = "";
  requestAnimationFrame(() => {
    live.textContent = text;
  });
}

function askCardAccess(exID) {
  const state = askCardState(exID);
  const about = document.getElementById("access-about");
  if (!state.access || !about) return;
  if (about.matches(":popover-open")) about.hidePopover();
  showAccess(state.access);
  about.showModal();
}

function askCardButton(text, className, role, exID) {
  const button = el("button", className, text);
  const proposal = ask.proposals.get(exID);
  if (proposal && proposal.title) button.setAttribute("aria-label", `${text}: ${proposal.title}`);
  button.type = "button";
  button.dataset.askCard = role;
  button.dataset.askExchange = exID;
  return button;
}

function askProposalCard(exID, proposal, prepared) {
  ask.proposals.set(exID, proposal);
  const state = askCardState(exID, prepared);
  const card = el("div", "ask-prepare-card");
  card.dataset.askProposal = exID;
  card.dataset.phase = state.phase;
  const ended = state.phase === "ended" ? askEnded[state.outcome] : null;
  if (ended && state.outcome === "confirmed") card.dataset.confirmed = "true";
  const preview = state.phase === "review" || state.phase === "saving" ? state.preview : null;
  const head = el("div", "ask-prepare-head");
  const several = proposal.kind === "loops";
  const ticked = several ? askLoopsTicked(proposal, state) : [];
  const partTitle = several && !ended && ticked.length < proposal.loops.length ? `Pause ${ticked.length} of ${proposal.loops.length} loops` : proposal.title;
  head.append(
    el("p", "ask-prepare-title", (preview && preview.title) || partTitle),
    el("span", `chip ${ended ? ended.tone : "attn"} ask-prepare-chip`, ended ? ended.chip : "Not changed yet"),
  );
  card.append(head);
  const status = el("p", "ask-prepare-summary");
  const actions = el("div", "ask-prepare-actions");
  const remote = document.body.dataset.mode === "remote";
  if (preview) {
    status.textContent = state.phase === "saving" ? "Saving…" : String(preview.summary || "").trim() || "Nothing changes until you confirm.";
    const lines = el("ul", "review-lines ask-prepare-lines");
    renderLinesInto(lines, preview.lines || []);
    for (const at of Array.isArray(preview.caveats) ? preview.caveats : []) {
      if (lines.children[at]) lines.children[at].dataset.caveat = "true";
    }
    card.append(status);
    if (several) card.append(askLoopTicks(exID, proposal, state));
    card.append(lines);
    if (Array.isArray(preview.details) && preview.details.length) {
      const more = el("details", "ask-prepare-details");
      const list = el("ul", "review-lines");
      renderLinesInto(list, preview.details);
      more.append(el("summary", "", "Details"), list);
      card.append(more);
    }
    const confirm = askCardButton(preview.confirm || "Confirm", "btn primary small", "confirm", exID);
    const cancel = askCardButton("Cancel", "btn small", "cancel", exID);
    confirm.disabled = cancel.disabled = state.phase === "saving";
    actions.append(confirm, cancel);
  } else if (state.phase === "loading") {
    status.textContent = "Reading the review…";
    card.append(status);
    if (several) card.append(askLoopTicks(exID, proposal, state));
  } else if (ended) {
    status.textContent = state.note || (state.at ? `${ended.text} Recorded at ${clockText(state.at)}.` : ended.text);
    if (state.unrecorded) status.textContent += " This result could not be recorded, so this card will not show it after a reload.";
    card.append(status);
    const again = state.outcome !== "confirmed" && state.outcome !== "fixed" && !remote;
    if (several && again) card.append(askLoopTicks(exID, proposal, state));
    if (again) {
      const show = askCardButton("Show again", "btn small", "review", exID);
      show.disabled = several && ticked.length === 0;
      actions.append(show);
    }
    if (state.outcome === "fixed" && state.access) actions.append(askCardButton("Read-only", "btn small", "access", exID));
  } else if (remote) {
    status.textContent = "Not changed. A change is confirmed in Studio on the device Looptender runs on, in your own session there, not from a remote session.";
    card.append(status);
  } else {
    const none = several && ticked.length === 0;
    status.textContent = none ? "Tick at least one loop to pause. Nothing changed." : proposal.summary || "Not changed yet · review and confirm on this device.";
    card.append(status);
    if (several) card.append(askLoopTicks(exID, proposal, state));
    const review = askCardButton("Review", "btn primary small", "review", exID);
    review.disabled = none;
    actions.append(review);
  }
  if (actions.children.length) card.append(actions);
  return card;
}

function askCardRender(exID, focus) {
  const proposal = ask.proposals.get(exID);
  const old = document.querySelector(`[data-ask-proposal="${CSS.escape(exID)}"]`);
  if (!proposal || !old) return;
  const inside = old.contains(document.activeElement);
  const tick = inside ? document.activeElement.dataset.askTick : "";
  const card = askProposalCard(exID, proposal);
  old.replaceWith(card);
  const box = tick ? card.querySelector(`input[data-ask-tick="${CSS.escape(tick)}"]`) : null;
  if (box && !box.disabled) {
    box.focus();
    return;
  }
  const target = focus || inside ? card.querySelector(`[data-ask-card="${focus || "confirm"}"]`) || card.querySelector("[data-ask-card]") : null;
  if (target && !target.disabled) target.focus();
  else if (inside) {
    const status = card.querySelector(".ask-prepare-summary");
    status.tabIndex = -1;
    status.focus();
  }
}

function askCardEnd(exID, outcome, note, focus) {
  const state = askCardState(exID);
  clearTimeout(state.timer);
  state.attempt += 1;
  state.phase = "ended";
  state.outcome = outcome;
  state.note = String(note || "").trim();
  state.at = "";
  state.preview = null;
  state.unrecorded = false;
  if (outcome !== "fixed") state.access = null;
  askCardRender(exID, focus);
  const proposal = ask.proposals.get(exID);
  askAnnounce(`${proposal ? proposal.title : "Change"}: ${state.note || askEnded[outcome].text}`);
  if (outcome !== "expired" && outcome !== "fixed" && ask.conv) askRecordOutcome(ask.conv, exID, outcome, 0);
}

function askCardResult(exID, result, focus, confirming) {
  const word = result && typeof result.outcome === "string" ? result.outcome : "";
  let outcome = confirming ? "uncertain" : "refused";
  if (word === "review_again" || (result && result.retry)) outcome = "changed";
  else if (word === "refused" || word === "unchanged") outcome = "refused";
  else if (word === "uncertain") outcome = "uncertain";
  askCardEnd(exID, outcome, formatResultText(result).replace(/\n/g, " ").trim(), focus);
}

async function askCardPrepare(exID, focus) {
  const proposal = ask.proposals.get(exID);
  if (!proposal || document.body.dataset.mode === "remote") return;
  const state = askCardState(exID);
  if (state.phase === "loading" || state.phase === "saving" || (state.phase === "ended" && state.outcome === "confirmed")) return;
  clearTimeout(state.timer);
  state.attempt += 1;
  const { attempt } = state;
  const current = () => state.attempt === attempt;
  state.phase = "loading";
  state.preview = null;
  askCardRender(exID, focus);
  try {
    const response = await fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!current()) return;
    if (!response.ok) {
      askCardResult(exID, (await readReply(response)).result, focus);
      return;
    }
    const info = await response.json();
    if (!current()) return;
    if (info.changes === "off" || !info.form) {
      state.access = info.changes === "off" ? info : null;
      askCardEnd(exID, "fixed", state.access ? "Changes are off, so nothing can be changed here. Choose Read-only to see how to turn them on." : "This session cannot change anything, so nothing can be changed here.", focus ? "access" : "");
      return;
    }
    if (proposal.requiresAllowChanges && info.changes !== "all") {
      askCardEnd(exID, "fixed", "This session only allows loop controls: pause, stop and resume. This cannot be changed here.", focus);
      return;
    }
    const reply = await post(apiRelPath(proposal.preparePath), askPrepareBody(proposal, state), info.form);
    if (!current()) return;
    if (!reply.preview || typeof reply.preview.form !== "string" || !reply.preview.form) {
      askCardResult(exID, reply.result || reply, focus);
      return;
    }
    state.phase = "review";
    state.preview = reply.preview;
    const left = new Date(reply.preview.expiresAt).getTime() - Date.now();
    if (Number.isFinite(left)) state.timer = setTimeout(() => current() && state.phase === "review" && askCardEnd(exID, "expired", ""), Math.max(left, 0));
    askCardRender(exID, focus ? "confirm" : "");
    askAnnounce(`Review ready: ${String(reply.preview.title || proposal.title).replace(/[?.!]+$/, "")}. Nothing changes until you confirm.`);
  } catch {
    if (current()) askCardEnd(exID, "uncertain", "Looptender did not answer, so there is no review. Nothing changed.", focus);
  }
}

async function askCardConfirm(exID) {
  const proposal = ask.proposals.get(exID);
  const state = askCardState(exID);
  if (!proposal || state.phase !== "review" || !state.preview) return;
  clearTimeout(state.timer);
  state.attempt += 1;
  const { form } = state.preview;
  state.phase = "saving";
  askCardRender(exID);
  try {
    const reply = await post(apiRelPath(proposal.confirmPath), proposal.confirmBody, form);
    const result = reply.result || (reply.outcome ? reply : { outcome: "error", text: "Looptender gave no result." });
    if (finished.has(result.outcome)) {
      askCardEnd(exID, "confirmed", result.text || "Confirmed on this device.");
      refreshBoard().catch(() => {});
      return;
    }
    askCardResult(exID, result, "", true);
  } catch {
    askCardEnd(exID, "uncertain", "Looptender did not answer. Check before trying again.");
  }
}

function askCardCancel(exID) {
  const state = askCardState(exID);
  if (state.phase === "review") askCardEnd(exID, "cancelled", "", "review");
}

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
    const why = reply && !reply.ok && reply.data && typeof reply.error === "string" && reply.error.trim() ? ` · ${reply.error.trim().slice(0, 160)}` : "";
    const reason = ask.info?.askUnavailableReason;
    askSetState(typeof reason === "string" && reason.trim() ? reason.trim() : `Ask is not available in this session${why}`, "unavailable");
    askEnableInput(false);
    settingsButton.hidden = true;
    askEl("ask-setup").hidden = true;
    askEl("ask-privacy").hidden = true;
    return;
  }
  settingsButton.hidden = state.state === "off";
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
        reply.status === 403
          ? reply.error || "Ask settings require a person's local session."
          : `Ask settings could not be read: ${reply.error || `HTTP ${reply.status}`}.`;
    } else {
      ask.settingsError = "Ask settings could not be read.";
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
    : held.length
      ? `None of your accounts can answer Ask yet: ${held.join(", ")}. Ask answers on Claude Code accounts.`
      : "No accounts are set up yet. Add one in Accounts.";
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
    let text = ex.reason || askOutcomes[ex.outcome] || "Ask could not answer.";
    if (ex.outcome === "limit" && ex.limitResetsAt) text += ex.reason ? ` · resets ${clockText(ex.limitResetsAt)}` : ` The first resets at ${clockText(ex.limitResetsAt)}.`;
    if (!ex.reason && ex.outcome === "unknown" && ex.errorClass) text += ` (${ex.errorClass})`;
    a.textContent = text;
    if (ex.detail) {
      a.title = ex.detail;
      const why = document.createElement("span");
      why.className = "visually-hidden";
      why.textContent = `: ${ex.detail}`;
      a.append(why);
    }
  }
  item.append(a);
  const prepares = ex.outcome === "answered" && ex.answer && validAskProposal(ex.answer.prepare);
  if (prepares) item.append(askProposalCard(ex.id, ex.answer.prepare, ex.prepared));
  if (ex.outcome === "answered" && ex.answer && !prepares && !ex.answer.setup && askOpenAddress(ex.answer.open)) {
    item.append(askOpenNode(ex.answer.open));
  }
  if (ex.outcome === "answered" && ex.answer && validAskSetup(ex.answer.setup)) {
    item.append(askSetupNode(ex.id, ex.answer.setup));
  }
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
  if (ex.outcome !== "answering" && ask.fresh.delete(ex.id) && prepares && ex.answer.prepare.action !== "resume" && askCardState(ex.id).phase === "idle") {
    askCardPrepare(ex.id, "");
  }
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

function askTicked() {
  const last = [...document.querySelectorAll("[data-ask-setup]")].filter((card) => card.querySelector(".lp-picks")).at(-1);
  const state = last && ask.setups.get(last.dataset.askSetup);
  return state ? { ticked: [...state.ticked] } : {};
}

async function askSend(body) {
  if (body.conversation) Object.assign(body, askTicked());
  ask.pending = true;
  askEnableInput(false);
  let reply = await askFetch("ask", body);
  if (reply.status === 404 && body.conversation) {
    askClearLog();
    delete body.conversation;
    delete body.ticked;
    reply = await askFetch("ask", body);
  }
  if (!reply.ok) {
    ask.pending = false;
    askSetState((reply.data && reply.data.error) || `Ask refused the question (HTTP ${reply.status}).`, "problem");
    askEnableInput(Boolean(ask.info && ask.info.ask && ask.info.ask.state === "ready"));
    return false;
  }
  askRemember(reply.data.conversation);
  if (reply.data.exchange) ask.fresh.add(reply.data.exchange);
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
      const row = document.querySelector(`tr[data-account="${CSS.escape(c.label || "")}"] th .account-ident`);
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
    const cardButton = event.target.closest("button[data-ask-card]");
    if (cardButton && !cardButton.disabled) {
      const exID = cardButton.dataset.askExchange;
      if (cardButton.dataset.askCard === "confirm") askCardConfirm(exID);
      else if (cardButton.dataset.askCard === "cancel") askCardCancel(exID);
      else if (cardButton.dataset.askCard === "access") askCardAccess(exID);
      else askCardPrepare(exID, "confirm");
      return;
    }
    const button = event.target.closest("button[data-larger]");
    if (button && ask.conv && !ask.pending) askSend({ conversation: ask.conv, larger: button.dataset.larger });
  });
  askEl("ask-log").addEventListener("change", (event) => {
    const box = event.target.closest("input[data-ask-tick]");
    if (box) askCardTick(box);
  });
  askEl("ask-settings-open").addEventListener("click", () => {
    const off = ask.info && ask.info.ask && ask.info.ask.state === "off";
    askOpenSettings(off || askEl("ask-setup").hidden);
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

const workNew = {
  dialog: null,
  preview: null,
  lastPayload: null,
  mode: "confirm",
  parents: new Map(),
  options: null,
  optionsFor: "",
  optionsSeq: 0,
  optionsLoading: false,
  preparing: false,
  branchTouched: false,
};

const workNewOther = "\u0000other";
const workNewFields = ["parent", "repo", "base", "branch", "id", "brief", "route"];

function workNewEl(id) {
  return document.getElementById(id);
}

function workNewShowStep(step) {
  const form = workNewEl("work-new-form");
  const reviewPane = workNewEl("work-new-review");
  if (!form || !reviewPane) return;
  const isReview = step === "review";
  form.hidden = isReview;
  reviewPane.hidden = !isReview;
}

function workNewSetError(el, result) {
  if (!el) return;
  if (!result) {
    el.textContent = "";
    delete el.dataset.outcome;
    return;
  }
  el.dataset.outcome = result.outcome || "error";
  el.textContent = formatResultText(result);
}

function workNewFieldInputs(field) {
  switch (field) {
    case "repo":
      return [workNewEl("work-new-repo-pick"), workNewEl("work-new-repo")];
    case "base":
      return [workNewEl("work-new-base-pick"), workNewEl("work-new-base")];
    case "route":
      return [workNewEl("work-new-route-mode"), workNewEl("work-new-route-custom")];
    default:
      return [workNewEl(`work-new-${field}`)];
  }
}

function workNewClearFieldError(field) {
  const note = workNewEl(`work-new-${field}-error`);
  if (note) note.textContent = "";
  for (const input of workNewFieldInputs(field)) input?.removeAttribute("aria-invalid");
}

function workNewClearFieldErrors() {
  for (const field of workNewFields) workNewClearFieldError(field);
}

function workNewShowFieldError(field, text) {
  const note = workNewEl(`work-new-${field}-error`);
  if (!note) return false;
  if (field === "id" || field === "route") workNewEl("work-new-more").open = true;
  note.textContent = text;
  const inputs = workNewFieldInputs(field).filter((input) => input && !input.hidden);
  if ((field === "repo" || field === "base") && inputs.length > 1) inputs.shift();
  for (const input of inputs) input.setAttribute("aria-invalid", "true");
  inputs[0]?.focus();
  return true;
}

function workNewShowResult(result) {
  const errorEl = workNewEl("work-new-error");
  workNewClearFieldErrors();
  workNewSetError(errorEl, null);
  if (result && result.field && workNewShowFieldError(result.field, formatResultText(result))) return;
  workNewSetError(errorEl, result);
}

function workNewProject(entry) {
  if (entry.group && entry.group !== "Other loops") return entry.group;
  return entry.loop.project || "";
}

function workNewParentLabel(entry, dir) {
  const l = entry.loop;
  const project = workNewProject(entry);
  let name = dir ? cardTitle(entry) : entry.title;
  const provider = l.providerName || l.provider || "";
  if (project && !name.startsWith(`${project} · `)) name = `${project} · ${name}`;
  if (provider && !/\([^()]+\)$/.test(name)) name = `${name} (${provider})`;
  return name;
}

async function workNewPopulateParents() {
  const select = workNewEl("work-new-parent");
  if (!select) return;
  let options = [];
  try {
    const [response, dir] = await Promise.all([
      fetch(new URL("snapshot", api), {
        credentials: "same-origin",
        headers: { Accept: "application/json" },
      }),
      loadLoopDirectory(),
    ]);
    if (response.ok) {
      const snap = await response.json();
      const loops = (snap.loops || []).filter((l) => !l.archived);
      options = orderedLoops(loops, dir)
        .filter((entry) => !entry.retired)
        .map((entry) => {
          const l = entry.loop;
          const name = workNewParentLabel(entry, dir);
          const state = l.phrase || l.state || "";
          return { key: l.key, name, label: [name, state].filter(Boolean).join(" · "), group: dir ? entry.group : "", loopName: entry.name };
        });
    }
  } catch {}
  if (options.length === 0) {
    options = [...document.querySelectorAll("#board .work-table tr.coord[data-key]")].map((row) => {
      const name = row.querySelector("a.loop-link")?.textContent?.trim() || row.dataset.key;
      return { key: row.dataset.key, name, label: name };
    });
  }
  const current = select.value;
  const nodes = [];
  const groups = new Map();
  workNew.parents = new Map(options.map((o) => [o.key, o]));
  for (const item of options) {
    const opt = document.createElement("option");
    opt.value = item.key;
    opt.textContent = item.label;
    if (item.loopName) opt.title = `Loop name: ${item.loopName}`;
    if (!item.group) {
      nodes.push(opt);
      continue;
    }
    let group = groups.get(item.group);
    if (!group) {
      group = document.createElement("optgroup");
      group.label = item.group;
      groups.set(item.group, group);
      nodes.push(group);
    }
    group.append(opt);
  }
  select.replaceChildren(...nodes);
  if (current && options.some((o) => o.key === current)) {
    select.value = current;
  }
}

function workNewPreferredParent(requested) {
  if (requested && workNew.parents.has(requested)) return requested;
  const selected = document.querySelector("#board .work-table tr.coord.selected[data-key]");
  if (selected && workNew.parents.has(selected.dataset.key)) return selected.dataset.key;
  const fromURL = new URL(location.href).searchParams.get("loop");
  if (fromURL && workNew.parents.has(fromURL)) return fromURL;
  return "";
}

function workNewUpdateLead() {
  const target = workNewEl("work-new-lead-parent");
  if (!target) return;
  const parent = workNew.parents.get(workNewEl("work-new-parent").value);
  target.textContent = parent ? parent.name : "a coordinator";
}

function workNewFillSelect(select, items, otherLabel) {
  const nodes = items.map((item) => {
    const opt = document.createElement("option");
    opt.value = item.value;
    opt.textContent = item.label;
    return opt;
  });
  const other = document.createElement("option");
  other.value = workNewOther;
  other.textContent = otherLabel;
  nodes.push(other);
  select.replaceChildren(...nodes);
}

function workNewToggleOther(select, input) {
  const other = select.value === workNewOther;
  input.hidden = !other;
  return other;
}

function workNewCurrentRepo(path = workNewEl("work-new-repo-pick").value) {
  return workNew.options?.repositories.find((repo) => repo.path === path);
}

function workNewHasDefault(repo) {
  return repo?.defaultBase && repo.bases?.includes(repo.defaultBase);
}

function workNewRenderBases() {
  const pick = workNewEl("work-new-base-pick");
  const input = workNewEl("work-new-base");
  const repo = workNewCurrentRepo();
  const bases = repo?.bases || [];
  workNewClearFieldError("base");
  if (!bases.length) {
    pick.hidden = true;
    pick.replaceChildren();
    input.hidden = false;
    return;
  }
  workNewFillSelect(
    pick,
    bases.map((ref) => ({ value: ref, label: ref === repo.defaultBase ? `${ref} (default)` : ref })),
    "Another branch or ref…",
  );
  pick.hidden = false;
  pick.value = workNewHasDefault(repo) ? repo.defaultBase : workNewOther;
  workNewToggleOther(pick, input);
}

function workNewRenderRepoHint() {
  const hint = workNewEl("work-new-repo-hint");
  const repo = workNewCurrentRepo();
  if (!repo) {
    hint.textContent = "";
    return;
  }
  const parts = [repo.path];
  if (repo.current) parts.push(`on ${repo.current}`);
  if (repo.unreadable) parts.push(repo.unreadable);
  hint.textContent = parts.join(" · ");
}

function workNewRenderRepos() {
  const pick = workNewEl("work-new-repo-pick");
  const input = workNewEl("work-new-repo");
  const repos = workNew.options ? workNew.options.repositories : [];
  if (!repos.length) {
    pick.hidden = true;
    pick.replaceChildren();
    input.hidden = false;
    workNewRenderRepoHint();
    workNewRenderBases();
    return;
  }
  workNewFillSelect(
    pick,
    repos.map((repo) => ({ value: repo.path, label: repo.name || repo.path })),
    "Another path…",
  );
  pick.hidden = false;
  const typed = input.value || workNewEl("work-new-base").value;
  pick.value = typed ? workNewOther : repos[0].path;
  workNewToggleOther(pick, input);
  workNewRenderRepoHint();
  workNewRenderBases();
}

function workNewUpdatePrepare() {
  workNewEl("work-new-prepare").disabled = workNew.optionsLoading || workNew.preparing;
}

async function workNewLoadOptions(parent) {
  const seq = ++workNew.optionsSeq;
  if (parent !== workNew.optionsFor) {
    workNewEl("work-new-repo").value = "";
    workNewEl("work-new-base").value = "";
  }
  workNew.options = null;
  workNew.optionsFor = parent;
  workNew.optionsLoading = Boolean(parent);
  workNewUpdatePrepare();
  workNewRenderRepos();
  if (!parent) return;
  let doc;
  try {
    const url = new URL("work/new/options", api);
    url.searchParams.set("parent", parent);
    const response = await fetch(url, { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (seq !== workNew.optionsSeq) return;
    if (response.ok) doc = await response.json();
  } catch {}
  if (seq !== workNew.optionsSeq) return;
  if (Array.isArray(doc?.repositories)) {
    workNew.options = doc;
    workNewRenderRepos();
  }
  workNew.optionsLoading = false;
  workNewUpdatePrepare();
}

function workNewSuggestBranch() {
  const brief = workNewEl("work-new-brief").value || "";
  const words = brief
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[^a-z0-9\s-]/g, " ")
    .split(/[\s-]+/)
    .filter(Boolean)
    .slice(0, 5);
  const slug = words.join("-").slice(0, 40).replace(/-+$/, "");
  if (slug) return `lane/${slug}`;
  const stamp = new Date().toISOString().slice(0, 16).replace(/[-:T]/g, "");
  return `lane/task-${stamp}`;
}

function workNewRefreshBranch() {
  if (workNew.branchTouched) return;
  const branch = workNewEl("work-new-branch");
  branch.value = (workNewEl("work-new-brief").value || "").trim() ? workNewSuggestBranch() : "";
}

async function openWorkNewDialog(requestedParent = "") {
  if (document.body.dataset.mode === "remote" || document.body.dataset.person === "false") return;
  const dialog = workNewEl("work-new-dialog");
  if (!dialog) return;
  workNew.dialog = dialog;
  workNew.preview = null;
  workNew.mode = "confirm";
  workNewSetError(workNewEl("work-new-error"), null);
  workNewSetError(workNewEl("work-new-review-result"), null);
  workNewClearFieldErrors();
  workNewShowStep("form");
  await workNewPopulateParents();
  const parentSelect = workNewEl("work-new-parent");
  const preferred = workNewPreferredParent(requestedParent);
  if (preferred) parentSelect.value = preferred;
  workNewUpdateLead();
  if (parentSelect.value !== workNew.optionsFor || !workNew.options) {
    await workNewLoadOptions(parentSelect.value);
  }
  if (!dialog.open) dialog.showModal();
  workNewEl("work-new-brief").focus();
}

function workNewPayloadFromForm() {
  const parent = (workNewEl("work-new-parent").value || "").trim();
  const repoPick = workNewEl("work-new-repo-pick");
  const repo =
    !repoPick.hidden && repoPick.value !== workNewOther
      ? repoPick.value
      : workNewEl("work-new-repo").value;
  const basePick = workNewEl("work-new-base-pick");
  const base =
    !basePick.hidden && basePick.value !== workNewOther
      ? basePick.value
      : workNewEl("work-new-base").value;
  const branchInput = workNewEl("work-new-branch");
  if (!branchInput.value.trim() && (workNewEl("work-new-brief").value || "").trim()) {
    branchInput.value = workNewSuggestBranch();
  }
  const branch = branchInput.value.trim();
  const id = (workNewEl("work-new-id").value || "").trim();
  const routeMode = workNewEl("work-new-route-mode").value;
  const route =
    routeMode === "custom"
      ? (workNewEl("work-new-route-custom").value || "").trim()
      : routeMode;
  const brief = workNewEl("work-new-brief").value || "";
  const payload = { kind: "lane", parent, repo, branch, brief };
  if (base) payload.base = base;
  if (id) payload.id = id;
  if (route) payload.route = route;
  return payload;
}

function workNewCheckLocally(payload) {
  if (!payload.brief.trim()) return { field: "brief", text: "Describe the task for the lane." };
  if (!payload.parent) return { field: "parent", text: "Choose the coordinator this lane belongs to." };
  if (!payload.repo) return { field: "repo", text: "Choose a repository, or type the path of one this coordinator tracks." };
  if (!workNewEl("work-new-repo").hidden && /[\r\n]/.test(payload.repo)) {
    return { field: "repo", text: "Type the repository path on one line." };
  }
  if (/[\r\n]/.test(payload.base)) return { field: "base", text: "Type the branch or ref on one line." };
  const repo = workNewCurrentRepo(payload.repo);
  if (!payload.base && workNew.options?.repositories.length && !workNewHasDefault(repo)) {
    return { field: "base", text: "No default is listed for this exact path. Choose or type a branch or ref." };
  }
  return null;
}

function workNewRenderFacts(preview) {
  const facts = workNewEl("work-new-review-facts");
  if (!facts) return;
  const routeDesc = [
    preview.route,
    preview.routeModel && preview.routeEffort
      ? `${preview.routeModel} (${preview.routeEffort})`
      : preview.routeModel,
    preview.routeSource ? `from ${preview.routeSource}` : "",
  ]
    .filter(Boolean)
    .join(" · ");
  const caps = preview.caps
    ? `${preview.caps.running} of ${preview.caps.maxActive} running · ${preview.caps.today} of ${preview.caps.maxPerDay} today`
    : "—";
  const entries = [
    ["Coordinator", preview.parentName || preview.parent],
    ["Lane", preview.id],
    ["Route", routeDesc || "—"],
    ["Branch", `${preview.branch} ← ${preview.base}`],
    ["Caps", caps],
    ["Brief digest", preview.briefDigest || "—"],
  ];
  facts.replaceChildren(
    ...entries.map(([label, value]) => {
      const wrap = document.createElement("div");
      const dt = document.createElement("dt");
      dt.textContent = label;
      const dd = document.createElement("dd");
      if (label === "Brief digest" || label === "Branch" || label === "Lane") {
        dd.className = "mono";
      }
      dd.textContent = value;
      wrap.append(dt, dd);
      return wrap;
    }),
  );
}

function strongerRouteAsk(prefix, preview) {
  const asked = Boolean(preview.strongerRoute);
  const check = workNewEl(`${prefix}-stronger-confirm`);
  check.checked = false;
  check.disabled = false;
  workNewEl(`${prefix}-stronger-text`).textContent = asked
    ? preview.strongerRouteWarning ||
      (Array.isArray(preview.warnings) && preview.warnings[0]) ||
      "Selected lane route is stronger than the coordinator loop. Explicit confirmation is required."
    : "";
  workNewEl(`${prefix}-stronger`).hidden = !asked;
  return asked;
}

function strongerRouteAnswer(prefix, preview) {
  const asked = Boolean(preview.strongerRoute);
  const check = workNewEl(`${prefix}-stronger-confirm`);
  if (asked && !check.checked) {
    return {
      asked,
      refusal: { outcome: "refused", text: "Confirm the stronger-route warning before starting this lane." },
    };
  }
  check.disabled = true;
  return { asked, refusal: null };
}

function workNewRenderPreview(preview) {
  workNew.preview = preview;
  workNew.mode = "confirm";
  workNewEl("work-new-review-title").textContent = preview.title || "Review lane launch";
  workNewRenderFacts(preview);
  const list = workNewEl("work-new-review-lines");
  list.replaceChildren(
    ...(preview.lines || []).map((line) => {
      const li = document.createElement("li");
      li.textContent = line.map(formatPart).join("");
      return li;
    }),
  );
  const confirmButton = workNewEl("work-new-confirm");
  workNewSetError(workNewEl("work-new-review-result"), null);
  confirmButton.hidden = false;
  confirmButton.textContent = preview.confirm || "Confirm on this device";
  confirmButton.disabled = strongerRouteAsk("work-new", preview);
  workNewShowStep("review");
  workNewEl("work-new-review-title").focus();
}

async function workNewPrepare(payload) {
  if (workNew.optionsLoading || workNew.preparing) return;
  const errorEl = workNewEl("work-new-error");
  workNewSetError(errorEl, null);
  workNewClearFieldErrors();
  workNewSetError(workNewEl("work-new-review-result"), null);
  const local = workNewCheckLocally(payload);
  if (local) {
    workNewShowStep("form");
    workNewShowFieldError(local.field, local.text);
    return;
  }
  workNew.preparing = true;
  workNewUpdatePrepare();
  try {
    const infoResponse = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!infoResponse.ok) {
      workNewSetError(errorEl, (await readReply(infoResponse)).result);
      workNewShowStep("form");
      return;
    }
    const info = await infoResponse.json();
    if (info.changes === "remote" || info.changes === "off" || !info.person || !info.form) {
      workNewSetError(errorEl, {
        outcome: "refused",
        text: info.nonPersonReason || "Starting a lane requires a person's own local Studio session on the computer running Looptender.",
      });
      workNewShowStep("form");
      return;
    }
    workNew.lastPayload = payload;
    const reply = await post("work/new/prepare", payload, info.form);
    if (reply.preview) {
      workNewRenderPreview(reply.preview);
      return;
    }
    workNewShowStep("form");
    workNewShowResult(reply.result || reply);
  } catch {
    workNewSetError(errorEl, { outcome: "error", text: "Looptender did not answer." });
    workNewShowStep("form");
  } finally {
    workNew.preparing = false;
    workNewUpdatePrepare();
  }
}

async function workNewConfirm() {
  const confirmButton = workNewEl("work-new-confirm");
  const resultEl = workNewEl("work-new-review-result");
  if (workNew.mode === "prepare" || !workNew.preview) {
    if (workNew.lastPayload) {
      await workNewPrepare(workNew.lastPayload);
    }
    return;
  }
  const stronger = strongerRouteAnswer("work-new", workNew.preview);
  if (stronger.refusal) {
    workNewSetError(resultEl, stronger.refusal);
    return;
  }
  confirmButton.disabled = true;
  try {
    const reply = await post(
      "work/new/confirm",
      { action: "launch_lane", confirmStrongerRoute: stronger.asked },
      workNew.preview.form,
    );
    workNew.preview = null;
    const result = reply.result || (reply.outcome ? reply : {
      outcome: "error",
      text: "Looptender gave no result.",
    });
    if (finished.has(result.outcome)) {
      workNewEl("work-new-form").reset();
      workNewEl("work-new-route-custom-wrap").hidden = true;
      workNewEl("work-new-more").open = false;
      workNew.branchTouched = false;
      workNew.optionsFor = "";
      workNewEl("work-new-dialog").close();
      showMessage(result.text);
      await refreshBoard();
      return;
    }
    workNewSetError(resultEl, result);
    if (result.retry || result.outcome === "review_again") {
      workNew.mode = "prepare";
      confirmButton.textContent = "Review again";
      confirmButton.hidden = false;
      confirmButton.disabled = false;
    } else {
      confirmButton.hidden = true;
    }
  } catch {
    workNewSetError(resultEl, {
      outcome: "uncertain",
      text: "Looptender did not answer; check Work before trying again.",
    });
    confirmButton.hidden = true;
  }
}

function workNewInit() {
  const dialog = workNewEl("work-new-dialog");
  if (!dialog) return;
  workNew.dialog = dialog;
  const closeDialog = () => dialog.close();
  workNewEl("work-new-close").addEventListener("click", closeDialog);
  workNewEl("work-new-cancel").addEventListener("click", closeDialog);
  workNewEl("work-new-review-close").addEventListener("click", closeDialog);
  workNewEl("work-new-back").addEventListener("click", () => {
    workNew.preview = null;
    workNewSetError(workNewEl("work-new-review-result"), null);
    workNewShowStep("form");
  });
  workNewEl("work-new-parent").addEventListener("change", async (event) => {
    workNewUpdateLead();
    workNewClearFieldErrors();
    await workNewLoadOptions(event.target.value);
  });
  workNewEl("work-new-repo-pick").addEventListener("change", (event) => {
    const other = workNewToggleOther(event.target, workNewEl("work-new-repo"));
    workNewEl("work-new-base").value = "";
    workNewRenderRepoHint();
    workNewRenderBases();
    if (other) workNewEl("work-new-repo").focus();
  });
  workNewEl("work-new-base-pick").addEventListener("change", (event) => {
    if (workNewToggleOther(event.target, workNewEl("work-new-base"))) workNewEl("work-new-base").focus();
  });
  for (const id of ["work-new-repo", "work-new-base"]) {
    workNewEl(id).addEventListener("keydown", (event) => {
      if (event.key !== "Enter" || event.isComposing) return;
      event.preventDefault();
      workNewEl("work-new-prepare").click();
    });
  }
  workNewEl("work-new-brief").addEventListener("input", workNewRefreshBranch);
  workNewEl("work-new-branch").addEventListener("input", (event) => {
    workNew.branchTouched = event.target.value.trim() !== "";
  });
  for (const field of workNewFields) {
    for (const input of workNewFieldInputs(field)) {
      input?.addEventListener("input", () => workNewClearFieldError(field));
    }
  }
  workNewEl("work-new-route-mode").addEventListener("change", (event) => {
    const custom = event.target.value === "custom";
    const wrap = workNewEl("work-new-route-custom-wrap");
    const input = workNewEl("work-new-route-custom");
    wrap.hidden = !custom;
    input.required = custom;
    if (custom) input.focus();
  });
  workNewEl("work-new-stronger-confirm").addEventListener("change", (event) => {
    if (workNew.preview && workNew.preview.strongerRoute && workNew.mode === "confirm") {
      workNewEl("work-new-confirm").disabled = !event.target.checked;
    }
  });
  workNewEl("work-new-form").addEventListener("submit", async (event) => {
    event.preventDefault();
    await workNewPrepare(workNewPayloadFromForm());
  });
  workNewEl("work-new-confirm").addEventListener("click", workNewConfirm);
}

document.addEventListener("DOMContentLoaded", workNewInit);

const workCoord = { options: null, preview: null, lastPayload: null, mode: "confirm", seq: 0, session: 0, request: 0, pending: false, sliceAsked: false, check: "", agreement: "standard", runs: "", model: "", effort: "", report: "", draft: null };

function workCoordCurrent(session, request) {
  const dialog = workNewEl("work-coord-dialog");
  return Boolean(dialog && dialog.open) && session === workCoord.session && request === workCoord.request;
}
const workCoordOther = workNewOther;
const workCoordFields = ["project", "route", "account", "model", "effort", "agreement", "goal", "slice", "talksTo", "report", "toolchains"];
const workCoordLimits = { goal: 300, slice: 200 };
const workCoordStart = "looptender init";

const workCoordAdviceRules = [
  [["project"], /submodule/i, `Start this coordinator from a terminal with ${workCoordStart} in the project's folder, or choose a checkout without submodules; Studio never runs Git inside another repository.`],
  [["project"], /separate settings for each worktree/i, `If no worktree of this project needs settings of its own, turn them off with git config --unset extensions.worktreeConfig and review again; otherwise start the coordinator from a terminal with ${workCoordStart}.`],
  [["project"], /partial clone/i, `Choose a full clone of the project, one made without --filter, or start the coordinator from a terminal with ${workCoordStart}.`],
  [["project"], /borrows objects|grafts/i, `Choose a standalone clone of the project, one made without --shared or --reference, or start the coordinator from a terminal with ${workCoordStart}.`],
  [["project"], /own Git settings/i, `If the project does not need that setting, remove it from the project's .git/config and review again; otherwise start the coordinator from a terminal with ${workCoordStart}.`],
  [["project"], /uncommitted changes/i, "Commit or stash the changes in the project's checkout, then review again."],
  [null, /another coordinator launch is running/i, "Wait for that launch to finish, then open New coordinator again."],
  [null, /the most a day/i, "Wait until the oldest of those launches is more than 24 hours old, then open New coordinator again."],
  [null, /record of coordinator launches|launch lock cannot be taken/i, "Check the coordinator-launches folder in Looptender's state folder: it must be a real folder, not a link, with a readable launches.json. No coordinator starts from Studio until it is."],
  [["project"], /already exists, perhaps from an earlier launch/i, "Look in that folder: if an earlier launch left it half set up and nothing in it is needed, remove it, then review again."],
  [["agreement"], /working agreement is /i, "Confirm the project's working agreement in a terminal with looptender project agreement set, then review again."],
  [["agreement"], /already has a working agreement/i, "Keep the project's agreement as it is here; to change it, run looptender project agreement set in a terminal first."],
  [["slice"], /slice of the work/i, "Say in one line what this coordinator takes on, so two coordinators do not do the same work."],
  [["goal", "slice"], /^The (goal|slice) must be/i, "Keep it to one line; letters outside English can take more than one byte each."],
  [["report"], /telegram is not set up/i, "Choose no reports, or pair Telegram on this device and open New coordinator again."],
  [["talksTo"], /no longer running here/i, "Close New coordinator and open it again to read the coordinators running now."],
  [["route", "account", "toolchains"], /not found on this device's PATH/i, "Install it, or put it on the PATH Looptender's service runs with, then review again."],
  [["toolchains"], /presence check/i, "Leave that toolchain out: Studio offers only the toolchains whose files are in the project's root."],
  [["project"], /no commit yet/i, "Make a first commit in the project, then review again."],
  [["project"], /choose the top folder/i, "Choose the checkout's top folder named above."],
  [["route"], /account folder cannot be found/i, "The route's account folder is missing: check that account under Accounts, or choose another route."],
  [["account"], /folder cannot be found/i, "Check that account under Accounts, or choose something else under Runs on."],
  [["project"], /cannot be found|full path/i, "Type the full path of the project's top folder, or choose a known project."],
];

const workCoordFieldAdvice = {
  route: "Choose something else under Runs on, or turn on a headless Claude Code route under Routes.",
  account: "Choose something else under Runs on, or check that account under Accounts.",
  model: "Choose another model, or close New coordinator and open it again to read the models offered now.",
  effort: "Choose another effort, or close New coordinator and open it again to read the efforts offered now.",
  agreement: "Choose Standard or Local only and review again.",
  goal: "Keep the goal to one line of at most 300 bytes.",
  slice: "Keep the share of the work to one line of at most 200 bytes.",
  talksTo: "Close New coordinator and open it again to read the coordinators running now.",
  report: "Choose no reports, or pair Telegram on this device first.",
  toolchains: "Leave out the toolchains the project's root does not name.",
};

function workCoordAdvice(result) {
  if (!result) return "";
  if (typeof result.advice === "string") return result.advice;
  switch (result.outcome) {
    case "uncertain":
      return `Whether it started is unknown. Do what the message says first, then check this loop on Work or with ${workCoord.check || "looptender status"}. Do not start it again, from here or anywhere else, until you know.`;
    case "failed":
      return "Fix what the message names before trying again; this launch still counts against today's cap.";
    case "review_again":
      return "Review again to see what changed.";
  }
  const text = result.text || "";
  for (const [fields, pattern, advice] of workCoordAdviceRules) {
    if ((!fields || fields.includes(result.field || "")) && pattern.test(text)) return advice;
  }
  return workCoordFieldAdvice[result.field] || `Fix what the message names and review again, or start the coordinator from a terminal with ${workCoordStart}.`;
}

function workCoordShowStep(step) {
  workNewEl("work-coord-form").hidden = step !== "form";
  workNewEl("work-coord-review").hidden = step !== "review";
  workNewEl("work-coord-elsewhere").hidden = step !== "elsewhere";
}

function workCoordFieldInputs(field) {
  switch (field) {
    case "project":
      return [workNewEl("work-coord-project-pick"), workNewEl("work-coord-project")];
    case "agreement":
      return [...document.querySelectorAll("#work-coord-form input[name=agreement]")];
    case "talksTo":
      return [...document.querySelectorAll("#work-coord-peers input")];
    case "toolchains":
      return [workNewEl("work-coord-lanes")];
    case "route":
    case "account":
      return [workNewEl("work-coord-runs")];
    default:
      return [workNewEl(`work-coord-${field}`)];
  }
}

function workCoordSetProblem(box, textEl, adviceEl, result) {
  if (!result) {
    box.hidden = true;
    textEl.textContent = "";
    adviceEl.textContent = "";
    delete textEl.dataset.outcome;
    return;
  }
  workNewSetError(textEl, result);
  adviceEl.textContent = workCoordAdvice(result);
  box.hidden = false;
}

function workCoordClear() {
  for (const field of workCoordFields) {
    const note = workNewEl(`work-coord-${field}-error`);
    if (note) note.textContent = "";
    for (const input of workCoordFieldInputs(field)) input?.removeAttribute("aria-invalid");
  }
  workCoordSetProblem(workNewEl("work-coord-problem"), workNewEl("work-coord-error"), workNewEl("work-coord-advice"), null);
}

function workCoordShowResult(result) {
  workCoordClear();
  if (result && result.field === "slice") workCoordAskSlice();
  if (result && result.field === "goal") workNewEl("work-coord-goal-wrap").hidden = false;
  const note = result && result.field ? workNewEl(`work-coord-${result.field}-error`) : null;
  if (note) {
    const fields = result.field === "project" && workNewEl("work-coord-project-pick").value === workCoordOther
      ? [workNewEl("work-coord-project")]
      : workCoordFieldInputs(result.field);
    const inputs = fields.filter((input) => input && !input.hidden && !input.closest("[hidden]"));
    if (inputs.length) {
      note.textContent = `${formatResultText(result)} ${workCoordAdvice(result)}`.trim();
      const more = workNewEl("work-coord-more");
      if (more.contains(inputs[0])) more.open = true;
      for (const input of inputs) input.setAttribute("aria-invalid", "true");
      (inputs.find((input) => !input.disabled) || more.querySelector("summary")).focus();
      return;
    }
  }
  workCoordSetProblem(workNewEl("work-coord-problem"), workNewEl("work-coord-error"), workNewEl("work-coord-advice"), result);
}

function workCoordAskSlice() {
  workCoord.sliceAsked = true;
  const wrap = workNewEl("work-coord-slice-wrap");
  wrap.hidden = false;
  const hint = workNewEl("work-coord-slice-hint");
  if (!hint.textContent) hint.textContent = "This project already has a coordinator. The new one is a second coordinator for the share you name.";
}

function workCoordBytes(text) {
  return new TextEncoder().encode(text).length;
}

function workCoordProjects() {
  return workCoord.options ? workCoord.options.projects : [];
}

function workCoordCurrentProject() {
  const pick = workNewEl("work-coord-project-pick");
  if (pick.value === workCoordOther) return null;
  return workCoordProjects().find((p) => p.path === pick.value) || null;
}

function workCoordAgreementName(preset) {
  return preset === "local" ? "Local only" : preset === "standard" ? "Standard" : preset || "unknown";
}

function workCoordRenderProject() {
  const pick = workNewEl("work-coord-project-pick");
  const input = workNewEl("work-coord-project");
  const hint = workNewEl("work-coord-project-hint");
  const project = workCoordCurrentProject();
  const other = pick.value === workCoordOther;
  input.hidden = !other;
  const sliceWrap = workNewEl("work-coord-slice-wrap");
  const agreementHint = workNewEl("work-coord-agreement-hint");
  const radios = [...document.querySelectorAll("#work-coord-form input[name=agreement]")];
  const goal = workNewEl("work-coord-goal");
  const goalWrap = workNewEl("work-coord-goal-wrap");
  let locked = false;
  if (!project) {
    hint.textContent = other ? "The top folder of a Git checkout with at least one commit. Studio adds it to Cortex if it is new." : "";
    sliceWrap.hidden = !workCoord.sliceAsked;
    agreementHint.textContent = "";
  } else {
    const parts = [project.path];
    parts.push(project.coordinators.length ? `coordinator: ${project.coordinators.join(", ")}` : "no coordinator yet");
    hint.textContent = parts.join(" · ");
    sliceWrap.hidden = project.coordinators.length === 0 && !workCoord.sliceAsked;
    workNewEl("work-coord-slice-hint").textContent = project.coordinators.length
      ? `${project.coordinators.join(", ")} already coordinates this project. The new one is a second coordinator for the share you name.`
      : "";
    if (project.agreement === "confirmed") {
      locked = true;
      for (const radio of radios) radio.checked = radio.value === project.preset;
      agreementHint.textContent = `This project's agreement is ${workCoordAgreementName(project.preset)}, confirmed by a person. To change it, run looptender project agreement set in a terminal.`;
    } else if (project.agreement === "unset") {
      agreementHint.textContent = "This project has no agreement yet; the one you choose is recorded as answered by you from Studio.";
    } else {
      agreementHint.textContent = `This project's agreement is ${project.agreement}. Confirm it in a terminal with looptender project agreement set before starting a coordinator here.`;
    }
  }
  if (!locked) for (const radio of radios) radio.checked = radio.value === workCoord.agreement;
  for (const radio of radios) radio.disabled = locked;
  goal.disabled = locked;
  goalWrap.hidden = locked;
  workCoordRenderChosen();
}

function workCoordRenderChosen() {
  const project = workCoordCurrentProject();
  const agreement = document.querySelector("#work-coord-form input[name=agreement]:checked");
  const peers = document.querySelectorAll("#work-coord-peers input:checked").length;
  const review = project && project.agreement !== "confirmed" && project.agreement !== "unset";
  workNewEl("work-coord-chosen").textContent = [
    review ? "Agreement needs confirming" : `${workCoordAgreementName(agreement?.value)} agreement`,
    workNewEl("work-coord-lanes").checked ? "Lanes on" : "Lanes off",
    peers ? `Talks to ${peers}` : "Talks to none",
    workNewEl("work-coord-report").value === "telegram" ? "Reports to Telegram" : "Reports off",
  ].join(" · ");
}

function workCoordRoutes() {
  return workCoord.options?.routes || [];
}

function workCoordAccounts() {
  return workCoord.options?.accounts || [];
}

function workCoordCurrentAccount() {
  const value = workNewEl("work-coord-runs").value;
  return workCoordAccounts().find((account) => `account:${account.id}` === value) || null;
}

function workCoordCurrentRoute() {
  const value = workNewEl("work-coord-runs").value;
  return workCoordRoutes().find((route) => `route:${route.id}` === value) || null;
}

function workCoordBlocked() {
  return !workCoord.options || Boolean(workCoord.options.hold) || workCoordRoutes().length + workCoordAccounts().length === 0;
}

function workCoordOption(value, text) {
  const option = document.createElement("option");
  option.value = value;
  option.textContent = text;
  return option;
}

function workCoordRenderRunner() {
  const account = workCoordCurrentAccount();
  const model = workNewEl("work-coord-model");
  const effort = workNewEl("work-coord-effort");
  const models = account ? account.models : [];
  const efforts = account ? account.efforts : [];
  model.replaceChildren(...models.map((m) => workCoordOption(m.id, m.name)));
  effort.replaceChildren(...efforts.map((e) => workCoordOption(e, e.charAt(0).toUpperCase() + e.slice(1))));
  if (account) {
    model.value = models.some((m) => m.id === workCoord.model) ? workCoord.model : account.defaultModel;
    effort.value = efforts.includes(workCoord.effort) ? workCoord.effort : account.defaultEffort;
  }
  workNewEl("work-coord-model-wrap").hidden = !account;
  workNewEl("work-coord-effort-wrap").hidden = !account;
  workNewEl("work-coord-runs-hint").textContent = account
    ? "For this coordinator only. The standard routes stay as they are."
    : workCoordCurrentRoute()
      ? "A headless Claude Code route from the standard route list."
      : "";
}

function workCoordAccountName(id) {
  const listed = [...workCoordAccounts(), ...(workCoord.options?.unavailableAccounts || [])];
  return listed.find((account) => account.id === id)?.name || "";
}

function workCoordRenderRuns() {
  const pick = workNewEl("work-coord-runs");
  const routes = workCoordRoutes().map((r) =>
    workCoordOption(`route:${r.id}`, [r.id, [r.model, r.effort].filter(Boolean).join(" · "), workCoordAccountName(r.account)].filter(Boolean).join(" — ")),
  );
  const accounts = workCoordAccounts().map((a) => workCoordOption(`account:${a.id}`, `${a.name} · ${workProviderLabels[a.provider] || a.provider}`));
  const all = [...accounts, ...routes];
  const obvious = routes[0] || (accounts.length === 1 ? accounts[0] : null);
  const kept = all.find((option) => option.value === workCoord.runs);
  const chosen = kept || (workCoord.runs ? null : obvious);
  const nodes = [];
  if (!chosen && all.length) {
    const prompt = workCoordOption("", workCoord.runs ? "Your earlier choice is gone. Choose again" : "Choose an account");
    prompt.disabled = true;
    nodes.push(prompt);
  }
  if (accounts.length && routes.length) {
    for (const [label, options] of [["Accounts", accounts], ["Standard routes", routes]]) {
      const group = document.createElement("optgroup");
      group.label = label;
      group.append(...options);
      nodes.push(group);
    }
  } else {
    nodes.push(...all);
  }
  pick.replaceChildren(...nodes);
  pick.value = chosen ? chosen.value : "";
  const older = !workCoord.options.accounts;
  workNewEl("work-coord-runs-set").hidden = !all.length;
  const unavailable = workCoord.options.unavailableAccounts || [];
  workNewEl("work-coord-unavailable-list").replaceChildren(
    ...unavailable.map((account) => {
      const li = document.createElement("li");
      const name = document.createElement("strong");
      name.textContent = account.name;
      li.append(name, ` · ${account.reason}`);
      return li;
    }),
  );
  workNewEl("work-coord-unavailable-title").hidden = Boolean(all.length);
  workNewEl("work-coord-unavailable").hidden = !unavailable.length;
  workNewEl("work-coord-none").hidden = Boolean(all.length || unavailable.length);
  workNewEl("work-coord-none-text").textContent = all.length
    ? ""
    : older
      ? "No headless Claude Code route is turned on."
      : "No account or route can run a coordinator yet.";
  const link = workNewEl("work-coord-none-link");
  link.textContent = all.length ? "" : older ? "Turn one on in Routes" : "Set one up in Accounts";
  link.setAttribute("href", older ? "routes" : "accounts");
  workCoordRenderRunner();
}

const workCoordDraftKey = "looptender-new-coordinator";

function workCoordStoredDraft() {
  if (workCoord.draft) return workCoord.draft;
  try {
    const saved = JSON.parse(sessionStorage.getItem(workCoordDraftKey) || "null");
    return saved && typeof saved === "object" && !Array.isArray(saved) ? saved : null;
  } catch {
    return null;
  }
}

function workCoordForgetDraft() {
  workCoord.draft = null;
  try {
    sessionStorage.removeItem(workCoordDraftKey);
  } catch {
    return;
  }
}

function workCoordKeepDraft() {
  const draft = {
    ...workCoordStoredDraft(),
    goal: workNewEl("work-coord-goal").value,
    slice: workNewEl("work-coord-slice").value,
    folder: workNewEl("work-coord-project").value,
    lanes: workNewEl("work-coord-lanes").checked,
    agreement: workCoord.agreement,
  };
  if (workCoord.options) {
    const pick = workNewEl("work-coord-project-pick").value;
    Object.assign(draft, {
      project: pick === workCoordOther ? "" : pick,
      sliceAsked: workCoord.sliceAsked,
      runs: workCoord.runs,
      model: workCoord.model,
      effort: workCoord.effort,
      report: workCoord.report,
      silent: [...document.querySelectorAll("#work-coord-peers input:not(:checked)")].map((box) => box.value),
    });
  }
  workCoord.draft = draft;
  try {
    sessionStorage.setItem(workCoordDraftKey, JSON.stringify(draft));
  } catch {
    return;
  }
}

function workCoordFillDraft() {
  const draft = workCoordStoredDraft() || {};
  const text = (value) => (typeof value === "string" ? value : "");
  workNewEl("work-coord-form").reset();
  workNewEl("work-coord-goal").value = text(draft.goal);
  workNewEl("work-coord-slice").value = text(draft.slice);
  workNewEl("work-coord-project").value = text(draft.folder);
  workNewEl("work-coord-lanes").checked = draft.lanes !== false;
  workCoord.agreement = draft.agreement === "local" ? "local" : "standard";
  workCoord.sliceAsked = draft.sliceAsked === true;
  for (const key of ["runs", "model", "effort", "report"]) workCoord[key] = text(draft[key]);
  workNewEl("work-coord-draft").hidden = !workCoordStoredDraft();
}

function workCoordPickDraftProject() {
  const draft = workCoordStoredDraft();
  if (!draft || typeof draft.project !== "string") return;
  const pick = workNewEl("work-coord-project-pick");
  if (workCoordProjects().some((p) => p.path === draft.project)) {
    pick.value = draft.project;
    return;
  }
  pick.value = workCoordOther;
  if (draft.project) workNewEl("work-coord-project").value = draft.project;
}

function workCoordRenderOptions() {
  const opts = workCoord.options;
  const pick = workNewEl("work-coord-project-pick");
  workNewFillSelect(
    pick,
    workCoordProjects().map((p) => ({ value: p.path, label: p.slug })),
    "Another folder…",
  );
  if (pick.options.length) pick.selectedIndex = 0;
  workCoordPickDraftProject();
  workCoordRenderRuns();
  const silent = workCoordStoredDraft()?.silent;
  const peers = workNewEl("work-coord-peers");
  peers.replaceChildren(
    ...opts.peers.map((peer) => {
      const label = document.createElement("label");
      label.className = "work-coord-choice";
      const box = document.createElement("input");
      box.type = "checkbox";
      box.value = peer.key;
      box.checked = !(Array.isArray(silent) && silent.includes(peer.key));
      const span = document.createElement("span");
      span.textContent = peer.name;
      label.append(box, span);
      return label;
    }),
  );
  workNewEl("work-coord-peers-set").hidden = opts.peers.length === 0;
  const report = workNewEl("work-coord-report");
  report.querySelector("option[value=telegram]").disabled = !opts.telegram;
  report.value = (workCoord.report || opts.report) === "telegram" && opts.telegram ? "telegram" : "off";
  workNewEl("work-coord-report-hint").textContent = opts.telegram
    ? "Reports go to the Telegram chat paired on this device, from the first turn."
    : "Telegram is not paired on this device, so reports are off.";
  workNewEl("work-coord-launches").textContent = `${opts.launches.today} of ${opts.launches.maxPerDay} coordinator launches in the last 24 hours on this device.`;
  const hold = workNewEl("work-coord-hold");
  hold.hidden = !opts.hold;
  workNewEl("work-coord-hold-text").textContent = opts.hold || "";
  workNewEl("work-coord-hold-advice").textContent = opts.hold ? workCoordAdvice({ outcome: "refused", text: opts.hold }) : "";
  workNewEl("work-coord-prepare").disabled = workCoordBlocked();
  workCoordRenderProject();
}

async function workCoordLoadOptions() {
  const seq = ++workCoord.seq;
  workCoord.options = null;
  try {
    const response = await fetch(new URL("work/new/coordinator/options", api), {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (seq !== workCoord.seq) return null;
    if (!response.ok) return (await readReply(response)).result;
    const doc = await response.json();
    if (!doc || !Array.isArray(doc.projects) || !Array.isArray(doc.routes) || !Array.isArray(doc.peers) || ["accounts", "unavailableAccounts"].some((key) => key in doc && !Array.isArray(doc[key]))) {
      return { outcome: "error", text: "Looptender gave no coordinator options." };
    }
    workCoord.options = doc;
    return null;
  } catch {
    return { outcome: "error", text: "Looptender did not answer." };
  }
}

function workCoordShowElsewhere(result) {
  const text = result && result.text ? `${formatResultText(result)} ` : "";
  workNewEl("work-coord-elsewhere-text").textContent = `${text}Studio cannot start a coordinator from this session. Start one in either of these ways:`;
  workCoordShowStep("elsewhere");
  workNewEl("work-coord-elsewhere-title").focus();
}

async function openWorkCoordDialog() {
  const dialog = workNewEl("work-coord-dialog");
  if (!dialog) return;
  workCoord.preview = null;
  workCoord.mode = "confirm";
  workCoord.session++;
  workCoord.request++;
  workCoord.pending = false;
  workCoord.lastPayload = null;
  workCoord.options = null;
  workNewEl("work-coord-project-pick").replaceChildren();
  workNewEl("work-coord-runs").replaceChildren();
  workNewEl("work-coord-peers").replaceChildren();
  workNewEl("work-coord-more").open = false;
  workCoordFillDraft();
  workCoordClear();
  workCoordShowStep("form");
  if (!dialog.open) dialog.showModal();
  workNewEl("work-coord-prepare").disabled = true;
  const problem = await workCoordLoadOptions();
  if (problem) {
    workCoordShowElsewhere(problem);
    return;
  }
  if (!workCoord.options) return;
  workCoordRenderOptions();
  if (!document.activeElement?.closest("#work-coord-form .work-new-field")) workNewEl("work-coord-title").focus();
}

function workCoordPayload() {
  const pick = workNewEl("work-coord-project-pick");
  const project = pick.value === workCoordOther ? workNewEl("work-coord-project").value : pick.value;
  const known = workCoordCurrentProject();
  const locked = Boolean(known && known.agreement === "confirmed");
  const account = workCoordCurrentAccount();
  const runs = account
    ? { account: account.id, model: workNewEl("work-coord-model").value, effort: workNewEl("work-coord-effort").value }
    : { route: workCoordCurrentRoute()?.id || "" };
  const payload = {
    project,
    ...runs,
    agreement: locked ? "" : workCoord.agreement,
    goal: locked ? "" : (workNewEl("work-coord-goal").value || "").trim(),
    lanes: workNewEl("work-coord-lanes").checked,
    talksTo: [...document.querySelectorAll("#work-coord-peers input:checked")].map((box) => box.value),
    report: workNewEl("work-coord-report").value || "off",
    slice: workNewEl("work-coord-slice-wrap").hidden ? "" : (workNewEl("work-coord-slice").value || "").trim(),
  };
  return payload;
}

function workCoordCheckLocally(payload) {
  if (!payload.project) return { outcome: "refused", field: "project", text: "Choose a project, or type the full path of its top folder." };
  if (workNewEl("work-coord-project-pick").value === workCoordOther && /^[\s\u0085]|[\s\u0085]$|[\r\n]/.test(payload.project)) {
    return { outcome: "refused", field: "project", text: "The full path must be on one line with no leading or trailing whitespace." };
  }
  if (!payload.route && !payload.account) return { outcome: "refused", field: "account", text: "Choose where this coordinator runs.", advice: "" };
  if (!workNewEl("work-coord-slice-wrap").hidden && !payload.slice) {
    return { outcome: "refused", field: "slice", text: "This project already has a coordinator. Say in one line which slice of the work the new coordinator takes." };
  }
  for (const [field, label] of [["goal", "The goal"], ["slice", "The slice"]]) {
    if (workCoordBytes(payload[field]) > workCoordLimits[field]) {
      return { outcome: "refused", field, text: `${label} must be at most ${workCoordLimits[field]} bytes.` };
    }
  }
  return null;
}

function workCoordRenderPreview(preview) {
  workCoord.preview = preview;
  workCoord.mode = "confirm";
  workNewEl("work-coord-review-title").textContent = preview.title || "Review coordinator launch";
  workNewEl("work-coord-review-lines").replaceChildren(
    ...(preview.lines || []).map((line) => {
      const li = document.createElement("li");
      li.textContent = line.map(formatPart).join("");
      return li;
    }),
  );
  const commands = workNewEl("work-coord-command-list");
  commands.replaceChildren(
    ...(preview.commands || []).map((name, i) => {
      const wrap = document.createElement("div");
      const dt = document.createElement("dt");
      dt.textContent = name;
      const dd = document.createElement("dd");
      dd.className = "mono";
      dd.textContent = (preview.commandPaths || [])[i] || "";
      wrap.append(dt, dd);
      return wrap;
    }),
  );
  const first = preview.firstMessage || "";
  workNewEl("work-coord-first-summary").textContent = `First message (${first.length.toLocaleString()} characters)`;
  workNewEl("work-coord-first-text").textContent = first;
  workNewEl("work-coord-first").open = false;
  workNewEl("work-coord-commands").open = false;
  workCoordSetProblem(workNewEl("work-coord-review-problem"), workNewEl("work-coord-review-result"), workNewEl("work-coord-review-advice"), null);
  const confirm = workNewEl("work-coord-confirm");
  confirm.textContent = preview.confirm || "Start on this device";
  confirm.hidden = false;
  confirm.disabled = false;
  workNewEl("work-coord-back").hidden = false;
  workNewEl("work-coord-back").disabled = false;
  workNewEl("work-coord-done").hidden = true;
  workCoordShowStep("review");
  workNewEl("work-coord-review-title").focus();
}

async function workCoordPrepare(payload) {
  const button = workNewEl("work-coord-prepare");
  const session = workCoord.session;
  const request = ++workCoord.request;
  workCoord.preview = null;
  workCoordClear();
  const local = workCoordCheckLocally(payload);
  if (local) {
    workCoordShowStep("form");
    workCoordShowResult(local);
    return;
  }
  button.disabled = true;
  try {
    const infoResponse = await fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!workCoordCurrent(session, request)) return;
    if (!infoResponse.ok) {
      const problem = (await readReply(infoResponse)).result;
      if (!workCoordCurrent(session, request)) return;
      workCoordShowStep("form");
      workCoordShowResult(problem);
      return;
    }
    const info = await infoResponse.json();
    if (!workCoordCurrent(session, request)) return;
    if (info.changes === "remote" || info.changes === "off" || !info.person || !info.form) {
      workCoordShowElsewhere({ outcome: "refused", text: info.nonPersonReason || "Starting a coordinator needs a person's own local Studio session on the computer running Looptender." });
      return;
    }
    workCoord.lastPayload = payload;
    const reply = await post("work/new/coordinator/prepare", payload, info.form);
    if (!workCoordCurrent(session, request)) return;
    if (reply.preview) {
      workCoordRenderPreview(reply.preview);
      return;
    }
    workCoordShowStep("form");
    workCoordShowResult(reply.result || reply);
  } catch {
    if (!workCoordCurrent(session, request)) return;
    workCoordShowStep("form");
    workCoordShowResult({ outcome: "error", text: "Looptender did not answer." });
  } finally {
    if (session === workCoord.session && request === workCoord.request) {
      button.disabled = workCoordBlocked();
    }
  }
}

function workCoordFinish(result) {
  workCoordSetProblem(workNewEl("work-coord-review-problem"), workNewEl("work-coord-review-result"), workNewEl("work-coord-review-advice"), result);
  const confirm = workNewEl("work-coord-confirm");
  const back = workNewEl("work-coord-back");
  const done = workNewEl("work-coord-done");
  if (result.outcome === "review_again") {
    workCoord.mode = "prepare";
    confirm.textContent = "Review again";
    confirm.hidden = false;
    confirm.disabled = false;
    back.hidden = false;
    back.disabled = false;
    done.hidden = true;
    return;
  }
  workCoord.mode = "closed";
  confirm.hidden = true;
  back.hidden = true;
  done.hidden = false;
  done.focus();
}

const workCoordOutcomes = new Set(["done", "refused", "review_again", "failed", "uncertain"]);
const workCoordResultFields = new Set(["project", "route", "account", "model", "effort", "agreement", "goal", "toolchains", "talksTo", "report", "slice"]);
const workCoordConfirmWait = 180000;

function workCoordValidReply(data) {
  if (!data || typeof data !== "object" || Array.isArray(data)) return null;
  if (data.schemaVersion !== 2 || Object.keys(data).some((k) => k !== "schemaVersion" && k !== "result")) return null;
  const r = data.result;
  if (!r || typeof r !== "object" || Array.isArray(r)) return null;
  if (Object.keys(r).some((k) => !["outcome", "text", "field", "retry", "loop"].includes(k))) return null;
  if (!workCoordOutcomes.has(r.outcome) || typeof r.text !== "string" || !r.text.trim()) return null;
  if ("field" in r && !workCoordResultFields.has(r.field)) return null;
  if ("retry" in r && typeof r.retry !== "boolean") return null;
  if ("loop" in r && typeof r.loop !== "string") return null;
  return r;
}

function workCoordUnknown(why) {
  return { outcome: "uncertain", text: `Looptender's answer to Start could not be read (${why}), so it is unknown whether the coordinator started.` };
}

async function workCoordSendConfirm(form) {
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), workCoordConfirmWait);
  try {
    let response;
    try {
      response = await fetch(new URL("work/new/coordinator/confirm", api), {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-Keepgoing-Form": form },
        body: JSON.stringify({ action: "launch_coordinator" }),
        signal: abort.signal,
      });
    } catch {
      return workCoordUnknown(abort.signal.aborted ? "no answer within 3 minutes" : "no answer");
    }
    let raw;
    try {
      raw = await response.text();
    } catch {
      return workCoordUnknown(`HTTP ${response.status}, the answer was cut off`);
    }
    if (response.status !== 200) return workCoordUnknown(`HTTP ${response.status}`);
    const result = workCoordValidReply(parseReplyBody(raw.trim()));
    if (!result) return workCoordUnknown(raw.trim() ? "HTTP 200, not a coordinator result" : "HTTP 200, empty");
    return result;
  } finally {
    clearTimeout(timer);
  }
}

async function workCoordConfirm() {
  if (workCoord.pending || workCoord.mode === "closed") return;
  if (workCoord.mode === "prepare" || !workCoord.preview) {
    if (workCoord.lastPayload) await workCoordPrepare(workCoord.lastPayload);
    return;
  }
  const form = workCoord.preview.form;
  const worktree = workCoord.preview.worktree || "";
  workCoord.check = worktree.endsWith("/worktree")
    ? `looptender status -c '${worktree.slice(0, -"/worktree".length)}/setup/looptender.yaml'`
    : "looptender status";
  const session = workCoord.session;
  const request = ++workCoord.request;
  workCoord.preview = null;
  workCoord.pending = true;
  workNewEl("work-coord-confirm").disabled = true;
  workNewEl("work-coord-back").disabled = true;
  for (const button of document.querySelectorAll("[data-work-coord-close]")) button.disabled = true;
  let result;
  try {
    result = await workCoordSendConfirm(form);
  } catch {
    result = { outcome: "uncertain", text: "Looptender did not answer, so whether the coordinator started is unknown." };
  } finally {
    workCoord.pending = false;
    for (const button of document.querySelectorAll("[data-work-coord-close]")) button.disabled = false;
  }
  if (finished.has(result.outcome) || result.outcome === "uncertain") workCoordForgetDraft();
  if (!workCoordCurrent(session, request)) {
    if (!finished.has(result.outcome)) showMessage(`${formatResultText(result)} ${workCoordAdvice(result)}`);
    return;
  }
  if (finished.has(result.outcome)) {
    workNewEl("work-coord-form").reset();
    workNewEl("work-coord-dialog").close();
    showMessage(result.text);
    await refreshBoard();
    return;
  }
  workCoordFinish(result);
}

function workCoordInit() {
  const dialog = workNewEl("work-coord-dialog");
  if (!dialog || !workNewEl("work-coord-form")) return;
  for (const button of document.querySelectorAll("[data-work-coord-close]")) {
    button.addEventListener("click", () => {
      if (!workCoord.pending) dialog.close();
    });
  }
  dialog.addEventListener("cancel", (event) => {
    if (workCoord.pending) event.preventDefault();
  });
  dialog.addEventListener("close", () => {
    workCoord.session++;
    workCoord.request++;
  });
  workNewEl("work-coord-project-pick").addEventListener("change", (event) => {
    workCoord.sliceAsked = false;
    workCoordClear();
    workCoordRenderProject();
    if (event.target.value === workCoordOther) workNewEl("work-coord-project").focus();
  });
  workNewEl("work-coord-runs").addEventListener("change", (event) => {
    workCoord.runs = event.target.value;
    for (const field of ["route", "account", "model", "effort"]) {
      workNewEl(`work-coord-${field}-error`).textContent = "";
      for (const input of workCoordFieldInputs(field)) input.removeAttribute("aria-invalid");
    }
    workCoordRenderRunner();
  });
  for (const field of ["model", "effort", "report"]) {
    workNewEl(`work-coord-${field}`).addEventListener("change", (event) => {
      workCoord[field] = event.target.value;
    });
  }
  for (const radio of workCoordFieldInputs("agreement")) {
    radio.addEventListener("change", () => {
      if (radio.checked) workCoord.agreement = radio.value;
    });
  }
  for (const kind of ["input", "change"]) {
    workNewEl("work-coord-form").addEventListener(kind, () => {
      workCoordKeepDraft();
      workCoordRenderChosen();
    });
  }
  workNewEl("work-coord-draft-clear").addEventListener("click", () => {
    workCoordForgetDraft();
    openWorkCoordDialog();
  });
  window.addEventListener("pageshow", (event) => {
    if (!event.persisted || location.pathname + location.search !== shownPage.at) return;
    if (dialog.open && !workCoord.pending && !workNewEl("work-coord-form").hidden) openWorkCoordDialog();
  });
  workNewEl("work-coord-project").addEventListener("keydown", (event) => {
    if (event.key !== "Enter" || event.isComposing) return;
    event.preventDefault();
    workNewEl("work-coord-prepare").click();
  });
  workNewEl("work-coord-back").addEventListener("click", () => {
    if (workCoord.pending || workCoord.mode === "closed") return;
    workCoord.preview = null;
    workCoordShowStep("form");
    workNewEl("work-coord-prepare").focus();
  });
  for (const field of workCoordFields) {
    for (const input of workCoordFieldInputs(field)) {
      input?.addEventListener("input", () => {
        const note = workNewEl(`work-coord-${field}-error`);
        if (note) note.textContent = "";
        input.removeAttribute("aria-invalid");
      });
    }
  }
  workNewEl("work-coord-form").addEventListener("submit", async (event) => {
    event.preventDefault();
    if (workCoord.pending || workCoord.mode === "closed") return;
    await workCoordPrepare(workCoordPayload());
  });
  workNewEl("work-coord-confirm").addEventListener("click", workCoordConfirm);
}

document.addEventListener("DOMContentLoaded", workCoordInit);

const workChat = {
  loop: "",
  lane: "",
  gen: 0,
  source: null,
  reconnectTimer: null,
  reconnectDelay: 1000,
  liveState: "off",
  liveText: "connecting",
  eventsBySeq: new Map(),
  lastSeq: 0,
  pending: [],
  loaded: false,
  errorText: "",
  unread: false,
  expandedKeys: new Set(),
  selectedOptions: new Map(),
  draftText: "",
  draftRevision: 0,
};

const workActionTitles = {
  approve: "Approve request",
  deny: "Deny request",
  reply: "Send reply",
  queue: "Queue next message",
  interrupt: "Interrupt turn",
};

const workActionConfirmLabels = {
  approve: "Approve",
  deny: "Deny",
  reply: "Send reply",
  queue: "Queue message",
  interrupt: "Interrupt",
};

const workProviderLabels = {
  acp: "ACP",
  "claude-code": "Claude Code",
  codex: "Codex",
  antigravity: "Antigravity",
  cursor: "Grok Build",
  "grok-build": "Grok Build",
};

function b64uEncode(buf) {
  const bytes = new Uint8Array(buf);
  let binary = "";
  for (let i = 0; i < bytes.length; i += 1) {
    binary += String.fromCharCode(bytes[i]);
  }
  return btoa(binary).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
}

function b64uDecode(str) {
  const s = String(str || "");
  const padded = s.replaceAll("-", "+").replaceAll("_", "/") + "===".slice((s.length + 3) % 4);
  const binary = atob(padded);
  const out = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    out[i] = binary.charCodeAt(i);
  }
  return out;
}

function webauthnRequestOptions(opts) {
  const src = opts && opts.publicKey ? opts.publicKey : {};
  const pk = { ...src, challenge: b64uDecode(src.challenge) };
  if (Array.isArray(src.allowCredentials)) {
    pk.allowCredentials = src.allowCredentials.map((c) => ({
      ...c,
      id: b64uDecode(c.id),
    }));
  }
  return { publicKey: pk };
}

function webauthnCredentialJSON(cred) {
  const r = cred.response || {};
  const out = {
    id: cred.id,
    rawId: b64uEncode(cred.rawId),
    type: cred.type,
    response: {
      clientDataJSON: b64uEncode(r.clientDataJSON),
    },
  };
  if (r.authenticatorData) out.response.authenticatorData = b64uEncode(r.authenticatorData);
  if (r.signature) out.response.signature = b64uEncode(r.signature);
  if (r.userHandle) out.response.userHandle = b64uEncode(r.userHandle);
  return out;
}

async function webauthnAssert(options) {
  if (!navigator.credentials || typeof navigator.credentials.get !== "function") {
    throw new Error("This browser does not support passkeys.");
  }
  const cred = await navigator.credentials.get(webauthnRequestOptions(options));
  if (!cred) {
    throw new Error("Passkey verification was cancelled.");
  }
  return webauthnCredentialJSON(cred);
}

function workChatSetLive(state, text) {
  workChat.liveState = state;
  workChat.liveText = text;
  const el = document.querySelector("[data-work-transcript] [data-wt-live]");
  if (!el) return;
  el.dataset.state = state;
  el.textContent = text;
}

function workChatDisconnect() {
  workChat.gen += 1;
  if (workChat.source) {
    workChat.source.close();
    workChat.source = null;
  }
  if (workChat.reconnectTimer) {
    clearTimeout(workChat.reconnectTimer);
    workChat.reconnectTimer = null;
  }
  workChat.loop = "";
  workChat.lane = "";
  workChat.loaded = false;
  workChat.errorText = "";
  workChat.unread = false;
  workChat.eventsBySeq.clear();
  workChat.lastSeq = 0;
  workChat.pending = [];
  workChat.expandedKeys.clear();
  workChat.selectedOptions.clear();
  workChat.draftText = "";
}

function workChatIngest(doc) {
  if (!doc || typeof doc !== "object") return false;
  let changed = false;
  if (Array.isArray(doc.events)) {
    for (const ev of doc.events) {
      if (!ev || typeof ev.seq !== "number") continue;
      if (!workChat.eventsBySeq.has(ev.seq)) {
        workChat.eventsBySeq.set(ev.seq, ev);
        changed = true;
      }
      if (ev.seq > workChat.lastSeq) {
        workChat.lastSeq = ev.seq;
      }
    }
  }
  if (typeof doc.lastSeq === "number" && doc.lastSeq > workChat.lastSeq) {
    workChat.lastSeq = doc.lastSeq;
  }
  if (Array.isArray(doc.pending)) {
    workChat.pending = doc.pending;
    changed = true;
  }
  workChat.loaded = true;
  workChat.errorText = "";
  workChat.unread = false;
  return changed;
}

function workChatEventsURL(loop, lane, suffix) {
  return new URL(
    `work/${encodeURIComponent(loop)}/lanes/${encodeURIComponent(lane)}/${suffix}`,
    api,
  );
}

async function workChatFetchOnce(loop, lane, gen = workChat.gen) {
  try {
    const suffix = workChat.lastSeq > 0 ? `events?after=${workChat.lastSeq}` : "events";
    const response = await fetch(workChatEventsURL(loop, lane, suffix), {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (gen !== workChat.gen) return false;
    if (!response.ok) {
      const reply = await readReply(response);
      if (gen !== workChat.gen) return false;
      workChat.loaded = true;
      workChat.errorText = formatResultText(reply.result);
      workChat.unread = response.status === 503;
      workChatRender();
      return false;
    }
    const doc = await response.json();
    if (gen !== workChat.gen) return false;
    workChatIngest(doc);
    workChatRender();
    return true;
  } catch {
    if (gen !== workChat.gen) return false;
    workChat.loaded = true;
    workChat.errorText = "Could not reach Looptender for transcript events.";
    workChatRender();
    return false;
  }
}

function workChatConnectStream(loop, lane, gen) {
  if (gen !== workChat.gen) return;
  if (workChat.source) {
    workChat.source.close();
    workChat.source = null;
  }
  if (workChat.reconnectTimer) {
    clearTimeout(workChat.reconnectTimer);
    workChat.reconnectTimer = null;
  }
  const suffix = workChat.lastSeq > 0 ? `events/stream?after=${workChat.lastSeq}` : "events/stream";
  const source = new EventSource(workChatEventsURL(loop, lane, suffix), {
    withCredentials: true,
  });
  workChat.source = source;
  source.addEventListener("open", () => {
    if (gen !== workChat.gen) return;
    workChat.reconnectDelay = 1000;
    workChatSetLive("live", "live");
  });
  source.addEventListener("worklog", (event) => {
    if (gen !== workChat.gen) return;
    workChatSetLive("live", "live");
    const doc = parseReplyBody(event.data);
    if (doc && workChatIngest(doc)) {
      workChatRender();
    }
  });
  source.addEventListener("error", () => {
    if (gen !== workChat.gen || workChat.source !== source) return;
    workChatSetLive("off", "reconnecting");
    if (source.readyState === EventSource.CLOSED) {
      workChat.reconnectTimer = setTimeout(() => {
        if (gen === workChat.gen) {
          workChatConnectStream(loop, lane, gen);
        }
      }, workChat.reconnectDelay);
      workChat.reconnectDelay = Math.min(workChat.reconnectDelay * 2, 30000);
    }
  });
}

async function workChatStart(loop, lane) {
  workChatDisconnect();
  workChat.loop = loop;
  workChat.lane = lane;
  const gen = workChat.gen;
  workChatSetLive("off", "connecting");
  workChatRender();
  await workChatFetchOnce(loop, lane, gen);
  if (gen !== workChat.gen) return;
  workChatConnectStream(loop, lane, gen);
}

function workChatSync() {
  const section = document.querySelector("[data-work-transcript]");
  if (!section) {
    if (workChat.loop || workChat.lane) {
      workChatDisconnect();
    }
    return;
  }
  const loop = section.dataset.loop || "";
  const lane = section.dataset.lane || "";
  if (!loop || !lane) return;
  if (workChat.loop === loop && workChat.lane === lane) {
    const input = section.querySelector("[data-wt-input]");
    if (input && !input.value && workChat.draftText) {
      input.value = workChat.draftText;
    }
    workChatSetLive(workChat.liveState, workChat.liveText);
    workChatRender();
    return;
  }
  workChatStart(loop, lane);
}

function workChatBuildEntries(events) {
  const sorted = [...events].sort((a, b) => a.seq - b.seq);
  const entries = [];
  const toolByCallId = new Map();
  let pendingDelta = null;

  const flushDelta = () => {
    if (pendingDelta) {
      entries.push(pendingDelta);
      pendingDelta = null;
    }
  };

  for (const ev of sorted) {
    if (ev.kind === "message.assistant.delta") {
      if (pendingDelta && pendingDelta.provider === ev.provider && pendingDelta.turnId === ev.turnId) {
        pendingDelta.text += ev.text || "";
        pendingDelta.at = ev.at || pendingDelta.at;
      } else {
        flushDelta();
        pendingDelta = {
          kind: "message.assistant",
          seq: ev.seq,
          at: ev.at,
          provider: ev.provider,
          turnId: ev.turnId || "",
          text: ev.text || "",
        };
      }
      continue;
    }
    flushDelta();
    if (ev.kind === "tool.call") {
      const entry = { kind: "tool", seq: ev.seq, call: ev, result: null };
      entries.push(entry);
      if (ev.toolCallId) {
        toolByCallId.set(ev.toolCallId, entry);
      }
      continue;
    }
    if (ev.kind === "tool.result") {
      if (ev.toolCallId && toolByCallId.has(ev.toolCallId)) {
        toolByCallId.get(ev.toolCallId).result = ev;
      } else {
        entries.push({ kind: "tool", seq: ev.seq, call: null, result: ev });
      }
      continue;
    }
    if (ev.kind === "turn.started") {
      continue;
    }
    entries.push(ev);
  }
  flushDelta();
  return entries;
}

function workChatRenderPending(container) {
  if (!container) return;
  if (!workChat.pending.length) {
    container.hidden = true;
    container.replaceChildren();
    return;
  }
  container.hidden = false;
  const nodes = workChat.pending.map((item) => {
    const elevated = item.risk === "elevated";
    const card = document.createElement("div");
    card.className = elevated ? "wt-pending-card elevated" : "wt-pending-card";
    card.dataset.wtPendingCard = item.requestId;

    const head = document.createElement("div");
    head.className = "wt-pending-head";

    const title = document.createElement("span");
    title.className = "wt-pending-kind";
    title.textContent = item.kind === "question.requested" ? "Question" : "Permission required";
    head.append(title);

    const badge = document.createElement("span");
    badge.className = elevated ? "chip warn" : "chip";
    badge.textContent = elevated ? "Elevated risk" : "Standard";
    head.append(badge);

    if (item.toolName) {
      const tool = document.createElement("span");
      tool.className = "wt-pending-tool mono";
      tool.textContent = item.toolName;
      head.append(tool);
    }
    card.append(head);

    const summary = document.createElement("p");
    summary.className = "wt-pending-summary";
    summary.textContent = item.summary || "Confirmation requested.";
    card.append(summary);

    if (Array.isArray(item.options) && item.options.length > 0) {
      const fieldset = document.createElement("fieldset");
      fieldset.className = "wt-options";
      const legend = document.createElement("legend");
      legend.className = "visually-hidden";
      legend.textContent = "Options";
      fieldset.append(legend);
      const saved = workChat.selectedOptions.get(item.requestId) || item.options[0].id;
      for (const opt of item.options) {
        const label = document.createElement("label");
        label.className = "wt-option";
        const radio = document.createElement("input");
        radio.type = "radio";
        radio.name = `wt-opt-${item.requestId}`;
        radio.value = opt.id;
        radio.checked = opt.id === saved;
        radio.dataset.wtOption = "true";
        radio.dataset.requestId = item.requestId;
        const text = document.createElement("span");
        text.textContent = opt.name || opt.id;
        label.append(radio, text);
        fieldset.append(label);
      }
      card.append(fieldset);
    }

    const actions = document.createElement("div");
    actions.className = "wt-pending-actions";

    const approve = document.createElement("button");
    approve.type = "button";
    approve.className = "btn primary small";
    approve.dataset.wtDecision = "approve";
    approve.dataset.requestId = item.requestId;
    approve.textContent = "Approve…";

    const deny = document.createElement("button");
    deny.type = "button";
    deny.className = "btn small";
    deny.dataset.wtDecision = "deny";
    deny.dataset.requestId = item.requestId;
    deny.textContent = "Deny…";

    actions.append(approve, deny);
    card.append(actions);
    return card;
  });
  container.replaceChildren(...nodes);
}

function workChatEntryNode(entry) {
  const li = document.createElement("li");
  li.dataset.seq = String(entry.seq);

  if (entry.kind === "message.user") {
    li.className = "wt-item wt-user";
    const meta = document.createElement("div");
    meta.className = "wt-meta";
    const who = document.createElement("span");
    who.className = "wt-who";
    who.textContent = entry.by === "remote" ? "You · remote" : "You";
    meta.append(who);
    if (entry.at) {
      const time = document.createElement("span");
      time.className = "wt-time";
      time.textContent = clockText(entry.at);
      meta.append(time);
    }
    const body = document.createElement("p");
    body.className = "wt-text";
    body.textContent = entry.text || "";
    li.append(meta, body);
    return li;
  }

  if (entry.kind === "message.assistant") {
    li.className = "wt-item wt-assistant";
    const meta = document.createElement("div");
    meta.className = "wt-meta";
    const who = document.createElement("span");
    who.className = "wt-who";
    who.textContent = workProviderLabels[entry.provider] || entry.provider || "Assistant";
    meta.append(who);
    if (entry.at) {
      const time = document.createElement("span");
      time.className = "wt-time";
      time.textContent = clockText(entry.at);
      meta.append(time);
    }
    const body = document.createElement("p");
    body.className = "wt-text";
    body.textContent = entry.text || "";
    li.append(meta, body);
    return li;
  }

  if (entry.kind === "tool") {
    li.className = "wt-item wt-tool-item";
    const detailKey = `tool-${entry.seq}`;
    const details = document.createElement("details");
    details.className = "wt-tool";
    details.dataset.wtDetail = detailKey;
    if (workChat.expandedKeys.has(detailKey)) {
      details.open = true;
    }
    const summary = document.createElement("summary");
    summary.className = "wt-tool-summary";
    const call = entry.call;
    const res = entry.result;
    const label = document.createElement("span");
    label.className = "wt-tool-line";
    const name = (call && (call.toolName || call.toolKind)) || (res && res.toolName) || "tool";
    const oneLine = (call && call.summary) || (res && res.summary) || name;
    label.textContent = oneLine;
    summary.append(label);

    const status = document.createElement("span");
    if (res && res.isError) {
      status.className = "chip warn";
      status.textContent = res.status || "error";
    } else if (res) {
      status.className = "chip";
      status.textContent = res.status || "done";
    } else {
      status.className = "chip info";
      status.textContent = (call && call.status) || "running";
    }
    summary.append(status);
    details.append(summary);

    const body = document.createElement("div");
    body.className = "wt-tool-body";
    if (call && call.payload) {
      const pre = document.createElement("pre");
      pre.className = "wt-pre";
      pre.textContent = call.payload;
      body.append(pre);
    }
    if (res && res.summary) {
      const resLine = document.createElement("p");
      resLine.className = "wt-tool-res";
      resLine.textContent = res.summary;
      body.append(resLine);
    }
    if (res && res.payload) {
      const pre = document.createElement("pre");
      pre.className = "wt-pre";
      pre.textContent = res.payload;
      body.append(pre);
    }
    if (!body.childNodes.length) {
      const empty = document.createElement("p");
      empty.className = "wt-tool-res muted";
      empty.textContent = name;
      body.append(empty);
    }
    details.append(body);
    li.append(details);
    return li;
  }

  if (entry.kind === "raw.fallback") {
    li.className = "wt-item wt-raw-item";
    const detailKey = `raw-${entry.seq}`;
    const details = document.createElement("details");
    details.className = "wt-raw";
    details.dataset.wtDetail = detailKey;
    if (workChat.expandedKeys.has(detailKey)) {
      details.open = true;
    }
    const summary = document.createElement("summary");
    summary.className = "wt-raw-summary";
    const label = document.createElement("span");
    label.textContent = entry.reason ? `Raw fallback · ${entry.reason}` : "Raw fallback";
    const chip = document.createElement("span");
    chip.className = "chip";
    chip.textContent = "raw";
    summary.append(label, chip);
    details.append(summary);

    const pre = document.createElement("pre");
    pre.className = "wt-pre";
    pre.textContent = entry.raw || "";
    details.append(pre);
    li.append(details);
    return li;
  }

  if (entry.kind === "permission.resolved" || entry.kind === "question.resolved") {
    li.className = "wt-item wt-status";
    const decision = entry.decision === "approve" ? "Approved" : "Denied";
    const parts = [decision];
    if (entry.optionId) parts.push(entry.optionId);
    if (entry.by) parts.push(entry.by);
    if (entry.at) parts.push(clockText(entry.at));
    li.textContent = parts.join(" · ");
    return li;
  }

  if (entry.kind === "permission.requested" || entry.kind === "question.requested") {
    li.className = "wt-item wt-status";
    const prefix = entry.kind === "question.requested" ? "Asked" : "Requested permission";
    li.textContent = `${prefix}: ${entry.summary || entry.toolName || ""}`;
    return li;
  }

  if (entry.kind === "turn.ended") {
    li.className = "wt-item wt-status";
    const parts = ["Turn ended"];
    if (entry.stopReason) parts.push(entry.stopReason);
    if (entry.at) parts.push(clockText(entry.at));
    li.textContent = parts.join(" · ");
    return li;
  }

  li.className = "wt-item wt-status";
  li.textContent = entry.summary || entry.text || entry.kind;
  return li;
}

function workChatRender() {
  const section = document.querySelector("[data-work-transcript]");
  if (!section) return;
  const pending = section.querySelector("[data-wt-pending]");
  workChatRenderPending(pending);
  if (pending && workChat.unread) pending.hidden = true;
  for (const part of section.querySelectorAll("[data-wt-form], [data-wt-live]")) part.hidden = workChat.unread;
  const unread = section.querySelector("[data-wt-unread]");
  if (unread) unread.hidden = !workChat.unread;
  const log = section.querySelector("[data-wt-log]");
  const empty = section.querySelector("[data-wt-empty]");
  if (!log || !empty) return;
  const entries = workChatBuildEntries(workChat.eventsBySeq.values());
  if (!workChat.loaded) {
    log.replaceChildren();
    empty.hidden = false;
    empty.textContent = "Loading transcript…";
    return;
  }
  if (workChat.errorText && entries.length === 0) {
    log.replaceChildren();
    empty.hidden = false;
    empty.textContent = workChat.errorText;
    return;
  }
  if (entries.length === 0) {
    log.replaceChildren();
    empty.hidden = false;
    empty.textContent = "No transcript events recorded yet.";
    return;
  }
  empty.hidden = !workChat.unread;
  empty.textContent = workChat.errorText;
  log.replaceChildren(...entries.map(workChatEntryNode));
}

async function postWorkAction(path, payload, form, remote) {
  const headers = { "Content-Type": "application/json" };
  if (form) {
    headers[remote ? "X-Looptender-Form" : "X-Keepgoing-Form"] = form;
  }
  const response = await fetch(new URL(path, api), {
    method: "POST",
    credentials: "same-origin",
    headers,
    body: JSON.stringify(payload),
  });
  return readReply(response);
}

function openWorkActionReview(loop, lane, payload) {
  review.scope = "work_action";
  review.key = loop;
  review.action = payload.action;
  review.loop = lane;
  review.title = `${workActionTitles[payload.action] || payload.action} · ${lane}`;
  review.payload = payload;
  review.workLoop = loop;
  review.workLane = lane;
  review.workGeneration = workChat.gen;
  review.workDraftRevision = workChat.draftRevision;
  review.workReply = null;
  review.workFormHeader = "";
  review.workRemote = false;
  review.preview = null;
  review.onConfirmed = null;
  review.dialog.showModal();
  workActionPrepare();
}

async function workActionPrepare() {
  const current = beginReviewAttempt();
  const parts = reviewParts();
  clearReauthBox();
  clearHoldReview(false);
  review.preview = null;
  review.workReply = null;
  review.mode = "confirm";
  parts.title.textContent = review.title || "Review lane action";
  showReviewSubtitle(parts, "");
  parts.result.textContent = "";
  delete parts.result.dataset.outcome;
  showPreviewDetails("", [[{ t: "Reviewing…" }]], []);
  if (parts.presence) {
    parts.presence.hidden = true;
    parts.presence.textContent = "";
  }
  reviewBody().scrollTop = 0;
  parts.confirm.hidden = false;
  parts.confirm.disabled = true;
  parts.confirm.textContent = "Confirm";
  try {
    const infoResponse = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!current()) return;
    if (!infoResponse.ok) {
      showLines([]);
      const reply = await readReply(infoResponse);
      if (current()) showResult(reply.result);
      return;
    }
    const info = await infoResponse.json();
    if (!current()) return;
    if (info.changes === "off") {
      showLines([]);
      showResult({ outcome: "refused", text: changeUnavailableMessage(info) });
      return;
    }
    const isRemote = info.changes === "remote";
    if (!isRemote && !info.form) {
      showLines([]);
      showResult({ outcome: "refused", text: changeUnavailableMessage(info) });
      return;
    }
    review.workRemote = isRemote;
    review.workFormHeader = info.form || "";
    const path = `work/${encodeURIComponent(review.workLoop)}/lanes/${encodeURIComponent(review.workLane)}/prepare`;
    const reply = await postWorkAction(path, review.payload, review.workFormHeader, isRemote);
    if (!current()) return;
    if (reply.preview) {
      review.preview = reply.preview;
      review.workReply = reply;
      parts.title.textContent = `${workActionTitles[reply.preview.action] || reply.preview.action} · ${reply.preview.lane}`;
      const list = parts.lines;
      const items = [];
      if (reply.preview.elevated) {
        const warnLi = document.createElement("li");
        warnLi.className = "review-elevated";
        warnLi.textContent = "Elevated risk · verify this action carefully before confirming.";
        items.push(warnLi);
      }
      const sumLi = document.createElement("li");
      sumLi.textContent = reply.preview.summary || reply.preview.action;
      items.push(sumLi);
      if (reply.preview.optionId) {
        const optLi = document.createElement("li");
        optLi.textContent = `Option: ${reply.preview.optionId}`;
        items.push(optLi);
      }
      if (reply.preview.digest) {
        const digLi = document.createElement("li");
        digLi.className = "mono small";
        digLi.textContent = `Digest: ${reply.preview.digest.slice(0, 12)}…`;
        items.push(digLi);
      }
      if (reply.passkey) {
        const pkLi = document.createElement("li");
        pkLi.textContent = "Remote step-up: fresh passkey verification is required.";
        items.push(pkLi);
      }
      list.replaceChildren(...items);
      parts.confirm.textContent = reply.passkey
        ? "Confirm with passkey"
        : workActionConfirmLabels[reply.preview.action] || "Confirm";
      parts.confirm.disabled = false;
      parts.confirm.focus();
      return;
    }
    showLines([]);
    showResult(reply.result || reply);
  } catch {
    if (!current()) return;
    showLines([]);
    showResult({ outcome: "error", text: "Looptender did not answer." });
  }
}

async function workActionConfirm() {
  const parts = reviewParts();
  if (review.mode === "prepare" || !review.preview || !review.workReply) {
    await workActionPrepare();
    return;
  }
  const current = beginReviewAttempt();
  const preview = review.preview;
  const prepReply = review.workReply;
  const { attempt, workLoop, workLane, workGeneration, workDraftRevision, payload } = review;
  const body = {
    action: preview.action,
    form: prepReply.form || preview.form,
  };
  parts.confirm.disabled = true;
  if (prepReply.passkey) {
    parts.result.textContent = "Waiting for your passkey…";
    revealInReview(parts.result);
    delete parts.result.dataset.outcome;
    try {
      const credential = await webauthnAssert(prepReply.options);
      if (!current()) return;
      body.challenge = prepReply.challenge;
      body.credential = credential;
    } catch (err) {
      if (!current()) return;
      showResult({
        outcome: "refused",
        text: (err && err.message ? `${err.message} ` : "") + "Nothing was changed.",
        retry: true,
      });
      return;
    }
  }
  try {
    const path = `work/${encodeURIComponent(workLoop)}/lanes/${encodeURIComponent(workLane)}/confirm`;
    const reply = await postWorkAction(path, body, review.workFormHeader, review.workRemote);
    const active = current();
    if (active) {
      review.preview = null;
      review.workReply = null;
    }
    const result =
      reply.result ||
      (reply.outcome
        ? reply
        : { outcome: "error", text: "Looptender gave no result." });
    if (finished.has(result.outcome)) {
      if (active) review.dialog.close();
      if (review.attempt === attempt) showMessage(result.text);
      if (workGeneration !== workChat.gen) return;
      if ((preview.action === "reply" || preview.action === "queue") &&
        workDraftRevision === workChat.draftRevision) {
        const input = document.querySelector("[data-work-transcript] [data-wt-input]");
        if (input && input.value.trim() === payload.text) input.value = "";
        if (workChat.draftText.trim() === payload.text) workChat.draftText = "";
      }
      await workChatFetchOnce(workLoop, workLane, workGeneration);
      return;
    }
    if (active) showResult(result);
  } catch {
    if (!current()) return;
    showResult({
      outcome: "uncertain",
      text: "Looptender did not answer; check the transcript before trying again.",
    });
  }
}


async function copyText(text) {
  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {}
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.append(ta);
    ta.select();
    const copied = document.execCommand("copy");
    ta.remove();
    return copied;
  } catch {
    return false;
  }
}

function flashCopied(button, label) {
  if (!button) return;
  button.textContent = "Copied";
  setTimeout(() => {
    if (button.isConnected) button.textContent = label;
  }, 2000);
}

async function copySignInLink(url, button) {
  if (await copyText(url)) {
    flashCopied(button, "Copy link");
    showMessage("Sign-in link copied.");
  } else {
    showMessage("Could not copy sign-in link.");
  }
}

async function copyPlainText(button) {
  const text = button.dataset.copyText || "";
  if (!text) return;
  if (await copyText(text)) {
    button.firstChild.textContent = "Copied";
    setTimeout(() => {
      if (button.isConnected) button.firstChild.textContent = "Copy";
    }, 2000);
    showMessage(button.dataset.copyDone || "Copied.");
  } else {
    showMessage("Could not copy.");
  }
}

async function copySessionCommand(button) {
  const command = button.dataset.copyCommand || "";
  if (!command) return;
  if (await copyText(command)) {
    button.firstChild.textContent = "Copied";
    setTimeout(() => {
      if (button.isConnected) button.firstChild.textContent = "Copy";
    }, 2000);
    showMessage("Command copied. Run it in a terminal.");
  } else {
    showMessage("Could not copy the command.");
  }
}

async function copySessionIdentifier(button) {
  const id = button.dataset.copySessionId || "";
  if (!id) return;
  if (await copyText(id)) {
    button.firstChild.textContent = "Copied";
    setTimeout(() => {
      if (button.isConnected) button.firstChild.textContent = "Copy ID";
    }, 2000);
    showMessage("Session ID copied.");
  } else {
    showMessage("Could not copy the session ID.");
  }
}

async function copyLoopName(button) {
  const name = button.dataset.copyLoopName || "";
  if (!name) return;
  if (await copyText(name)) {
    button.firstChild.textContent = "Copied";
    setTimeout(() => {
      if (button.isConnected) button.firstChild.textContent = "Copy";
    }, 2000);
    showMessage("Loop name copied.");
  } else {
    showMessage("Could not copy the loop name.");
  }
}

async function refreshAccountQuota(button) {
  if (document.body.dataset.mode === "remote" || button.disabled) return;
  const account = button.dataset.accountId || "";
  const label = button.dataset.accountLabel || account;
  if (!account) return;
  button.disabled = true;
  button.dataset.refreshing = "true";
  button.setAttribute("aria-busy", "true");
  try {
    const infoResponse = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!infoResponse.ok) {
      const errReply = await readReply(infoResponse);
      showMessage(formatResultText(errReply.result || errReply));
      return;
    }
    const info = await infoResponse.json();
    if (!info.form || info.changes === "off" || info.changes === "remote" || !info.person) {
      showMessage("Only a person's local Studio session can refresh account quota.");
      return;
    }
    const reply = await post("accounts/refresh", { account }, info.form);
    const result = reply.result || (reply.outcome ? reply : null);
    if (result && finished.has(result.outcome)) {
      showMessage(result.text || `Refreshed usage reading for ${label}.`);
      await refreshBoard();
      return;
    }
    showMessage(formatResultText(result || { outcome: "error", text: `Could not refresh ${label}.` }));
  } catch {
    showMessage("Looptender did not answer.");
  } finally {
    if (button.isConnected) {
      button.disabled = false;
      delete button.dataset.refreshing;
      button.removeAttribute("aria-busy");
    }
  }
}

function showLoginResult(key, text) {
  const line = document.querySelector(`[data-login-line="${CSS.escape(key)}"]`);
  const slot = line && line.querySelector("[data-login-result]");
  if (slot) {
    slot.textContent = text;
    return true;
  }
  return false;
}

async function checkAccountSignIn(button) {
  if (button.disabled) return;
  const line = button.closest("[data-login-line]");
  const key = line ? line.dataset.loginLine : "";
  const ids = (button.dataset.accountCheck || "").split(",").filter(Boolean);
  if (!ids.length) return;
  const say = (text) => {
    if (!showLoginResult(key, text)) showMessage(text);
  };
  if (document.body.dataset.mode === "remote") {
    say("Only a person's local Studio session can check a sign-in.");
    return;
  }
  const label = button.textContent;
  button.disabled = true;
  button.setAttribute("aria-busy", "true");
  button.textContent = "Checking…";
  const notDone = [];
  showLoginResult(key, "");
  try {
    const infoResponse = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!infoResponse.ok) {
      const errReply = await readReply(infoResponse);
      say(formatResultText(errReply.result || errReply));
      return;
    }
    const info = await infoResponse.json();
    if (!info.form || info.changes === "off" || info.changes === "remote" || !info.person) {
      say("Only a person's local Studio session can check a sign-in.");
      return;
    }
    for (const [i, account] of ids.entries()) {
      if (ids.length > 1) say(`Checking ${i + 1} of ${ids.length}…`);
      let result;
      try {
        const reply = await post("accounts/check", { account }, info.form);
        result = reply.result || (reply.outcome ? reply : null);
      } catch {
        result = null;
      }
      if (!result || !finished.has(result.outcome)) {
        notDone.push({
          account,
          text: formatResultText(result || { outcome: "error", text: "Looptender did not answer." }),
        });
      }
    }
    await refreshBoard();
    const served = (account) =>
      [`check-${account}`, `entry-${account}`].some((k) => {
        const slot = document.querySelector(`[data-login-line="${CSS.escape(k)}"] [data-login-result]`);
        return Boolean(slot && slot.textContent.trim());
      });
    const unserved = notDone.filter((n) => !served(n.account));
    const labelOf = (account) => {
      const row = document.querySelector(`tr[data-account-id="${CSS.escape(account)}"]`);
      return (row && row.dataset.account) || account;
    };
    if (unserved.length) {
      const named = unserved.map((n) => {
        const label = labelOf(n.account);
        return n.text.startsWith(`${label}:`) ? n.text : `${label}: ${n.text}`;
      });
      if (ids.length === 1) {
        say(unserved[0].text);
      } else {
        showMessage(`Checked ${ids.length - unserved.length} of ${ids.length} entries. ${named.join(" ")}`);
      }
    } else if (!notDone.length && ids.length > 1) {
      say(`Checked ${ids.length} entries.`);
    }
  } catch {
    say("Looptender did not answer.");
  } finally {
    if (button.isConnected) {
      button.disabled = false;
      button.removeAttribute("aria-busy");
      button.textContent = label;
    }
  }
}

const reauthTerminalStates = new Set([
  "completed",
  "connected",
  "succeeded",
  "done",
  "cancelled",
  "canceled",
  "failed",
  "expired",
  "refused",
]);

const reauthReasonText = {
  cancelled: "The sign-in was cancelled.",
  timeout: "The sign-in was not finished in time.",
  sign_in_unavailable: "The provider did not confirm a sign-in.",
  provider_protocol_unavailable: "The provider's sign-in did not answer as expected.",
  unverified_cli: "The provider's program did not pass its signature and version check, so no sign-in started.",
  selection_changed: "The account changed during sign-in, so nothing was added to Looptender.",
  sign_in_address_rejected: "The sign-in address did not come from the provider's sign-in, so it was not shown and the sign-in was stopped.",
  superseded: "A newer sign-in for this account replaced this one.",
};

const reauthStateText = {
  waiting: "waiting",
  connected: "signed in",
  failed: "failed",
  expired: "timed out",
  cancelled: "cancelled",
  canceled: "cancelled",
  selection_changed: "not saved",
};

function renderReauthConnect(connect, owner) {
  const parts = reviewParts();
  const box = parts.reauth;
  if (!box) return;
  const state = String((connect && connect.state) || "pending");
  const isTerminal = reauthTerminalStates.has(state) || state === "selection_changed";
  const isSuccess = state === "completed" || state === "connected" || state === "succeeded" || state === "done";
  setReviewCancelText("Close");
  review.reauthPending = !isTerminal && Boolean(connect && connect.id);
  const head = document.createElement("div");
  head.className = "reauth-head";
  const label = document.createElement("span");
  label.className = "reauth-label";
  label.textContent = "Provider sign-in";
  const chip = document.createElement("span");
  chip.className = isSuccess
    ? "chip good"
    : state === "failed" || state === "expired"
      ? "chip warn"
      : isTerminal
        ? "chip"
        : "chip info";
  chip.textContent = reauthStateText[state] || state.replace(/_/g, " ");
  head.append(label, chip);
  const nodes = [head];
  const why = connect && (reauthReasonText[connect.reason] || reauthReasonText[state]);
  if (isTerminal && !isSuccess && why) {
    const reason = document.createElement("p");
    reason.className = "reauth-reason";
    reason.textContent = why;
    nodes.push(reason);
  }
  const signInURL = safeHTTPSURL(connect && (connect.signInURL || connect.authorizationUrl));
  if (!isTerminal) {
    const hint = document.createElement("p");
    hint.className = "reauth-link-wrap";
    hint.textContent = signInURL
      ? "Open the sign-in address here, or copy it into the browser profile you use for this account. This updates by itself when the sign-in finishes; closing it cancels the sign-in."
      : "Waiting for the provider's sign-in address… Closing this cancels the sign-in.";
    nodes.push(hint);
  }
  if (!isTerminal && (signInURL || owner)) {
    const actions = document.createElement("div");
    actions.className = "reauth-actions";
    if (signInURL) {
      const copyBtn = document.createElement("button");
      copyBtn.type = "button";
      copyBtn.className = "btn small";
      copyBtn.dataset.reauthCopy = "true";
      copyBtn.textContent = "Copy link";
      copyBtn.addEventListener("click", () => {
        copySignInLink(signInURL, copyBtn);
      });
      const openLink = document.createElement("a");
      openLink.className = "btn quiet small open-link";
      openLink.href = signInURL;
      openLink.target = "_blank";
      openLink.rel = "noopener noreferrer";
      openLink.textContent = "Open link";
      actions.append(copyBtn, openLink);
    }
    if (owner) {
      const cancelBtn = document.createElement("button");
      cancelBtn.type = "button";
      cancelBtn.className = "btn quiet small";
      cancelBtn.dataset.reauthCancel = "true";
      cancelBtn.textContent = "Cancel sign-in";
      cancelBtn.addEventListener("click", () => {
        cancelBtn.disabled = true;
        cancelReauthAttempt(owner);
      });
      actions.append(cancelBtn);
    }
    nodes.push(actions);
  }
  box.replaceChildren(...nodes);
  box.hidden = false;
  parts.confirm.hidden = true;
}

function startReauthStatus(owner, connect, result) {
  stopReauthPolling();
  const parts = reviewParts();
  showPreviewDetails("", [], []);
  review.reauthOwner = owner;
  const gen = review.reauthGen;
  if (result && result.text) {
    parts.result.dataset.outcome = result.outcome || "done";
    parts.result.textContent = formatResultText(result);
    revealInReview(parts.result);
  }
  renderReauthConnect(connect, owner);
  const state = String((connect && connect.state) || "pending");
  if (state === "completed" || state === "connected" || state === "succeeded" || state === "done") {
    finishReauthSuccess();
  } else if (review.reauthPending) {
    scheduleReauthPoll(owner, gen);
  }
}

function finishReauthSuccess() {
  stopReauthPolling();
  if (review.dialog && review.dialog.open) review.dialog.close();
  showMessage("Signed in. Checking the sign-in and reading usage once.");
  refreshBoard();
}

function scheduleReauthPoll(owner, gen) {
  review.reauthTimer = setTimeout(async () => {
    if (gen !== review.reauthGen || !review.dialog || !review.dialog.open) return;
    try {
      const reply = await post(
        connectAttemptPath(owner, "status"),
        connectAttemptBody(owner),
        owner.form,
      );
      if (gen !== review.reauthGen || !review.dialog || !review.dialog.open) return;
      if (reply.connect) {
        if (reply.connect.id !== owner.attemptId) {
          showResult({ outcome: "uncertain", text: "The sign-in attempt does not match this review." });
          return;
        }
        renderReauthConnect(reply.connect, owner);
        const state = String(reply.connect.state || "");
        if (reauthTerminalStates.has(state) || state === "selection_changed") {
          if (state === "completed" || state === "connected" || state === "succeeded" || state === "done") {
            finishReauthSuccess();
            return;
          }
          const retryAction = owner.kind === "connect" ? "Connect account…" : "Re-auth…";
          showResult({ outcome: "refused", text: `Nothing was added to Looptender. Close this and choose ${retryAction} to try again.` });
          return;
        }
        scheduleReauthPoll(owner, gen);
        return;
      }
      if (reply.result) {
        showResult(reply.result);
      }
    } catch {
      if (gen === review.reauthGen && review.dialog && review.dialog.open) {
        scheduleReauthPoll(owner, gen);
      }
    }
  }, 1500);
}

async function cancelReauthAttempt(owner) {
  if (owner !== review.reauthOwner || owner.attempt !== review.attempt ||
    !review.dialog.open || !review.reauthPending) return;
  review.reauthPending = false;
  stopReauthPolling();
  const current = beginReviewAttempt();
  try {
    const result = await requestReauthCancellation(owner, { manual: true });
    if (!current()) return;
    if (result.connect) renderReauthConnect(result.connect, owner);
    else clearReauthBox();
    showResult(result);
    showMessage(result.text);
  } catch {
    if (!current()) return;
    clearReauthBox();
    showResult({ outcome: "error", text: "Could not cancel provider sign-in." });
  }
}

const workDiff = {
  loop: "",
  lane: "",
  gen: 0,
  tab: "transcript",
  loaded: false,
  loading: false,
  error: "",
  doc: null,
};

function workDiffReset() {
  workDiff.gen += 1;
  workDiff.loop = "";
  workDiff.lane = "";
  workDiff.tab = "transcript";
  workDiff.loaded = false;
  workDiff.loading = false;
  workDiff.error = "";
  workDiff.doc = null;
}

function workDiffApplyTabDOM() {
  const detail = document.querySelector(".work-detail[data-work-loop]");
  if (!detail) return;
  const active = workDiff.tab === "diff" ? "diff" : "transcript";
  for (const tab of detail.querySelectorAll('[role="tab"][data-wt-tab]')) {
    const selected = tab.dataset.wtTab === active;
    tab.setAttribute("aria-selected", selected ? "true" : "false");
    tab.tabIndex = selected ? 0 : -1;
  }
  for (const panel of detail.querySelectorAll('[role="tabpanel"][data-wt-panel]')) {
    panel.hidden = panel.dataset.wtPanel !== active;
  }
}

function workDiffSetTab(tab) {
  workDiff.tab = tab === "diff" ? "diff" : "transcript";
  workDiffApplyTabDOM();
  if (workDiff.tab === "diff" && !workDiff.loaded && !workDiff.loading && workDiff.loop && workDiff.lane) {
    workDiffFetch(workDiff.loop, workDiff.lane, workDiff.gen);
  }
}

function workDiffSync() {
  const container = document.querySelector("[data-work-diff]");
  if (!container) {
    if (workDiff.loop || workDiff.lane) {
      workDiffReset();
    }
    return;
  }
  const loop = container.dataset.loop || "";
  const lane = container.dataset.lane || "";
  if (!loop || !lane) return;
  if (workDiff.loop === loop && workDiff.lane === lane) {
    workDiffApplyTabDOM();
    workDiffRender();
    return;
  }
  workDiffReset();
  workDiff.loop = loop;
  workDiff.lane = lane;
  workDiffApplyTabDOM();
  workDiffRender();
  workDiffFetch(loop, lane, workDiff.gen);
}

async function workDiffFetch(loop, lane, gen = workDiff.gen) {
  workDiff.loading = true;
  workDiff.error = "";
  workDiffRender();
  try {
    const response = await fetch(workChatEventsURL(loop, lane, "diff"), {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (gen !== workDiff.gen) return;
    if (!response.ok) {
      const reply = await readReply(response);
      workDiff.loading = false;
      workDiff.loaded = true;
      workDiff.error = formatResultText(reply.result);
      workDiffRender();
      return;
    }
    const doc = await response.json();
    if (gen !== workDiff.gen) return;
    workDiff.doc = doc;
    workDiff.loading = false;
    workDiff.loaded = true;
    workDiff.error = "";
    workDiffRender();
  } catch {
    if (gen !== workDiff.gen) return;
    workDiff.loading = false;
    workDiff.loaded = true;
    workDiff.error = "Could not load lane diff.";
    workDiffRender();
  }
}

function workDiffReserveLabel(header) {
  const status = String((header && header.reserveStatus) || "not_set");
  const pct = header && typeof header.reservePercent === "number" ? header.reservePercent : 0;
  switch (status) {
    case "at_reserve":
      return { text: `${pct}% reserve · at reserve`, cls: "chip warn" };
    case "near_reserve":
      return { text: `${pct}% reserve · near reserve`, cls: "chip attn" };
    case "ok":
      return { text: `${pct}% reserve · ok`, cls: "chip good" };
    case "unknown":
      return { text: pct > 0 ? `${pct}% reserve · unknown` : "reserve unknown", cls: "chip" };
    default:
      return { text: "no reserve set", cls: "chip" };
  }
}

function workDiffRenderHeader(doc) {
  const el = document.querySelector("[data-work-header]");
  if (!el) return;
  if (!doc || !doc.header) {
    el.hidden = true;
    el.replaceChildren();
    return;
  }
  const h = doc.header;
  const top = document.createElement("div");
  top.className = "wd-header-top";
  const routeParts = [];
  if (h.providerName || h.provider) routeParts.push(h.providerName || h.provider);
  if (h.accountLabel) routeParts.push(h.accountLabel);
  if (h.model) routeParts.push(h.effort ? `${h.model} (${h.effort})` : h.model);
  else if (h.route) routeParts.push(h.route);

  const routeSpan = document.createElement("span");
  routeSpan.className = "wd-header-route";
  routeSpan.textContent = routeParts.join(" · ") || "Route unavailable";
  top.append(routeSpan);

  const reserve = workDiffReserveLabel(h);
  const reserveChip = document.createElement("span");
  reserveChip.className = reserve.cls;
  reserveChip.dataset.wdReserveStatus = h.reserveStatus || "not_set";
  reserveChip.textContent = reserve.text;
  top.append(reserveChip);

  const quotaRow = document.createElement("div");
  quotaRow.className = "wd-header-quota";
  if (h.quotaState === "reported" && Array.isArray(h.windows) && h.windows.length > 0) {
    const parts = [];
    for (const w of h.windows) {
      if (w.usedPercent == null) continue;
      let seg = `${w.name} ${Math.round(w.usedPercent)}%`;
      if (w.burn && w.burn.state === "projected" && w.burn.percentPerHour != null) {
        const rate = w.burn.percentPerHour > 0 && w.burn.percentPerHour < 1
          ? w.burn.percentPerHour.toFixed(1)
          : String(Math.round(w.burn.percentPerHour));
        seg += ` (${rate}%/h)`;
      }
      parts.push(seg);
    }
    quotaRow.textContent = parts.length ? parts.join(" · ") : "Quota reported";
  } else {
    quotaRow.className = "wd-header-quota muted";
    quotaRow.textContent = h.quotaText || "Quota not reported";
  }

  el.replaceChildren(top, quotaRow);
  el.hidden = false;
  workCheckpointSyncReserve(doc.loop, doc.lane, h);
}

function workDiffFileStatusBadge(status) {
  switch (status) {
    case "added":
      return { code: "A", cls: "wd-fstat add" };
    case "deleted":
      return { code: "D", cls: "wd-fstat del" };
    case "untracked":
      return { code: "?", cls: "wd-fstat add" };
    case "renamed":
      return { code: "R", cls: "wd-fstat" };
    case "copied":
      return { code: "C", cls: "wd-fstat" };
    case "unmerged":
      return { code: "U", cls: "wd-fstat del" };
    default:
      return { code: "M", cls: "wd-fstat" };
  }
}

function workDiffRenderPR(container, pr) {
  if (!container) return;
  if (!pr || !pr.status || pr.status === "not_tracked") {
    const p = document.createElement("p");
    p.className = "muted small";
    p.textContent = "No tracked pull request cached for this loop.";
    container.replaceChildren(p);
    return;
  }
  const card = document.createElement("div");
  card.className = "wd-pr-card";
  const top = document.createElement("div");
  top.className = "wd-pr-top";

  const prURL = safeHTTPSURL(pr.url);
  if (prURL && pr.number) {
    const link = document.createElement("a");
    link.className = "open-link mono";
    link.href = prURL;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    link.textContent = pr.repo ? `${pr.repo}#${pr.number}` : `PR #${pr.number}`;
    top.append(link);
  } else {
    const label = document.createElement("span");
    label.className = "mono";
    label.textContent = pr.number ? `PR #${pr.number}` : pr.status.replace(/_/g, " ");
    top.append(label);
  }

  const stateChip = document.createElement("span");
  const stateText = pr.draft ? "Draft" : pr.prState || pr.status.replace(/_/g, " ");
  stateChip.className =
    stateText === "OPEN" || pr.status === "ready" || pr.status === "open"
      ? "chip good"
      : stateText === "MERGED"
        ? "chip info"
        : "chip";
  stateChip.textContent = stateText;
  top.append(stateChip);

  if (pr.reviewDecision) {
    const rev = document.createElement("span");
    rev.className = pr.reviewDecision === "APPROVED" ? "chip good" : "chip";
    rev.textContent = pr.reviewDecision.toLowerCase().replace(/_/g, " ");
    top.append(rev);
  }
  card.append(top);

  if (pr.checks) {
    const c = pr.checks;
    const checksRow = document.createElement("div");
    checksRow.className = "wd-checks";
    const summaryChip = document.createElement("span");
    summaryChip.className =
      c.failed > 0
        ? "chip warn"
        : c.running > 0
          ? "chip attn"
          : c.passed > 0 && c.failed === 0
            ? "chip good"
            : "chip";
    summaryChip.textContent = c.summary ? c.summary.replace(/_/g, " ") : "checks";
    checksRow.append(summaryChip);

    const counts = [];
    if (c.total > 0) counts.push(`${c.passed}/${c.total} passed`);
    if (c.failed > 0) counts.push(`${c.failed} failed`);
    if (c.running > 0) counts.push(`${c.running} running`);
    if (c.unknown > 0) counts.push(`${c.unknown} unknown`);
    if (counts.length) {
      const countsSpan = document.createElement("span");
      countsSpan.className = "wd-meta";
      countsSpan.textContent = counts.join(" · ");
      checksRow.append(countsSpan);
    }
    card.append(checksRow);
  }

  if (pr.freshness || pr.mergeState) {
    const foot = document.createElement("p");
    foot.className = "wd-meta wd-pr-foot";
    const bits = [];
    if (pr.mergeState) bits.push(`merge: ${pr.mergeState.toLowerCase().replace(/_/g, " ")}`);
    if (pr.freshness) bits.push(`cached (${pr.freshness})`);
    foot.textContent = bits.join(" · ");
    card.append(foot);
  }
  container.replaceChildren(card);
}

function workDiffRenderLines(pre, text) {
  const frag = document.createDocumentFragment();
  const lines = text.split("\n");
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i];
    if (i === lines.length - 1 && line === "") continue;
    const span = document.createElement("span");
    let cls = "wd-line";
    if (line.startsWith("+++") || line.startsWith("---") || line.startsWith("diff --git") || line.startsWith("index ")) {
      cls += " wd-meta-line";
    } else if (line.startsWith("@@")) {
      cls += " wd-hunk";
    } else if (line.startsWith("+")) {
      cls += " wd-add";
    } else if (line.startsWith("-")) {
      cls += " wd-del";
    }
    span.className = cls;
    span.textContent = `${line}\n`;
    frag.append(span);
  }
  pre.replaceChildren(frag);
}

function workDiffRender() {
  const container = document.querySelector("[data-work-diff]");
  if (!container) return;
  const gitEl = container.querySelector("[data-wd-git]");
  const errEl = container.querySelector("[data-wd-error]");
  const prEl = container.querySelector("[data-wd-pr]");
  const filesEl = container.querySelector("[data-wd-files]");
  const filesMeta = container.querySelector("[data-wd-files-meta]");
  const filesEmpty = container.querySelector("[data-wd-files-empty]");
  const filesTrunc = container.querySelector("[data-wd-files-truncated]");
  const diffMeta = container.querySelector("[data-wd-diff-meta]");
  const truncEl = container.querySelector("[data-wd-truncated]");
  const diffEl = container.querySelector("[data-wd-diff]");
  const diffEmpty = container.querySelector("[data-wd-diff-empty]");
  const countBadge = document.querySelector("[data-wd-file-count]");
  const refreshBtn = container.querySelector("[data-wd-refresh]");

  if (refreshBtn) refreshBtn.disabled = workDiff.loading;

  if (workDiff.loading && !workDiff.doc) {
    if (gitEl) gitEl.textContent = "Loading diff…";
    if (errEl) errEl.hidden = true;
    return;
  }
  if (workDiff.error && !workDiff.doc) {
    workDiffRenderHeader(null);
    if (gitEl) gitEl.textContent = "Diff unavailable";
    if (errEl) {
      errEl.textContent = workDiff.error;
      errEl.hidden = false;
    }
    if (filesEl) filesEl.replaceChildren();
    if (diffEl) {
      diffEl.replaceChildren();
      diffEl.hidden = true;
    }
    return;
  }
  const doc = workDiff.doc;
  if (!doc) return;

  workDiffRenderHeader(doc);

  const errText = workDiff.error || doc.diffError || "";
  const fileCount = Array.isArray(doc.files) ? doc.files.length : 0;
  if (countBadge) {
    countBadge.textContent = String(fileCount + (doc.omittedFiles || 0));
    countBadge.hidden = fileCount === 0 && !doc.omittedFiles;
  }

  if (gitEl) {
    const bits = [];
    const branchSpan = document.createElement("span");
    branchSpan.className = "mono wd-branch";
    branchSpan.textContent = doc.detached ? `${doc.branch || "HEAD"} (detached)` : doc.branch || "—";
    bits.push(branchSpan);

    if (doc.base) {
      const baseSpan = document.createElement("span");
      baseSpan.className = "wd-meta";
      baseSpan.textContent = doc.baseResolved || doc.diffError ? `← ${doc.base}` : `← ${doc.base} (unresolved)`;
      bits.push(baseSpan);
    }

    if (!errText || doc.ahead || doc.behind) {
      const abChip = document.createElement("span");
      abChip.className = "chip";
      abChip.textContent = `${doc.ahead || 0} ahead · ${doc.behind || 0} behind`;
      bits.push(abChip);
    }

    const dirtyChip = document.createElement("span");
    dirtyChip.className = doc.dirty ? "chip attn" : "chip good";
    if (doc.dirty) {
      const parts = [];
      if (doc.stagedFiles) parts.push(`${doc.stagedFiles} staged`);
      if (doc.unstagedFiles) parts.push(`${doc.unstagedFiles} unstaged`);
      if (doc.untrackedFiles) parts.push(`${doc.untrackedFiles} untracked`);
      dirtyChip.textContent = parts.length ? `dirty · ${parts.join(", ")}` : "dirty";
    } else {
      dirtyChip.textContent = "clean";
    }
    if (!errText || doc.dirty) bits.push(dirtyChip);
    gitEl.replaceChildren(...bits);
  }

  if (errEl) {
    errEl.textContent = errText;
    errEl.hidden = !errText;
  }

  workDiffRenderPR(prEl, doc.pr);

  if (filesEl) {
    const files = Array.isArray(doc.files) ? doc.files : [];
    const totalAdds = files.reduce((n, f) => n + (f.additions || 0), 0);
    const totalDels = files.reduce((n, f) => n + (f.deletions || 0), 0);
    if (filesMeta) {
      filesMeta.textContent = files.length
        ? `${files.length} ${files.length === 1 ? "file" : "files"} · +${totalAdds} -${totalDels}`
        : "";
    }
    if (files.length === 0) {
      filesEl.replaceChildren();
      if (filesEmpty) {
        filesEmpty.hidden = false;
        filesEmpty.textContent = errText ? "Not available." : "No changed files against base.";
      }
    } else {
      if (filesEmpty) filesEmpty.hidden = true;
      filesEl.replaceChildren(
        ...files.map((f) => {
          const li = document.createElement("li");
          li.className = "wd-file-row";
          const st = workDiffFileStatusBadge(f.status);
          const badge = document.createElement("span");
          badge.className = st.cls;
          badge.textContent = st.code;
          badge.title = f.status || "modified";
          const path = document.createElement("span");
          path.className = "wd-file-path mono";
          path.textContent = f.path || "";
          const stats = document.createElement("span");
          stats.className = "wd-file-stats mono";
          if (f.binary) {
            const bin = document.createElement("span");
            bin.className = "muted";
            bin.textContent = "binary";
            stats.append(bin);
          } else {
            const add = document.createElement("span");
            add.className = "wd-stat-add";
            add.textContent = `+${f.additions || 0}`;
            const del = document.createElement("span");
            del.className = "wd-stat-del";
            del.textContent = `-${f.deletions || 0}`;
            stats.append(add, document.createTextNode(" "), del);
          }
          li.append(badge, path, stats);
          return li;
        }),
      );
    }
    if (filesTrunc) {
      if (doc.filesTruncated || doc.omittedFiles > 0) {
        filesTrunc.textContent = doc.omittedFiles > 0
          ? `File list truncated (${doc.omittedFiles} more files omitted).`
          : "File list truncated.";
        filesTrunc.hidden = false;
      } else {
        filesTrunc.hidden = true;
      }
    }
  }

  if (diffMeta) {
    const parts = [];
    if (doc.diffLines > 0) parts.push(`${doc.diffLines} ${doc.diffLines === 1 ? "line" : "lines"}`);
    if (doc.diffBytes > 0) parts.push(`${doc.diffBytes} B`);
    parts.push("read-only");
    diffMeta.textContent = parts.join(" · ");
  }

  if (truncEl) {
    if (doc.truncated) {
      truncEl.textContent = "Diff truncated to fit the bounded read-only view (max 256 KiB / 2,000 lines).";
      truncEl.hidden = false;
    } else {
      truncEl.hidden = true;
    }
  }

  if (diffEl) {
    if (doc.diff) {
      workDiffRenderLines(diffEl, doc.diff);
      diffEl.hidden = false;
      if (diffEmpty) diffEmpty.hidden = true;
    } else {
      diffEl.replaceChildren();
      diffEl.hidden = true;
      if (diffEmpty) {
        diffEmpty.hidden = false;
        diffEmpty.textContent = errText ? "Not available." : "No diff output to show.";
      }
    }
  }
}

const workCheckpoint = {
  loop: "",
  lane: "",
  preview: null,
  reply: null,
  formHeader: "",
  remote: false,
  mode: "confirm",
  dismissedBanners: new Set(),
  routeRead: 0,
  routes: null,
  routeNote: "",
};

const wcNamedRoute = "named";

function wcEl(id) {
  return document.getElementById(id);
}

function workCheckpointKey(loop, lane) {
  return `${loop}/${lane}`;
}

function workCheckpointSync() {
  const banner = document.querySelector("[data-wc-reserve-banner]");
  if (!banner) return;
  const key = workCheckpointKey(banner.dataset.loop || "", banner.dataset.lane || "");
  if (workCheckpoint.dismissedBanners.has(key)) {
    banner.hidden = true;
  }
}

function workCheckpointSyncReserve(loop, lane, header) {
  const banner = document.querySelector("[data-wc-reserve-banner]");
  if (!banner || !header) return;
  if (banner.dataset.loop !== loop || banner.dataset.lane !== lane) return;
  const key = workCheckpointKey(loop, lane);
  if (workCheckpoint.dismissedBanners.has(key)) {
    banner.hidden = true;
    return;
  }
  const textEl = banner.querySelector("[data-wc-reserve-text]");
  if (header.suggestCheckpoint) {
    if (textEl) {
      textEl.textContent =
        header.suggestReason ||
        "Account usage has reached its personal reserve. You may checkpoint at a turn boundary to continue on another route.";
    }
    banner.hidden = false;
  } else {
    banner.hidden = true;
  }
}

function workCheckpointShowStep(step) {
  const form = wcEl("wc-form");
  const rev = wcEl("wc-review");
  if (!form || !rev) return;
  form.hidden = step !== "form";
  rev.hidden = step !== "review";
}

function workCheckpointFormatRoute(r) {
  if (!r) return "—";
  const parts = [];
  if (r.route) parts.push(r.route);
  if (r.model) {
    parts.push(r.effort ? `${r.model} (${r.effort})` : r.model);
  }
  if (r.accountLabel) parts.push(`account ${r.accountLabel}`);
  if (r.source) parts.push(r.source);
  return parts.join(" · ") || "—";
}

function workCheckpointRouteLabel(name, route, account) {
  return [name, [route.model, route.effort].filter(Boolean).join(" · "), account].filter(Boolean).join(" — ");
}

function workCheckpointRoutesFrom(doc, loopKey) {
  const loop = doc.loops.find((l) => l.key === loopKey);
  const standardRows = (doc.standard.routes || []).filter((r) => r.id && !r.disabled);
  const accounts = new Map(standardRows.map((r) => [r.id, r.accountLabel]));
  const answered = [...(doc.standard.routes || []), ...doc.loops.flatMap((l) => [l.first, ...(l.routes || [])])]
    .some((r) => r && typeof r.startsLane === "boolean");
  const startsLane = (r, olderRule) => (typeof r.startsLane === "boolean" ? r.startsLane : answered || olderRule);
  const own = [];
  if (loop && loop.first && loop.first.id) {
    own.push({
      id: loop.first.id,
      label: workCheckpointRouteLabel("Coordinator's own route", loop.first),
      startsLane: startsLane(loop.first, true),
    });
  }
  for (const r of (loop && loop.routes) || []) {
    if (!r.id || r.disabled || r.notInList) continue;
    own.push({
      id: r.id,
      label: workCheckpointRouteLabel(r.id, r, loop.mode === "standard" ? accounts.get(r.id) : ""),
      startsLane: startsLane(r, r.enter === "headless"),
    });
  }
  const standard = standardRows
    .filter((r) => !own.some((o) => o.id === r.id))
    .map((r) => ({
      id: r.id,
      label: workCheckpointRouteLabel(r.id, r, r.accountLabel),
      startsLane: startsLane(r, r.enter === "headless" && r.provider === "claude-code"),
    }));
  const unread = [];
  if (!loop || loop.problem || loop.listUnreadable) unread.push("this loop's routes");
  if (!["ok", "missing"].includes(doc.standard.state)) unread.push("the standard route order");
  return { own, standard, unread };
}

function workCheckpointDrawRoutes() {
  const pick = wcEl("wc-route-pick");
  const input = wcEl("wc-route");
  const { routes } = workCheckpoint;
  const typedOnly = Boolean(workCheckpoint.routeNote);
  const spawn = wcEl("wc-spawn").checked;
  const before = pick.value;
  const hadFocus = document.activeElement === pick;
  const option = (value, label) => {
    const o = document.createElement("option");
    o.value = value;
    o.textContent = label;
    return o;
  };
  const offered = (list) => (spawn ? list.filter((r) => r.startsLane) : list);
  const nodes = [option("", routes || typedOnly ? "Choose a route…" : "Reading routes…")];
  const hints = [];
  if (typedOnly) hints.push(workCheckpoint.routeNote);
  if (routes) {
    for (const [title, list] of [["This loop's routes", offered(routes.own)], ["Standard route order", offered(routes.standard)]]) {
      if (list.length === 0) continue;
      const group = document.createElement("optgroup");
      group.label = title;
      group.append(...list.map((r) => option(`route:${r.id}`, r.label)));
      nodes.push(group);
    }
    if (routes.unread.length > 0) {
      hints.push(`Couldn't read ${routes.unread.join(" or ")}. Use Named route… for one that is not listed.`);
    }
    const all = [...routes.own, ...routes.standard];
    const left = all.length - offered(all).length;
    if (left > 0) {
      hints.push(`${left} route${left === 1 ? "" : "s"} that cannot start a successor lane ${left === 1 ? "is" : "are"} left out.`);
    }
  }
  nodes.push(option(wcNamedRoute, "Named route…"));
  pick.replaceChildren(...nodes);
  pick.value = typedOnly ? wcNamedRoute : before;
  if (pick.selectedIndex < 0) pick.value = "";
  const named = pick.value === wcNamedRoute;
  wcEl("wc-route-pick-wrap").hidden = typedOnly;
  wcEl("wc-route-wrap").hidden = !named;
  input.required = named;
  wcEl("wc-route-hint").textContent = hints.join(" ");
  if (typedOnly && hadFocus) input.focus();
}

function workCheckpointFocusRoute() {
  wcEl(wcEl("wc-route-pick-wrap").hidden ? "wc-route" : "wc-route-pick").focus();
}

async function workCheckpointReadRoutes() {
  const read = ++workCheckpoint.routeRead;
  workCheckpoint.routes = null;
  workCheckpoint.routeNote = "";
  workCheckpointDrawRoutes();
  const { doc, reason } = await readDoc(
    "routes?identifiers=1",
    (d) => Array.isArray(d.loops) && Boolean(d.standard),
  );
  if (read !== workCheckpoint.routeRead) return;
  if (!doc) {
    workCheckpoint.routeNote = `Couldn't read routes (${reason.replace(/\.$/, "")}). Type a route's name, or reopen this to try again.`;
  } else if (!doc.identifiers) {
    workCheckpoint.routeNote = "Route names are withheld in this session. Type a route's name.";
  } else {
    const routes = workCheckpointRoutesFrom(doc, workCheckpoint.loop);
    if (routes.own.length + routes.standard.length > 0) {
      workCheckpoint.routes = routes;
    } else {
      workCheckpoint.routeNote = routes.unread.length > 0
        ? `Couldn't read ${routes.unread.join(" or ")}. Type a route's name.`
        : "Looptender lists no route that is on. Type a route's name.";
    }
  }
  workCheckpointDrawRoutes();
}

function workCheckpointOpenDialog(loop, lane) {
  const dialog = wcEl("work-checkpoint-dialog");
  const form = wcEl("wc-form");
  if (!dialog || !form) return;
  workCheckpoint.loop = loop;
  workCheckpoint.lane = lane;
  workCheckpoint.preview = null;
  workCheckpoint.reply = null;
  workCheckpoint.formHeader = "";
  workCheckpoint.remote = document.body.dataset.mode === "remote";
  workCheckpoint.mode = "confirm";
  form.reset();
  const succFields = wcEl("wc-successor-fields");
  if (succFields) succFields.hidden = true;
  const errEl = wcEl("wc-error");
  if (errEl) {
    errEl.textContent = "";
    delete errEl.dataset.outcome;
  }
  const resEl = wcEl("wc-review-result");
  if (resEl) {
    resEl.textContent = "";
    delete resEl.dataset.outcome;
  }
  const prepBtn = wcEl("wc-prepare");
  if (prepBtn) {
    prepBtn.disabled = false;
    prepBtn.textContent = "Review checkpoint…";
  }
  workCheckpointShowStep("form");
  dialog.showModal();
  workCheckpointReadRoutes();
  workCheckpointFocusRoute();
}

function workCheckpointPayloadFromForm() {
  const picked = wcEl("wc-route-pick").value;
  const route = picked === wcNamedRoute ? wcEl("wc-route").value.trim() : picked.replace(/^route:/, "");
  const note = ((wcEl("wc-note") && wcEl("wc-note").value) || "").trim();
  const spawnSuccessor = Boolean(wcEl("wc-spawn") && wcEl("wc-spawn").checked);
  const payload = { route };
  if (note) payload.note = note;
  if (spawnSuccessor) {
    payload.spawnSuccessor = true;
    const succID = ((wcEl("wc-successor-id") && wcEl("wc-successor-id").value) || "").trim();
    const succBranch = ((wcEl("wc-successor-branch") && wcEl("wc-successor-branch").value) || "").trim();
    if (succID) payload.successorId = succID;
    if (succBranch) payload.successorBranch = succBranch;
  }
  return payload;
}

function workCheckpointRenderPreview(reply) {
  const preview = reply.preview;
  const pkt = preview.packet || {};
  const summaryEl = wcEl("wc-review-summary");
  if (summaryEl) {
    summaryEl.textContent = preview.summary || `Checkpoint ${preview.lane}`;
  }
  const facts = wcEl("wc-review-facts");
  if (facts) {
    const rows = [
      ["Target route", workCheckpointFormatRoute(pkt.destination)],
      ["Source route", workCheckpointFormatRoute(pkt.source)],
      [
        "Artifact",
        `${pkt.id || "checkpoint"}${preview.digest ? ` · ${preview.digest.slice(0, 19)}…` : ""}`,
      ],
    ];
    if (pkt.turnBoundary) {
      const tb = pkt.turnBoundary;
      const tbParts = [`seq ${tb.lastEventSeq || 0}`, `${tb.eventCount || 0} events`];
      if (tb.lastTurnStopReason) tbParts.push(tb.lastTurnStopReason);
      rows.push(["Turn boundary", tbParts.join(" · ")]);
    }
    if (pkt.diff) {
      const d = pkt.diff;
      if (d.available) {
        const filesTotal = (Array.isArray(d.files) ? d.files.length : 0) + (d.omittedFiles || 0);
        rows.push([
          "Git status",
          `${d.branch || "—"} ← ${d.base || "—"} · ${d.ahead || 0} ahead, ${d.behind || 0} behind · ${d.dirty ? "dirty" : "clean"} · ${filesTotal} files (+${d.additions || 0} -${d.deletions || 0})`,
        ]);
      } else {
        rows.push(["Git status", `Unavailable (${d.error || "worktree unavailable"})`]);
      }
    }
    if (pkt.cortex) {
      rows.push([
        "Cortex memory",
        pkt.cortex.configured
          ? `${pkt.cortex.project || "configured"} (${pkt.cortex.indexFile || "MEMORY.md"})`
          : "Not configured",
      ]);
    }
    if (preview.spawnSuccessor) {
      rows.push([
        "Successor lane",
        `${preview.successorId || "—"} (${preview.successorBranch || "—"})`,
      ]);
    }
    const nodes = [];
    for (const [label, value] of rows) {
      const wrap = document.createElement("div");
      const dt = document.createElement("dt");
      dt.textContent = label;
      const dd = document.createElement("dd");
      dd.textContent = value;
      wrap.append(dt, dd);
      nodes.push(wrap);
    }
    facts.replaceChildren(...nodes);
  }

  const linesEl = wcEl("wc-review-lines");
  if (linesEl) {
    const items = [];
    const carry = Array.isArray(pkt.carryOver) ? pkt.carryOver : [];
    for (const line of carry) {
      const li = document.createElement("li");
      li.textContent = line;
      items.push(li);
    }
    if (items.length === 0) {
      const li = document.createElement("li");
      li.textContent = "Bounded checkpoint artifact will be recorded for this lane.";
      items.push(li);
    }
    linesEl.replaceChildren(...items);
  }

  const isRemote = workCheckpoint.remote || document.body.dataset.mode === "remote";
  const needPasskey = Boolean(reply.passkey || isRemote);
  const pkEl = wcEl("wc-review-passkey");
  if (pkEl) {
    pkEl.hidden = !needPasskey;
  }
  const confirmBtn = wcEl("wc-confirm");
  if (confirmBtn) {
    confirmBtn.disabled = strongerRouteAsk("wc", preview);
    confirmBtn.textContent = needPasskey ? "Confirm with passkey" : "Confirm checkpoint";
  }
  const resEl = wcEl("wc-review-result");
  if (resEl) {
    resEl.textContent = "";
    delete resEl.dataset.outcome;
  }
}

async function workCheckpointPrepare() {
  const errEl = wcEl("wc-error");
  const prepBtn = wcEl("wc-prepare");
  const resEl = wcEl("wc-review-result");
  const confirmBtn = wcEl("wc-confirm");
  const onReview = wcEl("wc-review") && !wcEl("wc-review").hidden;
  if (errEl) {
    errEl.textContent = "";
    delete errEl.dataset.outcome;
  }
  if (prepBtn) {
    prepBtn.disabled = true;
    prepBtn.textContent = "Reviewing…";
  }
  if (onReview && confirmBtn) {
    confirmBtn.disabled = true;
  }
  try {
    const infoResponse = await fetch(api, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!infoResponse.ok) {
      const fail = (await readReply(infoResponse)).result;
      const target = onReview ? resEl : errEl;
      if (target) {
        target.dataset.outcome = fail.outcome || "refused";
        target.textContent = formatResultText(fail);
      }
      return;
    }
    const info = await infoResponse.json();
    const isRemote = info.changes === "remote" || document.body.dataset.mode === "remote";
    if (info.changes === "off" || (!isRemote && !info.form)) {
      const target = onReview ? resEl : errEl;
      if (target) {
        target.dataset.outcome = "refused";
        target.textContent = changeUnavailableMessage(info);
      }
      return;
    }
    workCheckpoint.remote = isRemote;
    workCheckpoint.formHeader = info.form || "";
    const payload = workCheckpointPayloadFromForm();
    const path = `work/${encodeURIComponent(workCheckpoint.loop)}/lanes/${encodeURIComponent(workCheckpoint.lane)}/checkpoint/prepare`;
    const reply = await postWorkAction(path, payload, workCheckpoint.formHeader, isRemote);
    if (reply.preview) {
      workCheckpoint.preview = reply.preview;
      workCheckpoint.reply = reply;
      workCheckpoint.mode = "confirm";
      workCheckpointRenderPreview(reply);
      workCheckpointShowStep("review");
      const title = wcEl("wc-review-title");
      if (title) title.focus();
      return;
    }
    const result = reply.result || { outcome: "refused", text: "Checkpoint review was refused." };
    const target = onReview ? resEl : errEl;
    if (target) {
      target.dataset.outcome = result.outcome || "refused";
      target.textContent = formatResultText(result);
    }
  } catch {
    const target = onReview ? resEl : errEl;
    if (target) {
      target.dataset.outcome = "error";
      target.textContent = "Looptender did not answer.";
    }
  } finally {
    if (prepBtn) {
      prepBtn.disabled = false;
      prepBtn.textContent = "Review checkpoint…";
    }
  }
}

async function workCheckpointConfirm() {
  if (workCheckpoint.mode === "prepare" || !workCheckpoint.preview || !workCheckpoint.reply) {
    await workCheckpointPrepare();
    return;
  }
  const preview = workCheckpoint.preview;
  const prepReply = workCheckpoint.reply;
  const confirmBtn = wcEl("wc-confirm");
  const resEl = wcEl("wc-review-result");
  const dialog = wcEl("work-checkpoint-dialog");
  const isRemote = workCheckpoint.remote || document.body.dataset.mode === "remote";
  const stronger = strongerRouteAnswer("wc", preview);
  if (stronger.refusal) {
    workNewSetError(resEl, stronger.refusal);
    return;
  }
  const body = { form: prepReply.form || preview.form };
  if (stronger.asked) body.confirmStrongerRoute = true;
  if (confirmBtn) confirmBtn.disabled = true;

  if (isRemote || prepReply.passkey) {
    if (!prepReply.passkey || !prepReply.options) {
      if (resEl) {
        resEl.dataset.outcome = "refused";
        resEl.textContent = "Remote checkpoint requires passkey verification. Nothing was changed.";
      }
      workCheckpoint.mode = "prepare";
      if (confirmBtn) {
        confirmBtn.disabled = false;
        confirmBtn.textContent = "Review again";
      }
      return;
    }
    if (resEl) {
      delete resEl.dataset.outcome;
      resEl.textContent = "Waiting for your passkey…";
    }
    try {
      const credential = await webauthnAssert(prepReply.options);
      body.challenge = prepReply.challenge;
      body.credential = credential;
    } catch (err) {
      if (resEl) {
        resEl.dataset.outcome = "refused";
        resEl.textContent = `${err && err.message ? `${err.message} ` : ""}Nothing was changed.`;
      }
      workCheckpoint.mode = "prepare";
      if (confirmBtn) {
        confirmBtn.disabled = false;
        confirmBtn.textContent = "Review again";
      }
      return;
    }
  }

  try {
    const path = `work/${encodeURIComponent(workCheckpoint.loop)}/lanes/${encodeURIComponent(workCheckpoint.lane)}/checkpoint/confirm`;
    const reply = await postWorkAction(path, body, workCheckpoint.formHeader, isRemote);
    workCheckpoint.preview = null;
    workCheckpoint.reply = null;
    const result =
      reply.result ||
      (reply.outcome
        ? reply
        : { outcome: "error", text: "Looptender gave no result." });
    if (result.outcome === "done" || result.outcome === "uncertain") {
      if (dialog) dialog.close();
      showMessage(result.text);
      await refreshBoard();
      if (workDiff.loop === workCheckpoint.loop && workDiff.lane === workCheckpoint.lane) {
        workDiffFetch(workCheckpoint.loop, workCheckpoint.lane, workDiff.gen);
      }
      return;
    }
    if (resEl) {
      resEl.dataset.outcome = result.outcome || "refused";
      resEl.textContent = formatResultText(result);
    }
    if (result.retry || result.outcome === "review_again") {
      workCheckpoint.mode = "prepare";
      if (confirmBtn) {
        confirmBtn.disabled = false;
        confirmBtn.textContent = "Review again";
      }
    }
  } catch {
    if (resEl) {
      resEl.dataset.outcome = "uncertain";
      resEl.textContent = "Looptender did not answer; check lane status before trying again.";
    }
  }
}

function workCheckpointInit() {
  const dialog = wcEl("work-checkpoint-dialog");
  const form = wcEl("wc-form");
  if (!dialog || !form) return;
  const closeDialog = () => {
    if (dialog.open) dialog.close();
  };
  const closeBtn = wcEl("wc-close");
  const cancelBtn = wcEl("wc-cancel");
  const revClose = wcEl("wc-review-close");
  const backBtn = wcEl("wc-back");
  const confirmBtn = wcEl("wc-confirm");
  const spawnCheck = wcEl("wc-spawn");
  const succFields = wcEl("wc-successor-fields");
  if (closeBtn) closeBtn.addEventListener("click", closeDialog);
  if (cancelBtn) cancelBtn.addEventListener("click", closeDialog);
  if (revClose) revClose.addEventListener("click", closeDialog);
  if (backBtn) {
    backBtn.addEventListener("click", () => {
      workCheckpointShowStep("form");
      workCheckpointFocusRoute();
    });
  }
  if (spawnCheck && succFields) {
    spawnCheck.addEventListener("change", () => {
      succFields.hidden = !spawnCheck.checked;
      workCheckpointDrawRoutes();
    });
  }
  wcEl("wc-route-pick").addEventListener("change", (event) => {
    workCheckpointDrawRoutes();
    if (event.target.value === wcNamedRoute) wcEl("wc-route").focus();
  });
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    workCheckpointPrepare();
  });
  if (confirmBtn) {
    confirmBtn.addEventListener("click", () => {
      workCheckpointConfirm();
    });
  }
  wcEl("wc-stronger-confirm").addEventListener("change", (event) => {
    if (workCheckpoint.preview && workCheckpoint.preview.strongerRoute && workCheckpoint.mode === "confirm") {
      confirmBtn.disabled = !event.target.checked;
    }
  });
  document.addEventListener("click", (event) => {
    const dismiss = event.target.closest("[data-wc-reserve-dismiss]");
    if (dismiss) {
      const banner = dismiss.closest("[data-wc-reserve-banner]");
      if (banner) {
        workCheckpoint.dismissedBanners.add(
          workCheckpointKey(banner.dataset.loop || "", banner.dataset.lane || ""),
        );
        banner.hidden = true;
      }
      return;
    }
    const openBtn = event.target.closest("[data-wc-open]");
    if (openBtn && !openBtn.disabled) {
      const detail = openBtn.closest(".work-detail[data-work-loop]");
      if (detail) {
        workCheckpointOpenDialog(detail.dataset.workLoop || "", detail.dataset.workLane || "");
      }
    }
  });
}

document.addEventListener("DOMContentLoaded", workCheckpointInit);

const identifiersKey = "looptender-studio-identifiers";
let identifierScope = "";
const identifiersReady = identifySession();

async function identifySession() {
  try {
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(api.pathname));
    identifierScope = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
  } catch {}
}

function storedIdentifierChoice() {
  try {
    return Boolean(identifierScope) && sessionStorage.getItem(identifiersKey) === identifierScope;
  } catch {
    return null;
  }
}

function identifiersWanted() {
  return storedIdentifierChoice() === true;
}

function setIdentifiersWanted(enabled) {
  try {
    if (enabled && identifierScope) sessionStorage.setItem(identifiersKey, identifierScope);
    else sessionStorage.removeItem(identifiersKey);
  } catch {}
  return syncIdentifierPreference();
}

function syncIdentifierPreference() {
  const choice = storedIdentifierChoice();
  const toggle = document.querySelector("[data-ident-toggle]");
  if (toggle) showIdentifierChoice(toggle, choice);
  syncLoopDiagnostics();
  syncDeviceName();
  syncCarryOn();
  clearRecentNotices();
  loadRecentNotices();
  return choice;
}

const deviceName = { local: false, name: "", state: "", read: 0 };

function showDeviceName() {
  const title = document.querySelector("#board .page-head h1");
  const shown = document.querySelector("[data-device-name]");
  if (!deviceName.name || !title) {
    shown?.remove();
    return;
  }
  if (shown) return;
  const name = el("span", "chip device-name");
  name.dataset.deviceName = "";
  const text = el("bdi", "", deviceName.name);
  name.append(el("span", "visually-hidden", "Device: "), text);
  title.after(name);
}

async function syncDeviceName() {
  if (!deviceName.local || !identifiersWanted()) {
    deviceName.read++;
    deviceName.name = deviceName.state = "";
    showDeviceName();
    return;
  }
  showDeviceName();
  if (deviceName.state) return;
  deviceName.state = "reading";
  const read = ++deviceName.read;
  const { doc } = await readDoc("snapshot?identifiers=1", (d) => Array.isArray(d.loops));
  if (read !== deviceName.read) return;
  deviceName.state = doc ? "read" : "";
  deviceName.name = typeof doc?.device === "string" ? doc.device.trim() : "";
  showDeviceName();
}

const carryOn = { id: "", command: "", failed: "", reading: false, read: 0 };

function clearCarryOn() {
  carryOn.read++;
  Object.assign(carryOn, { id: "", command: "", failed: "", reading: false });
}

function showCarryOn(root) {
  const box = root.querySelector("[data-carry-command]");
  const shown = deviceName.local && identifiersWanted();
  box.hidden = !shown;
  root.querySelector("[data-carry-withheld]").hidden = shown;
  if (!shown) {
    box.replaceChildren();
    return;
  }
  const foot = el("p", "ld-carry-foot");
  if (carryOn.command) {
    const copy = el("button", "btn small");
    copy.type = "button";
    copy.id = "carry-on-copy";
    copy.dataset.copyCommand = carryOn.command;
    copy.append("Copy", el("span", "visually-hidden", " command"));
    foot.append(copy, "Run it yourself in a terminal. Studio never does.");
    box.replaceChildren(el("code", "ld-carry-command", carryOn.command), foot);
    return;
  }
  if (carryOn.failed) {
    const again = el("button", "btn small", "Try again");
    again.type = "button";
    again.id = "carry-on-again";
    again.addEventListener("click", async () => {
      clearCarryOn();
      await syncCarryOn();
      document.querySelector("#carry-on-copy, #carry-on-again")?.focus();
    });
    foot.append("Can't read the command. " + carryOn.failed, again);
  } else {
    foot.append("Reading the command…");
  }
  box.replaceChildren(foot);
}

async function syncCarryOn() {
  const root = document.querySelector('[data-carry-on="ready"]');
  if (!root || !deviceName.local || !identifiersWanted()) {
    clearCarryOn();
    if (root) showCarryOn(root);
    return;
  }
  const key = root.dataset.carryKey;
  const id = `${key} ${root.dataset.carryCommandId}`;
  if (carryOn.id !== id) {
    clearCarryOn();
    carryOn.id = id;
  }
  showCarryOn(root);
  if (carryOn.command || carryOn.failed || carryOn.reading) return;
  carryOn.reading = true;
  const read = ++carryOn.read;
  const { doc, reason } = await readDoc("snapshot?identifiers=1", (d) => Array.isArray(d.loops));
  if (read !== carryOn.read) return;
  carryOn.reading = false;
  const step = doc?.loops.find((l) => l.key === key)?.carryOn;
  carryOn.command = step?.state === "ready" && typeof step.command === "string" ? step.command : "";
  carryOn.failed = carryOn.command ? "" : reason || "Looptender sent none.";
  const now = document.querySelector('[data-carry-on="ready"]');
  if (now) showCarryOn(now);
}

function identifierWarning(toggle, message) {
  const error = el("p", "error-line", message);
  error.setAttribute("role", "alert");
  error.dataset.identWarning = "";
  toggle.after(error);
}

function showIdentifierChoice(toggle, shown) {
  const state = document.querySelector("[data-ident-state]");
  if (toggle) {
    toggle.parentElement.querySelector("[data-ident-warning]")?.remove();
    toggle.querySelector(".switch-track").hidden = shown === null;
    if (shown === null) {
      toggle.removeAttribute("role");
      toggle.removeAttribute("aria-checked");
      toggle.lastElementChild.textContent = "Withhold identifiers";
      identifierWarning(toggle, "Studio could not verify this choice. Identifiers may still be shown. Check browser storage and try withholding them again.");
    } else {
      toggle.setAttribute("role", "switch");
      toggle.setAttribute("aria-checked", String(shown));
      toggle.lastElementChild.textContent = "Show identifiers in this tab";
    }
  }
  state.className = `chip ${shown ? "good" : "muted"}`;
  state.textContent = shown === null ? "Unconfirmed" : shown ? "Shown" : "Withheld";
}

function validDeviceActivity(doc) {
  const count = (n) => Number.isSafeInteger(n) && n >= 0;
  if (doc?.schemaVersion !== 2 || !count(doc.registered) || doc.registered > 128
    || !count(doc.counted) || doc.counted > doc.registered) return false;
  if (typeof doc.readAt !== "string" || !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(doc.readAt)) return false;
  const stamp = new Date(doc.readAt.slice(0, 19) + "Z");
  if (!Number.isFinite(stamp.getTime()) || !doc.readAt.startsWith(stamp.toISOString().slice(0, 19))) return false;
  stamp.setUTCHours(0, 0, 0, 0);
  stamp.setUTCDate(stamp.getUTCDate() - 6);
  if (doc.from !== stamp.toISOString().replace(".000Z", "Z")) return false;
  if (!doc.counted) return Object.keys(doc).length === 5 && !("counts" in doc);
  const values = doc.counts;
  return Object.keys(doc).length === 6 && values != null && Object.keys(values).length === 6
    && ["silent", "withheld", "sent", "resets"].every((key) => count(values[key]))
    && values.withheld <= values.silent
    && typeof values.activityPartial === "boolean" && typeof values.resetsPartial === "boolean";
}

const deviceActivity = { doc: null, next: 0, read: null };

function localActivity() {
  return view() === "overview" && document.body.dataset.mode !== "remote"
    && ["all", "controls", "off"].includes(document.body.dataset.changes);
}

function deviceActivityNote({ from, readAt, counted, registered, counts }) {
  const dates = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });
  const notes = [
    `${dates.formatRange(new Date(from), new Date(readAt))}, up to ${readAt.slice(11, 16)} UTC.`,
    `${counted} of ${registered} ${registered === 1 ? "loop" : "loops"} counted, inactive ones included.`,
    "Quiet checks sent nothing; wakes withheld are among them.",
  ];
  if (counts.activityPartial || counts.resetsPartial) notes.push("+ means at least: some history is missing.");
  return notes.join(" ");
}

function renderDeviceActivity() {
  const root = document.querySelector("[data-device-activity]");
  if (!root) return;
  const { doc } = deviceActivity;
  root.replaceChildren();
  root.hidden = !doc?.counts || !["silent", "sent", "resets"].some((key) => doc.counts[key]);
  if (root.hidden) return;
  const list = el("ul", "activity-row");
  for (const [key, one, many] of [
    ["sent", "message sent", "messages sent"], ["withheld", "wake withheld", "wakes withheld"],
    ["silent", "quiet check", "quiet checks"], ["resets", "session reset", "session resets"],
  ]) {
    const n = doc.counts[key];
    const partial = key === "resets" ? doc.counts.resetsPartial : doc.counts.activityPartial;
    const item = el("li");
    item.append(el("b", "", n.toLocaleString("en-US") + (partial ? "+" : "")), " " + (n === 1 && !partial ? one : many));
    list.append(item);
  }
  const [about, pop] = awayNote("About the last 7 days", deviceActivityNote(doc));
  about.id = "device-activity-about";
  const period = el("span", "activity-period", "Last 7 days ");
  period.append(about, pop);
  root.append(period, list);
}

function clearDeviceActivity() {
  deviceActivity.read?.abort();
  Object.assign(deviceActivity, { doc: null, next: 0, read: null });
  renderDeviceActivity();
}

function syncDeviceActivity() {
  if (!localActivity()) {
    clearDeviceActivity();
    return;
  }
  renderDeviceActivity();
  if (!deviceActivity.read && Date.now() >= deviceActivity.next) readDeviceActivity();
}

async function boundedReport(response, limit) {
  const reader = response.body.getReader();
  const bytes = new Uint8Array(limit);
  let size = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    if (size + value.length > bytes.length) {
      await reader.cancel();
      throw new Error();
    }
    bytes.set(value, size);
    size += value.length;
  }
  return JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(bytes.subarray(0, size)));
}

async function readDeviceActivity() {
  const controller = new AbortController();
  deviceActivity.read = controller;
  const timer = setTimeout(() => controller.abort(), 25000);
  let doc = null;
  try {
    const response = await fetch(new URL("activity", api), {
      credentials: "same-origin", cache: "no-store", signal: controller.signal, redirect: "error",
    });
    if (response.ok) {
      const body = await boundedReport(response, 512);
      if (validDeviceActivity(body)) doc = body;
    }
  } catch {} finally {
    clearTimeout(timer);
  }
  if (deviceActivity.read !== controller) return;
  Object.assign(deviceActivity, { doc, next: Date.now() + (doc ? 600000 : 60000), read: null });
  renderDeviceActivity();
}

const savedPRStates = new Map([
  ["not_recorded", "No pull request recorded for this loop."],
  ["unavailable", "The saved pull request could not be read."],
  ["cleared", "Tracking was cleared."],
  ["tracked", "Tracking started. No checks saved yet."],
  ["pending", "A capture is pending."],
  ["cached", "From the last saved capture. GitHub was not contacted."],
  ["historical", "Only earlier captures are available."],
]);

function diagnosticCount(value) {
  if (typeof value !== "string" || !/^(0|[1-9]\d{0,2}(,\d{3}){0,6})$/.test(value)) return null;
  const count = BigInt(value.replaceAll(",", ""));
  return count <= 9223372036854775807n ? count : null;
}

function validContextDays(usage, readAt) {
  const { days } = usage;
  if (days === undefined) return true;
  if (!Array.isArray(days) || days.length > 7) return false;
  if (!days.length) return true;
  if (usage.context === "Unavailable") return false;
  const date = new Date(readAt);
  const labels = [];
  for (let i = 0; i < 7; i++) {
    const [weekday, , month] = date.toUTCString().split(" ");
    labels.unshift(weekday.slice(0, 3) + " " + date.getUTCDate() + " " + month);
    date.setUTCDate(date.getUTCDate() - 1);
  }
  let next = 0;
  for (const row of days) {
    const index = labels.indexOf(row?.day, next);
    if (index < 0) return false;
    next = index + 1;
    const estimate = Object.hasOwn(row, "estimated");
    if (Object.keys(row).length !== (estimate ? 6 : 5) || (estimate && typeof row.estimated !== "boolean")) return false;
    const values = [row.lowest, row.highest, row.last, row.window].map(diagnosticCount);
    if (values.includes(null)) return false;
    const [low, high, last, windowSize] = values;
    if (low > last || last > high || windowSize === 0n) return false;
  }
  return true;
}

const withheldLabels = {
  idle_unchanged: "Idle and unchanged",
  idle: "Session idle",
  child_busy: "Lanes working",
  child_input: "Lane waiting for an answer",
  child_error: "Lane failed",
  child_unverified: "Lane status unknown",
  limit_wait: "Waiting for a limit to reset",
  limit_no_fallback: "Limit reached with no confirmed fallback",
  network_down: "Network unavailable",
  nudge_held: "Nudge held because the turn appeared stuck",
  retrying: "Provider retrying",
  input: "Waiting for a person",
  other: "Other reasons",
};

const sentLabels = {
  wake: "Wakes",
  nudge: "Nudges",
  reprompt: "Re-prompts",
  turn_retry: "Retries",
  handoff: "Handoffs",
  switch_back: "Switches back",
};

function validActivityBreakdown(usage) {
  if (!Object.hasOwn(usage, "breakdown")) return true;
  const { breakdown } = usage;
  if (!breakdown || Object.keys(breakdown).length !== 2) return false;
  const { withheld, sent } = breakdown;
  const order = Object.keys(sentLabels);
  if (!Array.isArray(withheld) || withheld.length > 7 || !Array.isArray(sent) || sent.length > order.length) return false;
  if (!withheld.length && !sent.length) return false;
  const prefix = usage.silent.startsWith("At least ") ? "At least " : "";
  const totals = [usage.silent, usage.withheld, usage.sent].map((value) =>
    value.startsWith(prefix) ? diagnosticCount(value.slice(prefix.length)) : null);
  if (totals.includes(null) || totals[1] > totals[0]) return false;

  for (const [rows, labels, total] of [[withheld, withheldLabels, totals[1]], [sent, sentLabels, totals[2]]]) {
    const seen = new Set();
    let sum = 0n;
    let previous;
    for (const row of rows) {
      const kind = row?.kind;
      if (typeof kind !== "string" || !Object.hasOwn(labels, kind) || seen.has(kind) || Object.keys(row).length !== 2) return false;
      const count = diagnosticCount(row.count);
      if (!count) return false;
      if (rows === sent) {
        if (previous && order.indexOf(kind) <= order.indexOf(previous.kind)) return false;
      } else if (kind !== "other") {
        if (seen.size >= 6 || seen.has("other")) return false;
        if (previous && (count > previous.count || (count === previous.count && kind < previous.kind))) return false;
      }
      previous = { kind, count };
      seen.add(kind);
      sum += count;
    }
    if (sum !== total) return false;
  }
  return true;
}

function validLoopDiagnostics(doc, key) {
  const text = (value, min = 1) => typeof value === "string" && value.length >= min && value.length <= 256;
  const time = (value) => text(value) && Number.isFinite(Date.parse(value));
  const capture = (item) => time(item?.finishedAt) && ["fresh", "stale", "unknown"].includes(item.freshness)
    && text(item.head, 0) && /^([a-f0-9]{12})?$/i.test(item.head) && text(item.checks) && text(item.reviews);
  const pr = doc?.pr;
  const usage = doc?.usage;
  if (!savedPRStates.has(pr?.state) || !Array.isArray(pr.historical) || !pr.historical.every(capture)) return false;
  const unbound = ["not_recorded", "unavailable", "cleared"].includes(pr.state);
  const history = pr.historical.length;
  if (pr.state === "historical") {
    if (history < 1 || history > 2) return false;
  } else if (history > (["cached", "pending"].includes(pr.state) ? 1 : 0)) return false;
  return doc?.schemaVersion === 2 && doc.loop === key && time(doc.readAt)
    && ["period", "silent", "withheld", "sent", "context"].every((name) => text(usage?.[name]))
    && text(usage.history, 0) && validContextDays(usage, doc.readAt) && validActivityBreakdown(usage)
    && text(pr.repo, 0) && pr.repo.length <= 201 && text(pr.number, 0)
    && (unbound
      ? !pr.repo && !pr.number
      : /^[\w.-]+\/[\w.-]+$/.test(pr.repo) && /^[1-9]\d{0,18}$/.test(pr.number))
    && (pr.state === "cached" ? capture(pr.latest) && pr.latest.freshness === "fresh" : pr.latest === undefined);
}

function renderContextDays(result, days) {
  const region = el("div", "diagnostic-days");
  region.id = "loop-context-days";
  region.tabIndex = 0;
  region.setAttribute("role", "region");
  region.setAttribute("aria-label", "Daily context readings");
  const table = el("table");
  table.setAttribute("role", "table");
  table.append(el("caption", "", "Daily readings in tokens"));
  const headings = table.createTHead().insertRow();
  table.tHead.setAttribute("role", "rowgroup");
  headings.setAttribute("role", "row");
  const labels = ["Low", "High", "Last", "Window"];
  for (const label of ["Day (UTC)", ...labels]) {
    const heading = el("th", "", label);
    heading.setAttribute("role", "columnheader");
    heading.scope = "col";
    headings.append(heading);
  }
  const body = table.createTBody();
  body.setAttribute("role", "rowgroup");
  for (const day of days) {
    const row = body.insertRow();
    row.setAttribute("role", "row");
    const heading = el("th");
    heading.setAttribute("role", "rowheader");
    heading.scope = "row";
    heading.append(el("span", "", day.day), el("small", "", day.estimated ? "Estimated" : "Reported"));
    row.append(heading);
    for (const [i, value] of [day.lowest, day.highest, day.last, day.window].entries()) {
      const cell = row.insertCell();
      cell.setAttribute("role", "cell");
      cell.dataset.label = labels[i];
      cell.textContent = value;
    }
  }
  region.append(table);
  const estimate = days.some((day) => day.estimated) ? " Estimated days include at least one BB estimate." : "";
  result.append(region, el("p", "ld-meta-detail", "Window size is from the last reading of the day." + estimate));
  const fit = () => {
    if (!region.isConnected) return;
    region.classList.remove("stacked");
    if (table.scrollWidth > region.clientWidth) region.classList.add("stacked");
  };
  fit();
  document.fonts?.ready.then(fit);
  if ("ResizeObserver" in window) {
    let width = region.clientWidth;
    const observer = new ResizeObserver(() => {
      if (!region.isConnected) return observer.disconnect();
      if (width === region.clientWidth) return;
      width = region.clientWidth;
      fit();
    });
    observer.observe(region);
  }
}

function diagnosticCounts(rows) {
  const counts = el("dl", "diagnostic-counts");
  for (const [name, value] of rows) {
    const pair = el("div");
    pair.append(el("dt", "", name), el("dd", "", value));
    counts.append(pair);
  }
  return counts;
}

function renderActivityBreakdown(usage) {
  const details = el("details", "diagnostic-breakdown");
  const summary = el("summary", "", "Activity breakdown");
  summary.id = "loop-activity-breakdown";
  details.append(summary);
  function group(key, title, labels, note) {
    const rows = usage.breakdown[key];
    if (!rows.length) return;
    const prefix = usage[key].startsWith("At least ") ? "At least " : "";
    details.append(el("h5", "", title), diagnosticCounts(rows.map(({ kind, count }) => [labels[kind], prefix + count])));
    if (note) details.append(el("p", "ld-meta-detail", note));
  }
  group("withheld", "Why wakes were withheld", withheldLabels, "These wakes already count toward checks that sent nothing.");
  const retries = usage.breakdown.sent.some(({ kind }) => kind === "turn_retry");
  group("sent", "Messages by type", sentLabels, retries ? "Retries include queued re-prompts." : "");
  return details;
}

function renderLoopDiagnostics(result, { readAt, usage, pr }) {
  const stamp = (iso) => new Date(iso).toISOString().slice(0, 19).replace("T", " ") + " UTC";
  const note = (text) => el("p", "ld-meta-detail", text);
  const activity = [
    ["Checks that sent nothing", usage.silent],
    ["Wakes withheld", usage.withheld],
    ["Messages sent", usage.sent],
  ];
  result.replaceChildren(el("h4", "", "Activity"), note(usage.period));
  if (usage.history && activity.every(([, value]) => value === "Unavailable")) {
    result.append(el("p", "", usage.history));
  } else {
    result.append(diagnosticCounts(activity));
    if (usage.history) result.append(note(usage.history));
    if (usage.breakdown) result.append(renderActivityBreakdown(usage));
  }
  if (usage.context === "Unavailable") result.append(note("Context window unavailable."));
  else result.append(el("h4", "", "Context window"), el("p", "", usage.context));
  if (usage.days?.length) renderContextDays(result, usage.days);
  result.append(el("h4", "", "Saved pull request"));
  if (pr.repo) result.append(el("strong", "", pr.repo + " #" + pr.number));
  result.append(note(savedPRStates.get(pr.state)));
  function appendCapture(item, historical) {
    const row = el("div", "diagnostic-capture");
    const age = { fresh: "Fresh at read", stale: "Stale at read", unknown: "Age unknown" };
    const when = historical ? "Earlier capture" : "Captured";
    row.append(note(when + " · " + stamp(item.finishedAt)));
    row.append(note([item.head, age[item.freshness]].filter(Boolean).join(" · ")));
    row.append(el("p", "", item.checks), el("p", "", item.reviews));
    result.append(row);
  }
  if (pr.latest) appendCapture(pr.latest, false);
  for (const item of pr.historical) appendCapture(item, true);
  result.append(note("Read " + stamp(readAt)));
}

let diagnosticRead = null;

function clearLoopDiagnostics() {
  diagnosticRead?.abort();
  diagnosticRead = null;
  const root = document.querySelector("[data-loop-diagnostics]");
  if (!root) return;
  root.querySelector("[data-diagnostic-result]").replaceChildren();
  root.querySelector("[role=status]").textContent = "";
  root.querySelector("#loop-diagnostics-read").textContent = "Read diagnostics";
  root.querySelector("#loop-diagnostics-read").removeAttribute("aria-disabled");
  root.querySelector("#loop-diagnostics-hide").hidden = true;
}

function localDiagnosticKey(root) {
  if (!root?.isConnected || document.body.dataset.mode === "remote"
    || !["all", "controls", "off"].includes(document.body.dataset.changes)) return "";
  const key = root.closest(".loop-detail")?.dataset.key;
  const selected = new URL(location.href).searchParams.getAll("loop");
  return key && /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(key) && selected.length === 1 && selected[0] === key ? key : "";
}

function syncLoopDiagnostics(previous) {
  const root = document.querySelector("[data-loop-diagnostics]");
  const key = localDiagnosticKey(root);
  const shown = key && identifiersWanted();
  if (shown && previous?.dataset.loopDiagnostics === key && !previous.hidden && !previous.querySelector("[data-diagnostic-tools]").hidden) {
    root.replaceWith(previous);
    return;
  }
  if (!shown || previous) clearLoopDiagnostics();
  if (!root) return;
  root.hidden = !key;
  root.querySelector("[data-diagnostic-privacy]").hidden = Boolean(shown);
  root.querySelector("[data-diagnostic-tools]").hidden = !shown;
}

async function readLoopDiagnostics(root) {
  const key = localDiagnosticKey(root);
  if (!key || !identifiersWanted()) return syncLoopDiagnostics();
  if (diagnosticRead) return;
  const controller = new AbortController();
  diagnosticRead = controller;
  const button = root.querySelector("#loop-diagnostics-read");
  const result = root.querySelector("[data-diagnostic-result]");
  const status = root.querySelector("[role=status]");
  const current = () => diagnosticRead === controller && localDiagnosticKey(root) === key && identifiersWanted();
  button.setAttribute("aria-disabled", "true");
  root.querySelector("#loop-diagnostics-hide").hidden = false;
  status.classList.remove("visually-hidden");
  status.textContent = "Reading local records…";
  result.replaceChildren();
  let error = "Could not read diagnostics. Try again.";
  try {
    const response = await fetch(new URL("work/" + key + "/diagnostics?identifiers=1", api), {
      credentials: "same-origin", cache: "no-store", signal: controller.signal,
    });
    if (!response.ok) {
      if (response.status === 404) error = "This version of Looptender does not offer diagnostics.";
      if (response.status === 409) error = "The reader is busy or the loop changed. Reopen the loop and try again.";
      if (response.status === 403) error = "Reopen Studio on this device to read diagnostics.";
      throw new Error();
    }
    const doc = await boundedReport(response, 16384);
    if (!current() || !validLoopDiagnostics(doc, key)) throw new Error();
    renderLoopDiagnostics(result, doc);
    button.textContent = "Refresh diagnostics";
    status.textContent = "Diagnostics loaded.";
    status.classList.add("visually-hidden");
  } catch {
    if (current()) status.textContent = error;
  } finally {
    if (current()) {
      diagnosticRead = null;
      button.removeAttribute("aria-disabled");
    } else if (diagnosticRead === controller) {
      clearLoopDiagnostics();
      syncLoopDiagnostics();
    }
  }
}

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined && text !== null) node.textContent = String(text);
  return node;
}

function formatRelTime(iso, nowMs) {
  if (!iso) return "—";
  const ts = Date.parse(iso);
  if (!Number.isFinite(ts)) return "—";
  const diffSec = Math.round((ts - nowMs) / 1000);
  const abs = Math.abs(diffSec);
  let span;
  if (abs < 60) span = `${abs}s`;
  else if (abs < 3600) span = `${Math.round(abs / 60)}m`;
  else if (abs < 86400) span = `${Math.round(abs / 3600)}h`;
  else span = `${Math.round(abs / 86400)}d`;
  return diffSec >= 0 ? `in ${span}` : `${span} ago`;
}

function formatBytesJS(bytes) {
  const n = Number(bytes);
  if (!Number.isFinite(n) || n <= 0) return "";
  if (n >= 1e12) return `${(n / 1e12).toFixed(1)} TB`;
  if (n >= 1e9) return `${(n / 1e9).toFixed(1)} GB`;
  if (n >= 1e6) return `${Math.round(n / 1e6)} MB`;
  if (n >= 1e3) return `${Math.round(n / 1e3)} KB`;
  return `${n} B`;
}

function openStudioActionReview(config) {
  if (document.body.dataset.mode === "remote") return;
  review.scope = "proposal";
  review.key = config.key || "";
  review.action = config.action || "";
  review.loop = config.target || "";
  review.title = config.title || "Review";
  review.payload = null;
  review.preparePath = config.preparePath;
  review.confirmPath = config.confirmPath;
  review.prepareBody = config.prepareBody;
  review.confirmBody = config.confirmBody;
  review.presenceNote = config.presenceNote || "";
  review.changeSummary = config.changeSummary || "";
  review.onConfirmed = config.onConfirmed || null;
  review.onConflict = config.onConflict || null;
  review.focusCancel = Boolean(config.focusCancel);
  review.titlePrefix = "";
  review.dialog.showModal();
  if (review.focusCancel) {
    const cancel = document.getElementById("review-cancel");
    if (cancel) cancel.focus();
  }
  prepare();
}

function scheduleStateMeta(state) {
  switch (state) {
    case "enabled":
      return { label: "Enabled", cls: "good" };
    case "running":
      return { label: "Running", cls: "good" };
    case "held":
      return { label: "Held", cls: "warn" };
    case "revision_changed":
      return { label: "Revision changed", cls: "attn" };
    default:
      return { label: "Disabled", cls: "muted" };
  }
}

const scheduleCronDays = {
  "*": "Daily",
  "1-5": "Weekdays",
  "0,6": "Weekends",
  "6,0": "Weekends",
  0: "Sundays",
  7: "Sundays",
  1: "Mondays",
  2: "Tuesdays",
  3: "Wednesdays",
  4: "Thursdays",
  5: "Fridays",
  6: "Saturdays",
};

const notifyEventLabels = {
  alerts: "Alerts",
  all: "All notices",
  await_user: "Waiting for you",
  limit: "Usage limit",
};

function notifyEventLabel(id, kinds) {
  if (Object.hasOwn(notifyEventLabels, id)) return notifyEventLabels[id];
  const kind = kinds.find((k) => k.kind === id);
  if (kind && kind.label) return kind.label;
  const words = String(id).replace(/_/g, " ");
  return words.charAt(0).toUpperCase() + words.slice(1);
}

function scheduleCadenceWords(trig) {
  if (!trig.cron) return trig.every ? `Every ${trig.every}` : "";
  const f = String(trig.cron).trim().split(/\s+/);
  if (f.length !== 5 || f[2] !== "*" || f[3] !== "*") return "";
  if (!/^\d{1,2}$/.test(f[0]) || !/^\d{1,2}$/.test(f[1])) return "";
  const minute = Number(f[0]);
  const hour = Number(f[1]);
  const days = Object.hasOwn(scheduleCronDays, f[4]) ? scheduleCronDays[f[4]] : "";
  if (!days || minute > 59 || hour > 23) return "";
  const pad = (n) => String(n).padStart(2, "0");
  return `${days} ${pad(hour)}:${pad(minute)}${trig.timezone ? ` ${trig.timezone}` : ""}`;
}

function scheduleRunClass(state) {
  if (state === "succeeded" || state === "reconciled") return "good";
  if (state === "failed" || state === "unknown" || state === "held") return "warn";
  return "muted";
}

function scheduleFact(label, valueNode) {
  const wrap = document.createElement("div");
  wrap.append(el("dt", "", label));
  const dd = document.createElement("dd");
  if (typeof valueNode === "string") dd.textContent = valueNode;
  else dd.append(valueNode);
  wrap.append(dd);
  return wrap;
}

function renderSchedules(doc, canEdit, heldFor = 0) {
  const root = document.querySelector("[data-schedules-root]");
  if (!root) return;
  const sub = document.querySelector("[data-schedules-sub]");
  const nowMs = (Date.parse(doc.readAt) || Date.now()) + heldFor;
  const caps = doc.caps || {};
  if (sub && caps.maxPerDay) {
    sub.textContent = `${caps.maxConcurrent || 1} at a time · ${caps.minSpacingMinutes || 15}m spacing · ${caps.maxPerDay}/day`;
  }

  const meta = el("div", "schedules-meta");
  meta.dataset.schedulesMeta = "";
  const execChip = el("span", "chip");
  if (doc.executor === "recent") {
    execChip.classList.add("good");
    execChip.textContent = "Executor seen recently";
  } else if (doc.executor === "not_running") {
    execChip.classList.add("warn");
    execChip.textContent = "Executor not running";
  } else {
    execChip.classList.add("muted");
    execChip.textContent = "Executor never ran";
  }
  meta.append(execChip);
  if (doc.lastPass) {
    meta.append(el("span", "muted", `Last check ${formatRelTime(doc.lastPass, nowMs)}`));
  }
  if (caps.runningOnDevice) {
    meta.append(el("span", "chip good", "Run active on device"));
  }
  if (doc.identifiers) {
    meta.append(el("span", "chip", "Identifiers shown"));
  }

  const items = Array.isArray(doc.schedules) ? doc.schedules : [];
  if (items.length === 0) {
    root.replaceChildren(
      meta,
      el("p", "calm-line", "No owned schedules configured on the computer running Looptender."),
    );
    return;
  }

  const list = el("ul", "schedules-list");
  list.dataset.schedulesList = "";
  for (const item of items) {
    const sm = scheduleStateMeta(item.state);
    const li = el("li", "schedule-row");
    li.dataset.scheduleId = item.id;
    li.dataset.state = sm.cls;

    const head = el("div", "schedule-head");
    const title = el("div", "schedule-title");
    title.append(el("span", "schedule-name", item.name || item.id));
    title.append(el("code", "schedule-id", item.id));
    title.append(el("span", `chip ${sm.cls}`, sm.label));
    if (item.caps && item.caps.atDailyCap) {
      title.append(el("span", "chip warn", "Daily cap reached"));
    }
    head.append(title);

    const actions = el("div", "schedule-actions");
    actions.dataset.scheduleActions = "";
    const can = Array.isArray(item.can) ? item.can : [];
    if (canEdit) {
      if (can.includes("enable")) {
        const btn = el(
          "button",
          "btn primary small",
          item.revisionChanged ? "Enable new revision…" : "Enable…",
        );
        btn.type = "button";
        btn.dataset.scheduleAction = "enable";
        btn.dataset.scheduleId = item.id;
        btn.addEventListener("click", () => {
          openScheduleEnableReview(item.id, item.name || item.id, item.currentRevision || item.revision || "");
        });
        actions.append(btn);
      }
      if (can.includes("disable")) {
        const btn = el("button", "btn small", "Disable…");
        btn.type = "button";
        btn.dataset.scheduleAction = "disable";
        btn.dataset.scheduleId = item.id;
        btn.addEventListener("click", () => {
          openStudioActionReview({
            key: item.id,
            action: "disable",
            target: item.name || item.id,
            title: `Disable schedule "${item.name || item.id}"`,
            preparePath: "schedules/prepare",
            confirmPath: "schedules/confirm",
            prepareBody: { action: "disable", id: item.id },
            confirmBody: { action: "disable", id: item.id },
            onConfirmed: () => loadSchedules(),
          });
        });
        actions.append(btn);
      }
    }
    head.append(actions);
    li.append(head);

    const facts = el("dl", "schedule-facts");
    const trig = item.trigger || {};
    const cadence = scheduleCadenceWords(trig);
    if (cadence) {
      const words = el("span", "", cadence);
      words.title = trig.summary || trig.cron || trig.every || "";
      facts.append(scheduleFact("Cadence", words));
    } else {
      facts.append(
        scheduleFact("Cadence", el("code", "", trig.summary || trig.cron || trig.every || "—")),
      );
    }

    let nextText = "—";
    if (item.nextRunAt) {
      nextText = formatRelTime(item.nextRunAt, nowMs);
    } else if (item.nextRunBasis === "disabled") {
      nextText = "Disabled";
    } else if (item.nextRunBasis === "held") {
      nextText = "Held";
    } else if (item.nextRunBasis === "revision_changed") {
      nextText = "Review revision";
    }
    facts.append(scheduleFact("Next run", nextText));

    const lastNode = document.createDocumentFragment();
    if (item.lastRun) {
      const st = String(item.lastRun.state || "").replace(/_/g, " ");
      lastNode.append(el("span", scheduleRunClass(item.lastRun.state), st || "unknown"));
      const ts = item.lastRun.endedAt || item.lastRun.recordedAt;
      if (ts) {
        lastNode.append(document.createTextNode(" · "));
        lastNode.append(el("span", "muted", formatRelTime(ts, nowMs)));
      }
    } else {
      lastNode.append(el("span", "muted", "No runs yet"));
    }
    facts.append(scheduleFact("Last run", lastNode));

    const tgt = item.target || {};
    const targetParts = [tgt.providerName || tgt.provider, tgt.model, tgt.effort].filter(Boolean);
    const targetNode = document.createDocumentFragment();
    if (targetParts.length === 0) targetNode.append(document.createTextNode("—"));
    targetParts.forEach((part, i) => {
      if (i) targetNode.append(document.createTextNode(" "));
      targetNode.append(el("span", "nowrap", i ? `· ${part}` : part));
    });
    if (tgt.loop) {
      targetNode.append(document.createTextNode(" "));
      targetNode.append(el("span", "muted nowrap", `· ${tgt.loop}`));
    }
    if (tgt.route) {
      targetNode.append(document.createTextNode(" "));
      const route = el("span", "nowrap", "· ");
      route.append(el("code", "schedule-route", tgt.route));
      targetNode.append(route);
    }
    facts.append(scheduleFact("Target", targetNode));

    const itemCaps = item.caps || {};
    const runs = itemCaps.runsLast24h ?? 0;
    facts.append(scheduleFact("Today", `${runs} ${runs === 1 ? "run" : "runs"}`));
    li.append(facts);

    if (tgt.workdir || tgt.promptFile) {
      const idLine = el("p", "schedule-ident-paths");
      if (tgt.workdir) {
        idLine.append(el("span", "muted", "Workdir: "));
        idLine.append(el("code", "", tgt.workdir));
      }
      if (tgt.workdir && tgt.promptFile) {
        idLine.append(document.createTextNode(" · "));
      }
      if (tgt.promptFile) {
        idLine.append(el("span", "muted", "Prompt: "));
        idLine.append(el("code", "", tgt.promptFile));
      }
      li.append(idLine);
    }

    if (item.hold) {
      const holdP = el("p", "schedule-hold");
      holdP.setAttribute("role", "status");
      holdP.append(el("strong", "", "Held: "));
      holdP.append(document.createTextNode(item.hold.reason || "Occurrence held."));
      if (item.hold.action) {
        holdP.append(document.createTextNode(" "));
        holdP.append(el("span", "muted", item.hold.action));
      }
      li.append(holdP);
    }

    if (item.definitionError) {
      const errP = el("p", "schedule-hold");
      errP.setAttribute("role", "alert");
      errP.append(el("strong", "", "Definition error: "));
      errP.append(document.createTextNode(item.definitionError));
      li.append(errP);
    }

    list.append(li);
  }

  const children = [meta, list];
  if (items.length > 1) {
    const filters = el("div", "filters schedule-filters");
    filters.setAttribute("role", "group");
    filters.setAttribute("aria-label", "Filter schedules");
    const problems = items.map((item) => Boolean(item.definitionError || item.state === "held" ||
      item.state === "revision_changed" || scheduleRunClass(item.lastRun?.state) === "warn" || item.caps?.atDailyCap));
    const selections = [
      ["All", items.map(() => true)],
      ["Needs attention", problems],
      ["Disabled", items.map((item) => item.state === "disabled")],
    ];
    const previous = root.querySelector(".schedule-filters [aria-pressed=true]")?.dataset.filter;
    for (const [label, matches] of selections) {
      const count = matches.filter(Boolean).length;
      if (!count) continue;
      const button = el("button", "chip", label + " " + count);
      button.type = "button";
      button.dataset.filter = label;
      button.onclick = () => {
        for (const child of filters.children) {
          child.setAttribute("aria-pressed", String(child === button));
          child.classList.toggle("info", child === button);
        }
        Array.from(list.children).forEach((row, i) => { row.hidden = !matches[i]; });
      };
      filters.append(button);
    }
    if (filters.childElementCount > 1) {
      const selected = Array.from(filters.children).find(button => button.dataset.filter === previous);
      (selected || filters.firstElementChild).click();
      children.splice(1, 0, filters);
    }
  }
  if (doc.omitted > 0) {
    children.push(el("p", "footnote", `+${doc.omitted} more schedules omitted.`));
  }
  root.replaceChildren(...children);
}

const schedAdd = { options: null, preview: null, seq: 0, session: 0, request: 0, pending: false, route: "", saved: null, probe: 0, offered: false };
const schedAddDraftKey = "looptender-add-schedule";
const schedAddOther = workNewOther;
const schedAddFields = ["name", "prompt", "workdir", "route", "trigger", "timezone", "missed", "timeout"];
const schedAddText = ["name", "prompt", "folder", "repeat", "day", "time", "hours", "cron", "zone", "missed", "timeout", "anchor", "file"];
const schedAddOutcomes = new Set(["done", "refused", "review_again", "failed", "uncertain"]);
const schedAddConfirmWait = 60000;
const schedAddMissedWords = {
  coalesce: { option: "Run the latest one, late", chosen: "Runs the latest missed one" },
  skip: { option: "Skip them", chosen: "Skips missed runs" },
};

function schedAddEl(name) {
  return document.getElementById(`sched-add-${name}`);
}

function schedAddCurrent(session, request) {
  return Boolean(schedAddEl("dialog")?.open) && session === schedAdd.session && request === schedAdd.request;
}

function schedAddShowStep(step) {
  for (const name of ["form", "review", "result", "stopped"]) schedAddEl(name).hidden = name !== step;
  schedAddEl("dialog").setAttribute("aria-labelledby", step === "form" ? "sched-add-title" : `sched-add-${step}-title`);
}

function schedAddCommand(command) {
  const wrap = el("div", "sched-add-command");
  const button = el("button", "btn small", "Copy command");
  button.type = "button";
  const status = el("span", "visually-hidden");
  status.setAttribute("role", "status");
  button.addEventListener("click", async () => {
    const copied = await copyText(command);
    button.textContent = copied ? "Copied" : "Copy command";
    status.textContent = copied ? "Command copied. Run it in your own terminal." : "Could not copy the command.";
  });
  wrap.append(el("code", "", command), button, status);
  return wrap;
}

function schedAddExecutorParts(executor, withText) {
  const parts = [];
  if (withText) parts.push(el("p", "", executor.text));
  if (executor.lastPass) parts.push(el("p", "muted", `Last seen ${new Date(executor.lastPass).toLocaleString()}.`));
  parts.push(schedAddCommand(executor.command));
  return parts;
}

function schedAddShowExecutor(place, executor, withText) {
  const box = document.querySelector(`${place} [data-sched-add-executor]`);
  if (!box) return;
  const show = Boolean(executor && executor.state !== "recent");
  box.hidden = !show;
  box.replaceChildren(...(show ? schedAddExecutorParts(executor, withText) : []));
}

function schedAddBrowserZone() {
  let zone = "";
  try {
    zone = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  } catch {}
  return zone.includes("/") ? zone : "UTC";
}

function schedAddZoneOffset(zone, at) {
  const parts = new Intl.DateTimeFormat("en", { timeZone: zone, timeZoneName: "longOffset" }).formatToParts(at);
  return parts.find((part) => part.type === "timeZoneName")?.value || "";
}

function schedAddClockChanges(zone) {
  try {
    const year = new Date().getFullYear();
    return schedAddZoneOffset(zone, new Date(Date.UTC(year, 0, 1))) !== schedAddZoneOffset(zone, new Date(Date.UTC(year, 6, 1)));
  } catch {
    return false;
  }
}

function schedAddInZone(value, zone) {
  const shape = { weekday: "short", day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZoneName: "short" };
  try {
    return new Date(value).toLocaleString([], { ...shape, timeZone: zone });
  } catch {
    return new Date(value).toLocaleString([], { ...shape, timeZone: "UTC" });
  }
}

function schedAddSource() {
  return document.querySelector("#sched-add-form input[name=source]:checked")?.value === "file" ? "file" : "typed";
}

function schedAddMinutes(duration) {
  const found = /^(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?$/.exec(String(duration || ""));
  return found ? Number(found[1] || 0) * 60 + Number(found[2] || 0) : 0;
}

function schedAddTrigger() {
  const repeat = schedAddEl("repeat").value;
  if (repeat === "hours") {
    const trigger = { kind: "every", every: `${schedAddEl("hours").value.trim()}h` };
    const anchor = schedAddEl("anchor").value;
    if (anchor) trigger.anchor = new Date(anchor).toISOString().replace(/\.\d+Z$/, "Z");
    return trigger;
  }
  const timezone = schedAddEl("zone").value.trim();
  if (repeat === "cron") return { kind: "cron", cron: schedAddEl("cron").value.trim(), timezone };
  const [hour, minute] = schedAddEl("time").value.split(":").map(Number);
  const days = { daily: "*", weekdays: "1-5", weekly: schedAddEl("day").value }[repeat];
  return { kind: "cron", cron: `${minute} ${hour} * * ${days}`, timezone };
}

function schedAddTriggerWords(trigger) {
  if (trigger.kind === "every") {
    const whole = /^(\d+)h(?:0m)?(?:0s)?$/.exec(trigger.every || "");
    if (!whole) return `Every ${trigger.every}`;
    return whole[1] === "1" ? "Every hour" : `Every ${whole[1]} hours`;
  }
  const known = scheduleCadenceWords({ cron: trigger.cron });
  const zone = trigger.timezone === "UTC" ? "UTC" : `${trigger.timezone} time`;
  if (!known) return `Cron ${trigger.cron}, ${zone}`;
  const time = known.slice(-5);
  const days = { "*": "Every day", "1-5": "Monday to Friday", "0,6": "Every Saturday and Sunday", "6,0": "Every Saturday and Sunday" }[trigger.cron.split(/\s+/)[4]];
  return `${days || `Every ${known.slice(0, -7)}`} at ${time}, ${zone}`;
}

function schedAddRenderTiming() {
  const repeat = schedAddEl("repeat").value;
  for (const field of document.querySelectorAll("#sched-add-form [data-sched-add-for]")) {
    field.hidden = !field.dataset.schedAddFor.split(" ").includes(repeat);
  }
  const words = schedAddEl("words");
  const anchor = schedAddEl("anchor").value;
  const zone = schedAddBrowserZone();
  schedAddEl("anchor-hint").textContent = `In ${zone} time. Runs are counted from here; blank counts from your review.`;
  if (repeat === "hours") {
    const hours = schedAddEl("hours").value;
    const from = anchor ? `counted from ${schedAddInZone(anchor, zone)} (${zone})` : "counted from your review";
    words.textContent = /^[1-9]\d*$/.test(hours) ? `${schedAddTriggerWords({ kind: "every", every: `${hours}h` })}, ${from}.` : "";
    return;
  }
  const trigger = schedAddTrigger();
  if (!trigger.timezone || (repeat === "cron" ? !trigger.cron : !schedAddEl("time").value)) {
    words.textContent = "";
    return;
  }
  const parts = [`${schedAddTriggerWords(trigger)}.`];
  if (repeat === "cron") parts.push("The review shows the next runs.");
  else if (schedAddClockChanges(trigger.timezone)) parts.push("Keeps this local time when the clocks change.");
  words.textContent = parts.join(" ");
}

function schedAddRenderChosen() {
  const missed = schedAddMissedWords[schedAddEl("missed").value]?.chosen;
  const minutes = schedAddEl("timeout").value;
  const parts = [missed, minutes ? `Stops after ${minutes} min` : "", schedAddSource() === "file" ? "Prompt from a file" : "Typed prompt"];
  if (schedAddEl("repeat").value === "hours") parts.push(schedAddEl("anchor").value ? "Start time set" : "Starts from your review");
  schedAddEl("chosen").textContent = parts.filter(Boolean).join(" · ");
}

function schedAddRenderPrompt() {
  const file = schedAddSource() === "file";
  schedAddEl("prompt").hidden = file;
  schedAddEl("prompt-from").hidden = !file;
  schedAddEl("file").hidden = !file;
  schedAddEl("file-hint").hidden = !file;
}

function schedAddRenderFolder() {
  const pick = schedAddEl("folder-pick");
  const other = pick.hidden || pick.value === schedAddOther;
  schedAddEl("folder").hidden = !other;
  schedAddEl("folder-hint").textContent = other ? "An existing folder on this device, as a full path." : pick.value;
}

function schedAddRenderRoute() {
  const route = schedAdd.options?.routes.find((r) => r.id === schedAddEl("route").value);
  schedAddEl("route-hint").textContent = route
    ? [route.providerName, route.model, route.effort, route.account].filter(Boolean).join(" · ")
    : "";
}

function schedAddRender() {
  schedAddRenderTiming();
  schedAddRenderPrompt();
  schedAddRenderFolder();
  schedAddRenderRoute();
  schedAddRenderChosen();
}

function schedAddInputs(field) {
  switch (field) {
    case "prompt":
      return [schedAddEl(schedAddSource() === "file" ? "file" : "prompt")];
    case "workdir":
      return [schedAddEl("folder").hidden ? schedAddEl("folder-pick") : schedAddEl("folder")];
    case "trigger":
      return [schedAddEl({ hours: "hours", cron: "cron" }[schedAddEl("repeat").value] || "time")];
    case "timezone":
      return [schedAddEl("zone")];
    default:
      return [schedAddEl(field)];
  }
}

function schedAddNote(field) {
  return schedAddEl(field === "prompt" && schedAddSource() === "file" ? "file-error" : `${field}-error`);
}

function schedAddClear() {
  for (const note of document.querySelectorAll("#sched-add-form .work-new-field-error")) note.textContent = "";
  for (const input of document.querySelectorAll("#sched-add-form [aria-invalid]")) input.removeAttribute("aria-invalid");
  workNewSetError(schedAddEl("error"), null);
}

function schedAddShowProblem(result, atField) {
  schedAddShowStep("form");
  schedAddClear();
  if (atField && schedAddFields.includes(result.field)) {
    schedAddNote(result.field).textContent = formatResultText(result);
    const inputs = schedAddInputs(result.field);
    const more = schedAddEl("more");
    if (more.contains(inputs[0])) more.open = true;
    for (const input of inputs) input.setAttribute("aria-invalid", "true");
    inputs[0].focus();
    return;
  }
  workNewSetError(schedAddEl("error"), result);
  schedAddEl("prepare").focus();
  schedAddEl("error").scrollIntoView({ block: "nearest" });
}

function schedAddStoredDraft() {
  try {
    const saved = JSON.parse(sessionStorage.getItem(schedAddDraftKey) || "null");
    return saved && typeof saved === "object" && !Array.isArray(saved) ? saved : null;
  } catch {
    return null;
  }
}

function schedAddForgetDraft() {
  try {
    sessionStorage.removeItem(schedAddDraftKey);
  } catch {}
}

function schedAddKeepDraft() {
  const draft = { source: schedAddSource(), route: schedAdd.route };
  for (const name of schedAddText) draft[name] = schedAddEl(name).value;
  if (schedAdd.options) draft.pick = schedAddEl("folder-pick").value === schedAddOther ? "" : schedAddEl("folder-pick").value;
  else draft.pick = schedAddStoredDraft()?.pick;
  try {
    sessionStorage.setItem(schedAddDraftKey, JSON.stringify(draft));
  } catch {}
}

function schedAddFillDraft() {
  const draft = schedAddStoredDraft();
  schedAddEl("form").reset();
  schedAddEl("missed").replaceChildren();
  schedAddEl("zone").value = schedAddBrowserZone();
  for (const name of schedAddText) {
    if (draft && typeof draft[name] === "string") schedAddEl(name).value = draft[name];
  }
  if (!schedAddEl("repeat").value) schedAddEl("repeat").value = "daily";
  if (!schedAddEl("day").value) schedAddEl("day").value = "1";
  for (const radio of document.querySelectorAll("#sched-add-form input[name=source]")) {
    radio.checked = radio.value === (draft?.source === "file" ? "file" : "typed");
  }
  schedAdd.route = typeof draft?.route === "string" ? draft.route : "";
  schedAddEl("draft").hidden = !draft;
  schedAddRender();
}

function schedAddRenderRoutes() {
  const pick = schedAddEl("route");
  const routes = schedAdd.options.routes;
  const kept = routes.some((r) => r.id === schedAdd.route);
  const gone = Boolean(schedAdd.route) && !kept;
  const nodes = routes.map((r) => workCoordOption(r.id, r.id));
  if (gone) {
    const prompt = workCoordOption("", "Your earlier choice is gone. Choose again");
    prompt.disabled = true;
    nodes.unshift(prompt);
  }
  pick.replaceChildren(...nodes);
  pick.value = kept ? schedAdd.route : gone ? "" : routes[0]?.id || "";
  for (const list of document.querySelectorAll("[data-sched-add-unavailable]")) {
    list.replaceChildren(
      ...schedAdd.options.unavailableRoutes.map((r) => {
        const li = el("li");
        li.append(el("strong", "", r.id), ` · ${r.reason}`);
        return li;
      }),
    );
    list.hidden = !schedAdd.options.unavailableRoutes.length;
  }
}

function schedAddRenderOptions() {
  const { folders, limits, executor } = schedAdd.options;
  const draft = schedAddStoredDraft();
  const pick = schedAddEl("folder-pick");
  const names = folders.map((f) => f.name);
  workNewFillSelect(
    pick,
    folders.map((f) => ({ value: f.path, label: names.filter((n) => n === f.name).length > 1 ? `${f.name} — ${f.path}` : f.name })),
    "Another folder…",
  );
  pick.selectedIndex = 0;
  if (draft && typeof draft.pick === "string") {
    pick.value = draft.pick && folders.some((f) => f.path === draft.pick) ? draft.pick : schedAddOther;
    if (draft.pick && pick.value === schedAddOther) schedAddEl("folder").value = draft.pick;
  }
  pick.hidden = !folders.length;
  schedAddEl("folder-label").htmlFor = folders.length ? "sched-add-folder-pick" : "sched-add-folder";
  const missed = schedAddEl("missed");
  missed.replaceChildren(...limits.missed.map((value) => workCoordOption(value, schedAddMissedWords[value]?.option || value)));
  missed.value = limits.missed.includes(draft?.missed) ? draft.missed : limits.defaultMissed;
  const timeout = schedAddEl("timeout");
  const least = schedAddMinutes(limits.minTimeout);
  const most = schedAddMinutes(limits.maxTimeout);
  timeout.min = least;
  timeout.max = most;
  if (!timeout.value) timeout.value = schedAddMinutes(limits.defaultTimeout);
  schedAddEl("timeout-hint").textContent = `From ${least} to ${most}.`;
  schedAddRenderRoutes();
  schedAddShowExecutor("#sched-add-form", executor, true);
  schedAddRender();
}

async function schedAddReadOptions() {
  try {
    const response = await fetch(new URL("schedules/add/options", api), { credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!response.ok) return { status: response.status, problem: (await readReply(response)).result };
    const doc = await response.json();
    const lists = [doc?.routes, doc?.unavailableRoutes, doc?.folders, doc?.limits?.missed];
    if (!lists.every(Array.isArray)) return { status: 200, problem: { outcome: "error", text: "Looptender gave no choices for a schedule." } };
    return { status: 200, options: doc };
  } catch {
    return { status: 0, problem: { outcome: "error", text: "Looptender did not answer." } };
  }
}

async function schedAddLoadOptions() {
  const seq = ++schedAdd.seq;
  const reply = await schedAddReadOptions();
  if (seq !== schedAdd.seq) return false;
  schedAdd.options = reply.options || null;
  const problem = reply.problem || reply.options.problem;
  if (!problem) {
    schedAddRenderOptions();
    return true;
  }
  if (schedAdd.options) schedAddRenderRoutes();
  else for (const list of document.querySelectorAll("[data-sched-add-unavailable]")) list.hidden = true;
  schedAddEl("stopped-text").textContent = formatResultText(problem);
  schedAddEl("stopped-routes").hidden = !["no_usable_route", "routes_unreadable"].includes(problem.code);
  if (problem.code !== "no_usable_route") document.querySelector("#sched-add-stopped [data-sched-add-unavailable]").hidden = true;
  schedAddShowExecutor("#sched-add-stopped", reply.options?.executor, true);
  schedAddShowStep("stopped");
  schedAddEl("stopped-title").focus();
  return false;
}

async function openScheduleAdd() {
  const dialog = schedAddEl("dialog");
  if (!dialog || schedAdd.pending) return;
  const session = ++schedAdd.session;
  schedAdd.request++;
  schedAdd.preview = null;
  schedAdd.saved = null;
  schedAdd.options = null;
  schedAddEl("more").open = false;
  schedAddEl("other-routes").open = false;
  schedAddEl("folder-pick").replaceChildren();
  schedAddEl("route").replaceChildren();
  schedAddShowExecutor("#sched-add-form", null, true);
  schedAddFillDraft();
  schedAddClear();
  schedAddShowStep("form");
  if (!schedAddEl("zones").childElementCount && typeof Intl.supportedValuesOf === "function") {
    schedAddEl("zones").replaceChildren(...["UTC", ...Intl.supportedValuesOf("timeZone").filter((z) => z !== "UTC")].map((z) => workCoordOption(z, z)));
  }
  schedAddEl("prepare").disabled = true;
  if (!dialog.open) dialog.showModal();
  schedAddEl("title").focus();
  const ready = await schedAddLoadOptions();
  if (ready && session === schedAdd.session) schedAddEl("prepare").disabled = false;
}

function schedAddPayload() {
  const pick = schedAddEl("folder-pick");
  const payload = {
    name: schedAddEl("name").value.trim(),
    route: schedAddEl("route").value,
    workdir: schedAddEl("folder").hidden ? pick.value : schedAddEl("folder").value,
    trigger: schedAddTrigger(),
    missed: schedAddEl("missed").value,
    timeout: `${schedAddEl("timeout").value}m`,
  };
  if (schedAddSource() === "file") payload.promptFile = schedAddEl("file").value;
  else payload.promptText = schedAddEl("prompt").value;
  return payload;
}

function schedAddPathProblem(path) {
  if (!path) return "Type the full path.";
  if (/^[\s\u0085]|[\s\u0085]$|[\r\n]/.test(path)) return "The full path must be on one line with no leading or trailing whitespace.";
  return path.startsWith("~") ? "Type the full path; ~ is not read here." : "";
}

function schedAddCheck() {
  const refuse = (field, text) => ({ outcome: "refused", field, text });
  const limits = schedAdd.options.limits;
  const repeat = schedAddEl("repeat").value;
  if (!schedAddEl("name").value.trim()) return refuse("name", "Give the schedule a name.");
  if (schedAddSource() === "file") {
    const why = schedAddPathProblem(schedAddEl("file").value);
    if (why) return refuse("prompt", why);
  } else {
    const text = schedAddEl("prompt").value;
    if (!text.trim()) return refuse("prompt", "Type what each run should do.");
    const bytes = workCoordBytes(text);
    if (bytes > limits.promptBytes) {
      return refuse("prompt", `The prompt is ${bytes.toLocaleString()} bytes; the most is ${limits.promptBytes.toLocaleString()}. Shorten it, or keep it in smaller files the prompt names.`);
    }
  }
  if (!schedAddEl("folder").hidden) {
    const why = schedAddPathProblem(schedAddEl("folder").value);
    if (why) return refuse("workdir", why);
  }
  if (!schedAddEl("route").value) return refuse("route", "Choose a route.");
  if (repeat === "hours") {
    if (!/^[1-9]\d*$/.test(schedAddEl("hours").value)) return refuse("trigger", "Give a whole number of hours, 1 or more.");
  } else {
    if (repeat === "cron" && !schedAddEl("cron").value.trim()) return refuse("trigger", "Type a cron expression, such as 0 9 * * 1-5.");
    if (repeat !== "cron" && !schedAddEl("time").value) return refuse("trigger", "Choose a time.");
    if (!schedAddEl("zone").value.trim()) return refuse("timezone", "Choose a time zone, such as Europe/Berlin or UTC.");
  }
  const minutes = schedAddEl("timeout").value;
  const least = schedAddMinutes(limits.minTimeout);
  const most = schedAddMinutes(limits.maxTimeout);
  if (!/^\d+$/.test(minutes) || Number(minutes) < least || Number(minutes) > most) {
    return refuse("timeout", `Give a whole number of minutes from ${least} to ${most}.`);
  }
  return null;
}

function schedAddFacts(list, facts) {
  list.replaceChildren(...facts.map(([label, value]) => scheduleFact(label, value)));
  list.hidden = !facts.length;
}

function schedAddRenderPreview(preview) {
  schedAdd.preview = preview;
  schedAddEl("review-title").textContent = preview.title || "Review schedule";
  const zone = preview.trigger.kind === "cron" ? preview.trigger.timezone : schedAddBrowserZone();
  const runs = el("ul", "sched-add-runs");
  runs.append(...(preview.nextRuns || []).map((at) => el("li", "", schedAddInZone(at, zone))));
  schedAddFacts(schedAddEl("review-facts"), [
    ["When", schedAddTriggerWords(preview.trigger)],
    [`Next, if enabled now (${zone})`, runs],
  ]);
  const caveats = Array.isArray(preview.caveats) ? preview.caveats : [];
  schedAddEl("review-lines").replaceChildren(
    ...preview.lines.map((line, i) => {
      const li = el("li");
      if (caveats.includes(i)) {
        li.dataset.caveat = "true";
        li.append(el("strong", "", "Caution: "));
      }
      li.append(line.map(formatPart).join(""));
      return li;
    }),
  );
  schedAddShowExecutor("#sched-add-review", preview.executor, false);
  const typed = preview.prompt.source === "typed";
  schedAddEl("review-prompt-title").textContent = typed ? "Prompt" : "Prompt file";
  schedAddEl("review-prompt").hidden = !typed;
  schedAddEl("review-prompt").textContent = typed ? preview.prompt.text : "";
  schedAddFacts(
    schedAddEl("review-file"),
    typed ? [] : [["Path", preview.prompt.file], ["Size", `${preview.prompt.bytes.toLocaleString()} bytes`], ["SHA-256", preview.prompt.sha256]],
  );
  schedAddEl("review-status").textContent = "";
  schedAddEl("confirm").textContent = preview.confirm || "Add disabled schedule";
  schedAddEl("confirm").disabled = false;
  schedAddEl("back").disabled = false;
  schedAddShowStep("review");
  schedAddEl("dialog").scrollTop = 0;
  schedAddEl("review-title").focus();
}

function schedAddValidPreview(preview) {
  return Boolean(
    preview && preview.form && /^sch_[0-9a-f]{12}$/.test(preview.id) && preview.enabled === false && preview.trigger && preview.prompt &&
      Array.isArray(preview.lines) && preview.lines.every(Array.isArray) && (preview.prompt.source === "file" || typeof preview.prompt.text === "string"),
  );
}

async function schedAddPrepare() {
  if (schedAdd.pending || !schedAdd.options) return;
  const session = schedAdd.session;
  const request = ++schedAdd.request;
  schedAdd.preview = null;
  schedAddClear();
  const local = schedAddCheck();
  if (local) {
    schedAddShowProblem(local, true);
    return;
  }
  const payload = schedAddPayload();
  const button = schedAddEl("prepare");
  button.disabled = true;
  try {
    const infoResponse = await fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
    const info = infoResponse.ok ? await infoResponse.json() : null;
    let result = info ? null : (await readReply(infoResponse)).result;
    if (info && (info.person !== true || info.changes !== "all" || !info.form)) {
      result = { outcome: "refused", text: info.nonPersonReason || "Only a person's local Studio session with changes enabled can add a schedule." };
    }
    if (!result) {
      const reply = await post("schedules/add/prepare", payload, info.form);
      if (!schedAddCurrent(session, request)) return;
      if (schedAddValidPreview(reply.preview)) {
        schedAddRenderPreview(reply.preview);
        return;
      }
      result = reply.result || { outcome: "error", text: "Looptender gave no review. No schedule was added." };
      if (result.code === "route_unavailable" && !(await schedAddLoadOptions())) return;
    }
    if (schedAddCurrent(session, request)) schedAddShowProblem(result, true);
  } catch {
    if (schedAddCurrent(session, request)) schedAddShowProblem({ outcome: "error", text: "Looptender did not answer. No schedule was added." }, false);
  } finally {
    if (session === schedAdd.session && request === schedAdd.request) button.disabled = !schedAdd.options;
  }
}

function schedAddValidResult(data, id) {
  const r = data && data.schemaVersion === 2 ? data.result : null;
  if (!r || typeof r !== "object" || !schedAddOutcomes.has(r.outcome) || typeof r.code !== "string" || typeof r.text !== "string" || !r.text.trim()) return null;
  if (r.outcome === "done" && (r.id !== id || !/^r[0-9a-f]{16}$/.test(r.revision))) return null;
  return r;
}

async function schedAddSend(preview) {
  try {
    const response = await fetch(new URL("schedules/add/confirm", api), {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-Keepgoing-Form": preview.form },
      body: JSON.stringify({ action: "add_schedule", id: preview.id }),
      signal: AbortSignal.timeout(schedAddConfirmWait),
    });
    const raw = (await response.text()).trim();
    if (response.status >= 400 && response.status < 500) {
      return { outcome: "refused", text: `${raw || `The request was refused (HTTP ${response.status}).`} No schedule was added.` };
    }
    return response.ok ? schedAddValidResult(parseReplyBody(raw), preview.id) : null;
  } catch {
    return null;
  }
}

async function schedAddFind(id) {
  try {
    const response = await fetch(new URL("schedules", api), { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
    const doc = response.ok ? await response.json() : null;
    if (!Array.isArray(doc?.schedules)) return { read: false };
    return { read: true, item: doc.schedules.find((s) => s.id === id) };
  } catch {
    return { read: false };
  }
}

async function schedAddSave(preview) {
  const first = await schedAddSend(preview);
  if (first && first.outcome !== "uncertain") return first;
  let last = first;
  if (!first) {
    schedAddEl("review-status").textContent = "No answer yet. Checking whether it was saved…";
    await new Promise((resolve) => setTimeout(resolve, 1000));
    last = await schedAddSend(preview);
    if (last && last.outcome === "done") return last;
  }
  const { read, item } = await schedAddFind(preview.id);
  const where = !read ? "The list could not be read." : item ? "It is in the list now." : "It is not in the list now.";
  if (last && last.outcome === "uncertain") return { ...last, where };
  if (item) {
    return { outcome: "done", code: "found", text: "Looptender's answer was lost, but this schedule is in the list.", id: preview.id, revision: item.currentRevision || item.revision, executor: preview.executor };
  }
  if (read && last) return last;
  return { outcome: "uncertain", code: "no_answer", id: preview.id, where, text: `Looptender did not answer, so it is not known whether "${preview.name}" was saved. Look for it on Schedules before adding it again. It is not enabled.` };
}

function schedAddShowResult(result, preview) {
  const done = result.outcome === "done";
  const executor = result.executor || preview.executor;
  schedAdd.saved = done ? { id: result.id, name: preview.name, revision: result.revision } : null;
  schedAddEl("result-title").textContent = !done ? "Check this schedule" : result.code === "added" ? "Saved, disabled" : "Already saved";
  const text = schedAddEl("result-text");
  const alone = result.code === "found" && executor && executor.state !== "recent" ? ` ${executor.text}` : "";
  text.textContent = done ? `${result.text}${alone}` : [result.text, result.where, `ID: ${result.id || preview.id}`].filter(Boolean).join("\n");
  text.dataset.outcome = result.outcome;
  schedAddShowExecutor("#sched-add-result", executor, false);
  schedAddEl("enable").hidden = !done;
  schedAddShowStep("result");
  schedAddEl("result-title").focus();
}

async function schedAddConfirm() {
  const preview = schedAdd.preview;
  if (schedAdd.pending || !preview) return;
  const session = schedAdd.session;
  const request = ++schedAdd.request;
  const locked = [schedAddEl("confirm"), schedAddEl("back"), ...document.querySelectorAll("[data-sched-add-close]")];
  schedAdd.pending = true;
  for (const button of locked) button.disabled = true;
  let result;
  try {
    result = await schedAddSave(preview);
  } finally {
    schedAdd.pending = false;
    schedAdd.preview = null;
    for (const button of locked) button.disabled = false;
  }
  if (result.outcome === "done") {
    schedAddForgetDraft();
    schedAddEl("form").reset();
  }
  if (result.outcome === "done" || result.outcome === "uncertain") loadSchedules();
  if (!schedAddCurrent(session, request)) {
    showMessage([formatResultText(result), result.where].filter(Boolean).join(" "));
    return;
  }
  if (result.outcome === "done" || result.outcome === "uncertain") {
    schedAddShowResult(result, preview);
    return;
  }
  schedAddShowStep("form");
  if (result.code === "definition_changed") {
    schedAddEl("prepare").disabled = true;
    const ready = await schedAddLoadOptions();
    if (!ready || !schedAddCurrent(session, request)) return;
    schedAddEl("prepare").disabled = false;
  }
  schedAddShowProblem(result, false);
}

function openScheduleEnableReview(id, name, revision) {
  const prepareBody = { action: "enable", id };
  if (/^r[0-9a-f]{16}$/.test(revision)) prepareBody.revision = revision;
  openStudioActionReview({
    key: id,
    action: "enable",
    target: name,
    title: `Enable schedule "${name}"`,
    preparePath: "schedules/prepare",
    confirmPath: "schedules/confirm",
    prepareBody,
    confirmBody: { action: "enable", id },
    onConfirmed: () => loadSchedules(),
  });
}

function schedAddOffer() {
  const head = document.querySelector(".page-head-actions [data-schedule-add]");
  const empty = document.querySelector("[data-schedules-root] [data-schedule-add]");
  if (head) head.hidden = !schedAdd.offered || Boolean(empty);
}

async function schedAddProbe(canAdd) {
  const probe = ++schedAdd.probe;
  const reply = canAdd ? await schedAddReadOptions() : { status: 403 };
  if (probe !== schedAdd.probe) return;
  const root = document.querySelector("[data-schedules-root]");
  schedAdd.offered = reply.status === 200 || reply.status >= 500;
  root.querySelector("[data-schedules-executor]")?.remove();
  root.querySelector("[data-schedules-empty-add]")?.remove();
  const calm = root.querySelector(".calm-line");
  if (schedAdd.offered && calm) {
    const wrap = el("div", "schedules-empty-add");
    wrap.dataset.schedulesEmptyAdd = "";
    const button = el("button", "btn primary", "Add schedule");
    button.type = "button";
    button.dataset.scheduleAdd = "";
    button.setAttribute("aria-haspopup", "dialog");
    wrap.append(button);
    calm.after(wrap);
  }
  const executor = reply.options?.executor;
  if (executor && executor.state !== "recent") {
    const box = el("div", "sched-add-executor");
    box.dataset.schedulesExecutor = "";
    box.append(...schedAddExecutorParts(executor, true));
    root.querySelector("[data-schedules-meta]")?.after(box);
  }
  schedAddOffer();
}

function schedAddInit() {
  const dialog = schedAddEl("dialog");
  if (!dialog) return;
  const form = schedAddEl("form");
  document.addEventListener("click", (event) => {
    if (event.target.closest("[data-schedule-add]")) openScheduleAdd();
  });
  for (const button of document.querySelectorAll("[data-sched-add-close]")) {
    button.addEventListener("click", () => {
      if (!schedAdd.pending) dialog.close();
    });
  }
  dialog.addEventListener("cancel", (event) => {
    if (schedAdd.pending) event.preventDefault();
  });
  dialog.addEventListener("close", () => {
    if (dialog.open) return;
    schedAdd.session++;
    schedAdd.request++;
    schedAdd.seq++;
    if (!document.querySelector("dialog[open]") && !document.activeElement?.closest("[data-schedule-add]")) {
      [...document.querySelectorAll("[data-schedule-add]")].find((button) => !button.hidden)?.focus();
    }
  });
  for (const kind of ["input", "change"]) {
    form.addEventListener(kind, (event) => {
      if (event.target.id === "sched-add-route") schedAdd.route = event.target.value;
      if (event.target.hasAttribute("aria-invalid") || event.target.id === "sched-add-repeat" || event.target.name === "source" || event.target.id === "sched-add-folder-pick") schedAddClear();
      schedAddKeepDraft();
      schedAddRender();
    });
  }
  schedAddEl("folder-pick").addEventListener("change", (event) => {
    if (event.target.value === schedAddOther) schedAddEl("folder").focus();
  });
  for (const path of form.querySelectorAll(".sched-add-path")) {
    path.addEventListener("keydown", (event) => {
      if (event.key !== "Enter" || event.isComposing) return;
      event.preventDefault();
      schedAddEl("prepare").click();
    });
  }
  schedAddEl("draft-clear").addEventListener("click", () => {
    schedAddForgetDraft();
    openScheduleAdd();
  });
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    if (!schedAddEl("prepare").disabled) schedAddPrepare();
  });
  schedAddEl("back").addEventListener("click", () => {
    if (schedAdd.pending) return;
    schedAdd.preview = null;
    schedAddShowStep("form");
    schedAddEl("prepare").focus();
  });
  schedAddEl("confirm").addEventListener("click", schedAddConfirm);
  schedAddEl("enable").addEventListener("click", () => {
    const saved = schedAdd.saved;
    if (!saved) return;
    dialog.close();
    openScheduleEnableReview(saved.id, saved.name, saved.revision);
  });
  window.addEventListener("pageshow", (event) => {
    if (!event.persisted) return;
    loadSchedules();
    if (dialog.open && !schedAdd.pending && (!form.hidden || !schedAddEl("stopped").hidden)) openScheduleAdd();
  });
}

document.addEventListener("DOMContentLoaded", schedAddInit);

const schedulesState = { read: 0, doc: null, at: 0 };

async function loadSchedules() {
  const root = document.querySelector("[data-schedules-root]");
  if (!root) return;
  const read = ++schedulesState.read;
  await identifiersReady;
  const qs = identifiersWanted() ? "?identifiers=1" : "";
  const [info, answer] = await Promise.all([
    readSessionInfo(),
    readDoc(`schedules${qs}`, (doc) => Array.isArray(doc.schedules)),
  ]);
  if (read !== schedulesState.read) return;
  if (!answer.doc) {
    schedulesFailed(root, answer.reason);
    return;
  }
  schedulesState.doc = answer.doc;
  schedulesState.at = Date.now();
  const canEdit = Boolean(info && info.person === true && info.changes === "all");
  root.hidden = false;
  renderSchedules(answer.doc, canEdit);
  showReadFailed(root, null, "[data-schedules-refresh]");
  await schedAddProbe(canEdit);
}

function schedulesFailed(root, reason) {
  const { doc } = schedulesState;
  let at = 0;
  if (doc) {
    if (doc.schedules.length > 0 && (!doc.identifiers || identifiersWanted())) at = schedulesState.at;
  } else {
    at = drawnReadAt(root);
  }
  if (at && doc) renderSchedules(doc, false, Date.now() - at);
  if (!at) root.replaceChildren();
  root.hidden = !at;
  showReadFailed(root, readFailedLine("Can't read schedules.", { reason, at, retry: loadSchedules }));
  schedAddProbe(false);
}

function hostLevelMeta(level) {
  switch (level) {
    case "ok":
      return { label: "Healthy", cls: "good" };
    case "warning":
      return { label: "Warning", cls: "attn" };
    case "critical":
      return { label: "Critical", cls: "warn" };
    default:
      return { label: "Unknown", cls: "muted" };
  }
}

let hostRead = null;

function renderSettings(doc) {
  const root = document.querySelector("[data-settings-root]");
  if (!root) return;

  root.querySelector("[data-settings-error]")?.remove();
  for (const section of root.querySelectorAll("[data-settings-host], [data-settings-notifications]")) section.hidden = false;
  const answered = doc.host || {};
  const hostKnown = ["ok", "warning", "critical"].includes(answered.level);
  if (hostKnown) hostRead = { host: answered, at: Date.now() };
  const host = hostKnown || !hostRead ? answered : hostRead.host;
  const hl = hostLevelMeta(answered.level);
  const hostLevelEl = root.querySelector("[data-host-level]");
  if (hostLevelEl) {
    hostLevelEl.className = `chip ${hl.cls}`;
    hostLevelEl.textContent = hl.label;
  }
  const hostMsgEl = root.querySelector("[data-host-message]");
  if (hostMsgEl) {
    root.querySelector("[data-host-failed]")?.remove();
    hostMsgEl.hidden = !hostKnown;
    if (!hostKnown) {
      const failed = readFailedLine("Can't read host load and disk.", {
        reason: answered.message || "",
        at: hostRead ? hostRead.at : 0,
        retry: async () => {
          await loadSettings();
          (root.querySelector("[data-host-failed] a") || document.getElementById("h-host"))?.focus();
        },
      });
      delete failed.dataset.readFailed;
      failed.dataset.hostFailed = "";
      hostMsgEl.before(failed);
    } else if (host.level === "warning" || host.level === "critical") {
      hostMsgEl.className = `settings-host-alert ${hl.cls}`;
      hostMsgEl.textContent =
        host.message ||
        (Array.isArray(host.notices) && host.notices.join(" ")) ||
        "Host load or disk space needs attention.";
    } else {
      hostMsgEl.className = "calm-line";
      hostMsgEl.textContent = "No active host notices.";
    }
  }
  const hostFacts = root.querySelector("[data-host-facts]");
  if (hostFacts) {
    const load = host.load || {};
    const disk = host.disk || {};
    const rows = [];
    rows.push(scheduleFact("Session", host.session || "unknown"));
    const memoryShown = load.memoryFreePercent !== undefined && load.memoryFreePercent !== null;
    let loadVal = load.message || load.level || "unknown";
    if (Number.isFinite(load.load1) && load.cores) {
      loadVal = `${load.load1.toFixed(1)} on ${load.cores} cores`;
      if (Number.isFinite(load.perCore)) loadVal += ` (${load.perCore.toFixed(1)} per core)`;
    }
    if (load.deferred) loadVal += " · deferring new work";
    rows.push(scheduleFact("Load", loadVal));
    if (memoryShown) {
      rows.push(scheduleFact("Free memory", `${load.memoryFreePercent}%`));
    }
    if (load.deferAt) {
      rows.push(scheduleFact("Defer threshold", load.deferAt));
    }
    let diskVal = (disk.message || "").trim().replace(/\.$/, "");
    if (!diskVal && disk.totalBytes) {
      diskVal = `${formatBytesJS(disk.availableBytes)} free of ${formatBytesJS(disk.totalBytes)}`;
    }
    if (!diskVal) diskVal = disk.level || "unknown";
    if (disk.criticalVolumes > 0) diskVal += ` (${disk.criticalVolumes} critical)`;
    else if (disk.lowVolumes > 0) diskVal += ` (${disk.lowVolumes} low)`;
    rows.push(scheduleFact("Disk", diskVal));
    hostFacts.replaceChildren(...rows);
  }

  const notify = doc.notifications || {};
  const canEdit = Boolean(doc.canEdit && !doc.remote);
  const modeNote = root.querySelector("[data-notify-mode-note]");
  if (modeNote) {
    modeNote.className = "chip muted mode-chip-inline";
    if (canEdit) {
      modeNote.textContent = "Review on this device";
      modeNote.title = "Changes open a review here before anything changes.";
    } else if (doc.remote) {
      modeNote.textContent = "Read-only";
      modeNote.title = "Read-only in remote Studio sessions.";
    } else {
      modeNote.textContent = "Read-only";
      modeNote.title = "Notification changes need a local person session with changes on.";
    }
  }

  const notifyProblem = root.querySelector("[data-notify-problem]");
  if (notifyProblem) {
    notifyProblem.textContent = notify.problem || "";
    notifyProblem.hidden = !notify.problem;
  }

  const controlsEl = root.querySelector("[data-notify-controls]");
  if (controlsEl) {
    const list = el("ul", "settings-toggle-list");
    const addRow = (id, label, desc, enabled, onToggle) => {
      const li = el("li", "settings-toggle-row");
      li.dataset.settingRow = id;
      const info = el("div", "settings-toggle-info");
      info.append(el("span", "settings-toggle-label", label));
      if (desc) info.append(el("span", "settings-toggle-desc", desc));
      li.append(info);
      const right = el("div", "settings-toggle-right");
      right.append(
        el("span", `chip ${enabled ? "good" : "muted"}`, enabled ? "On" : "Off"),
      );
      if (canEdit && typeof onToggle === "function") {
        const btn = el("button", "btn small", enabled ? "Turn off…" : "Turn on…");
        btn.type = "button";
        btn.dataset.settingsAction = id;
        btn.setAttribute("aria-label", `${enabled ? "Turn off" : "Turn on"} ${label}`);
        btn.addEventListener("click", onToggle);
        right.append(btn);
      }
      li.append(right);
      list.append(li);
    };

    addRow(
      "browser",
      "Browser notifications",
      "Allow browser alerts for enabled notice kinds.",
      Boolean(notify.browser),
      () => {
        const next = !notify.browser;
        openStudioActionReview({
          key: "settings",
          action: "set_browser_notifications",
          title: next ? "Enable browser notifications" : "Disable browser notifications",
          preparePath: "settings/prepare",
          confirmPath: "settings/confirm",
          prepareBody: { action: "set_browser_notifications", enabled: next },
          confirmBody: { action: "set_browser_notifications" },
          onConfirmed: () => loadSettings(),
        });
      },
    );

    addRow(
      "quiet",
      "Quiet mode",
      "Mute non-urgent notice kinds and keep only Needs you notices on.",
      Boolean(notify.quiet),
      () => {
        const next = !notify.quiet;
        openStudioActionReview({
          key: "settings",
          action: "set_quiet_notifications",
          title: next ? "Enable quiet notifications" : "Restore default notifications",
          preparePath: "settings/prepare",
          confirmPath: "settings/confirm",
          prepareBody: { action: "set_quiet_notifications", enabled: next },
          confirmBody: { action: "set_quiet_notifications" },
          onConfirmed: () => loadSettings(),
        });
      },
    );

    const kinds = Array.isArray(notify.kinds) ? notify.kinds : [];
    for (const k of kinds) {
      addRow(
        `kind-${k.kind}`,
        k.label || k.kind,
        k.defaultOn ? "Default on" : "Default off",
        Boolean(k.enabled),
        () => {
          const next = !k.enabled;
          openStudioActionReview({
            key: "settings",
            action: "set_notification_kind",
            title: next ? `Enable ${k.label || k.kind} notices` : `Mute ${k.label || k.kind} notices`,
            preparePath: "settings/prepare",
            confirmPath: "settings/confirm",
            prepareBody: { action: "set_notification_kind", kind: k.kind, enabled: next },
            confirmBody: { action: "set_notification_kind" },
            onConfirmed: () => loadSettings(),
          });
        },
      );
    }
    controlsEl.replaceChildren(list);
  }

  const kinds = Array.isArray(notify.kinds) ? notify.kinds : [];
  const channelsEl = root.querySelector("[data-notify-channels]");
  if (channelsEl) {
    const channels = Array.isArray(notify.channels) ? notify.channels : [];
    if (channels.length === 0) {
      channelsEl.replaceChildren(
        el("p", "calm-line", "No outbound notification channels configured."),
      );
    } else {
      const wrap = el("div", "scroll");
      wrap.tabIndex = 0;
      wrap.setAttribute("role", "region");
      wrap.setAttribute("aria-label", "Outbound channels");
      const table = el("table", "grid settings-channels");
      const thead = document.createElement("thead");
      const headRow = document.createElement("tr");
      for (const col of ["Channel", "Scope", "Events", "State"]) {
        const th = el("th", "", col);
        th.scope = "col";
        headRow.append(th);
      }
      thead.append(headRow);
      table.append(thead);
      const tbody = document.createElement("tbody");
      for (const ch of channels) {
        const tr = document.createElement("tr");
        const nameTh = el("th", "name", ch.name || ch.preset || "Channel");
        nameTh.scope = "row";
        if (ch.scheme) {
          nameTh.append(document.createTextNode(" "));
          nameTh.append(el("span", "muted", `(${ch.scheme})`));
        }
        tr.append(nameTh);

        const scopeText = ch.scope === "loop" && ch.loop ? `Loop · ${ch.loop}` : ch.scope || "device";
        const scopeTd = el("td", "", scopeText);
        scopeTd.dataset.label = "Scope";
        tr.append(scopeTd);

        const eventsList = Array.isArray(ch.events) ? ch.events : [];
        const eventsText =
          [...new Set([ch.mode, ...eventsList].filter(Boolean).map((id) => notifyEventLabel(id, kinds)))].join(" · ") ||
          "—";
        const eventsTd = el("td", "", eventsText);
        eventsTd.dataset.label = "Events";
        tr.append(eventsTd);

        const stateTd = el("td", ch.enabled ? "good" : "muted", ch.enabled ? "Enabled" : "Disabled");
        stateTd.dataset.label = "State";
        tr.append(stateTd);
        tbody.append(tr);
      }
      table.append(tbody);
      wrap.append(table);
      const nodes = [wrap];
      if (notify.omitted > 0) {
        nodes.push(el("p", "footnote", `+${notify.omitted} more channels omitted.`));
      }
      channelsEl.replaceChildren(...nodes);
    }
  }

  noticeState.settings = notify;
  showBrowserNotices();
  renderMenuLoginSetting(root, doc.menuLogin, canEdit);

  const ident = doc.identifiers || {};
  const identSummary = root.querySelector("[data-ident-summary]");
  if (identSummary) {
    identSummary.textContent = ident.withheldSummary || "Identifiers are withheld by default.";
  }
  const identControls = root.querySelector("[data-ident-controls]");
  if (identControls) renderIdentifierControls(identControls, ident);
}

function menuLoginReview(action, enabled, onConfirmed) {
  const setting = action === "set_menu_start_at_login";
  let title = "Do not start the menu at login";
  if (setting) title = enabled ? "Start the menu at login" : "Stop starting the menu at login";
  openStudioActionReview({
    key: "settings",
    action,
    title,
    preparePath: "settings/prepare",
    confirmPath: "settings/confirm",
    prepareBody: setting ? { action, enabled } : { action },
    confirmBody: { action },
    onConfirmed,
  });
}

function renderMenuLoginSetting(root, login, canEdit) {
  const section = root.querySelector("[data-settings-menu]");
  if (!section) return;
  const offered = Boolean(login && login.offered);
  section.hidden = !offered;
  let jump = document.querySelector("[data-menu-jump]");
  if (!offered) {
    jump?.remove();
    return;
  }
  const before = document.querySelector('.section-jumps a[href="#h-identifiers"]');
  if (!jump && before) {
    jump = el("a", "btn small quiet", "Menu");
    jump.href = "#h-menu";
    jump.dataset.menuJump = "";
    before.before(jump);
  }
  const problem = section.querySelector("[data-menu-login-problem]");
  problem.textContent = login.problem || "";
  problem.hidden = !login.problem;
  const row = section.querySelector("[data-menu-login]");
  row.hidden = Boolean(login.problem);
  const on = Boolean(login.startAtLogin);
  const offOnly = !canEdit && login.canTurnOff === true && document.body.dataset.mode !== "remote";
  const usable = canEdit || (on && offOnly);
  const note = section.querySelector("[data-menu-login-note]");
  note.hidden = canEdit || Boolean(login.problem);
  note.textContent = offOnly ? "Off only" : "Read-only";
  note.title = offOnly
    ? "This session can turn Start at login off. Turning it on needs a person's own local session with changes on."
    : "Start at login cannot be changed from this session.";
  const toggle = section.querySelector("[data-menu-login-switch]");
  toggle.setAttribute("aria-checked", String(on));
  toggle.disabled = !usable;
  section.querySelector("[data-menu-login-state]").textContent = on ? "On" : "Off";
  toggle.onclick = usable
    ? () => menuLoginReview("set_menu_start_at_login", !on, () => loadSettings())
    : null;
}

const menuLoginAsk = { login: null, next: 0, read: null, person: false, known: false, state: "session" };

function menuLoginAskHere() {
  return view() === "overview" && document.body.dataset.mode !== "remote" && menuLoginAsk.person;
}

function renderMenuLoginAsk() {
  const root = document.querySelector("[data-menu-login-ask]");
  if (!root) return;
  const { login } = menuLoginAsk;
  const ask = Boolean(login && login.offered && !login.asked && !login.problem);
  root.dataset.state = ask ? "asking" : menuLoginAsk.state;
  if (!ask) {
    root.hidden = true;
    root.replaceChildren();
    return;
  }
  if (!root.hidden && root.childElementCount) return;
  const body = el("div", "setup-ask-body");
  const heading = el("h2", "", "Start the Looptender menu when you log in?");
  heading.id = "h-menu-login-ask";
  body.append(heading, el("p", "", "Adds a menu bar icon. Loops run either way. You can change this in Settings."));
  const actions = el("div", "setup-ask-actions");
  const yes = el("button", "btn small primary", "Start at login…");
  yes.type = "button";
  yes.id = "menu-login-yes";
  yes.dataset.menuLoginAnswer = "yes";
  yes.addEventListener("click", () => menuLoginReview("set_menu_start_at_login", true, readMenuLoginAsk));
  const later = el("button", "btn small", "Not now…");
  later.type = "button";
  later.id = "menu-login-not-now";
  later.dataset.menuLoginAnswer = "not-now";
  later.addEventListener("click", () => menuLoginReview("answer_menu_start_at_login_not_now", false, readMenuLoginAsk));
  actions.append(yes, later);
  root.replaceChildren(body, actions);
  root.hidden = false;
}

function clearMenuLoginAsk() {
  menuLoginAsk.read?.abort();
  Object.assign(menuLoginAsk, { login: null, next: 0, read: null, state: menuLoginAsk.known ? "none" : "session" });
  renderMenuLoginAsk();
}

function syncMenuLoginAsk() {
  if (!menuLoginAskHere()) {
    clearMenuLoginAsk();
    return;
  }
  renderMenuLoginAsk();
  if (!menuLoginAsk.read && Date.now() >= menuLoginAsk.next) readMenuLoginAsk();
}

async function readMenuLoginAsk() {
  menuLoginAsk.read?.abort();
  const controller = new AbortController();
  menuLoginAsk.read = controller;
  if (menuLoginAsk.state === "session" || menuLoginAsk.state === "none") menuLoginAsk.state = "reading";
  renderMenuLoginAsk();
  const timer = setTimeout(() => controller.abort(), 25000);
  let login = null;
  let answered = false;
  try {
    const response = await fetch(new URL("settings", api), {
      credentials: "same-origin", cache: "no-store", signal: controller.signal, redirect: "error",
      headers: { Accept: "application/json" },
    });
    if (response.ok) {
      const doc = await response.json();
      answered = true;
      if (doc && doc.canEdit && !doc.remote && doc.menuLogin && typeof doc.menuLogin === "object") login = doc.menuLogin;
    }
  } catch {} finally {
    clearTimeout(timer);
  }
  if (menuLoginAsk.read !== controller) return;
  Object.assign(menuLoginAsk, { login, next: Date.now() + (answered ? 600000 : 60000), read: null, state: answered ? "read" : "unread" });
  renderMenuLoginAsk();
}

function renderIdentifierControls(controls, ident) {
  if (!ident.canRequest || !identifierScope) {
    controls.replaceChildren(el("p", "calm-line", "Identifiers cannot be requested in this session."));
    setIdentifiersWanted(false);
    showIdentifierChoice(null, false);
    return;
  }
  let toggle = controls.querySelector("[data-ident-toggle]");
  if (!toggle) {
    toggle = el("button", "switch");
    toggle.type = "button";
    toggle.dataset.identToggle = "";
    const track = el("span", "switch-track");
    track.setAttribute("aria-hidden", "true");
    track.append(el("span", "switch-thumb"));
    toggle.append(track, el("span"));
    toggle.addEventListener("click", () => {
      const current = storedIdentifierChoice();
      const enable = toggle.getAttribute("aria-checked") === "false";
      if (enable && current !== false) {
        showIdentifierChoice(toggle, current);
        return;
      }
      const saved = setIdentifiersWanted(enable);
      if (saved === null) return;
      if (saved !== enable) {
        identifierWarning(toggle, "Studio could not save this choice. Check your browser’s storage settings.");
        return;
      }
      loadSettings();
    });
    controls.replaceChildren(toggle);
  }
  showIdentifierChoice(toggle, storedIdentifierChoice());

  let endpoints = controls.querySelector("[data-ident-endpoints]");
  if (!Array.isArray(ident.appliesTo) || !ident.appliesTo.length) {
    endpoints?.remove();
    return;
  }
  if (!endpoints) {
    endpoints = el("details");
    endpoints.dataset.identEndpoints = "";
    endpoints.append(el("summary", "", "Affected API endpoints"), el("ul"));
    controls.append(endpoints);
  }
  endpoints.querySelector("ul").replaceChildren(...ident.appliesTo.map((path) => el("li", "", path)));
}

const noticeState = { supported: false, baselined: false, ids: [], known: new Set(), delivering: false, refused: false, settings: null, listed: new Map(), ended: [], read: 0 };
const recentNoticeLimit = 10;

function noticePermission() {
  if (!("Notification" in window) || noticeState.refused) return "unsupported";
  return Notification.permission;
}

function parseNoticeIDs(meta) {
  try {
    const ids = JSON.parse(meta.dataset.notices);
    return Array.isArray(ids) ? ids : null;
  } catch {
    return null;
  }
}

function noteNotices(meta) {
  const ids = parseNoticeIDs(meta);
  if (!ids) return;
  const complete = meta.dataset.noticesComplete === "true";
  const changed = !noticeState.supported || ids.join("\n") !== noticeState.ids.join("\n");
  noticeState.supported = true;
  noticeState.ids = ids;
  if (!noticeState.baselined) {
    for (const id of ids) noticeState.known.add(id);
    noticeState.baselined = complete;
  } else {
    if (complete) {
      const current = new Set(ids);
      for (const id of noticeState.known) if (!current.has(id)) noticeState.known.delete(id);
    }
    if (ids.some((id) => !noticeState.known.has(id))) deliverNotices();
  }
  if (!changed) return;
  showBrowserNotices();
  loadRecentNotices();
}

async function readNotices() {
  await identifiersReady;
  const named = document.body.dataset.mode !== "remote" && identifiersWanted();
  const { doc, reason } = await readDoc(`snapshot${named ? "?identifiers=1" : ""}`, (d) => Array.isArray(d.notices));
  if (named && !identifiersWanted()) return { reason: "Identifiers were hidden during the read." };
  return { doc, reason };
}

async function deliverNotices() {
  if (noticePermission() !== "granted") {
    for (const id of noticeState.ids) noticeState.known.add(id);
    return;
  }
  if (noticeState.delivering) return;
  noticeState.delivering = true;
  try {
    const settings = await readDoc("settings", (d) => Boolean(d.notifications));
    if (!settings.doc) return;
    const { doc } = await readNotices();
    if (!doc) return;
    const current = new Set(noticeState.ids);
    const fresh = doc.notices.filter((n) => current.has(n.id) && !noticeState.known.has(n.id));
    for (const n of fresh) noticeState.known.add(n.id);
    const notify = settings.doc.notifications;
    if (!notify.browser || notify.menu?.notifying) return;
    const enabled = new Set((notify.kinds || []).filter((k) => k.enabled).map((k) => k.kind));
    postNotices(fresh.filter((n) => enabled.has(n.kind)), doc.notices);
  } finally {
    noticeState.delivering = false;
  }
}

function postNotices(fresh, all) {
  for (const group of new Set(fresh.map((n) => n.group))) {
    const begun = fresh.filter((n) => n.group === group);
    const total = all.filter((n) => n.group === group).length;
    const single = total === 1;
    const body = single ? begun[0].text : begun[0].groupText.replaceAll("{n}", String(total));
    try {
      const shown = new Notification("looptender", { body, tag: begun.map((n) => n.id).join(" ") });
      shown.addEventListener("click", () => {
        window.focus();
        shown.close();
        if (single && begun[0].loop && !document.querySelector("dialog[open]")) location.assign(noticeLoopHref(begun[0].loop));
      });
    } catch {
      noticeState.refused = true;
      showBrowserNotices();
      return;
    }
  }
}

function noticeLoopHref(key) {
  return `./?loop=${encodeURIComponent(key)}`;
}

function browserNoticeStatus(notify) {
  const permission = noticePermission();
  if (permission === "unsupported") return { text: "This browser cannot show notifications from this page." };
  if (permission === "denied") return { text: "This browser blocks notifications from Studio. Allow them in the browser’s settings for this site, then reload this page." };
  if (!notify.browser) return { text: "Browser notifications are off, so this browser shows none." };
  if (permission !== "granted") return { text: "This browser has not allowed notifications from Studio yet.", ask: true };
  if (notify.menu?.notifying) return { text: "The macOS menu is notifying, so this browser stays quiet." };
  return { text: "This browser shows new notices while a Studio page stays open. Closing the last one stops them." };
}

function showBrowserNotices() {
  const box = document.querySelector("[data-notify-browser]");
  if (!box || !noticeState.supported || !noticeState.settings) return;
  const { text, ask } = browserNoticeStatus(noticeState.settings);
  const line = box.querySelector("[data-notify-browser-text]");
  if (line.textContent !== text) line.textContent = text;
  box.querySelector("[data-notify-allow]").hidden = !ask;
  box.hidden = false;
}

async function askForNotices() {
  try {
    await Notification.requestPermission();
  } catch {
    noticeState.refused = true;
  }
  showBrowserNotices();
}

function clearRecentNotices() {
  noticeState.read++;
  noticeState.listed.clear();
  noticeState.ended = [];
  document.querySelector("[data-notify-notices]")?.replaceChildren();
}

function noticeRow(text, when, loop) {
  const row = el("li", "settings-notice");
  row.append(loop ? el("a", "open-link", text) : el("span", "", text), el("span", "sub", when));
  if (loop) row.firstChild.href = noticeLoopHref(loop);
  return row;
}

async function loadRecentNotices() {
  const box = document.querySelector("[data-notify-recent]");
  if (!box || !noticeState.supported) return;
  const read = ++noticeState.read;
  const { doc, reason } = await readNotices();
  if (read !== noticeState.read) return;
  box.hidden = false;
  const list = box.querySelector("[data-notify-notices]");
  if (!doc) {
    list.replaceChildren(readFailedLine("Can't read recent notices.", { reason, retry: loadRecentNotices }));
    return;
  }
  const now = Date.now();
  const current = new Map(doc.notices.map((n) => [n.id, n]));
  if (doc.complete) {
    for (const [id, n] of noticeState.listed) {
      if (!current.has(id) && n.endText) noticeState.ended.push({ text: n.endText, loop: n.loop, since: new Date(now).toISOString() });
    }
    noticeState.listed = current;
  }
  const rows = [...noticeState.ended, ...doc.notices].sort((a, b) => Date.parse(b.since) - Date.parse(a.since));
  if (!rows.length) {
    list.replaceChildren(el("p", "calm-line", "No notices now."));
    return;
  }
  const items = el("ul", "settings-notices");
  items.append(...rows.slice(0, recentNoticeLimit).map((n) => noticeRow(n.text, now - Date.parse(n.since) < 60000 ? "just now" : formatRelTime(n.since, now), n.loop)));
  list.replaceChildren(items);
  const more = rows.length - recentNoticeLimit;
  if (more > 0) list.append(el("p", "footnote", `+${more} older notice${more === 1 ? "" : "s"} not shown.`));
}

function noticesInit() {
  const meta = document.getElementById("board-meta");
  if (meta) noteNotices(meta);
  document.querySelector("[data-notify-allow]")?.addEventListener("click", askForNotices);
}

document.addEventListener("DOMContentLoaded", noticesInit);

let settingsRead = 0;

async function loadSettings(revealIdentifiers = false) {
  const root = document.querySelector("[data-settings-root]");
  if (!root) return;
  const read = ++settingsRead;
  try {
    await identifiersReady;
    const qs = identifiersWanted() ? "?identifiers=1" : "";
    const res = await fetch(new URL(`settings${qs}`, api), {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (read !== settingsRead) return;
    if (!res.ok) {
      settingsFailed(root, `Settings could not be read (HTTP ${res.status}).`);
      return;
    }
    const doc = await res.json();
    if (read !== settingsRead) return;
    renderSettings(doc);
    if (revealIdentifiers && location.hash === "#h-identifiers" && document.activeElement === document.body) {
      root.querySelector("[data-settings-identifiers]")?.scrollIntoView({ block: "center" });
    }
  } catch {
    if (read === settingsRead) settingsFailed(root, "Looptender did not answer.");
  }
}

function settingsFailed(root, message) {
  const error = el("p", "error-line", message);
  error.setAttribute("role", "alert");
  const controls = root.querySelector("[data-ident-controls]");
  if (!controls?.querySelector("[data-ident-toggle]")) {
    root.replaceChildren(error, ...root.querySelectorAll("[data-settings-presence]"));
    return;
  }
  root.querySelector("[data-settings-error]")?.remove();
  for (const section of root.querySelectorAll("[data-settings-host], [data-settings-notifications]")) section.hidden = true;
  error.dataset.settingsError = "";
  controls.after(error);
}

function presenceStatus(doc, refusal) {
  if (!doc || typeof doc.presenceAvailable !== "boolean") {
    return { label: "Unknown", cls: "muted", reason: refusal || "Availability could not be read from Looptender." };
  }
  if (doc.presenceAvailable) {
    return { label: "Available", cls: "good", reason: "" };
  }
  const why = String(doc.presenceReason || "").trim().replace(/\.$/, "") || "Looptender gave no reason";
  return {
    label: "Not available",
    cls: "muted",
    reason: `${why.charAt(0).toUpperCase()}${why.slice(1)}. You can still reject approvals that need it, but not grant them.`,
  };
}

function renderPresenceStatus(doc, refusal) {
  const stateEl = document.querySelector("[data-presence-state]");
  const reasonEl = document.querySelector("[data-presence-reason]");
  if (!stateEl) return;
  const status = presenceStatus(doc, refusal);
  stateEl.className = `chip ${status.cls}`;
  stateEl.textContent = status.label;
  if (reasonEl) {
    reasonEl.textContent = status.reason;
    reasonEl.hidden = !status.reason;
  }
}

async function refusalText(res) {
  const text = (await res.text().catch(() => "")).trim();
  if ((res.headers.get("Content-Type") || "").includes("application/json")) {
    try {
      const body = JSON.parse(text);
      return body && typeof body.error === "string" ? body.error.trim() : "";
    } catch {
      return "";
    }
  }
  return text.length <= 200 && !text.startsWith("<") ? text : "";
}

async function loadPresenceStatus() {
  if (!document.querySelector("[data-presence-state]")) return;
  try {
    const res = await fetch(new URL("approvals", api), {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (res.ok) {
      renderPresenceStatus(await res.json());
      return;
    }
    renderPresenceStatus(null, await refusalText(res));
  } catch {
    renderPresenceStatus(null);
  }
}

function schedulesAndSettingsInit() {
  limitSummarySync();
  const v = view();
  if (v === "schedules") {
    loadSchedules();
    const refreshBtn = document.querySelector("[data-schedules-refresh]");
    if (refreshBtn) {
      refreshBtn.addEventListener("click", () => loadSchedules());
    }
  } else if (v === "settings") {
    loadSettings(location.hash === "#h-identifiers");
    loadPresenceStatus();
  } else if (v === "routes") {
    routesInit();
  } else if (v === "overview") {
    loadApprovals();
  } else if (v === "memory") {
    document.addEventListener("click", rememberMemoryRetry);
    restoreMemoryRetryFocus();
    memoryImportsReady();
  }
}

const importFocusKey = "looptender.memoryImportFocus";
const memoryRetryKey = "looptender.memoryRetryFocus";

function rememberMemoryRetry(event) {
  const link = event.target.closest('.mem-l section .error-line a[href=""]');
  if (!link || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) return;
  const heading = link.closest("section").getAttribute("aria-labelledby");
  try {
    sessionStorage.setItem(memoryRetryKey, JSON.stringify({ at: location.pathname + location.search, heading }));
  } catch {}
}

function restoreMemoryRetryFocus() {
  let saved = null;
  try {
    saved = JSON.parse(sessionStorage.getItem(memoryRetryKey) || "null");
    sessionStorage.removeItem(memoryRetryKey);
  } catch {}
  if (!saved || saved.at !== location.pathname + location.search) return;
  const heading = document.getElementById(saved.heading);
  if (!heading) return;
  const again = heading.closest("section")?.querySelector('.error-line a[href=""]');
  if (!again) heading.setAttribute("tabindex", "-1");
  (again || heading).focus();
}

function importFocusCandidates(name) {
  const root = document.querySelector("[data-imports-root]");
  if (!root || !name) return [];
  const names = [...root.querySelectorAll("[data-import-item]")].map((item) => item.dataset.importName || "");
  const at = names.indexOf(name);
  if (at < 0) return [];
  return [...names.slice(at + 1), ...names.slice(0, at).reverse()];
}

function memoryImportReview(action, project, body, title) {
  const candidates = action === "accept" || action === "reject" ? importFocusCandidates(body.name || "") : [];
  openStudioActionReview({
    key: body.name || body.loop || project,
    action,
    target: project,
    title,
    preparePath: "memory-imports/prepare",
    confirmPath: "memory-imports/confirm",
    prepareBody: { action, project, ...body },
    confirmBody: { action, project, ...body },
    focusCancel: true,
    onConfirmed: (result, { latest }) => {
      if (!latest || review.dialog.open) return;
      try {
        sessionStorage.setItem(
          importFocusKey,
          JSON.stringify({ candidates, said: (result && result.text) || "" }),
        );
      } catch {}
      window.location.reload();
    },
  });
}

function restoreImportFocus(root) {
  let saved = null;
  try {
    saved = JSON.parse(sessionStorage.getItem(importFocusKey) || "null");
    sessionStorage.removeItem(importFocusKey);
  } catch {
    saved = null;
  }
  if (!saved || typeof saved !== "object") return;
  const said = root.querySelector("[data-import-said]");
  if (said && typeof saved.said === "string") said.textContent = saved.said;
  const candidates = Array.isArray(saved.candidates) ? saved.candidates : [];
  for (const name of candidates) {
    const item = [...root.querySelectorAll("[data-import-item]")].find((it) => it.dataset.importName === name);
    const button = item && item.querySelector("button[data-import-action]");
    if (button) {
      button.focus();
      return;
    }
  }
  const heading = root.querySelector("#h-imports");
  if (heading) {
    heading.setAttribute("tabindex", "-1");
    heading.focus();
  }
}

async function memoryImportsInit() {
  const root = document.querySelector("[data-imports-root]");
  if (!root) return;
  let info = null;
  try {
    const res = await fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
    info = res.ok ? await res.json() : null;
  } catch {
    info = null;
  }
  const canEdit = Boolean(info && info.person === true && info.changes === "all");
  if (!canEdit) {
    root.append(el("p", "hint-line", "Reviewing imports is a person's step in a local Studio session with changes on."));
    return;
  }
  const project = root.dataset.project || "";
  const acceptRefused = "importAcceptRefused" in root.dataset;
  for (const item of root.querySelectorAll("[data-import-item]")) {
    const actions = item.querySelector("[data-import-actions]");
    if (!actions) continue;
    const run = item.dataset.importRun || "";
    const name = item.dataset.importName || "";
    const title = item.querySelector(".import-title");
    const label = title ? title.textContent : name;
    if (!acceptRefused && !("importRejected" in item.dataset)) {
      const accept = el("button", "btn small primary", "Accept…");
      accept.type = "button";
      accept.dataset.importAction = "accept";
      accept.addEventListener("click", () =>
        memoryImportReview("accept", project, { run, name }, `Accept "${label}" into memory`),
      );
      actions.append(accept);
    }
    const reject = el("button", "btn small ghost", "Reject…");
    reject.type = "button";
    reject.dataset.importAction = "reject";
    reject.addEventListener("click", () =>
      memoryImportReview("reject", project, { run, name }, `Reject "${label}"`),
    );
    actions.append(reject);
  }
  const items = root.querySelectorAll("[data-import-item]:not([data-import-rejected])");
  if (!acceptRefused && items.length > 0 && Number(root.dataset.importReviewed || "0") > 0) {
    const first = items[0];
    const all = el("button", "btn small", "Accept all remaining…");
    all.type = "button";
    all.dataset.importAction = "accept-remaining";
    all.addEventListener("click", () =>
      memoryImportReview(
        "accept-remaining",
        project,
        { run: first.dataset.importRun || "" },
        "Accept every remaining proposal that passed import check",
      ),
    );
    const head = root.querySelector(".section-head");
    if (head) head.append(all);
  }
  const request = root.querySelector("[data-import-request]");
  if (!request) return;
  for (const loop of request.querySelectorAll("[data-import-loop]")) {
    const name = loop.dataset.importLoop || "";
    if (loop.dataset.canRequest === "true") {
      const btn = el("button", "btn small", `Import context from ${name}…`);
      btn.type = "button";
      btn.dataset.importAction = "request";
      btn.addEventListener("click", () =>
        memoryImportReview(
          "request",
          project,
          { loop: name },
          `Ask ${name}'s conversation to write proposed memory`,
        ),
      );
      request.append(btn);
    } else if (loop.dataset.refusal) {
      const line = el("p", "hint-line import-refusal", `Import from ${name} unavailable · ${loop.dataset.refusal}`);
      request.append(line);
    }
  }
}

async function memoryImportsReady() {
  await memoryImportsInit();
  const root = document.querySelector("[data-imports-root]");
  if (root) restoreImportFocus(root);
}

const routesState = {
  read: 0,
  at: 0,
  kept: false,
  doc: null,
  canEdit: false,
  isRemote: false,
  showRetired: false,
  revealed: false,
};

function linkedRouteLoop() {
  return new URL(location.href).searchParams.get("loop") || "";
}

function revealLinkedRouteLoop() {
  if (routesState.revealed || !limitsState.old) return;
  routesState.revealed = true;
  if (location.hash || (document.activeElement && document.activeElement !== document.body)) return;
  const target = document.querySelector("[data-route-loop].selected, [data-no-such-loop]");
  if (!target) return;
  target.scrollIntoView({ block: "center", inline: "nearest" });
  target.querySelector(".routes-loop-name")?.focus({ preventScroll: true });
}

async function loadLoopDirectory(signal) {
  try {
    const response = await fetch(new URL("loops", document.baseURI), {
      signal,
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!response.ok) return null;
    const dir = await response.json();
    return dir && Array.isArray(dir.loops) ? dir : null;
  } catch {
    return null;
  }
}

const limitsState = { read: 0, at: 0, doc: null, open: new Set(), others: null, pending: null, none: false, can: new Set(), failed: "", more: new Set(), used: new Map(), missing: false, old: false, keep: false, fixed: false, why: new Map(), edit: false, retired: false, revealed: false, titles: new Map(), titling: null };

const limitGapLabels = {
  no_fallback: "No fallbacks",
  never_checked: "Not checked",
  check_failed: "Check failed",
  check_too_old: "Check too old",
  same_limit: "Same limit",
  cap_spent: "None left",
  moving_off: "Moving is off",
  does_not_come_back: "Won't return",
  more_lanes_than_can_move: "Too many lanes",
  one_account: "One account",
  limit_not_seen: "Limit not seen",
  new_conversation_not_allowed: "Not allowed",
  watched: "Can't move",
  not_usable_here: "Can't use a step",
  account_held: "Account on hold",
  too_few_ready: "Too few ready",
  conversation_unconfirmed: "Unconfirmed",
  unreadable: "Can't read",
  not_checking: "Not checking",
  current_account_held: "Account on hold",
  refusal_open: "Refused",
  allowance_spent: "No wakes left",
  person_in_session: "You're in it",
  outside_hours: "Outside hours",
  pay_per_use_blocked: "Pay per use",
};

const limitCheckGaps = { never_checked: "not checked", check_failed: "failed its check", check_too_old: "checked too long ago" };

const limitOutcomeLabels = { waits: "Waits", holds: "Holds for you", held: "On hold", stopped: "Stopped", unknown: "Unknown" };

const limitStillStates = { held: "On hold", paused: "Paused", stopped: "Stopped", off: "Off", completed: "Finished", watched: "Can't move" };

const limitStateWords = { working: "Working", idle: "Idle", waiting: "Waiting for a limit", watched: "Open in another app", unknown: "Unknown" };

const limitIcons = {
  arrow: "M4 12h15M14 7l5 5-5 5",
  open: "M10 7l5 5-5 5",
  up: "M12 19V5M6 11l6-6 6 6",
  down: "M12 5v14M6 13l6 6 6-6",
  grip: "M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01",
};

function limitIcon(name) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.classList.add("icon");
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", limitIcons[name]);
  svg.append(path);
  return svg;
}

function limitClock(iso) {
  const t = new Date(iso);
  if (!iso || Number.isNaN(t.getTime())) return "";
  const time = t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
  return t.toDateString() === new Date().toDateString() ? time : `${t.toLocaleDateString([], { month: "short", day: "numeric" })}, ${time}`;
}

function limitModel(route) {
  return [route.modelName || route.model || route.providerName || "Unknown model", route.effort].filter(Boolean).join(" ");
}

function limitProvider(route) {
  return route.provider === "claude-code" ? "Claude" : route.providerName || route.provider || "";
}

function limitUse(limit) {
  const used = Number.isFinite(limit.usedPercent) ? `${limit.usedPercent}% used` : limit.reached ? "reached" : "not read";
  const resets = limitClock(limit.resetsAt);
  return resets ? `${used} · resets ${resets}` : used;
}

function limitFirst(route) {
  const limits = Array.isArray(route.limits) ? route.limits : [];
  return limits.find((l) => l.next) || limits[0] || null;
}

const limitTitle = (loop) => limitsState.titles.get(loop.key) || loop.title;

function readLimitTitles() {
  limitsState.titling ||= loadLoopDirectory(AbortSignal.timeout(2000)).then((dir) => {
    for (const choice of dir ? dir.loops : []) if (choice.key && choice.title) limitsState.titles.set(choice.key, choice.title);
    limitsState.titling = null;
  });
  return limitsState.titling;
}

function limitNamed(tag, loop) {
  const name = el(tag, "", limitTitle(loop));
  if (loop.key && !limitsState.titles.has(loop.key)) readLimitTitles().then(() => name.replaceChildren(limitTitle(loop)));
  return name;
}

function limitStatus(loop) {
  if (limitStillStates[loop.state]) return { kind: "still", label: limitStillStates[loop.state], cls: "" };
  if (loop.gaps.length) {
    const { code, text, step } = loop.gaps[0];
    const next = loop.outcome === "next" && loop.steps.find((s) => s.next);
    if (next && step !== next.rank && limitCheckGaps[code]) return { kind: "ready", label: `Ready, step ${step} ${limitCheckGaps[code]}`, cls: "good" };
    if (code === "no_fallback" && loop.skipped.length) return { kind: "gap", label: "None usable", cls: "attn" };
    const said = String(text || "").replace(/\.$/, "");
    return { kind: "gap", label: said && said.length <= 28 ? said : limitGapLabels[code] || "Needs a look", cls: "attn" };
  }
  if (loop.outcome === "next") return { kind: "ready", label: "Ready", cls: "good" };
  if (loop.outcome === "waits") return { kind: "still", label: limitOutcomeLabels.waits, cls: "" };
  return { kind: "gap", label: limitOutcomeLabels[loop.outcome] || "Needs a look", cls: "attn" };
}

function limitStepLine(text, provider, cls) {
  const li = el("li");
  li.append(limitIcon("arrow"), el("span", cls, text));
  if (provider) li.append(el("small", "", provider));
  return li;
}

function limitSteps(loop) {
  const list = el("ol", "lp-steps lp-next");
  list.setAttribute("aria-label", "When a limit hits");
  if (loop.state === "watched") list.append(limitStepLine(loop.stateText, "", "quiet"));
  else if (["held", "paused"].includes(loop.state)) list.append(limitStepLine("Won't move until you resume it.", "", "quiet"));
  else if (limitStillStates[loop.state]) list.append(limitStepLine("Won't move.", "", "quiet"));
  else if (loop.state === "unknown") list.append(limitStepLine("Unknown.", "", "quiet"));
  else {
    const none = !loop.steps.length;
    const nothing = loop.skipped.length ? "None of its fallbacks can be used." : loop.state === "waiting" ? "No fallbacks." : "Nothing set. It stops and waits.";
    if (loop.state === "waiting") list.append(limitStepLine(none ? `Waiting for its limit to reset. ${nothing}` : "Waiting for its limit to reset.", "", "gap"));
    else if (none) list.append(limitStepLine(nothing, "", "gap"));
    list.append(...loop.steps.map((step) => limitStepLine(limitModel(step), limitProvider(step), "")));
  }
  return list;
}

function limitCheckText(loop) {
  const times = loop.steps.map((s) => s.check.at).filter(Boolean).sort();
  const failed = loop.steps.some((s) => s.check.result === "failed");
  const never = loop.steps.filter((s) => s.check.result === "never").length;
  if (!times.length) return "Never checked";
  if (failed) return `${limitClock(times[0])}, a step failed`;
  return never ? `${limitClock(times[0])}, ${never} not checked` : `${limitClock(times[0])}, passed`;
}

function limitPermission(loop) {
  const names = [...new Set(loop.steps.map((s) => s.permissionText || s.permission || "Unknown"))];
  if (names.length === 1) return `${names[0][0].toUpperCase()}${names[0].slice(1)}${loop.steps.length > 1 ? " on every step" : ""}`;
  return loop.steps.map((s) => `${limitModel(s)}: ${s.permissionText || s.permission || "unknown"}`).join(" · ");
}

function limitCopy(command) {
  const wrap = el("span", "lp-command");
  const copy = el("button", "lp-link", "Copy");
  copy.type = "button";
  copy.setAttribute("aria-label", "Copy command");
  copy.addEventListener("click", async () => {
    copy.textContent = (await copyText(command)) ? "Copied" : "Not copied";
  });
  wrap.append(el("code", "", command), copy);
  return wrap;
}

function limitDetails(loop, id) {
  const more = el("div", "lp-more");
  more.id = id;
  const facts = document.createElement("dl");
  const fact = (label, value, link) => {
    const row = el("div");
    const dd = document.createElement("dd");
    dd.append(...(Array.isArray(value) ? value : [value]));
    if (link) {
      dd.classList.add("lp-linked");
      const said = el("span");
      said.append(...dd.childNodes);
      dd.replaceChildren(said, link);
    }
    row.append(el("dt", "", label), dd);
    facts.append(row);
  };
  const here = limitsState.can.has(loop.key);
  if (loop.state !== "watched") {
    for (const gap of loop.gaps) {
      if (gap.code === "held") continue;
      const value = [el("span", "", gap.text === gap.action.label ? gap.text : `${gap.text} ${gap.action.label}`)];
      if (gap.action.command && !(here && ["check_now", "add_step", "set_going_back"].includes(gap.action.code))) value.push(limitCopy(gap.action.command));
      const act = ["no_fallback", "does_not_come_back"].includes(gap.code) && !(limitRowAct(loop) && gap === loop.gaps[0]) ? limitAct(loop, gap) : null;
      const link = act ? el("button", "lp-link", act.label) : null;
      if (link) {
        link.type = "button";
        link.setAttribute("aria-label", `${act.name || act.label}: ${limitTitle(loop)}`);
        link.addEventListener("click", act.run);
      }
      fact("To fix", value, link);
    }
  } else if (loop.gaps[0]) {
    fact("To let it move", loop.gaps[0].action.label);
  }
  if (["held", "paused"].includes(loop.state)) {
    const open = el("a", "lp-link", "Open in Work");
    open.href = `work?loop=${encodeURIComponent(loop.key)}`;
    open.setAttribute("aria-label", `Open in Work: ${limitTitle(loop)}`);
    fact("To resume", "Resume it when it should carry on.", open);
  }
  if (loop.runsIn) fact("Runs in", loop.runsIn.text);
  if (loop.steps.length) {
    const own = loop.steps.some((s) => s.lanes.ownModel);
    const list = { default: "Default list", own: "Own list", profile: loop.listName ? `List “${loop.listName}”` : "Named list" }[loop.list] || "Unknown list";
    const edit = here || limitsState.old ? el(here ? "button" : "a", "lp-link", "Edit") : null;
    if (here) {
      edit.type = "button";
      edit.addEventListener("click", () => openLimitsEditor(loop.key));
    } else if (edit) {
      edit.href = loop.list === "default" ? "#h-routes-standard" : `routes?loop=${encodeURIComponent(loop.key)}`;
    }
    if (edit) edit.setAttribute("aria-label", `Edit fallbacks of ${limitTitle(loop)}`);
    fact("Fallbacks", own ? `${list}, lanes on their own models` : list, edit);
    const onRow = limitActs[loop.gaps[0]?.code]?.label === "Check now" && limitStatus(loop).kind === "gap";
    const check = here && !onRow ? el("button", "lp-link", "Check now") : null;
    if (check) {
      check.type = "button";
      check.setAttribute("aria-label", `Check now: ${limitTitle(loop)}`);
      check.addEventListener("click", () => openLimitsCheck(loop.key));
    }
    fact("Last check", limitCheckText(loop), check);
  }
  if (limitsState.why.has(loop.key) && loop.state !== "watched") {
    const below = el("button", "lp-link", "Open below");
    below.type = "button";
    below.setAttribute("aria-label", `Open below: ${limitTitle(loop)}`);
    below.addEventListener("click", () => {
      const to = document.querySelector(`[data-route-loop="${CSS.escape(loop.key)}"]`) || document.getElementById("h-routes-loops");
      to.scrollIntoView({ block: "center" });
      const name = to.querySelector(".routes-loop-name") || to;
      if (!name.hasAttribute("tabindex")) name.tabIndex = -1;
      name.focus({ preventScroll: true });
    });
    fact("To edit", limitsState.why.get(loop.key), below);
  }
  if (loop.subscriptionSwitching) fact("Tried first", "Another Claude subscription with room");
  for (const entry of loop.skipped) if (entry.code !== "in_use_now") fact("Not used", `${limitModel(entry)}: ${entry.text}`);
  const first = loop.now && limitFirst(loop.now);
  for (const limit of (loop.now && loop.now.limits) || []) if (limit !== first) fact(limit.label, limitUse(limit));
  if (loop.caps) fact("New conversations", `${loop.caps.newConversations.used} of ${loop.caps.newConversations.max} used`);
  if (loop.steps.some((s) => s.kind === "headless")) fact("On a move", "A fresh session starts with a brief");
  if (loop.steps.length) fact("Permission", limitPermission(loop));
  const last = loop.history.find((h) => h.kind === "move");
  if (last) fact("Last move", `${limitClock(last.at)} · ${last.from} to ${last.to}`);
  more.append(facts);
  const extra = limitExtra(loop);
  if (extra) more.append(extra);
  return more;
}

function limitNames() {
  const names = new Map();
  for (const loop of limitsState.doc.loops) for (const route of [loop.now, ...loop.steps, ...loop.skipped]) if (route && route.model && route.modelName) names.set(route.model, route.modelName);
  return names;
}

function limitExtra(loop) {
  if (loop.state === "watched") return null;
  const lp = routesState.doc && routesState.doc.loops.find((l) => l.key === loop.key);
  const can = lp && routesState.canEdit && Array.isArray(lp.can) ? lp.can : [];
  const extra = el("details", "lp-extra");
  extra.open = limitsState.more.has(loop.key);
  extra.addEventListener("toggle", () => {
    if (extra.open) limitsState.more.add(loop.key);
    else limitsState.more.delete(loop.key);
  });
  const summary = document.createElement("summary");
  summary.append(limitIcon("open"), "More", el("span", "visually-hidden", ` about ${limitTitle(loop)}`));
  const facts = document.createElement("dl");
  const fact = (label, value, edit) => {
    const row = el("div");
    const dd = document.createElement("dd");
    dd.append(value);
    if (edit) dd.append(edit);
    row.append(el("dt", "", label), dd);
    facts.append(row);
  };
  if (loop.steps.length && loop.state !== "unknown" && !limitStillStates[loop.state]) fact("What if", limitWhatIf(loop));
  if (lp) {
    const wakes = lp.sendAllowance;
    if (wakes) {
      const text = wakes.unreadable ? "Can't be read" : wakes.configured ? `${wakes.used} of ${wakes.max} used` : `${wakes.used} used, no limit`;
      fact("Wakes", el("span", "", text), can.includes("set_send_allowance") ? loopNumberEdit(lp, "allowance") : null);
    }
    if (lp.timing) fact("Kept for you", limitReserve(lp.timing), can.includes("set_timing_reserve") ? loopNumberEdit(lp, "reserve") : null);
    fact("Moves at a limit", lp.handoff === "on" ? "On" : "Off");
    if (lp.first && lp.first.switchAt) fact("Leaves early", `At ${formatRouteSwitchPct(lp.first.switchAt)} use of ${limitModel({ ...lp.first, modelName: limitNames().get(lp.first.model) })}`);
  } else if (routesState.doc && routesState.doc.omitted > 0) {
    fact("Wakes and timing", "Not read: this device has more loops than one read lists.");
  }
  if (!facts.children.length) return null;
  extra.append(summary, facts);
  return extra;
}

function limitReserve(timing) {
  const share = timing.reserve && parseFloat(timing.reserve) > 0 ? `${timing.reserve} of usage` : "None";
  const line = el("span", "", timing.active ? share : `${share}, timing is off`);
  const text = "The timing reserve: the share of a usage window kept for your own use. Timing never plans to spend it. It moves up to a stronger model only while more than this would be left.";
  line.append(" ", ...awayNote("What is kept for you", timing.active ? text : `${text} It does nothing while timing is off.`));
  return line;
}

function limitFullName(route) {
  return route.provider === "claude-code" ? limitModel(route) : `${limitProvider(route)} ${limitModel(route)}`.trim();
}

function limitWhy(step) {
  return step.reason.code === "never_checked" ? `${limitFullName(step)} has never been checked.` : `${limitFullName(step)}: ${step.reason.text}`;
}

function limitAnswer(loop, used) {
  const left = loop.steps.filter((step) => !used.has(step.rank));
  const moves = loop.outcome === "next";
  const winner = moves ? left.find((step) => step.ready) : null;
  if (winner) {
    const passed = left.slice(0, left.indexOf(winner));
    return { said: `It moves to step ${winner.rank}, ${limitFullName(winner)}.`, why: passed.map((step) => `Not step ${step.rank}: ${limitWhy(step)}`) };
  }
  const resets = limitClock(loop.now && limitFirst(loop.now)?.resetsAt);
  if (!left.length) return { said: `Nothing takes over.${resets ? ` The limit resets ${resets}.` : ""}`, why: [] };
  const own = left.filter((step) => !["ready", "passed"].includes(step.reason.code));
  if (own.length) return { said: `${moves ? "Nothing takes over" : "Nothing moves yet"}: ${limitWhy(own[0])}`, why: own.slice(1).map((step) => `Not step ${step.rank}: ${limitWhy(step)}`) };
  return { said: `Nothing moves yet. ${loop.gaps[0]?.text || loop.summary}`, why: [] };
}

function limitWhatIf(loop) {
  const form = el("div", "lp-what");
  const set = el("fieldset");
  set.append(el("legend", "", "If these are used up too"));
  const result = el("div", "lp-result");
  result.setAttribute("role", "status");
  const used = limitsState.used.get(loop.key) || new Set();
  const show = () => {
    const { said, why } = limitAnswer(loop, used);
    const list = el("ul");
    list.append(...why.map((text) => el("li", "", text)));
    result.replaceChildren(el("p", "said", said), ...(why.length ? [list] : []), el("p", "", "Only a preview. Nothing changes."));
  };
  for (const step of loop.steps) {
    const label = el("label", "lp-use");
    const box = document.createElement("input");
    box.type = "checkbox";
    box.value = String(step.rank);
    box.checked = used.has(step.rank);
    box.addEventListener("change", () => {
      if (box.checked) used.add(step.rank);
      else used.delete(step.rank);
      limitsState.used.set(loop.key, used);
      show();
    });
    label.append(box, `Step ${step.rank}: ${limitFullName(step)}`);
    set.append(label);
  }
  form.append(set, result);
  show();
  return form;
}

const limitActs = {
  does_not_come_back: { label: "Choose", name: "Choose after reset", run: (key) => openLimitsEditor(key, true) },
  no_fallback: { label: "Set up", edit: "Edit", run: (key) => openLimitsEditor(key) },
  never_checked: { label: "Check now", run: (key) => openLimitsCheck(key) },
  check_failed: { label: "Check now", run: (key) => openLimitsCheck(key) },
  check_too_old: { label: "Check now", run: (key) => openLimitsCheck(key) },
};

function limitAct(loop, gap) {
  if (gap?.code === "does_not_come_back" && gap.action.code !== "set_going_back") return null;
  const act = gap && limitsState.can.has(loop.key) ? limitActs[gap.code] : null;
  return act && { name: act.name, label: (loop.skipped.length && act.edit) || act.label, run: () => act.run(loop.key) };
}

const limitRowAct = (loop) => (limitStatus(loop).kind === "gap" ? limitAct(loop, loop.gaps[0]) : null);

function limitRow(loop, twins) {
  const row = el("li", "lp-row");
  row.dataset.limitLoop = loop.key;
  const status = limitStatus(loop);
  const id = `lp-more-${loop.key}`;
  const main = el("div", "lp-main");
  const toggle = el("button", "lp-open");
  toggle.type = "button";
  toggle.setAttribute("aria-label", `Details of ${limitTitle(loop)}`);
  toggle.setAttribute("aria-controls", id);
  toggle.append(limitIcon("open"));
  const more = limitDetails(loop, id);
  const setOpen = (on) => {
    toggle.setAttribute("aria-expanded", String(on));
    more.hidden = !on;
    if (on) limitsState.open.add(loop.key);
    else limitsState.open.delete(loop.key);
  };
  toggle.addEventListener("click", () => setOpen(more.hidden));
  setOpen(limitsState.open.has(loop.key));
  const name = el("div", "lp-name");
  name.append(el("h3", "", limitTitle(loop)));
  const since = limitClock(loop.stateSince);
  let words = limitStateWords[loop.state] || limitStillStates[loop.state] || loop.stateText;
  if (loop.state === "held" && since) words = `On hold since ${since}`;
  if (twins && loop.runsIn) words = `${words} · ${loop.runsIn.text}`;
  name.append(el("small", "", words));
  const now = el("div", "lp-now");
  if (loop.now) {
    const first = limitFirst(loop.now);
    now.append(el("span", "visually-hidden", "Runs now: "), el("b", "", limitModel(loop.now)));
    now.append(el("small", "", first ? `${first.label} ${limitUse(first)}` : "Usage unknown"));
  } else {
    now.append(el("small", "", "Unknown"));
  }
  const end = el("div", "lp-end");
  end.append(el("span", `chip ${status.cls}`.trim(), status.label));
  const act = limitRowAct(loop);
  if (act) {
    const button = limitsButton(act.label, "small", act.run);
    button.setAttribute("aria-label", `${act.name || act.label}: ${limitTitle(loop)}`);
    end.append(button);
  }
  main.append(toggle, name, now, limitSteps(loop), end);
  row.append(main, more);
  return row;
}

function limitGone(doc) {
  const shown = new Set(doc.loops.map((l) => l.key));
  const words = { off: "Off", completed: "Finished", archived: "Archived" };
  const routes = routesState.doc ? orderedLoops(routesState.doc.loops, routesState.dir) : [];
  const gone = routes.filter((e) => e.retired && !shown.has(e.loop.key)).map((e) => ({ key: e.loop.key, title: e.title, text: e.reason || "Retired" }));
  const known = new Set(gone.map((g) => g.key));
  const hidden = doc.notShown && Array.isArray(doc.notShown.loops) ? doc.notShown.loops : [];
  for (const l of hidden) if (!known.has(l.key) && !shown.has(l.key)) gone.push({ key: l.key, title: limitTitle(l), text: words[l.state] || l.state });
  return gone;
}

function limitDefaultText() {
  const list = routesState.doc && routesState.doc.standard;
  if (!list) return "";
  if (!["ok", "missing"].includes(list.state)) return "can't be read.";
  const names = limitNames();
  const steps = (list.routes || []).filter((r) => !r.disabled).map((r) => limitFullName({ ...r, modelName: names.get(r.model) }));
  const shown = steps.filter((name, i) => steps.indexOf(name) === i);
  return shown.length ? `${shown.join(", then ")}.` : "not set up.";
}

function limitRetired(gone) {
  const more = el("details", "lp-retired");
  more.dataset.limitsRetired = "";
  more.open = limitsState.retired;
  more.addEventListener("toggle", () => {
    limitsState.retired = more.open;
  });
  const summary = document.createElement("summary");
  summary.append(limitIcon("open"), `Retired (${gone.length})`);
  const list = el("ul", "lp-rows");
  for (const g of gone) {
    const li = el("li", "lp-gone");
    li.dataset.limitLoop = g.key;
    const name = el("div", "lp-name");
    const title = el("h3", "", g.title);
    title.tabIndex = -1;
    const why = g.text === "Archived" ? "" : limitsState.why.get(g.key);
    name.append(title, el("small", "", why ? `${g.text}. ${why}` : g.text));
    const head = el("div", "lp-gone-head");
    head.append(name);
    if (limitsState.can.has(g.key)) {
      const edit = limitsButton("Edit", "small", () => openLimitsEditor(g.key));
      edit.setAttribute("aria-label", `Edit fallbacks of ${g.title}`);
      head.append(edit);
    }
    li.append(head);
    const extra = limitExtra({ key: g.key, title: g.title, state: "off", steps: [] });
    if (extra) {
      const more = el("div", "lp-more");
      more.append(extra);
      li.append(more);
    }
    list.append(li);
  }
  const box = el("div", "lp-box");
  box.append(list);
  more.append(summary, box);
  return more;
}

function limitLinked(root) {
  const key = linkedRouteLoop();
  if (!key || limitsState.old) return;
  const row = root.querySelector(`[data-limit-loop="${CSS.escape(key)}"]`);
  if (row) row.setAttribute("aria-current", "true");
  else if (routesState.doc) {
    const line = el("p", "calm-line", routesState.doc.omitted > 0 ? "That loop is not among those shown." : "No such loop. Showing all loops.");
    line.dataset.noSuchLoop = "";
    root.querySelector(".lp-head").after(line);
  } else return;
  if (limitsState.revealed) return;
  limitsState.revealed = true;
  if (location.hash || (document.activeElement && document.activeElement !== document.body)) return;
  (row || root.querySelector("[data-no-such-loop]")).scrollIntoView({ block: "center", inline: "nearest" });
  if (row) (row.querySelector(".lp-open") || row.querySelector("h3")).focus({ preventScroll: true });
}

function limitCounts(loops) {
  const count = (kind) => loops.filter((l) => limitStatus(l).kind === kind).length;
  const gaps = count("gap");
  const ready = count("ready");
  const still = count("still");
  return [gaps ? `${gaps} ${gaps === 1 ? "needs" : "need"} a fix` : "", ready ? `${ready} ready` : "", still ? `${still} won't move` : ""].filter(Boolean).join(" · ");
}

function limitFocusAt(root, active) {
  const row = active?.closest("[data-limit-loop]");
  if (!row) return () => {};
  const parts = (from) => [...from.querySelectorAll(".lp-extra :is(button, input, summary)")];
  const at = parts(row).indexOf(active);
  return () => {
    const now = root.querySelector(`[data-limit-loop="${CSS.escape(row.dataset.limitLoop)}"]`);
    if (!now) return;
    const same = at < 0 ? null : parts(now)[at];
    const to = same && same.tagName === active.tagName ? same : now.querySelector(".lp-open");
    to?.focus({ preventScroll: true });
  };
}

function renderLimitsPlan(doc) {
  const root = document.querySelector("[data-limits]");
  if (!root) return;
  const order = { gap: 0, ready: 1, still: 2 };
  const rank = (loop) => order[limitStatus(loop).kind] * 2 + (loop.state === "waiting" ? 0 : 1);
  const sorted = doc.loops.toSorted((a, b) => rank(a) - rank(b));
  const gone = limitGone(doc);
  const linked = limitsState.revealed ? "" : linkedRouteLoop();
  if (sorted.some((l) => l.key === linked)) limitsState.open.add(linked);
  if (sorted.some((l) => l.key === linked && l.role === "other")) limitsState.others = true;
  if (gone.some((g) => g.key === linked)) limitsState.retired = true;
  const titles = new Map();
  for (const loop of sorted) titles.set(limitTitle(loop), (titles.get(limitTitle(loop)) || 0) + 1);
  const others = sorted.filter((l) => l.role === "other");
  const coordinators = sorted.filter((l) => l.role !== "other");
  const rows = (loops) => {
    const box = el("div", "lp-box");
    const list = el("ul", "lp-rows");
    list.append(...loops.map((l) => limitRow(l, titles.get(limitTitle(l)) > 1)));
    box.append(list);
    return box;
  };
  const head = el("div", "lp-head");
  const title = el("h2", "", "When a limit hits");
  title.id = "h-limits";
  head.append(title);
  if (sorted.length) head.append(el("p", "", limitCounts(sorted)));
  if (limitsState.edit) {
    const edit = limitsButton("Edit fallbacks", "small", () => openLimitsEditor(""));
    edit.dataset.limitsEdit = "";
    head.append(edit);
  }
  const active = root.contains(document.activeElement) ? document.activeElement : null;
  const focusBack = limitFocusAt(root, active);
  const editFocused = active?.matches("[data-limits-edit]");
  const parts = [head];
  if (limitsState.failed) parts.push(readFailedLine("Can't read what can be changed here.", { reason: limitsState.failed, retry: loadLimitsPlan }));
  if (!doc.complete) parts.push(el("p", "error-line", doc.problem || "Not every coordinator could be read."));
  parts.push(coordinators.length ? rows(coordinators) : el("p", "calm-line", "No coordinators yet."));
  if (others.length) {
    const more = el("details", "lp-others");
    more.open = others.some((l) => limitStatus(l).kind === "gap") || (limitsState.others ?? others.length <= 5);
    more.addEventListener("toggle", () => {
      limitsState.others = more.open;
    });
    const summary = document.createElement("summary");
    summary.append(limitIcon("open"), `Other loops (${others.length})`);
    more.append(summary, rows(others));
    parts.push(more);
  }
  if (doc.basis && sorted.length) parts.push(el("p", "lp-basis", doc.basis));
  const standard = limitsState.edit || limitsState.old ? "" : limitDefaultText();
  if (standard) {
    const line = el("p", "lp-default", `Default list: ${standard}`);
    line.dataset.limitsDefault = "";
    parts.push(line);
  }
  if (gone.length) parts.push(limitRetired(gone));
  root.replaceChildren(...parts);
  root.querySelector(".lp-end .btn")?.classList.add("primary");
  root.hidden = false;
  if (editFocused) root.querySelector("[data-limits-edit]")?.focus({ preventScroll: true });
  focusBack();
  limitLinked(root);
}

async function readLimitsPlan() {
  const info = await readSessionInfo();
  await identifiersReady;
  const names = info && info.changes !== "remote" && identifiersWanted();
  return readDoc(`limits/plan${names ? "?identifiers=1" : ""}`, (doc) => Array.isArray(doc.loops) && Boolean(doc.default));
}

async function readLimitsCan() {
  const info = await readSessionInfo();
  const none = { can: new Set(), why: new Map(), edit: false, fixed: false, missing: false, failed: "" };
  if (!info || !info.person || !info.form || info.changes !== "all") return none;
  const { doc, reason } = await readLimitsSetup(false);
  if (reason === "HTTP 404") return { ...none, missing: true };
  if (reason === "HTTP 403") return none;
  if (!doc) return { can: limitsState.can, why: limitsState.why, edit: limitsState.edit, fixed: limitsState.fixed, missing: false, failed: reason };
  const can = new Set(doc.loops.filter((l) => l.can).map((l) => l.key));
  const why = new Map(doc.loops.filter((l) => !l.can && l.list !== "none").map((l) => [l.key, l.text || "It can't be changed here."]));
  const fixed = doc.default.can === false;
  return { can, why, edit: Boolean(can.size || !fixed), fixed, missing: false, failed: "" };
}

function limitsFixed(doc, why) {
  const hidden = doc.notShown && Array.isArray(doc.notShown.loops) ? doc.notShown.loops : [];
  return doc.loops.some((l) => l.state !== "watched" && why.has(l.key)) || hidden.some((l) => l.state !== "archived" && why.has(l.key));
}

async function loadLimitsPlan() {
  const root = document.querySelector("[data-limits]");
  if (!root) return;
  const read = ++limitsState.read;
  const reading = readLimitsCan();
  const [answer] = await Promise.all([readLimitsPlan(), readLimitTitles()]);
  const soon = await Promise.race([reading, new Promise((resolve) => setTimeout(resolve, 400))]);
  if (read !== limitsState.read) return;
  if (!soon && answer.doc) {
    limitsState.doc = answer.doc;
    renderLimitsPlan(answer.doc);
    root.querySelector(".lp-head").after(el("p", "calm-line", "Reading what can be changed here…"));
  }
  const setup = soon || (await reading);
  if (read !== limitsState.read) return;
  if (answer.doc) {
    limitsState.old = setup.missing;
    limitsState.edit = setup.edit;
    limitsState.keep = Boolean(answer.doc) && (setup.fixed || limitsFixed(answer.doc, setup.why));
    limitsState.doc = answer.doc;
    limitsState.at = Date.now();
    limitsState.can = setup.can;
    limitsState.failed = setup.failed;
    limitsState.why = setup.why;
    limitsState.fixed = setup.fixed;
    limitsState.missing = false;
    renderLimitsPlan(answer.doc);
    for (const { key } of answer.doc.loops) document.querySelector(`[data-route-loop="${CSS.escape(key)}"] .routes-loop-edits`)?.remove();
    showOldRoutes();
    if (location.hash === "#h-routes-standard" && !limitsState.old && !limitsState.fixed) {
      history.replaceState(null, "", "#when-a-limit-hits");
      if (limitsState.edit) openLimitsEditor("");
      else root.scrollIntoView();
    }
    return;
  }
  if (answer.reason === "HTTP 404") {
    limitsState.none = true;
    root.hidden = true;
    limitsState.missing = limitsState.old = true;
    showOldRoutes();
    return;
  }
  if (!limitsState.doc) {
    const title = el("h2", "", "When a limit hits");
    title.id = "h-limits";
    const head = el("div", "lp-head");
    head.append(title);
    root.replaceChildren(head);
  }
  root.querySelector(".error-line[data-read-failed]")?.remove();
  root.querySelector(".lp-head").after(readFailedLine("Can't read this.", { reason: answer.reason, at: limitsState.at, retry: loadLimitsPlan }));
  root.hidden = false;
}

async function limitsPlanDoc() {
  if (limitsState.none) return null;
  if (!limitsState.doc || Date.now() - limitsState.at > 60000) {
    limitsState.pending ||= readLimitsPlan().finally(() => {
      limitsState.pending = null;
    });
    const { doc, reason } = await limitsState.pending;
    limitsState.none = reason === "HTTP 404";
    limitsState.doc = doc || null;
    limitsState.at = Date.now();
  }
  return limitsState.doc;
}

async function limitSummarySync() {
  if (!document.querySelector("[data-limit-summary]")) return;
  await limitsPlanDoc();
  const line = document.querySelector("[data-limit-summary]");
  const loop = line && limitsState.doc && limitsState.doc.loops.find((l) => l.key === line.dataset.limitSummary);
  if (!loop) return;
  const link = el("a", "", "When a limit hits");
  link.href = "routes#when-a-limit-hits";
  line.replaceChildren(loop.summary, " ", link);
  line.hidden = false;
}

const coordinatorsCount = (n, others) => `${n} ${others ? "loop" : "coordinator"}${n === 1 ? "" : "s"}`;

const limitsLaneText = (step) => (step.lanes && typeof step.lanes.text === "string" ? step.lanes.text : "");
const limitsLanesApart = (steps) => steps.some((s) => limitsLaneText(s) || (s.lanes && s.lanes.model));

const limitsMayChange = () => document.body.dataset.mode !== "remote" && document.body.dataset.person !== "false" && (document.body.dataset.changes || "all") === "all";

const limitsReview = { dialog: null, run: 0, busy: false, request: null, settled: false, others: false, refused: false, onSaved: null, onClose: null };

async function limitsPost(path, body) {
  const info = await readSessionInfo();
  if (!info || !info.form) return { ok: false, sent: false, error: "Looptender did not answer. Nothing was sent." };
  try {
    const response = await fetch(new URL(path, api), {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json", Accept: "application/json", "X-Keepgoing-Form": info.form },
      body: JSON.stringify(body),
    });
    const raw = (await response.text()).trim();
    const data = parseReplyBody(raw);
    const error = response.ok ? "" : (data && typeof data.error === "string" && data.error) || raw || `HTTP ${response.status}`;
    return { ok: response.ok && Boolean(data), sent: true, answered: true, status: response.status, code: data && data.code, data, error };
  } catch {
    return { ok: false, sent: true, answered: false, error: "" };
  }
}

const limitsNothing = (error, what) => (/\bnothing was /i.test(error) ? error : `${error || "Looptender did not answer."} Nothing was ${what}.`);

function limitsAskedStep({ account, provider, model, effort, kind, permission, off, lanes, switchAt }) {
  const step = { account, provider, model, effort, kind, permission, off, switchAt };
  if (lanes && lanes.keep) step.lanes = { keep: true };
  else if (lanes && lanes.model) step.lanes = { model: lanes.model, effort: lanes.effort };
  return step;
}

function limitsReviewShow(title, parts, buttons) {
  const { dialog } = limitsReview;
  const heading = el("h2", "", title);
  heading.id = "lp-review-title";
  heading.tabIndex = -1;
  const foot = el("div", "lp-foot");
  foot.append(...buttons);
  dialog.replaceChildren(heading, ...parts, foot);
  dialog.scrollTop = 0;
  heading.focus({ preventScroll: true });
}

function limitsButton(label, cls, act) {
  const button = el("button", `btn${cls ? ` ${cls}` : ""}`, label);
  button.type = "button";
  button.addEventListener("click", act);
  return button;
}

function limitsReviewClose() {
  if (!limitsReview.busy) limitsReview.dialog.close();
}

const limitsOthersLast = (rows) => ({ first: rows.filter((r) => !r.other), others: rows.filter((r) => r.other) });

const limitsApart = { new_conversation: "in a new conversation", headless: "in a session of its own" };

function limitsRows(rows, line) {
  const list = el("ul", "lp-each");
  const { first, others } = limitsOthersLast(rows);
  for (const row of [...first, ...others]) {
    if (row === others[0]) list.append(el("li", "lp-others", "Other loops"));
    const li = document.createElement("li");
    li.append(limitNamed("b", row), line(row));
    list.append(li);
  }
  return list;
}

const limitsHad = (row) => (!row.before || row.before === "No fallbacks" ? "Had no fallbacks." : `Had ${row.before}.`);

function limitsRest(row) {
  const had = limitsHad(row);
  const text = row.text || "";
  return text.startsWith(had) ? text.slice(had.length).trim() : text;
}

const limitsChanges = (row) => (row && Array.isArray(row.changes) ? row.changes : []);

function limitsChangeLine(row, shared) {
  if (row.change === "refused") return el("span", "no", `Will not change. ${row.text || ""}`.trim());
  const back = row.goBack?.text;
  const lines = limitsChanges(row);
  const changes = back && !lines.includes(back) ? [...lines, back].join(" ") : lines.join(" ");
  if (row.change === "same") return el("span", "", ["No change.", limitsRest(row), back].filter(Boolean).join(" "));
  if (changes && row.before === row.after) return el("span", "", `Same steps. ${changes} ${limitsRest(row)}`.trim());
  if (shared) return el("span", "", `${row.text || ""} ${changes}`.trim());
  const wrap = el("span");
  wrap.append(el("span", "lp-was", `Before: ${row.before || "No fallbacks"}`), el("span", "", `After: ${row.after}`));
  const rest = `${limitsRest(row)} ${changes}`.trim();
  if (rest) wrap.append(el("span", "lp-was", rest));
  return wrap;
}

function limitsReviewPreview(answer, note) {
  const { preview } = answer;
  const { request } = limitsReview;
  const parts = [];
  if (note) parts.push(el("p", "lp-note", note));
  limitsReview.others = preview.loops.some((row) => row.other && row.change === "changed");
  if (preview.lead) {
    const lead = el("p", "lp-lead");
    lead.append(el("small", "", `When a limit hits, ${limitsReview.others ? "loops" : "coordinators"} go to`), preview.lead);
    parts.push(lead);
  }
  if (Array.isArray(preview.notes)) parts.push(...preview.notes.map((text) => el("p", "lp-lanes", text)));
  const following = request.default && preview.default && Array.isArray(preview.default.loops) ? preview.default.loops : [];
  const rows = [...preview.loops, ...following.filter((f) => !preview.loops.some((row) => row.key === f.key))];
  if (rows.length) parts.push(limitsRows(rows, (row) => limitsChangeLine(row, Boolean(preview.lead) && (!row.after || row.after === preview.lead))));
  if (preview.allows.length) {
    const allow = el("div", "lp-allow");
    for (const item of preview.allows) {
      const p = document.createElement("p");
      p.append(el("b", "", item.title), ` ${item.text}`);
      allow.append(p);
    }
    parts.push(allow);
  }
  const said = new Set(rows.flatMap(limitsChanges));
  const apart = limitsChanges(preview.default).filter((text) => !said.has(text)).map((text) => ` ${text}`).join("");
  const changed = preview.loops.filter((row) => row.change === "changed").length;
  limitsReview.refused = [...rows, preview.default || {}].some((row) => row.change === "refused");
  const can = Boolean(answer.confirmation);
  const save = limitsButton(!can ? "Nothing to save" : changed ? `Save for ${coordinatorsCount(changed, limitsReview.others)}` : "Save default list", "primary", () => limitsReviewSave(answer.confirmation));
  save.disabled = !can;
  const standard = preview.default;
  if (standard && request.loops.length && (request.default || standard.change === "changed")) {
    const label = el("label", "lp-new");
    const box = document.createElement("input");
    box.type = "checkbox";
    box.checked = request.default;
    box.addEventListener("change", async () => {
      request.default = box.checked;
      save.disabled = true;
      await limitsReviewPrepare("", true);
      limitsReview.dialog.querySelector(".lp-new input")?.focus({ preventScroll: true });
    });
    const text = el("span", "", "Use this for new coordinators too");
    text.append(el("small", request.default && standard.change === "refused" ? "no" : "", `${standard.text}${request.default ? apart : ""}`));
    label.append(box, text);
    parts.push(label);
  } else if (standard && !request.loops.length && standard.change === "refused") parts.push(el("p", "lp-said no", `The default list stays as it is.${following.some((row) => row.change === "refused") ? "" : ` ${standard.text}`}`));
  else if (standard && !request.loops.length) parts.push(el("p", "lp-said", `${standard.text}${standard.before && !following.length ? ` ${limitsHad(standard)}` : ""}${apart}`));
  const own = request.onOwn && !can && limitsReview.refused;
  const instead = own && limitsButton("Edit as its own list", "", () => {
    request.onOwn();
    limitsReviewClose();
  });
  limitsReviewShow("Review", parts, [limitsButton("Back", "", limitsReviewClose), instead || save]);
}

function limitsReviewProblem(text, retry, title) {
  const line = el("p", "error-line", text);
  line.setAttribute("role", "alert");
  const buttons = [limitsButton("Back", "", limitsReviewClose)];
  if (retry) buttons.push(limitsButton("Try again", "primary", retry));
  limitsReviewShow(title || "Review", [line], buttons);
}

async function limitsReviewPrepare(note, quiet) {
  const run = ++limitsReview.run;
  const { loops, steps, change, follow, goBack, default: standard } = limitsReview.request;
  if (!quiet) limitsReviewShow("Review", [el("p", "calm-line", "Preparing…")], [limitsButton("Back", "", limitsReviewClose)]);
  const body = { loops, goBack };
  if (follow) body.useDefault = true;
  else if (change) Object.assign(body, { change, default: standard || undefined });
  else if (steps.length) Object.assign(body, { steps, default: standard });
  const answer = await limitsPost("limits/prepare", body);
  if (run !== limitsReview.run || !limitsReview.dialog.open) return;
  if (answer.ok && answer.data.preview && Array.isArray(answer.data.preview.loops) && Array.isArray(answer.data.preview.allows)) limitsReviewPreview(answer.data, note);
  else limitsReviewProblem(limitsNothing(answer.error, "changed"), () => limitsReviewPrepare(""));
}

async function limitsReviewSave(confirmation) {
  limitsReview.busy = true;
  for (const control of limitsReview.dialog.querySelectorAll("button, input")) control.disabled = true;
  limitsReview.dialog.querySelector(".btn.primary").textContent = "Saving…";
  const answer = await limitsPost("limits/confirm", { confirmation });
  limitsReview.busy = false;
  if (answer.status === 409 && ["changed", "expired"].includes(answer.code)) {
    await limitsReviewPrepare(answer.code === "changed" ? "Something changed since you reviewed this. Nothing was saved; this is the new review." : "That review had expired. Nothing was saved; this is a new one.");
    return;
  }
  limitsState.at = 0;
  loadLimitsPlan();
  limitSummarySync();
  if (!answer.sent || (answer.answered && !answer.ok && answer.status < 500)) {
    limitsReviewProblem(limitsNothing(answer.error, "changed"), answer.code === "busy" ? () => limitsReviewPrepare("") : null);
    return;
  }
  limitsReview.settled = true;
  if (!answer.ok || !Array.isArray(answer.data.results)) {
    limitsReviewProblem("Looptender did not confirm this, so it is not known what was saved. Look at When a limit hits before trying again.", null);
    return;
  }
  limitsReviewResults(answer.data);
}

function limitsReviewResults(done) {
  const kept = done.results.filter((r) => r.outcome === "saved");
  const saved = kept.length;
  const loops = kept.filter((r) => r.key).length;
  const bad = done.results.filter((r) => ["refused", "unknown"].includes(r.outcome)).length;
  if (saved && limitsReview.onSaved) limitsReview.onSaved(loops ? `Saved for ${coordinatorsCount(loops, limitsReview.others)}.` : "Default list saved.");
  const parts = [];
  if (done.summary && !bad) parts.push(el("p", "lp-lead", done.summary));
  parts.push(limitsRows(done.results, (row) => el("span", ["refused", "unknown"].includes(row.outcome) ? "no" : "", row.text)));
  const buttons = [limitsButton("Done", done.check ? "" : "primary", limitsReviewClose)];
  if (done.check) {
    parts.push(el("p", "", done.check.text));
    buttons.push(limitsButton("Check now", "primary", () => limitsCheckNow(done.check.loops, null, done.check.requests)));
  }
  limitsReviewShow(!bad ? "Saved" : saved ? "Some were not saved" : "Not saved", parts, buttons);
}

async function limitsCheckNow(loops, prepared, shown) {
  limitsReview.busy = true;
  limitsReviewShow("Checking…", [el("p", "calm-line", "This can take a minute.")], []);
  const ready = prepared || (await limitsPost("limits/check/prepare", { loops }));
  if (ready.ok && !prepared && ready.data.requests !== shown) {
    limitsReview.busy = false;
    limitsReviewShow("Check now", [el("p", "lp-note", "What would be checked changed. Nothing was sent."), el("p", "", ready.data.text)], [limitsButton("Done", "", limitsReviewClose), limitsButton("Check now", "primary", () => limitsCheckNow(loops, ready))]);
    return;
  }
  const answer = ready.ok ? await limitsPost("limits/check/confirm", { confirmation: ready.data.confirmation }) : ready;
  limitsReview.busy = false;
  loadLimitsPlan();
  const close = [limitsButton("Done", "primary", limitsReviewClose)];
  if (answer.status === 409 && answer.code === "changed") {
    await limitsCheckNow(loops);
    return;
  }
  if (answer.ok && Array.isArray(answer.data.results)) {
    const failed = answer.data.results.some((r) => r.outcome !== "passed");
    limitsReviewShow(failed ? "Some steps are not ready" : "Ready", [limitsRows(answer.data.results, (row) => el("span", row.outcome === "passed" ? "" : "no", row.text))], close);
    return;
  }
  const line = el("p", "error-line", ready.ok && !answer.answered ? "Looptender did not answer, so a check may have run. Look at the last check on Routes before trying again." : limitsNothing(answer.error, "checked"));
  line.setAttribute("role", "alert");
  limitsReviewShow("Not checked", [line], close);
}

function limitsReviewDialog() {
  if (limitsReview.dialog) return;
  limitsReview.dialog = document.getElementById("lp-review");
  limitsReview.dialog.addEventListener("cancel", (event) => {
    if (limitsReview.busy) event.preventDefault();
  });
  limitsReview.dialog.addEventListener("close", () => {
    const { onClose, settled } = limitsReview;
    limitsReview.onClose = null;
    if (onClose) onClose(settled);
  });
}

function openLimitsReview(request) {
  if (!limitsMayChange()) return;
  limitsReviewDialog();
  limitsReview.request = { loops: request.loops, steps: request.steps.map(limitsAskedStep), goBack: request.goBack, change: request.change, default: Boolean(request.default), follow: Boolean(request.follow), onOwn: request.onOwn };
  limitsReview.onSaved = request.onSaved || null;
  limitsReview.onClose = request.onClose || null;
  limitsReview.busy = limitsReview.settled = limitsReview.refused = false;
  limitsReview.dialog.showModal();
  limitsReviewPrepare("");
}

async function openLimitsCheck(key) {
  limitsReviewDialog();
  limitsEditor.back = key;
  limitsReview.onClose = limitsFocusBack;
  limitsReview.busy = false;
  const run = ++limitsReview.run;
  const cancel = () => limitsButton("Cancel", "", limitsReviewClose);
  limitsReview.dialog.showModal();
  limitsReviewShow("Check now", [el("p", "calm-line", "Preparing…")], [cancel()]);
  const ready = await limitsPost("limits/check/prepare", { loops: [key] });
  if (run !== limitsReview.run || !limitsReview.dialog.open) return;
  if (!ready.ok) {
    limitsReviewProblem(limitsNothing(ready.error, "sent"), null, "Check now");
    return;
  }
  limitsReviewShow("Check now", [el("p", "", ready.data.text)], [cancel(), limitsButton("Check now", "primary", () => limitsCheckNow([key], ready))]);
}

const limitsEditor = { dialog: null, body: null, status: null, read: 0, doc: null, reviewing: false, back: "" };

const limitsPermissions = { "accept-edits": "Edit files only", auto: "Auto", full: "Full: any file, any command" };
const limitsMaxSteps = 16;

const limitsNames = (names) => (names.length < 2 ? names.join("") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`);
const limitsShort = (title) => title.replace(/ · Coordinator$/, "");
const limitsAccountOf = (step) => limitsEditor.doc.accounts.find((a) => a.account && a.account === step.account);
const limitsStepKey = (step) => [step.provider, step.model.toLowerCase(), step.account || "", step.kind || ""].join("\n");
const limitsInBB = (loop) => Boolean(loop.runsIn && loop.runsIn.code === "bb_thread");
const limitsFollowers = () => (limitsState.doc ? limitsState.doc.loops : []).filter((l) => l.list === "default" && l.state !== "watched");
const limitsSameModel = (a, b) => limitsStepKey({ ...a, kind: "" }) === limitsStepKey({ ...b, kind: "" });
const limitsSameKind = (a, b) => (a.kind || "") === (b.kind || "") || (limitsEditor.target === "default" && !(a.kind && b.kind));
const limitsSameStep = (steps, i) => steps.findIndex((s, at) => at < i && s.model && limitsSameModel(s, steps[i]) && limitsSameKind(s, steps[i]));
const limitsMoved = (loop) => Boolean(loop.now && loop.now.firstRoute === false);
function limitsStepName(step) {
  const model = limitsEditor.doc.accounts.flatMap((a) => (a.provider === step.provider ? a.models : [])).find((m) => m.id === step.model);
  return limitModel({ ...step, modelName: (model && model.name) || step.modelName });
}

function limitsStepSaved(step) {
  const { doc, target, ticked } = limitsEditor;
  const lists = target === "default" ? [doc.default.steps] : doc.loops.filter((l) => ticked.has(l.key)).map((l) => l.steps);
  const same = (s) => s.provider === step.provider && s.model === step.model && (!s.kind || !step.kind || s.kind === step.kind);
  return lists.length > 0 && lists.every((steps) => steps.some(same));
}

function limitsAsksPermission(step) {
  const { target, ticked } = limitsEditor;
  if (step.permission || step.asks || limitsEditor.refused) return true;
  const apart = Boolean(limitsApart[step.kind]);
  if (target === "default") {
    const followers = limitsFollowers();
    if (followers.length) return followers.some((l) => limitsInBB(l) && (apart || !l.now || limitsMoved(l) || l.now.provider !== step.provider));
    return (limitsState.doc ? limitsState.doc.loops : []).some(limitsInBB) && (apart || step.provider !== limitsEditor.steps[0].provider);
  }
  const loops = (limitsState.doc ? limitsState.doc.loops : []).filter((l) => ticked.has(l.key));
  return loops.some((l) => apart || !l.now || limitsMoved(l) || l.now.provider !== step.provider || (l.runsIn && l.runsIn.code !== "bb_thread"));
}

function limitsLanesNote(step) {
  if (step.lanes && step.lanes.keep) return "";
  const { doc, target, ticked } = limitsEditor;
  const shown = (l) => !limitsState.doc || limitsState.doc.loops.some((p) => p.key === l.key);
  const chosen = doc.loops.filter((l) => shown(l) && (target === "default" ? l.list === "default" : ticked.has(l.key)));
  const plan = new Map((limitsState.doc ? limitsState.doc.loops : []).map((l) => [l.key, l]));
  const goes = (l) => {
    const now = plan.get(l.key);
    if (!now || !now.now) return "";
    if (step.kind === "headless" || (now.runsIn && now.runsIn.code !== "bb_thread")) return "stay";
    if (now.now.provider !== step.provider) return "";
    return limitsMoved(now) || step.kind === "new_conversation" ? "move" : "stay";
  };
  const say = (what, text) => {
    const those = chosen.filter((l) => goes(l) === what);
    if (!those.length) return "";
    return those.length === chosen.length ? `L${text}` : `${limitsNames(those.map((l) => limitsShort(limitTitle(l))))}: l${text}`;
  };
  return [say("stay", "anes stay on their own model at this step for now."), say("move", "anes are moved under the new conversation and keep their own model and permission.")].filter(Boolean).join(" ");
}

function limitsFromText() {
  const { doc, target, ticked, from } = limitsEditor;
  if (target === "default" || (!ticked.size && !(from && from.edited))) return "";
  const replaces = ticked.size > 1 && doc.loops.some((l) => ticked.has(l.key) && l.steps.length);
  const parts = [];
  if (from && from.edited) parts.push("From the default list you were editing. Nothing is saved until you review it.");
  if (from && from.suggested) parts.push("Suggested. Nothing is saved until you review it.");
  if (replaces) parts.push(from && from.title ? `Starting from ${from.title}'s list. It replaces the list of each one ticked.` : "This replaces the list of each one ticked.");
  return parts.join(" ");
}

function limitsStartSteps() {
  const { doc, target, ticked } = limitsEditor;
  const lists = doc.loops.filter((l) => ticked.has(l.key) && l.steps.length);
  const first = lists.find((l) => l.key === limitsEditor.back) || lists[0];
  const from = target === "default" || !first ? doc.default.steps : first.steps;
  const suggested = target === "chosen" && !first;
  limitsEditor.steps = suggested ? limitsSuggested(from) : from.map((s) => ({ ...s, lanes: s.lanes ? { ...s.lanes } : undefined, asks: Boolean(s.permission), early: s.switchAt > 0 }));
  limitsEditor.editing = -1;
  limitsEditor.from = target === "default" || !ticked.size ? null : first ? { title: limitsShort(limitTitle(first)) } : { suggested: true };
}

function limitsSuggested(steps) {
  const plain = steps.map((s) => ({ ...s, lanes: s.lanes ? { ...s.lanes } : undefined, permission: undefined, asks: false, kind: undefined, switchAt: undefined, early: false, earlyText: undefined }));
  return plain.filter((s, i) => !s.model || plain.findIndex((o) => limitsSameModel(o, s)) === i);
}

function limitsEditorTarget(value) {
  const editor = limitsEditor;
  editor.drafts[editor.target] = { steps: editor.steps, changed: editor.changed, from: editor.from };
  const kept = editor.drafts[value];
  const carried = value === "chosen" && editor.changed ? limitsSuggested(editor.steps) : null;
  Object.assign(editor, { target: value, who: !editor.ticked.size, editing: -1, changed: false });
  if (kept && kept.changed) Object.assign(editor, kept);
  else if (carried) Object.assign(editor, { steps: carried, changed: true, from: { edited: true } });
  else limitsStartSteps();
}

function limitsEditorSay(text) {
  limitsEditor.status.textContent = text;
}

function limitsEditorMove(from, to, action) {
  const { steps } = limitsEditor;
  if (to < 0 || to >= steps.length || from === to) return;
  const [step] = steps.splice(from, 1);
  steps.splice(to, 0, step);
  limitsEditor.changed = true;
  limitsEditor.editing = -1;
  limitsEditorRender(action && `${to === 0 ? "down" : to === steps.length - 1 ? "up" : action}-${to}`);
  limitsEditorSay(`${limitsStepName(step)} is step ${to + 1} of ${steps.length}.`);
}

function limitsSelect(label, mark, options, value, change) {
  const wrap = el("label", "lp-field");
  const select = document.createElement("select");
  select.dataset.at = mark;
  for (const [id, text] of options) select.append(new Option(text, id));
  if (value && !options.some(([id]) => id === value)) select.append(new Option(value, value));
  select.value = value;
  select.addEventListener("change", () => {
    limitsEditor.changed = true;
    change(select.value);
    limitsEditorRender(mark);
  });
  wrap.append(el("span", "", label), select);
  return wrap;
}

function limitsModelField(label, mark, models, value, change) {
  if (models.length) return limitsSelect(label, mark, [...(value ? [] : [["", "Choose"]]), ...models.map((m) => [m.id, m.name || m.id])], value, change);
  const wrap = el("label", "lp-field");
  const input = document.createElement("input");
  input.type = "text";
  input.value = value;
  input.autocomplete = "off";
  input.spellcheck = false;
  input.dataset.at = mark;
  input.addEventListener("input", () => {
    limitsEditor.changed = true;
    change(input.value.trim());
    limitsStepSync(Number(mark.split("-").at(-1)));
  });
  wrap.append(el("span", "", label), input);
  return wrap;
}

function limitsStepSync(i) {
  const { body, steps } = limitsEditor;
  body.querySelector(`[data-step="${i}"] > .lp-step-text`).replaceWith(limitsStepText(steps[i], i));
  body.querySelector(".lp-foot").replaceWith(limitsEditorFoot());
}

function limitsEarlyKept(step) {
  const { doc, target, ticked } = limitsEditor;
  if (step.switchAt !== undefined || target === "default" || !step.model) return "";
  const kept = doc.loops.flatMap((l) => {
    const had = ticked.has(l.key) && l.steps.find((s) => limitsStepKey(s) === limitsStepKey(step) && s.switchAt > 0);
    return had ? [`${limitsShort(limitTitle(l))} keeps ${formatRouteSwitchPct(had.switchAt)}.`] : [];
  });
  return kept.join(" ");
}

function limitsEarlyField(step, i) {
  const alone = !limitsEditor.steps.some((s, at) => at !== i && !s.off);
  if (alone && !step.early && !step.switchAt && step.earlyText === undefined) return "";
  const wrap = el("label", "lp-field");
  const input = document.createElement("input");
  input.type = "text";
  input.inputMode = "numeric";
  input.maxLength = 4;
  input.autocomplete = "off";
  input.dataset.at = `early-${i}`;
  input.value = step.earlyText ?? (step.switchAt > 0 ? String(Math.round(step.switchAt * 100)) : "");
  const mark = () => input.setAttribute("aria-invalid", String(step.earlyText !== undefined));
  mark();
  const box = el("div", "lp-noted lp-early");
  const small = el("small", "", [alone ? "Does nothing here: there is no other step to go to." : "Then the first other step that is ready takes over. Empty: no early leaving set here.", limitsEarlyKept(step)].filter(Boolean).join(" "));
  small.id = `lp-early-note-${i}`;
  input.setAttribute("aria-describedby", small.id);
  input.addEventListener("input", () => {
    const text = input.value.trim().replace(/\s*%$/, "");
    const share = text === "" ? 0 : /^\d{1,3}$/.test(text) && Number(text) <= 100 ? Number(text) % 100 : NaN;
    limitsEditor.changed = true;
    step.earlyText = Number.isNaN(share) ? text : undefined;
    if (!Number.isNaN(share)) step.switchAt = text || step.early ? share / 100 : undefined;
    mark();
    limitsStepSync(i);
  });
  wrap.append(el("span", "", "Leave this model early at, % used"), input);
  box.append(wrap, small);
  return box;
}

function limitsStepForm(step, i) {
  const form = el("div", "lp-form");
  const { accounts } = limitsEditor.doc;
  const providers = new Map(accounts.map((a) => [a.provider, limitProvider(a)]));
  if (!providers.has(step.provider)) providers.set(step.provider, limitProvider(step));
  const places = accounts.filter((a) => a.account).map((a) => [`${a.provider}\n${a.account}`, `${limitProvider(a)} · ${a.label}`]);
  for (const [provider, name] of providers) places.push([`${provider}\n`, `${name} · its usual account`]);
  const account = limitsAccountOf(step);
  const models = (account || accounts.find((a) => a.provider === step.provider) || { models: [] }).models;
  const efforts = (id) => {
    const known = models.find((m) => m.id === id);
    return [["", "Default"], ...(known ? known.efforts : ["low", "medium", "high"]).map((e) => [e, e])];
  };
  const keep = (value, id) => (efforts(id).some(([e]) => e === value) ? value : "");
  form.append(
    limitsSelect("Account", `account-${i}`, places, `${step.provider}\n${step.account || ""}`, (value) => {
      const [provider, id] = value.split("\n");
      if (provider !== step.provider) Object.assign(step, { model: "", modelName: "", effort: "", kind: undefined, permission: undefined, asks: false, lanes: undefined, switchAt: undefined, early: false, earlyText: undefined });
      const to = accounts.find((a) => a.provider === provider) || {};
      Object.assign(step, { provider, account: id || undefined, usual: !id, providerName: to.providerName || step.providerName, accountLabel: undefined });
    }),
    limitsModelField("Model", `model-${i}`, models, step.model, (value) => {
      step.model = value;
      step.modelName = "";
      step.effort = keep(step.effort, value);
    }),
    limitsSelect("Effort", `effort-${i}`, efforts(step.model), step.effort || "", (value) => (step.effort = value)),
  );
  const lanes = step.lanes || {};
  const mode = lanes.keep ? "keep" : lanes.model ? "own" : "";
  const lanesField = limitsSelect("Lanes", `lanes-${i}`, [["", "Same model"], ...(limitsEditor.target === "default" && mode !== "keep" ? [] : [["keep", "Keep their own"]]), ["own", "Another model"]], mode, (value) => {
    step.lanes = value === "keep" ? { keep: true } : value === "own" ? { model: step.model, effort: step.effort } : undefined;
  });
  const lanesBox = el("div", "lp-noted");
  lanesBox.append(lanesField);
  const lanesNote = limitsLanesNote(step);
  if (lanesNote) {
    const small = el("small", "", lanesNote);
    small.id = `lp-lanes-note-${i}`;
    lanesBox.append(small);
    lanesField.querySelector("select").setAttribute("aria-describedby", small.id);
  }
  form.append(lanesBox);
  if (mode === "own") {
    form.append(
      limitsModelField("Lane model", `lane-model-${i}`, models, lanes.model, (value) => Object.assign(lanes, { model: value, effort: keep(lanes.effort, value) })),
      limitsSelect("Lane effort", `lane-effort-${i}`, efforts(lanes.model), lanes.effort || "", (value) => (lanes.effort = value)),
    );
  }
  if (limitsAsksPermission(step)) {
    const standard = limitsEditor.target === "default";
    const alone = standard && !limitsFollowers().length;
    const none = alone ? [] : [["", limitsStepSaved(step) ? "Leave as it is" : "Same as now or lower"]];
    form.append(limitsSelect("Permission", `permission-${i}`, [...none, ...Object.entries(limitsPermissions)], step.permission || (alone ? "accept-edits" : ""), (value) => (step.permission = value || undefined)));
  }
  form.append(limitsEarlyField(step, i));
  const end = el("div", "lp-form-end");
  const use = el("label", "lp-use");
  const box = document.createElement("input");
  box.type = "checkbox";
  box.checked = !step.off;
  box.dataset.at = `use-${i}`;
  box.addEventListener("change", () => {
    step.off = !box.checked || undefined;
    limitsEditor.changed = true;
    limitsEditorRender(`use-${i}`);
  });
  use.append(box, "Use this step");
  const remove = limitsButton("Remove", "small", () => {
    const [gone] = limitsEditor.steps.splice(i, 1);
    limitsEditor.changed = true;
    limitsEditor.editing = -1;
    limitsEditorRender(limitsEditor.steps.length ? `edit-${Math.min(i, limitsEditor.steps.length - 1)}` : "add");
    limitsEditorSay(`${limitsStepName(gone)} removed.`);
  });
  end.append(use, remove);
  form.append(end);
  return form;
}

function limitsStepText(step, i) {
  const { steps } = limitsEditor;
  const name = step.model ? limitsStepName(step) : "New step";
  const text = el("div", "lp-step-text");
  const title = el("b");
  title.append(el("span", "visually-hidden", `Step ${i + 1}: `), name);
  const account = limitsAccountOf(step);
  const lanes = step.lanes || {};
  const about = [limitProvider(step), account ? account.label : step.accountLabel, lanes.keep ? "lanes keep their own model" : lanes.model ? `lanes on ${limitsStepName({ ...lanes, provider: step.provider })}` : ""];
  if (step.permission && limitsAsksPermission(step)) about.push({ full: "full permission", auto: "auto permission", "accept-edits": "edits files only" }[step.permission]);
  if (limitsApart[step.kind]) about.push(limitsApart[step.kind]);
  if (step.switchAt > 0) about.push(`leaves early at ${formatRouteSwitchPct(step.switchAt)}`);
  if (step.off) about.push("off");
  text.append(title, el("small", "", about.filter(Boolean).join(" · ")));
  const twin = limitsSameStep(steps, i);
  if (twin >= 0) text.append(el("small", "gap", `Same model as step ${twin + 1}, so it can't help.`));
  return text;
}

function limitsStepItem(step, i) {
  const { steps, editing } = limitsEditor;
  const name = step.model ? limitsStepName(step) : "New step";
  const li = el("li", `lp-step${step.off ? " off" : ""}`);
  li.dataset.step = String(i);
  const grip = el("span", "lp-grip");
  grip.setAttribute("aria-hidden", "true");
  grip.append(limitIcon("grip"));
  grip.draggable = true;
  const text = limitsStepText(step, i);
  const act = el("div", "lp-act");
  for (const [action, to, label] of [["up", i - 1, "Move up"], ["down", i + 1, "Move down"]]) {
    const button = el("button");
    button.type = "button";
    button.dataset.at = `${action}-${i}`;
    button.setAttribute("aria-label", `${label}: ${name}`);
    button.disabled = to < 0 || to >= steps.length;
    button.append(limitIcon(action));
    button.addEventListener("click", () => limitsEditorMove(i, to, action));
    act.append(button);
  }
  const open = editing === i;
  const edit = limitsButton(open ? "Done" : "Edit", "small", () => {
    limitsEditor.editing = open ? -1 : i;
    limitsEditorRender(open ? `edit-${i}` : `account-${i}`);
  });
  edit.dataset.at = `edit-${i}`;
  edit.setAttribute("aria-expanded", String(open));
  edit.setAttribute("aria-label", `${open ? "Done" : "Edit"}: ${name}`);
  act.append(edit);
  li.append(grip, text, act);
  if (open) li.append(limitsStepForm(step, i));
  grip.addEventListener("dragstart", (event) => {
    limitsEditor.drag = i;
    li.classList.add("dragging");
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", "");
    event.dataTransfer.setDragImage(li, 12, 20);
  });
  const clear = () => li.classList.remove("before", "after");
  li.addEventListener("dragover", (event) => {
    const from = limitsEditor.drag;
    if (from < 0 || from === i) return;
    event.preventDefault();
    li.classList.add(from < i ? "after" : "before");
  });
  li.addEventListener("dragleave", (event) => {
    if (!li.contains(event.relatedTarget)) clear();
  });
  li.addEventListener("drop", (event) => {
    if (limitsEditor.drag < 0) return;
    event.preventDefault();
    limitsEditorMove(limitsEditor.drag, i);
  });
  grip.addEventListener("dragend", () => {
    limitsEditor.drag = -1;
    for (const item of limitsEditor.body.querySelectorAll(".lp-step")) item.classList.remove("dragging", "before", "after");
  });
  return li;
}

function limitsPickList(pick, ticked, change) {
  const list = el("ul", "lp-picks");
  const { first: main, others } = limitsOthersLast(pick);
  const first = main.filter((p) => !p.apart);
  const apart = main.filter((p) => p.apart);
  for (const p of [...first, ...apart, ...others]) {
    if (p === others[0]) list.append(el("li", "lp-others", "Other loops"));
    const li = el("li", first.length && p === apart[0] ? "apart" : "");
    const label = document.createElement("label");
    const box = document.createElement("input");
    box.type = "checkbox";
    box.checked = ticked.has(p.key);
    box.disabled = Boolean(p.fixed);
    box.dataset.at = `pick-${p.key}`;
    box.addEventListener("change", () => {
      if (box.checked) ticked.add(p.key);
      else ticked.delete(p.key);
      change(`pick-${p.key}`);
    });
    const text = document.createElement("span");
    text.append(limitNamed("span", p));
    if (p.text) text.append(el("small", "", p.text));
    if (p.after) text.append(el("small", "", `Would have ${p.after}.`));
    label.append(box, text);
    li.append(label);
    list.append(li);
  }
  return list;
}

function limitsEditorWho() {
  const { doc, ticked } = limitsEditor;
  const plan = new Map((limitsState.doc ? limitsState.doc.loops : []).map((l) => [l.key, l]));
  const pick = doc.loops
    .filter((l) => ticked.has(l.key) || (plan.has(l.key) ? plan.get(l.key).role !== "other" : !plan.size))
    .map((l) => {
      const now = plan.get(l.key);
      const state = now ? limitStateWords[now.state] || limitStillStates[now.state] || l.stateText : l.stateText;
      const text = l.can === false ? l.text : [state, now && now.now ? limitModel(now.now) : "", { default: "default list", own: "own list", none: "no fallbacks" }[l.list]].filter(Boolean).join(" · ");
      return { key: l.key, title: l.title, text, other: l.other, fixed: l.can === false, apart: l.can === false || Boolean(now && limitStillStates[now.state]) };
    });
  const who = el("details", "lp-who");
  who.open = limitsEditor.who;
  who.addEventListener("toggle", () => {
    limitsEditor.who = who.open;
  });
  const names = doc.loops.filter((l) => ticked.has(l.key)).map((l) => limitsShort(limitTitle(l)));
  const summary = document.createElement("summary");
  summary.dataset.at = "who";
  summary.append(limitIcon("open"), !names.length ? "Choose coordinators" : names.length < 4 ? names.join(", ") : coordinatorsCount(names.length));
  const set = el("fieldset", "lp-pickset");
  set.append(
    el("legend", "visually-hidden", "Which coordinators"),
    limitsPickList(pick, ticked, (mark) => {
      if (!limitsEditor.changed) limitsStartSteps();
      limitsEditorRender(mark);
    }),
  );
  who.append(summary, set);
  return who;
}

function limitsSingleLoop() {
  const { target, ticked, doc } = limitsEditor;
  return target === "chosen" && ticked.size === 1 ? doc.loops.find((l) => ticked.has(l.key)) : null;
}

function limitsAfterReset(parts) {
  const { doc, ticked, choices } = limitsEditor;
  const loop = limitsSingleLoop();
  if (!loop?.goBack) {
    if (ticked.size > 1 && doc.loops.some((l) => ticked.has(l.key) && l.goBack)) {
      parts.push(el("p", "lp-back-note", "Choose one coordinator at a time to change what happens after the reset."));
    }
    return;
  }
  const { can, chosen, by, text } = loop.goBack;
  if (!can) {
    parts.push(el("p", "lp-back-note", text));
    return;
  }
  const group = el("fieldset", "lp-back");
  group.append(el("legend", "", "After the reset"));
  const selected = choices.get(loop.key) || (chosen ? by : loop.list === "none" ? "automatic" : "");
  for (const [value, label] of [["automatic", "Go back to the first pick by itself"], ["person", "Stay until I move it"]]) {
    const option = document.createElement("label");
    const radio = document.createElement("input");
    radio.type = "radio";
    radio.name = "lp-back";
    radio.value = value;
    radio.checked = value === selected;
    if (radio.checked || (!selected && value === "automatic")) radio.dataset.at = "back";
    radio.addEventListener("change", () => choices.set(loop.key, value));
    option.append(radio, label);
    group.append(option);
  }
  parts.push(group);
}

function limitsEditorRender(mark) {
  const { body, dialog, doc, steps, target, ticked } = limitsEditor;
  const top = dialog.scrollTop;
  const title = el("h2", "", "Fallbacks");
  title.id = "lp-edit-title";
  title.tabIndex = -1;
  const which = el("fieldset", "lp-which");
  which.append(el("legend", "visually-hidden", "Which list"));
  for (const [value, text] of [["default", "Default list"], ["chosen", "Chosen coordinators"]]) {
    const label = document.createElement("label");
    const radio = document.createElement("input");
    radio.type = "radio";
    radio.name = "lp-which";
    radio.checked = target === value;
    radio.dataset.at = `which-${value}`;
    radio.addEventListener("change", () => {
      limitsEditorTarget(value);
      limitsEditorRender(`which-${value}`);
    });
    label.append(radio, text);
    which.append(label);
  }
  const parts = [title, which];
  if (target === "chosen") parts.push(limitsEditorWho());
  else {
    const standard = routesState.doc && routesState.doc.standard;
    const about = [doc.default.state === "missing" ? "Not set up yet." : "", standard && standard.defaultRouteOrder ? "Linked to account order on Accounts." : ""].filter(Boolean).join(" ");
    if (about) parts.push(el("p", "lp-from", about));
  }
  const from = limitsFromText();
  if (from) parts.push(el("p", "lp-from", from));
  const list = el("ol", "lp-edit");
  let last = null;
  steps.forEach((step, i) => {
    const place = `${step.provider}\n${step.account || ""}`;
    if (place !== last) {
      const before = steps[i - 1];
      const account = before && before.provider === step.provider && limitsAccountOf(before);
      const used = !before ? "the model it runs on" : before.provider !== step.provider ? limitProvider(before) : account ? account.label : `the ${limitProvider(before)} account before`;
      list.append(el("li", "when", `If ${used} is used up${before ? " too" : ""}`));
    }
    last = place;
    list.append(limitsStepItem(step, i));
  });
  if (steps.length) parts.push(list);
  else parts.push(el("p", "calm-line", "No steps yet. At a limit it stops and waits."));
  const add = limitsButton("Add step", "small", () => {
    const { accounts } = limitsEditor.doc;
    const account = accounts.find((a) => !steps.some((s) => s.provider === a.provider)) || (steps.length && limitsAccountOf(steps.at(-1))) || accounts[0];
    steps.push({ provider: account ? account.provider : "claude-code", providerName: account ? account.providerName : "Claude Code", account: account && account.account, usual: !(account && account.account), model: "", effort: "" });
    limitsEditor.editing = steps.length - 1;
    limitsEditor.changed = true;
    limitsEditorRender(`model-${steps.length - 1}`);
  });
  add.classList.add("lp-add");
  add.dataset.at = "add";
  add.disabled = steps.length >= limitsMaxSteps;
  const acts = el("div", "lp-acts");
  acts.append(add);
  if (target === "chosen" && doc.default.steps.length && doc.loops.some((l) => ticked.has(l.key) && l.list !== "default")) {
    const follow = limitsButton("Use the default list…", "small", () => limitsEditorReview(true));
    follow.dataset.at = "follow";
    acts.append(follow);
  }
  parts.push(acts);
  const omitted = Number(routesState.doc && routesState.doc.addAccountsOmitted) || 0;
  if (omitted) {
    const line = el("p", "lp-omitted", `${omitted} metered or local ${omitted === 1 ? "account is" : "accounts are"} not listed. Add ${omitted === 1 ? "it" : "them"} with `);
    line.append(el("code", "", "looptender routes add --billing"), ".");
    parts.push(line);
  }
  if (target === "chosen") limitsAfterReset(parts);
  parts.push(limitsEditorFoot());
  body.replaceChildren(...parts);
  dialog.scrollTop = top;
  if (mark) (body.querySelector(`[data-at="${CSS.escape(mark)}"]`) || title).focus({ preventScroll: mark === "title" });
}

function limitsEditorFoot() {
  const { dialog, doc, steps, target, ticked } = limitsEditor;
  const bad = steps.findIndex((s) => s.earlyText !== undefined);
  const twin = steps.findIndex((s, i) => s.model && limitsSameStep(steps, i) >= 0);
  const why =
    target === "default" && doc.default.can === false
      ? doc.default.text || "The default list can't be changed here."
      : target === "default" && doc.default.steps.some((s) => !s.kind)
      ? "This Looptender does not say how each step starts, so the default list can't be changed here. Update it first."
      : target === "chosen" && !ticked.size
      ? "Choose at least one coordinator."
      : !steps.length
        ? "Add at least one step."
        : steps.some((s) => !s.model || (s.lanes && !s.lanes.keep && !s.lanes.model))
          ? "Choose a model for each step."
          : twin >= 0
            ? `Step ${twin + 1} repeats an earlier model. Change or remove it.`
            : bad >= 0
              ? `Step ${bad + 1}: leaving early takes a whole number from 1 to 99, or nothing.`
              : "";
  const foot = el("div", "lp-foot");
  const review = limitsButton("Review", "primary", () => limitsEditorReview(false));
  review.dataset.at = "review";
  review.disabled = Boolean(why);
  if (why) {
    const line = el("p", "lp-why", why);
    line.id = "lp-why";
    review.setAttribute("aria-describedby", line.id);
    foot.append(line);
  }
  foot.append(limitsButton("Cancel", "", () => dialog.close()), review);
  return foot;
}

function limitsEditorReview(follow) {
  const { target, ticked, steps, doc, dialog } = limitsEditor;
  const loop = limitsSingleLoop();
  const goBack = loop ? limitsEditor.choices.get(loop.key) : undefined;
  const onlyBack = goBack && !limitsEditor.changed && loop.steps.length > 0;
  limitsEditor.reviewing = true;
  dialog.close();
  openLimitsReview({
    loops: target === "default" ? [] : doc.loops.filter((l) => ticked.has(l.key)).map((l) => l.key),
    default: target === "default",
    follow,
    onOwn: follow
      ? () => {
          Object.assign(limitsEditor, { steps: limitsSuggested(doc.default.steps), changed: true, from: { suggested: true }, editing: -1 });
          follow = false;
        }
      : null,
    goBack,
    steps: follow || onlyBack ? [] : steps.map((s) => ({ ...s, account: s.account || (s.usual ? "usual" : undefined) })),
    onClose: (settled) => {
      limitsEditor.reviewing = false;
      if (settled) {
        limitsFocusBack();
        return;
      }
      limitsEditor.refused = limitsEditor.refused || limitsReview.refused;
      dialog.showModal();
      limitsEditorRender(follow ? "follow" : "review");
    },
  });
}

function limitsFocusBack() {
  const root = document.querySelector("[data-limits]");
  const row = limitsEditor.back && root && root.querySelector(`[data-limit-loop="${CSS.escape(limitsEditor.back)}"]`);
  const to = row ? row.querySelector(".lp-end .btn") || row.querySelector(".lp-open") : root && root.querySelector("[data-limits-edit]");
  if (to) to.focus();
}

async function openLimitsEditor(key, focusBack = false) {
  const editor = limitsEditor;
  if (!editor.dialog) {
    editor.dialog = document.getElementById("lp-edit");
    editor.body = el("div");
    editor.status = el("p", "visually-hidden");
    editor.status.setAttribute("role", "status");
    editor.dialog.append(editor.body, editor.status);
    editor.dialog.addEventListener("close", () => {
      if (!editor.reviewing) limitsFocusBack();
    });
  }
  const read = ++editor.read;
  Object.assign(editor, { choices: new Map(), back: key || "", target: key ? "chosen" : "default", ticked: new Set(key ? [key] : []), who: false, steps: [], editing: -1, changed: false, drafts: {}, drag: -1, reviewing: false, refused: false });
  const title = el("h2", "", "Fallbacks");
  title.id = "lp-edit-title";
  title.tabIndex = -1;
  const foot = el("div", "lp-foot");
  foot.append(limitsButton("Cancel", "", () => editor.dialog.close()));
  editor.body.replaceChildren(title, el("p", "calm-line", "Reading…"), foot);
  limitsEditorSay("");
  if (!editor.dialog.open) editor.dialog.showModal();
  title.focus({ preventScroll: true });
  const { doc, reason } = await readLimitsSetup(true);
  if (read !== editor.read || !editor.dialog.open) return;
  if (!doc) {
    editor.body.querySelector(".calm-line").replaceWith(readFailedLine("Can't read the fallbacks.", { reason, retry: () => openLimitsEditor(key, focusBack) }));
    return;
  }
  editor.doc = doc;
  limitsStartSteps();
  limitsEditorRender(focusBack ? "back" : "title");
}

const readLimitsSetup = (handles) => readDoc(`limits/setup${handles ? "?identifiers=1" : ""}`, (doc) => Array.isArray(doc.loops) && Array.isArray(doc.accounts) && Boolean(doc.default) && Array.isArray(doc.default.steps));

const askBackOnly = (setup) => Boolean(setup.goBack && !setup.steps.length && !setup.change);
const askSetupOne = (setup) => askBackOnly(setup) || Boolean(setup.op && setup.op !== "replace");

function validAskSetup(setup) {
  const text = (value) => typeof value === "string" && Boolean(value);
  if (!setup || typeof setup !== "object" || setup.kind !== "fallbacks" || !Array.isArray(setup.pick) || !Array.isArray(setup.steps)) return false;
  if (!setup.pick.every((p) => p && text(p.key) && text(p.title))) return false;
  if (!setup.steps.every((s) => s && text(s.provider) && text(s.model))) return false;
  if (setup.goBack !== undefined && (!["automatic", "person"].includes(setup.goBack) || setup.default)) return false;
  const one = askSetupOne(setup);
  if (one && !setup.question && !(text(setup.changeText) && (askBackOnly(setup) || (setup.change && typeof setup.change === "object")))) return false;
  if (setup.question) return text(setup.question.text) && Array.isArray(setup.question.choices) && setup.question.choices.every((c) => c && text(c.label) && text(c.say));
  return (setup.pick.length > 0 || setup.default === true) && (one || setup.steps.length > 0);
}

function askSetupQuestion(node, state, question) {
  if (typeof question.lead === "string" && question.lead) node.append(el("p", "said", question.lead));
  node.append(el("h3", "", question.text));
  const options = el("div", "lp-opts");
  for (const choice of question.choices) {
    const button = el("button", "", choice.label);
    button.type = "button";
    button.setAttribute("aria-pressed", String(state.said === choice.say));
    button.disabled = Boolean(state.said);
    if (choice.note) button.append(el("small", "", choice.note));
    button.addEventListener("click", async () => {
      if (ask.pending || state.said) return;
      state.said = choice.say;
      for (const other of options.children) other.disabled = true;
      button.setAttribute("aria-pressed", "true");
      if (await askSend({ question: choice.say, ...(ask.conv ? { conversation: ask.conv } : {}) })) return;
      state.said = "";
      for (const other of options.children) other.disabled = false;
      button.setAttribute("aria-pressed", "false");
    });
    options.append(button);
  }
  node.append(options);
}

const askGuesses = { coordinator: "who is meant", op: "what to change", effort: "the effort", lanes: "the lanes" };

function askGuessed(node, setup, parts) {
  const words = parts.filter((p) => Array.isArray(setup.guessed) && setup.guessed.includes(p)).map((p) => askGuesses[p]);
  if (words.length) node.append(el("p", "lp-guess", `A guess: ${words.length > 1 ? `${words.slice(0, -1).join(", ")} and ${words.at(-1)}` : words[0]}.`));
}

function askSetupFixed() {
  const { mode, person, changes } = document.body.dataset;
  if (mode !== "remote" && person !== "false" && changes === "controls") return "To change fallbacks, open Loop controls and follow the steps for full access.";
  return "To change this, open Studio yourself on the device it runs on.";
}

function askSetupNode(exID, setup) {
  const node = el("div", "lp-ask");
  node.dataset.askSetup = exID;
  if (!ask.setups.has(exID)) ask.setups.set(exID, { ticked: new Set(setup.pick.filter((p) => p.ticked && p.can !== false).map((p) => p.key)), said: "", done: "" });
  const state = ask.setups.get(exID);
  if (setup.question) {
    askSetupQuestion(node, state, setup.question);
    return node;
  }
  const one = askSetupOne(setup);
  const allowed = limitsMayChange();
  const done = el("p", "lp-done", state.done);
  done.setAttribute("role", "status");
  const review = limitsButton("Review", "primary", () => {
    openLimitsReview({
      loops: setup.pick.filter((p) => state.ticked.has(p.key)).map((p) => p.key),
      steps: setup.steps,
      goBack: setup.goBack,
      change: one ? setup.change : undefined,
      default: setup.default === true,
      onSaved: (text) => {
        state.done = text;
        const now = document.querySelector(`[data-ask-setup="${CSS.escape(exID)}"] .lp-done`);
        if (now) now.textContent = text;
      },
    });
  });
  review.disabled = !state.ticked.size && setup.default !== true;
  const group = el("fieldset", "lp-pickset");
  group.append(el("legend", "", "Which coordinators"));
  askGuessed(group, setup, ["coordinator"]);
  const pick = setup.pick.map((p) => ({ ...p, after: one && !askBackOnly(setup) && p.can !== false ? p.after : "", apart: !p.ticked, fixed: !allowed || p.can === false }));
  const list = limitsPickList(pick, state.ticked, () => {
    review.disabled = !state.ticked.size && setup.default !== true;
  });
  group.append(list);
  const own = limitsLanesApart(setup.steps);
  const steps = el("ol", "lp-steps");
  for (const step of setup.steps) {
    const lanes = limitsLaneText(step) || (step.lanes && step.lanes.model ? `Lanes on ${limitModel(step.lanes)}` : "");
    const twice = setup.steps.some((s) => s !== step && s.provider === step.provider && s.model === step.model);
    const line = limitStepLine(limitModel(step), limitProvider(step), "");
    if (twice && limitsApart[step.kind]) line.append(el("em", "lp-lanes", `Works ${limitsApart[step.kind]}`));
    if (lanes) line.append(el("em", "lp-lanes", lanes));
    steps.append(line);
  }
  if (!setup.pick.length) group.hidden = true;
  const newOnly = setup.default === true && !setup.pick.some((p) => p.ticked);
  node.append(group, el("h3", "", one ? setup.changeText : newOnly ? "When a limit hits, new coordinators go to" : own ? "When a limit hits, they go to" : "When a limit hits, they and their lanes go to"));
  askGuessed(node, setup, ["op", "effort", "lanes"]);
  if (!one) node.append(steps);
  if (setup.note) node.append(el("p", "said", setup.note));
  const basis = el("p", "lp-basis");
  basis.hidden = true;
  node.append(basis);
  limitsPlanDoc().then((doc) => {
    if (!doc || !doc.basis) return;
    basis.textContent = doc.basis;
    basis.hidden = false;
  });
  if (allowed) node.append(review, done);
  else node.append(el("p", "said", askSetupFixed()));
  return node;
}

const atLimitClasses = { next: "good", waits: "limit", holds: "attn", held: "attn", stopped: "muted" };

function atLimitParts(a, id, label) {
  const parts = [el("span", `chip ${atLimitClasses[a.kind] || "muted"}`, a.text)];
  if (a.detail) {
    const btn = el("button", "note");
    btn.append(el("span", "note-i", "i"));
    btn.lastChild.setAttribute("aria-hidden", "true");
    btn.type = "button";
    btn.setAttribute("popovertarget", id);
    btn.setAttribute("aria-label", label);
    btn.title = a.detail;
    const pop = el("span", "note-pop", a.detail);
    pop.id = id;
    pop.setAttribute("popover", "");
    parts.push(btn, pop);
  }
  return parts;
}

function atLimitLine(a, id) {
  if (!a || !a.text) return null;
  const p = el("p", "at-limit");
  p.dataset.atLimit = a.kind || "";
  p.append(el("span", "at-limit-label", "At a limit"), ...atLimitParts(a, id, "About what happens at a limit"));
  return p;
}

function orderedLoops(loops, dir) {
  const byKey = new Map(loops.map((lp) => [lp.key, lp]));
  const out = [];
  for (const choice of dir && Array.isArray(dir.loops) ? dir.loops : []) {
    const lp = byKey.get(choice.key);
    if (!lp) continue;
    byKey.delete(choice.key);
    out.push({ loop: lp, title: choice.title || lp.name, name: choice.name || "", detail: choice.detail || "", group: choice.group, retired: Boolean(choice.retired), reason: choice.reason || "", atLimit: choice.atLimit || null });
  }
  for (const lp of byKey.values()) {
    out.push({ loop: lp, title: lp.name, name: "", detail: "", group: "Other loops", retired: false, reason: "", atLimit: null });
  }
  return out;
}

function cardTitle(entry) {
  const prefix = `${entry.group} · `;
  return entry.title.startsWith(prefix) && entry.title.length > prefix.length ? entry.title.slice(prefix.length) : entry.title;
}

function retiredToggle(count, onChange) {
  const label = el("label", "retired-toggle");
  const box = document.createElement("input");
  box.type = "checkbox";
  box.checked = routesState.showRetired;
  box.dataset.showRetired = "";
  box.addEventListener("change", () => onChange(box.checked));
  label.append(box, el("span", "", `Show retired (${count})`));
  return label;
}

function setShowRetired(on) {
  routesState.showRetired = on;
  if (routesState.doc) renderRoutes(routesState.doc, routesState.canEdit, routesState.isRemote);
}

function formatRouteSwitchPct(v) {
  if (v === undefined || v === null || Number(v) <= 0) return "—";
  return `${Math.round(Number(v) * 100)}%`;
}

function routeDisplayName(rt) {
  const parts = [rt.providerName || rt.provider, rt.model].filter(Boolean);
  let out = parts.join(" · ") || "—";
  if (rt.effort) out += ` (${rt.effort})`;
  return out;
}

function appendRouteNameParts(node, rt) {
  const model = rt.model && rt.effort ? `${rt.model} (${rt.effort})` : rt.model;
  const parts = [rt.providerName || rt.provider, model].filter(Boolean);
  if (!parts.length) {
    node.append(routeDisplayName(rt));
    return;
  }
  parts.forEach((part, i) => {
    if (i) node.append(el("span", "visually-hidden", " ·"), " ");
    node.append(el("span", "part", part));
  });
}

function routeSwitchSuffix(rt) {
  return rt.switchAt ? ` · switch ${formatRouteSwitchPct(rt.switchAt)}` : "";
}

function routeSwitchWords(v) {
  const pct = formatRouteSwitchPct(v);
  return pct === "—" ? "no early switch" : pct;
}

function buildRouteSwitchControl(routes, rt, opts) {
  const saved = Number(rt.switchAt) || 0;
  const wrap = el("div", "routes-inline-edit");
  const input = document.createElement("input");
  input.type = "number";
  input.min = "0";
  input.max = "100";
  input.step = "1";
  input.className = "routes-num-input";
  input.value = saved ? String(Math.round(saved * 100)) : "";
  input.defaultValue = input.value;
  input.placeholder = "—";
  input.setAttribute("aria-label", `Switch at percent for ${routeDisplayName(rt)}`);
  input.dataset.routeSwitchInput = String(rt.rank);
  const saveBtn = el("button", "btn quiet small", "Set…");
  saveBtn.type = "button";
  saveBtn.dataset.routeSwitchSave = String(rt.rank);
  saveBtn.setAttribute("aria-label", `Set… switch at for ${routeDisplayName(rt)}`);
  saveBtn.addEventListener("click", () => {
    if (!input.reportValidity()) return;
    for (const other of opts.scope().querySelectorAll("[data-route-switch-input]")) {
      if (other !== input) other.value = other.defaultValue;
    }
    const pct = Number(input.value.trim());
    const edited = input.value === input.defaultValue ? saved : pct / 100;
    const switchAt = {};
    const changes = [];
    for (const r of routes) {
      const before = Number(r.switchAt) || 0;
      const wanted = r.id === rt.id ? edited : before;
      const value = wanted < 1 ? wanted : 0;
      if (value) switchAt[r.id] = value;
      if (value !== before) {
        changes.push(`Switch at for ${routeDisplayName(r)}: ${routeSwitchWords(before)} → ${routeSwitchWords(value)}.`);
      }
    }
    const target = opts.loopKey ? { action: "ladder", loop: opts.loopKey } : { action: "ladder" };
    const prepareBody = {
      ...target,
      order: [...(opts.firstID ? [opts.firstID] : []), ...routes.map((r) => r.id)],
      disabled: routes.filter((r) => r.disabled).map((r) => r.id),
      switchAt,
    };
    if (opts.revision) prepareBody.expectedRevision = opts.revision;
    openStudioActionReview({
      key: opts.loopKey || "routes",
      action: "ladder",
      title: `Update switch at for ${routeDisplayName(rt)}`,
      changeSummary: changes.join(" "),
      preparePath: "routes/prepare",
      confirmPath: "routes/confirm",
      prepareBody,
      confirmBody: target,
      onConfirmed: () => loadRoutes(),
      onConflict: () => loadRoutes(),
    });
  });
  wrap.append(input, el("span", "muted", "%"), saveBtn);
  return wrap;
}

function ownSwitchEditable(lp, routes) {
  return (
    lp.mode === "own" &&
    Array.isArray(lp.can) && lp.can.includes("ladder") &&
    !lp.canReason &&
    Boolean(lp.revision && lp.first && lp.first.id) &&
    routes.every((r) => r.id && !r.notInList && !(r.current && r.disabled))
  );
}

function buildRouteActionButtons(list, index, loopKey, expectedRevision, onDone) {
  const rt = list[index];
  const wrap = el("div", "routes-row-actions");
  if (!rt || !rt.id) return wrap;

  const up = el("button", "btn quiet small", "Up");
  up.type = "button";
  up.disabled = index === 0;
  up.dataset.routeMove = "up";
  up.dataset.routeRank = String(rt.rank);
  up.setAttribute("aria-label", `Move ${routeDisplayName(rt)} up`);
  up.addEventListener("click", () => {
    const prep = { action: "move", id: rt.id, to: index };
    const conf = { action: "move" };
    if (loopKey) {
      prep.loop = loopKey;
      conf.loop = loopKey;
    }
    openStudioActionReview({
      key: loopKey || "routes",
      action: "move",
      title: `Move ${routeDisplayName(rt)} to #${index}`,
      preparePath: "routes/prepare",
      confirmPath: "routes/confirm",
      prepareBody: prep,
      confirmBody: conf,
      onConfirmed: onDone,
    });
  });
  wrap.append(up);

  const down = el("button", "btn quiet small", "Down");
  down.type = "button";
  down.disabled = index === list.length - 1;
  down.dataset.routeMove = "down";
  down.dataset.routeRank = String(rt.rank);
  down.setAttribute("aria-label", `Move ${routeDisplayName(rt)} down`);
  down.addEventListener("click", () => {
    const prep = { action: "move", id: rt.id, to: index + 2 };
    const conf = { action: "move" };
    if (loopKey) {
      prep.loop = loopKey;
      conf.loop = loopKey;
    }
    openStudioActionReview({
      key: loopKey || "routes",
      action: "move",
      title: `Move ${routeDisplayName(rt)} to #${index + 2}`,
      preparePath: "routes/prepare",
      confirmPath: "routes/confirm",
      prepareBody: prep,
      confirmBody: conf,
      onConfirmed: onDone,
    });
  });
  wrap.append(down);

  const toggleAction = rt.disabled ? "on" : "off";
  const toggleBtn = el("button", "btn small", rt.disabled ? "Turn on…" : "Turn off…");
  toggleBtn.type = "button";
  toggleBtn.dataset.routeToggle = toggleAction;
  toggleBtn.dataset.routeRank = String(rt.rank);
  toggleBtn.setAttribute("aria-label", `${rt.disabled ? "Turn on" : "Turn off"} ${routeDisplayName(rt)}`);
  toggleBtn.addEventListener("click", () => {
    const prep = { action: toggleAction, id: rt.id };
    const conf = { action: toggleAction };
    if (loopKey) {
      prep.loop = loopKey;
      conf.loop = loopKey;
    }
    openStudioActionReview({
      key: loopKey || "routes",
      action: toggleAction,
      title: `${rt.disabled ? "Turn on" : "Turn off"} ${routeDisplayName(rt)}`,
      preparePath: "routes/prepare",
      confirmPath: "routes/confirm",
      prepareBody: prep,
      confirmBody: conf,
      onConfirmed: onDone,
    });
  });
  wrap.append(toggleBtn);
  return wrap;
}

function syncPreviewControls(doc) {
  const scopeEl = document.querySelector("[data-rp-scope]");
  const limitedWrap = document.querySelector("[data-rp-limited]");
  if (!scopeEl || !limitedWrap) return;
  const prevScope = scopeEl.value || "standard";
  const opts = [];
  const stdOpt = document.createElement("option");
  stdOpt.value = "standard";
  stdOpt.textContent = "Standard route order";
  opts.push(stdOpt);
  const entries = orderedLoops(Array.isArray(doc.loops) ? doc.loops : [], routesState.dir);
  const groups = new Map();
  let retired = 0;
  for (const entry of entries) {
    if (entry.retired) retired++;
    const value = `loop:${entry.loop.key}`;
    if (entry.retired && !routesState.showRetired && value !== prevScope) continue;
    let group = groups.get(entry.group);
    if (!group) {
      group = document.createElement("optgroup");
      group.label = entry.group;
      groups.set(entry.group, group);
      opts.push(group);
    }
    const opt = document.createElement("option");
    opt.value = value;
    const label = [cardTitle(entry), entry.detail].filter(Boolean).join(" · ");
    opt.textContent = entry.retired ? `${label} (${entry.reason})` : label;
    if (entry.name) opt.title = `Loop name: ${entry.name}`;
    group.append(opt);
  }
  scopeEl.replaceChildren(...opts);

  if ([...scopeEl.options].some((o) => o.value === prevScope)) {
    scopeEl.value = prevScope;
  }
  updatePreviewRankChips();
}

function updatePreviewRankChips() {
  const scopeEl = document.querySelector("[data-rp-scope]");
  const limitedWrap = document.querySelector("[data-rp-limited]");
  if (!scopeEl || !limitedWrap) return;
  const checked = new Set(
    [...limitedWrap.querySelectorAll('input[type="checkbox"]:checked')].map((cb) => cb.value),
  );
  let count = 3;
  const doc = routesState.doc;
  if (doc) {
    const val = scopeEl.value || "standard";
    if (val === "standard") {
      count = Math.max(1, (doc.standard && Array.isArray(doc.standard.routes) ? doc.standard.routes.length : 0) || 3);
    } else if (val.startsWith("loop:")) {
      const key = val.slice(5);
      const lp = (doc.loops || []).find((l) => l.key === key);
      if (lp) {
        count = Math.max(1, (Array.isArray(lp.routes) ? lp.routes.length : 0) || 1);
      }
    }
  }
  const chips = [];
  for (let i = 1; i <= count; i++) {
    const label = el("label", "rp-rank-check");
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.value = String(i);
    cb.checked = checked.has(String(i));
    label.append(cb, el("span", "", `#${i}`));
    chips.push(label);
  }
  limitedWrap.replaceChildren(...chips);
}

function renderRoutesPreview(doc) {
  const resultEl = document.querySelector("[data-routes-preview-result]");
  if (!resultEl) return;
  const plan = doc && doc.plan ? doc.plan : null;
  if (!plan) {
    resultEl.replaceChildren(el("p", "calm-line", "No plan returned."));
    return;
  }
  const nodes = [];
  const head = el("div", "rp-result-head");
  const armed = plan.armed || {};
  const armedCls = armed.state === "armed" ? "good" : armed.state === "exhausted" ? "warn" : "muted";
  head.append(el("span", `chip ${armedCls}`, armed.label || armed.state || "Plan"));
  if (armed.reason) {
    head.append(el("span", "muted", armed.reason));
  }
  nodes.push(head);

  if (plan.simulation) {
    const sim = plan.simulation;
    const verdictBox = el("div", "rp-verdict");
    verdictBox.dataset.rpVerdict = "";
    const outCls = sim.outcome === "switched" ? "attn" : sim.outcome === "stay" ? "good" : "warn";
    verdictBox.append(el("span", `chip ${outCls}`, sim.outcome || "result"));
    verdictBox.append(el("span", "rp-verdict-text", sim.verdict || "No verdict."));
    nodes.push(verdictBox);
    if (sim.fixHint) {
      nodes.push(el("p", "footnote", sim.fixHint));
    }
    if (Array.isArray(sim.steps) && sim.steps.length > 0) {
      const ol = el("ol", "rp-steps");
      for (const st of sim.steps) {
        ol.append(el("li", "", st.label || `${st.action}: ${st.reason}`));
      }
      nodes.push(ol);
    }
  }

  const ladder = Array.isArray(plan.ladder) ? plan.ladder : [];
  if (ladder.length > 0) {
    const wrap = el("div", "scroll");
    wrap.tabIndex = 0;
    wrap.setAttribute("role", "region");
    wrap.setAttribute("aria-label", "Preview ladder");
    const table = el("table", "grid routes-preview-table");
    const thead = document.createElement("thead");
    const hrow = document.createElement("tr");
    for (const col of ["Rank", "Route", "Takeover", "Switch at", "Status"]) {
      const th = el("th", "", col);
      th.scope = "col";
      hrow.append(th);
    }
    thead.append(hrow);
    table.append(thead);
    const tbody = document.createElement("tbody");
    for (const rung of ladder) {
      const tr = document.createElement("tr");
      const rTd = el("td", "num", `#${rung.rank}`);
      rTd.dataset.label = "Rank";
      tr.append(rTd);

      const routeParts = [rung.provider, rung.model].filter(Boolean).join(" · ") || "—";
      const nameTh = el("th", "name", rung.effort ? `${routeParts} (${rung.effort})` : routeParts);
      nameTh.scope = "row";
      tr.append(nameTh);

      const tTd = el("td", "", String(rung.takeover || "—").replace(/_/g, " "));
      tTd.dataset.label = "Takeover";
      tr.append(tTd);

      const sTd = el("td", "num", formatRouteSwitchPct(rung.switchAt));
      sTd.dataset.label = "Switch at";
      tr.append(sTd);

      const stTd = el("td", "");
      stTd.dataset.label = "Status";
      const tone = rung.badgeTone || "muted";
      stTd.append(el("span", `chip ${tone}`, rung.badgeLabel || rung.badge || "—"));
      tr.append(stTd);
      tbody.append(tr);
    }
    table.append(tbody);
    wrap.append(table);
    nodes.push(wrap);
  }
  resultEl.replaceChildren(...nodes);
}

async function runRoutesPreview() {
  const resultEl = document.querySelector("[data-routes-preview-result]");
  const scopeEl = document.querySelector("[data-rp-scope]");
  const hostEl = document.querySelector("[data-rp-host]");
  const limitedWrap = document.querySelector("[data-rp-limited]");
  if (!resultEl || !scopeEl) return;
  const params = new URLSearchParams();
  const val = scopeEl.value || "standard";
  if (val.startsWith("loop:")) {
    params.set("scope", "loop");
    params.set("loop", val.slice(5));
  } else {
    params.set("scope", "standard");
  }
  if (hostEl && hostEl.value) {
    params.set("host", hostEl.value);
  }
  if (limitedWrap) {
    const limited = [...limitedWrap.querySelectorAll('input[type="checkbox"]:checked')].map((cb) => cb.value);
    if (limited.length > 0) params.set("limited", limited.join(","));
  }
  if (!routesState.isRemote && identifiersWanted()) {
    params.set("identifiers", "1");
  }
  resultEl.replaceChildren(el("p", "calm-line", "Evaluating failover plan…"));
  try {
    const res = await fetch(new URL(`routes/preview?${params.toString()}`, api), {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!res.ok) {
      resultEl.replaceChildren(el("p", "error-line", `Plan preview could not be evaluated (HTTP ${res.status}).`));
      return;
    }
    renderRoutesPreview(await res.json());
  } catch {
    resultEl.replaceChildren(el("p", "error-line", "Looptender did not answer."));
  }
}

const routeAddReasonText = {
  conversation_loop: ["Add route · BB thread: use the router", "A BB thread's account is BB's, per project, so only subscription switching moves it between accounts."],
  tool_unsupported: ["Add route · not for this tool", "Studio adds routes for Claude Code and Codex loops."],
  configuration_unavailable: ["Add route · settings unreadable", "This loop's settings could not be read, so no route can be added here."],
  ownership_or_transfer: ["Add route · owned elsewhere", "Another device owns this loop or it is being transferred."],
  no_account: ["Add route · no subscription account", "No Claude Code or Codex subscription account can take a headless route. Metered and local routes are added with looptender routes add --billing for now."],
};

let routeAddWhySeq = 0;

function routeAddReason(code) {
  const entry = routeAddReasonText[code];
  if (!entry) return null;
  const why = el("span", "routes-add-reason");
  why.dataset.routeAddReason = code;
  const btn = el("button", "note");
  btn.append(el("span", "note-i", "i"));
  btn.lastChild.setAttribute("aria-hidden", "true");
  btn.type = "button";
  const id = `route-add-why-${++routeAddWhySeq}`;
  btn.setAttribute("popovertarget", id);
  btn.setAttribute("aria-label", `Why: ${entry[0]}`);
  btn.title = entry[1];
  const pop = el("span", "note-pop", entry[1]);
  pop.id = id;
  pop.setAttribute("popover", "");
  why.append(el("span", "routes-add-reason-text", entry[0]), btn, pop);
  return why;
}

const routeAddTextEncoder = new TextEncoder();
const routeAddForbiddenChar = /[\p{White_Space}\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u;
const routeAddUnprintable = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u;
const routeAddLimitPattern = /^[A-Za-z0-9._-]+$/;

function utf8ByteLength(value) {
  return routeAddTextEncoder.encode(String(value || "")).length;
}

function validateRouteAddName(raw, { label, maxBytes, required = false, allowSlash = false }) {
  const text = String(raw || "");
  const invalidName = allowSlash
    ? `${label}: plain name without spaces or control characters.`
    : `${label}: plain name without spaces, slashes, or control characters.`;
  if (routeAddUnprintable.test(text)) {
    return invalidName;
  }
  const value = text.trim();
  if (!value) {
    return required ? `${label}: enter a plain name.` : "";
  }
  if (value.startsWith("-")) {
    return `${label}: cannot start with a hyphen.`;
  }
  if (utf8ByteLength(value) > maxBytes) {
    return `${label}: at most ${maxBytes} bytes.`;
  }
  if (routeAddForbiddenChar.test(value) || (!allowSlash && value.includes("/"))) {
    return invalidName;
  }
  return "";
}

function validateRouteAddInput(input) {
  const a = input.account;
  if (!a || !a.account || utf8ByteLength(a.account) > 64 || !Array.isArray(a.enter) || !a.enter.includes("headless")) {
    return { field: "account", problem: "No account can take a route here." };
  }
  const modelProblem = validateRouteAddName(input.model, { label: "Model", maxBytes: 128, required: true, allowSlash: true });
  if (modelProblem) {
    return { field: "model", problem: modelProblem };
  }
  const effortRaw = String(input.effort || "");
  const effortTrimmed = effortRaw.trim();
  if (Array.isArray(input.efforts)) {
    if (effortTrimmed && !input.efforts.includes(effortTrimmed)) {
      return { field: "effort", problem: `Effort: ${effortTrimmed} is not offered here. Choose another.` };
    }
  } else if (effortTrimmed) {
    if (input.loopKey) {
      return { field: "effort", problem: "Effort: leave empty for a loop's own list." };
    }
    if (a.provider === "codex") {
      return { field: "effort", problem: "Effort: Codex CLI routes have no effort override." };
    }
  }
  const effortProblem = validateRouteAddName(effortRaw, { label: "Effort", maxBytes: 64 });
  if (effortProblem) {
    return { field: "effort", problem: effortProblem };
  }
  const limitRaw = String(input.limit || "");
  if (routeAddUnprintable.test(limitRaw)) {
    return { field: "limit", problem: "Limit label: letters, digits, dots, underscores, or hyphens." };
  }
  const limit = limitRaw.trim();
  if (!limit || !routeAddLimitPattern.test(limit)) {
    return { field: "limit", problem: "Limit label: letters, digits, dots, underscores, or hyphens." };
  }
  if (utf8ByteLength(limit) > 128) {
    return { field: "limit", problem: "Limit label: at most 128 bytes." };
  }
  const maxAt = Number.isInteger(input.maxAt) && input.maxAt >= 1 ? input.maxAt : 0;
  const atProblem = () => (maxAt >= 1 ? (maxAt === 1 ? "At #: must be 1 for an empty list." : `At #: a whole number between 1 and ${maxAt}.`) : "At #: a whole number from 1.");
  if (input.atBadInput) {
    return { field: "at", problem: atProblem() };
  }
  const atRaw = String(input.at ?? "").trim();
  if (atRaw !== "") {
    const atNum = Number(atRaw);
    if (!/^\d+$/.test(atRaw) || !Number.isSafeInteger(atNum) || atNum < 1 || (maxAt >= 1 && atNum > maxAt)) {
      return { field: "at", problem: atProblem() };
    }
  }
  return {
    field: "",
    problem: "",
    values: {
      account: a.account,
      model: String(input.model || "").trim(),
      effort: effortTrimmed,
      limit,
      at: atRaw === "" ? 0 : Number(atRaw),
    },
  };
}

function routeAddEffortLists(doc) {
  if (!doc || !Array.isArray(doc.addEfforts)) return null;
  const levels = (list) => (Array.isArray(list) ? list.filter((level) => typeof level === "string" && level) : []);
  const lists = new Map();
  for (const entry of doc.addEfforts) {
    if (!entry || !entry.provider) continue;
    const models = Array.isArray(entry.models) ? entry.models.filter((m) => m && m.id) : [];
    lists.set(entry.provider, { efforts: levels(entry.efforts), models: new Map(models.map((m) => [m.id, levels(m.efforts)])) });
  }
  return lists;
}

function routeAddEffortsOffered(lists, account, model) {
  const entry = account ? lists.get(account.provider) : null;
  if (!entry) return { efforts: [], source: account ? account.providerName : "" };
  const id = String(model || "").trim();
  if (entry.models.has(id)) return { efforts: entry.models.get(id), source: id };
  return { efforts: entry.efforts, source: account.providerName };
}

let routeAddSeq = 0;

function buildRouteAddForm(accounts, opts) {
  const id = `route-add-${++routeAddSeq}`;
  const loopKey = opts.loopKey || "";
  const usable = accounts.filter((a) => Array.isArray(a.enter) && a.enter.includes("headless"));
  const form = el("form", "routes-add-form");
  form.dataset.routeAddForm = loopKey || "standard";
  form.hidden = true;
  form.noValidate = true;
  const title = el("p", "routes-add-title", loopKey ? `Add a route to ${opts.loopName}'s own list` : "Add a route to the default route order");
  title.id = `${id}-title`;
  form.setAttribute("aria-labelledby", title.id);

  const field = (label, control, name) => {
    const wrap = el("div", "routes-field");
    control.id = `${id}-${name}`;
    control.name = name;
    const lab = el("label", "", label);
    lab.htmlFor = control.id;
    wrap.append(lab, control);
    return wrap;
  };
  const text = (placeholder) => {
    const input = document.createElement("input");
    input.type = "text";
    input.autocomplete = "off";
    input.spellcheck = false;
    input.placeholder = placeholder;
    return input;
  };

  const acct = document.createElement("select");
  for (const a of usable) {
    const o = document.createElement("option");
    o.value = a.account;
    o.textContent = `${a.label} · ${a.providerName}`;
    acct.append(o);
  }
  const model = text("model");
  model.required = true;
  let effortLists = opts.efforts || null;
  const effort = effortLists ? document.createElement("select") : text("default");
  if (effortLists) effort.append(new Option("Default", ""));
  const limit = text("label of its limit");
  limit.required = true;
  const at = document.createElement("input");
  at.type = "number";
  at.min = "1";
  if (Number.isInteger(opts.maxAt) && opts.maxAt >= 1) at.max = String(opts.maxAt);
  at.step = "1";
  at.placeholder = "last";
  at.className = "routes-num-input";

  const effortField = field("Effort", effort, "effort");
  const selected = () => usable.find((a) => a.account === acct.value) || null;
  let limitTouched = false;
  limit.addEventListener("input", () => {
    limitTouched = true;
  });
  const effortNote = el("p", "routes-add-effort-note", "");
  effortNote.setAttribute("role", "status");
  let unseenClear = "";
  const clearEffortNote = () => {
    effortNote.textContent = "";
    unseenClear = "";
  };
  const offered = () => routeAddEffortsOffered(effortLists, selected(), model.value);
  const syncEffort = () => {
    const { efforts, source } = offered();
    const chosen = effort.value;
    const shown = [...effort.options].slice(1).map((o) => o.value);
    if (shown.join("\n") !== efforts.join("\n")) {
      effort.replaceChildren(new Option("Default", ""), ...efforts.map((level) => new Option(level, level)));
      effort.value = efforts.includes(chosen) ? chosen : "";
    }
    effortField.hidden = efforts.length === 0;
    if (chosen && !effort.value) {
      unseenClear = `Effort is back to Default: ${chosen} is not offered for ${source}.`;
      effortNote.textContent = unseenClear;
    }
  };
  const sync = () => {
    const a = selected();
    if (!a) return;
    if (effortLists) {
      syncEffort();
    } else {
      const noEffort = Boolean(loopKey) || a.provider === "codex";
      effortField.hidden = noEffort;
      if (noEffort) effort.value = "";
    }
    if (!limitTouched) limit.value = a.limit || "";
  };
  acct.addEventListener("change", () => {
    clearEffortNote();
    sync();
  });
  if (effortLists) {
    model.addEventListener("change", () => {
      clearEffortNote();
      syncEffort();
    });
    effort.addEventListener("change", clearEffortNote);
  }
  const rereadEfforts = async () => {
    const { doc } = await readDoc("routes?identifiers=1", (d) => Array.isArray(d.addEfforts));
    if (!doc || form.hidden || !form.isConnected) return;
    effortLists = routeAddEffortLists(doc);
    syncEffort();
  };

  const fields = el("div", "routes-add-fields");
  fields.append(
    field("Account", acct, "account"),
    field("Model", model, "model"),
    effortField,
    field("Limit label", limit, "limit"),
    field("At #", at, "at"),
  );
  const parts = [title, fields];
  if (opts.omitted > 0) {
    const n = opts.omitted;
    const omittedNote = el("p", "routes-add-note", `${n} metered or local account${n === 1 ? "" : "s"} not listed: metered and local routes are added with `);
    omittedNote.append(el("code", "", "looptender routes add --billing"), " for now.");
    parts.push(omittedNote);
  }
  const note = el("p", "routes-add-error", "");
  note.id = `${id}-error`;
  note.hidden = true;
  note.setAttribute("role", "alert");
  const actions = el("div", "routes-add-actions");
  const submit = el("button", "btn primary small", "Review…");
  submit.type = "submit";
  submit.dataset.routeAddReview = loopKey || "standard";
  const cancel = el("button", "btn quiet small", "Cancel");
  cancel.type = "button";
  actions.append(submit, cancel);
  if (effortLists) actions.append(effortNote);
  parts.push(note, actions);
  form.append(...parts);

  const toggle = el("button", "btn small", "+ Add route…");
  toggle.type = "button";
  toggle.dataset.routeAddOpen = loopKey || "standard";
  toggle.setAttribute("aria-expanded", "false");
  toggle.setAttribute("aria-controls", id);
  form.id = id;
  const controls = [acct, model, effort, limit, at];
  const clearInvalid = () => {
    for (const c of controls) {
      c.removeAttribute("aria-invalid");
      c.removeAttribute("aria-describedby");
    }
  };
  const show = (open) => {
    form.hidden = !open;
    toggle.setAttribute("aria-expanded", open ? "true" : "false");
    toggle.textContent = open ? "Close add route" : "+ Add route…";
    if (open) {
      sync();
      acct.focus();
      if (effortLists) rereadEfforts();
    } else {
      clearInvalid();
      clearEffortNote();
      note.hidden = true;
    }
  };
  toggle.addEventListener("click", () => show(form.hidden));
  cancel.addEventListener("click", () => {
    show(false);
    toggle.focus();
  });
  form.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape") {
      ev.preventDefault();
      show(false);
      toggle.focus();
    }
  });
  form.addEventListener("focusin", (ev) => {
    if (ev.target !== submit) unseenClear = "";
  });
  form.addEventListener("submit", (ev) => {
    ev.preventDefault();
    clearInvalid();
    const cleared = unseenClear;
    clearEffortNote();
    const check = cleared ? { field: effortField.hidden ? "model" : "effort", problem: cleared } : validateRouteAddInput({
      account: selected(),
      model: model.value,
      effort: effortField.hidden ? "" : effort.value,
      limit: limit.value,
      at: at.value,
      atBadInput: Boolean(at.validity && at.validity.badInput),
      loopKey,
      maxAt: opts.maxAt,
      efforts: effortLists ? offered().efforts : null,
    });
    const fieldMap = { account: acct, model, effort, limit, at };
    note.textContent = check.problem;
    note.hidden = !check.problem;
    if (check.problem) {
      const bad = fieldMap[check.field] || model;
      bad.setAttribute("aria-invalid", "true");
      bad.setAttribute("aria-describedby", note.id);
      bad.focus();
      return;
    }
    const { values } = check;
    const body = { action: "add", account: values.account, model: values.model, limit: values.limit, behavior: "headless" };
    if (values.effort) body.effort = values.effort;
    if (values.at) body.at = values.at;
    const conf = { action: "add" };
    if (loopKey) {
      body.loop = loopKey;
      conf.loop = loopKey;
    }
    openStudioActionReview({
      key: loopKey || "routes",
      action: "add",
      title: loopKey ? `Add a route to ${opts.loopName}` : "Add a route to the default route order",
      preparePath: "routes/prepare",
      confirmPath: "routes/confirm",
      prepareBody: body,
      confirmBody: conf,
      onConfirmed: opts.onDone,
    });
  });
  return { toggle, form, usable: usable.length > 0 };
}

const loopTyped = new Map();

const loopNumbers = {
  allowance: {
    action: "set_send_allowance",
    min: 1,
    max: "",
    now: (lp) => (lp.sendAllowance && lp.sendAllowance.max ? lp.sendAllowance.max : 200),
    label: (lp) => `Max sends for ${lp.name}`,
    title: (lp) => `Set send allowance for ${lp.name}`,
  },
  reserve: {
    action: "set_timing_reserve",
    min: 0,
    max: 99,
    now: (lp) => (lp.timing ? Math.round(Number(lp.timing.reservePercent || 0)) : 0),
    label: (lp) => `Percent kept for you in ${lp.name}`,
    title: (lp) => `Set what is kept for you in ${lp.name}`,
  },
};

function loopNumberEdit(lp, kind, label) {
  const set = loopNumbers[kind];
  const group = el("div", "routes-inline-edit");
  const input = document.createElement("input");
  input.type = "number";
  input.min = String(set.min);
  input.max = String(set.max);
  input.step = "1";
  input.className = "routes-num-input";
  input.id = `${kind}-${lp.key}`;
  input.value = loopTyped.get(input.id) ?? String(set.now(lp));
  input.addEventListener("input", () => loopTyped.set(input.id, input.value));
  input.setAttribute("aria-label", set.label(lp));
  input.dataset[kind === "allowance" ? "loopAllowanceInput" : "loopReserveInput"] = lp.key;
  const save = el("button", "btn quiet small", label ? `Set ${kind}…` : "Set…");
  save.type = "button";
  save.dataset[kind === "allowance" ? "loopAllowanceSave" : "loopReserveSave"] = lp.key;
  if (!label) save.setAttribute("aria-label", `Set… ${set.label(lp)}`);
  save.addEventListener("click", () => {
    const n = parseInt(input.value, 10);
    if (!Number.isFinite(n) || !input.reportValidity()) return;
    openStudioActionReview({
      key: lp.key,
      action: set.action,
      title: set.title(lp),
      preparePath: "routes/prepare",
      confirmPath: "routes/confirm",
      prepareBody: { action: set.action, loop: lp.key, [kind]: n },
      confirmBody: { action: set.action, loop: lp.key },
      onConfirmed: () => {
        loopTyped.delete(input.id);
        loadRoutes();
        loadLimitsPlan();
      },
    });
  });
  if (label) {
    const text = el("label", "routes-edit-label", label);
    text.htmlFor = input.id;
    group.append(text);
  }
  group.append(input, save);
  return group;
}

function renderRoutes(doc, canEdit, isRemote) {
  routesState.doc = doc;
  routesState.canEdit = canEdit;
  routesState.isRemote = isRemote;
  const root = document.querySelector("[data-routes-root]");
  if (!root) return;

  const modeNote = document.querySelector("[data-routes-mode-note]");
  if (modeNote) {
    if (canEdit) {
      modeNote.textContent = "Review on this device";
      modeNote.title = "Route, threshold and timing changes open a review here before anything changes.";
    } else if (isRemote) {
      modeNote.textContent = "Read-only";
      modeNote.title = "Remote Studio sessions only read routes.";
    } else if (routesState.kept) {
      modeNote.textContent = "Read-only";
      modeNote.title = "These routes are not current. Changes need a new read.";
    } else {
      modeNote.textContent = "Read-only";
      modeNote.title = "Route edits need a local person session with changes on.";
    }
    modeNote.hidden = false;
  }

  const sw = doc.timingSwitch || {};
  const timingChip = root.querySelector("[data-routes-timing-chip]");
  if (timingChip) {
    if (sw.state === "on") {
      timingChip.className = "chip good";
      timingChip.textContent = "Timing switch on";
    } else if (sw.state === "off") {
      timingChip.className = "chip muted";
      timingChip.textContent = "Timing switch off";
    } else {
      timingChip.className = "chip warn";
      timingChip.textContent = "Timing switch unreadable";
    }
  }
  const timingActions = root.querySelector("[data-routes-timing-actions]");
  if (timingActions) {
    const btns = [];
    const canSw = Array.isArray(sw.can) ? sw.can : [];
    if (canEdit && canSw.includes("timing_off")) {
      const btn = el("button", "btn small", "Turn timing off…");
      btn.type = "button";
      btn.dataset.routesTimingAction = "timing_off";
      btn.addEventListener("click", () => {
        openStudioActionReview({
          key: "routes",
          action: "timing_off",
          title: "Turn device timing switch off",
          preparePath: "routes/prepare",
          confirmPath: "routes/confirm",
          prepareBody: { action: "timing_off" },
          confirmBody: { action: "timing_off" },
          onConfirmed: () => loadRoutes(),
        });
      });
      btns.push(btn);
    } else if (canEdit && canSw.includes("timing_on")) {
      const btn = el("button", "btn primary small", "Turn timing on…");
      btn.type = "button";
      btn.dataset.routesTimingAction = "timing_on";
      btn.addEventListener("click", () => {
        openStudioActionReview({
          key: "routes",
          action: "timing_on",
          title: "Turn device timing switch on",
          preparePath: "routes/prepare",
          confirmPath: "routes/confirm",
          prepareBody: { action: "timing_on" },
          confirmBody: { action: "timing_on" },
          onConfirmed: () => loadRoutes(),
        });
      });
      btns.push(btn);
    }
    timingActions.replaceChildren(...btns);
  }

  const std = doc.standard || {};
  const stdChip = root.querySelector("[data-routes-standard-chip]");
  const stdCount = Array.isArray(std.routes) ? std.routes.length : 0;
  if (stdChip) {
    if (std.state === "ok" && stdCount > 0) {
      stdChip.className = "chip good";
      stdChip.textContent = "Configured";
    } else if (std.state === "ok" || (std.state === "missing" && std.defaultRouteOrder)) {
      stdChip.className = "chip muted";
      stdChip.textContent = "Empty";
    } else if (std.state === "missing") {
      stdChip.className = "chip muted";
      stdChip.textContent = "Not configured";
    } else {
      stdChip.className = "chip warn";
      stdChip.textContent = "Unreadable";
    }
  }
  const followersEl = root.querySelector("[data-routes-followers]");
  if (followersEl) {
    const count = Array.isArray(std.followers) ? std.followers.length : 0;
    const parts = [];
    if (count > 0) parts.push(`${count} ${count === 1 ? "loop" : "loops"} following`);
    if (std.defaultRouteOrder) {
      const nothingToOrder = (std.state === "ok" || std.state === "missing") && stdCount === 0;
      parts.push(nothingToOrder ? "Linked to account order · nothing to order yet" : "Linked to account order");
    }
    followersEl.textContent = parts.join(" · ");
  }

  const stdBody = root.querySelector("[data-routes-standard-body]");
  const showIdent = Boolean(!isRemote && identifiersWanted() && doc.identifiers);
  const addAccounts = Array.isArray(doc.addAccounts) ? doc.addAccounts : [];
  const addEfforts = routeAddEffortLists(doc);
  const stdCan = Array.isArray(std.can) ? std.can : [];
  const stdRoutes = Array.isArray(std.routes) ? std.routes : [];
  const stdAddSlot = root.querySelector("[data-routes-standard-add]");
  let stdAdd = null;
  let stdAddWhy = null;
  const omitted = Number(doc.addAccountsOmitted) || 0;
  if (canEdit && stdCan.includes("add")) {
    stdAdd = buildRouteAddForm(addAccounts, { omitted, efforts: addEfforts, maxAt: stdRoutes.length + 1, onDone: () => loadRoutes() });
    if (!stdAdd.usable) {
      stdAdd = null;
      stdAddWhy = routeAddReason("no_account");
    }
  }
  if (stdAddSlot) stdAddSlot.replaceChildren(...(stdAdd ? [stdAdd.toggle] : stdAddWhy ? [stdAddWhy] : []));
  if (stdBody) {
    const routes = stdRoutes;
    if (routes.length === 0 && std.state !== "ok" && std.state !== "missing") {
      stdBody.replaceChildren(el("p", "error-line", std.problem || "The standard routes could not be read."));
    } else if (routes.length === 0) {
      const empty = stdChip && stdChip.textContent === "Empty";
      stdBody.replaceChildren(el("p", "calm-line", empty || stdAdd ? "No routes yet." : "No standard routes configured."));
    } else {
      const wrap = el("div", "scroll");
      wrap.tabIndex = 0;
      wrap.setAttribute("role", "region");
      wrap.setAttribute("aria-label", "Standard routes");
      const table = el("table", "grid routes-table");
      const thead = document.createElement("thead");
      const hrow = document.createElement("tr");
      const cols = ["Rank", "Route", "Account", "Switch at", "State"];
      if (canEdit) cols.push("Actions");
      for (const col of cols) {
        const th = el("th", "", col);
        th.scope = "col";
        hrow.append(th);
      }
      thead.append(hrow);
      table.append(thead);
      const tbody = document.createElement("tbody");
      routes.forEach((rt, idx) => {
        const tr = document.createElement("tr");
        tr.dataset.standardRank = String(rt.rank);
        if (rt.disabled) tr.className = "muted";

        const rTd = el("td", "num", `#${rt.rank}`);
        rTd.dataset.label = "Rank";
        tr.append(rTd);

        const nameTh = el("th", "name");
        appendRouteNameParts(nameTh, rt);
        nameTh.scope = "row";
        if (showIdent && rt.id) {
          nameTh.append(document.createTextNode(" "));
          nameTh.append(el("code", "route-ident", rt.id));
        }
        tr.append(nameTh);

        const acctTd = el("td", "", rt.accountLabel || "—");
        acctTd.dataset.label = "Account";
        if (showIdent && rt.group) {
          acctTd.append(document.createTextNode(" "));
          acctTd.append(el("span", "muted", `(${rt.group})`));
        }
        tr.append(acctTd);

        const swTd = el("td", "num");
        swTd.dataset.label = "Switch at";
        if (canEdit && rt.id) {
          swTd.append(buildRouteSwitchControl(routes.filter((r) => r.id), rt, { revision: std.revision, scope: () => stdBody }));
        } else {
          swTd.textContent = formatRouteSwitchPct(rt.switchAt);
        }
        tr.append(swTd);

        const stTd = el("td", "");
        stTd.dataset.label = "State";
        stTd.append(el("span", `chip ${rt.disabled ? "muted" : "good"}`, rt.disabled ? "Off" : "Active"));
        tr.append(stTd);

        if (canEdit) {
          const actTd = el("td", "");
          actTd.dataset.label = "Actions";
          actTd.append(buildRouteActionButtons(routes, idx, "", std.revision, () => loadRoutes()));
          tr.append(actTd);
        }
        tbody.append(tr);
      });
      table.append(tbody);
      wrap.append(table);
      stdBody.replaceChildren(wrap);
    }
    for (const stale of stdBody.parentElement.querySelectorAll(':scope > [data-route-add-form="standard"]')) stale.remove();
    if (stdAdd) stdBody.before(stdAdd.form);
  }

  syncPreviewControls(doc);

  const loopsBody = root.querySelector("[data-routes-loops-body]");
  if (loopsBody) {
    const entries = orderedLoops(Array.isArray(doc.loops) ? doc.loops : [], routesState.dir);
    const retiredCount = entries.filter((entry) => entry.retired).length;
    const linkedKey = linkedRouteLoop();
    const linked = entries.find((entry) => entry.loop.key === linkedKey);
    if (!routesState.revealed && linked && linked.retired) routesState.showRetired = true;
    const retiredSlot = document.querySelector("[data-routes-retired]");
    if (retiredSlot) {
      retiredSlot.replaceChildren(...(retiredCount > 0 ? [retiredToggle(retiredCount, setShowRetired)] : []));
    }
    const sub = document.querySelector("[data-routes-sub]");
    if (sub) {
      const std = doc.standard && Array.isArray(doc.standard.routes) ? doc.standard.routes.length : 0;
      const following = doc.standard && Array.isArray(doc.standard.followers) ? doc.standard.followers.length : 0;
      const live = entries.length - retiredCount;
      sub.textContent = [
        `${std} standard ${std === 1 ? "route" : "routes"}`,
        `${following} following`,
        `${live} ${live === 1 ? "loop" : "loops"}`,
        retiredCount > 0 ? `${retiredCount} retired` : "",
      ].filter(Boolean).join(" · ");
    }
    const shown = entries.filter((entry) => routesState.showRetired || !entry.retired);
    if (shown.length === 0) {
      loopsBody.replaceChildren(el("p", "calm-line", entries.length === 0 ? "No registered loops." : "No live loops."));
    } else {
      const ul = el("ul", "routes-loop-list");
      let lastGroup = null;
      for (const entry of shown) {
        const lp = entry.loop;
        if (entry.group !== lastGroup) {
          lastGroup = entry.group;
          ul.append(el("li", "routes-loop-group", entry.group));
        }
        const li = el("li", entry.retired ? "routes-loop-row retired" : "routes-loop-row");
        li.dataset.routeLoop = lp.key;
        if (entry === linked) {
          li.classList.add("selected");
          li.setAttribute("aria-current", "true");
        }
        const head = el("div", "routes-loop-head");
        const title = el("div", "routes-loop-title");
        const nameEl = el("span", "routes-loop-name", cardTitle(entry));
        if (entry === linked) nameEl.tabIndex = -1;
        if (entry.name) nameEl.title = `${entry.title} · Loop name: ${entry.name}`;
        title.append(nameEl);
        if (entry.detail) title.append(el("span", "routes-loop-detail", entry.detail));
        if (entry.retired) title.append(el("span", "chip muted", entry.reason || "Retired"));
        const modeCls = lp.mode === "standard" ? "good" : lp.mode === "own" ? "" : "muted";
        const modeLabel = lp.mode === "standard" ? "Following standard" : lp.mode === "own" ? "Own route list" : "No fallbacks";
        title.append(el("span", `chip ${modeCls}`, modeLabel));
        title.append(el("span", "chip muted", lp.handoff === "on" ? "Handoff on" : "Handoff off"));
        head.append(title);

        const headActions = el("div", "routes-loop-actions");
        const can = Array.isArray(lp.can) ? lp.can : [];
        if (canEdit && can.includes("own")) {
          const btn = el("button", "btn small", "Pin own list…");
          btn.type = "button";
          btn.dataset.loopRouteAction = "own";
          btn.addEventListener("click", () => {
            openStudioActionReview({
              key: lp.key,
              action: "own",
              title: `Pin own route list for ${lp.name}`,
              preparePath: "routes/prepare",
              confirmPath: "routes/confirm",
              prepareBody: { action: "own", loop: lp.key },
              confirmBody: { action: "own", loop: lp.key },
              onConfirmed: () => loadRoutes(),
            });
          });
          headActions.append(btn);
        }
        if (canEdit && can.includes("follow_standard")) {
          const btn = el("button", "btn small", "Follow standard…");
          btn.type = "button";
          btn.dataset.loopRouteAction = "follow_standard";
          btn.addEventListener("click", () => {
            openStudioActionReview({
              key: lp.key,
              action: "follow_standard",
              title: `Follow standard routes for ${lp.name}`,
              preparePath: "routes/prepare",
              confirmPath: "routes/confirm",
              prepareBody: { action: "follow_standard", loop: lp.key },
              confirmBody: { action: "follow_standard", loop: lp.key },
              onConfirmed: () => loadRoutes(),
            });
          });
          headActions.append(btn);
        }
        let loopAdd = null;
        if (canEdit && can.includes("add")) {
          const loopRoutesCount = Array.isArray(lp.routes) ? lp.routes.length : 0;
          loopAdd = buildRouteAddForm(addAccounts, { loopKey: lp.key, loopName: lp.name, omitted, efforts: addEfforts, maxAt: loopRoutesCount + 1, onDone: () => loadRoutes() });
          if (loopAdd.usable) headActions.append(loopAdd.toggle);
          else {
            loopAdd = null;
            headActions.append(routeAddReason("no_account"));
          }
        } else if (canEdit && lp.addReason) {
          const why = routeAddReason(lp.addReason);
          if (why) headActions.append(why);
        }
        head.append(headActions);
        li.append(head);
        if (loopAdd) li.append(loopAdd.form);

        const facts = el("dl", "schedule-facts");
        facts.append(scheduleFact("First route", lp.first ? routeDisplayName(lp.first) + routeSwitchSuffix(lp.first) : "—"));
        facts.append(scheduleFact("Fallbacks", String(Array.isArray(lp.routes) ? lp.routes.length : 0)));

        const sa = lp.sendAllowance;
        let saText = "—";
        if (sa) {
          if (sa.unreadable) saText = "Unreadable";
          else if (sa.configured) saText = `${sa.used} / ${sa.max} used (${sa.remaining} left)`;
          else saText = `${sa.used} used (no limit)`;
        }
        facts.append(scheduleFact("Send allowance", saText));

        const tm = lp.timing;
        let tmText = "—";
        if (tm) {
          tmText = tm.active
            ? `Active · ${tm.reserve || "0%"} reserve`
            : `Off · ${tm.reserve || "0%"} reserve`;
        }
        facts.append(scheduleFact("Timing", tmText));
        li.append(facts);
        const atLimit = atLimitLine(entry.atLimit, `route-at-limit-${lp.key}`);
        if (atLimit) li.append(atLimit);

        const moved = (limitsState.doc ? limitsState.doc.loops : []).some((l) => l.key === lp.key);
        if (canEdit && !moved && (can.includes("set_send_allowance") || can.includes("set_timing_reserve"))) {
          const edits = el("div", "routes-loop-edits");
          if (can.includes("set_send_allowance")) edits.append(loopNumberEdit(lp, "allowance", "Allowance"));
          if (can.includes("set_timing_reserve")) edits.append(loopNumberEdit(lp, "reserve", "Reserve %"));
          li.append(edits);
        }

        const fbRoutes = Array.isArray(lp.routes) ? lp.routes : [];
        if (fbRoutes.length > 0) {
          const fbList = el("ul", "routes-fb-list");
          const canSwitch = canEdit && ownSwitchEditable(lp, fbRoutes);
          fbRoutes.forEach((fr, idx) => {
            const fbLi = el("li", "routes-fb-item");
            const left = el("span", "routes-fb-label", `#${fr.rank} ${routeDisplayName(fr)}`);
            const switchControl = canSwitch && ["claude-code", "codex"].includes(fr.provider);
            if (!switchControl) left.append(document.createTextNode(routeSwitchSuffix(fr)));
            if (fr.current) {
              left.append(document.createTextNode(" "));
              left.append(el("span", "chip good", "Current"));
            }
            if (fr.disabled) {
              left.append(document.createTextNode(" "));
              left.append(el("span", "chip muted", "Off"));
            }
            fbLi.append(left);
            if (canEdit && lp.mode === "own" && fr.id) {
              const tools = el("div", "routes-fb-tools");
              if (switchControl) {
                const control = buildRouteSwitchControl(fbRoutes, fr, { loopKey: lp.key, firstID: lp.first.id, revision: lp.revision, scope: () => fbList });
                control.prepend(el("span", "routes-edit-label", "Switch at"));
                tools.append(control);
              }
              tools.append(buildRouteActionButtons(fbRoutes, idx, lp.key, lp.revision, () => loadRoutes()));
              fbLi.append(tools);
            }
            fbList.append(fbLi);
          });
          li.append(fbList);
          if (canSwitch) {
            const note = el("p", "routes-switch-note", "Empty means no early switch. The first route's value is switch_at in the loop's looptender.yaml.");
            note.dataset.routeSwitchNote = "own";
            li.append(note);
          } else if (canEdit && lp.mode === "standard") {
            const note = el("p", "routes-switch-note", "Edit switch values in ");
            note.dataset.routeSwitchNote = "standard";
            const link = el("a", "", "Standard routes");
            link.href = "#h-routes-standard";
            note.append(link, ".");
            li.append(note);
          }
        }
        ul.append(li);
      }
      const children = [ul];
      if (doc.omitted > 0) {
        children.push(el("p", "footnote", `+${doc.omitted} more loops omitted.`));
      }
      loopsBody.replaceChildren(...children);
    }
    if (linkedKey && !linked) {
      const missing = el("p", "calm-line routes-loop-missing", doc.omitted > 0 ? "That loop is not among those shown." : "No such loop. Showing all loops.");
      missing.dataset.noSuchLoop = "";
      loopsBody.prepend(missing);
    }
    revealLinkedRouteLoop();
  }
  if (limitsState.doc) renderLimitsPlan(limitsState.doc);
}

async function loadRoutes() {
  const root = document.querySelector("[data-routes-root]");
  if (!root) return;
  const read = ++routesState.read;
  const info = await readSessionInfo();
  const isRemote = Boolean(info && info.changes === "remote");
  const canEdit = Boolean(info && !isRemote && info.person === true && info.changes === "all");
  await identifiersReady;
  const qs = !isRemote && (canEdit || identifiersWanted()) ? "?identifiers=1" : "";
  const [answer, dir] = await Promise.all([
    readDoc(`routes${qs}`, (doc) => Array.isArray(doc.loops) && Boolean(doc.standard)),
    loadLoopDirectory(),
  ]);
  if (read !== routesState.read) return;
  if (!answer.doc) {
    routesFailed(root, answer.reason);
    return;
  }
  routesState.dir = dir;
  routesState.at = Date.now();
  routesState.kept = false;
  root.hidden = false;
  showRoutesSections(true, true);
  renderRoutes(answer.doc, canEdit, isRemote);
  showReadFailed(root, null, "[data-routes-refresh]");
}

function showRoutesSections(jumps, preview) {
  routesState.canJump = jumps;
  routesState.canPreview = preview;
  showOldRoutes();
}

function showOldRoutes() {
  const old = limitsState.old || limitsState.keep;
  const first = old && document.querySelector("[data-routes-old]").hidden;
  for (const part of document.querySelectorAll("[data-routes-old]")) part.hidden = !old;
  document.querySelector("[data-routes-jumps]").hidden = !old || !routesState.canJump;
  const on = Boolean(routesState.canPreview && limitsState.missing);
  document.querySelector("[data-routes-preview-jump]").hidden = !on;
  document.querySelector("[data-routes-preview-section]").hidden = !on;
  if (first && location.hash.startsWith("#h-routes-")) document.querySelector(location.hash)?.scrollIntoView();
  if (first && routesState.doc) revealLinkedRouteLoop();
}

function routesFailed(root, reason) {
  const { doc } = routesState;
  let at = 0;
  if (doc) {
    if (doc.loops.length + (doc.standard.routes || []).length > 0) at = routesState.at;
  } else {
    at = drawnReadAt(root);
  }
  routesState.kept = true;
  if (at && doc) renderRoutes(doc, false, routesState.isRemote);
  if (!at) {
    document.querySelector("[data-routes-sub]").textContent = "";
    document.querySelector("[data-routes-retired]").replaceChildren();
    document.querySelector("[data-routes-mode-note]").hidden = true;
  }
  root.hidden = !at;
  showRoutesSections(Boolean(at), false);
  showReadFailed(root, readFailedLine("Can't read routes.", { reason, at, retry: loadRoutes }));
}

function routesInit() {
  loadRoutes();
  loadLimitsPlan();
  const refreshBtn = document.querySelector("[data-routes-refresh]");
  if (refreshBtn) {
    refreshBtn.addEventListener("click", () => {
      loadRoutes();
      loadLimitsPlan();
    });
  }
  const previewForm = document.querySelector("[data-routes-preview-form]");
  if (previewForm) {
    previewForm.addEventListener("submit", (event) => {
      event.preventDefault();
      runRoutesPreview();
    });
  }
  const scopeEl = document.querySelector("[data-rp-scope]");
  if (scopeEl) {
    scopeEl.addEventListener("change", () => updatePreviewRankChips());
  }
}

function approvalPrimaryLabel(kind, subkind) {
  if (kind === "handoff") return subkind === "lane-cleanup" ? "Review cleanup…" : "Approve…";
  switch (subkind) {
    case "enroll":
      return "Enroll…";
    case "advance":
      return "Advance…";
    case "reenroll":
      return "Re-enroll…";
    case "withdraw":
      return "Withdraw…";
    default:
      return "Approve…";
  }
}

function approvalKindLabel(kind, subkind) {
  if (kind === "handoff" && subkind === "lane-cleanup") return "Disk cleanup";
  return `${kind.replace(/_/g, " ")} · ${subkind.replace(/_/g, " ")}`;
}

function hydrateApprovals(doc, info) {
  const isRemote = Boolean(info && info.changes === "remote");
  const canApprove = Boolean(doc && doc.canApprove && info && !isRemote && info.person === true && info.changes === "all");
  const presenceAvailable = Boolean(doc && doc.presenceAvailable);
  const canGrant = Boolean(canApprove && doc && doc.canGrant && presenceAvailable);
  const items = doc && Array.isArray(doc.items) ? doc.items : [];

  const needRows = document.querySelectorAll("li.need.approval");
  for (const row of needRows) {
    const actionsEl = row.querySelector("[data-approval-actions]");
    const noteEl = row.querySelector("[data-approval-note]");
    if (!actionsEl) continue;

    const approvalKind = row.dataset.approvalKind || "";
    const subkind = row.dataset.approvalSubkind || "";
    const approvalId = row.dataset.approvalId || "";
    const key = row.dataset.key || "";
    const digest = row.dataset.approvalDigest || "";
    const requiresPresence = row.dataset.requiresPresence === "true";

    if (!canApprove) {
      actionsEl.replaceChildren();
      if (noteEl) {
        noteEl.textContent = isRemote
          ? "Approvals require a local person session on the computer running Looptender."
          : "Approvals require a local person session with changes enabled.";
        noteEl.hidden = false;
      }
      continue;
    }

    const basePayload =
      approvalKind === "handoff"
        ? { kind: "handoff", id: approvalId, ...(digest ? { digest } : {}) }
        : { kind: "local_claim", key, digest };

    const approveBtn = el("button", "btn primary", approvalPrimaryLabel(approvalKind, subkind));
    approveBtn.type = "button";
    approveBtn.dataset.approvalAction = "approve";
    approveBtn.dataset.approvalKind = approvalKind;
    approveBtn.dataset.approvalSubkind = subkind;

    if (requiresPresence && !canGrant) {
      approveBtn.disabled = true;
      approveBtn.setAttribute("aria-disabled", "true");
      if (noteEl) {
        noteEl.textContent =
          (doc && doc.presenceReason) ||
          "OS user-presence verification (Touch ID or system password) is unavailable on this device. Grants cannot be approved here.";
        noteEl.className = "need-presence-note warn";
        noteEl.hidden = false;
      }
    } else {
      if (noteEl) {
        noteEl.textContent = "";
        noteEl.hidden = true;
      }
      approveBtn.addEventListener("click", () => {
        openStudioActionReview({
          key: key || approvalId,
          action: "approve",
          title: `${approvalPrimaryLabel(approvalKind, subkind).replace(/…$/, "")} ${row.querySelector(".need-loop")?.textContent || ""}`.trim(),
          preparePath: "approvals/prepare",
          confirmPath: "approvals/confirm",
          prepareBody: { ...basePayload, action: "approve" },
          confirmBody: { ...basePayload, action: "approve" },
          presenceNote: requiresPresence
            ? "Confirming will request Touch ID or your system password on this device."
            : "",
          onConfirmed: () => {
            refreshBoard();
            loadApprovals();
          },
        });
      });
    }

    const rejectBtn = el("button", "btn", "Reject…");
    rejectBtn.type = "button";
    rejectBtn.dataset.approvalAction = "reject";
    rejectBtn.dataset.approvalKind = approvalKind;
    rejectBtn.dataset.approvalSubkind = subkind;
    rejectBtn.addEventListener("click", () => {
      openStudioActionReview({
        key: key || approvalId,
        action: "reject",
        title: subkind === "lane-cleanup" ? "Reject cleanup" : `Reject ${subkind || approvalKind} request`,
        preparePath: "approvals/prepare",
        confirmPath: "approvals/confirm",
        prepareBody: { ...basePayload, action: "reject" },
        confirmBody: { ...basePayload, action: "reject" },
        presenceNote: "",
        onConfirmed: () => {
          refreshBoard();
          loadApprovals();
        },
      });
    });

    actionsEl.replaceChildren(approveBtn, rejectBtn);
  }

  const drawer = document.querySelector("[data-approvals-drawer]");
  const drawerBody = document.querySelector("[data-approvals-detail]");
  const drawerSummary = document.querySelector("[data-approvals-summary]");
  if (drawer && drawerBody) {
    if (!doc || isRemote || items.length === 0) {
      drawer.hidden = true;
      drawerBody.replaceChildren();
      return;
    }
    drawer.hidden = false;
    if (drawerSummary) {
      drawerSummary.textContent = `${items.length} pending · ${presenceAvailable ? "Touch ID / password ready" : "presence unavailable"}`;
    }
    const nodes = [];
    const statusRow = el("div", "approvals-presence-bar");
    statusRow.append(
      el(
        "span",
        `chip ${presenceAvailable ? "good" : "warn"}`,
        presenceAvailable ? "OS user presence available" : "OS user presence unavailable",
      ),
    );
    if (!presenceAvailable && doc.presenceReason) {
      statusRow.append(el("span", "muted", doc.presenceReason));
    }
    nodes.push(statusRow);

    const ul = el("ul", "approvals-detail-list");
    for (const item of items) {
      const li = el("li", "approvals-detail-item");
      const top = el("div", "approvals-detail-head");
      top.append(el("strong", "", item.loop));
      top.append(el("span", "chip muted", approvalKindLabel(item.kind, item.subkind)));
      if (item.requiresPresence) {
        top.append(el("span", "chip attn", "Requires presence"));
      }
      li.append(top);
      li.append(el("p", "approvals-detail-summary", item.summary));
      const metaParts = [];
      if (item.principal) metaParts.push(`Principal: ${item.principal}`);
      if (item.generation) metaParts.push(`Gen ${item.generation}`);
      if (item.targetProvider) metaParts.push(`Target: ${item.targetProvider}`);
      if (item.digest) metaParts.push(`Digest: ${item.digest.slice(0, 12)}…`);
      if (metaParts.length > 0) {
        li.append(el("p", "footnote", metaParts.join(" · ")));
      }
      ul.append(li);
    }
    nodes.push(ul);
    if (doc.omitted > 0) {
      nodes.push(el("p", "footnote", `+${doc.omitted} more approval requests omitted.`));
    }
    drawerBody.replaceChildren(...nodes);
  }
}

async function loadApprovals() {
  if (view() !== "overview") return;
  try {
    const infoRes = await fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
    const info = infoRes.ok ? await infoRes.json() : null;
    if (!info || info.changes === "remote") {
      hydrateApprovals(null, info);
      return;
    }
    await identifiersReady;
    const qs = identifiersWanted() ? "?identifiers=1" : "";
    const res = await fetch(new URL(`approvals${qs}`, api), {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    });
    if (!res.ok) {
      hydrateApprovals(null, info);
      return;
    }
    hydrateApprovals(await res.json(), info);
  } catch {
    hydrateApprovals(null, null);
  }
}

document.addEventListener("DOMContentLoaded", schedulesAndSettingsInit);

const awayLevelText = {
  quiet: {
    name: "Quiet",
    body: "Agents are told you are away and keep their questions for your return. You hand over no decisions.",
  },
  routine: {
    name: "Routine",
    body: "Agents also take the decisions your project's rules already allow, record each one, and keep other questions for you.",
  },
  extended: {
    name: "Extended",
    body: "Adds a few advisory extras you tick, confirmed with Touch ID on this device.",
  },
  unleashed: {
    name: "Unleashed",
    body: "Two steps you pre-approve with Touch ID, only after the away state is sealed.",
  },
};

const awayHoldText = {
  refused: "Held after a refusal",
  restricted: "Held after an account restriction",
  stop: "Stopped",
  paused: "Paused",
  question: "A question waits for you",
  await_user: "Waiting for you",
  episode: "Held after repeated turns",
  brief: "A brief waits for review",
};

const awayHoldFirst = ["refused", "restricted"];

const awayLaneStateText = {
  running: "Running",
  settled: "Finished",
  no_handoff: "Ended without a handoff",
  error: "Stopped with an error",
  unknown: "Outcome unknown",
};

const awayControlText = {
  await_user: "Waiting for you",
  pause: "Paused",
  resume: "Resumed",
  stop: "Stopped",
  start: "Started",
};

const awayOutcomeText = {
  complete: "complete",
  waiting: "waiting for you",
  unfinished: "unfinished",
  superseded: "superseded",
};

function awayWords(code) {
  if (!code) return "";
  if (awayLaneStateText[code]) return awayLaneStateText[code];
  const text = String(code).replace(/_/g, " ");
  return text.charAt(0).toUpperCase() + text.slice(1);
}

const awayEndedText = {
  person: "you came back",
  end_time: "its end time passed",
  ceiling: "its ceiling passed",
  stop: "a stop",
  agent_lowered: "ended from an agent session",
  unreadable: "its record could not be trusted",
  unseen: "nobody was told it started",
};

const awayStudioReachHours = 24;

const awayRememberKey = "looptender.away.choice";

const awayDigestDefault = "2h";

const awayDefaultLevels = ["routine", "quiet"];

const awayRecommendedLevel = "routine";

const awayDigestRule = {
  waits:
    "Ordinary notices wait for the next digest. A hold after a refusal or restriction, a hold over metered spend, a spent send limit, every loop held, or a loop finishing still pushes at once. When no digest is left before the end, notices push as they happen.",
  off: "Nothing waits. Every notice pushes as it happens.",
};

const awayFileWithheld = "withheld";

const awayQuestionWithheldText = {
  unreadable: "The question's text could not be read.",
  person_only: "The question's text is shown only to a person's own session on this device.",
  identifiers_off: "The question's text is hidden while identifiers are off.",
};

const awayTitleWait = 2000;

const awayUI = { start: null, summary: null, text: "", reloadOnClose: false, opening: 0 };

function awayClock(iso) {
  const t = new Date(iso);
  if (!iso || Number.isNaN(t.getTime())) return "";
  const now = new Date();
  const sameDay = t.toDateString() === now.toDateString();
  const time = t.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
  return sameDay ? time : `${t.toLocaleDateString([], { weekday: "short" })} ${time}`;
}

function awayScopeLabel(scope) {
  const [kind, ...rest] = String(scope || "").split(":");
  const name = rest.join(":");
  if (kind === "project") {
    const words = name.split(/[-_. ]+/).filter(Boolean).join(" ");
    return words ? words.charAt(0).toUpperCase() + words.slice(1) : "";
  }
  if (kind === "loop") return `Loop ${name}`;
  return scope;
}

async function awayFetchDoc() {
  await identifiersReady;
  const qs = identifiersWanted() ? "?identifiers=1" : "";
  const res = await fetch(new URL(`away${qs}`, api), {
    credentials: "same-origin",
    headers: { Accept: "application/json" },
  });
  if (!res.ok) throw new Error(`Away mode could not be read (HTTP ${res.status}).`);
  return res.json();
}

async function awayFetchInfo() {
  const res = await fetch(api, { credentials: "same-origin", headers: { Accept: "application/json" } });
  if (!res.ok) return null;
  return res.json();
}

function awayStoredChoice() {
  try {
    const v = JSON.parse(localStorage.getItem(awayRememberKey) || "null");
    return v && typeof v === "object" ? v : null;
  } catch {
    return null;
  }
}

function awayLevelCard(level, checked) {
  const meta = awayLevelText[level.level] || { name: level.level, body: "" };
  const id = `away-level-${level.level}`;
  const label = el("label", "away-level");
  label.htmlFor = id;
  if (!level.available) label.classList.add("is-later");
  const input = el("input");
  input.type = "radio";
  input.name = "level";
  input.value = level.level;
  input.id = id;
  input.checked = checked;
  input.disabled = !level.available;
  const head = el("span", "away-level-head");
  head.append(input, el("span", "away-level-name", meta.name));
  label.append(head, el("span", "away-level-body", meta.body));
  const hours = level.maxHours ? Math.min(level.maxHours, awayStudioReachHours) : 0;
  const foot = level.available
    ? [level.level === awayRecommendedLevel ? "Recommended" : "", hours ? `At most ${hours} h` : ""].filter(Boolean).join(" · ")
    : "Later";
  if (foot) label.append(el("span", "away-level-meta", foot));
  return label;
}

function awayShowStartError(text) {
  const p = document.getElementById("away-start-error");
  p.textContent = text || "";
  p.hidden = !text;
}

function awayDefaultLevel(levels, stored) {
  const open = levels.filter((l) => l.available);
  const wanted = stored && awayDefaultLevels.includes(stored.level) ? [stored.level, ...awayDefaultLevels] : awayDefaultLevels;
  for (const name of wanted) {
    const level = open.find((l) => l.level === name);
    if (level) return level;
  }
  return null;
}

async function openAwayStart() {
  if (document.body.dataset.mode === "remote") return;
  const dialog = awayUI.start;
  const grid = document.getElementById("away-levels");
  const scope = document.getElementById("away-scope");
  const go = document.getElementById("away-start-go");
  awayShowStartError("");
  grid.replaceChildren(el("p", "muted", "Reading…"));
  go.disabled = true;
  dialog.showModal();
  let doc;
  let info;
  try {
    [doc, info] = await Promise.all([awayFetchDoc(), awayFetchInfo()]);
  } catch (err) {
    grid.replaceChildren();
    awayShowStartError(err.message);
    return;
  }
  const levels = Array.isArray(doc.levels) ? doc.levels : [];
  const stored = awayStoredChoice();
  const first = awayDefaultLevel(levels, stored);
  grid.replaceChildren(...levels.map((l) => awayLevelCard(l, first && l.level === first.level)));
  scope.replaceChildren();
  const projects = Array.isArray(doc.projects) ? doc.projects : [];
  for (const p of projects) {
    const opt = el("option", "", awayScopeLabel(`project:${p}`));
    opt.value = `project:${p}`;
    scope.append(opt);
  }
  const wanted = (stored && stored.scope) || doc.defaultScope || "";
  if (wanted && [...scope.options].some((o) => o.value === wanted)) scope.value = wanted;
  const digest = document.getElementById("away-digest");
  digest.value = awayDigestDefault;
  if (stored && typeof stored.digest === "string" && [...digest.options].some((o) => o.value === stored.digest)) digest.value = stored.digest;
  if (stored && typeof stored.end === "string") {
    const end = document.getElementById("away-end");
    if ([...end.options].some((o) => o.value === stored.end)) end.value = stored.end;
    document.getElementById("away-remember").checked = true;
  }
  awaySyncEnd();
  awaySyncDigest();
  const person = Boolean(info && info.person === true && info.changes === "all");
  if (!doc.canStart || !person) {
    awayShowStartError("Start away mode from your own Studio session on this device.");
    return;
  }
  if (!projects.length) {
    awayShowStartError("No registered loop has a project yet, so there is nothing to be away from.");
    return;
  }
  go.disabled = !first;
  const checked = grid.querySelector("input:checked");
  if (checked) checked.focus();
}

function awaySyncEnd() {
  const end = document.getElementById("away-end");
  const wrap = document.getElementById("away-at-wrap");
  wrap.hidden = end.value !== "at";
  document.getElementById("away-end-note").hidden = end.value !== "";
}

function awaySyncDigest() {
  const off = document.getElementById("away-digest").value === "off";
  document.getElementById("away-digest-note").hidden = off;
  document.getElementById("away-digest-rule").textContent = off ? awayDigestRule.off : awayDigestRule.waits;
}

function awayStartBody() {
  const form = document.getElementById("away-start-form");
  const level = form.querySelector('input[name="level"]:checked');
  const end = document.getElementById("away-end").value;
  const scope = document.getElementById("away-scope").value;
  if (!level) return { error: "Choose a level." };
  if (!scope) return { error: "Choose what you are away from." };
  const digest = document.getElementById("away-digest").value;
  const body = { action: "start", level: level.value, scope: [scope], digestEvery: digest };
  if (end === "at") {
    const at = document.getElementById("away-at").value;
    const m = /^(\d{2}):(\d{2})$/.exec(at);
    if (!m) return { error: "Choose a time to be back." };
    const when = new Date();
    when.setHours(Number(m[1]), Number(m[2]), 0, 0);
    if (when.getTime() <= Date.now()) when.setDate(when.getDate() + 1);
    body.until = when.toISOString().replace(/\.\d{3}Z$/, "Z");
  } else if (end) {
    body.forMinutes = Number(end);
  }
  return { body, end, scope, digest };
}

function submitAwayStart(event) {
  event.preventDefault();
  const { body, end, scope, digest, error } = awayStartBody();
  if (error) {
    awayShowStartError(error);
    return;
  }
  if (document.getElementById("away-remember").checked) {
    localStorage.setItem(awayRememberKey, JSON.stringify({ end: end === "at" ? "" : end, scope, digest, level: body.level }));
  } else {
    localStorage.removeItem(awayRememberKey);
  }
  awayUI.start.close();
  const name = (awayLevelText[body.level] || { name: body.level }).name;
  openStudioActionReview({
    key: "away",
    action: "start",
    target: "away mode",
    title: `Go away · ${name}`,
    preparePath: "away/prepare",
    confirmPath: "away/confirm",
    prepareBody: body,
    confirmBody: body,
    onConfirmed: (_, { latest }) => {
      if (latest && !review.dialog.open) location.reload();
    },
  });
}

function awayLoopTitle(loop, dir) {
  const loops = (dir && dir.loops) || [];
  const choice = loops.find((l) => (l.name || l.title) === loop);
  if (!choice) return loop;
  const twin = choice.title !== loop && loops.some((l) => l !== choice && l.title === choice.title && (l.detail || "") === (choice.detail || ""));
  const extra = [choice.detail, twin ? loop : ""].filter(Boolean).join(", ");
  return extra ? `${choice.title} (${extra})` : choice.title;
}

function awayLoopNameNote(names, dir) {
  const titled = [...new Set(names)].filter((name) => name && awayLoopTitle(name, dir) !== name);
  if (!titled.length) return "";
  if (titled.length === 1) return `Loop name: ${titled[0]}`;
  return `Loop names: ${titled.map((name) => `${awayLoopTitle(name, dir)} is ${name}`).join("; ")}`;
}

function awayLoopRow(loop, dir, row) {
  const named = awayLoopNameNote([loop], dir);
  const code = row.code ? `Recorded as ${row.code}` : "";
  if (!named && !code) return row;
  const about = code && named ? "Recorded code and loop name" : code ? "Recorded code" : "Loop name";
  return { ...row, note: { label: `${about} for ${row.main}`, text: [code, named].filter(Boolean).join(". ") } };
}

function awayScopeLoop(scope) {
  const text = String(scope || "");
  return text.startsWith("loop:") ? text.slice("loop:".length) : "";
}

function awayUnreadLoop(entry, dir) {
  const names = ((dir && dir.loops) || []).map((l) => l.name || l.title).filter((name) => name && entry.startsWith(`${name}: `));
  return names.sort((a, b) => b.length - a.length)[0] || "";
}

function awayNamesLoops(summary, state) {
  const s = summary || {};
  const lists = [s.needsYou, s.questions, s.permissionNotices, s.decisions, s.failures, s.lanes, s.controls, s.sends];
  if (lists.some((list) => (list || []).some((x) => x.loop))) return true;
  if ((s.unread || []).some((entry) => entry.includes(": "))) return true;
  return ((summary || state || {}).scope || []).some((x) => awayScopeLoop(x));
}

function awayWindowText(s, dir) {
  const start = awayClock(s.since);
  const end = s.ongoing ? "now" : awayClock(s.endedAt);
  const parts = [awayLevelName(s.level, s.extras), (s.scope || []).map((x) => (awayScopeLoop(x) ? `Loop ${awayLoopTitle(awayScopeLoop(x), dir)}` : awayScopeLabel(x))).join(", "), `${start} → ${end}`];
  if (!s.ongoing && s.endedBy && s.endedBy !== "person") parts.push(`ended: ${awayEndedText[s.endedBy] || s.endedBy}`);
  return parts.filter(Boolean).join(" · ");
}

function awayLevelName(level, extras) {
  const name = (awayLevelText[level] || { name: level }).name;
  if (level !== "extended") return name;
  const given = (extras || []).map((x) => x.replace(/-/g, " ")).join(", ") || "extras not reported";
  return `${name} (${given})`;
}

function awayLevelHistory(changes) {
  if (!(changes || []).length) return "";
  const order = Object.keys(awayLevelText);
  const parts = changes.map((c) => {
    const step = order.indexOf(c.to) - order.indexOf(c.from);
    const verb = step < 0 ? "lowered" : step > 0 ? "raised" : "changed";
    return `${verb} to ${awayLevelName(c.to, c.toExtras)} at ${awayClock(c.at)} by ${c.by === "agent" ? "an agent" : "a person"}`;
  });
  return `Level: ${awayLevelName(changes[0].from, changes[0].fromExtras)}, ${parts.join(", ")}.`;
}

function awayLaneTime(l) {
  if (l.settledAt) return `${l.state === "settled" ? "finished" : "ended"} ${awayClock(l.settledAt)}`;
  return l.spawnedAt ? `started ${awayClock(l.spawnedAt)}` : "";
}

function awayDigestRow(d) {
  const counts = [`${d.needsYou} need you`, `${d.decided} decided`, `${d.failed} failed`, `${d.held} held`, d.accepted === false ? "No channel took it" : ""].filter(Boolean);
  return { main: `Digest ${d.n} · ${awayClock(d.at)}`, meta: counts.join(" · ") };
}

function awayDigestSections(digests) {
  if (!Array.isArray(digests) || !digests.length) return [];
  return [{ id: "away-digests", title: "Digests", rows: [...digests].reverse().map(awayDigestRow) }];
}

function awayDecisionSection(decisions, dir) {
  const withheld = decisions.some((d) => d.file === awayFileWithheld);
  return {
    id: "away-decided",
    title: "Decisions recorded",
    hint: withheld && document.body.dataset.mode !== "remote" ? { text: "Show file names in Settings", href: "settings#h-identifiers" } : null,
    rows: decisions.map((d) => awayLoopRow(d.loop, dir, {
      main: awayLoopTitle(d.loop, dir),
      meta: [d.file === awayFileWithheld ? "file withheld" : d.file, awayClock(d.at), d.by ? `by ${d.by}` : "", d.away ? `under ${d.away}` : "", d.afterReturn ? "after return" : ""].filter(Boolean).join(" · "),
    })),
  };
}

const awayAnswerHow = "To answer, run the command in your own terminal, type the reply, then press Ctrl-D. It goes with the loop's next wake and clears no hold. Looptender does not match answers to questions, so one you already answered stays listed.";

const awayLineBreak = /\r\n|[\n\r\v\f\u0085\u2028\u2029]/;

const awayLongQuestion = { lines: 8, characters: 600 };

const awayCommandLabel = "Reply command from Studio:";

function awayShellQuote(text) {
  return `'${text.replaceAll("'", "'\\''")}'`;
}

function awayQuestionRow(q, dir) {
  const title = awayLoopTitle(q.loop, dir);
  const shown = Boolean(q.text) && !q.withheld;
  return awayLoopRow(q.loop, dir, {
    main: `${title} asks`,
    meta: `${awayClock(q.at)} · ${q.question}`,
    label: `Question from ${title}, in the agent's words:`,
    question: shown ? q.text.split(awayLineBreak) : null,
    withheld: shown ? "" : awayQuestionWithheldText[q.withheld] || awayQuestionWithheldText.unreadable,
    command: `looptender reply --loop ${awayShellQuote(q.loop)}`,
  });
}

function awayUnlistedQuestions(count, listed) {
  const n = (count || 0) - listed;
  if (n <= 0) return [];
  return [{ main: `${n} question${n === 1 ? "" : "s"} could not be listed`, meta: "Counted in Need you, but not sent to Studio" }];
}

function awayDecisionNote(c) {
  const parts = [];
  if (c.delegated) parts.push(`${c.delegated} recorded under this absence`);
  if (c.afterReturn) parts.push(`${c.afterReturn} more recorded after your return, not in this count`);
  return parts.join("; ");
}

function awayTelegramRows(s) {
  const rows = [];
  const failed = s.forwardsFailed || 0;
  const folded = s.forwardsFolded || 0;
  if (failed > 0) {
    const last = awayClock(s.forwardFailedAt);
    rows.push({ main: `Telegram did not confirm ${failed} notice${failed === 1 ? "" : "s"}`, meta: [last && `last at ${last}`, "not sent again"].filter(Boolean).join(" · ") });
  }
  if (folded > 0) {
    rows.push({ main: `${folded} notice${folded === 1 ? "" : "s"} over the Telegram limit`, meta: "held back · counted with the held notices" });
  }
  return rows;
}

const awayPermissionCap = 24;

const awayRetryStates = ["notice_failed", "notice_unknown"];


function awayPermissionSaid(n, ongoing) {
  const prompts = `${n.prompts || 1} prompt${(n.prompts || 1) === 1 ? "" : "s"}`;
  const at = awayClock(n.lastAt);
  const asOf = at ? `as of the check at ${at}` : "as of the last check";
  const tries = n.tries ? `Sent ${n.tries} time${n.tries === 1 ? "" : "s"}${at ? `, last at ${at}` : ""}.` : at ? `Last tried at ${at}.` : "";
  const retry = ongoing && awayRetryStates.includes(n.state) ? awayClock(n.retryAt) : "";
  const next = retry ? `tries again from ${retry}` : "not sent again";
  const after = retry
    ? "It is sent again only if the prompt still waits. It is not in the Telegram count yet."
    : "It is already in the Telegram count. If the prompt still waits, answer it in BB.";
  switch (n.state) {
    case "notice_failed":
      return { meta: `Not delivered · ${next}`, note: ["The notice did not reach Telegram.", tries, after] };
    case "notice_unknown":
      return { meta: `Delivery unknown · ${next}`, note: ["Telegram did not confirm the notice, so it may or may not have arrived.", tries, after] };
    case "notice_changed":
      return { meta: "Delivery not confirmed · prompt changed · not sent again", note: ["The prompt changed before its notice was confirmed.", tries, after] };
    case "not_sent_yet":
      return ongoing
        ? { meta: `${prompts} waiting to be sent`, note: [`Not sent ${asOf}. If it is urgent, answer in BB.`] }
        : { meta: `${prompts} not sent before the absence ended`, note: [`Not sent ${asOf}. If a prompt still waits, answer it in BB.`] };
    case "over_the_cap":
      return { meta: `${prompts} over the limit · not sent`, note: [`At most ${awayPermissionCap} prompts are sent in one absence. Seen ${asOf}. If a prompt still waits, answer it in BB.`] };
    case "prompts_unread":
      return { meta: "Prompts could not be read", note: [`BB did not list this loop's prompts ${asOf}, so one may be waiting.`] };
    case "records_unread":
      return { meta: "Any loop may be affected", note: ["Studio cannot tell which notices arrived. A prompt may be waiting."] };
  }
  return { meta: awayWords(n.state), note: ["This Studio does not know this state. A prompt may be waiting."] };
}

function awayPermissionRow(n, ongoing, dir) {
  const said = awayPermissionSaid(n, ongoing);
  const main = n.loop ? awayLoopTitle(n.loop, dir) : "Notice records could not be read";
  const name = awayLoopNameNote([n.loop], dir);
  return { main, meta: said.meta, note: { label: `About ${main}: ${said.meta}`, text: [...said.note, name].filter(Boolean).join(" ") } };
}

function awayPermissionSections(s, dir) {
  const notices = s.permissionNotices || [];
  if (!notices.length) return [];
  const omitted = s.permissionNoticesOmitted || 0;
  return [
    {
      id: "away-permissions",
      title: "Permission notices",
      rows: notices.map((n) => awayPermissionRow(n, s.ongoing, dir)),
      how: omitted > 0 ? `${omitted} more entr${omitted === 1 ? "y is" : "ies are"} not listed.` : "",
    },
  ];
}

function awayMissingModel(state, digests, dir) {
  const st = state || {};
  const m = { counts: [], sections: awayDigestSections(digests) };
  m.title = st.active ? "So far" : "While you were away";
  m.window = st.since ? awayWindowText({ ...st, ongoing: Boolean(st.active) }, dir) : "";
  m.windowNote = awayLoopNameNote(((st.since && st.scope) || []).map(awayScopeLoop), dir);
  m.notice = awayNoticeText(st);
  m.missing = "The summary is not available yet. Try again in a moment.";
  return m;
}

function awayNoticeText(state) {
  return state && state.active && (state.notice === "none_accepted" || state.notice === "no_channel") ? "No channel took the start notice" : "";
}

function awaySummaryModel(s, state, digests, dir) {
  const c = s.counts || {};
  const m = { sections: [] };
  const unread = s.unread || [];
  const questions = s.questions || [];
  const permissions = awayPermissionSections(s, dir);
  const clear = s.allClear && !unread.length && !questions.length && !c.questions && !permissions.length;
  m.title = s.ongoing ? "So far" : clear ? "All clear" : "While you were away";
  m.device = typeof s.device === "string" && identifiersWanted() ? s.device.trim() : "";
  m.window = awayWindowText(s, dir);
  m.windowNote = awayLoopNameNote((s.scope || []).map(awayScopeLoop), dir);
  m.level = awayLevelHistory(s.levelChanges);
  if (s.ongoing) m.notice = awayNoticeText(state);
  const needs = (s.needsYou || [])
    .map((n, i) => ({ n, i }))
    .sort((a, b) => {
      const ra = awayHoldFirst.includes(a.n.kind) ? 0 : 1;
      const rb = awayHoldFirst.includes(b.n.kind) ? 0 : 1;
      return ra - rb || a.i - b.i;
    })
    .map(({ n }) => awayLoopRow(n.loop, dir, { main: awayLoopTitle(n.loop, dir), meta: awayHoldText[n.kind] || awayWords(n.kind), code: n.kind, href: `./?loop=${encodeURIComponent(n.key)}`, action: "Open loop" }));
  needs.push(...questions.map((q) => awayQuestionRow(q, dir)), ...awayUnlistedQuestions(c.questions, questions.length));
  if (s.approvals) {
    needs.push({ main: `${s.approvals} approval${s.approvals === 1 ? "" : "s"} waiting`, meta: "On Overview, under To review", href: "./#h-review", action: "Open To review" });
  }
  if (needs.length) {
    const hidden = questions.some((q) => q.withheld === "identifiers_off") && document.body.dataset.mode !== "remote";
    m.sections.push({
      id: "away-needs",
      title: "Needs you",
      rows: needs,
      hint: hidden ? { text: "Show question text in Settings", href: "settings#h-identifiers" } : null,
      how: questions.length ? awayAnswerHow : "",
    });
  }
  m.sections.push(...permissions);
  if ((s.decisions || []).length) {
    m.sections.push(awayDecisionSection(s.decisions, dir));
  }
  if ((s.failures || []).length) {
    m.sections.push({
      id: "away-failed",
      title: "Failed",
      rows: s.failures.map((f) => awayLoopRow(f.loop, dir, { main: `${awayLoopTitle(f.loop, dir)} · ${f.kind === "lane" ? "Lane failed" : "Check failed"}`, meta: [awayWords(f.detail), awayClock(f.at)].filter(Boolean).join(" · "), code: f.detail })),
    });
  }
  if ((s.lanes || []).length) {
    m.sections.push({
      id: "away-lanes",
      title: "Lanes",
      rows: s.lanes.map((l) => {
        const outcome = l.outcome ? awayOutcomeText[l.outcome] || awayWords(l.outcome).toLowerCase() : "";
        return awayLoopRow(l.loop, dir, { main: `${awayLoopTitle(l.loop, dir)} · ${l.id}`, meta: [awayWords(l.state), outcome, awayLaneTime(l)].filter(Boolean).join(" · "), code: [l.state, l.outcome].filter(Boolean).join(", ") });
      }),
    });
  }
  if ((s.controls || []).length) {
    m.sections.push({ id: "away-holds", title: "Holds and controls", rows: s.controls.map((h) => awayLoopRow(h.loop, dir, { main: `${awayLoopTitle(h.loop, dir)} · ${awayControlText[h.action] || awayWords(h.action)}`, meta: awayClock(h.at), code: h.action })) });
  }
  if ((s.sends || []).length) {
    m.sections.push({
      id: "away-sends",
      title: "Sends",
      rows: s.sends.map((r) => awayLoopRow(r.loop, dir, { main: awayLoopTitle(r.loop, dir), meta: r.cap ? `${r.sent} sent while away · ${r.used} of ${r.cap} used` : `${r.sent} sent while away · ${r.used} used` })),
    });
  }
  const telegram = awayTelegramRows(s);
  if (telegram.length) m.sections.push({ id: "away-telegram", title: "Telegram", rows: telegram });
  m.sections.push(...awayDigestSections(digests));
  const has = new Set(m.sections.map((x) => x.id));
  const tile = (label, value, target, cls, note) => ({ label, value: String(value), target: value > 0 && has.has(target) ? target : "", cls, note });
  m.counts = [
    tile("Need you", c.needsYou || 0, "away-needs", (c.needsYou || 0) > 0 ? "attn" : "", "Only loops in this away scope; Overview counts every loop"),
    tile("Decisions", c.decided || 0, "away-decided", "", awayDecisionNote(c)),
    tile("Lanes", c.lanes || 0, "away-lanes", ""),
    tile("Failed", c.failed || 0, "away-failed", (c.failed || 0) > 0 ? "bad" : ""),
    tile("Checks", c.checks || 0, "", ""),
    tile("Sent while away", c.sends || 0, "away-sends", "", "Sends made while away; each loop's use of its cap is under Sends"),
  ];
  if (clear && !s.ongoing) m.clear = "✓ Nothing needs you and nothing failed.";
  if (unread.length) {
    const loops = unread.map((entry) => awayUnreadLoop(entry, dir));
    const shown = unread.map((entry, i) => (loops[i] ? awayLoopTitle(loops[i], dir) + entry.slice(loops[i].length) : entry));
    m.unread = `Could not read: ${shown.join("; ")}. The counts may be too low.`;
    m.unreadNote = awayLoopNameNote(loops, dir);
  }
  m.foot = `Built from records only · ${s.id}${s.truncated ? " · longer lists show their newest 50 rows" : ""}`;
  return m;
}

function awaySummaryText(m) {
  const lines = [m.title];
  if (m.window) lines.push(m.window);
  if (m.level) lines.push(m.level);
  if (m.notice) lines.push(m.notice);
  if (m.missing) lines.push(m.missing);
  if (m.unread) lines.push(m.unread);
  for (const t of m.counts) lines.push(`${t.label}: ${t.value}`);
  if (m.clear) lines.push(m.clear);
  for (const sec of m.sections) {
    lines.push("", sec.title);
    if (sec.hint) lines.push(sec.hint.text);
    for (const r of sec.rows) {
      lines.push(r.meta ? `${r.main} — ${r.meta}` : r.main);
      if (r.question) lines.push(r.label, ...r.question.map((l) => `| ${l}`));
      else if (r.withheld) lines.push(r.withheld);
      if (r.command) lines.push("", awayCommandLabel, r.command, "");
    }
    if (sec.how) lines.push(sec.how);
  }
  if (m.foot) lines.push("", m.foot);
  return lines.join("\n");
}

let awayNoteSeq = 0;

function awayAnchorNotes(root) {
  for (const btn of root.querySelectorAll("button.note[popovertarget]")) {
    const pop = document.getElementById(btn.getAttribute("popovertarget"));
    if (!pop) continue;
    const name = `--${pop.id}`;
    btn.style.setProperty("anchor-name", name);
    pop.style.setProperty("position-anchor", name);
  }
}

function awayNote(label, text) {
  const btn = el("button", "note");
  btn.append(el("span", "note-i", "i"));
  btn.lastChild.setAttribute("aria-hidden", "true");
  btn.type = "button";
  const id = `away-note-${++awayNoteSeq}`;
  btn.setAttribute("popovertarget", id);
  btn.setAttribute("aria-label", label);
  btn.title = text;
  const pop = el("span", "note-pop", text);
  pop.id = id;
  pop.setAttribute("popover", "");
  return [btn, pop];
}

function awayNotedLine(cls, text, about, note) {
  const line = el("p", cls, text);
  if (note) line.append(" ", ...awayNote(about, note));
  return line;
}

let awayQuestionSeq = 0;

function awayQuestionParts(r) {
  const parts = [];
  if (r.question) {
    const text = el("blockquote", "away-question", r.question.join("\n"));
    text.dir = "auto";
    text.id = `away-question-${++awayQuestionSeq}`;
    parts.push(el("p", "away-question-label", r.label), text);
    if (r.question.length > awayLongQuestion.lines || text.textContent.length > awayLongQuestion.characters) {
      text.classList.add("is-collapsed");
      const more = el("button", "btn small away-question-more", "Show full question");
      more.type = "button";
      more.dataset.awayExpand = text.id;
      more.setAttribute("aria-expanded", "false");
      more.setAttribute("aria-controls", text.id);
      parts.push(more);
    }
  } else {
    parts.push(el("p", "away-question-withheld", r.withheld));
  }
  const line = el("div", "away-answer");
  const copy = el("button", "btn small", "Copy reply command");
  copy.type = "button";
  copy.dataset.awayCommand = r.command;
  const said = el("span", "visually-hidden");
  said.setAttribute("role", "status");
  line.append(el("code", "away-command", r.command), copy, said);
  parts.push(el("p", "away-command-label", awayCommandLabel), line);
  return parts;
}

function awayRenderModel(m) {
  const parts = [];
  if (m.device) {
    const device = el("p", "away-device");
    device.append(el("span", "visually-hidden", "Device: "), el("bdi", "", m.device));
    parts.push(device);
  }
  if (m.window) parts.push(awayNotedLine("away-window", m.window, "Loop names in this away scope", m.windowNote));
  if (m.level) parts.push(el("p", "away-level-history", m.level));
  if (m.notice) parts.push(el("p", "away-notice", m.notice));
  if (m.missing) {
    const missing = el("div", "away-missing");
    const again = el("button", "btn small", "Try again");
    again.type = "button";
    again.dataset.awayOpen = "summary";
    missing.append(el("p", "", m.missing), again);
    parts.push(missing);
  }
  if (m.unread) parts.push(awayNotedLine("away-unread", m.unread, "Loop names in what could not be read", m.unreadNote));
  const counts = el("ul", "away-counts");
  for (const t of m.counts) {
    const li = el("li", `away-count ${t.cls}`.trim());
    const box = t.target ? el("a") : el("span", "away-count-static");
    if (t.target) box.href = `#${t.target}`;
    box.append(el("span", "away-count-value", t.value), el("span", "away-count-label", t.label));
    li.append(box);
    if (t.note) li.append(...awayNote(`About ${t.label}`, t.note));
    counts.append(li);
  }
  if (m.counts.length) parts.push(counts);
  if (m.clear) {
    const clear = el("p", "away-clear");
    clear.append(el("span", "away-check", m.clear.slice(0, 1)), document.createTextNode(m.clear.slice(1)));
    parts.push(clear);
  }
  for (const sec of m.sections) {
    const section = el("section", "away-section");
    section.id = sec.id;
    section.setAttribute("aria-labelledby", `${sec.id}-h`);
    const h = el("h3", "", sec.title);
    h.id = `${sec.id}-h`;
    const list = el("ul", "away-rows");
    for (const r of sec.rows) {
      const li = el("li", "away-row-item");
      const text = el("div", "away-row-text");
      text.append(el("span", "away-row-main", r.main));
      if (r.meta) {
        const meta = el("span", "away-row-meta", r.meta);
        if (r.note) {
          const line = el("span", "away-row-meta-line");
          line.append(meta, ...awayNote(r.note.label, r.note.text));
          text.append(line);
        } else {
          text.append(meta);
        }
      }
      li.append(text);
      if (r.command) {
        li.classList.add("is-question");
        li.append(...awayQuestionParts(r));
      }
      if (r.href) {
        const a = el("a", "btn small", r.action);
        a.href = r.href;
        li.append(a);
      }
      list.append(li);
    }
    section.append(h);
    if (sec.hint) {
      const hint = el("a", "away-section-hint", sec.hint.text);
      hint.href = sec.hint.href;
      section.append(hint);
    }
    section.append(list);
    if (sec.how) section.append(el("p", "away-answer-how", sec.how));
    parts.push(section);
  }
  if (m.foot) parts.push(el("p", "away-foot", m.foot));
  return parts;
}

function renderAwaySummary(s, state, digests, dir) {
  const body = document.getElementById("away-summary-body");
  const title = document.getElementById("away-summary-title");
  const recorded = Boolean((state && (state.active || state.id)) || (digests && digests.length));
  if (!s && !recorded) {
    title.textContent = "Away mode";
    document.getElementById("away-summary-back").hidden = true;
    body.replaceChildren(el("p", "muted", state && state.unreadable ? "The away record could not be read, so it counts as ended." : "No absence is recorded yet."));
    awayUI.text = "";
    return;
  }
  document.getElementById("away-summary-back").hidden = s ? !s.ongoing : !state || !state.active;
  const m = s ? awaySummaryModel(s, state, digests, dir) : awayMissingModel(state, digests, dir);
  title.textContent = m.title;
  body.replaceChildren(...awayRenderModel(m));
  awayAnchorNotes(body);
  awayUI.text = awaySummaryText(m);
}

async function openAwaySummary() {
  const dialog = awayUI.summary;
  const opening = ++awayUI.opening;
  document.getElementById("away-summary-body").replaceChildren(el("p", "muted", "Reading…"));
  if (!dialog.open) dialog.showModal();
  try {
    const doc = await awayFetchDoc();
    const dir = awayNamesLoops(doc.summary, doc.state) ? await loadLoopDirectory(AbortSignal.timeout(awayTitleWait)) : null;
    if (opening !== awayUI.opening) return;
    renderAwaySummary(doc.summary || null, doc.state || null, doc.digests, dir);
  } catch (err) {
    if (opening !== awayUI.opening) return;
    document.getElementById("away-summary-body").replaceChildren(el("p", "error-line", err.message));
  }
  document.getElementById("away-summary-title").focus();
}

function awayShowEnded() {
  const idle = document.getElementById("away-idle-control");
  for (const slot of document.querySelectorAll("[data-away-slot]")) {
    if (idle) slot.replaceChildren(idle.content.cloneNode(true));
    else slot.replaceChildren();
  }
  for (const line of document.querySelectorAll("[data-away-line]")) line.remove();
}

async function awayBack(button) {
  if (button) button.disabled = true;
  try {
    const info = await awayFetchInfo();
    if (!info || !info.form) throw new Error("This Studio session cannot make changes.");
    const prep = await post("away/prepare", { action: "end" }, info.form);
    const preview = prep && prep.preview;
    if (!preview && prep && prep.result && prep.result.outcome === "unchanged") {
      awayUI.reloadOnClose = true;
      awayShowEnded();
      await openAwaySummary();
      return;
    }
    if (!preview) throw new Error((prep && prep.result && prep.result.text) || "Away mode could not be ended.");
    const done = await post("away/confirm", { action: "end" }, preview.form);
    const result = done && done.result;
    if (!result || (result.outcome !== "done" && result.outcome !== "unchanged")) {
      throw new Error((result && result.text) || "Away mode could not be ended.");
    }
    awayUI.reloadOnClose = true;
    awayShowEnded();
    await openAwaySummary();
  } catch (err) {
    if (button) button.disabled = false;
    awayUI.reloadOnClose = false;
    document.getElementById("away-summary-body").replaceChildren(el("p", "error-line", err.message));
    if (!awayUI.summary.open) awayUI.summary.showModal();
  }
}

async function awayCopy(button) {
  if (!awayUI.text) return;
  try {
    await navigator.clipboard.writeText(awayUI.text);
    button.textContent = "Copied";
  } catch {
    button.textContent = "Copy failed";
  }
  setTimeout(() => {
    button.textContent = "Copy as text";
  }, 1500);
}

function awayExpandQuestion(button) {
  const open = button.getAttribute("aria-expanded") !== "true";
  button.setAttribute("aria-expanded", String(open));
  button.textContent = open ? "Show less" : "Show full question";
  document.getElementById(button.dataset.awayExpand).classList.toggle("is-collapsed", !open);
  if (!open) button.scrollIntoView({ block: "nearest" });
}

async function awayCopyCommand(button) {
  const copied = await copyText(button.dataset.awayCommand);
  button.textContent = copied ? "Copied" : "Copy failed";
  const said = button.parentElement.querySelector('[role="status"]');
  said.textContent = copied ? "Reply command copied" : "The reply command could not be copied";
  setTimeout(() => {
    button.textContent = "Copy reply command";
    said.textContent = "";
  }, 2000);
}

function awayInit() {
  awayUI.start = document.getElementById("away-start");
  awayUI.summary = document.getElementById("away-summary");
  if (!awayUI.start || !awayUI.summary) return;
  document.getElementById("away-start-form").addEventListener("submit", submitAwayStart);
  awayAnchorNotes(awayUI.start);
  document.getElementById("away-end").addEventListener("change", awaySyncEnd);
  document.getElementById("away-digest").addEventListener("change", awaySyncDigest);
  awaySyncDigest();
  document.getElementById("away-copy").addEventListener("click", (event) => awayCopy(event.currentTarget));
  awayUI.summary.addEventListener("close", () => {
    if (awayUI.reloadOnClose) location.reload();
  });
  document.addEventListener("click", (event) => {
    const open = event.target.closest("[data-away-open]");
    if (open) {
      if (open.dataset.awayOpen === "start") openAwayStart();
      else openAwaySummary();
      return;
    }
    const expand = event.target.closest("[data-away-expand]");
    if (expand) {
      awayExpandQuestion(expand);
      return;
    }
    const command = event.target.closest("[data-away-command]");
    if (command) {
      awayCopyCommand(command);
      return;
    }
    const back = event.target.closest("[data-away-back]");
    if (back) {
      awayBack(back);
      return;
    }
    const pause = event.target.closest("[data-away-pause-all]");
    if (pause) {
      pause.focus();
      openReview({ dataset: { action: "pause", key: "all", loop: "all loops" } });
      return;
    }
    const close = event.target.closest("[data-away-close]");
    if (close) {
      const dialog = close.closest("dialog");
      if (dialog) dialog.close();
    }
  });
}

document.addEventListener("DOMContentLoaded", awayInit);

function measureFixedBars() {
  if (!("ResizeObserver" in window)) return;
  const bars = [
    [document.querySelector(".phone-top"), "--phone-top-bar"],
    [document.querySelector("nav.side"), "--phone-tab-bar"],
  ];
  const measure = () => {
    for (const [bar, name] of bars) {
      if (bar) document.documentElement.style.setProperty(name, `${bar.offsetHeight}px`);
    }
  };
  const observer = new ResizeObserver(measure);
  for (const [bar] of bars) {
    if (bar) observer.observe(bar, { box: "border-box" });
  }
}

document.addEventListener("DOMContentLoaded", measureFixedBars);
