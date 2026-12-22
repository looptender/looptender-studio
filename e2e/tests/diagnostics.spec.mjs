import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { useFont } from "./fonts.mjs";

test.beforeEach(async ({ page }, testInfo) => {
  if (testInfo.project.use.wideFont) await useFont(page, "wide");
});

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
const breakdown = {
  withheld: [
    { kind: "idle_unchanged", count: "7" },
    { kind: "child_busy", count: "5" },
    { kind: "other", count: "1" },
  ],
  sent: [{ kind: "wake", count: "27" }, { kind: "turn_retry", count: "2" }],
};
const days = [
  { day: "Wed 6 May", lowest: "0", highest: "153,729", last: "12,345", window: "100,000", estimated: true },
  { day: "Tue 12 May", lowest: "24,000", highest: "56,000", last: "48,000", window: "200,000" },
];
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
  usage: { ...usage, days },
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
  for (const value of [
    usage.silent, usage.sent, days[0].day, days[0].highest, json.pr.repo, latest.head, latest.checks,
    "idle_unchanged", "turn_retry", "Idle and unchanged", "At least 5", "At least 27",
  ]) {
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
    const result = section.locator("[data-diagnostic-result]");
    const table = result.locator("table");
    await expect(read).toBeEnabled();
    await expect(table).toHaveCount(0);
    expect(reads).toEqual([]);
    await read.click();
    await expect(result).toBeVisible();
    for (const value of [usage.silent, usage.withheld, usage.sent, usage.history, usage.context, json.pr.repo, json.pr.number, latest.checks, latest.reviews]) {
      await expect(result).toContainText(value);
    }
    expect(reads).toEqual([`GET ${endpoint}`]);
    await expect(result.locator("details")).toHaveCount(0);
    await expect(table).toBeVisible();
    await expect(table.locator("caption")).toBeVisible();
    await expect(table.locator("caption")).toHaveText(/\S/);
    await expect(table.locator('th[scope="col"]')).toContainText([/Day/i, /Low/i, /High/i, /Last/i, /Window/i]);
    const rows = table.locator('tr:has(th[scope="row"])');
    await expect(rows).toHaveCount(days.length);
    for (const [index, day] of days.entries()) {
      const row = rows.nth(index);
      await expect(row.locator('th[scope="row"]')).toContainText(day.day);
      await expect(row.locator("td")).toHaveText([day.lowest, day.highest, day.last, day.window]);
      if (day.estimated) await expect(row.getByText(/\bEstimated\b/)).toBeVisible();
      else await expect(row).not.toContainText(/estimated/i);
    }
    await expectPrivate(page);
    expect(await result.evaluate((box) => box.scrollWidth <= box.clientWidth + 1)).toBe(true);
    await section.locator("#loop-diagnostics-hide").click();
    await expect(result).toBeEmpty();
    await expect(read).toBeFocused();
    expect(reads).toEqual([`GET ${endpoint}`]);
  });

  test(`${view} expands activity from the same read and clears it on hide or failed refresh @layout`, async ({ page, request }) => {
    const report = { ...json, usage: { ...json.usage, breakdown } };
    const replies = [report, report, { ...report, usage: { ...report.usage, sent: "At least 30" } }];
    const reads = await open(page, request, path, true, (route) => route.fulfill({ json: replies.shift() }));
    const section = page.locator("[data-loop-diagnostics]");
    const read = section.locator("#loop-diagnostics-read");
    const result = section.locator("[data-diagnostic-result]");
    const details = result.locator("details.diagnostic-breakdown");
    const summary = details.locator("summary");
    const lists = details.locator("dl");
    await read.press("Enter");
    await expect(summary).toHaveText("Activity breakdown");
    await expect(details).toHaveJSProperty("open", false);
    await summary.press("Enter");
    await expect(details.getByRole("heading", { name: "Why wakes were withheld", exact: true })).toBeVisible();
    await expect(details.getByRole("heading", { name: "Messages by type", exact: true })).toBeVisible();
    await expect(lists).toHaveCount(2);
    await expect(lists.first().locator("dt")).toHaveText(["Idle and unchanged", "Lanes working", "Other reasons"]);
    await expect(lists.first().locator("dd")).toHaveText(["At least 7", "At least 5", "At least 1"]);
    await expect(lists.last().locator("dt")).toHaveText(["Wakes", "Retries"]);
    await expect(lists.last().locator("dd")).toHaveText(["At least 27", "At least 2"]);
    await expect(details).toContainText("These wakes already count toward checks that sent nothing.");
    await expect(details).toContainText("Retries include queued re-prompts.");
    await page.evaluate(() => refreshBoard());
    await expect(summary).toBeFocused();
    await expect(details).toHaveJSProperty("open", true);
    await expect(summary).toHaveCSS("outline-style", "solid");
    expect(await summary.evaluate((node) => {
      const style = getComputedStyle(node);
      const edge = node.getBoundingClientRect().bottom + parseFloat(style.outlineOffset) + parseFloat(style.outlineWidth);
      return node.nextElementSibling.getBoundingClientRect().top - edge;
    })).toBeGreaterThan(0);
    await expect(lists.first()).toBeVisible();
    await expect(lists.last()).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
    expect(await details.evaluate((box) => [box, ...box.querySelectorAll("summary, dt, dd")].every(
      (node) => node.scrollWidth <= node.clientWidth + 1
    ))).toBe(true);
    await expectPrivate(page);
    const audit = await new AxeBuilder({ page }).include("[data-loop-diagnostics]").analyze();
    expect(audit.violations).toEqual([]);
    await summary.press("Space");
    await expect(details).toHaveJSProperty("open", false);
    await section.locator("#loop-diagnostics-hide").click();
    await expect(result).toBeEmpty();
    expect(reads).toEqual([`GET ${endpoint}`]);
    await read.click();
    await expect(summary).toBeVisible();
    await read.click();
    await expect(section.locator("[role=status]")).toContainText("Could not read");
    await expect(result).toBeEmpty();
    expect(reads).toEqual(Array(3).fill(`GET ${endpoint}`));
    await expectPrivate(page);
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
      await route.fulfill({ json: { ...json, usage: { ...json.usage, breakdown } } });
      const response = await req.response();
      if (response) await response.finished();
    } catch (error) {
      if (!req.failure()) throw error;
    }
  }
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  await expect(site).toBeVisible();
  await expect(site.locator(".diagnostic-breakdown")).toHaveCount(0);
  await expect(site).not.toContainText(usage.silent);
  await expect(site).not.toContainText(json.pr.repo);
  await expect(site).not.toContainText(days[0].highest);
  await expect(site.locator("[data-diagnostic-result] table")).toHaveCount(0);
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

