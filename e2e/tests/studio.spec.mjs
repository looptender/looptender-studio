import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request) {
  await request.post("/fixture/reset");
  await page.goto(studio);
  await expect(page.locator("#live")).toHaveText("live");
}

async function noViolations(page) {
  const results = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(
    results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`),
  ).toEqual([]);
}

async function shoot(page, testInfo, name) {
  const file = `${testInfo.project.name}-${name}.png`;
  await page.screenshot({ path: testInfo.outputPath(file), fullPage: true });
  if (process.env.SCREENSHOT_DIR) {
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({
      path: join(process.env.SCREENSHOT_DIR, file),
      fullPage: true,
    });
  }
}

function tile(page, label) {
  return page.locator(".tile").filter({ hasText: label }).locator("dd");
}

function accountCell(page, account, index) {
  return page.locator(`tr[data-account="${account}"] td`).nth(index);
}

test("overview shows counts, usage and burn as numbers", async ({ page, request }) => {
  await open(page, request);
  await expect(tile(page, "needs you")).toHaveText("2");
  await expect(tile(page, "working")).toHaveText("2");
  await expect(tile(page, "top burn")).toHaveText("9%/h");
  await expect(page.locator(".tile-sub")).toHaveText("claude-a");
  await expect(page.locator(".tile-sub")).toHaveCSS("white-space", "nowrap");
  await expect(page.locator('tr.loop[data-key="k-docs"] td[data-label="Route"] .nowrap')).toHaveText([
    "claude-code", "claude-sonnet-5-5",
  ]);
  await expect(accountCell(page, "claude-a", 0)).toHaveText("64%");
  await expect(accountCell(page, "claude-a", 3)).toContainText("9%/h");
  await expect(accountCell(page, "claude-a", 4)).toContainText("2d · week");
  await expect(accountCell(page, "grok-a", 6)).toContainText("no reading");
  await expect(page.locator("table.loops").first().locator("thead th")).toHaveText([
    "Account", "Route", "Loop", "State", "Burn", "Lanes", "Checked", "Sends",
  ]);
  await expect(page.locator("tr.loop", { hasText: "example-api" }).locator("td").nth(3)).toContainText("9%/h");
});

test("a note opens with its caveat", async ({ page, request }) => {
  await open(page, request);
  const note = page.locator('tr[data-account="grok-a"] .note');
  await note.click();
  await expect(page.locator(".note-pop:popover-open")).toHaveText(
    "No usage reader for this provider yet.",
  );
});

for (const scheme of ["light", "dark"]) {
  test(`no accessibility violations in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request);
    await noViolations(page);
    await shoot(page, testInfo, scheme);
    await page.locator('li.need[data-key="k-site"] button[data-action="resume"]').click();
    await expect(page.locator("#review-confirm")).toBeEnabled();
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-review`);
  });
}

test("resume goes through review and confirm, and the page updates live", async ({ page, request }) => {
  await open(page, request);
  await page.evaluate(() => {
    window.sameDocument = true;
  });
  await page.locator('li.need[data-key="k-site"] button[data-action="resume"]').click();
  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-title")).toHaveText("Resume example-site");
  await expect(page.locator("#review-lines")).toContainText("Clears: Its own thread asked for a person.");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toHaveText("Resumed example-site.");
  await expect(page.locator('li.need[data-key="k-site"]')).toHaveCount(0);
  await expect(tile(page, "needs you")).toHaveText("1");
  expect(await page.evaluate(() => window.sameDocument)).toBe(true);
});

test("a refusal from the core is shown and nothing changes", async ({ page, request }) => {
  await open(page, request);
  await request.post("/fixture/person?value=false");
  await page.locator('li.need[data-key="k-held"] button[data-action="resume"]').click();
  await expect(page.locator("#review-result")).toHaveText(
    "Resume needs a person's session on a panel a person started.",
  );
  await expect(page.locator("#review-confirm")).toBeHidden();
  await page.locator("#review-cancel").click();
  await expect(page.locator('li.need[data-key="k-held"]')).toHaveCount(1);
  await expect(tile(page, "needs you")).toHaveText("2");
});

test("a loop that changed after review asks for a fresh review", async ({ page, request }) => {
  await open(page, request);
  await page.locator('li.need[data-key="k-site"] button[data-action="resume"]').click();
  await expect(page.locator("#review-confirm")).toHaveText("Resume");
  await request.post("/fixture/touch?key=k-site");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review-result")).toHaveText("The loop changed since this review.");
  await expect(page.locator("#review-confirm")).toHaveText("Review again");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review-confirm")).toHaveText("Resume");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toHaveText("Resumed example-site.");
});

test("usage changes arrive over the live stream", async ({ page, request }) => {
  await open(page, request);
  await expect(accountCell(page, "claude-a", 0)).toHaveText("64%");
  await request.post("/fixture/advance");
  await expect(accountCell(page, "claude-a", 0)).toHaveText("69%");
});

test("primary actions are brand blue in both schemes", async ({ page, request }) => {
  const resume = page.locator('li.need[data-key="k-site"] button[data-action="resume"]');
  await page.emulateMedia({ colorScheme: "light" });
  await open(page, request);
  await expect(resume).toHaveCSS("background-color", "rgb(11, 101, 140)");
  await expect(resume).toHaveCSS("color", "rgb(255, 255, 255)");
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(resume).toHaveCSS("background-color", "rgb(86, 194, 240)");
});

test("skip link moves focus to the content", async ({ page, request }) => {
  await open(page, request);
  await page.keyboard.press("Tab");
  const skip = page.locator("a.skip");
  await expect(skip).toBeFocused();
  await expect(skip).toBeInViewport();
  await page.keyboard.press("Enter");
  await expect(page.locator("#board")).toBeFocused();
});

test("theme toggle cycles system, light and dark", async ({ page, request }) => {
  await open(page, request);
  const toggle = page.locator("#theme");
  await expect(toggle).toHaveText("System");
  await toggle.click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  await toggle.click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await expect(page.locator("body")).toHaveCSS("background-color", "rgb(18, 23, 29)");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
});
