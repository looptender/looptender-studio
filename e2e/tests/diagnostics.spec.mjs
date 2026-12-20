import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const endpoint = "/s/dev/api/v2/work/k-api/diagnostics?identifiers=1";
const diagnostics = /\/work\/[^/?]+\/diagnostics(?:\?|$)/;
const usage = {
  period: "2026-05-06 – 2026-05-12 UTC",
  silent: "At least 37",
  withheld: "At least 13",
  sent: "At least 29",
  context: "48,000 of 200,000 tokens (24%), reported by BB, read 1 h ago",
  history: "Some check history is missing.",
};
const latest = {
  finishedAt: "2026-05-12T09:10:00Z",
  freshness: "fresh",
  head: "abcd1234ef56",
  checks: "Head checks · 1 observed, 1 failed, incomplete",
  reviews: "Saved decision: changes requested · Change requests in latest observed review per author: 0 · Unresolved threads: 1",
};
const json = {
  schemaVersion: 2,
  loop: "k-api",
  readAt: "2026-05-12T09:15:00Z",
  usage,
  pr: { state: "cached", repo: "example/orchard", number: "9007199254740993", latest, historical: [] },
};

async function open(page, request, path, shown = true, respond = (route) => route.fulfill({ json })) {
  await request.post("/fixture/reset");
  if (shown) {
    await page.goto(studio + "settings");
    const toggle = page.locator("[data-ident-toggle]");
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-checked", "true");
  }
  const reads = [];
  await page.route(diagnostics, (route) => {
    const req = route.request();
    const url = new URL(req.url());
    reads.push(`${req.method()} ${url.pathname}${url.search}`);
    return respond(route);
  });
  await page.goto(studio + path + "?loop=k-api");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-loop-diagnostics]")).toBeVisible();
  return reads;
}

async function expectPrivate(page) {
  const stored = await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]));
  for (const value of [usage.silent, usage.sent, json.pr.repo, latest.head, latest.checks]) {
    expect(stored).not.toContain(value);
  }
}

test("the identifier choice survives a reload but stays with its local session", async ({ page, request }) => {
  const reads = await open(page, request, "work");
  const read = page.locator("#loop-diagnostics-read");
  await page.reload();
  await expect(read).toBeVisible();
  const requests = [];
  await page.route("**/s/second/**", (route) => {
    const url = route.request().url();
    if (url.includes("identifiers=1")) requests.push(url);
    return route.continue({ url: url.replace("/s/second/", "/s/dev/") });
  });
  await page.goto("/s/second/studio/work?loop=k-api");
  await expect(page.locator("[data-loop-diagnostics]")).toBeVisible();
  await expect(read).toBeHidden();
  await page.goto("/s/second/studio/settings");
  await expect(page.locator("[data-ident-toggle]")).toHaveAttribute("aria-checked", "false");
  expect(requests).toEqual([]);
  expect(reads).toEqual([]);
  expect(await page.evaluate(() => JSON.stringify(sessionStorage))).not.toMatch(/\/s\/|dev|second/);
});

