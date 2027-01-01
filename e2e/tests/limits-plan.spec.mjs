import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request, value = "", path = "routes") {
  await request.post("/fixture/reset");
  await request.post(`/fixture/limits-plan?value=${value}`);
  await page.goto(`/s/dev/studio/${path}`);
  return page.locator("[data-limits]");
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`), fullPage: true });
}

async function noViolations(page) {
  const { violations } = await new AxeBuilder({ page }).include("[data-limits]").withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

const row = (view, key) => view.locator(`[data-limit-loop="${key}"]`);

test("each coordinator shows what it runs, its steps in order and the one fix, gaps first", async ({ page, request }, testInfo) => {
  const view = await open(page, request);
  await expect(view.locator(".lp-head p")).toHaveText("3 need a fix · 2 ready · 1 won't move");
  const rows = view.locator(":scope > .lp-box .lp-row");
  const steps = (key) => row(view, key).locator(".lp-steps li > span");
  await expect(rows.locator("h3")).toHaveText(["Example docs", "Example billing · Coordinator", "Example API · Coordinator", "Example mobile · Coordinator", "Example-site · Coordinator"]);
  await expect(rows.locator(".chip")).toHaveText(["Not checked", "No fallbacks", "Ready", "Ready", "On hold"]);
  await expect(steps("k-api")).toHaveText(["GPT-5.3-Codex high", "Sonnet 5.5 medium"]);
  await expect(steps("k-mobile")).toHaveText(["Sonnet 5.5 medium", "Sonnet 5.5 low", "Haiku 5.5", "GPT-5.3-Codex high"]);
  await expect(row(view, "k-api").locator(".lp-now")).toContainText("Opus weekly 96% used · resets");
  await expect(row(view, "k-billing").locator(".lp-steps")).toHaveText("Nothing set. It stops and waits.");
  await expect(row(view, "k-site").locator(".lp-steps")).toHaveText("Won't move until you resume it.");
  await expect(row(view, "k-batch").locator(".lp-steps")).toHaveText("Waiting for its limit to reset. No fallbacks.");
  await expect(row(view, "k-batch").locator(".lp-now small")).toContainText("Codex weekly reached · resets");
  await expect(view.locator(".btn:visible")).toHaveText(["Edit fallbacks", "Check now", "Set up", "Set up"]);
  await noViolations(page);
  await shoot(page, testInfo, "limits-gaps");
});

test("unknown usage says so and is never 0%", async ({ page, request }) => {
  const view = await open(page, request);
  await expect(row(view, "k-mobile").locator(".lp-now small")).toHaveText("Usage unknown");
  await expect(view).not.toContainText("0% used");
});

test("a row opens by keyboard, stays open after Refresh and shows the rest", async ({ page, request }, testInfo) => {
  const view = await open(page, request);
  const api = row(view, "k-api");
  const toggle = api.getByRole("button", { name: "Details of Example API · Coordinator" });
  await toggle.focus();
  await page.keyboard.press("Enter");
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(api.locator(".lp-more > dl dt")).toHaveText(["Runs in", "Fallbacks", "Last check", "Claude weekly", "New conversations", "Permission", "Last move"]);
  await expect(api.locator(".lp-more")).toContainText("Full on every step");
  await noViolations(page);
  await shoot(page, testInfo, "limits-open");
  await page.locator("[data-routes-refresh]").click();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
});

test("an opened row says what is missing, and a held one links to Work", async ({ page, request }) => {
  const view = await open(page, request);
  await request.post("/fixture/limits-setup?value=older");
  await page.reload();
  const docs = row(view, "k-docs");
  await docs.locator(".lp-open").click();
  await expect(docs.locator(".lp-more")).toContainText("A check is one small real request.");
  await expect(docs.locator("code")).toHaveText("looptender fallbacks check --loop example-docs");
  await expect(docs.getByRole("button", { name: "Copy command" })).toBeVisible();
  await row(view, "k-site").locator(".lp-open").click();
  await expect(row(view, "k-site").getByRole("link", { name: "Open in Work: Example-site · Coordinator" })).toHaveAttribute("href", "work?loop=k-site");
});

test("with no gaps the count says only ready", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "ready");
  await expect(view.locator(".lp-head p")).toHaveText("2 ready");
  await expect(view.locator(".btn:visible")).toHaveText(["Edit fallbacks"]);
  await shoot(page, testInfo, "limits-ready");
});

test("with no BB loops nothing mentions BB or the same conversation", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "headless");
  await row(view, "k-api").locator(".lp-open").click();
  await expect(row(view, "k-api").locator(".lp-more")).toContainText("Claude Code, headless");
  await expect(row(view, "k-api").locator(".lp-more")).toContainText("A fresh session starts with a brief");
  await expect(view).not.toContainText("BB");
  await expect(view).not.toContainText(/same conversation/i);
  await shoot(page, testInfo, "limits-headless");
});

test("a watched session says it cannot be moved and offers no way to move it here", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "watched");
  const seen = row(view, "k-watched");
  await expect(seen.locator(".lp-steps")).toHaveText("Looptender can see this session but cannot move it.");
  await expect(seen.locator(".chip")).toHaveText("Can't move");
  await seen.locator(".lp-open").click();
  await expect(seen.locator(".lp-more")).toContainText("start it as a loop Looptender runs itself.");
  await shoot(page, testInfo, "limits-watched");
});

test("the core's own example renders every state it can send", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "core");
  await expect(view.locator(".lp-row")).toHaveCount(9);
  await expect(view.locator(".lp-row", { hasText: "example-ember" }).locator(".chip")).toHaveText("On hold");
  await expect(view.locator(".lp-row", { hasText: "example-fjord" }).locator(".chip")).toHaveText("Paused");
  await expect(view.locator(".lp-row", { hasText: "example-juniper" }).locator(".chip")).toHaveText("Can't move");
  await expect(view.locator(".lp-row", { hasText: "example-juniper" }).locator(".lp-now b")).toHaveText("Codex");
  await expect(view.locator(".lp-row", { hasText: "example-delta" }).locator(".lp-now small")).toContainText("limit reached · resets");
  for (const open of await view.locator(".lp-open").all()) await open.click();
  await expect(view).not.toContainText(/undefined|null|NaN|Unknown list|Default model/);
  await noViolations(page);
  await shoot(page, testInfo, "limits-core");
});

test("a reason this Studio has no label for is shown in the core's words", async ({ page, request }) => {
  const view = await open(page, request);
  let code = "not_checking";
  let text = "Not checking since 12:10.";
  await page.route(/\/limits\/plan/, async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    doc.loops.find((loop) => loop.key === "k-api").gaps = [{ code, text, action: { code: "inspect", label: "Start its supervisor again." } }];
    await route.fulfill({ response, json: doc });
  });
  await page.reload();
  await expect(row(view, "k-api").locator(".chip")).toHaveText("Not checking since 12:10");
  text = "Nothing has checked this loop since 12:10, so nothing would move.";
  await page.reload();
  await expect(row(view, "k-api").locator(".chip")).toHaveText("Not checking");
  code = "something_new";
  text = "The supervisor of this loop has not answered since 12:10, so nothing would move.";
  await page.reload();
  await expect(row(view, "k-api").locator(".chip")).toHaveText("Needs a look");
  await row(view, "k-api").locator(".lp-open").click();
  await expect(row(view, "k-api").locator(".lp-more")).toContainText(text);
});

test("a step whose check passed is not called ready when nothing would move", async ({ page, request }) => {
  const view = await open(page, request);
  let outcome = "holds";
  await page.route(/\/limits\/plan/, async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    const loop = doc.loops.find((l) => l.key === "k-api");
    Object.assign(loop, { outcome, gaps: [], subscriptionSwitching: true });
    for (const step of loop.steps) Object.assign(step, { ready: false, reason: { code: "passed", text: "Its check passed, but nothing moves now." } });
    await route.fulfill({ response, json: doc });
  });
  for (const [value, label] of [["holds", "Holds for you"], ["stopped", "Stopped"], ["unknown", "Unknown"], ["waits", "Waits"]]) {
    outcome = value;
    await page.reload();
    await expect(row(view, "k-api").locator(".chip")).toHaveText(label);
  }
  await row(view, "k-api").locator(".lp-open").click();
  await expect(row(view, "k-api").locator(".lp-more")).toContainText("Tried firstAnother Claude subscription with room");
});

test("one line under the list says the check at the limit decides, and an older core shows nothing there", async ({ page, request }) => {
  const view = await open(page, request);
  const basis = view.locator(".lp-basis");
  await expect(basis).toHaveCount(1);
  await expect(basis).toContainText("The check at the limit decides");
  await noViolations(page);
  await page.route("**/api/v2/limits/plan*", async (route) => {
    const answer = await route.fetch();
    const doc = await answer.json();
    delete doc.basis;
    await route.fulfill({ response: answer, json: doc });
  });
  await page.reload();
  await expect(row(view, "k-api")).toBeVisible();
  await expect(basis).toHaveCount(0);
  await expect(view).not.toContainText("undefined");
});

test("a coordinator on its only fallback is not said to have none", async ({ page, request }) => {
  const view = await open(page, request, "last-step");
  await expect(row(view, "k-billing").locator(".lp-steps")).toHaveText("None of its fallbacks can be used.");
  await expect(row(view, "k-billing").locator(".chip")).toHaveText("None usable");
  await expect(row(view, "k-billing")).not.toContainText(/Nothing set|No fallbacks/);
});

test("a later step without a check is named and does not count as needing a fix", async ({ page, request }) => {
  const view = await open(page, request, "later-step");
  await expect(row(view, "k-mobile").locator(".chip")).toHaveText("Ready, step 4 not checked");
  await expect(view.locator(".lp-head p")).toHaveText("3 need a fix · 2 ready · 1 won't move");
  await row(view, "k-mobile").locator(".lp-open").click();
  await expect(row(view, "k-mobile").locator(".lp-more")).toContainText("Step 4 (Codex GPT-5.3-Codex high): it has never been checked");
});

test("a first step without a check is named when the core takes the next one", async ({ page, request }) => {
  const view = await open(page, request, "earlier-step");
  await expect(row(view, "k-mobile").locator(".chip")).toHaveText("Ready, step 1 not checked");
  await expect(view.locator(".lp-head p")).toHaveText("3 need a fix · 2 ready · 1 won't move");
  await expect(row(view, "k-docs").locator(".chip")).toHaveText("Not checked");
  await row(view, "k-mobile").locator(".lp-open").click();
  await expect(row(view, "k-mobile").locator(".lp-more")).toContainText("Step 1 (Claude Code Sonnet 5.5 medium): it has never been checked");
  const plan = await (await request.get("/s/dev/api/v2/limits/plan")).json();
  expect(plan.loops.find((l) => l.key === "k-mobile").summary).toContain("step 1 is skipped (never checked), and Sonnet 5.5 low takes over");
});

test("a loop has the same name as on Work, and the core's when Work has none", async ({ page, request }) => {
  let view = await open(page, request);
  await expect(row(view, "k-docs").locator("h3")).toHaveText("Example docs");
  await expect(row(view, "k-docs").getByRole("button", { name: "Details of Example docs", exact: true })).toBeVisible();
  await expect(row(view, "k-docs").getByRole("button", { name: "Check now: Example docs", exact: true })).toBeVisible();
  await page.goto("/s/dev/studio/work?loop=k-docs");
  await expect(page.locator("#loop-title")).toHaveText("Example docs");
  await page.route("**/studio/loops", (route) => route.fulfill({ status: 500, body: "" }));
  view = await open(page, request);
  await expect(row(view, "k-docs").locator("h3")).toHaveText("Example docs · Coordinator");
});

test("links in an opened row stay whole on a narrow screen @layout", async ({ page, request }) => {
  await page.setViewportSize({ width: 320, height: 800 });
  await page.route("**/limits/plan*", async (route) => {
    const response = await route.fetch();
    const plan = await response.json();
    for (const loop of plan.loops) for (const step of loop.steps) step.lanes.ownModel = true;
    await route.fulfill({ response, json: plan });
  });
  const view = await open(page, request);
  for (const key of ["k-docs", "k-site"]) await row(view, key).locator(".lp-open").click();
  await expect(row(view, "k-docs").locator(".lp-more")).toContainText("Own list, lanes on their own models");
  const lines = await view.locator(".lp-more .lp-link:visible").evaluateAll((links) =>
    links.map((link) => {
      const text = document.createRange();
      text.selectNodeContents(link);
      return `${link.textContent}: ${new Set([...text.getClientRects()].map((r) => Math.round(r.top))).size}`;
    }),
  );
  expect(lines.toSorted()).toEqual(["Check now: 1", "Edit: 1", "Edit: 1", "Open in Work: 1"]);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
});

test("with an older core Work asks for the plan once", async ({ page, request }) => {
  let reads = 0;
  page.on("request", (r) => {
    if (r.url().includes("/limits/plan")) reads++;
  });
  await open(page, request, "older", "work?loop=k-api");
  await expect.poll(() => reads).toBe(1);
  await page.evaluate(async () => {
    for (let i = 0; i < 4; i++) await limitSummarySync();
  });
  expect(reads).toBe(1);
});

test("a loop that only waits, with nothing to fix, is not counted as needing a fix", async ({ page, request }) => {
  await page.route("**/api/v2/limits/plan*", async (route) => {
    const answer = await route.fetch();
    const doc = await answer.json();
    const loop = doc.loops.find((l) => l.key === "k-api");
    loop.outcome = "waits";
    loop.summary = "At a Claude limit: nothing moves at its next check, because a person resumed it after a message that may have been delivered. After that check it can move again.";
    for (const step of loop.steps) step.ready = step.next = false;
    await route.fulfill({ response: answer, json: doc });
  });
  const view = await open(page, request);
  await expect(row(view, "k-api").locator(".chip")).toHaveText("Waits");
  await expect(view.locator(".lp-head p")).toHaveText("3 need a fix · 1 ready · 2 won't move");
});

test("loops that are off or archived are named, so they are not taken for missing", async ({ page, request }) => {
  const view = await open(page, request);
  await expect(view.locator(".lp-hidden")).toHaveText("Not shown: Example old (off), Example past · Coordinator (archived).");
});

test("private identifiers are asked for only when the person turned them on", async ({ page, request }) => {
  const reads = [];
  page.on("request", (r) => {
    if (r.url().includes("/limits/plan")) reads.push(new URL(r.url()).search);
  });
  const view = await open(page, request);
  await expect(row(view, "k-api")).toBeVisible();
  expect(reads).toEqual([""]);
});

test("other loops come after, and open when one of them needs something", async ({ page, request }) => {
  let view = await open(page, request);
  await expect(view.locator(".lp-others")).toHaveAttribute("open", "");
  view = await open(page, request, "many");
  await expect(view.locator(".lp-others > summary")).toHaveText("Other loops (6)");
  await expect(view.locator(".lp-others")).toHaveAttribute("open", "");
  await expect(view.locator(".lp-others .lp-row").first()).toHaveAttribute("data-limit-loop", "k-batch");
  await page.route(/\/limits\/plan/, async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    doc.loops = doc.loops.filter((loop) => loop.key !== "k-batch");
    doc.loops.push({ ...doc.loops.at(-1), key: "k-job-9", title: "Example job 9" });
    await route.fulfill({ response, json: doc });
  });
  await page.reload();
  await expect(view.locator(".lp-others > summary")).toHaveText("Other loops (6)");
  await expect(view.locator(".lp-others")).not.toHaveAttribute("open", "");
});

test("an older core shows no section, a failed read says so, a partial one is marked", async ({ page, request }) => {
  let view = await open(page, request, "older");
  await expect(page.locator("[data-routes-mode-note]")).toBeVisible();
  await expect(view).toBeHidden();
  view = await open(page, request, "failed");
  await expect(view.getByRole("alert")).toContainText("Can't read this.");
  await request.post("/fixture/limits-plan?value=");
  await view.getByRole("link", { name: "Try again" }).click();
  await expect(row(view, "k-api")).toBeVisible();
  await expect(view.getByRole("alert")).toHaveCount(0);
  view = await open(page, request, "partial");
  await expect(view).toContainText("Reading stopped before every coordinator was read.");
});

test("a loop's detail on Work gives the same sentence and links to the view", async ({ page, request }) => {
  await open(page, request, "", "work?loop=k-api");
  const line = page.locator('[data-limit-summary="k-api"]');
  await expect(line).toContainText("At a Claude limit: Codex GPT-5.3-Codex high takes over in a new conversation.");
  await line.getByRole("link", { name: "When a limit hits" }).click();
  await expect(page).toHaveURL(/routes#when-a-limit-hits$/);
});

test("columns line up in every row at every width, with long names @layout", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "long");
  await expect(row(view, "k-long")).toBeVisible();
  for (const width of [320, 390, 768, 1024, 1440]) {
    for (const colorScheme of ["light", "dark"]) {
      await page.emulateMedia({ colorScheme });
      await page.setViewportSize({ width, height: 900 });
      const found = await view.evaluate((root) => {
        const lefts = (q) => new Set([...root.querySelectorAll(q)].filter((n) => n.getClientRects().length).map((n) => Math.round(n.getBoundingClientRect().left))).size;
        const wide = [...root.querySelectorAll("*")].filter((n) => n.getClientRects().length && !n.matches(".visually-hidden") && (n.getBoundingClientRect().right > innerWidth + 1 || n.getBoundingClientRect().left < 0));
        return { columns: [".lp-steps .icon", ".lp-steps small", ".lp-end .chip", ".lp-now", ".lp-open"].map(lefts), wide: wide.length };
      });
      expect(found, `${width} ${colorScheme}`).toEqual({ columns: [1, 1, 1, 1, 1], wide: 0 });
      await shoot(page, testInfo, `limits-long-${width}-${colorScheme}`);
    }
  }
});
