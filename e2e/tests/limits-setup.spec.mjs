import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { useFont } from "./fonts.mjs";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const conv = "0123456789abcdef";
const said =
  "hey if our active coordinators (make sure to clarify which ones) hit usage limits on claude fable 5.2 go to opus 5.6 med if claude usage is hit go to codex 6.3 astra med on coordinators and lanes";
const vague = "if example billing hits its limit go to opus med, then codex 6.3 astra med";
const lanesStay = "Lanes stay on their own model at this step for now.";
const steps = [
  { provider: "claude-code", providerName: "Claude Code", model: "claude-opus-5-6", modelName: "Opus 5.6", effort: "medium", lanes: { text: lanesStay } },
  { provider: "codex", providerName: "Codex", model: "gpt-6.3-astra", modelName: "GPT-6.3-Astra", effort: "medium", kind: "new_conversation" },
];
const setup = {
  kind: "fallbacks",
  pick: [
    { key: "k-api", title: "Example API · Coordinator", text: "Working on Fable 5.2", ticked: true, can: true },
    { key: "k-billing", title: "Example billing · Coordinator", text: "Working on Fable 5.2. No fallbacks.", ticked: true, can: true },
    { key: "k-docs", title: "Example docs · Coordinator", text: "Working on Fable 5.2", ticked: true, can: true },
    { key: "k-mobile", title: "Example mobile · Coordinator", text: "Idle, already on Opus 5.6", ticked: true, can: true },
    { key: "k-site", title: "Example-site · Coordinator", text: "On hold since 29 Dec. Won't move until you resume it.", ticked: false, can: true },
    { key: "k-watched", title: "Example editor · Coordinator", text: "Looptender can see this session but cannot move it.", ticked: false, can: false },
  ],
  steps,
  note: "If all of Claude is used up, it goes straight to Codex.",
};
const question = {
  lead: "2 models fit “opus”.",
  text: "Which Opus?",
  choices: [
    { label: "Opus 5.6", note: "claude-opus-5-6", say: "Opus 5.6" },
    { label: "Opus 5.5", note: "claude-opus-5-5", say: "Opus 5.5" },
  ],
};
const ready = { text: "This is what I understood.", setup };
const which = { text: "Two models fit.", setup: { kind: "fallbacks", pick: [], steps: [], question } };
const understood = (text) => (/opus 5\.\d/i.test(text) ? ready : which);

async function openAsk(page, request, testInfo, { value = "fable", person = true, changes = "all", sentence = said, answer = understood, models = ["claude-haiku-5-5"] } = {}) {
  await request.post("/fixture/reset");
  await request.post(`/fixture/limits-plan?value=${value}`);
  const exchanges = [];
  const asked = [];
  await page.route(/\/api\/v2\/$/, async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), person, changes, ask: { state: "ready", route: "Haiku 5.5 · Example B" } } });
  });
  await page.route(/\/api\/v2\/ask\/settings$/, (route) =>
    route.fulfill({
      json: {
        config: { version: 1, routes: models.map((model) => ({ account: "acct-b", model, effort: "low" })), caps: { toolCalls: 8, seconds: 120, perDay: 60 }, retention: { days: 30, conversations: 500, dontKeep: false } },
        choices: [{ account: "acct-b", label: "Example B", provider: "claude-code", supported: true, models }],
        status: {},
      },
    }),
  );
  await page.route(/\/api\/v2\/ask$/, (route) => {
    if (route.request().method() !== "POST") return route.fulfill({ json: { state: "ready", byAccount: [], today: asked.length, perDay: 60 } });
    const { question: text } = route.request().postDataJSON();
    const reply = answer(text);
    asked.push(text);
    exchanges.push({
      id: `ex-${asked.length}`,
      question: text,
      outcome: "answered",
      routeIndex: 0,
      route: { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" },
      answer: { parts: [{ t: reply.text }], sources: [{ call: "call_1", label: "limit plan", readAt: "2026-12-07T09:00:00Z" }], setup: reply.setup },
    });
    return route.fulfill({ status: 202, json: { conversation: conv, exchange: `ex-${asked.length}` } });
  });
  await page.route(new RegExp(`/api/v2/ask/${conv}/events$`), (route) =>
    route.fulfill({ headers: { "Content-Type": "text/event-stream" }, body: `event: conversation\ndata: ${JSON.stringify({ id: conv, exchanges })}\n\n` }),
  );
  await page.goto("/s/dev/studio/routes");
  if (testInfo.project.name.startsWith("phone")) await page.locator(".nav-more").click();
  await page.locator(".side-nav a.nav-ask").click();
  await expect(page.locator("#ask-input")).toBeEnabled();
  await page.locator("#ask-input").fill(sentence);
  await page.locator("#ask-send").click();
  return asked;
}

