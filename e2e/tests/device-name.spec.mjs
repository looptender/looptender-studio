import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const device = "example-laptop";
const pages = ["", "work", "accounts", "routes", "memory", "skills", "schedules", "settings"];
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function setup(request, ...steps) {
  for (const step of ["reset", ...steps]) {
    expect((await request.post(`/fixture/${step}`)).ok()).toBe(true);
  }
}

async function visit(page, path) {
  const info = page.waitForResponse((response) => response.url().endsWith("/s/dev/api/v2/"));
  await page.goto(studio + path);
  await info;
}

function nameRead(page) {
  return page.waitForResponse((response) => response.url().endsWith("snapshot?identifiers=1"));
}

async function setIdentifiers(page, on) {
  await visit(page, "settings");
  const toggle = page.getByRole("switch", { name: "Show identifiers in this tab" });
  const read = on ? nameRead(page) : null;
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", String(on));
  if (read) await (await read).finished();
}

async function save(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-device-${name}.png`) });
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

test("the device name stays out of every page, its data and its title with identifiers off", async ({ page, request }) => {
  await setup(request, `device?value=${device}`, "away?state=back");
  const bodies = [];
  page.on("response", (response) => {
    if (response.url().includes("/events")) return;
    bodies.push(response.text().then((text) => ({ url: response.url(), text }), () => null));
  });
  for (const path of pages) {
    await visit(page, path);
    await page.waitForLoadState("load");
    await expect(page.locator("[data-device-name]")).toHaveCount(0);
    expect(await page.content()).not.toContain(device);
    expect(await page.title()).not.toContain(device);
  }
  const read = (await Promise.all(bodies)).filter(Boolean);
  expect(read.length).toBeGreaterThan(pages.length);
  expect(read.filter(({ text }) => text.includes(device)).map(({ url }) => url)).toEqual([]);
  expect(read.filter(({ url }) => url.includes("snapshot?identifiers=1"))).toEqual([]);
});

test("the device name shows once beside the title with identifiers on and leaves with them", async ({ page, request }, testInfo) => {
  await setup(request, `device?value=${device}`);
  await setIdentifiers(page, true);
  const name = page.locator("[data-device-name]");
  await expect(name).toHaveText(`Device: ${device}`);
  for (const path of pages) {
    await visit(page, path);
    await expect(name).toHaveCount(1);
    await expect(name.locator("bdi")).toHaveText(device);
    expect((await page.content()).split(device).length - 1).toBe(1);
    expect(await page.title()).not.toContain(device);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    if (path === "") {
      const results = await new AxeBuilder({ page }).include(".page-head").withTags(wcag).analyze();
      expect(results.violations.map((v) => v.id)).toEqual([]);
      await save(page, testInfo, "overview");
    }
  }
  await visit(page, "");
  await expect(name).toHaveCount(1);
  await page.locator("#board a[data-nav]").first().click();
  await expect(name).toHaveCount(1);
  await page.locator("#board .page-head h1").evaluate((title) => { title.dataset.stale = ""; });
  await request.post("/fixture/advance");
  await expect(page.locator("#board .page-head h1[data-stale]")).toHaveCount(0);
  await expect(name).toHaveCount(1);
  await setIdentifiers(page, false);
  await expect(name).toHaveCount(0);
  expect(await page.content()).not.toContain(device);
});

test("a long device name wraps inside the page", { tag: "@layout" }, async ({ page, request }) => {
  const long = "example-".repeat(15);
  await setup(request, `device?value=${long}`);
  await setIdentifiers(page, true);
  await visit(page, "");
  await expect(page.locator("[data-device-name] bdi")).toHaveText(long);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
});

test("an older core that omits the name shows none", async ({ page, request }) => {
  await setup(request);
  await setIdentifiers(page, true);
  const read = nameRead(page);
  await visit(page, "");
  expect(await (await read).json()).not.toHaveProperty("device");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-device-name]")).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("the away summary names the device only with identifiers on and leaves it out of the copied text", async ({ page, request, context }, testInfo) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await setup(request, `device?value=${device}`, "away?state=away");
  const summary = page.locator("#away-summary");
  const open = async () => {
    await visit(page, "");
    await page.locator('[data-away-line] [data-away-open="summary"]').click();
    await expect(summary.locator(".away-counts")).toBeVisible();
  };
  await open();
  await expect(summary).not.toContainText(device);
  await setIdentifiers(page, true);
  await open();
  await expect(summary.locator(".away-device bdi")).toHaveText(device);
  expect((await summary.textContent()).split(device).length - 1).toBe(1);
  await save(page, testInfo, "away");
  await summary.locator("#away-copy").click();
  await expect(summary.locator("#away-copy")).toHaveText("Copied");
  const copied = await page.evaluate(() => navigator.clipboard.readText());
  expect(copied).toContain("So far");
  expect(copied).not.toContain(device);
});

test("no remote page says this device or this computer", async ({ page, request }) => {
  await setup(request, `device?value=${device}`, "changes?value=remote", "host?level=warning", "schedules-empty");
  for (const path of [...pages, "?loop=k-api", "work?loop=k-api"]) {
    await visit(page, path);
    await expect(page.locator("body")).toHaveAttribute("data-mode", "remote");
    await expect(page.locator("[data-live-state]").first()).not.toHaveAttribute("data-state", "connecting");
    await page.waitForLoadState("networkidle", { timeout: 1500 }).catch(() => {});
    const said = await page.evaluate(() => {
      const visible = [document.body.innerText];
      for (const node of document.querySelectorAll("#board [title], #board [aria-label], #board [popover]")) {
        visible.push(node.title, node.getAttribute("aria-label") || "", node.textContent);
      }
      return visible.join("\n").match(/.*\bthis (?:device|computer|machine)\b.*/gi) || [];
    });
    expect(said, path || "overview").toEqual([]);
    expect(await page.content()).not.toContain(device);
  }
});
