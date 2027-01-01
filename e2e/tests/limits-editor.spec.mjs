import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const wide = [320, 390, 768, 1024, 1440];

async function open(page, request, value = "", setup = "") {
  await request.post("/fixture/reset");
  await request.post(`/fixture/limits-plan?value=${value}`);
  if (setup) await request.post(`/fixture/limits-setup?value=${setup}`);
  await page.goto("/s/dev/studio/routes");
  const view = page.locator("[data-limits]");
  await expect(view.locator(".lp-row").first()).toBeVisible();
  return view;
}

const row = (view, key) => view.locator(`[data-limit-loop="${key}"]`);
const editor = (page) => page.locator("#lp-edit");
const review = (page) => page.locator("#lp-review");
const names = (page) => editor(page).locator(".lp-step b");
const setUp = (view, name) => view.getByRole("button", { name: `Set up: ${name} · Coordinator` });

async function noViolations(page, scope) {
  const bars = (value) => page.evaluate((v) => document.querySelectorAll(".side, .phone-top").forEach((n) => (n.style.visibility = v)), value);
  if (scope === "[data-limits]") await bars("hidden");
  const { violations } = await new AxeBuilder({ page }).include(scope).withTags(wcag).analyze();
  await bars("");
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

test("after a refusal every step offers a permission", async ({ page, request }) => {
  const text = "Step 1, Haiku 5.5: the permission the steps it replaces had could not be read, so choose one for this step.";
  const view = await open(page, request);
  await setUp(view, "Example billing").click();
  await expect(editor(page).locator(".lp-which")).toBeVisible();
  await editor(page).getByRole("button", { name: "Edit: Sonnet 5.5 medium" }).click();
  const permission = editor(page).getByRole("combobox", { name: "Permission", exact: true });
  await expect(permission).toHaveCount(0);
  await page.route(/\/limits\/prepare$/, (route) =>
    route.fulfill({ json: { schemaVersion: 1, preview: { loops: [{ key: "k-billing", title: "Example billing", change: "refused", before: "No fallbacks", after: "", text, changes: [] }], allows: [], can: false } } }),
  );
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page)).toContainText(`Will not change. ${text}`);
  await expect(review(page).getByRole("button", { name: "Nothing to save" })).toBeDisabled();
  await review(page).getByRole("button", { name: "Back" }).click();
  await expect(permission).toBeVisible();
  await permission.selectOption("accept-edits");
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON().steps[1].permission).toBe("accept-edits");
});

