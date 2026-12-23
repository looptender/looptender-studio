import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function control(request, path) {
  expect((await request.post(`/fixture/${path}`)).ok()).toBe(true);
}

async function openCheckpoint(page, loop = "k-api", lane = "usage-reading") {
  await page.goto(`/s/dev/studio/work?loop=${loop}&lane=${lane}`);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await page.locator("[data-wc-strip] [data-wc-open]").click();
  return page.locator("#work-checkpoint-dialog");
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

async function readable(page, dialog) {
  expect(await dialog.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
  const { violations } = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

async function changeRoutes(page, change) {
  await page.route("**/api/v2/routes?*", async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    change(doc);
    await route.fulfill({ response, json: doc });
  });
}

const offered = (dialog) => dialog.locator("#wc-route-pick option").evaluateAll((all) => all.map((o) => o.value));

test.beforeEach(async ({ request }) => {
  await control(request, "reset");
});

test.afterEach(async ({ request }) => {
  await control(request, "reset");
});

for (const scheme of ["light", "dark"]) {
  test(`checkpoint offers the routes this loop has, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await control(request, "headless-routes");
    const dialog = await openCheckpoint(page);
    const pick = dialog.getByLabel("Destination route", { exact: true });
    await expect(pick).toBeFocused();
    await expect(pick.locator("option")).toHaveText([
      "Choose a route…",
      "Coordinator's own route — claude-opus-5-5 · high",
      "claude-opus-a — claude-opus-5-5 · high — claude-a",
      "codex-high-a — gpt-5.3-codex · high — codex-a",
      "claude-sonnet-b — claude-sonnet-5-5 · medium — claude-b",
      "claude-opus-headless — claude-opus-5-5 · high — claude-b",
      "claude-sonnet-headless — claude-sonnet-5-5 · medium — claude-b",
      "codex-headless — gpt-5.3-codex · high — codex-a",
      "Named route…",
    ]);
    expect(await pick.locator("optgroup").evaluateAll((all) => all.map((g) => g.label))).toEqual(["This loop's routes", "Standard route order"]);
    await expect(dialog.locator("#wc-route")).toBeHidden();
    await pick.selectOption("route:codex-high-a");
    await readable(page, dialog);
    await shoot(page, testInfo, `${scheme}-checkpoint-routes`);
  });
}

test("checkpoint prepare accepts every route offered, with and without a successor lane", async ({ page, request }) => {
  await control(request, "headless-routes");
  const dialog = await openCheckpoint(page);
  const pick = dialog.locator("#wc-route-pick");
  await expect(pick.locator("optgroup")).toHaveCount(2);
  const all = (await offered(dialog)).filter((v) => v.startsWith("route:"));
  expect(all).toHaveLength(7);
  for (const value of all) {
    await pick.selectOption(value);
    const sent = page.waitForRequest("**/checkpoint/prepare");
    await dialog.locator("#wc-prepare").click();
    expect((await sent).postDataJSON().route).toBe(value.replace("route:", ""));
    await expect(dialog.locator("#wc-review"), value).toBeVisible();
    await dialog.locator("#wc-back").click();
    await expect(pick).toBeFocused();
    await expect(pick).toHaveValue(value);
  }

  await pick.selectOption("route:codex-high-a");
  await dialog.locator("#wc-spawn").check();
  await expect(pick).toHaveValue("");
  await expect(dialog.locator("#wc-route-hint")).toHaveText("5 routes that cannot start a successor lane are left out.");
  expect(await offered(dialog)).toEqual(["", "route:claude-opus-headless", "route:claude-sonnet-headless", "named"]);
  for (const value of ["route:claude-opus-headless", "route:claude-sonnet-headless"]) {
    await pick.selectOption(value);
    await dialog.locator("#wc-prepare").click();
    await expect(dialog.locator("#wc-review"), value).toBeVisible();
    await dialog.locator("#wc-back").click();
  }
  await dialog.locator("#wc-spawn").uncheck();
  await expect(pick).toHaveValue("route:claude-sonnet-headless");
  await expect(dialog.locator("#wc-route-hint")).toBeEmpty();
});

const everyRoute = ["primary", "claude-opus-a", "codex-high-a", "claude-sonnet-b", "claude-opus-headless", "claude-sonnet-headless", "codex-headless"];
const asOffered = (ids) => ["", ...ids.map((id) => `route:${id}`), "named"];
const rows = (doc) => {
  const loop = doc.loops.find((l) => l.key === "k-api");
  return { loop, all: [...doc.standard.routes, ...doc.loops.flatMap((l) => [l.first, ...l.routes])] };
};

for (const { name, controls = [], change, starts } of [
  {
    name: "offers the coordinator's own route when the core says it can start one",
    controls: ["headless-coordinator?key=k-api"],
    starts: ["primary", "claude-opus-headless", "claude-sonnet-headless", "codex-headless"],
  },
  {
    name: "goes by the loop's row, not the standard row with the same ID",
    controls: ["headless-coordinator?key=k-api", "lane-provider?key=k-api&value=codex"],
    starts: ["codex-headless"],
  },
  {
    name: "goes by the standard row when the loop's route with the same ID is off",
    controls: ["headless-coordinator?key=k-api"],
    change: (doc) => {
      const { loop } = rows(doc);
      Object.assign(loop.routes.find((r) => r.id === "claude-opus-headless"), { disabled: true, startsLane: false });
      const codex = loop.routes.find((r) => r.id === "codex-headless");
      codex.disabled = true;
      delete codex.startsLane;
    },
    starts: ["primary", "claude-sonnet-headless", "claude-opus-headless"],
  },
  {
    name: "keeps the earlier rule for a core that never answers",
    controls: ["starts-lane?value=older"],
    starts: ["primary", "claude-opus-headless", "claude-sonnet-headless"],
  },
  {
    name: "keeps a route the core left unanswered",
    change: (doc) => {
      const { loop } = rows(doc);
      delete loop.first.startsLane;
      delete loop.routes.find((r) => r.id === "codex-high-a").startsLane;
      delete doc.standard.routes.find((r) => r.id === "codex-headless").startsLane;
    },
    starts: ["primary", "codex-high-a", "claude-opus-headless", "claude-sonnet-headless", "codex-headless"],
  },
  {
    name: "offers none when the core says none can",
    change: (doc) => { for (const r of rows(doc).all) r.startsLane = false; },
    starts: [],
  },
]) {
  test(`checkpoint with a successor lane ${name}`, async ({ page, request }) => {
    await control(request, "headless-routes");
    for (const path of controls) await control(request, path);
    if (change) await changeRoutes(page, change);
    const dialog = await openCheckpoint(page);
    await expect(dialog.locator("#wc-route-pick optgroup").first()).toBeAttached();
    expect((await offered(dialog)).toSorted()).toEqual(asOffered(everyRoute).toSorted());
    await dialog.locator("#wc-spawn").check();
    expect(await offered(dialog)).toEqual(asOffered(starts));
    await dialog.locator("#wc-spawn").uncheck();
    expect((await offered(dialog)).toSorted()).toEqual(asOffered(everyRoute).toSorted());
  });
}

test("checkpoint shows why a standard route was refused and takes another choice @layout", async ({ page, request }, testInfo) => {
  await control(request, "headless-routes");
  await control(request, "lane-provider?key=k-api&value=codex");
  const dialog = await openCheckpoint(page);
  const pick = dialog.locator("#wc-route-pick");
  await expect(pick.locator("optgroup")).toHaveCount(2);
  await dialog.locator("#wc-spawn").check();
  await pick.selectOption("route:claude-sonnet-headless");
  await dialog.locator("#wc-prepare").click();
  await expect(dialog.locator("#wc-error")).toContainText('route provider "claude-code" is not this loop\'s lane provider "codex"');
  await expect(dialog.locator("#wc-review")).toBeHidden();
  await readable(page, dialog);
  await dialog.locator("#wc-error").scrollIntoViewIfNeeded();
  await shoot(page, testInfo, "checkpoint-successor-refused");
  await dialog.locator("#wc-spawn").uncheck();
  await pick.selectOption("route:codex-high-a");
  await dialog.locator("#wc-prepare").click();
  await expect(dialog.locator("#wc-review-summary")).toContainText("codex-high-a");
  await dialog.locator("#wc-back").click();
  await expect(dialog.locator("#wc-error")).toBeEmpty();
});

test("checkpoint can go back and choose again when lane settings change during the review", async ({ page, request }) => {
  await control(request, "headless-routes");
  await control(request, "headless-coordinator?key=k-api");
  const dialog = await openCheckpoint(page);
  const pick = dialog.locator("#wc-route-pick");
  const confirm = dialog.locator("#wc-confirm");
  await expect(pick.locator("optgroup")).toHaveCount(1);
  await dialog.locator("#wc-spawn").check();
  await pick.selectOption("route:claude-sonnet-headless");
  await dialog.locator("#wc-prepare").click();
  await expect(dialog.locator("#wc-review")).toBeVisible();
  await control(request, "lane-provider?key=k-api&value=codex");
  await confirm.click();
  await expect(dialog.locator("#wc-review-result")).toContainText("lane settings no longer allow the destination route");
  await expect(confirm).toHaveText("Review again");
  await confirm.click();
  await expect(dialog.locator("#wc-review-result")).toContainText('is not this loop\'s lane provider "codex"');
  await dialog.locator("#wc-back").click();
  await expect(pick).toBeFocused();
  await pick.selectOption("route:codex-headless");
  await dialog.locator("#wc-prepare").click();
  await expect(dialog.locator("#wc-review-summary")).toContainText("codex-headless");
  await expect(dialog.locator("#wc-review-result")).toBeEmpty();
  await expect(confirm).toHaveText("Confirm checkpoint");
});

for (const scheme of ["light", "dark"]) {
  test(`checkpoint counts the routes left out of a successor lane, in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await control(request, "headless-routes");
    const dialog = await openCheckpoint(page);
    await expect(dialog.locator("#wc-route-pick optgroup")).toHaveCount(2);
    await dialog.locator("#wc-spawn").check();
    await shoot(page, testInfo, `${scheme}-checkpoint-successor`);
    await expect(dialog.locator("#wc-route-hint")).toHaveText("5 routes that cannot start a successor lane are left out.");
    await readable(page, dialog);
  });
}

test("checkpoint needs a route and takes a typed one", async ({ page }) => {
  const dialog = await openCheckpoint(page);
  const pick = dialog.locator("#wc-route-pick");
  await expect(pick.locator("optgroup")).toHaveCount(1);
  let prepared = 0;
  page.on("request", (r) => { if (r.url().endsWith("/checkpoint/prepare")) prepared += 1; });
  await dialog.locator("#wc-prepare").click();
  await pick.selectOption("named");
  await expect(dialog.getByLabel("Route name")).toBeFocused();
  await dialog.locator("#wc-prepare").click();
  expect(prepared).toBe(0);
  await dialog.locator("#wc-route").fill("cursor-grok");
  await dialog.locator("#wc-prepare").click();
  await expect(dialog.locator("#wc-error")).toContainText("Destination route is not an enabled route on this loop");
  await dialog.locator("#wc-route").fill("codex-high-a");
  await dialog.locator("#wc-prepare").click();
  await expect(dialog.locator("#wc-review-summary")).toContainText("codex-high-a");
});

test("checkpoint leaves out a current route that is no longer in the loop's list", async ({ page }) => {
  await changeRoutes(page, (doc) => {
    const loop = doc.loops.find((l) => l.key === "k-api");
    loop.routes.push({ ...loop.routes[0], id: "example-dropped", rank: 9, notInList: true });
  });
  const dialog = await openCheckpoint(page);
  await expect(dialog.locator("#wc-route-pick optgroup")).toHaveCount(1);
  expect(await offered(dialog)).toEqual(["", "route:primary", "route:claude-opus-a", "route:codex-high-a", "route:claude-sonnet-b", "named"]);
});

test("checkpoint says routes could not be read and keeps typing possible", async ({ page, request }, testInfo) => {
  await control(request, "read-failed?value=routes");
  const dialog = await openCheckpoint(page);
  const hint = dialog.locator("#wc-route-hint");
  await expect(hint).toHaveText("Couldn't read routes (HTTP 500). Type a route's name, or reopen this to try again.");
  await expect(dialog.locator("#wc-route-pick")).toBeHidden();
  const typed = dialog.getByLabel("Route name");
  await expect(typed).toBeFocused();
  await readable(page, dialog);
  await shoot(page, testInfo, "checkpoint-routes-unread");
  await typed.fill("codex-high-a");
  await dialog.locator("#wc-prepare").click();
  await expect(dialog.locator("#wc-review-summary")).toContainText("codex-high-a");

  await control(request, "read-failed?value=");
  await dialog.locator("#wc-review-close").click();
  await page.locator("[data-wc-strip] [data-wc-open]").click();
  await expect(dialog.locator("#wc-route-pick optgroup")).toHaveCount(1);
  await expect(dialog.locator("#wc-route-pick")).toHaveValue("");
  await expect(hint).toBeEmpty();
  await expect(typed).toBeHidden();
});

test("checkpoint says names are withheld on a remote device", async ({ page, request }) => {
  await control(request, "changes?value=remote");
  const dialog = await openCheckpoint(page);
  await expect(dialog.locator("#wc-route-hint")).toHaveText("Route names are withheld in this session. Type a route's name.");
  await expect(dialog.locator("#wc-route-pick")).toBeHidden();
  await expect(dialog.locator("#wc-route")).toBeVisible();
});

for (const { name, change, hint, routes } of [
  {
    name: "the standard order",
    change: (doc) => Object.assign(doc.standard, { state: "unreadable", routes: [] }),
    hint: "Couldn't read the standard route order.",
    routes: ["route:primary", "route:claude-opus-a", "route:codex-high-a", "route:claude-sonnet-b"],
  },
  {
    name: "the loop",
    change: (doc) => { doc.loops = doc.loops.filter((l) => l.key !== "k-api"); },
    hint: "Couldn't read this loop's routes.",
    routes: ["route:claude-opus-a", "route:codex-high-a", "route:claude-sonnet-b"],
  },
]) {
  test(`checkpoint lists the rest when ${name} is unreadable`, async ({ page }) => {
    await changeRoutes(page, change);
    const dialog = await openCheckpoint(page);
    await expect(dialog.locator("#wc-route-hint")).toHaveText(`${hint} Use Named route… for one that is not listed.`);
    expect(await offered(dialog)).toEqual(["", ...routes, "named"]);
  });
}

test("a late routes answer does not replace the lane opened after it", async ({ page }) => {
  let release;
  const held = new Promise((resolve) => { release = resolve; });
  let reads = 0;
  await page.route("**/api/v2/routes?*", async (route) => {
    reads += 1;
    if (reads > 1) return route.continue();
    await held;
    return route.fulfill({ status: 500, body: "" });
  });
  const dialog = await openCheckpoint(page);
  await expect(dialog.locator("#wc-route-pick option").first()).toHaveText("Reading routes…");
  await dialog.locator("#wc-cancel").click();
  await page.locator("[data-wc-strip] [data-wc-open]").click();
  await expect(dialog.locator("#wc-route-pick optgroup")).toHaveCount(1);
  const late = page.waitForResponse((r) => r.url().includes("/api/v2/routes") && r.status() === 500);
  release();
  await late;
  await expect(dialog.locator("#wc-route-hint")).toBeEmpty();
  await expect(dialog.locator("#wc-route-pick optgroup")).toHaveCount(1);
});
