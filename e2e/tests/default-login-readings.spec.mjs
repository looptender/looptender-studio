import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const accounts = "/s/dev/studio/accounts";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const text = "Readings disagree, check the default login mark";

async function open(page, request, disagree) {
  expect((await request.post("/fixture/reset")).ok()).toBe(true);
  expect((await request.post("/fixture/default-login-mark?value=acct-1")).ok()).toBe(true);
  if (disagree !== undefined) expect((await request.post(`/fixture/default-login-readings-disagree?value=${disagree}`)).ok()).toBe(true);
  await page.goto(accounts);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

async function save(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.locator('[data-account-group="claude-code"]').screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-default-login-readings-${name}.png`) });
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const scheme of ["light", "dark"]) {
  test(`the marked account's row hints that the readings disagree in ${scheme}`, { tag: "@layout" }, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, true);
    const row = page.locator('#board tr[data-account="claude-a"]');
    const hint = row.locator("[data-default-login-disagree]");
    await expect(page.locator("[data-default-login-disagree]")).toHaveCount(1);
    await expect(hint.getByText(text, { exact: true })).toBeVisible();
    await expect(row.locator("[data-default-login]")).toHaveText("default login · not checked");
    await expect(row.locator('[data-account-action="set_default_login"]')).toBeVisible();
    await expect(row.locator('[data-account-action="clear_default_login"]')).toBeVisible();

    const look = await hint.evaluate((el) => {
      const style = getComputedStyle(el);
      const probe = document.createElement("span");
      probe.style.color = "var(--muted)";
      el.append(probe);
      const muted = getComputedStyle(probe).color;
      probe.remove();
      return { border: style.borderLeftWidth, shadow: style.boxShadow, background: style.backgroundColor, calm: style.color === muted };
    });
    expect(look).toEqual({ border: "0px", shadow: "none", background: "rgba(0, 0, 0, 0)", calm: true });

    const fits = await hint.evaluate((el) => {
      const own = el.getBoundingClientRect();
      const cell = el.closest("th").getBoundingClientRect();
      return own.left >= cell.left && own.right <= cell.right + 1 && own.right <= innerWidth && el.scrollWidth <= el.clientWidth && document.documentElement.scrollWidth <= innerWidth;
    });
    expect(fits).toBe(true);
    const results = await new AxeBuilder({ page }).withTags(wcag).analyze();
    expect(results.violations.map((v) => v.id)).toEqual([]);
    await save(page, testInfo, `true-${scheme}`);
  });

  for (const [name, value] of [["false", false], ["absent", undefined]]) {
    test(`the marked account's row shows no hint when the field is ${name} in ${scheme}`, async ({ page, request }, testInfo) => {
      await page.emulateMedia({ colorScheme: scheme });
      await open(page, request, value);
      await expect(page.locator('#board tr[data-account="claude-a"] [data-default-login]')).toBeVisible();
      await expect(page.locator("[data-default-login-disagree]")).toHaveCount(0);
      await expect(page.getByText(text)).toHaveCount(0);
      await save(page, testInfo, `${name}-${scheme}`);
    });
  }
}

test("the hint's note opens by keyboard and names the controls beside it", async ({ page, request }) => {
  await open(page, request, true);
  const hint = page.locator('#board tr[data-account="claude-a"] [data-default-login-disagree]');
  const about = hint.getByRole("button", { name: "About the default login readings" });
  await expect(about).toHaveAttribute("title", /too far apart to be one subscription/);
  await about.focus();
  await page.keyboard.press("Enter");
  await expect(hint.locator(".note-pop")).toBeVisible();
  await expect(hint.locator(".note-pop")).toContainText("Change… and Clear… in this row correct it");
  await page.keyboard.press("Escape");
  await expect(hint.locator(".note-pop")).toBeHidden();
});

test("the hint appears without a reload and goes when the row's own control clears the mark", async ({ page, request }) => {
  await open(page, request);
  const row = page.locator('#board tr[data-account="claude-a"]');
  const hint = page.locator("[data-default-login-disagree]");
  await expect(hint).toHaveCount(0);
  expect((await request.post("/fixture/default-login-readings-disagree?value=true")).ok()).toBe(true);
  await expect(row.locator("[data-default-login-disagree]")).toBeVisible();
  await row.locator('[data-account-action="clear_default_login"]').click();
  await expect(page.locator("#review-title")).toHaveText("Clear the default login mark?");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(hint).toHaveCount(0);
});