for (const scheme of ["light", "dark"]) {
  test(`Set up starts from the default list, and one review saves and checks it, in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const view = await open(page, request);
    await expect(view.locator(".btn.primary")).toHaveCount(1);
    await noViolations(page, "[data-limits]");
    await shoot(page, testInfo, `edit-view-${scheme}`);
    await setUp(view, "Example billing").click();
    await expect(names(page)).toHaveText(["Step 1: GPT-5.3-Codex high", "Step 2: Sonnet 5.5 medium"]);
    await expect(editor(page).locator(".when")).toHaveText(["If the model it runs on is used up", "If Codex is used up too"]);
    await expect(editor(page).locator(".lp-from")).toHaveText("Suggested. Nothing is saved until you review it.");
    await expect(editor(page).getByRole("radio", { name: "Chosen coordinators" })).toBeChecked();
    await expect(editor(page).locator(".lp-who summary")).toHaveText("Example billing");
    await noViolations(page, "#lp-edit");
    await shoot(page, testInfo, `edit-${scheme}`);
    await editor(page).getByRole("button", { name: "Edit: GPT-5.3-Codex high" }).click();
    await expect(editor(page).getByRole("combobox", { name: "Account", exact: true })).toBeFocused();
    await editor(page).getByRole("combobox", { name: "Model", exact: true }).selectOption({ label: "GPT-6.3-Astra" });
    await editor(page).getByRole("combobox", { name: "Effort", exact: true }).selectOption("medium");
    await noViolations(page, "#lp-edit");
    await shoot(page, testInfo, `edit-step-${scheme}`);
    const sent = page.waitForRequest(/\/limits\/prepare$/);
    await editor(page).getByRole("button", { name: "Review" }).click();
    expect((await sent).postDataJSON()).toEqual({
      loops: ["k-billing"],
      default: false,
      steps: [
        { account: "acct-codex-a", provider: "codex", model: "gpt-6.3-astra", effort: "medium" },
        { account: "acct-claude-b", provider: "claude-code", model: "claude-sonnet-5-5", effort: "medium" },
      ],
    });
    await expect(editor(page)).toBeHidden();
    await expect(review(page).locator(".lp-each")).toContainText("Had no fallbacks.");
    await review(page).getByRole("button", { name: "Save for 1 coordinator" }).click();
    await expect(review(page).getByRole("heading")).toHaveText("Saved");
    await review(page).getByRole("button", { name: "Check now" }).click();
    await expect(review(page).getByRole("heading")).toHaveText("Ready");
    await review(page).getByRole("button", { name: "Done" }).click();
    await expect(editor(page)).toBeHidden();
    await expect(row(view, "k-billing").locator(".chip")).toHaveText("Ready");
    await expect(row(view, "k-billing").locator(".lp-steps li > span")).toHaveText(["GPT-6.3-Astra medium", "Sonnet 5.5 medium"]);
  });
}

test("Back from the review keeps every edit, and Cancel changes nothing", async ({ page, request }) => {
  const view = await open(page, request);
  const writes = [];
  page.on("request", (r) => {
    if (r.url().endsWith("/limits/confirm")) writes.push(r.url());
  });
  await setUp(view, "Example billing").click();
  await editor(page).getByRole("button", { name: "Move down: GPT-5.3-Codex high" }).click();
  await editor(page).getByRole("button", { name: "Review" }).click();
  await review(page).getByRole("button", { name: "Back" }).click();
  await expect(names(page)).toHaveText(["Step 1: Sonnet 5.5 medium", "Step 2: GPT-5.3-Codex high"]);
  await expect(editor(page).getByRole("button", { name: "Review" })).toBeFocused();
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).getByRole("button", { name: /^Save for/ })).toBeEnabled();
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(editor(page)).toBeHidden();
  await expect(setUp(view, "Example billing")).toBeFocused();
  expect(writes).toEqual([]);
});

test("steps are reordered by keyboard, with focus and an announcement that follow", async ({ page, request }) => {
  const view = await open(page, request, "long");
  await row(view, "k-mobile").locator(".lp-open").click();
  await row(view, "k-mobile").getByRole("button", { name: "Edit fallbacks of Example mobile · Coordinator" }).click();
  await expect(names(page)).toHaveCount(4);
  await expect(editor(page).locator(".lp-from")).toHaveCount(0);
  const down = editor(page).getByRole("button", { name: "Move down: Haiku 5.5" });
  await expect(editor(page).getByRole("button", { name: "Move up: Sonnet 5.5 medium" })).toBeDisabled();
  await down.focus();
  await page.keyboard.press("Enter");
  await expect(names(page).nth(3)).toHaveText("Step 4: Haiku 5.5");
  await expect(editor(page).getByRole("status")).toHaveText("Haiku 5.5 is step 4 of 4.");
  await expect(editor(page).getByRole("button", { name: "Move up: Haiku 5.5" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(names(page).nth(2)).toHaveText("Step 3: Haiku 5.5");
});

test("steps are reordered by dragging", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.name.startsWith("phone"), "a phone uses the buttons");
  const view = await open(page, request);
  await setUp(view, "Example billing").click();
  await editor(page).locator(".lp-grip").nth(1).dragTo(editor(page).locator(".lp-step").nth(0));
  await expect(names(page)).toHaveText(["Step 1: Sonnet 5.5 medium", "Step 2: GPT-5.3-Codex high"]);
  await expect(editor(page).locator(".when")).toHaveText(["If the model it runs on is used up", "If Claude is used up too"]);
});

test("any number of steps, with a repeat marked before anything is sent", async ({ page, request }, testInfo) => {
  const view = await open(page, request);
  await setUp(view, "Example billing").click();
  const go = editor(page).getByRole("button", { name: "Review" });
  for (const model of ["Opus 5.6", "Haiku 5.5"]) {
    await editor(page).getByRole("button", { name: "Add step" }).click();
    await expect(go).toBeDisabled();
    await expect(go).toHaveAccessibleDescription("Choose a model for each step.");
    await editor(page).getByRole("combobox", { name: "Model", exact: true }).selectOption({ label: model });
  }
  await expect(names(page)).toHaveText(["Step 1: GPT-5.3-Codex high", "Step 2: Sonnet 5.5 medium", "Step 3: Opus 5.6", "Step 4: Haiku 5.5"]);
  await expect(go).toBeEnabled();
  await expect(editor(page).locator(".lp-step small").nth(3)).toHaveText("Claude · claude-b");
  await editor(page).getByRole("combobox", { name: "Model", exact: true }).selectOption({ label: "Sonnet 5.5" });
  await expect(editor(page).locator(".lp-step").nth(3)).toContainText("Same model as step 2, so it can't help.");
  await expect(go).toBeDisabled();
  await shoot(page, testInfo, "edit-repeat");
  await editor(page).getByRole("button", { name: "Remove" }).click();
  await expect(names(page)).toHaveCount(3);
  await expect(go).toBeEnabled();
});

test("lanes, an off step and more permission are said on the step and sent only when chosen", async ({ page, request }) => {
  const view = await open(page, request);
  await setUp(view, "Example billing").click();
  await editor(page).getByRole("button", { name: "Edit: GPT-5.3-Codex high" }).click();
  await expect(editor(page).getByRole("combobox", { name: "Permission", exact: true })).toHaveValue("");
  await expect(editor(page).getByRole("combobox", { name: "Lanes", exact: true })).toHaveAccessibleDescription("");
  await editor(page).getByRole("combobox", { name: "Lanes", exact: true }).selectOption({ label: "Another model" });
  await editor(page).getByRole("combobox", { name: "Lane effort", exact: true }).selectOption("low");
  await editor(page).getByRole("combobox", { name: "Permission", exact: true }).selectOption("full");
  await expect(editor(page).locator(".lp-step small").first()).toHaveText("Codex · codex-a · lanes on GPT-5.3-Codex low · full permission");
  await editor(page).getByRole("button", { name: "Done: GPT-5.3-Codex high" }).click();
  await editor(page).getByRole("button", { name: "Edit: Sonnet 5.5 medium" }).click();
  await expect(editor(page).getByRole("combobox", { name: "Permission", exact: true })).toHaveCount(0);
  const lanes = editor(page).getByRole("combobox", { name: "Lanes", exact: true });
  await expect(lanes).toHaveAccessibleDescription("Lanes stay on their own model at this step for now.");
  await lanes.selectOption("keep");
  await expect(lanes).toHaveAccessibleDescription("");
  await lanes.selectOption("");
  await editor(page).getByRole("checkbox", { name: "Use this step" }).uncheck();
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON().steps).toEqual([
    { account: "acct-codex-a", provider: "codex", model: "gpt-5.3-codex", effort: "high", permission: "full", lanes: { model: "gpt-5.3-codex", effort: "low" } },
    { account: "acct-claude-b", provider: "claude-code", model: "claude-sonnet-5-5", effort: "medium", off: true },
  ]);
});

test("the default list is saved by itself and says who follows it", async ({ page, request }, testInfo) => {
  const view = await open(page, request);
  await view.getByRole("button", { name: "Edit fallbacks", exact: true }).click();
  await expect(editor(page).getByRole("radio", { name: "Default list" })).toBeChecked();
  await editor(page).getByRole("button", { name: "Move down: GPT-5.3-Codex high" }).click();
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page)).toContainText("Example API and Example-site follow this list.");
  await expect(review(page)).not.toContainText("also");
  await expect(review(page).locator(".lp-each li")).toHaveText(["Example API · CoordinatorHad Codex GPT-5.3-Codex high, then Sonnet 5.5 medium. Goes back to Opus 5.5 high by itself once its limit has reset.", "Example-site · CoordinatorHad Codex GPT-5.3-Codex high, then Sonnet 5.5 medium. Goes back to Opus 5.5 high by itself once its limit has reset."]);
  await expect(review(page).getByRole("checkbox")).toHaveCount(0);
  await noViolations(page, "#lp-review");
  await shoot(page, testInfo, "edit-default-review");
  await review(page).getByRole("button", { name: "Save default list" }).click();
  await expect(review(page)).toContainText("Default list");
  await review(page).getByRole("button", { name: "Done" }).click();
  await expect(row(view, "k-api").locator(".lp-steps li > span")).toHaveText(["Sonnet 5.5 medium", "GPT-5.3-Codex high"]);
  await expect(view.getByRole("button", { name: "Edit fallbacks", exact: true })).toBeFocused();
});

test("one list goes to several chosen coordinators, and one that cannot change cannot be chosen", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "fable");
  await view.getByRole("button", { name: "Edit fallbacks", exact: true }).click();
  await editor(page).getByRole("radio", { name: "Chosen coordinators" }).check();
  await expect(editor(page).getByRole("button", { name: "Review" })).toHaveAccessibleDescription("Choose at least one coordinator.");
  await expect(editor(page).getByRole("checkbox", { name: /Example editor/ })).toBeDisabled();
  await expect(editor(page).locator(".lp-picks")).not.toContainText("Nightly report");
  await editor(page).getByRole("checkbox", { name: /Example billing/ }).check();
  await editor(page).getByRole("checkbox", { name: /Example mobile/ }).check();
  await expect(editor(page).getByRole("checkbox", { name: /Example mobile/ })).toBeFocused();
  await expect(editor(page).locator(".lp-who summary")).toHaveText("Example billing, Example mobile");
  await expect(editor(page).locator(".lp-from")).toHaveText("Starting from Example mobile's list. It replaces the list of each one ticked.");
  await noViolations(page, "#lp-edit");
  await shoot(page, testInfo, "edit-chosen");
});

test("the default list offers Permission, keeps the one it has, and does not offer what it cannot say", async ({ page, request }) => {
  const view = await open(page, request);
  await view.getByRole("button", { name: "Edit fallbacks", exact: true }).click();
  await expect(editor(page).locator(".lp-step small").first()).toHaveText("Codex · codex-a · full permission · in a new conversation");
  await editor(page).getByRole("button", { name: "Edit: GPT-5.3-Codex high" }).click();
  const permission = editor(page).getByRole("combobox", { name: "Permission", exact: true });
  await expect(permission).toHaveValue("full");
  await expect(permission.locator("option").first()).toHaveText("Leave as it is");
  await expect(editor(page).getByRole("combobox", { name: "Lanes", exact: true }).locator("option")).toHaveText(["Same model", "Another model"]);
  await permission.selectOption("accept-edits");
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  const body = (await sent).postDataJSON();
  expect([body.loops, body.default, body.steps.map((s) => s.permission)]).toEqual([[], true, ["accept-edits", undefined]]);
});

test("ticking another coordinator keeps the list the person came from", async ({ page, request }) => {
  const view = await open(page, request);
  await row(view, "k-mobile").locator(".lp-open").click();
  await view.getByRole("button", { name: "Edit fallbacks of Example mobile · Coordinator" }).click();
  await editor(page).locator(".lp-who summary").click();
  await editor(page).getByRole("checkbox", { name: /Example API/ }).check();
  await expect(editor(page).locator(".lp-from")).toHaveText("Starting from Example mobile's list. It replaces the list of each one ticked.");
  await expect(names(page)).toHaveCount(4);
});

test("a suggestion from the default list brings no permission with it", async ({ page, request }) => {
  const view = await open(page, request);
  await setUp(view, "Example billing").click();
  await expect(editor(page).locator(".lp-from")).toContainText("Suggested.");
  await expect(editor(page).locator(".lp-edit")).not.toContainText("full permission");
});

test("the default list with steps this page cannot change says why and has no review", async ({ page, request }) => {
  const view = await open(page, request, "", "default-fixed");
  await view.getByRole("button", { name: "Edit fallbacks", exact: true }).click();
  const go = editor(page).getByRole("button", { name: "Review" });
  await expect(go).toBeDisabled();
  await expect(go).toHaveAccessibleDescription("The default list has a step that is paid by use, which can only be changed with looptender routes.");
  await editor(page).getByRole("radio", { name: "Chosen coordinators" }).check();
  await expect(editor(page).locator(".lp-picks")).not.toContainText(/Example (old|past)/);
});

test("a provider with no saved account is one plain choice and is sent as the usual one", async ({ page, request }) => {
  const view = await open(page, request, "", "usual");
  await setUp(view, "Example billing").click();
  await editor(page).getByRole("button", { name: "Add step" }).click();
  const account = editor(page).getByRole("combobox", { name: "Account", exact: true });
  await expect(account.locator("option")).toHaveText(["Claude · claude-a", "Claude · claude-b", "Claude · its usual account", "Codex · its usual account"]);
  await account.selectOption({ label: "Codex · its usual account" });
  await editor(page).getByRole("combobox", { name: "Model", exact: true }).selectOption({ label: "GPT-6.3-Astra" });
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON().steps.at(-1)).toEqual({ account: "usual", provider: "codex", model: "gpt-6.3-astra", effort: "" });
});

test("a step that starts a new conversation on the same provider stays one", async ({ page, request }) => {
  await page.route(/\/limits\/setup\?identifiers=1$/, async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    doc.loops.find((l) => l.key === "k-mobile").steps[0].kind = "new_conversation";
    await route.fulfill({ response, json: doc });
  });
  const view = await open(page, request, "ready");
  await row(view, "k-mobile").locator(".lp-open").click();
  await view.getByRole("button", { name: "Edit fallbacks of Example mobile · Coordinator" }).click();
  await expect(editor(page).locator(".lp-step small").first()).toContainText("in a new conversation");
  await editor(page).getByRole("button", { name: "Edit: Sonnet 5.5 medium" }).click();
  await expect(editor(page).getByRole("combobox", { name: "Permission", exact: true })).toBeVisible();
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON().steps.map((s) => s.kind)).toEqual(["new_conversation", undefined, undefined, undefined]);
});

async function rewrite(page, pattern, change) {
  await page.route(pattern, async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    change(doc);
    await route.fulfill({ response, json: doc });
  });
}

const editDefault = (view) => view.getByRole("button", { name: "Edit fallbacks", exact: true }).click();
const reviewed = async (page) => {
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  return (await sent).postDataJSON();
};

test("the default list sends back the kind of every step, also of one model with two kinds", async ({ page, request }) => {
  await rewrite(page, /\/limits\/setup\?identifiers=1$/, (doc) => {
    const haiku = { provider: "claude-code", providerName: "Claude Code", model: "claude-haiku-5-5", modelName: "Haiku 5.5", account: "acct-claude-b", accountLabel: "claude-b" };
    doc.default.steps = [{ ...doc.default.steps[0], kind: "headless" }, { ...haiku, kind: "same_conversation" }, { ...haiku, kind: "new_conversation", permission: "accept-edits" }];
  });
  const view = await open(page, request);
  await editDefault(view);
  await expect(editor(page).locator(".lp-step small")).toHaveText(["Codex · codex-a · full permission · in a session of its own", "Claude · claude-b", "Claude · claude-b · edits files only · in a new conversation"]);
  await editor(page).getByRole("button", { name: "Edit: GPT-5.3-Codex high" }).click();
  await editor(page).getByRole("combobox", { name: "Effort", exact: true }).selectOption("medium");
  const { steps } = await reviewed(page);
  expect(steps.map((s) => [s.kind, s.permission])).toEqual([["headless", "full"], ["same_conversation", undefined], ["new_conversation", "accept-edits"]]);
});

test("a default list whose steps come without their kind has no review", async ({ page, request }) => {
  await rewrite(page, /\/limits\/setup\?identifiers=1$/, (doc) => {
    for (const step of doc.default.steps) delete step.kind;
  });
  const view = await open(page, request);
  await editDefault(view);
  const go = editor(page).getByRole("button", { name: "Review" });
  await expect(go).toBeDisabled();
  await expect(go).toHaveAccessibleDescription(/does not say how each step starts/);
});

test("a change of account or permission is named in the review", async ({ page, request }) => {
  const view = await open(page, request);
  await editDefault(view);
  await editor(page).getByRole("button", { name: "Edit: GPT-5.3-Codex high" }).click();
  await editor(page).getByRole("combobox", { name: "Permission", exact: true }).selectOption("accept-edits");
  await editor(page).getByRole("button", { name: "Edit: Sonnet 5.5 medium" }).click();
  await editor(page).getByRole("combobox", { name: "Account", exact: true }).selectOption({ label: "Claude · its usual account" });
  expect((await reviewed(page)).steps[1].account).toBe("usual");
  await expect(review(page).locator(".lp-each li").first()).toContainText("Same steps. Step 1 edits files only. Step 2 goes to its usual account. It was on claude-b.");
});

test("the choice of no permission says what a saved step and a new one get", async ({ page, request }) => {
  const view = await open(page, request);
  const none = editor(page).getByRole("combobox", { name: "Permission", exact: true }).locator("option").first();
  await setUp(view, "Example billing").click();
  await editor(page).getByRole("button", { name: "Edit: GPT-5.3-Codex high" }).click();
  await expect(none).toHaveText("Same as now or lower");
  await editor(page).getByRole("button", { name: "Cancel" }).click();
  await row(view, "k-docs").locator(".lp-open").click();
  await view.getByRole("button", { name: "Edit fallbacks of Example docs" }).click();
  await editor(page).getByRole("button", { name: "Edit: GPT-5.3-Codex high" }).click();
  await expect(none).toHaveText("Leave as it is");
  await editor(page).getByRole("combobox", { name: "Model", exact: true }).selectOption({ label: "GPT-6.3-Astra" });
  await expect(none).toHaveText("Same as now or lower");
  await editor(page).getByRole("combobox", { name: "Model", exact: true }).selectOption({ label: "GPT-5.3-Codex" });
  await expect(none).toHaveText("Leave as it is");
  await editor(page).locator(".lp-who summary").click();
  await editor(page).getByRole("checkbox", { name: /Example billing/ }).check();
  await expect(none).toHaveText("Same as now or lower");
});

test("a new conversation on the same provider says that lanes keep their own model", async ({ page, request }) => {
  await rewrite(page, /\/limits\/setup\?identifiers=1$/, (doc) => {
    const own = doc.loops.find((l) => l.key === "k-docs");
    own.steps = [{ provider: "claude-code", model: "claude-haiku-5-5", modelName: "Haiku 5.5", kind: "new_conversation" }];
  });
  const view = await open(page, request);
  await row(view, "k-docs").locator(".lp-open").click();
  await view.getByRole("button", { name: "Edit fallbacks of Example docs" }).click();
  await editor(page).getByRole("button", { name: "Edit: Haiku 5.5" }).click();
  const lanes = editor(page).getByRole("combobox", { name: "Lanes", exact: true });
  await expect(lanes).toHaveAccessibleDescription("Lanes are moved under the new conversation and keep their own model and permission.");
  await lanes.selectOption("keep");
  await expect(lanes).toHaveAccessibleDescription("");
});

test("a coordinator that has moved off its first model is asked for the permission it saved", async ({ page, request }) => {
  await rewrite(page, /\/limits\/plan/, (doc) => {
    const docs = doc.loops.find((l) => l.key === "k-docs");
    docs.now = { ...docs.steps[0], firstRoute: false, limits: [] };
    docs.steps = [{ ...docs.steps[0], provider: "claude-code", providerName: "Claude Code", model: "claude-haiku-5-5", modelName: "Haiku 5.5", effort: "" }];
  });
  await rewrite(page, /\/limits\/setup\?identifiers=1$/, (doc) => {
    doc.loops.find((l) => l.key === "k-docs").steps[0].permission = "accept-edits";
  });
  const view = await open(page, request);
  await row(view, "k-docs").locator(".lp-open").click();
  await view.getByRole("button", { name: "Edit fallbacks of Example docs" }).click();
  await editor(page).getByRole("button", { name: "Edit: GPT-5.3-Codex high" }).click();
  const permission = editor(page).getByRole("combobox", { name: "Permission", exact: true });
  await expect(permission).toHaveValue("accept-edits");
  await expect(editor(page).getByRole("combobox", { name: "Lanes", exact: true })).toHaveAccessibleDescription("Lanes are moved under the new conversation and keep their own model and permission.");
  await permission.selectOption("");
  await expect(permission).toBeVisible();
  await permission.selectOption("accept-edits");
  expect((await reviewed(page)).steps[0].permission).toBe("accept-edits");
});

test("a failed read of what can be changed says so and can be tried again", async ({ page, request }) => {
  let fail = true;
  await page.route(/\/limits\/setup$/, (route) => (fail ? route.fulfill({ status: 503, body: "no" }) : route.fallback()));
  const view = await open(page, request);
  await expect(view.getByRole("alert")).toContainText("Can't read what can be changed here.");
  await noViolations(page, "[data-limits]");
  fail = false;
  await view.getByRole("link", { name: "Try again" }).click();
  await expect(view.getByRole("button", { name: "Edit fallbacks", exact: true })).toBeVisible();
  await expect(view.getByRole("alert")).toHaveCount(0);
});

test("a slow read of what can be changed does not hold back the list", async ({ page, request }) => {
  let release;
  const held = new Promise((resolve) => (release = resolve));
  await page.route(/\/limits\/setup$/, async (route) => {
    await held;
    await route.fallback();
  });
  const view = await open(page, request);
  await expect(view).toContainText("Reading what can be changed here…");
  await expect(view.getByRole("button", { name: "Edit fallbacks", exact: true })).toHaveCount(0);
  release();
  await expect(view.getByRole("button", { name: "Edit fallbacks", exact: true })).toBeVisible();
  await expect(view).not.toContainText("Reading what");
});

test("a held coordinator with no fallbacks can be set up from its To fix line", async ({ page, request }) => {
  await rewrite(page, /\/limits\/plan/, (doc) => {
    const billing = doc.loops.find((l) => l.key === "k-billing");
    Object.assign(billing, { state: "held", outcome: "held" });
  });
  const view = await open(page, request);
  await expect(row(view, "k-billing").locator(".lp-end .btn")).toHaveCount(0);
  await row(view, "k-billing").locator(".lp-open").click();
  await setUp(view, "Example billing").click();
  await expect(editor(page).locator(".lp-who summary")).toHaveText("Example billing");
});

test("steps edited on the default list say where they come from on chosen coordinators, without its permission", async ({ page, request }) => {
  const view = await open(page, request);
  await editDefault(view);
  await editor(page).getByRole("button", { name: "Move down: GPT-5.3-Codex high" }).click();
  await editor(page).getByRole("radio", { name: "Chosen coordinators" }).check();
  await expect(editor(page).locator(".lp-from")).toHaveText("From the default list you were editing. Nothing is saved until you review it.");
  await expect(names(page)).toHaveText(["Step 1: Sonnet 5.5 medium", "Step 2: GPT-5.3-Codex high"]);
  await expect(editor(page).locator(".lp-edit")).not.toContainText("full permission");
  await editor(page).getByRole("radio", { name: "Default list" }).check();
  await expect(names(page)).toHaveText(["Step 1: Sonnet 5.5 medium", "Step 2: GPT-5.3-Codex high"]);
  await expect(editor(page).locator(".lp-edit")).toContainText("full permission");
});

test("an editor that answers late does not replace the one opened after it", async ({ page, request }) => {
  const view = await open(page, request);
  let reads = 0;
  let release;
  const held = new Promise((resolve) => (release = resolve));
  await page.route(/\/limits\/setup\?identifiers=1$/, async (route) => {
    const answer = await route.fetch();
    if (++reads === 1) await held;
    await route.fulfill({ response: answer });
  });
  await setUp(view, "Example billing").click();
  await editor(page).getByRole("button", { name: "Cancel" }).click();
  await editDefault(view);
  await editor(page).getByRole("button", { name: "Move down: GPT-5.3-Codex high" }).click();
  const late = page.waitForResponse(/\/limits\/setup\?identifiers=1$/);
  release();
  await (await late).finished();
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => setTimeout(resolve, 50))));
  await expect(names(page)).toHaveText(["Step 1: Sonnet 5.5 medium", "Step 2: GPT-5.3-Codex high"]);
});

test("Check now on a row says how many requests it sends before it sends them", async ({ page, request }, testInfo) => {
  const view = await open(page, request);
  const posts = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/limits/")) posts.push(r.url().split("/limits/")[1]);
  });
  const check = row(view, "k-docs").locator(".lp-end").getByRole("button", { name: "Check now: Example docs" });
  await check.click();
  await expect(review(page)).toContainText("Sends 1 small real request to Codex. It uses a little of that account's usage.");
  await noViolations(page, "#lp-review");
  await shoot(page, testInfo, "edit-check");
  await review(page).getByRole("button", { name: "Cancel" }).click();
  await expect(check).toBeFocused();
  expect(posts).toEqual(["check/prepare"]);
  await check.click();
  await review(page).getByRole("button", { name: "Check now" }).click();
  await expect(review(page).getByRole("heading")).toHaveText("Ready");
  await review(page).getByRole("button", { name: "Done" }).click();
  await expect(row(view, "k-docs").locator(".chip")).toHaveText("Ready");
  expect(posts).toEqual(["check/prepare", "check/prepare", "check/confirm"]);
});

test("Check now is offered once, and the command only where the button does not work", async ({ page, request }) => {
  const view = await open(page, request);
  for (const key of ["k-docs", "k-api"]) {
    await row(view, key).locator(".lp-open").click();
    await expect(row(view, key).getByRole("button", { name: /^Check now/ })).toHaveCount(1);
    await expect(row(view, key).locator("code")).toHaveCount(0);
  }
  await expect(row(view, "k-docs").locator(".lp-more")).toContainText("A check is one small real request.");
  await open(page, request, "", "older");
  await row(view, "k-docs").locator(".lp-open").click();
  await expect(row(view, "k-docs").getByRole("button", { name: /^Check now/ })).toHaveCount(0);
  await expect(row(view, "k-docs").locator("code")).toHaveText("looptender fallbacks check --loop example-docs");
});

test("no button where it could not work: an older core, or a session that is not a person's", async ({ page, request }) => {
  let view = await open(page, request, "", "older");
  await expect(view.getByRole("button", { name: /Set up|Check now|Edit fallbacks/ })).toHaveCount(0);
  await page.route(/\/api\/v2\/$/, async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), person: false } });
  });
  view = await open(page, request);
  await expect(view.getByRole("button", { name: /Set up|Check now|Edit fallbacks/ })).toHaveCount(0);
});

test("a read that fails says so in the editor and can be tried again", async ({ page, request }) => {
  const view = await open(page, request);
  let fail = true;
  await page.route(/\/limits\/setup\?identifiers=1$/, (route) => (fail ? route.fulfill({ status: 500, body: "no" }) : route.fallback()));
  await setUp(view, "Example billing").click();
  await expect(editor(page).getByRole("alert")).toContainText("Can't read the fallbacks.");
  fail = false;
  await editor(page).getByRole("link", { name: "Try again" }).click();
  await expect(names(page)).toHaveCount(2);
});

test("with no BB loops the editor never mentions BB", async ({ page, request }) => {
  const view = await open(page, request, "headless");
  await setUp(view, "Example billing").click();
  await editor(page).getByRole("button", { name: "Edit: Sonnet 5.5 medium" }).click();
  await expect(editor(page).getByRole("combobox", { name: "Permission", exact: true })).toHaveValue("");
  await expect(editor(page)).not.toContainText("BB");
});

test("the editor fits every width with long names and an open step @layout", async ({ page, request }, testInfo) => {
  const view = await open(page, request, "long");
  await row(view, "k-long").locator(".lp-open").evaluate((b) => b.click());
  await row(view, "k-long").getByRole("button", { name: /^Edit fallbacks/ }).evaluate((b) => b.click());
  await expect(names(page)).toHaveCount(7);
  await editor(page).locator('[data-at="edit-1"]').evaluate((b) => b.click());
  for (const width of wide) {
    await page.setViewportSize({ width, height: 900 });
    const found = await editor(page).evaluate((root) => {
      const edge = root.getBoundingClientRect();
      const seen = [...root.querySelectorAll("*")].filter((n) => n.getClientRects().length && !n.closest(".visually-hidden"));
      const lefts = (q) => new Set([...root.querySelectorAll(q)].map((n) => Math.round(n.getBoundingClientRect().left))).size;
      return { wide: seen.filter((n) => n.getBoundingClientRect().right > edge.right + 1 || n.getBoundingClientRect().left < edge.left - 1).length, off: edge.left < 0 || edge.right > innerWidth, columns: [".lp-step b", '[data-at^="up-"]', '[data-at^="edit-"]'].map(lefts) };
    });
    expect(found, String(width)).toEqual({ wide: 0, off: false, columns: [1, 1, 1] });
    await shoot(page, testInfo, `edit-long-${width}`);
  }
});

const automatic = (page) => editor(page).getByRole("radio", { name: "Go back to the first pick by itself" });
const stay = (page) => editor(page).getByRole("radio", { name: "Stay until I move it" });
const stays = "Stays where it moved until a person moves it back.";

for (const scheme of ["light", "dark"]) {
  test(`after the reset, a gap opens a keyboard choice without replacing the default list in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const view = await open(page, request, "", "back");
    const api = row(view, "k-api");
    const choose = api.getByRole("button", { name: /^Choose after reset/ });
    await expect(choose).toBeVisible();
    expect(await api.locator(".lp-end").evaluate((end) => end.scrollWidth <= end.clientWidth)).toBe(true);
    await choose.click();
    await expect(editor(page).getByRole("group", { name: "After the reset" })).toBeVisible();
    await expect(automatic(page)).toBeFocused();
    await expect(automatic(page)).not.toBeChecked();
    await page.keyboard.press("ArrowDown");
    await expect(stay(page)).toBeChecked();
    await noViolations(page, "#lp-edit");
    await shoot(page, testInfo, `back-editor-${scheme}`);
    const sent = page.waitForRequest(/\/limits\/prepare$/);
    await editor(page).getByRole("button", { name: "Review" }).click();
    expect((await sent).postDataJSON()).toEqual({ loops: ["k-api"], goBack: "person" });
    await expect(review(page)).toContainText(stays);
    expect((await review(page).innerText()).split(stays)).toHaveLength(2);
    await noViolations(page, "#lp-review");
    await shoot(page, testInfo, `back-review-${scheme}`);
    await review(page).getByRole("button", { name: /^Save for/ }).click();
    await review(page).getByRole("button", { name: "Done" }).click();
    await expect(api.getByRole("button", { name: /^Choose after reset/ })).toHaveCount(0);
    await api.locator(".lp-open").click();
    await api.getByRole("button", { name: /^Edit fallbacks/ }).click();
    await expect(stay(page)).toBeChecked();
    await expect(editor(page).getByText("Use the default list…")).toHaveCount(0);
    await automatic(page).check();
    await editor(page).getByRole("button", { name: "Review" }).click();
    await expect(review(page)).toContainText(/Goes back to .+ by itself once its limit has reset\./);
  });
}

