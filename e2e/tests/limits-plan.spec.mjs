import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request, value = "", path = "routes") {
  await request.post("/fixture/reset");
  await request.post(`/fixture/limits-plan?value=${value}`);
  await page.goto(`/s/dev/studio/${path}`);
  return page.locator("[data-limits]");
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`), fullPage: true });
}

async function noViolations(page) {
  const { violations } = await new AxeBuilder({ page }).include("[data-limits]").withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

const row = (view, key) => view.locator(`[data-limit-loop="${key}"]`);

test("each coordinator shows what it runs, its steps in order and the one fix, gaps first", async ({ page, request }, testInfo) => {
  const view = await open(page, request);
  await expect(view.locator(".lp-head p")).toHaveText("2 need a fix · 2 ready · 1 won't move");
  const rows = view.locator(":scope > .lp-box .lp-row");
  await expect(rows.locator("h3")).toHaveText(["Example docs · Coordinator", "Example billing · Coordinator", "Example API · Coordinator", "Example mobile · Coordinator", "Example-site · Coordinator"]);
  await expect(rows.locator(".chip")).toHaveText(["Not checked", "No fallbacks", "Ready", "Ready", "On hold"]);
  await expect(row(view, "k-api").locator(".lp-steps li > span")).toHaveText(["Opus 5.6 medium", "Sonnet 5.6 medium", "Haiku 5.5", "GPT-6.3-Astra medium"]);
  await expect(row(view, "k-api").locator(".lp-now")).toContainText("Fable limit 96% used · resets");
  await expect(row(view, "k-billing").locator(".lp-steps")).toHaveText("Nothing set. It stops and waits.");
  await expect(row(view, "k-site").locator(".lp-steps")).toHaveText("Won't move until you resume it.");
  await expect(row(view, "k-site").getByRole("link", { name: "Review Example-site · Coordinator" })).toHaveAttribute("href", "work?loop=k-site");
  await expect(view.locator(".btn.primary")).toHaveCount(1);
  await noViolations(page);
  await shoot(page, testInfo, "limits-gaps");
});

test("unknown usage says so and is never 0%", async ({ page, request }) => {
  const view = await open(page, request);
  await expect(row(view, "k-mobile").locator(".lp-now small")).toHaveText("Usage unknown");
  await expect(view).not.toContainText("0% used");
});

test("a row opens by keyboard, stays open after Refresh and shows the rest", async ({ page, request }, testInfo) => {
  const view = await open(page, request);
  const api = row(view, "k-api");
  const toggle = api.getByRole("button", { name: "Details of Example API · Coordinator" });
  await toggle.focus();
  await page.keyboard.press("Enter");
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(api.locator(".lp-more dt")).toHaveText(["Runs in", "Fallbacks", "Last check", "Claude weekly", "New conversations", "Permission", "Last move"]);
  await expect(api.locator(".lp-more")).toContainText("Full on every step");
  await noViolations(page);
  await shoot(page, testInfo, "limits-open");
  await page.locator("[data-routes-refresh]").click();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
});

test("Fix opens the row at the step that fixes it", async ({ page, request }) => {
  const view = await open(page, request);
  const docs = row(view, "k-docs");
  await docs.getByRole("button", { name: "Fix Example docs · Coordinator: Not checked" }).click();
  await expect(docs.locator(".lp-more")).toContainText("A check is one small real request.");
  await expect(docs.locator("code")).toHaveText("looptender fallbacks check --loop example-docs");
  await expect(docs.getByRole("button", { name: "Copy command" })).toBeFocused();
});

test("with no gaps nothing is filled and the count says ready", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "ready");
  await expect(view.locator(".lp-head p")).toHaveText("2 ready");
  await expect(view.locator(".btn.primary")).toHaveCount(0);
  await shoot(page, testInfo, "limits-ready");
});

test("with no BB loops nothing mentions BB or the same conversation", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "headless");
  await row(view, "k-api").locator(".lp-open").click();
  await expect(row(view, "k-api").locator(".lp-more")).toContainText("Claude Code, headless");
  await expect(row(view, "k-api").locator(".lp-more")).toContainText("A fresh session starts with a brief");
  await expect(view).not.toContainText("BB");
  await expect(view).not.toContainText(/same conversation/i);
  await shoot(page, testInfo, "limits-headless");
});

test("a watched session says it cannot be moved and offers no fix button", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "watched");
  const seen = row(view, "k-watched");
  await expect(seen.locator(".lp-steps")).toHaveText("Looptender can see this session but cannot move it.");
  await expect(seen.locator(".chip")).toHaveText("Can't move");
  await expect(seen.locator(".lp-end .btn")).toHaveCount(0);
  await seen.locator(".lp-open").click();
  await expect(seen.locator(".lp-more")).toContainText("start it as a loop Looptender runs itself.");
  await shoot(page, testInfo, "limits-watched");
});

test("the core's own example renders every state it can send", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "core");
  await expect(view.locator(".lp-row")).toHaveCount(9);
  await expect(view.locator(".lp-row", { hasText: "example-ember" }).locator(".chip")).toHaveText("On hold");
  await expect(view.locator(".lp-row", { hasText: "example-fjord" }).locator(".chip")).toHaveText("Paused");
  await expect(view.locator(".lp-row", { hasText: "example-juniper" }).locator(".chip")).toHaveText("Can't move");
  await expect(view.locator(".lp-row", { hasText: "example-juniper" }).locator(".lp-now b")).toHaveText("Codex");
  await expect(view.locator(".lp-row", { hasText: "example-delta" }).locator(".lp-now small")).toContainText("limit reached · resets");
  for (const open of await view.locator(".lp-open").all()) await open.click();
  await expect(view).not.toContainText(/undefined|null|NaN|Unknown list|Default model/);
  await noViolations(page);
  await shoot(page, testInfo, "limits-core");
});

test("other loops come after, closed when there are more than five", async ({ page, request }) => {
  let view = await open(page, request);
  await expect(view.locator(".lp-others")).toHaveAttribute("open", "");
  view = await open(page, request, "many");
  await expect(view.locator(".lp-others summary")).toHaveText("Other loops (6)");
  await expect(view.locator(".lp-others")).not.toHaveAttribute("open", "");
});

test("an older core shows no section, a failed read says so, a partial one is marked", async ({ page, request }) => {
  let view = await open(page, request, "older");
  await expect(page.locator("[data-routes-mode-note]")).toBeVisible();
  await expect(view).toBeHidden();
  view = await open(page, request, "failed");
  await expect(view.getByRole("alert")).toContainText("Can't read this.");
  await request.post("/fixture/limits-plan?value=");
  await view.getByRole("link", { name: "Try again" }).click();
  await expect(row(view, "k-api")).toBeVisible();
  await expect(view.getByRole("alert")).toHaveCount(0);
  view = await open(page, request, "partial");
  await expect(view).toContainText("Reading stopped before every coordinator was read.");
});

test("a loop's detail on Work gives the same sentence and links to the view", async ({ page, request }) => {
  await open(page, request, "", "work?loop=k-api");
  const line = page.locator('[data-limit-summary="k-api"]');
  await expect(line).toContainText("Opus 5.6 medium takes over in the same conversation.");
  await line.getByRole("link", { name: "When a limit hits" }).click();
  await expect(page).toHaveURL(/routes#when-a-limit-hits$/);
});

test("columns line up in every row at every width, with long names @layout", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "long");
  await expect(row(view, "k-long")).toBeVisible();
  for (const width of [320, 390, 768, 1024, 1440]) {
    for (const colorScheme of ["light", "dark"]) {
      await page.emulateMedia({ colorScheme });
      await page.setViewportSize({ width, height: 900 });
      const found = await view.evaluate((root) => {
        const lefts = (q) => new Set([...root.querySelectorAll(q)].filter((n) => n.getClientRects().length).map((n) => Math.round(n.getBoundingClientRect().left))).size;
        const wide = [...root.querySelectorAll("*")].filter((n) => n.getClientRects().length && !n.matches(".visually-hidden") && (n.getBoundingClientRect().right > innerWidth + 1 || n.getBoundingClientRect().left < 0));
        return { columns: [".lp-steps .icon", ".lp-steps small", ".lp-end .chip", ".lp-now", ".lp-open"].map(lefts), wide: wide.length };
      });
      expect(found, `${width} ${colorScheme}`).toEqual({ columns: [1, 1, 1, 1, 1], wide: 0 });
      await shoot(page, testInfo, `limits-long-${width}-${colorScheme}`);
    }
  }
});
