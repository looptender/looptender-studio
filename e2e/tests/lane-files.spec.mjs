import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const logUnread = "This lane's event log could not be read.";
const needsLog = "Reply, queue, interrupt and checkpoint need it.";

async function files(request, value) {
  expect((await request.post(`/fixture/lane-files?value=${value}`)).ok()).toBe(true);
}

async function open(page, lane = "usage-reading") {
  await page.goto(`/s/dev/studio/work?loop=k-api&lane=${lane}`);
  await expect(page.locator(".work-detail")).toBeVisible();
}

async function shoot(page, testInfo, name, target) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await target.scrollIntoViewIfNeeded();
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

async function readable(page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  const { violations } = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

test.beforeEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const scheme of ["light", "dark"]) {
  test(`an unreadable transcript offers nothing to send and says why, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await files(request, "transcript-unreadable");
    await open(page);
    const panel = page.locator("#wt-panel-transcript");
    await expect(panel.locator(".work-transcript")).not.toContainText("Loading transcript");
    await shoot(page, testInfo, `${scheme}-transcript-unreadable`, panel.locator(".work-transcript"));
    await expect(panel).toContainText(logUnread);
    await expect(panel).toContainText(needsLog);
    await expect(panel.locator("[data-wt-form]")).toHaveCount(0);
    for (const button of await page.locator("[data-wc-open]").all()) await expect(button).toBeDisabled();
    await expect(page.locator("[data-wc-boundary-chip]")).toHaveText("Turn boundary unknown");
    await readable(page);
    await files(request, "");
    await panel.getByRole("link", { name: "Try again" }).click();
    await expect(panel.locator("[data-wt-form]")).toBeVisible();
    await expect(panel).not.toContainText(logUnread);
  });

  test(`a transcript that fails to load shows the core's text, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await files(request, "transcript-damaged");
    await open(page);
    const section = page.locator("[data-work-transcript]");
    await expect(section.locator("[data-wt-empty]")).not.toHaveText("Loading transcript…");
    await shoot(page, testInfo, `${scheme}-transcript-damaged`, section);
    await expect(section.locator("[data-wt-empty]")).toHaveText(logUnread);
    await expect(section.locator("[data-wt-unread]")).toContainText(needsLog);
    await expect(section.locator("[data-wt-form]")).toBeHidden();
    await expect(section.locator("[data-wt-live]")).toBeHidden();
    await readable(page);
    await files(request, "");
    await section.getByRole("link", { name: "Try again" }).click();
    await expect(section.locator("[data-wt-form]")).toBeVisible();
    await expect(section.locator("[data-wt-unread]")).toBeHidden();
    await expect(section.locator(".wt-user")).toBeVisible();
  });

  test(`a diff that cannot be read is not called clean or empty, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await files(request, "diff-unavailable");
    await open(page);
    await page.locator("#wt-tab-diff").click();
    const diff = page.locator("[data-work-diff]");
    await expect(diff.locator("[data-wd-error]")).toHaveText("worktree unavailable");
    await shoot(page, testInfo, `${scheme}-diff-unavailable`, diff);
    await expect(diff.locator("[data-wd-git]")).toContainText("cb/usage-reading");
    for (const claim of ["clean", "0 ahead", "unresolved", "No changed files", "No diff output"]) await expect(diff).not.toContainText(claim);
    await expect(diff.locator("[data-wd-files-empty]")).toHaveText("Not available.");
    await expect(diff.locator("[data-wd-diff-empty]")).toHaveText("Not available.");
    await readable(page);
    await files(request, "");
    await diff.locator("[data-wd-refresh]").click();
    await expect(diff.locator("[data-wd-git]")).toContainText("clean");
    await expect(diff.locator(".wd-file-row")).toHaveCount(1);
  });

  test(`a brief over its limit is called too large, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await files(request, "brief-too-large");
    await open(page);
    await shoot(page, testInfo, `${scheme}-brief-too-large`, page.locator(".brief-file"));
    await expect(page.locator(".brief-file")).toContainText("too large to read");
    await readable(page);
  });

  test(`a report that is gone when opened is not a failed read, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page);
    await files(request, "report-gone");
    await page.getByRole("link", { name: "Open report.md" }).click();
    await expect(page).toHaveURL(/report=1/);
    const panel = page.locator("#wt-panel-transcript");
    await expect(panel.getByRole("link", { name: "Open report.md" })).toHaveCount(0);
    await shoot(page, testInfo, `${scheme}-report-gone`, panel.locator(".ld-note"));
    await expect(panel).toContainText("No report.md yet.");
    await expect(panel).not.toContainText("Can't read report.md.");
    await readable(page);
  });
}

test("a lane with no changes still says so", async ({ page }) => {
  await open(page, "flaky-test");
  await page.locator("#wt-tab-diff").click();
  const diff = page.locator("[data-work-diff]");
  await expect(diff.locator("[data-wd-git]")).toContainText("clean");
  await expect(diff).toContainText("No changed files against base.");
  await expect(diff).toContainText("No diff output to show.");
});

test("an older core's failed events keep the message box and show its text", async ({ page }) => {
  await page.route("**/lanes/usage-reading/events", (route) => route.fulfill({ status: 500, contentType: "text/plain", body: `${logUnread}\n` }));
  await page.route("**/lanes/usage-reading/events/stream*", (route) => route.abort());
  await open(page);
  const section = page.locator("[data-work-transcript]");
  await expect(section.locator("[data-wt-empty]")).toHaveText(logUnread);
  await expect(section.locator("[data-wt-form]")).toBeVisible();
  await expect(section.locator("[data-wt-unread]")).toBeHidden();
});
