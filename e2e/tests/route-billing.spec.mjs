import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const loop = "/s/dev/studio/?loop=k-api";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request, value) {
  expect((await request.post("/fixture/reset?at=2030-01-04T09:00:00Z")).ok()).toBe(true);
  expect((await request.post(`/fixture/route-billing?value=${value}`)).ok()).toBe(true);
  await page.goto(loop);
  await expect(page.locator(".loop-detail")).toBeVisible();
}

async function save(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.locator(".loop-detail h3", { hasText: /^Route$/ }).evaluate((h) => h.scrollIntoView({ block: "start" }));
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-billing-${name}.png`) });
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

test("each route's billing and spend fit the loop view and pass axe", { tag: "@layout" }, async ({ page, request }, testInfo) => {
  for (const value of ["metered", "at-least", "at-limit", "unreadable", "local", "older"]) {
    await open(page, request, value);
    await expect(page.getByRole("heading", { name: "Billing", exact: true })).toBeVisible();
    const fits = await page.locator(".loop-detail").evaluate((d) => d.scrollWidth <= d.clientWidth && document.documentElement.scrollWidth <= innerWidth);
    expect(fits, value).toBe(true);
    const results = await new AxeBuilder({ page }).include(".loop-detail").withTags(wcag).analyze();
    expect(results.violations.map((v) => v.id), value).toEqual([]);
    await save(page, testInfo, value);
  }
});

test("a loop with subscription routes only shows no billing", async ({ page, request }, testInfo) => {
  await open(page, request, "");
  await expect(page.getByRole("heading", { name: "Billing", exact: true })).toHaveCount(0);
  await save(page, testInfo, "subscription");
});

test("billing reads as a named list and its note opens by keyboard", async ({ page, request }) => {
  await open(page, request, "at-limit");
  const rows = page.getByRole("list", { name: "Billing" }).getByRole("listitem");
  await expect(rows).toHaveCount(4);
  await expect(rows.nth(0)).toHaveText("First route Subscription");
  await expect(rows.nth(1)).toContainText("Held Daily limit reached");
  const about = page.getByRole("button", { name: "About spend for example-gateway" });
  await about.focus();
  await page.keyboard.press("Enter");
  await expect(rows.nth(1).locator(".note-pop")).toBeVisible();
  await expect(rows.nth(1).locator(".note-pop")).toContainText("No turn starts: metered route example-gateway has spent an estimated $5.00 of its $5.00 daily ceiling");
  await page.keyboard.press("Escape");
  await expect(rows.nth(1).locator(".note-pop")).toBeHidden();
  await expect(page.locator(".loop-detail")).toBeVisible();
});

test("a limit reached while the loop view is open shows without a reload", async ({ page, request }) => {
  await open(page, request, "metered");
  const row = page.locator("[data-loop-billing] li").nth(1);
  await expect(row).toContainText("an estimated $3.20 of $5.00");
  await expect(row).not.toContainText("Held");
  expect((await request.post("/fixture/route-billing?value=at-limit")).ok()).toBe(true);
  await expect(row).toContainText("Held Daily limit reached");
});
