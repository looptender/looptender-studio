import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function control(request, path) {
  expect((await request.post(`/fixture/${path}`)).ok()).toBe(true);
}

async function open(page, path) {
  await page.goto(`/s/dev/studio/${path}`);
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

async function readable(page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  const { violations } = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

test.beforeEach(async ({ request }) => {
  await control(request, "reset");
});

test.afterEach(async ({ request }) => {
  await control(request, "reset");
});

const lists = [
  { path: "schedules", row: ".schedule-row", action: "[data-schedule-action], [data-schedule-add]:visible", refresh: "[data-schedules-refresh]", line: "Can't read schedules." },
  { path: "routes", row: ".routes-loop-row", action: "[data-routes-root] button:not(.note):visible, [data-routes-root] input:visible, [data-routes-root] select:visible", refresh: "[data-routes-refresh]", line: "Can't read routes." },
];

for (const list of lists) {
  for (const { version, reads } of [{ version: 1, reads: true }, { version: 3, reads: false }]) {
    test(`${list.path}: a refresh answered in schema version ${version} is ${reads ? "read" : "a failed read"}`, async ({ page, request }) => {
      await control(request, "limits-plan?value=older");
      await open(page, list.path);
      await expect(page.locator(list.action).first()).toBeVisible();
      await page.route(`**/api/v2/${list.path}*`, async (route) => {
        const response = await route.fetch();
        await route.fulfill({ response, json: { ...(await response.json()), schemaVersion: version } });
      });
      const reply = page.waitForResponse((r) => r.url().includes(`/api/v2/${list.path}`));
      await page.locator(list.refresh).click();
      await reply;
      if (reads) {
        await expect(page.locator(list.action).first()).toBeVisible();
        await expect(page.locator("[data-read-failed]")).toHaveCount(0);
      } else {
        await expect(page.locator("[data-read-failed]")).toContainText("The answer is in a form this Studio does not read.");
        await expect(page.locator(list.action)).toHaveCount(0);
      }
    });
  }
}

for (const scheme of ["light", "dark"]) {
  for (const list of lists) {
    test(`${list.path}: a failed refresh keeps the list without actions, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
      await page.emulateMedia({ colorScheme: scheme });
      await open(page, list.path);
      await expect(page.locator(list.action).first()).toBeVisible();
      const rows = await page.locator(list.row).count();
      expect(rows).toBeGreaterThan(0);

      await control(request, `read-failed?value=${list.path}`);
      await page.locator(list.refresh).click();
      const failed = page.locator("#board .error-line").first();
      await expect(failed).toBeVisible();
      await shoot(page, testInfo, `${scheme}-${list.path}-refresh-failed`);
      await expect(failed).toContainText(`${list.line} Not current. Last read`);
      await expect(failed).toContainText("HTTP 500");
      await expect(page.locator(list.row)).toHaveCount(rows);
      await expect(page.locator(list.action)).toHaveCount(0);
      await readable(page);

      const again = failed.getByRole("link", { name: "Try again" });
      const reply = page.waitForResponse((r) => r.url().includes(`/api/v2/${list.path}`));
      await again.click();
      await reply;
      await expect(page.locator("[data-read-failed]")).toHaveCount(1);
      await expect(page.getByRole("link", { name: "Try again" })).toBeFocused();

      await control(request, "read-failed?value=");
      await page.getByRole("link", { name: "Try again" }).click();
      await expect(page.locator("[data-read-failed]")).toHaveCount(0);
      await expect(page.locator(list.refresh)).toBeFocused();
      await expect(page.locator(list.action).first()).toBeVisible();
      await expect(page.locator(list.row)).toHaveCount(rows);
    });
  }

  test(`the due badge is unknown and calm when due items cannot be read, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await control(request, "memory-failed?value=due");
    await open(page, "");
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await shoot(page, testInfo, `${scheme}-due-unknown`);
    const badge = page.locator('[data-badge="due"]');
    await expect(badge).toBeVisible();
    await expect(badge.locator("[data-badge-count]")).toHaveText("?");
    await expect(badge).toContainText("due items could not be read");
    await expect(badge).not.toHaveClass(/attn/);
    await readable(page);
    await control(request, "memory-failed?value=");
    await control(request, "advance");
    await expect(badge.locator("[data-badge-count]")).toHaveText("1");
    await expect(badge).toHaveClass(/attn/);
    await expect(badge).not.toHaveAttribute("title");
  });

  test(`settings: host load that is unknown is not called clear, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await control(request, "host?level=unknown");
    await open(page, "settings");
    const host = page.locator("[data-settings-host]");
    await expect(page.locator("[data-host-level]")).toHaveText("Unknown");
    await shoot(page, testInfo, `${scheme}-host-unknown`);
    await expect(host.getByRole("alert")).toContainText("Can't read host load and disk.");
    await expect(host).not.toContainText("No active host notices");
    await expect(host).not.toContainText("Not current");
    await readable(page);
    await control(request, "host?level=ok");
    await host.getByRole("link", { name: "Try again" }).click();
    await expect(host).toContainText("No active host notices.");
    await expect(host.getByRole("alert")).toHaveCount(0);
  });

  test(`work: a report that cannot be read is not called missing, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, "work?loop=k-api&lane=usage-reading");
    await control(request, "read-failed?value=report");
    await page.getByRole("link", { name: "Open report.md" }).click();
    const report = page.locator("section.report");
    await expect(() => report.scrollIntoViewIfNeeded({ timeout: 1000 })).toPass();
    await expect(report).toBeVisible();
    await shoot(page, testInfo, `${scheme}-report-failed`);
    await expect(report).toContainText("Can't read report.md.");
    await expect(report).not.toContainText("No report.md");
    await readable(page);
    await control(request, "read-failed?value=");
    await report.getByRole("link", { name: "Try again" }).click();
    await expect(report.locator(".report-text")).toContainText("Checks: 9 of 9");
    await expect(report).not.toContainText("Can't read");
  });
}

