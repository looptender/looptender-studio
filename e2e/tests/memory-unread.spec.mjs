import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const leftOut = "Records in example-project are not shown: they could not all be read.";

async function open(page, request, value, path = "memory") {
  await request.post("/fixture/reset");
  expect((await request.post(`/fixture/memory-unread?value=${value}`)).ok()).toBe(true);
  await page.goto(`/s/dev/studio/${path}`);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

async function noViolations(page) {
  const { violations } = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

async function fits(page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const scheme of ["light", "dark"]) {
  test(`memory says once that records could not be read, with the reason in Details, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "record", "memory?q=zebra");
    await shoot(page, testInfo, `${scheme}-memory-unread`);
    const notice = page.locator("[data-memory-unread]");
    await expect(notice).toHaveCount(1);
    await expect(notice.locator("p").first()).toHaveText(leftOut);
    const reason = notice.locator("details p");
    await expect(reason).toBeHidden();
    await expect(page.locator(".page-sub")).toContainText("notes · records not shown");
    await expect(page.locator(".mem-l")).toContainText("Nothing found in notes; records were not searched.");
    await expect(page.locator(".mem-l")).toContainText("Decisions are not shown; see above.");
    await expect(page.locator(".mem-l")).toContainText("Can't read due items. See above.");
    await expect(page.locator(".mem-l")).not.toContainText("No decisions recorded");
    await fits(page);
    await noViolations(page);

    await notice.locator("summary").focus();
    await page.keyboard.press("Enter");
    await expect(reason).toBeVisible();
    await expect(reason).toContainText('"later.md" (unsupported_schema:');
    await fits(page);
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-memory-unread-details`);
  });
}

test("memory: See above goes to the notice and keeps the search", async ({ page, request }) => {
  await open(page, request, "record", "memory?q=zebra");
  await page.locator(".mem-decisions a", { hasText: "see above" }).click();
  await expect(page).toHaveURL(/memory\?q=zebra#memory-unread$/);
  await expect(page.locator("[data-memory-unread]")).toBeInViewport({ ratio: 1 });
  await expect(page.locator("#memory-q")).toHaveValue("zebra");
});

test("memory: files past the search limit are named above and under the results, and records stay", async ({ page, request }, testInfo) => {
  await open(page, request, "large", "memory?q=zebra");
  await expect(page.locator("#memory-unread")).toContainText("not counted or listed");
  await expect(page.locator("[data-search-unread]")).toContainText("not searched");
  await expect(page.locator(".mem-l")).toContainText("Nothing found in the files that were searched.");
  await expect(page.locator(".decision-item")).toHaveCount(4);
  await expect(page.locator(".page-sub")).toContainText("records");
  await fits(page);
  await noViolations(page);
  await shoot(page, testInfo, "memory-unread-large");
});

test("memory: a core without the field shows no notice", async ({ page, request }) => {
  await open(page, request, "", "memory?q=zebra");
  await expect(page.locator("[data-memory-unread]")).toHaveCount(0);
  await expect(page.locator(".mem-l")).toContainText("Nothing found.");
});