const card = (page, id = "ex-1") => page.locator(`[data-ask-setup="${id}"]`);
const dialog = (page) => page.locator("#lp-review");

async function noViolations(page, scope) {
  const { violations } = await new AxeBuilder({ page }).include(scope).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

for (const scheme of ["light", "dark"]) {
  test(`Ask's answer names the coordinators and opens one review that saves and checks, in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const posts = [];
    page.on("request", (r) => {
      if (r.method() === "POST" && r.url().includes("/limits/")) posts.push(r.url().split("/limits/")[1]);
    });
    await openAsk(page, request, testInfo);
    const answer = card(page);
    await expect(answer.locator(".lp-picks input:checked")).toHaveCount(4);
    await expect(answer.getByRole("checkbox", { name: /Example-site/ })).not.toBeChecked();
    await expect(answer.getByRole("checkbox", { name: /Example editor/ })).toBeDisabled();
    await expect(answer.locator(".lp-steps li > span")).toHaveText(["Opus 5.6 medium", "GPT-6.3-Astra medium"]);
    await expect(answer).toContainText("When a limit hits, they go to");
    await expect(answer.locator(".lp-steps li").first()).toContainText(lanesStay);
    await expect(answer).not.toContainText("Which Opus?");
    await expect(answer.locator(".lp-basis")).toHaveText(/The check at the limit decides/);
    await noViolations(page, "#ask");
    await shoot(page, testInfo, `setup-ask-${scheme}`);
    expect(posts).toEqual([]);

    await answer.getByRole("button", { name: "Review" }).click();
    const review = dialog(page);
    await expect(review.locator(".lp-lead")).toContainText("Opus 5.6 medium, then Codex GPT-6.3-Astra medium");
    await expect(review.locator(".lp-each li")).toHaveCount(4);
    await expect(review.locator(".lp-lead")).toContainText("When a limit hits, coordinators go to");
    await expect(review.locator(".lp-lanes")).toHaveText(["Step 1: lanes stay on their own model at this step for now.", "Step 2: lanes go to it too."]);
    await expect(review.locator(".lp-each li").filter({ hasText: "Example mobile" })).toContainText("Had Sonnet 5.5 medium, then Sonnet 5.5 low, then Haiku 5.5, then Codex GPT-5.3-Codex high. Already on Opus 5.6, so next is Codex.");
    await expect(review.locator(".lp-each li").filter({ hasText: "Example billing" })).toContainText("Had no fallbacks");
    await expect(review.locator(".lp-allow")).toContainText("Starts new conversations on Codex.");
    await expect(review.locator(".lp-allow")).toContainText("Full permission stays for Example API, Example billing and Example mobile: any file, any command, without asking.");
    await expect(review.locator(".lp-allow")).not.toContainText("more than now");
    await expect(review.getByRole("checkbox")).toHaveCount(0);
    await expect(review).not.toContainText("default list");
    await expect(review.locator(".btn.primary")).toHaveCount(1);
    await noViolations(page, "#lp-review");
    await shoot(page, testInfo, `setup-review-${scheme}`);
    expect(posts).toEqual(["prepare"]);

    await review.getByRole("button", { name: "Save for 4 coordinators" }).click();
    await expect(review.getByRole("heading")).toHaveText("Saved");
    await expect(review).toContainText("Each coordinator checks its own steps: 7 small real requests in all.");
    await noViolations(page, "#lp-review");
    await shoot(page, testInfo, `setup-saved-${scheme}`);
    expect(posts).toEqual(["prepare", "confirm"]);

    await review.getByRole("button", { name: "Check now" }).click();
    await expect(review.getByRole("heading")).toHaveText("Ready");
    await review.getByRole("button", { name: "Done" }).click();
    await expect(review).toBeHidden();
    await expect(answer.locator(".lp-done")).toHaveText("Saved for 4 coordinators.");
    await expect(page.locator('[data-limit-loop="k-docs"] .chip')).toHaveText("Ready");
    expect(posts).toEqual(["prepare", "confirm", "check/prepare", "check/confirm"]);
  });
}

test("the person's ticks decide who is in the review, and none means no review", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  const answer = card(page);
  await answer.getByRole("checkbox", { name: /Example docs/ }).uncheck();
  await answer.getByRole("checkbox", { name: /Example-site/ }).check();
  await answer.getByRole("button", { name: "Review" }).click();
  await expect(dialog(page).locator(".lp-each b")).toHaveText(["Example API · Coordinator", "Example billing · Coordinator", "Example mobile · Coordinator", "Example-site · Coordinator"]);
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toBeHidden();
  for (const name of [/Example API/, /Example billing/, /Example mobile/, /Example-site/]) await answer.getByRole("checkbox", { name }).uncheck();
  await expect(answer.getByRole("button", { name: "Review" })).toBeDisabled();
});

test("with an older core the answer says nothing in place of the line on what is known now", async ({ page, request }, testInfo) => {
  await page.route("**/api/v2/limits/plan*", async (route) => {
    const answer = await route.fetch();
    const doc = await answer.json();
    delete doc.basis;
    await route.fulfill({ response: answer, json: doc });
  });
  await openAsk(page, request, testInfo);
  await expect(card(page).getByRole("button", { name: "Review" })).toBeVisible();
  await expect(page.locator("[data-limits] .lp-row").first()).toBeAttached();
  await expect(card(page).locator(".lp-basis")).toBeHidden();
  await expect(card(page)).not.toContainText("undefined");
});

test("the answer lists every coordinator the view behind it shows", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await expect(card(page)).toBeVisible();
  const shown = await page.locator("[data-limits] > .lp-box .lp-row h3").allTextContents();
  expect(shown.length).toBe(6);
  expect(shown).toContain("Example docs");
  const listed = card(page).locator(".lp-picks label > span > span");
  await expect.poll(async () => (await listed.allTextContents()).sort()).toEqual([...shown].sort());
  for (const p of setup.pick) await expect(card(page).locator(".lp-picks li").filter({ hasText: p.title.replace(" · Coordinator", "") })).toContainText(p.text);
});

test("a sentence that names one model gets no question, and one that fits two gets the real choices", async ({ page, request }, testInfo) => {
  const asked = await openAsk(page, request, testInfo, { sentence: vague });
  const first = card(page);
  await expect(first.getByRole("heading")).toHaveText("Which Opus?");
  await expect(first).toContainText("2 models fit “opus”.");
  await expect(first.getByRole("button", { name: "Review" })).toHaveCount(0);
  await noViolations(page, "#ask");
  await shoot(page, testInfo, "setup-which");
  await first.getByRole("button", { name: /Opus 5.6/ }).click();
  await expect(card(page, "ex-2").getByRole("button", { name: "Review" })).toBeEnabled();
  await expect(card(page, "ex-2")).not.toContainText("Which Opus?");
  expect(asked).toEqual([vague, "Opus 5.6"]);
  await expect(first.getByRole("button", { name: /Opus 5.5/ })).toBeDisabled();
});

test("full permission is new for a coordinator only when the person asked for it", async ({ page, request }, testInfo) => {
  const asked = { ...setup, steps: [steps[0], { ...steps[1], permission: "full" }] };
  await openAsk(page, request, testInfo, { answer: () => ({ text: "This is what I understood.", setup: asked }) });
  await card(page).getByRole("button", { name: "Review" }).click();
  await expect(dialog(page).locator(".lp-allow p")).toHaveText([
    /^Starts new conversations on Codex\./,
    "Full permission stays for Example API, Example billing and Example mobile: any file, any command, without asking.",
    "Full permission, more than now, for Example docs: any file, any command, without asking.",
  ]);
});

test("only the fields the core knows are sent, and a missing permission stays missing", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await card(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON().steps).toEqual([
    { provider: "claude-code", model: "claude-opus-5-6", effort: "medium" },
    { provider: "codex", model: "gpt-6.3-astra", effort: "medium", kind: "new_conversation" },
  ]);
});

test("the number of requests is the core's, not a count of steps", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await page.route(/\/limits\/confirm$/, async (route) => {
    const response = await route.fetch();
    const done = await response.json();
    await route.fulfill({ response, json: { ...done, check: { ...done.check, requests: 11, text: "This sends 11 small real requests." } } });
  });
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(dialog(page)).toContainText("This sends 11 small real requests.");
  await expect(dialog(page)).not.toContainText(/\b[27] small/);
});

test("lanes are said to go along when no step keeps them apart", async ({ page, request }, testInfo) => {
  const together = { ...setup, steps: [steps[1]] };
  await openAsk(page, request, testInfo, { answer: () => ({ text: "This is what I understood.", setup: together }) });
  await expect(card(page)).toContainText("When a limit hits, they and their lanes go to");
  await card(page).getByRole("button", { name: "Review" }).click();
  await expect(dialog(page).locator(".lp-lanes")).toHaveText("Step 1: lanes go to it too.");
});

test("ticking the box prepares the review again and keeps the focus", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await card(page).getByRole("checkbox", { name: /Example docs/ }).uncheck();
  await card(page).getByRole("button", { name: "Review" }).click();
  const box = dialog(page).getByRole("checkbox", { name: /Use this for new coordinators too/ });
  await expect(box).not.toBeChecked();
  await expect(dialog(page).locator(".lp-new")).toContainText("Example-site also follows");
  await expect(dialog(page).locator(".lp-each")).not.toContainText("Example-site");
  const again = page.waitForRequest((r) => r.url().endsWith("/limits/prepare") && r.postDataJSON().default === true);
  await box.check();
  await again;
  await expect(box).toBeChecked();
  await expect(box).toBeFocused();
  await expect(dialog(page).locator(".lp-each li").filter({ hasText: "Example-site" })).toContainText("Had Codex GPT-5.3-Codex high, then Sonnet 5.5 medium.");
});

test("a question about new coordinators only saves the default list with nobody ticked", async ({ page, request }, testInfo) => {
  const nobody = { ...setup, default: true, pick: setup.pick.map((p) => ({ ...p, ticked: false })) };
  await openAsk(page, request, testInfo, { answer: () => ({ text: "This is what I understood.", setup: nobody }) });
  await expect(card(page)).toContainText("When a limit hits, new coordinators go to");
  await expect(card(page).locator(".lp-picks input:checked")).toHaveCount(0);
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await card(page).getByRole("button", { name: "Review" }).click();
  const body = (await sent).postDataJSON();
  expect([body.loops, body.default]).toEqual([[], true]);
  await expect(dialog(page)).toContainText("Example API and Example-site follow this list.");
  await expect(dialog(page).getByRole("checkbox")).toHaveCount(0);
  await dialog(page).getByRole("button", { name: "Save default list" }).click();
  await expect(dialog(page).getByRole("heading")).toHaveText("Saved");
  await dialog(page).getByRole("button", { name: "Done" }).click();
  await expect(card(page).locator(".lp-done")).toHaveText("Default list saved.");
});

test("a default list that cannot take the steps is not offered, and nothing is said about it", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await request.post("/fixture/limits-setup?value=default-refused");
  await card(page).getByRole("button", { name: "Review" }).click();
  await expect(dialog(page)).not.toContainText("default list");
  await expect(dialog(page).getByRole("checkbox")).toHaveCount(0);
  await expect(dialog(page).getByRole("button", { name: "Save for 4 coordinators" })).toBeEnabled();
});

test("what is said only about one coordinator is never dropped, and an unchanged one says so", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await page.route(/\/limits\/prepare$/, async (route) => {
    const response = await route.fetch();
    const answer = await response.json();
    const own = " It gets a list of its own, so changes to the default list no longer reach it.";
    answer.preview.lead = undefined;
    answer.preview.loops[0].text += own;
    answer.preview.loops[1].change = "same";
    await route.fulfill({ response, json: answer });
  });
  await card(page).getByRole("button", { name: "Review" }).click();
  const rows = dialog(page).locator(".lp-each li");
  await expect(rows.nth(0)).toContainText("Before: Codex GPT-5.3-Codex high, then Sonnet 5.5 medium");
  await expect(rows.nth(0)).toContainText("After: Opus 5.6 medium, then Codex GPT-6.3-Astra medium");
  await expect(rows.nth(0)).toContainText("It gets a list of its own, so changes to the default list no longer reach it.");
  await expect(rows.nth(0)).not.toContainText("Had Codex");
  await expect(rows.nth(1)).toContainText("No change.");
});

test("a busy list can be reviewed again", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await request.post("/fixture/limits-setup?value=busy");
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("Nothing was changed; try again in a moment.");
  await dialog(page).getByRole("button", { name: "Try again" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(dialog(page).getByRole("heading")).toHaveText("Saved");
});

test("a refused or unknown result is named and never sent again", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await request.post("/fixture/limits-setup?value=unknown");
  let confirms = 0;
  page.on("request", (r) => {
    if (r.url().endsWith("/limits/confirm")) confirms += 1;
  });
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(dialog(page).getByRole("heading")).toHaveText("Some were not saved");
  await expect(dialog(page)).toContainText("cannot tell whether this was saved");
  await dialog(page).getByRole("button", { name: "Done" }).click();
  await request.post("/fixture/limits-setup?value=refused");
  await card(page).getByRole("button", { name: "Review" }).click();
  await expect(dialog(page)).toContainText("Will not change. It is archived");
  await dialog(page).getByRole("button", { name: "Back" }).click();
  expect(confirms).toBe(1);
});

test("a list that changed since the review is shown again before anything is saved", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await request.post("/fixture/limits-setup?value=changed");
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(dialog(page)).toContainText("Something changed since you reviewed this. Nothing was saved; this is the new review.");
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(dialog(page).getByRole("heading")).toHaveText("Saved");
});

test("pressing Save twice sends it once", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  let confirms = 0;
  let release;
  const held = new Promise((resolve) => (release = resolve));
  await page.route(/\/limits\/confirm$/, async (route) => {
    confirms += 1;
    await held;
    await route.continue();
  });
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).evaluate((button) => {
    button.click();
    button.click();
  });
  await expect(dialog(page).getByRole("button", { name: "Saving…" })).toBeDisabled();
  await expect(dialog(page).getByRole("button", { name: "Back" })).toBeDisabled();
  await dialog(page).getByRole("button", { name: "Saving…" }).evaluate((button) => button.click());
  await expect.poll(() => confirms).toBe(1);
  release();
  await expect(dialog(page).getByRole("heading")).toHaveText("Saved");
  expect(confirms).toBe(1);
});

test("a server error after Save is not called unchanged", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await page.route(/\/limits\/confirm$/, (route) => route.fulfill({ status: 502, json: { error: "The answer was lost." } }));
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("it is not known what was saved");
  await expect(dialog(page)).not.toContainText("Nothing was");
  await expect(dialog(page).getByRole("button")).toHaveText(["Back"]);
});

test("an older review that answers late does not replace the newer one", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await card(page).getByRole("checkbox", { name: /Example docs/ }).uncheck();
  await card(page).getByRole("button", { name: "Review" }).click();
  const box = dialog(page).getByRole("checkbox", { name: /Use this for new coordinators too/ });
  await expect(box).not.toBeChecked();
  let release;
  const held = new Promise((resolve) => (release = resolve));
  await page.route(/\/limits\/prepare$/, async (route) => {
    if (route.request().postDataJSON().default) await held;
    await route.continue();
  });
  const slow = page.waitForRequest((r) => r.url().endsWith("/limits/prepare") && r.postDataJSON().default);
  await box.check();
  await slow;
  const saved = page.waitForRequest(/\/limits\/confirm$/);
  const quick = page.waitForResponse((r) => r.url().endsWith("/limits/prepare") && !r.request().postDataJSON().default);
  await box.uncheck();
  const { confirmation } = await (await quick).json();
  await expect(dialog(page).getByRole("button", { name: /^Save for/ })).toBeEnabled();
  const late = page.waitForResponse((r) => r.url().endsWith("/limits/prepare") && r.request().postDataJSON().default);
  release();
  await (await late).finished();
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => setTimeout(resolve, 50))));
  await expect(box).not.toBeChecked();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  expect((await saved).postDataJSON().confirmation).toBe(confirmation);
});

test("Check now asks again when the number of requests is not the one shown", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  let confirms = 0;
  page.on("request", (r) => {
    if (r.url().endsWith("/limits/check/confirm")) confirms += 1;
  });
  await page.route(/\/limits\/check\/prepare$/, async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: { ...(await answer.json()), requests: 99, text: "Sends 99 small real requests, one for each step." } });
  });
  await dialog(page).getByRole("button", { name: "Check now" }).click();
  await expect(dialog(page)).toContainText("What would be checked changed. Nothing was sent.");
  await expect(dialog(page)).toContainText("Sends 99 small real requests");
  expect(confirms).toBe(0);
  await page.route(/\/limits\/check\/confirm$/, (route) => route.fulfill({ status: 409, json: { error: "The steps changed.", code: "changed" } }), { times: 1 });
  await dialog(page).getByRole("button", { name: "Check now" }).click();
  await expect(dialog(page)).toContainText("What would be checked changed. Nothing was sent.");
  await dialog(page).getByRole("button", { name: "Check now" }).click();
  await expect(dialog(page).getByRole("heading")).toHaveText("Ready");
  expect(confirms).toBe(2);
});

test("the core's sentence for each change is shown once, also for the same steps", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await page.route(/\/limits\/prepare$/, async (route) => {
    const answer = await route.fetch();
    const data = await answer.json();
    const [first, second] = data.preview.loops;
    Object.assign(first, { before: first.after, text: `Had ${first.after}.`, changes: ["Step 1 goes to claude-b. It was on claude-a.", "Step 2 edits files only. It had full permission."] });
    second.changes = ["Step 1 moves on early, at 70% used."];
    await route.fulfill({ response: answer, json: data });
  });
  await card(page).getByRole("button", { name: "Review" }).click();
  const rows = dialog(page).locator(".lp-each li > span");
  await expect(rows.nth(0)).toHaveText("Same steps. Step 1 goes to claude-b. It was on claude-a. Step 2 edits files only. It had full permission. Goes back to Fable 5.2 medium by itself once its limit has reset.");
  await expect(rows.nth(1)).toContainText("Step 1 moves on early, at 70% used.");
});

test("a change of one step is said in words and sent as Ask gave it, and a follow-up keeps the ticks", async ({ page, request }, testInfo) => {
  const change = { op: "add_last", steps: [{ provider: "claude-code", model: "claude-haiku-5-5", effort: "low" }] };
  const pick = setup.pick.map((p) => ({ ...p, after: "Codex GPT-5.3-Codex high, then Haiku 5.5 low" }));
  await openAsk(page, request, testInfo, { answer: () => ({ text: "This is what I understood.", setup: { kind: "fallbacks", op: "add_last", pick, steps: [], change, goBack: "automatic", changeText: "Adds Haiku 5.5 low as the last step." } }) });
  await expect(card(page)).toContainText("Adds Haiku 5.5 low as the last step.");
  await expect(card(page)).toContainText("Would have Codex GPT-5.3-Codex high, then Haiku 5.5 low.");
  await noViolations(page, "#ask");
  await shoot(page, testInfo, "setup-one-step");
  for (const p of setup.pick.filter((q) => q.ticked && q.key !== "k-docs")) await card(page).getByRole("checkbox", { name: new RegExp(p.title.split(" ·")[0]) }).uncheck();
  await page.route(/\/limits\/prepare$/, (route) =>
    route.fulfill({ json: { schemaVersion: 1, preview: { loops: [{ key: "k-docs", title: "Example docs · Coordinator", change: "changed", before: "Codex GPT-5.3-Codex high", after: "Codex GPT-5.3-Codex high, then Haiku 5.5 low", text: "Had Codex GPT-5.3-Codex high.", changes: [] }], allows: [], can: true }, confirmation: "limits-1" } }),
  );
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await card(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON()).toEqual({ loops: ["k-docs"], change, goBack: "automatic" });
  await expect(dialog(page)).toContainText("After: Codex GPT-5.3-Codex high, then Haiku 5.5 low");
  await dialog(page).getByRole("button", { name: "Back" }).click();
  const next = page.waitForRequest((r) => r.method() === "POST" && r.url().endsWith("/api/v2/ask"));
  await page.locator("#ask-input").fill("make it haiku high");
  await page.locator("#ask-send").click();
  expect((await next).postDataJSON().ticked).toEqual(["k-docs"]);
});

test("what Ask guessed is marked where it stands, and its note says it in words", async ({ page, request }, testInfo) => {
  const note = "I took “the docs one” as Example docs. I chose medium effort, because you named none.";
  const guesses = (id) => card(page, id).locator(".lp-guess");
  let guessed = ["coordinator", "effort", "lanes"];
  await openAsk(page, request, testInfo, { answer: () => ({ text: "This is what I understood.", setup: { ...setup, note, guessed } }) });
  await expect(guesses("ex-1")).toHaveText(["A guess: who is meant.", "A guess: the effort and the lanes."]);
  await expect(card(page)).toContainText(note);
  await noViolations(page, "#ask");
  await shoot(page, testInfo, "setup-guessed");
  guessed = ["op", "effort"];
  await page.locator("#ask-input").fill("again");
  await page.locator("#ask-send").click();
  await expect(guesses("ex-2")).toHaveText(["A guess: what to change and the effort."]);
  guessed = undefined;
  await page.locator("#ask-input").fill("once more");
  await page.locator("#ask-send").click();
  await expect(card(page, "ex-3")).toBeVisible();
  await expect(guesses("ex-3")).toHaveCount(0);
});

test("a default list refused beside coordinators is said, and they can still be saved", async ({ page, request }, testInfo) => {
  const text = "It would not be saved, because Example API would get these steps too and cannot get a list of its own now. Leave it out here if it should follow the default list.";
  await openAsk(page, request, testInfo);
  let first;
  await page.route(/\/limits\/prepare$/, async (route) => {
    const asked = route.request().postDataJSON().default;
    if (!first) first = await (await route.fetch()).json();
    const standard = asked ? { change: "refused", text } : { change: "changed", text: "Changes the default list." };
    await route.fulfill({ json: { ...first, preview: { ...first.preview, default: { ...first.preview.default, ...standard } } } });
  });
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("checkbox").check();
  await expect(dialog(page).locator(".lp-new")).toContainText(text);
  await expect(dialog(page).getByRole("checkbox")).toBeChecked();
  await expect(dialog(page).getByRole("button", { name: /^Save for/ })).toBeEnabled();
  await noViolations(page, "#lp-review");
});

test("asking a larger model keeps the ticks", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo, { models: ["claude-haiku-5-5", "claude-sonnet-5-5"] });
  await card(page).getByRole("checkbox", { name: /Example docs/ }).uncheck();
  const next = page.waitForRequest((r) => r.method() === "POST" && r.url().endsWith("/api/v2/ask"));
  await page.locator('[data-larger="ex-1"]').click();
  expect((await next).postDataJSON()).toEqual({ conversation: conv, larger: "ex-1", ticked: ["k-api", "k-billing", "k-mobile"] });
});

test("other loops have a heading of their own, and the same model twice says where each works", async ({ page, request }, testInfo) => {
  const other = { key: "k-batch", title: "Nightly report", text: "Its list has no such step.", ticked: false, can: false, after: "Haiku 5.5", other: true };
  const twice = [
    { provider: "codex", providerName: "Codex", model: "gpt-6.3-astra", modelName: "GPT-6.3-Astra", effort: "medium", kind: "new_conversation" },
    { provider: "codex", providerName: "Codex", model: "gpt-6.3-astra", modelName: "GPT-6.3-Astra", effort: "medium", kind: "headless" },
  ];
  await openAsk(page, request, testInfo, { answer: () => ({ text: "This is what I understood.", setup: { ...setup, default: true, op: "replace", pick: [other, ...setup.pick], steps: twice } }) });
  await expect(card(page).locator(".lp-picks li").nth(-2)).toHaveText("Other loops");
  await expect(card(page).locator(".lp-picks li").last()).toHaveText("Nightly reportIts list has no such step.");
  await expect(card(page).getByRole("checkbox", { name: /Nightly report/ })).toBeDisabled();
  await expect(card(page).locator(".lp-steps li").first()).toContainText("Works in a new conversation");
  await expect(card(page).locator(".lp-steps li").last()).toContainText("Works in a session of its own");
  await noViolations(page, "#ask");
  await shoot(page, testInfo, "setup-other-twice");
  await page.route(/\/limits\/prepare$/, async (route) => {
    const row = (key, title, more) => ({ key, title, change: "changed", before: "No fallbacks", after: "Haiku 5.5", text: "Had no fallbacks.", changes: [], ...more });
    await route.fulfill({ json: { schemaVersion: 1, preview: { lead: "Haiku 5.5", steps: [], loops: [row("k-api", "Example API"), row("k-batch", "Nightly report", { other: true })], allows: [], can: true }, confirmation: "limits-1" } });
  });
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await card(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON().steps.map((s) => s.kind)).toEqual(["new_conversation", "headless"]);
  await expect(dialog(page).locator(".lp-each li")).toHaveText(["Example API · CoordinatorHad no fallbacks.", "Other loops", "Nightly reportHad no fallbacks."]);
  await expect(dialog(page).getByRole("button", { name: "Save for 2 loops" })).toBeEnabled();
  await expect(dialog(page).locator(".lp-lead small")).toHaveText("When a limit hits, loops go to");
  await noViolations(page, "#lp-review");
  await shoot(page, testInfo, "review-other");
});

test("a default list nobody follows says what it had", async ({ page, request }, testInfo) => {
  const nobody = { ...setup, default: true, pick: setup.pick.map((p) => ({ ...p, ticked: false })) };
  await openAsk(page, request, testInfo, { answer: () => ({ text: "This is what I understood.", setup: nobody }) });
  await page.route(/\/limits\/prepare$/, async (route) => {
    const answer = await route.fetch();
    const data = await answer.json();
    Object.assign(data.preview.default, { text: "Changes the default list.", before: "Opus 5.5 high, then Haiku 5.5", followers: [], loops: [] });
    await route.fulfill({ response: answer, json: data });
  });
  await card(page).getByRole("button", { name: "Review" }).click();
  await expect(dialog(page)).toContainText("Changes the default list. Had Opus 5.5 high, then Haiku 5.5.");
});

test("a session with loop controls only can read the answer but gets no Review", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo, { changes: "controls" });
  await expect(card(page).locator(".lp-steps li")).toHaveCount(2);
  await expect(card(page).getByRole("button", { name: "Review" })).toHaveCount(0);
  await expect(card(page).locator(".lp-picks input:enabled")).toHaveCount(0);
  await expect(card(page)).toContainText("This session only allows loop controls: pause, stop and resume. Fallbacks cannot be changed here.");
  await expect(card(page)).not.toContainText("open Studio yourself");
});

test("a lost answer to Save says it is not known and offers no second try", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo);
  await page.route(/\/limits\/confirm$/, (route) => route.abort());
  await card(page).getByRole("button", { name: "Review" }).click();
  await dialog(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("it is not known what was saved");
  await expect(dialog(page).getByRole("button")).toHaveText(["Back"]);
});

test("a session that is not a person's can read the answer but not change anything", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo, { person: false });
  await expect(card(page).getByRole("button", { name: "Review" })).toHaveCount(0);
  await expect(card(page).locator(".lp-picks input:enabled")).toHaveCount(0);
});

test("with no BB loops the answer, the review and the result never mention BB", async ({ page, request }, testInfo) => {
  await openAsk(page, request, testInfo, { value: "headless" });
  await expect(card(page)).not.toContainText("BB");
  await card(page).getByRole("button", { name: "Review" }).click();
  await expect(dialog(page).getByRole("button", { name: /^Save for/ })).toBeEnabled();
  await expect(dialog(page)).not.toContainText("BB");
});

test("the answer and the review fit every width @layout", async ({ page, request }, testInfo) => {
  const wide = JSON.parse(JSON.stringify(setup));
  wide.steps[0].modelName = "";
  wide.steps[0].model = "example-organisation/example-model-with-a-long-name-1";
  await useFont(page, "wide");
  await openAsk(page, request, testInfo, { answer: () => ({ text: "This is what I understood.", setup: wide }) });
  await card(page).getByRole("button", { name: "Review" }).evaluate((button) => button.click());
  await expect(dialog(page).getByRole("button", { name: /^Save for/ })).toBeVisible();
  for (const width of [320, 390, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await expect.poll(() => page.evaluate(() => innerWidth)).toBe(width);
    const out = () => dialog(page).evaluate((root) => {
      const edge = root.getBoundingClientRect();
      return [...root.querySelectorAll("*")].filter((n) => n.getClientRects().length && (n.getBoundingClientRect().right > edge.right + 1 || n.getBoundingClientRect().left < edge.left - 1)).length + (edge.left < 0 || edge.right > innerWidth ? 1 : 0);
    });
    await expect.poll(out, { message: String(width) }).toBe(0);
  }
});

test("Ask sends just the choice after the reset to review", async ({ page, request }, testInfo) => {
  const changeText = "After the reset, each one stays where it moved until a person moves it back.";
  const asked = { kind: "fallbacks", pick: [setup.pick[0]], steps: [], goBack: "person", changeText };
  await openAsk(page, request, testInfo, { sentence: "Have Example API stay there", answer: () => ({ text: "Review this.", setup: asked }) });
  await expect(card(page).getByRole("heading")).toHaveText(changeText);
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await card(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON()).toEqual({ loops: ["k-api"], goBack: "person" });
  await expect(dialog(page)).toContainText("Stays where it moved until a person moves it back.");
});