test("schedules: a first read that fails claims nothing, and Refresh recovers", async ({ page, request }) => {
  await control(request, "schedules-empty");
  await open(page, "schedules");
  await expect(page.locator("[data-schedules-root]")).toContainText("No owned schedules configured on the computer running Looptender.");
  await control(request, "read-failed?value=schedules");
  await page.locator("[data-schedules-refresh]").click();
  await expect(page.locator("[data-read-failed]")).toContainText("Can't read schedules.");
  await expect(page.locator("#board")).not.toContainText("No owned schedules");
  await expect(page.locator("#board")).not.toContainText("Not current");
  await page.reload();
  await expect(page.locator("[data-read-failed]")).toContainText("HTTP 500");
  await expect(page.locator("#board")).not.toContainText("Not current");
  await control(request, "reset");
  await page.locator("[data-schedules-refresh]").click();
  await expect(page.locator(".schedule-row").first()).toBeVisible();
  await expect(page.locator("[data-read-failed]")).toHaveCount(0);
});

test("routes: the list the server drew stays when the browser's read fails, and Refresh recovers", async ({ page, request }) => {
  await control(request, "limits-plan?value=older");
  await page.route(/\/api\/v2\/routes(\?.*)?$/, (route) => route.abort());
  await open(page, "routes");
  await expect(page.locator("[data-read-failed]")).toContainText("Can't read routes. Not current. Last read");
  await expect(page.locator("[data-read-failed]")).toContainText("Looptender did not answer.");
  await expect(page.locator(".routes-loop-row").first()).toBeVisible();
  await expect(page.locator("[data-routes-preview-section]")).toBeHidden();
  await page.unroute(/\/api\/v2\/routes(\?.*)?$/);
  await page.locator("[data-routes-refresh]").click();
  await expect(page.locator("[data-read-failed]")).toHaveCount(0);
  await expect(page.locator("[data-routes-preview-section]")).toBeVisible();
});

test("routes: a reload after a failure still keeps the list, and an unreadable answer is a failure", async ({ page, request }) => {
  await control(request, "limits-plan?value=older");
  await open(page, "routes");
  await expect(page.locator(".routes-loop-row").first()).toBeVisible();
  await control(request, "read-failed?value=routes");
  await page.reload();
  await expect(page.locator("[data-read-failed]")).toContainText("HTTP 500");
  await expect(page.locator("[data-read-failed]")).toContainText("Not current. Last read");
  await expect(page.locator(".routes-loop-row").first()).toBeVisible();
  await control(request, "read-failed?value=");
  await page.route(/\/api\/v2\/routes(\?.*)?$/, (route) => route.fulfill({ json: { schemaVersion: 2 } }));
  await page.locator("[data-routes-refresh]").click();
  await expect(page.locator("[data-read-failed]")).toContainText("in a form this Studio does not read");
});

test("settings: an unknown host level keeps the last reading", async ({ page, request }) => {
  await open(page, "settings");
  const host = page.locator("[data-settings-host]");
  await expect(host).toContainText("184 GB free of 500 GB");
  await page.route(/\/api\/v2\/settings(\?.*)?$/, async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    doc.host = { level: "unknown", session: "unknown", load: { level: "unknown" }, disk: { level: "unknown" }, notices: [] };
    await route.fulfill({ response, json: doc });
  });
  await page.evaluate(() => loadSettings());
  await expect(host.getByRole("alert")).toContainText("Can't read host load and disk. Not current. Last read");
  await expect(host).toContainText("184 GB free of 500 GB");
  await expect(page.locator("[data-host-level]")).toHaveText("Unknown");
});
