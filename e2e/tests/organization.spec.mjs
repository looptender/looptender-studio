import { expect, test } from "@playwright/test";

const work = "/s/dev/studio/work";
test.beforeEach(async ({ page, request }) => {
  await request.post("/fixture/reset");
  await page.goto(work);
  await expect(page.locator("#work-hide-failed")).toBeVisible();
});

test("cleanup is reversible and keeps pending work and Needs you intact", async ({ page }) => {
  const posted = [];
  page.on("request", (r) => { if (r.method() === "POST") posted.push(r.url()); });
  const failed = page.locator('tr[data-lane="bb-3"]');
  const pending = page.locator('tr[data-lane="landing-copy"]');
  const total = page.locator(".filters a[aria-current] b");
  const needs = page.locator(".filters a", { hasText: "Needs you" });
  const before = await needs.innerText();
  await failed.locator('[data-work-action="hide"]').click();
  await expect(failed).toBeHidden();
  await expect(total).toHaveText("14");
  await page.reload();
  await expect(page.locator("#work-show-hidden")).toBeVisible();
  await expect(failed).toBeHidden();
  await page.locator("#work-hide-settled").click();
  await expect(pending).toBeVisible();
  await expect(needs).toHaveText(before);
  await needs.click();
  await expect(failed).toBeVisible();
  await page.locator(".filters a", { hasText: "All" }).click();
  await expect(failed).toBeHidden();
  await page.locator("#work-show-hidden").click();
  await expect(failed).toBeVisible();
  await page.locator("#work-restore").click();
  await expect(total).toHaveText("15");
  await page.locator("#work-hide-failed").click();
  await expect(failed).toBeHidden();
  await page.locator("#work-restore").click();
  await expect(failed).toBeVisible();
  expect(posted).toEqual([]);
});

test("the whole coordinator block moves and lanes move only among siblings", async ({ page, isMobile }) => {
  const group = page.locator(".work-group").first();
  const coords = group.locator("tr.coord");
  const initial = await coords.evaluateAll(rows => rows.map(r => r.dataset.key));
  const grip = coords.first().locator(".work-grip");
  if (isMobile) {
    await grip.click();
    await coords.first().locator('[data-work-action="down"]').click();
  } else {
    await grip.dragTo(coords.nth(1).locator(".loop-link"));
  }
  await expect(coords.first()).toHaveAttribute("data-key", initial[1]);
  await page.reload();
  await expect(coords.first()).toHaveAttribute("data-key", initial[1]);
  await expect(group.locator('tr[data-key="k-api"] + tr')).toHaveAttribute("data-lane", /.+/);
  const lane = group.locator('tr[data-lane="bb-3"]');
  await lane.locator(".work-grip").press("ArrowUp");
  await expect(group.locator('tr[data-lane="bb-3"] + tr')).toHaveAttribute("data-lane", "bb-2");
  await page.locator("#work-reset").click();
  await expect(coords.first()).toHaveAttribute("data-key", initial[0]);
  await expect(group.locator('tr[data-lane="bb-2"] + tr')).toHaveAttribute("data-lane", "bb-3");
});