for (const [view, path] of [["Overview", ""], ["Work", "work"]]) {
  test(`${view} reads selected diagnostics only on demand and keeps them out of storage @layout`, async ({ page, request }) => {
    const reads = await open(page, request, path);
    const section = page.locator("[data-loop-diagnostics]");
    const read = section.locator("#loop-diagnostics-read");
    await expect(read).toBeEnabled();
    expect(reads).toEqual([]);
    await read.click();
    const result = section.locator("[data-diagnostic-result]");
    await expect(result).toBeVisible();
    for (const value of [usage.silent, usage.withheld, usage.sent, usage.history, usage.context, json.pr.repo, json.pr.number, latest.checks, latest.reviews]) {
      await expect(result).toContainText(value);
    }
    expect(reads).toEqual([`GET ${endpoint}`]);
    await expectPrivate(page);
    expect(await result.evaluate((box) => box.scrollWidth <= box.clientWidth + 1)).toBe(true);
    await section.locator("#loop-diagnostics-hide").click();
    await expect(result).toBeEmpty();
    await expect(read).toBeFocused();
  });

  test(`${view} keeps keyboard focus and reading position through a live update`, async ({ page, request }) => {
    await page.setViewportSize({ width: page.viewportSize().width, height: 410 });
    const historical = [latest, { ...latest, reviews: "Earlier reviews unavailable" }];
    const reads = await open(page, request, path, true, (route) => route.fulfill({
      json: { ...json, pr: { ...json.pr, state: "historical", latest: undefined, historical } },
    }));
    const read = page.locator("#loop-diagnostics-read");
    await read.press("Enter");
    const last = page.getByText("Earlier reviews unavailable");
    await expect(last).toBeVisible();
    const drawer = page.locator(".loop-detail");
    const position = await drawer.evaluate((box) => {
      box.scrollTop = box.scrollHeight;
      return box.scrollTop;
    });
    await expect(read).toBeFocused();
    await expect(read).not.toBeInViewport();
    await expect(last).toBeInViewport();
    await page.evaluate(() => refreshBoard());
    await expect(read).toBeFocused();
    expect(await drawer.evaluate((box) => box.scrollTop)).toBeCloseTo(position, 0);
    await expect(last).toBeInViewport();
    expect(reads).toEqual([`GET ${endpoint}`]);
  });

  test(`${view} points to Settings when identifiers are withheld`, async ({ page, request }) => {
    const reads = await open(page, request, path, false);
    const section = page.locator("[data-loop-diagnostics]");
    await expect(section.locator("#loop-diagnostics-read")).toBeHidden();
    await section.locator('a[href$="settings#h-identifiers"]').click();
    await expect(page).toHaveURL(/\/settings#h-identifiers$/);
    await expect(page.locator("[data-ident-toggle]")).toBeInViewport({ ratio: 1 });
    expect(reads).toEqual([]);
  });
}

test("a pending read cannot show the previous loop's diagnostics after navigation", async ({ page, request }) => {
  let capture;
  const pending = new Promise((resolve) => { capture = resolve; });
  const reads = await open(page, request, "", true, capture);
  await page.locator("#loop-diagnostics-read").click();
  const route = await pending;
  const req = route.request();
  await page.locator(".loop-detail [data-nav][data-close]").click();
  await page.locator('a.loop-link[data-nav][href="?loop=k-site"]').click();
  const site = page.locator('.loop-detail[data-key="k-site"] [data-loop-diagnostics]');
  await expect(site.locator("#loop-diagnostics-read")).toBeEnabled();
  if (!req.failure()) {
    try {
      await route.fulfill({ json });
      const response = await req.response();
      if (response) await response.finished();
    } catch (error) {
      if (!req.failure()) throw error;
    }
  }
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  await expect(site).toBeVisible();
  await expect(site).not.toContainText(usage.silent);
  await expect(site).not.toContainText(json.pr.repo);
  expect(reads).toEqual([`GET ${endpoint}`]);
  await expectPrivate(page);
});

test("only a local session can read diagnostics, including with changes off", async ({ page, request }) => {
  const reads = await open(page, request, "work");
  await request.post("/fixture/changes?value=remote");
  await page.reload();
  await expect(page.locator("body")).toHaveAttribute("data-mode", "remote");
  await expect(page.locator("[data-loop-diagnostics]")).toBeHidden();
  expect(reads).toEqual([]);
  await request.post("/fixture/changes?value=off");
  await page.reload();
  await page.locator("#loop-diagnostics-read").click();
  const result = page.locator("[data-diagnostic-result]");
  await expect(result).toContainText(json.pr.repo);
  await page.evaluate(() => refreshBoard());
  await expect(result).toContainText(json.pr.repo);
  await page.evaluate(() => setIdentifiersWanted(false));
  await expect(result).toBeEmpty();
  await expect(page.locator("#loop-diagnostics-read")).toBeHidden();
  expect(reads).toEqual([`GET ${endpoint}`]);
});

test("a mismatched response or busy reader clears the previous capture", async ({ page, request }) => {
  const replies = [
    { json: { ...json, pr: { ...json.pr, state: "historical", latest: undefined, historical: [latest] } } },
    { json: { ...json, loop: "k-site" } },
    { status: 409, body: "private-error" },
  ];
  await open(page, request, "work", true, (route) => route.fulfill(replies.shift()));
  const read = page.locator("#loop-diagnostics-read");
  const result = page.locator("[data-diagnostic-result]");
  const status = page.locator("[data-loop-diagnostics] [role=status]");
  await read.click();
  await expect(result).toContainText("Earlier capture");
  await expect(result).toContainText(latest.head);
  await read.click();
  await expect(status).toContainText("Could not read");
  await expect(result).toBeEmpty();
  await read.click();
  await expect(status).toContainText("busy");
  await expect(status).not.toContainText("private-error");
  await expect(result).toBeEmpty();
});

test("withholding identifiers invalidates even an unaborted late reply", async ({ page, request }) => {
  await open(page, request, "work");
  await page.evaluate(() => {
    const original = window.fetch;
    window.fetch = (url, options) => {
      if (!String(url).includes("/diagnostics?")) return original(url, options);
      return new Promise((resolve) => {
        window.finishDiagnostics = (doc) => resolve(new Response(JSON.stringify(doc)));
      });
    };
  });
  const read = page.locator("#loop-diagnostics-read");
  await read.click();
  await expect(read).toHaveAttribute("aria-disabled", "true");
  await page.evaluate((doc) => {
    setIdentifiersWanted(false);
    setIdentifiersWanted(true);
    window.finishDiagnostics(doc);
  }, json);
  await expect(read).toBeEnabled();
  await expect(page.locator("[data-diagnostic-result]")).toBeEmpty();
  await expectPrivate(page);
});
