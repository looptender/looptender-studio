import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const refusal =
  "Nothing was changed: some project memory could not be read, so what you accept cannot be checked against it; make every file and folder in project memory readable, then review again.";

async function set(request, name, value) {
  expect((await request.post(`/fixture/${name}?value=${value}`)).ok()).toBe(true);
}

async function open(page, project = "") {
  await page.goto(`/s/dev/studio/memory${project ? `?project=${project}` : ""}`);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-imports-root] .import-refusal")).toHaveCount(1);
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.locator("[data-imports-root]").evaluate((node) => node.scrollIntoView({ block: "start" }));
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

async function readable(page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  const { violations } = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

function parts(page) {
  const section = page.locator("[data-imports-root]");
  return {
    section,
    notice: section.locator("[data-import-unread]"),
    accept: section.getByRole("button", { name: "Accept…", exact: true }),
    acceptAll: section.getByRole("button", { name: "Accept all remaining…" }),
    reject: section.getByRole("button", { name: "Reject…" }),
  };
}

async function rejectOne(page, name) {
  await page.locator(`[data-import-name="${name}"]`).getByRole("button", { name: "Reject…" }).click();
  await expect(page.locator("#review-confirm")).toHaveText("Reject");
  await page.locator("#review-confirm").click();
  await expect(page.locator(`[data-import-name="${name}"]`)).toHaveCount(0);
}

test.beforeEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const scheme of ["light", "dark"]) {
  test(`imports: memory that could not be read leaves only Reject, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await set(request, "memory-imports-unread", "memory_scan_incomplete");
    await open(page);
    const { section, notice, accept, acceptAll, reject } = parts(page);
    await expect(reject).toHaveCount(4);
    await shoot(page, testInfo, `${scheme}-imports-unread`);
    await expect(notice.locator("p").first()).toHaveText("Some memory in example-project could not be read, so nothing can be accepted until it can.");
    await expect(accept).toHaveCount(0);
    await expect(section.locator(".section-head")).toContainText("reject asks you to confirm");
    await readable(page);

    await notice.locator("summary").focus();
    await page.keyboard.press("Enter");
    await expect(notice.locator("details p")).toContainText("Comparison incomplete (memory_scan_incomplete): 1 memory file or folder could not be read.");
    await readable(page);
    await shoot(page, testInfo, `${scheme}-imports-unread-details`);

    await rejectOne(page, "rule-changelog.md");
    await expect(reject).toHaveCount(3);
    await expect(accept).toHaveCount(0);
    await expect(acceptAll).toHaveCount(0);
  });
}

for (const [code, line] of [
  ["byte_limit", "2 memory files in example-project are past the search size limit and are not searched for overlaps."],
  ["file_limit", "3 memory files in example-project are past the search file limit and are not searched for overlaps."],
]) {
  test(`imports: ${code} is named and accepting still works`, async ({ page, request }, testInfo) => {
    await set(request, "memory-imports-unread", code);
    await open(page);
    const { notice, accept, acceptAll } = parts(page);
    await expect(accept).toHaveCount(3);
    await expect(notice.locator("p").first()).toHaveText(line);
    await readable(page);
    await shoot(page, testInfo, `imports-${code}`);
    await accept.first().click();
    await expect(page.locator("#review-lines")).toContainText(`Comparison incomplete (${code})`);
    await page.locator("#review-confirm").click();
    await expect(accept).toHaveCount(2);
    await acceptAll.click();
    await page.locator("#review-confirm").click();
    await expect(accept).toHaveCount(0);
  });
}

test("imports: a core without the field offers every action", async ({ page }) => {
  await open(page);
  const { notice, accept, reject } = parts(page);
  await expect(accept).toHaveCount(3);
  await expect(reject).toHaveCount(4);
  await expect(notice).toHaveCount(0);
});

test("imports: a list that is not current does not say that rejecting works", async ({ page, request }, testInfo) => {
  await set(request, "memory-imports-unread", "memory_scan_incomplete");
  await open(page, `example-${testInfo.project.name}-${testInfo.testId}-${testInfo.repeatEachIndex}`);
  const { section, notice, reject } = parts(page);
  await expect(reject).toHaveCount(4);
  await set(request, "memory-failed", "imports");
  await page.reload();
  await expect(section.getByRole("alert")).toContainText("Changes need a new read.");
  await expect(notice).toHaveText("These proposals were compared with only part of the memory in example-project.");
  await expect(section).not.toContainText("rejecting still works");
  await expect(section.locator("[data-import-action]")).toHaveCount(0);
  await readable(page);
  await shoot(page, testInfo, "imports-unread-not-current");
});

test("imports: an accept refused after it was offered says why, and the review goes on", async ({ page, request }, testInfo) => {
  await open(page);
  const { accept, reject } = parts(page);
  const result = page.locator("#review-result");
  await set(request, "memory-imports-unread", "memory_scan_incomplete");
  await accept.first().click();
  await expect(result).toHaveText(refusal);
  await expect(page.locator("#review-confirm")).toBeHidden();
  await readable(page);
  await page.locator("#review-cancel").click();
  await expect(accept.first()).toBeFocused();

  await set(request, "memory-imports-unread", "");
  await accept.first().click();
  await expect(page.locator("#review-confirm")).toHaveText("Accept");
  await set(request, "memory-imports-unread", "memory_scan_incomplete");
  await page.locator("#review-confirm").click();
  await expect(result).toHaveText(refusal);
  if (process.env.SCREENSHOT_DIR) {
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-imports-accept-refused.png`) });
  }
  await page.locator("#review-cancel").click();

  await rejectOne(page, "rule-changelog.md");
  await expect(reject).toHaveCount(3);
  await expect(accept).toHaveCount(0);
});