test("after the reset offers automatic with first steps and carries a choice to the default list review", async ({ page, request }) => {
  const view = await open(page, request, "", "back");
  await setUp(view, "Example billing").click();
  await expect(automatic(page)).toBeChecked();
  await stay(page).check();
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON()).toMatchObject({ loops: ["k-billing"], steps: expect.any(Array), goBack: "person" });
  await review(page).getByRole("button", { name: "Back" }).click();
  await expect(stay(page)).toBeChecked();
  const follow = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByText("Use the default list…").click();
  expect((await follow).postDataJSON()).toEqual({ loops: ["k-billing"], useDefault: true, goBack: "person" });
  await expect(review(page)).toContainText(stays);
});

test("after the reset shows the reason and fix for edit_config without a choice", async ({ page, request }) => {
  const view = await open(page, request, "", "back");
  const mobile = row(view, "k-mobile");
  await mobile.locator(".lp-open").click();
  await expect(mobile).toContainText("Add loop.provider to its configuration.");
  await expect(mobile.getByRole("button", { name: /^Choose after reset/ })).toHaveCount(0);
  await mobile.getByRole("button", { name: /^Edit fallbacks/ }).click();
  await expect(editor(page)).toContainText(/It cannot go back by itself.*Add loop.provider to its configuration\./);
  await expect(automatic(page)).toHaveCount(0);
});

test("after the reset stays hidden with an older setup response", async ({ page, request }) => {
  const view = await open(page, request, "", "before-back");
  await setUp(view, "Example billing").click();
  await expect(editor(page).locator(".lp-step")).toHaveCount(2);
  await expect(editor(page)).not.toContainText("After the reset");
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON()).not.toHaveProperty("goBack");
  await expect(review(page).getByRole("button", { name: /^Save for/ })).toBeEnabled();
});
