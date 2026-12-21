import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const endpoint = "/s/dev/api/v2/activity";
const activity = /\/activity\/?(?:\?|$)/;
const expected = ["36", "4", "7", "1"];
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
  const read = page.locator("#device-activity-read");
  const hide = page.locator("#device-activity-hide");
  const result = section.locator("[data-activity-result]");
  const totals = result.locator("dl dd");
  const get = ["GET", new URL(endpoint, page.url()).href];
  return { section, read, hide, result, totals, reads, get };
}

function storage(page) {
  return page.evaluate(() => [{ ...localStorage }, { ...sessionStorage }]);
}

test("Overview reads device activity only on request and hides it without saving", async ({ page, request }) => {
  const { section, read, hide, result, totals, reads, get } = await open(page, request);
  await expect(read).toBeVisible();
  await expect(totals).toHaveCount(0);
  expect(reads).toEqual([]);
  const before = await storage(page);
  await read.click();
  await expect(totals).toHaveText(expected);
  expect(reads).toEqual([get]);
  expect(await storage(page)).toEqual(before);
  await expect(hide).toBeVisible();
  for (const item of [section, result, hide, ...await totals.all()]) {
    await expect(item).toBeVisible();
    expect(await item.evaluate((el) => {
      const rect = el.getBoundingClientRect();
      return rect.left >= -1 && rect.right <= document.documentElement.clientWidth + 1 &&
        el.scrollWidth <= el.clientWidth + 1;
    })).toBe(true);
  }
  await hide.click();
  await expect(result).toBeEmpty();
  await expect(read).toBeEnabled();
  expect(await storage(page)).toEqual(before);
  expect(reads).toEqual([get]);
  await read.click();
  await expect(totals).toHaveText(expected);
  expect(reads).toEqual([get, get]);
});

test("remote Overview offers no device read", async ({ page, request }) => {
  const { read, totals, reads } = await open(page, request, "remote");
  await expect(page.locator("body")).toHaveAttribute("data-mode", "remote");
  await expect(read).toBeHidden();
  await expect(totals).toHaveCount(0);
  expect(reads).toEqual([]);
});

test("read-only Overview retries a busy scan on request", async ({ page, request }) => {
  let busy = true;
  const { read, section, totals, reads, get } = await open(page, request, "off", (route) => {
    if (busy) return route.fulfill({ status: 409, body: "activity_busy\n" });
    return route.continue();
  });
  await read.click();
  await expect(section.locator("[role=status]")).toContainText("Try again");
  await expect(totals).toHaveCount(0);
  await expect(read).toBeEnabled();
  expect(reads).toEqual([get]);
  busy = false;
  await read.click();
  await expect(totals).toHaveText(expected);
  expect(reads).toEqual([get, get]);
});

test("missing histories leave totals unavailable", async ({ page, request }) => {
  const { read, result, totals } = await open(page, request, null, (route) =>
    route.fulfill({ json: { ...summary, counted: 0 } }));
  await read.click();
  await expect(result).toContainText(/\b0\b/);
  await expect(result).toContainText(/\b13\b/);
  await expect(totals).toHaveCount(0);
});

for (const [name, values, labels] of [
  ["complete empty histories", zeros, ["0", "0", "0", "0"]],
  ["partial activity", { ...counts, activityPartial: true }, ["At least 36", "At least 4", "At least 7", "1"]],
  ["partial resets", { ...counts, resetsPartial: true }, ["36", "4", "7", "At least 1"]],
  ["partial empty histories", { ...zeros, activityPartial: true, resetsPartial: true },
    ["0 recorded", "0 recorded", "0 recorded", "0 recorded"]],
]) {
  test("Overview qualifies each total for " + name, async ({ page, request }) => {
    const { read, result, totals } = await open(page, request, null, (route) =>
      route.fulfill({ json: { ...summary, counts: values } }));
    await read.click();
    await expect(totals).toHaveText(labels);
    await expect(result).toContainText(/\b11\b/);
    await expect(result).toContainText(/\b13\b/);
  });
}

test("showing identifiers still sends a bare activity GET", async ({ page, request }) => {
  const { read, totals, reads, get } = await open(page, request);
  await page.goto(studio + "settings");
  const toggle = page.locator("[data-ident-toggle]");
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await page.goto(studio);
  await expect(read).toBeVisible();
  expect(reads).toEqual([]);
  await read.click();
  await expect(totals).toHaveText(expected);
  expect(reads).toEqual([get]);
});

