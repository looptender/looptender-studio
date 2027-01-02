import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function fail(request, value) {
  expect((await request.post(`/fixture/memory-failed?value=${value}`)).ok()).toBe(true);
}

async function open(page, project) {
  await page.goto(`/s/dev/studio/memory?project=${project}`);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

function unusedProject(testInfo) {
  return `example-${testInfo.project.name}-${testInfo.testId}-${testInfo.repeatEachIndex}`;
}

async function shoot(page, testInfo, name, about = ".mem-decisions") {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.locator(about).evaluate((node) => node.scrollIntoView({ block: "center" }));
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
  test(`memory: decisions that cannot be read say so and can be tried again, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await fail(request, "decisions");
    await open(page, unusedProject(testInfo));
    const decisions = page.locator(".mem-decisions");
    await shoot(page, testInfo, `${scheme}-memory-decisions-failed`);
    await expect(decisions.getByRole("alert")).toContainText("Can't read decisions.");
    await expect(decisions).not.toContainText("No decisions recorded");
    await expect(decisions).not.toContainText("Not current");
    await readable(page);

    await fail(request, "");
    const address = page.url();
    await decisions.getByRole("link", { name: "Try again" }).click();
    await expect(page.locator(".decision-item")).toHaveCount(4);
    await expect(decisions.getByRole("alert")).toHaveCount(0);
    expect(page.url()).toBe(address);

    await fail(request, "decisions");
    await page.reload();
    await expect(decisions.getByRole("alert")).toContainText("Not current. Last read");
    await expect(page.locator(".decision-item")).toHaveCount(4);
    await readable(page);
    await shoot(page, testInfo, `${scheme}-memory-decisions-not-current`);
  });
}

test("memory: no section claims to be empty when nothing can be read", async ({ page, request }, testInfo) => {
  await fail(request, "all");
  await open(page, unusedProject(testInfo));
  const list = page.locator(".mem-l");
  await expect(list.getByRole("alert")).toHaveCount(4);
  for (const none of ["No decisions recorded", "Nothing is due", "Nothing to review", "The index is empty"]) {
    await expect(list).not.toContainText(none);
  }
  await expect(page.getByText("The memory store cannot be read.")).toHaveCount(1);
  await readable(page);
});

test("memory: Try again on a record keeps the record that was opened", async ({ page, request }, testInfo) => {
  await open(page, unusedProject(testInfo));
  await fail(request, "record");
  await page.locator("a.decision-link").first().click();
  const pane = page.locator("aside.mem-r");
  await expect(pane).toContainText("Can't read ");
  await expect(pane).not.toContainText("No record ");
  const address = page.url();
  expect(address).toContain("record=");
  await fail(request, "");
  await pane.getByRole("link", { name: "Try again" }).click();
  await expect(pane.locator(".claim")).toBeVisible();
  expect(page.url()).toBe(address);
});

test("memory: imports that are not current offer no review", async ({ page, request }, testInfo) => {
  await open(page, unusedProject(testInfo));
  await expect(page.locator("[data-import-action]").first()).toBeVisible();
  await fail(request, "imports");
  await page.reload();
  const imports = page.locator("[data-imports-root]");
  await expect(imports.getByRole("alert")).toContainText("Not current. Last read");
  await expect(imports.locator(".import-title").first()).toBeVisible();
  await expect(imports.locator("[data-import-action]")).toHaveCount(0);
});

for (const scheme of ["light", "dark"]) {
  test(`memory: due items that are not current offer no actions, in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, unusedProject(testInfo));
    const due = page.locator('section[aria-labelledby="h-due"]');
    await expect(due.getByRole("button", { name: "How to resolve" })).toHaveCount(3);
    await fail(request, "due");
    await page.reload();
    await expect(due.locator(".due-title")).toHaveCount(3);
    await shoot(page, testInfo, `${scheme}-memory-due-not-current`, 'section[aria-labelledby="h-due"]');
    await expect(due.getByRole("button")).toHaveCount(0);
    await expect(due.getByRole("alert")).toContainText("Changes need a new read.");
    await readable(page);
  });
}

for (const [read, heading, action] of [
  ["due", "h-due", ".due-actions button"],
  ["imports", "h-imports", "[data-import-action]"],
]) {
  test(`memory: Try again on ${read} keeps the keyboard in that section`, async ({ page, request }, testInfo) => {
    await open(page, unusedProject(testInfo));
    await fail(request, read);
    await page.reload();
    const section = page.locator(`section[aria-labelledby="${heading}"]`);
    const again = section.getByRole("link", { name: "Try again" });
    const reloaded = async () => {
      await page.evaluate(() => (window.beforeTry = true));
      await again.focus();
      await page.keyboard.press("Enter");
      await page.waitForFunction(() => !window.beforeTry && document.readyState === "complete");
    };
    await reloaded();
    await expect(again).toBeFocused();
    await expect(section.locator(action)).toHaveCount(0);

    await fail(request, "");
    await reloaded();
    await expect(page.locator(`#${heading}`)).toBeFocused();
    await expect(page.locator(`#${heading}`)).toBeInViewport();
    await expect(section.locator(action).first()).toBeVisible();
    await page.keyboard.press("Tab");
    await expect(section.locator(action).first()).toBeFocused();

    await page.reload();
    await expect(section.locator(action).first()).toBeVisible();
    await expect(page.locator(`#${heading}`)).not.toBeFocused();
  });
}

test("routes: standard routes that cannot be read are not called unconfigured", async ({ page, request }) => {
  await request.post("/fixture/limits-plan?value=older");
  await page.route(/\/api\/v2\/routes(\?.*)?$/, async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    doc.standard = { ...doc.standard, state: "unreadable", problem: "The example route list cannot be read.", routes: [] };
    await route.fulfill({ response, json: doc });
  });
  await page.goto("/s/dev/studio/routes");
  const body = page.locator("[data-routes-standard-body]");
  await expect(body).toContainText("The example route list cannot be read.");
  await expect(body).not.toContainText("No standard routes configured");
});
