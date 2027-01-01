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
  const bars = (value) => page.evaluate((v) => document.querySelectorAll(".side, .phone-top").forEach((n) => (n.style.visibility = v)), value);
  await bars("hidden");
  const { violations } = await new AxeBuilder({ page }).include("[data-limits]").withTags(wcag).analyze();
  await bars("");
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
    const sent = [];
    page.on("request", (r) => {
      if (r.url().includes("/api/") && (r.method() === "POST" || r.url().includes("routes/preview"))) sent.push(r.url());
    });
    await open(page, request);
    const more = await openMore(page, "k-api");
    const said = more.getByRole("status");
    await expect(more.locator("dt")).toHaveText(["What if", "Wakes", "Kept for you", "Moves at a limit", "Moves early"]);
    const steps = await row(page, "k-api").locator(".lp-steps li > span").allTextContents();
    await expect(more.locator(".lp-use")).toHaveText(["Step 1: Codex GPT-5.3-Codex high", "Step 2: Sonnet 5.5 medium"]);
    expect(steps).toEqual(["GPT-5.3-Codex high", "Sonnet 5.5 medium"]);
    await expect(said).toContainText("It moves to step 1, Codex GPT-5.3-Codex high.");
    await more.getByRole("checkbox").first().check();
    await expect(said).toContainText("It moves to step 2, Sonnet 5.5 medium.");
    await expect(said).toContainText("Only a preview. Nothing changes.");
    await noViolations(page);
    await more.scrollIntoViewIfNeeded();
    await shoot(page, testInfo, `more-${scheme}`);
    await more.getByRole("checkbox").nth(1).check();
    await expect(said).toContainText("Nothing takes over. The limit resets");
    expect(sent).toEqual([]);
  });
}

test("What if gives the reason a step cannot take over yet", async ({ page, request }, testInfo) => {
  await open(page, request);
  const more = await openMore(page, "k-docs");
  await expect(more.getByRole("status")).toContainText("Nothing moves yet: Codex GPT-5.3-Codex high has never been checked.");
  await more.scrollIntoViewIfNeeded();
  await shoot(page, testInfo, "more-not-yet");
});

test("What if and the row never disagree", async ({ page, request }) => {
  test.setTimeout(60_000);
  let compared = 0;
  for (const value of ["", "ready", "long", "many", "partial", "headless", "watched", "core", "fable"]) {
    const read = page.waitForResponse((r) => r.url().includes("/limits/plan") && r.ok());
    await open(page, request, { value });
    const { loops } = await (await read).json();
    await expect(page.locator("[data-limits] .lp-row")).toHaveCount(loops.length);
    const shown = await page.locator("[data-limits] .lp-row").evaluateAll((rows) => rows.map((r) => ({
      key: r.dataset.limitLoop,
      chip: r.querySelector(".chip").textContent,
      steps: [...r.querySelectorAll(".lp-steps li:not(:has(.quiet, .gap)) > span")].map((n) => n.textContent),
      uses: [...r.querySelectorAll(".lp-use")].map((n) => n.textContent),
      said: r.querySelector(".lp-result .said")?.textContent ?? null,
    })));
    for (const seen of shown) {
      const at = `${value || "default"} ${seen.key}`;
      const loop = loops.find((l) => l.key === seen.key);
      const winner = loop.outcome === "next" ? loop.steps.find((s) => s.ready) : null;
      expect(seen.uses.length, at).toBe(seen.steps.length);
      seen.uses.forEach((use, i) => {
        expect(use.startsWith(`Step ${loop.steps[i].rank}: `), at).toBe(true);
        expect(use.endsWith(seen.steps[i]), at).toBe(true);
      });
      if (seen.chip === "Ready") expect(seen.said, at).toMatch(/^It moves to step /);
      if (!seen.steps.length) {
        expect(seen.said, at).toBeNull();
        continue;
      }
      if (winner) expect(seen.said.startsWith(`It moves to step ${winner.rank}, `), at).toBe(true);
      else expect(seen.said, at).toMatch(/^Nothing moves yet/);
      compared++;
    }
  }
  expect(compared).toBeGreaterThan(20);
});

test("what is kept for you says what it does", async ({ page, request }) => {
  await open(page, request);
  const more = await openMore(page, "k-api");
  await more.getByRole("button", { name: "What is kept for you" }).click();
  await expect(more.locator(".note-pop")).toBeVisible();
  await expect(more.locator(".note-pop")).toContainText("the share of a usage window kept for your own use. Timing never plans to spend it.");
  await noViolations(page);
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
  await expect(more).toContainText("25% of usage");
  await expect(more).toContainText("Moves earlyAt 85% use of Opus 5.5 high");
});

test("a redraw keeps a number that was typed and the focus in More", async ({ page, request }) => {
  await open(page, request);
  const more = await openMore(page, "k-api");
  const wakes = more.getByRole("spinbutton", { name: /^Max sends/ });
  await wakes.fill("321");
  await page.evaluate(() => loadLimitsPlan());
  await expect(wakes).toHaveValue("321");
  await expect(wakes).toBeFocused();
  await more.locator("summary").focus();
  await page.evaluate(() => loadLimitsPlan());
  await expect(more.locator("summary")).toBeFocused();
});

test("setting the wakes reads the list again", async ({ page, request }) => {
  await open(page, request);
  const more = await openMore(page, "k-api");
  await more.getByRole("spinbutton", { name: /^Max sends/ }).fill("321");
  await more.getByRole("button", { name: /Max sends/ }).click();
  const reads = [];
  page.on("request", (r) => {
    if (r.url().includes("/limits/plan")) reads.push(r.url());
  });
  await page.locator("#review-confirm").click();
  await expect.poll(() => reads.length).toBeGreaterThan(0);
  await expect(more.getByRole("spinbutton", { name: /^Max sends/ })).toHaveValue("321");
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
    await expect(more.getByRole("status")).toContainText("Nothing moves yet");
  }
});

test("More fits every width @layout", async ({ page, request }, testInfo) => {
  await open(page, request);
  await row(page, "k-docs").locator(".lp-open").evaluate((b) => b.click());
  const more = row(page, "k-docs").locator(".lp-extra");
  await more.locator("summary").evaluate((b) => b.click());
  await expect(more.getByRole("status")).toContainText("Nothing moves yet");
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
