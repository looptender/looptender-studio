import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request, scheme, away = "none") {
  await request.post("/fixture/reset");
  await request.post(`/fixture/away?state=${away}`);
  await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
  await page.goto(studio);
  await expect(page.locator("[data-live-state]").first()).toHaveText("live");
}

async function noViolations(page, include) {
  let builder = new AxeBuilder({ page }).withTags(wcag);
  if (include) builder = builder.include(include);
  const results = await builder.analyze();
  expect(
    results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`),
  ).toEqual([]);
}

async function shoot(page, testInfo, name) {
  const file = `${testInfo.project.name}-${name}.png`;
  await page.screenshot({ path: testInfo.outputPath(file) });
  if (process.env.SCREENSHOT_DIR) {
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, file) });
  }
}

function slot(page, testInfo) {
  return testInfo.project.name === "phone" ? page.locator(".phone-tools") : page.locator(".side-foot");
}

for (const scheme of ["light", "dark"]) {
  test(`away: the chooser offers Quiet only and starts through the core's review (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme);
    await slot(page, testInfo).locator('[data-away-open="start"]').click();
    const dialog = page.locator("#away-start");
    await expect(dialog).toBeVisible();
    await expect(dialog.locator('input[name="level"]')).toHaveCount(4);
    await expect(dialog.locator('input[value="quiet"]')).toBeChecked();
    await expect(dialog.locator('input[value="quiet"]')).toBeFocused();
    for (const later of ["routine", "extended", "unleashed"]) {
      await expect(dialog.locator(`input[value="${later}"]`)).toBeDisabled();
    }
    await expect(dialog.locator(".away-level.is-later .away-level-meta")).toHaveText(["Later", "Later", "Later"]);
    await expect(dialog.locator(".away-level:not(.is-later) .away-level-meta")).toHaveText("At most 24 h");
    await expect(dialog.locator("#away-end-note")).toHaveText("Ends after 24\u00a0h");
    await expect(dialog.locator("#away-end-note")).toBeVisible();
    await expect(dialog.locator('input[name="level"][aria-describedby]')).toHaveCount(0);
    const spill = await dialog.locator(".away-level").evaluateAll((cards) =>
      cards.flatMap((card) => {
        const box = card.getBoundingClientRect();
        const edge = box.right - parseFloat(getComputedStyle(card).paddingRight) - parseFloat(getComputedStyle(card).borderRightWidth);
        return [...card.querySelectorAll("*")].filter((n) => n.getBoundingClientRect().right > edge + 0.5).map((n) => n.textContent.trim());
      }),
    );
    expect(spill, "nothing runs past a level card's edge").toEqual([]);
    await expect(dialog.locator("#away-scope")).toHaveValue("project:example-api");
    await expect(page.locator("#away-start-go")).toBeEnabled();
    await noViolations(page, "#away-start");
    await shoot(page, testInfo, `away-start-${scheme}`);
    await dialog.locator("#away-end").selectOption("120");
    await expect(dialog.locator("#away-end-note")).toBeHidden();
    await page.locator("#away-start-go").click();
    const review = page.locator("#review");
    await expect(review).toBeVisible();
    await expect(page.locator("#review-title")).toContainText("Quiet");
    await expect(page.locator("#review-lines")).toContainText("no agent is told");
    await page.locator("#review-confirm").click();
    await page.waitForLoadState("load");
    await expect(slot(page, testInfo).locator(".away-indicator")).toBeVisible();
    await expect(page.locator("[data-away-line]")).toContainText("Quiet");
    await expect(page.locator("[data-away-line]")).toContainText("Example api");
    await expect(page.locator("[data-away-line]")).not.toHaveAttribute("role", /.+/);
    await expect(page.locator(".away-unnoticed")).toHaveCount(0);
    await noViolations(page);
    await shoot(page, testInfo, `away-on-${scheme}`);
  });

  test(`away: I'm back shows what needs you, from records (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away");
    await page.locator("[data-away-line] [data-away-back]").click();
    const summary = page.locator("#away-summary");
    await expect(summary).toBeVisible();
    await expect(page.locator("#away-summary-title")).toHaveText("While you were away");
    await expect(page.locator("#away-summary-title")).toBeFocused();
    await expect(page.locator("#away-summary-body")).not.toHaveAttribute("aria-live", /.+/);
    await expect(slot(page, testInfo).locator(".away-indicator")).toHaveCount(0);
    await expect(slot(page, testInfo).locator('[data-away-open="start"]')).toHaveCount(1);
    await expect(page.locator("[data-away-line]")).toHaveCount(0);
    await expect(summary.locator(".away-count-label")).toHaveText(["Need you", "Decisions", "Lanes", "Failed", "Checks", "Sent while away"]);
    await expect(summary.locator(".away-count.attn .away-count-value")).toHaveText("2");
    const scopeNote = summary.locator(".away-count").filter({ hasText: "Need you" }).locator("button.note");
    await scopeNote.focus();
    await page.keyboard.press("Enter");
    await expect(summary.locator(`#${await scopeNote.getAttribute("popovertarget")}`)).toBeVisible();
    await expect(summary.locator(`#${await scopeNote.getAttribute("popovertarget")}`)).toHaveText(/Only loops in this away scope/);
    await page.keyboard.press("Enter");
    await expect(summary.locator(`#${await scopeNote.getAttribute("popovertarget")}`)).toBeHidden();
    await expect(summary.locator(".away-count").filter({ hasText: "Checks" }).locator("a")).toHaveCount(0);
    await expect(summary.locator(".away-count").filter({ hasText: "Sent while away" }).locator(".away-count-value")).toHaveText("9");
    for (const href of await summary.locator(".away-count a").evaluateAll((as) => as.map((a) => a.getAttribute("href")))) {
      await expect(summary.locator(href)).toHaveCount(1);
    }
    await expect(summary.locator("#away-decided-h")).toHaveText("Decisions recorded");
    await expect(summary.locator("#away-needs .away-row-main")).toHaveText(["example-api", "1 approval waiting"]);
    await expect(summary.locator("#away-needs a")).toHaveText(["Open loop", "Open To review"]);
    await expect(summary.locator("#away-sends .away-row-meta")).toHaveText(["9 sent while away · 47 of 120 used"]);
    await expect(summary.locator("#away-lanes .away-row-meta")).toHaveText([/^Ended without a handoff · ended \d{2}:\d{2}$/, /^Finished · complete · finished \d{2}:\d{2}$/]);
    for (const meta of await summary.locator(".away-row-meta").allTextContents()) {
      expect(meta, "no 12-hour clock").not.toMatch(/\b(AM|PM|am|pm)\b/);
    }
    await expect(page.locator(".away-window")).toHaveText(/\d{2}:\d{2} → \d{2}:\d{2}/);
    await expect(summary.locator("#away-failed")).toContainText("Ended without a handoff");
    for (const t of await summary.locator("#away-failed .away-row-text").evaluateAll((ns) => ns.map((n) => n.innerText))) expect(t).not.toContain("no_handoff");
    for (const t of await summary.locator("#away-lanes .away-row-text").evaluateAll((ns) => ns.map((n) => n.innerText))) expect(t).not.toContain("no_handoff");
    await expect(summary.locator("#away-holds")).toContainText("Waiting for you");
    for (const t of await summary.locator("#away-holds .away-row-text").evaluateAll((ns) => ns.map((n) => n.innerText))) expect(t).not.toContain("await");
    const codeNote = summary.locator("#away-failed .away-row-meta-line button.note").first();
    await codeNote.focus();
    await page.keyboard.press("Space");
    const codePop = summary.locator(`#${await codeNote.getAttribute("popovertarget")}`);
    await expect(codePop).toBeVisible();
    await expect(codePop).toHaveText("Recorded as no_handoff");
    await page.keyboard.press("Space");
    await expect(codePop).toBeHidden();
    await expect(summary.locator(".away-foot")).toContainText("Built from records only");
    await expect(page.locator("#away-summary-back")).toBeHidden();
    await expect(summary.locator(".away-actions")).toBeInViewport();
    await noViolations(page, "#away-summary");
    await shoot(page, testInfo, `away-back-${scheme}`);
  });

  test(`away: all clear when nothing needs you (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away-clear");
    await page.locator("[data-away-line] [data-away-back]").click();
    const summary = page.locator("#away-summary");
    await expect(page.locator("#away-summary-title")).toHaveText("All clear");
    await expect(summary.locator(".away-clear")).toContainText("Nothing needs you");
    await expect(summary.locator("#away-needs")).toHaveCount(0);
    await noViolations(page, "#away-summary");
    await shoot(page, testInfo, `away-clear-${scheme}`);
    await page.keyboard.press("Escape");
    await page.waitForLoadState("load");
    await expect(slot(page, testInfo).locator('[data-away-open="start"]')).toBeVisible();
  });
}

test("away: so far while away offers I'm back, and Pause all opens its review", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "away");
  await slot(page, testInfo).locator(".away-indicator").click();
  await expect(page.locator("#away-summary-title")).toHaveText("So far");
  await expect(page.locator("#away-summary-back")).toBeVisible();
  await expect(page.locator(".away-notice")).toHaveCount(0);
  await expect(page.locator("#away-needs .away-row-meta").first()).toHaveText("Held after a refusal");
  const refusedNote = page.locator("#away-needs .away-row-meta-line button.note").first();
  await refusedNote.click();
  await expect(page.locator(`#${await refusedNote.getAttribute("popovertarget")}`)).toHaveText("Recorded as refused");
  await shoot(page, testInfo, "away-note-open");
  await refusedNote.click();
  await expect(page.locator("#away-lanes .away-row-meta")).toHaveText([/^Running · started \d{2}:\d{2}$/]);
  await expect(page.locator("[data-away-pause-all]")).toBeInViewport();
  await page.locator("[data-away-pause-all]").click();
  await expect(page.locator("#review")).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("all loops");
});

