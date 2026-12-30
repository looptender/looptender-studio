import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request, value, ...setup) {
  for (const path of ["reset", `account-holds?value=${value}`, ...setup]) {
    expect((await request.post(`/fixture/${path}`)).ok()).toBe(true);
  }
  await page.goto("/s/dev/studio/accounts");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const scheme of ["light", "dark"]) {
  for (const value of ["account", "provider", "several", "unread"]) {
    test(`the ${value} hold fits and is accessible in ${scheme}`, { tag: "@layout" }, async ({ page, request }, testInfo) => {
      await page.emulateMedia({ colorScheme: scheme });
      await open(page, request, value);
      const section = page.locator("[data-account-holds]");
      await expect(section).toBeVisible();
      expect(await section.evaluate((el) => el.scrollWidth <= el.clientWidth && document.documentElement.scrollWidth <= innerWidth)).toBe(true);
      const results = await new AxeBuilder({ page }).withTags(wcag).analyze();
      expect(results.violations.map((v) => v.id)).toEqual([]);
      if (process.env.SCREENSHOT_DIR) {
        mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
        await section.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-hold-${value}-${scheme}.png`) });
      }
    });
  }
}

test("a person holds only the refused account, then clears it", async ({ page, request }) => {
  await open(page, request, "provider");
  const section = page.locator("[data-account-holds]");
  const dialog = page.locator("#review");
  await section.getByRole("button", { name: "Hold only this account… claude-a" }).click();
  await expect(dialog.locator("#review-title")).toHaveText("Hold only claude-a?");
  await expect(dialog.locator('#review-lines > li[data-caveat="true"]')).toContainText("Read the provider's message");
  await dialog.locator("#review-cancel").click();
  await expect(section.locator('[data-account-hold="provider"]')).toBeVisible();

  await section.getByRole("button", { name: "Hold only this account… claude-a" }).click();
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(section.locator('[data-account-hold="account"]')).toContainText("a person held only this account");
  await expect(page.locator('tr[data-account="claude-a"] [data-account-held]')).toBeVisible();

  await section.getByRole("button", { name: "Clear… the hold on claude-a" }).click();
  await expect(dialog.locator("#review-title")).toHaveText("Clear the hold on claude-a?");
  await dialog.locator("#review-confirm").click();
  await expect(section).toHaveCount(0);
});

test("a hold that changed after the review is not cleared", async ({ page, request }) => {
  await open(page, request, "provider");
  await page.locator('[data-account-action="clear_provider_restriction"]').click();
  await expect(page.locator("#review-confirm")).toHaveText("Clear hold");
  expect((await request.post("/fixture/account-holds?value=several")).ok()).toBe(true);
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review-result")).toContainText("changed");
  await expect(page.locator('[data-account-hold="provider"]')).toHaveCount(1);
});

test("holds show without their controls where a person cannot change them", async ({ page, request }) => {
  for (const setup of ["changes?value=off", "changes?value=controls", "changes?value=remote", "person?value=false"]) {
    await open(page, request, "provider", setup);
    await expect(page.locator('[data-account-hold="provider"]')).toBeVisible();
    await expect(page.locator('[data-account-action="clear_provider_restriction"]')).toBeHidden();
    await expect(page.locator('[data-account-action="narrow_provider_restriction"]')).toBeHidden();
  }
});
