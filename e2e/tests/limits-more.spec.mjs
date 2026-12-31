import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request, { value = "", setup = "", path = "routes" } = {}) {
  await request.post("/fixture/reset");
  await request.post(`/fixture/limits-plan?value=${value}`);
  if (setup) await request.post(setup);
  await page.goto(`/s/dev/studio/${path}`);
  await expect(page.locator("[data-limits] .lp-row").first()).toBeVisible();
}

const row = (page, key) => page.locator(`[data-limit-loop="${key}"]`);

async function openMore(page, key) {
  await row(page, key).locator(".lp-open").click();
  await row(page, key).locator(".lp-extra > summary").click();
  return row(page, key).locator(".lp-extra");
}

async function noViolations(page) {
  const { violations } = await new AxeBuilder({ page }).include("[data-limits]").withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

for (const scheme of ["light", "dark"]) {
  test(`What if says who takes over and changes nothing, in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const posts = [];
    page.on("request", (r) => {
      if (r.method() === "POST" && r.url().includes("/api/")) posts.push(r.url());
    });
    await open(page, request);
    const more = await openMore(page, "k-docs");
    await expect(more.locator("dt")).toHaveText(["What if", "Wakes", "Timing reserve", "Moves at a limit"]);
    const boxes = more.getByRole("checkbox");
    await expect(boxes).toHaveCount(3);
    await expect(more.locator(".lp-use")).toHaveText(["First: Sonnet 5.5 medium", "Step 1: Sonnet 5.5 medium", "Step 2: GPT-5.3-Codex high"]);
    await expect(boxes.first()).toBeChecked();
    await boxes.nth(1).check();
    await more.getByRole("button", { name: "Show what Example docs · Coordinator would do" }).click();
    await expect(more.getByRole("status")).toContainText("It moves to step 2, GPT-5.3-Codex high.");
    await expect(more.getByRole("status")).toContainText("Only a preview. Nothing changed.");
    await noViolations(page);
    await more.scrollIntoViewIfNeeded();
    await shoot(page, testInfo, `more-${scheme}`);
    await boxes.nth(2).check();
    await more.getByRole("button", { name: /^Show what/ }).click();
    await expect(more.getByRole("status")).toContainText("No available fallback route");
    expect(posts).toEqual([]);
  });
}

test("a preview that fails says so and can be asked again", async ({ page, request }) => {
  await open(page, request);
  const more = await openMore(page, "k-docs");
  await page.route(/\/routes\/preview/, (route) => route.abort());
  await more.getByRole("button", { name: /^Show what/ }).click();
  await expect(more.getByRole("status")).toContainText("Can't work it out. Looptender did not answer.");
  await page.unroute(/\/routes\/preview/);
  await more.getByRole("button", { name: /^Show what/ }).click();
  await expect(more.getByRole("status")).toContainText("It moves to");
});

test("wakes and the timing reserve are set from the row, and More stays open", async ({ page, request }) => {
  await open(page, request);
  const more = await openMore(page, "k-api");
  const review = page.locator("#review");
  await expect(more).toContainText("59 of 200 used");
  await more.locator('[data-loop-allowance-input="k-api"]').fill("250");
  await more.locator('[data-loop-allowance-save="k-api"]').click();
  await expect(review).toBeVisible();
  await page.locator("#review-confirm").click();
  await expect(review).toBeHidden();
  await expect(more).toContainText("59 of 250 used");
  await more.locator('[data-loop-reserve-input="k-api"]').fill("25");
  await more.locator('[data-loop-reserve-save="k-api"]').click();
  await expect(review).toBeVisible();
  await page.locator("#review-confirm").click();
  await expect(review).toBeHidden();
  await expect(more).toContainText("25%");
  await expect(more).toContainText("Moves earlyAt 85% use of Opus 5.5 high");
});

test("each moved control is in one place: the row when there is one, the old list when there is not", async ({ page, request }) => {
  await open(page, request);
  await openMore(page, "k-api");
  await expect(page.locator('[data-loop-reserve-save="k-api"]')).toHaveCount(1);
  await expect(page.locator('.routes-loop-row [data-loop-reserve-save="k-api"]')).toHaveCount(0);
  await expect(page.locator("[data-routes-preview-section]")).toBeHidden();
  await expect(page.locator("[data-routes-preview-jump]")).toBeHidden();
  await page.locator("[data-routes-retired] input").check();
  await expect(page.locator('.routes-loop-row [data-loop-reserve-save="k-old"]')).toHaveCount(1);
  await request.post("/fixture/limits-plan?value=older");
  await page.reload();
  await expect(page.locator('.routes-loop-row [data-loop-reserve-save="k-api"]')).toHaveCount(1);
  await expect(page.locator("[data-routes-preview-section]")).toBeVisible();
});

test("a new core whose read failed does not bring the old preview back", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=failed");
  await page.goto("/s/dev/studio/routes");
  await expect(page.locator("[data-limits]").getByRole("alert")).toBeVisible();
  await expect(page.locator('[data-route-loop="k-api"]')).toBeVisible();
  await expect(page.locator("[data-routes-preview-section]")).toBeHidden();
});

test("the timing switch is at the foot of the page and still works there", async ({ page, request }) => {
  await open(page, request);
  const last = page.locator("[data-routes-root] > section").last();
  await expect(last).toHaveAttribute("aria-labelledby", "h-routes-timing");
  await last.locator('[data-routes-timing-action="timing_off"]').click();
  await page.locator("#review-confirm").click();
  await expect(last.locator("[data-routes-timing-chip]")).toHaveText("Timing switch off");
});

test("a session that cannot change anything still reads and previews", async ({ page, request }) => {
  for (const setup of ["/fixture/changes?value=remote", "/fixture/changes?value=controls", "/fixture/person?value=false"]) {
    await open(page, request, { setup });
    const more = await openMore(page, "k-docs");
    await expect(more).toContainText("186 of 200 used");
    await expect(more.locator("[data-loop-allowance-save], [data-loop-reserve-save]")).toHaveCount(0);
    await more.getByRole("button", { name: /^Show what/ }).click();
    await expect(more.getByRole("status")).toContainText("It moves to");
  }
});

test("More fits every width @layout", async ({ page, request }, testInfo) => {
  await open(page, request);
  await row(page, "k-docs").locator(".lp-open").evaluate((b) => b.click());
  const more = row(page, "k-docs").locator(".lp-extra");
  await more.locator("summary").evaluate((b) => b.click());
  await more.getByRole("button", { name: /^Show what/ }).evaluate((b) => b.click());
  await expect(more.getByRole("status")).toContainText("It moves to");
  for (const width of [320, 390, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    const wide = await more.evaluate((root) => {
      const edge = root.closest(".lp-row").getBoundingClientRect();
      return [...root.querySelectorAll("*")].filter((n) => n.getClientRects().length && !n.closest(".visually-hidden") && n.getBoundingClientRect().right > edge.right + 1).length;
    });
    expect(wide, String(width)).toBe(0);
    await shoot(page, testInfo, `more-${width}`);
  }
});