test("a live update keeps the requested activity, focus and scroll position", async ({ page, request }) => {
  await page.setViewportSize({ width: page.viewportSize().width, height: 410 });
  const { read, hide, totals, reads, get } = await open(page, request);
  await read.press("Enter");
  await expect(totals).toHaveText(expected);
  await expect(read).toBeFocused();
  const position = await page.evaluate(() => {
    window.scrollTo(0, document.body.scrollHeight);
    return window.scrollY;
  });
  await expect(read).not.toBeInViewport();
  await page.evaluate(() => refreshBoard());
  await expect(read).toBeFocused();
  await expect(totals).toHaveText(expected);
  expect(await page.evaluate(() => window.scrollY)).toBeCloseTo(position, 0);
  expect(reads).toEqual([get]);
  await read.press("Enter");
  await expect(totals).toHaveText(expected);
  expect(reads).toEqual([get, get]);
  await hide.press("Enter");
  await expect(read).toBeFocused();
  await expect(read).toHaveAttribute("aria-expanded", "false");
});

for (const action of ["cancel", "select a loop"]) {
  test("a delayed read cannot restore activity after " + action, async ({ page, request }) => {
    let take;
    const pending = new Promise((resolve) => { take = resolve; });
    const { read, hide, result, totals, reads, get } = await open(page, request, null, take);
    await read.press("Enter");
    const route = await pending;
    await expect(hide).toHaveText("Cancel");
    await page.evaluate(() => refreshBoard());
    await read.press("Enter");
    if (action === "cancel") {
      await hide.press("Enter");
      await expect(read).toBeFocused();
    } else {
      await page.locator('.loop-link[href="?loop=k-api"]').first().click();
      await expect(page.locator(".loop-detail")).toBeVisible();
    }
    await route.fulfill({ json: { ...summary, counts } });
    await expect(read).toHaveText("Read activity");
    await expect(hide).toBeHidden();
    await expect(result).toBeEmpty();
    await expect(totals).toHaveCount(0);
    expect(reads).toEqual([get]);
  });
}

test("refresh discards old totals after an invalid reply and allows recovery", async ({ page, request }) => {
  let reply = { ...summary, counts };
  const { read, totals, section } = await open(page, request, null, (route) => route.fulfill({ json: reply }));
  await read.click();
  await expect(totals).toHaveText(expected);
  reply = { ...summary, counted: 0, counts };
  await read.click();
  await expect(section.locator("[role=status]")).toContainText("Try again");
  await expect(totals).toHaveCount(0);
  reply = { ...summary, counted: 0, registered: 0 };
  await read.click();
  await expect(section).toContainText("No loops are registered");
  await expect(totals).toHaveCount(0);
});

for (const first of ["activity", "board"]) {
  test("a read during loop selection clears when " + first + " arrives first", async ({ page, request }) => {
    let takeBoard, takeActivity;
    const board = new Promise((resolve) => { takeBoard = resolve; });
    const report = new Promise((resolve) => { takeActivity = resolve; });
    const { read, result, hide, totals } = await open(page, request, null, takeActivity);
    await page.route(/\/board\?.*loop=k-api/, takeBoard);
    await page.locator('.loop-link[href="?loop=k-api"]').first().click();
    const navigation = await board;
    await read.press("Enter");
    const scan = await report;
    if (first === "activity") {
      await scan.fulfill({ json: { ...summary, counts } });
      await expect(totals).toHaveText(expected);
    }
    await navigation.continue();
    await expect(page.locator(".loop-detail")).toBeVisible();
    if (first === "board") await scan.fulfill({ json: { ...summary, counts } });
    await expect(read).toHaveAttribute("aria-expanded", "false");
    await expect(hide).toBeHidden();
    await expect(result).toBeEmpty();
  });
}

test("an oversized activity reply leaves no totals", async ({ page, request }) => {
  const body = JSON.stringify({ ...summary, counts }).padEnd(513);
  const { read, section, totals } = await open(page, request, null, (route) =>
    route.fulfill({ contentType: "application/json", body }));
  await read.click();
  await expect(section.locator("[role=status]")).toContainText("Try again");
  await expect(totals).toHaveCount(0);
});
