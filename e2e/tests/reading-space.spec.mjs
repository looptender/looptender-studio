import { expect, test } from "@playwright/test";

const root = "/s/dev/studio/";
test("accounts link to providers and explain removal without changing the catalog", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await page.goto(root + "accounts");
  if (page.viewportSize().width === 390) {
    const button = await page.locator(".account-connect-btn").boundingBox();
    const title = await page.locator("h1").boundingBox();
    expect(button.height).toBeGreaterThanOrEqual(44);
    expect(button.y).toBeLessThan(title.y + title.height);
    expect(button.x).toBeGreaterThanOrEqual(title.x + title.width);
  }
  const nav = page.getByRole("navigation", { name: "Find accounts" });
  const count = await page.locator("[data-account-id][data-account]").count();
  await nav.locator("summary").click();
  await expect(nav).toContainText("leaves your provider login and credentials in place");
  await nav.getByRole("link", { name: "Codex", exact: true }).click();
  await expect(page.locator("h2:target")).toContainText("Codex");
  await expect(page.locator("h2:target")).toBeInViewport();
  await expect(page.locator("[data-account-id][data-account]")).toHaveCount(count);
  await expect(page.locator("#review")).toBeHidden();
});

test("collapse and resize Ask and keep the width while opening work", async ({ page, request, isMobile }) => {
  test.skip(isMobile, "On small screens the detail opens as a sheet.");
  await request.post("/fixture/reset");
  await page.goto(root);
  const width = (locator) => locator.evaluate(el => el.getBoundingClientRect().width);
  const rail = page.locator("#reading-divider");
  const board = page.locator("#board");
  const initial = await width(board);
  await page.locator(".ask-close").click();
  await expect(page.locator("#ask")).toBeHidden();
  expect(await width(board)).toBeGreaterThan(initial + 300);
  await page.goto(root + "work");
  await expect(page.locator("#ask")).toBeHidden();
  await page.locator(".ask-open").click();
  await expect(page.locator("#ask")).toBeVisible();
  const box = await rail.boundingBox();
  await page.mouse.move(box.x + 12, box.y + 30);
  await page.mouse.down();
  await page.mouse.move(box.x - 90, box.y + 30, { steps: 4 });
  await page.mouse.up();
  const next = await width(page.locator("#ask"));
  expect(next).toBeGreaterThan(440);
  await page.locator(".coord a.loop-link").first().click();
  const sheet = page.locator(".loop-detail");
  await expect(sheet).toBeVisible();
  expect(await width(sheet)).toEqual(next);
  await rail.press("ArrowLeft");
  expect(await width(sheet)).toEqual(next + 24);
  await rail.press("Enter");
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(rail).toBeHidden();
  expect(await width(sheet)).toBeLessThanOrEqual(390);
});

test("section shortcuts point to existing headings on long pages", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  for (const view of ["memory", "settings", "routes"]) {
    await page.goto(root + view);
    const links = page.locator(".section-jumps a");
    expect(await links.count()).toBeGreaterThan(1);
    for (const link of await links.all()) {
      await link.click();
      await expect(page.locator("h2:target")).toBeInViewport();
    }
  }
});

test("on phones a record opens in view and returns focus to its source", async ({ page, request, isMobile }) => {
  test.skip(!isMobile, "Desktop keeps the list and record side by side.");
  await request.post("/fixture/reset");
  await page.goto(root + "memory");
  const card = page.locator(".index a[data-memory-record]").last();
  await card.click();
  const back = page.getByRole("button", { name: "Back to list" });
  await expect(back).toBeInViewport();
  await back.click();
  await expect(card).toBeFocused();
  await expect(card).toBeInViewport();
});

test("schedules filter attention and disabled rows without changing any schedule", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await page.goto(root + "schedules");
  const filters = page.getByRole("group", { name: "Filter schedules" });
  await filters.getByRole("button", { name: /^Needs attention/ }).click();
  await expect(page.locator('[data-schedule-id="weekly-hygiene"].schedule-row')).toBeVisible();
  await filters.getByRole("button", { name: /^Disabled/ }).click();
  await expect(page.locator('[data-schedule-id="nightly-audit"].schedule-row')).toBeVisible();
  await expect(page.locator('[data-schedule-id="weekly-hygiene"].schedule-row')).toBeHidden();
  await filters.getByRole("button", { name: /^All/ }).click();
  await expect(page.locator(".schedule-row:visible")).toHaveCount(4);
  await expect(page.locator("#review")).toBeHidden();
});

test("Memory and Skills keep independent list widths", async ({ page, request, isMobile }) => {
  test.skip(isMobile, "On a phone the list and record stack.");
  await request.post("/fixture/reset");
  await page.goto(root + "memory");
  const grip = page.getByRole("separator", { name: "Resize memory list" });
  const pane = page.locator(".mem-r");
  const original = (await pane.boundingBox()).width;
  await grip.press("ArrowLeft");
  await page.reload();
  await expect(grip).toHaveAttribute("aria-valuenow", "52");
  expect((await pane.boundingBox()).width).toBeGreaterThan(original);
  await grip.press("Enter");
  await expect(grip).toHaveAttribute("aria-valuenow", "55");
  await page.goto(root + "skills");
  await expect(page.locator(".split-grip")).toHaveAttribute("aria-valuenow", "45");
});