async function expectCompleteDays(region) {
  await expect.poll(() => region.evaluate((box) => {
    const bounds = box.getBoundingClientRect();
    return box.scrollWidth <= box.clientWidth && [...box.querySelectorAll("caption, tbody th, td")].every((cell) => {
      const rect = cell.getBoundingClientRect();
      return cell.scrollWidth <= cell.clientWidth && rect.left >= bounds.left - 1 && rect.right <= bounds.right + 1;
    });
  })).toBe(true);
  await expect(region.getByRole("table")).toHaveCount(1);
  await expect(region.getByRole("columnheader")).toHaveCount(5);
  await expect(region.getByRole("rowheader")).toHaveCount(2);
  await expect(region.getByRole("cell")).toHaveCount(8);
}

test("a narrow drawer labels each value and returns to columns when it fits @layout", async ({ page, request }, info) => {
  if (!info.project.use.wideFont) await useFont(page, "wide");
  await page.setViewportSize({ width: 320, height: 720 });
  const reads = await open(page, request, "work");
  await page.locator("#loop-diagnostics-read").press("Enter");
  const region = page.getByRole("region", { name: "Daily context readings" });
  await expect(region).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
  expect(await page.evaluate(() => [...document.fonts].some((font) => font.family.includes("Manrope") && font.status === "loaded"))).toBe(true);
  await expectCompleteDays(region);
  const low = region.locator("tbody tr").last().locator("td").first();
  await expect(low).toHaveText(days[1].lowest);
  const labels = ["Low", "High", "Last", "Window"];
  await expect.poll(() => region.locator("tbody td").evaluateAll((cells) =>
    cells.map((cell) => getComputedStyle(cell, "::before").content.split('"')[1])
  )).toEqual([...labels, ...labels]);
  await page.setViewportSize({ width: 620, height: 720 });
  await expect.poll(() => low.evaluate((cell) => getComputedStyle(cell, "::before").content)).toBe("none");
  await expectCompleteDays(region);
  expect(reads).toEqual([`GET ${endpoint}`]);
});

