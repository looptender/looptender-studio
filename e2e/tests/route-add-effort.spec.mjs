import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const claudeLevels = ["", "low", "medium", "high", "xhigh", "max"];
const codexLevels = ["", "minimal", "low", "medium", "high", "xhigh", "max", "ultra", "persistent"];

async function openForm(page, request, { value = "", list = "standard" } = {}) {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await request.post(`/fixture/route-add-efforts?value=${value}`);
  await page.goto("/s/dev/studio/routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  const read = value === "older" ? null : page.waitForResponse("**/api/v2/routes?identifiers=1");
  await page.locator(`[data-route-add-open="${list}"]`).click();
  await read;
  const form = page.locator(`[data-route-add-form="${list}"]`);
  return {
    form,
    account: form.getByRole("combobox", { name: "Account", exact: true }),
    model: form.getByRole("textbox", { name: "Model", exact: true }),
    effort: form.getByRole("combobox", { name: "Effort", exact: true }),
    limit: form.getByRole("textbox", { name: "Limit label", exact: true }),
    note: form.getByRole("status"),
    error: form.getByRole("alert"),
    review: form.locator("[data-route-add-review]"),
    dialog: page.locator("#review"),
  };
}

async function setModel(ui, name) {
  await ui.model.fill(name);
  await ui.model.blur();
}

const levels = (select) => select.locator("option").evaluateAll((options) => options.map((o) => o.value));

async function shoot(target, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await target.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

async function noViolations(page) {
  const { violations } = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

for (const [list, account, model, level, saved] of [
  ["standard", "acct-3", "example-codex-model", "xhigh", "[data-routes-standard-body]"],
  ["standard", "acct-2", "claude-opus-5-5", "max", "[data-routes-standard-body]"],
  ["k-batch", "acct-3", "example-codex-model", "high", '[data-route-loop="k-batch"]'],
  ["k-batch", "acct-2", "claude-sonnet-5-5", "low", '[data-route-loop="k-batch"]'],
]) {
  test(`an effort for ${model} is chosen, reviewed and saved on ${list}`, async ({ page, request }, testInfo) => {
    const ui = await openForm(page, request, { list });
    await ui.account.selectOption(account);
    await setModel(ui, model);
    await ui.limit.fill("pool-a");
    await expect(ui.effort).toHaveValue("");
    await expect(ui.effort.locator("option").first()).toHaveText("Default");
    await ui.effort.selectOption(level);
    await noViolations(page);
    await shoot(ui.form, testInfo, `route-add-effort-${list}-${account}`);
    const [prepared] = await Promise.all([page.waitForRequest("**/api/v2/routes/prepare"), ui.review.click()]);
    expect(prepared.postDataJSON()).toMatchObject({ account, model, effort: level });
    await expect(ui.dialog.locator("#review-lines")).toContainText(`Effort: ${level}.`);
    await shoot(ui.dialog, testInfo, `route-add-effort-review-${list}-${account}`);
    const [confirmed] = await Promise.all([page.waitForRequest("**/api/v2/routes/confirm"), page.locator("#review-confirm").click()]);
    expect(confirmed.postDataJSON()).not.toHaveProperty("effort");
    await expect(ui.dialog).toBeHidden();
    await expect(page.locator(saved)).toContainText(`${model} (${level})`);
  });
}

test("Default sends no effort", async ({ page, request }) => {
  const ui = await openForm(page, request);
  await ui.account.selectOption("acct-3");
  await setModel(ui, "example-codex-model");
  await ui.limit.fill("pool-a");
  const [prepared] = await Promise.all([page.waitForRequest("**/api/v2/routes/prepare"), ui.review.click()]);
  expect(prepared.postDataJSON()).not.toHaveProperty("effort");
  await expect(ui.dialog.locator("#review-lines")).toContainText("Effort: the provider's default.");
});

test("a listed model offers its own efforts, any other model the provider's", async ({ page, request }) => {
  const ui = await openForm(page, request);
  await ui.account.selectOption("acct-2");
  expect(await levels(ui.effort)).toEqual(claudeLevels);
  await setModel(ui, "claude-sonnet-5-5");
  expect(await levels(ui.effort)).toEqual(["", "low", "medium", "high"]);
  await ui.account.selectOption("acct-3");
  expect(await levels(ui.effort)).toEqual(codexLevels);
  await setModel(ui, " example-codex-small ");
  expect(await levels(ui.effort)).toEqual(["", "low", "medium"]);
  await setModel(ui, "example-unlisted");
  expect(await levels(ui.effort)).toEqual(codexLevels);
});

test("an effort the new choice does not offer is cleared and said so @layout", async ({ page, request }, testInfo) => {
  const ui = await openForm(page, request);
  await ui.account.selectOption("acct-3");
  await setModel(ui, "example-codex-model");
  await ui.effort.selectOption("high");
  await setModel(ui, "example-codex-deep");
  await expect(ui.effort).toHaveValue("high");
  await expect(ui.note).toBeEmpty();
  await setModel(ui, "example-codex-small");
  await expect(ui.effort).toHaveValue("");
  await expect(ui.note).toHaveText("Effort is back to Default: high is not offered for example-codex-small.");
  expect(await ui.form.evaluate((form) => form.scrollWidth - form.clientWidth)).toBeLessThanOrEqual(0);
  await noViolations(page);
  await shoot(ui.form, testInfo, "route-add-effort-cleared");
  await ui.effort.selectOption("low");
  await expect(ui.note).toBeEmpty();
  await setModel(ui, "example-unlisted");
  await ui.effort.selectOption("minimal");
  await ui.account.selectOption("acct-2");
  await expect(ui.effort).toHaveValue("");
  await expect(ui.note).toHaveText("Effort is back to Default: minimal is not offered for Claude Code.");
});

test("a review never starts on an effort that was cleared by the same step", async ({ page, request }) => {
  const ui = await openForm(page, request);
  let prepares = 0;
  page.on("request", (req) => {
    if (req.url().endsWith("/api/v2/routes/prepare")) prepares++;
  });
  await ui.account.selectOption("acct-3");
  await setModel(ui, "example-codex-model");
  await ui.limit.fill("pool-a");
  for (const send of [() => ui.model.press("Enter"), () => ui.review.click()]) {
    await setModel(ui, "example-codex-model");
    await ui.effort.selectOption("high");
    await ui.model.fill("example-codex-small");
    await send();
    await expect(ui.error).toHaveText("Effort is back to Default: high is not offered for example-codex-small.");
    await expect(ui.effort).toBeFocused();
    await expect(ui.effort).toHaveAttribute("aria-invalid", "true");
    await expect(ui.effort).toHaveAttribute("aria-describedby", await ui.error.getAttribute("id"));
    await expect(ui.note).toBeEmpty();
    expect(prepares).toBe(0);
  }
  await ui.review.click();
  await expect(ui.dialog.locator("#review-lines")).toContainText("Effort: the provider's default.");
});

test("the keyboard alone reaches Effort, sets it and opens the review", async ({ page, request }) => {
  const ui = await openForm(page, request, { list: "k-batch" });
  await expect(ui.account).toBeFocused();
  await ui.account.selectOption("acct-3");
  await page.keyboard.press("Tab");
  await page.keyboard.type("example-codex-small");
  await page.keyboard.press("Tab");
  await expect(ui.effort).toBeFocused();
  await page.keyboard.type("med");
  await expect(ui.effort).toHaveValue("medium");
  await page.keyboard.press("Tab");
  await expect(ui.limit).toBeFocused();
  await ui.limit.fill("pool-a");
  await page.keyboard.press("Enter");
  await expect(ui.dialog.locator("#review-lines")).toContainText("Effort: medium.");
});

test("no effort is offered: the choice is hidden and the route can still be added", async ({ page, request }) => {
  let ui = await openForm(page, request, { value: "ceiling-unread" });
  await expect(ui.form.locator('[name="effort"]')).toBeHidden();
  await ui.account.selectOption("acct-3");
  await expect(ui.form.locator('[name="effort"]')).toBeHidden();
  await setModel(ui, "example-codex-model");
  await ui.limit.fill("pool-a");
  await ui.review.click();
  await expect(ui.dialog.locator("#review-lines")).toContainText("Effort: the provider's default.");

  ui = await openForm(page, request, { value: "ceiling" });
  await ui.account.selectOption("acct-3");
  expect(await levels(ui.effort)).toEqual(["", "minimal", "low", "medium"]);
  await ui.effort.selectOption("low");
  await setModel(ui, "example-codex-deep");
  await expect(ui.form.locator('[name="effort"]')).toBeHidden();
  await expect(ui.note).toHaveText("Effort is back to Default: low is not offered for example-codex-deep.");
});

test("opening the form reads the efforts again, because the first read has no models", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await request.post("/fixture/route-add-efforts?value=first");
  const [first] = await Promise.all([page.waitForResponse("**/api/v2/routes?identifiers=1"), page.goto("/s/dev/studio/routes")]);
  expect((await first.json()).addEfforts[0]).not.toHaveProperty("models");
  await page.locator('[data-route-add-open="standard"]').click();
  const form = page.locator('[data-route-add-form="standard"]');
  const effort = form.getByRole("combobox", { name: "Effort", exact: true });
  await form.locator('select[name="account"]').selectOption("acct-3");
  await form.locator('input[name="model"]').fill("example-codex-small");
  await form.locator('input[name="model"]').blur();
  await expect.poll(() => levels(effort)).toEqual(["", "low", "medium"]);
});

test("a failed second read keeps the efforts the page has", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await page.goto("/s/dev/studio/routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await page.route("**/api/v2/routes?identifiers=1", (route) => route.fulfill({ status: 503 }));
  const read = page.waitForResponse("**/api/v2/routes?identifiers=1");
  await page.locator('[data-route-add-open="standard"]').click();
  await read;
  const form = page.locator('[data-route-add-form="standard"]');
  await form.locator('select[name="account"]').selectOption("acct-3");
  expect(await levels(form.locator('select[name="effort"]'))).toEqual(codexLevels);
  await expect(page.locator("[data-read-failed]")).toHaveCount(0);
});

test("the core's refusal of an effort is shown as given", async ({ page, request }, testInfo) => {
  const ui = await openForm(page, request);
  await ui.account.selectOption("acct-3");
  await setModel(ui, "example-codex-model");
  await ui.effort.selectOption("high");
  await ui.limit.fill("pool-a");
  await request.post("/fixture/route-add-efforts?value=ceiling");
  await ui.review.click();
  await expect(ui.dialog.locator("#review-result")).toHaveText(
    "owner effort ceiling (effort-ceiling.json): the new route runs effort high, above the ceiling medium; lower its effort, or a person raises the ceiling. Nothing was changed.",
  );
  await shoot(ui.dialog, testInfo, "route-add-effort-refused");
});

test("a core without addEfforts keeps the earlier form", async ({ page, request }) => {
  let reads = 0;
  page.on("request", (req) => {
    if (req.url().includes("/api/v2/routes?")) reads++;
  });
  const ui = await openForm(page, request, { value: "older" });
  const typed = ui.form.locator('input[name="effort"]');
  await ui.account.selectOption("acct-2");
  await expect(typed).toBeVisible();
  await expect(typed).toHaveAttribute("placeholder", "default");
  await typed.fill("high");
  await ui.account.selectOption("acct-3");
  await expect(typed).toBeHidden();
  await expect(typed).toHaveValue("");
  await expect(ui.note).toHaveCount(0);
  expect(reads).toBe(1);
  await page.locator('[data-route-add-open="k-batch"]').click();
  await expect(page.locator('[data-route-add-form="k-batch"] [name="effort"]')).toBeHidden();
});
