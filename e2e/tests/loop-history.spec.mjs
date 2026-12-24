import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const cleanup = 'li.need.approval[data-approval-subkind="lane-cleanup"]';

async function open(page, request, path, ...controls) {
  for (const control of ["reset", ...controls]) expect((await request.post(`/fixture/${control}`)).ok()).toBe(true);
  await page.goto(studio + path);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

async function clean(page) {
  const results = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(results.violations.map((v) => v.id)).toEqual([]);
}

async function fits(locator) {
  expect(await locator.evaluate((el) => {
    const own = el.getBoundingClientRect();
    return own.left >= 0 && own.right <= innerWidth + 1 && el.scrollWidth <= el.clientWidth + 1 && document.documentElement.scrollWidth <= innerWidth;
  })).toBe(true);
}

async function save(locator, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await locator.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const scheme of ["light", "dark"]) {
  test(`a loop's detail shows its history, migration review, permission and wake in ${scheme}`, { tag: "@layout" }, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "?loop=k-api", "loop-history?value=all");
    const detail = page.locator(".loop-detail");
    const sections = ["[data-loop-signals]", "[data-loop-migration]", "[data-loop-history]"];
    await expect(detail.locator('[data-signal="permission"] .ld-limit-phrase')).toContainText("seen this turn");
    await expect(detail.locator('[data-signal="sessionpipe-wake"] .ld-limit-phrase')).toContainText("running for 12m");
    await expect(detail.locator("[data-loop-migration] li").first()).toContainText("3 of 8");
    await expect(detail.locator('[data-history="earlier"]')).toContainText("2 earlier in all");
    for (const selector of sections) {
      await detail.locator(selector).scrollIntoViewIfNeeded();
      await expect(detail.locator(selector)).toBeVisible();
      await fits(detail.locator(selector));
      await save(detail.locator(selector), testInfo, `loop-history-${selector.slice(11, -1)}-${scheme}`);
    }
    await clean(page);
  });

  test(`a cleanup request says what it frees in ${scheme}`, { tag: "@layout" }, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "", "approvals?state=cleanup");
    const row = page.locator(cleanup);
    await expect(row.locator(".chip")).toHaveText("Frees 2.4 GiB of disk space");
    await expect(row.locator('button[data-approval-action="approve"]')).toHaveText("Review cleanup…");
    await expect(row).not.toContainText("handoff ·");
    await expect(page.locator("[data-lane-disk]")).toContainText("Lane disk: 12 GiB used, 2.4 GiB can be freed");
    await page.locator("[data-approvals-drawer] summary").click();
    await expect(page.locator(".approvals-detail-head .chip")).toHaveText("Disk cleanup");
    await fits(row);
    await fits(page.locator("[data-lane-disk]"));
    await clean(page);
    await save(page.locator("section.needs"), testInfo, `lane-cleanup-${scheme}`);
  });
}

test("the earlier and later loops link to each other", async ({ page, request }) => {
  await open(page, request, "?loop=k-api", "loop-history?value=all");
  await page.locator('[data-history="earlier"] a').click();
  await expect(page).toHaveURL(/\?loop=k-old$/);
  await expect(page.locator("#loop-title")).toHaveText("Example old");
  await page.locator('[data-history="later"] a').click();
  await expect(page).toHaveURL(/\?loop=k-api$/);
  await expect(page.locator("#loop-title")).toHaveText("Example API · Coordinator");
});

test("the notes open by keyboard and an unlisted loop has no link", async ({ page, request }) => {
  await open(page, request, "?loop=k-api", "loop-history?value=unlisted");
  const earlier = page.locator('[data-history="earlier"]');
  await expect(earlier).toContainText("a loop not listed here");
  await expect(earlier.locator("a")).toHaveCount(0);
  const wake = page.locator('[data-signal="sessionpipe-wake"]');
  await wake.getByRole("button", { name: "About the Sessionpipe wake" }).focus();
  await page.keyboard.press("Enter");
  await expect(wake.locator(".note-pop")).toBeVisible();
  await expect(wake.locator(".note-pop")).toContainText("Last wake refused: folder");
  await page.keyboard.press("Escape");
  await expect(wake.locator(".note-pop")).toBeHidden();
});

test("the detail gains and loses the history lines without a reload", async ({ page, request }) => {
  await open(page, request, "?loop=k-api");
  const lines = page.locator("[data-loop-history], [data-loop-migration], [data-loop-signals]");
  await expect(lines).toHaveCount(0);
  expect((await request.post("/fixture/loop-history?value=all")).ok()).toBe(true);
  await expect(lines).toHaveCount(3);
  expect((await request.post("/fixture/loop-history")).ok()).toBe(true);
  await expect(lines).toHaveCount(0);
});

test("a cleanup is freed only after its review is confirmed", async ({ page, request }) => {
  await open(page, request, "", "approvals?state=cleanup");
  const row = page.locator(cleanup);
  const dialog = page.locator("#review");
  await row.locator('button[data-approval-action="approve"]').click();
  await expect(page.locator("#review-title")).toHaveText(/^Free 2\.4 GiB from .* finished lanes\?$/);
  await expect(page.locator("#review-confirm")).toHaveText("Free 2.4 GiB");
  await expect(page.locator("#review-presence")).toBeHidden();
  await page.locator("#review-cancel").click();
  await expect(dialog).toBeHidden();
  await expect(row).toBeVisible();
  await row.locator('button[data-approval-action="reject"]').click();
  await expect(page.locator("#review-title")).toHaveText(/^Reject lane cleanup for /);
  await page.locator("#review-cancel").click();
  await row.locator('button[data-approval-action="approve"]').click();
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(row).toHaveCount(0);
  await expect(page.locator("[data-lane-disk]")).toHaveCount(0);
});

test("a cleanup has no controls in a session that may not approve, and an older core gets no disk line", async ({ page, request }) => {
  for (const control of ["changes?value=remote", "changes?value=controls", "person?value=false"]) {
    await open(page, request, "", "approvals?state=cleanup-older", control);
    await expect(page.locator(cleanup)).toContainText("Frees 2.4 GiB of disk space");
    await expect(page.locator(`${cleanup} [data-approval-note]`)).toBeVisible();
    await expect(page.locator("button[data-approval-action]")).toHaveCount(0);
    await expect(page.locator("[data-lane-disk]")).toHaveCount(0);
  }
});
