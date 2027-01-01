import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function openReview(page, request, { value = "", list = "standard" } = {}) {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await request.post(`/fixture/route-add-at-limit?value=${value}`);
  await page.goto("/s/dev/studio/routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await page.locator(`[data-route-add-open="${list}"]`).click();
  const form = page.locator(`[data-route-add-form="${list}"]`);
  await form.locator('select[name="account"]').selectOption("acct-2");
  await form.locator('input[name="model"]').fill("claude-sonnet-5-5");
  await form.locator('input[name="limit"]').fill("claude-pro-b");
  await form.locator(`[data-route-add-review="${list}"]`).click();
  await expect(page.locator("#review-confirm")).toHaveText("Add route");
  await expect(page.locator("#review-confirm")).toBeEnabled();
  return page.locator("#review");
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

async function noViolations(page) {
  const { violations } = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

async function toEnd(dialog) {
  await dialog.locator("#review-body").evaluate((body) => body.scrollTo(0, body.scrollHeight));
}

test("the add-route review lists what each loop that gains the route does at a limit", async ({ page, request }, testInfo) => {
  const dialog = await openReview(page, request);
  const section = dialog.getByRole("region", { name: "At a limit, with this route added" });
  const rows = section.getByRole("listitem");
  await expect(rows.locator(".review-at-limit-loop")).toHaveText(["Example API · Coordinator", "Example-site · Coordinator", "Example old"]);
  await expect(rows.locator(".chip")).toHaveText(["next at 85%: Codex · gpt-5.3-codex · other provider", "held · no move until resumed", "disabled"]);
  await expect(rows.locator(".chip").first()).toHaveClass(/\bgood\b/);
  await expect(section.locator("[data-caveat]")).toHaveCount(0);
  const order = await dialog.evaluate((d) => {
    const after = (a, b) => Boolean(d.querySelector(a).compareDocumentPosition(d.querySelector(b)) & Node.DOCUMENT_POSITION_FOLLOWING);
    return [after("#review-lines", "#review-at-limit"), after("#review-at-limit", "#review-confirm")];
  });
  expect(order).toEqual([true, true]);

  const note = section.getByRole("button", { name: "About what Example API · Coordinator does at a limit" });
  await note.click();
  const pop = section.locator(".note-pop").first();
  await expect(pop).toBeVisible();
  await expect(pop).toContainText("it moves to the first route in list order that passes its check");
  await expect(pop).toBeInViewport({ ratio: 1 });
  await page.keyboard.press("Escape");
  await expect(pop).toBeHidden();
  await expect(dialog).toBeVisible();
  await noViolations(page);
  await toEnd(dialog);
  await shoot(page, testInfo, "route-add-at-limit");
});

test("a loop that cannot be read is a caveat in the add-route review, not an error of it", async ({ page, request }, testInfo) => {
  const dialog = await openReview(page, request, { value: "unread" });
  const caveats = dialog.locator("#review-at-limit-loops > [data-caveat]");
  await expect(caveats).toHaveCount(2);
  await expect(caveats.nth(0)).toContainText("This loop gains this route, but its settings or records cannot be read now");
  await expect(caveats.nth(1)).toHaveText(/^Example held\s*This loop's configuration cannot be read, so it is not known whether it gains this route/);
  await expect(caveats.locator(".chip")).toHaveCount(0);
  await expect(dialog.locator("#review-result")).toBeEmpty();
  await expect(dialog.locator("#review-confirm")).toBeEnabled();
  await page.setViewportSize({ width: 390, height: 420 });
  await expect(dialog.locator("#review-more")).toHaveText("2 caveats below");
  await toEnd(dialog);
  await expect(dialog.locator("#review-more")).toBeHidden();
  await page.setViewportSize(testInfo.project.use.viewport);
  await noViolations(page);
  await toEnd(dialog);
  await shoot(page, testInfo, "route-add-at-limit-unread");
});

test("a long at-limit list scrolls inside the add-route review and leaves Confirm in reach", async ({ page, request }, testInfo) => {
  const dialog = await openReview(page, request, { value: "many" });
  const rows = dialog.locator("#review-at-limit-loops > li");
  await expect(rows).toHaveCount(33);
  await expect(rows.last()).toContainText("example-nightly-report-30");
  const confirm = dialog.locator("#review-confirm");
  await expect(confirm).toBeInViewport({ ratio: 1 });
  await expect(dialog.locator("#review-more")).toHaveText("More below");
  await shoot(page, testInfo, "route-add-at-limit-many-top");
  await toEnd(dialog);
  await expect(rows.last()).toBeInViewport({ ratio: 1 });
  await expect(confirm).toBeInViewport({ ratio: 1 });
  expect(await dialog.locator("#review-body").evaluate((body) => body.scrollWidth - body.clientWidth)).toBeLessThanOrEqual(0);
  await noViolations(page);
  await shoot(page, testInfo, "route-add-at-limit-many");
  await confirm.click();
  await expect(dialog).toBeHidden();
  await expect(page.locator('[data-routes-standard-body]')).toContainText("claude-sonnet-5-5");
});

test("adding to a loop's own list shows that loop's line under its display name", async ({ page, request }) => {
  const dialog = await openReview(page, request, { list: "k-batch" });
  const rows = dialog.locator("#review-at-limit-loops > li");
  await expect(rows).toHaveCount(1);
  await expect(rows.locator(".review-at-limit-loop")).toContainText("Nightly report");
  await expect(rows.locator(".chip")).toHaveText("waits for reset · handoff off");
});

test("a core without the field shows nothing extra, and one review leaves no lines in the next", async ({ page, request }) => {
  let dialog = await openReview(page, request);
  await expect(dialog.locator("#review-at-limit")).toBeVisible();
  await request.post("/fixture/route-add-at-limit?value=older");
  await dialog.locator("#review-cancel").click();
  await page.locator('[data-route-add-review="standard"]').click();
  await expect(dialog.locator("#review-confirm")).toBeEnabled();
  await expect(dialog.locator("#review-lines")).toContainText("Order after:");
  await expect(dialog.locator("#review-at-limit")).toBeHidden();
  await expect(dialog.locator("#review-at-limit-loops > li")).toHaveCount(0);
});

test("a route id a core sends by mistake is never shown", async ({ page, request }) => {
  await page.route("**/api/v2/routes/prepare", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    for (const row of body.preview.loopsAtLimit) if (row.atLimit) row.atLimit.routeId = "route-secret-id";
    await route.fulfill({ response, json: body });
  });
  const dialog = await openReview(page, request);
  await expect(dialog.locator("#review-at-limit-loops > li")).toHaveCount(3);
  expect(await dialog.evaluate((d) => d.outerHTML)).not.toContain("route-secret-id");
});