test("away: a session that is not a person's cannot start it", async ({ page, request }, testInfo) => {
  await open(page, request, "light");
  await request.post("/fixture/person?value=false");
  await slot(page, testInfo).locator('[data-away-open="start"]').click();
  await expect(page.locator("#away-start-error")).toContainText("your own Studio session");
  await expect(page.locator("#away-start-go")).toBeDisabled();
});

for (const scheme of ["light", "dark"]) {
  test(`away: a start no channel took says so on the line and in the summary, refusals first (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away-unnoticed");
    await expect(page.locator("[data-away-line] .away-unnoticed")).toHaveText("No channel took the start notice");
    await slot(page, testInfo).locator(".away-indicator").click();
    await expect(page.locator("#away-summary .away-notice")).toHaveText("No channel took the start notice");
    await expect(page.locator("#away-needs .away-row-meta").first()).toHaveText("Held after a refusal");
    await noViolations(page, "#away-summary");
    await shoot(page, testInfo, `away-unnoticed-${scheme}`);
  });
}

test("away: Copy as text copies exactly what the summary shows", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.name === "phone", "Last away is in the sidebar");
  await open(page, request, "light", "back");
  await page.evaluate(() => {
    window.__copied = null;
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async (t) => (window.__copied = t) } });
  });
  await slot(page, testInfo).locator('[data-away-open="summary"]').click();
  const summary = page.locator("#away-summary");
  await expect(summary.locator("#away-needs")).toBeVisible();
  await page.locator("#away-copy").click();
  await expect.poll(() => page.evaluate(() => window.__copied)).not.toBeNull();
  const copied = (await page.evaluate(() => window.__copied)).split("\n").filter((l) => l !== "");
  const shown = await summary.evaluate((dialog) => {
    const t = (n) => n.textContent.trim();
    const lines = [t(dialog.querySelector("#away-summary-title"))];
    const body = dialog.querySelector("#away-summary-body");
    for (const node of body.children) {
      if (node.matches(".away-counts")) {
        for (const c of node.querySelectorAll(".away-count")) lines.push(`${t(c.querySelector(".away-count-label"))}: ${t(c.querySelector(".away-count-value"))}`);
      } else if (node.matches("section")) {
        lines.push(t(node.querySelector("h3")));
        for (const row of node.querySelectorAll(".away-row-item")) {
          const main = t(row.querySelector(".away-row-main"));
          const meta = row.querySelector(".away-row-meta");
          lines.push(meta ? `${main} — ${t(meta)}` : main);
        }
      } else {
        lines.push(t(node));
      }
    }
    return lines;
  });
  expect(copied).toEqual(shown);
  for (const section of ["Needs you", "Decisions recorded", "Failed", "Lanes", "Holds and controls", "Sends"]) {
    expect(copied).toContain(section);
  }
});

test("away: the page does not scroll sideways at 360 px while away or after", async ({ page, request }) => {
  for (const state of ["none", "away", "back"]) {
    await page.setViewportSize({ width: 360, height: 800 });
    await open(page, request, "light", state);
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(overflow, `${state} at 360px`).toBeLessThanOrEqual(0);
  }
});
