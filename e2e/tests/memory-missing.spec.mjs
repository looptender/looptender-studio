import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function control(request, path) {
  expect((await request.post(`/fixture/${path}`)).ok()).toBe(true);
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

const states = [
  { value: "stores", path: "memory", rows: ".decision-item", line: "There is no memory store." },
  { value: "store", path: "memory?project=example-docs", rows: ".decision-item", line: "There is no memory store named example-docs.", link: true },
  { value: "shared", path: "memory?shared=1", rows: ".shared-rules .index-item", line: "There is no shared rules file." },
];

for (const scheme of ["light", "dark"]) {
  for (const state of states) {
    test(`memory: ${state.value} that is gone shows nothing kept, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
      const errors = [];
      page.on("pageerror", (error) => errors.push(error.message));
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(`/s/dev/studio/${state.path}`);
      await expect(page.locator(state.rows).first()).toBeVisible();

      await control(request, `memory-missing?value=${state.value}`);
      await page.reload();
      if (process.env.SCREENSHOT_DIR) {
        mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
        await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${scheme}-${state.value}.png`) });
      }
      const main = page.locator("#board");
      await expect(main).toContainText(state.line);
      await expect(page.locator(state.rows)).toHaveCount(0);
      await expect(main.getByRole("alert")).toHaveCount(0);
      await expect(main).not.toContainText("Not current");
      await expect(main.getByRole("link", { name: "Try again" })).toHaveCount(0);
      await expect(main.getByRole("link", { name: "Open Memory" })).toHaveCount(state.link ? 1 : 0);
      await readable(page);
      expect(errors).toEqual([]);

      await control(request, "memory-missing?value=");
      await page.reload();
      await expect(page.locator(state.rows).first()).toBeVisible();
    });
  }
}
