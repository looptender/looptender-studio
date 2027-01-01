import { mkdirSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const endpoint = "/s/dev/api/v2/activity";
const activity = /\/activity\/?(?:\?|$)/;
const expected = ["7 messages sent", "4 wakes withheld", "36 quiet checks", "1 session reset"];
const counts = { silent: 36, withheld: 4, sent: 7, resets: 1, activityPartial: false, resetsPartial: false };
const zeros = { ...counts, silent: 0, withheld: 0, sent: 0, resets: 0 };
const summary = {
  schemaVersion: 2,
  from: "2026-05-06T00:00:00Z",
  readAt: "2026-05-12T09:15:00Z",
  registered: 13,
  counted: 11,
};

async function open(page, request, mode, respond) {
  await request.post("/fixture/reset");
  if (mode) await request.post("/fixture/changes?value=" + mode);
  const reads = [];
  page.on("request", (req) => {
    if (activity.test(req.url())) reads.push([req.method(), req.url()]);
  });
  if (respond) await page.route(activity, respond);
  await page.goto(studio);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  const section = page.locator("[data-device-activity]");
  const items = section.locator("li");
  const about = section.locator("button.note");
  const get = ["GET", new URL(endpoint, page.url()).href];
  return { section, items, about, reads, get };
}

function storage(page) {
  return page.evaluate(() => JSON.stringify([{ ...localStorage }, { ...sessionStorage }]));
}

function answered(page) {
  return page.waitForResponse((response) => activity.test(response.url()));
}

test("Overview shows a week of device activity by itself without saving it", async ({ page, request }) => {
  const { section, items, about, reads, get } = await open(page, request);
  await expect(items).toHaveText(expected);
  await expect(section).toContainText("Last 7 days");
  await expect(section.getByRole("button")).toHaveCount(1);
  await expect(section.locator("h2")).toHaveCount(0);
  expect(reads).toEqual([get]);
  expect(await storage(page)).not.toMatch(/withheld|silent|quiet checks/);
  await about.click();
  await expect(section.locator(".note-pop")).toBeVisible();
  await expect(section.locator(".note-pop")).toContainText(/\d+ of \d+ loops counted/);
  for (const item of [section, ...await items.all()]) {
    expect(await item.evaluate((el) => {
      const rect = el.getBoundingClientRect();
      return rect.left >= -1 && rect.right <= document.documentElement.clientWidth + 1
        && el.scrollWidth <= el.clientWidth + 1;
    })).toBe(true);
  }
});

test("the row comes last on Overview so that loading it moves nothing", async ({ page, request }) => {
  let take;
  const pending = new Promise((resolve) => { take = resolve; });
  const { section, items } = await open(page, request, null, take);
  const route = await pending;
  await expect(section).toBeHidden();
  const table = page.locator("section:has(> .section-head > #h-loops)");
  const before = await table.boundingBox();
  await route.continue();
  await expect(items).toHaveText(expected);
  expect(await table.boundingBox()).toEqual(before);
});

test("remote Overview reads no device activity", async ({ page, request }) => {
  const { section, items, reads } = await open(page, request, "remote");
  await expect(page.locator("body")).toHaveAttribute("data-mode", "remote");
  await page.evaluate(() => refreshBoard());
  await expect(section).toBeHidden();
  await expect(items).toHaveCount(0);
  expect(reads).toEqual([]);
});

test("read-only Overview shows device activity", async ({ page, request }) => {
  const { items } = await open(page, request, "off");
  await expect(items).toHaveText(expected);
});

for (const [name, reply] of [
  ["a busy scan", { status: 409, body: "activity_busy\n" }],
  ["an older core", { status: 404, body: "404 page not found\n" }],
  ["unreadable histories", { json: { ...summary, counted: 0 } }],
  ["no registered loops", { json: { ...summary, registered: 0, counted: 0 } }],
  ["a week without activity", { json: { ...summary, counts: zeros } }],
  ["an inconsistent reply", { json: { ...summary, counted: 0, counts } }],
  ["an oversized reply", { contentType: "application/json", body: JSON.stringify({ ...summary, counts }).padEnd(513) }],
]) {
  test("Overview shows no row for " + name, async ({ page, request }) => {
    const settled = answered(page);
    const { section, reads, get } = await open(page, request, null, (route) => route.fulfill(reply));
    await settled;
    await page.waitForFunction(() => !deviceActivity.read && deviceActivity.next > 0);
    await expect(section).toBeHidden();
    await expect(section).toBeEmpty();
    expect(reads).toEqual([get]);
  });
}

for (const [name, values, labels, gap] of [
  ["partial activity", { ...counts, activityPartial: true }, ["7+ messages sent", "4+ wakes withheld", "36+ quiet checks", "1 session reset"], true],
  ["partial resets", { ...counts, resetsPartial: true }, ["7 messages sent", "4 wakes withheld", "36 quiet checks", "1+ session resets"], true],
  ["single events", { ...counts, silent: 1, withheld: 1, sent: 1 }, ["1 message sent", "1 wake withheld", "1 quiet check", "1 session reset"], false],
]) {
  test("Overview qualifies each total for " + name, async ({ page, request }) => {
    const { items, about } = await open(page, request, null, (route) =>
      route.fulfill({ json: { ...summary, counts: values } }));
    await expect(items).toHaveText(labels);
    await expect(about).toHaveAttribute("title", /11 of 13 loops counted/);
    const title = await about.getAttribute("title");
    expect(title.includes("at least")).toBe(gap);
  });
}

test("showing identifiers still sends a bare activity GET", async ({ page, request }) => {
  const { items, reads, get } = await open(page, request);
  await expect(items).toHaveText(expected);
  await page.goto(studio + "settings");
  const toggle = page.locator("[data-ident-toggle]");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await page.goto(studio);
  await expect(items).toHaveText(expected);
  expect(reads).toEqual([get, get]);
});

test("live updates and loop selection keep the row, its focus and one read", async ({ page, request }) => {
  const { items, about, reads, get } = await open(page, request);
  await expect(items).toHaveText(expected);
  await about.focus();
  await page.evaluate(() => refreshBoard());
  await expect(items).toHaveText(expected);
  await expect(about).toBeFocused();
  await page.locator('.loop-link[href="?loop=k-api"]').first().click();
  await expect(page.locator(".loop-detail")).toBeVisible();
  await expect(items).toHaveText(expected);
  expect(reads).toEqual([get]);
});

test("an open Overview reads again only after ten minutes", async ({ page, request }) => {
  let sent = 7;
  const { items, reads } = await open(page, request, null, (route) =>
    route.fulfill({ json: { ...summary, counts: { ...counts, sent } } }));
  await expect(items.first()).toHaveText("7 messages sent");
  sent = 8;
  const later = (minutes) => page.evaluate(async (ms) => {
    const real = Date.now;
    Date.now = () => real() + ms;
    try { await refreshBoard(); } finally { Date.now = real; }
  }, minutes * 60000);
  await later(9);
  expect(reads).toHaveLength(1);
  await later(11);
  await expect(items.first()).toHaveText("8 messages sent");
  expect(reads).toHaveLength(2);
});

test("leaving the page drops the totals and a late reply", async ({ page, request }) => {
  let hold = false;
  let take;
  const pending = new Promise((resolve) => { take = resolve; });
  const { section, items, reads } = await open(page, request, null, (route) => (hold ? take(route) : route.continue()));
  await expect(items).toHaveText(expected);
  hold = true;
  await page.evaluate(() => {
    dispatchEvent(new PageTransitionEvent("pagehide"));
    dispatchEvent(new PageTransitionEvent("pageshow"));
  });
  const route = await pending;
  await expect(section).toBeHidden();
  await page.evaluate(() => dispatchEvent(new PageTransitionEvent("pagehide")));
  await route.fulfill({ json: { ...summary, counts } }).catch(() => {});
  await expect(section).toBeEmpty();
  expect(reads).toHaveLength(2);
});

test("the row in each theme @layout", async ({ page, request }, testInfo) => {
  for (const scheme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme: scheme });
    const { section, items } = await open(page, request);
    await expect(items).toHaveText(expected);
    await expect(section.locator("button.note")).toBeVisible();
    if (!process.env.SCREENSHOT_DIR) continue;
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${scheme}-overview.png`), fullPage: true });
  }
});