test("a narrow activity breakdown keeps the full count and its coverage @layout", async ({ page, request }) => {
  await page.setViewportSize({ width: 320, height: 720 });
  const max = "9,223,372,036,854,775,807";
  const withheld = [{ kind: "limit_no_fallback", count: max }];
  const sent = [{ kind: "handoff", count: "3" }];
  const exact = { ...usage, silent: max, withheld: max, sent: "3", breakdown: { withheld, sent } };
  const partial = { ...exact, silent: "At least " + max, withheld: "At least " + max, sent: "At least 3", history: "" };
  const reason = "Limit reached with no confirmed fallback";
  const cases = [
    [{ ...exact, sent: "0", breakdown: { withheld, sent: [] } }, [reason], [max]],
    [partial, [reason, "Handoffs"], [partial.withheld, partial.sent]],
    [exact, [reason, "Handoffs"], [max, "3"]],
    [{ ...partial, silent: "At least 0", withheld: "At least 0", sent: "At least " + max,
      breakdown: { withheld: [], sent: [{ kind: "handoff", count: max }] } }, ["Handoffs"], ["At least " + max]],
  ];
  const reports = cases.map(([report]) => report);
  const reads = await open(page, request, "work", true, (route) =>
    route.fulfill({ json: { ...json, usage: reports.shift() } }));
  const section = page.locator("[data-loop-diagnostics]");
  const result = section.locator("[data-diagnostic-result]");
  const details = result.locator(".diagnostic-breakdown");
  const history = result.getByText(usage.history, { exact: true });
  for (const [report, labels, values] of cases) {
    await section.locator("#loop-diagnostics-read").click();
    await expect(result.locator(":scope > dl dd")).toHaveText([report.silent, report.withheld, report.sent]);
    if (report.history) await expect(history).toBeVisible();
    else await expect(history).toHaveCount(0);
    await details.locator("summary").press("Enter");
    await expect(details.locator("dt")).toHaveText(labels);
    await expect(details.locator("dd")).toHaveText(values);
    for (const row of await result.locator("dt, dd").all()) await expect(row).toBeVisible();
    await expect(details).not.toContainText("Retries include queued re-prompts.");
    await page.evaluate(() => document.fonts.ready);
    expect(await section.evaluate((box) => [box, ...box.querySelectorAll("dt, dd")].every((node) =>
      node.scrollWidth <= node.clientWidth + 1 && node.scrollHeight <= node.clientHeight + 1))).toBe(true);
  }
  expect(reads).toEqual(Array(cases.length).fill(`GET ${endpoint}`));
});

test("wide daily readings show complete values and keep focus through a live update @layout", async ({ page, request }) => {
  const max = "9,223,372,036,854,775,807";
  const daily = { ...days[0], lowest: max, highest: max, last: max, window: max };
  const readings = { ...usage, days: [daily, days[1]] };
  const reads = await open(page, request, "work", true, (route) => route.fulfill({ json: { ...json, usage: readings } }));
  await page.locator("#loop-diagnostics-read").press("Enter");
  const region = page.getByRole("region", { name: "Daily context readings" });
  await expect(region).toBeVisible();
  await expect(region.locator("tbody tr").first().locator("td")).toHaveText([max, max, max, max]);
  await expectCompleteDays(region);
  await region.focus();
  await page.evaluate(() => refreshBoard());
  await expect(region).toBeFocused();
  await expect(region).toHaveCSS("outline-width", "2px");
  await expectCompleteDays(region);
  expect(await page.locator(".loop-detail").evaluate((box) => box.scrollWidth <= box.clientWidth + 1)).toBe(true);
  const audit = await new AxeBuilder({ page }).include("[data-loop-diagnostics]").analyze();
  expect(audit.violations).toEqual([]);
  expect(reads).toEqual([`GET ${endpoint}`]);
});

for (const [form, report] of [["omitted", usage], ["empty", { ...usage, days: [] }]]) {
  test(`${form} daily readings still show the latest context and PR without a table`, async ({ page, request }) => {
    const reads = await open(page, request, "work", true, (route) => route.fulfill({ json: { ...json, usage: report } }));
    await page.locator("#loop-diagnostics-read").click();
    const result = page.locator("[data-diagnostic-result]");
    await expect(result).toContainText(usage.context);
    await expect(result).toContainText(latest.head);
    await expect(result.locator("table")).toHaveCount(0);
    expect(reads).toEqual([`GET ${endpoint}`]);
  });
}

test("diagnostics accept 16 KiB of UTF-8 and clear the report one byte over", async ({ page, request }) => {
  const raw = JSON.stringify(json);
  const full = raw + " ".repeat(16384 - Buffer.byteLength(raw));
  const replies = [full, full + " "];
  const reads = await open(page, request, "work", true, (route) => route.fulfill({ contentType: "application/json", body: replies.shift() }));
  const read = page.locator("#loop-diagnostics-read");
  const result = page.locator("[data-diagnostic-result]");
  await read.click();
  await expect(result.locator("table")).toContainText(days[0].highest);
  await read.click();
  await expect(page.locator("[data-loop-diagnostics] [role=status]")).toContainText("Could not read");
  await expect(result).toBeEmpty();
  expect(reads).toEqual([`GET ${endpoint}`, `GET ${endpoint}`]);
});

test("a malformed daily reading clears the previous diagnostics on refresh", async ({ page, request }) => {
  const malformed = { ...usage, days: [days[0], { ...days[1], window: "0" }] };
  const replies = [json, { ...json, usage: malformed }];
  const reads = await open(page, request, "work", true, (route) => route.fulfill({ json: replies.shift() }));
  const read = page.locator("#loop-diagnostics-read");
  const result = page.locator("[data-diagnostic-result]");
  await read.click();
  await expect(result.locator("table")).toContainText(days[0].highest);
  await read.click();
  await expect(page.locator("[data-loop-diagnostics] [role=status]")).toContainText("Could not read");
  await expect(result).toBeEmpty();
  expect(reads).toEqual([`GET ${endpoint}`, `GET ${endpoint}`]);
  await expectPrivate(page);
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
  await expect(page.locator("[data-loop-diagnostics]")).not.toContainText(days[0].highest);
  await expectPrivate(page);
});
