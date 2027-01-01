import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request, { plan = "", setup = "", path = "routes", also = [] } = {}) {
  await request.post("/fixture/reset");
  await request.post(`/fixture/limits-plan?value=${plan}`);
  await request.post(`/fixture/limits-setup?value=${setup}`);
  for (const control of also) await request.post(`/fixture/${control}`);
  await page.goto(`/s/dev/studio/${path}`);
  await expect(page.locator("[data-limits] .lp-head")).toBeVisible();
}

const view = (page) => page.locator("[data-limits]");
const row = (page, key) => page.locator(`[data-limit-loop="${key}"]`);
const editor = (page) => page.locator("#lp-edit");
const review = (page) => page.locator("#lp-review");
const early = (page) => editor(page).getByRole("textbox", { name: "Leave this model early at, % used" });
const old = (page) => page.locator("[data-routes-old], [data-routes-jumps]");

async function edit(page, key) {
  await row(page, key).locator(".lp-open").click();
  await row(page, key).getByRole("button", { name: /^Edit fallbacks of/ }).click();
  await expect(editor(page).locator(".lp-which")).toBeVisible();
}

async function reviewed(page, button = "Review") {
  const [sent] = await Promise.all([page.waitForRequest(/\/limits\/prepare$/), editor(page).getByRole("button", { name: button }).click()]);
  await expect(review(page).locator(".lp-foot .btn.primary")).toBeVisible();
  return sent.postDataJSON();
}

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

for (const scheme of ["light", "dark"]) {
  test(`Leave early shows what is set, and one review changes it, in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, { setup: "early" });
    await edit(page, "k-docs");
    await expect(editor(page).locator(".lp-step").first()).toContainText("leaves early at 80%");
    await editor(page).getByRole("button", { name: /^Edit: / }).first().click();
    await expect(early(page)).toHaveValue("80");
    await expect(early(page)).toHaveAccessibleDescription("Then the first other step that is ready takes over. Empty: no early leaving set here.");
    await noViolations(page, "#lp-edit");
    await early(page).fill("70");
    await expect(early(page)).toBeFocused();
    await expect(editor(page).locator(".lp-step").first()).toContainText("leaves early at 70%");
    await early(page).evaluate((n) => n.scrollIntoView({ block: "center" }));
    await shoot(page, testInfo, `early-${scheme}`);
    expect((await reviewed(page)).steps[0].switchAt).toBe(0.7);
    await expect(review(page).locator(".lp-each")).toContainText("Same steps. Step 1 moves on early, at 70% used. It was 80%.");
    await expect(review(page).getByText(/moves on early/)).toHaveCount(1);
    await expect(review(page)).not.toContainText("default list");
    await noViolations(page, "#lp-review");
    await shoot(page, testInfo, `early-review-${scheme}`);
    await review(page).getByRole("button", { name: "Save for 1 coordinator" }).click();
    await review(page).getByRole("button", { name: "Done" }).click();
    await row(page, "k-docs").getByRole("button", { name: /^Edit fallbacks of/ }).click();
    await expect(editor(page).locator(".lp-step").first()).toContainText("leaves early at 70%");
  });
}

test("an empty value clears the early switch, and one that was never set sends nothing", async ({ page, request }) => {
  await open(page, request, { setup: "early" });
  await edit(page, "k-docs");
  await editor(page).getByRole("button", { name: /^Edit: / }).first().click();
  await early(page).fill("");
  expect((await reviewed(page)).steps[0].switchAt).toBe(0);
  await expect(review(page).locator(".lp-each")).toContainText("Same steps. Step 1 no longer moves on early. It did at 80% used.");
  await review(page).getByRole("button", { name: "Back" }).click();
  await expect(early(page)).toHaveValue("");

  await open(page, request);
  await edit(page, "k-api");
  await editor(page).getByRole("button", { name: /^Edit: / }).first().click();
  await expect(early(page)).toHaveValue("");
  await expect(early(page)).not.toHaveAttribute("placeholder");
  await early(page).fill("60");
  await early(page).fill("");
  expect((await reviewed(page)).steps[0]).not.toHaveProperty("switchAt");
  await expect(review(page)).not.toContainText("early");
});

test("a value that is no whole percentage cannot be reviewed, and says which step", async ({ page, request }) => {
  await open(page, request, { setup: "early" });
  await edit(page, "k-docs");
  await editor(page).getByRole("button", { name: /^Edit: / }).first().click();
  const go = editor(page).getByRole("button", { name: "Review" });
  for (const value of ["101", "-1", "7.5", "soon"]) {
    await early(page).fill(value);
    await expect(go).toBeDisabled();
    await expect(go).toHaveAccessibleDescription("Step 1: leaving early takes a whole number from 1 to 99, or nothing.");
    await expect(early(page)).toHaveAttribute("aria-invalid", "true");
    await expect(early(page)).toHaveValue(value);
  }
  await early(page).fill("90%");
  await expect(go).toBeEnabled();
  expect((await reviewed(page)).steps[0].switchAt).toBe(0.9);
});

test("one step alone has nowhere to go, so the field is not offered, and a value it has is explained", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "k-docs");
  await editor(page).getByRole("button", { name: /^Edit: / }).click();
  await expect(editor(page).locator(".lp-form")).toBeVisible();
  await expect(early(page)).toHaveCount(0);
  await open(page, request, { setup: "early" });
  await edit(page, "k-docs");
  await editor(page).getByRole("button", { name: "Edit: Haiku 5.5" }).click();
  await editor(page).getByRole("checkbox", { name: "Use this step" }).uncheck();
  await editor(page).getByRole("button", { name: /^Edit: GPT/ }).click();
  await expect(early(page)).toHaveAccessibleDescription("Does nothing here: there is no other step to go to.");
});

test("a review of the same steps names what is new", async ({ page, request }) => {
  await open(page, request, { setup: "early" });
  await edit(page, "k-docs");
  await editor(page).getByRole("button", { name: /^Edit: GPT/ }).click();
  await early(page).fill("70");
  await editor(page).getByRole("combobox", { name: "Permission", exact: true }).selectOption("full");
  await editor(page).getByRole("combobox", { name: "Lanes", exact: true }).selectOption("keep");
  await reviewed(page);
  await expect(review(page).locator(".lp-each")).toContainText("Same steps. Step 1 has full permission. Step 1 moves on early, at 70% used. It was 80%.");
});

test("a session that cannot change anything still reads the default list", async ({ page, request }, testInfo) => {
  await open(page, request);
  await expect(page.locator("[data-limits-default]")).toHaveCount(0);
  for (const also of ["changes?value=remote", "changes?value=controls", "person?value=false"]) {
    await open(page, request, { also: [also] });
    const line = page.locator("[data-limits-default]");
    await expect(line).toHaveText(/^Default list: Opus 5\.5 high, then .+\.$/);
    await expect(line.locator("a, button, input")).toHaveCount(0);
  }
  await noViolations(page, "[data-limits]");
  await page.locator("[data-limits-default]").scrollIntoViewIfNeeded();
  await shoot(page, testInfo, "read-only");
  await open(page, request, { also: ["changes?value=remote", "routes-empty"] });
  await expect(page.locator("[data-limits-default]")).toHaveText("Default list: not set up.");
});

test("the default list keeps its exact early switch, and a suggestion from it brings none", async ({ page, request }) => {
  await open(page, request, { setup: "early" });
  await page.locator("[data-limits-edit]").click();
  await expect(editor(page).locator(".lp-step").first()).toContainText("leaves early at 86%");
  expect((await reviewed(page)).steps[0].switchAt).toBe(0.855);
  await review(page).getByRole("button", { name: "Back" }).click();
  await editor(page).getByRole("button", { name: "Cancel" }).click();
  await page.getByRole("button", { name: "Set up: Example billing · Coordinator" }).click();
  await expect(editor(page).locator(".lp-step").first()).toBeVisible();
  await expect(editor(page)).not.toContainText("early");
  expect((await reviewed(page)).steps[0]).not.toHaveProperty("switchAt");
});

test("with several coordinators, a value one of them keeps is said", async ({ page, request }) => {
  await open(page, request, { setup: "early" });
  await edit(page, "k-mobile");
  await editor(page).locator(".lp-who summary").click();
  await editor(page).getByRole("checkbox", { name: /^Example docs/ }).check();
  await editor(page).getByRole("button", { name: "Edit: Sonnet 5.5 low" }).click();
  await editor(page).getByRole("button", { name: "Remove" }).click();
  await editor(page).getByRole("button", { name: /^Edit: GPT-5\.3-Codex/ }).click();
  await expect(early(page)).toHaveValue("");
  await expect(early(page)).toHaveAccessibleDescription("Then the first other step that is ready takes over. Empty: no early leaving set here. Example docs keeps 80%.");
  await early(page).fill("0");
  expect((await reviewed(page)).steps.at(-1).switchAt).toBe(0);
});

test("Use the default list sends no steps, and the coordinator follows it", async ({ page, request }, testInfo) => {
  await open(page, request);
  await edit(page, "k-docs");
  await shoot(page, testInfo, "follow");
  expect(await reviewed(page, "Use the default list…")).toEqual({ loops: ["k-docs"], useDefault: true });
  await expect(review(page).locator(".lp-lead")).toContainText("Codex GPT-5.3-Codex high, then Sonnet 5.5 medium");
  await expect(review(page)).toContainText("It uses the default list from now on, and changes with it.");
  await expect(review(page).getByRole("checkbox")).toHaveCount(0);
  await noViolations(page, "#lp-review");
  await shoot(page, testInfo, "follow-review");
  await review(page).getByRole("button", { name: "Back" }).click();
  const follow = editor(page).getByRole("button", { name: "Use the default list…" });
  await expect(follow).toBeFocused();
  await follow.click();
  await review(page).getByRole("button", { name: "Save for 1 coordinator" }).click();
  await review(page).getByRole("button", { name: "Done" }).click();
  await expect(row(page, "k-docs").locator(".lp-more")).toContainText("Default list");
  await row(page, "k-docs").getByRole("button", { name: /^Edit fallbacks of/ }).click();
  await expect(editor(page).locator(".lp-which")).toBeVisible();
  await expect(follow).toHaveCount(0);
});

test("a coordinator that follows the default list can keep the same steps as its own", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "k-api");
  await expect(row(page, "k-api").locator(".lp-more")).toContainText("Default list");
  await reviewed(page);
  await expect(review(page).locator(".lp-each")).toContainText("It gets a list of its own and no longer follows the default list.");
  await review(page).getByRole("button", { name: "Save for 1 coordinator" }).click();
  await review(page).getByRole("button", { name: "Done" }).click();
  await expect(row(page, "k-api").locator(".lp-more")).toContainText("Own list");
});

test("a list that cannot be changed here says why, and keeps the older sections", async ({ page, request }, testInfo) => {
  await open(page, request, { setup: "own-fixed" });
  await expect(page.locator('[data-route-loop="k-docs"]')).toBeVisible();
  await expect(page.locator('[data-standard-rank="1"]')).toBeVisible();
  await expect(page.locator("[data-routes-preview-section]")).toBeHidden();
  await row(page, "k-docs").locator(".lp-open").click();
  const more = row(page, "k-docs").locator(".lp-more");
  await expect(more).toContainText("Step 2 goes to another existing conversation, which can only be changed with looptender fallbacks.");
  await expect(more.getByRole("button", { name: /^Edit fallbacks of/ })).toHaveCount(0);
  await noViolations(page, "[data-limits]");
  await shoot(page, testInfo, "own-fixed");
  await more.getByRole("button", { name: /^Open below:/ }).click();
  await expect(page.locator('[data-route-loop="k-docs"]')).toBeInViewport();
  await expect(page.locator('[data-route-loop="k-docs"] .routes-loop-name')).toBeFocused();
  await edit(page, "k-api");
});

test("a default list that cannot be changed here keeps the older sections, and Accounts goes there", async ({ page, request }) => {
  await open(page, request, { setup: "default-fixed" });
  await expect(page.locator('[data-standard-rank="1"]')).toBeVisible();
  await page.goto("/s/dev/studio/accounts");
  await page.locator("[data-route-order-edit]").click();
  await expect(page.locator("#h-routes-standard")).toBeInViewport();
  await expect(editor(page)).toBeHidden();
});

test("when the default list is refused, its steps can be edited as an own list", async ({ page, request }, testInfo) => {
  const text = "Step 2 of the default list has more permission than its own list allowed: full. Give it these steps as a list of its own, and choose the permission there.";
  await open(page, request);
  await edit(page, "k-docs");
  await page.route(/\/limits\/prepare$/, (route) =>
    route.fulfill({ json: { schemaVersion: 1, preview: { loops: [{ key: "k-docs", title: "Example docs · Coordinator", change: "refused", before: "Codex GPT-5.3-Codex high", after: "", text, changes: [] }], allows: [], can: false } } }),
  );
  await editor(page).getByRole("button", { name: "Use the default list…" }).click();
  await expect(review(page)).toContainText(`Will not change. ${text}`);
  await noViolations(page, "#lp-review");
  await shoot(page, testInfo, "follow-refused");
  await review(page).getByRole("button", { name: "Edit as its own list" }).click();
  await expect(editor(page).locator(".lp-step")).toHaveCount(2);
  await expect(editor(page).locator(".lp-from")).toHaveText("Suggested. Nothing is saved until you review it.");
  await editor(page).getByRole("button", { name: "Edit: Sonnet 5.5 medium" }).click();
  await editor(page).getByRole("combobox", { name: "Permission", exact: true }).selectOption("accept-edits");
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  const body = (await sent).postDataJSON();
  expect(body.loops).toEqual(["k-docs"]);
  expect(body.steps.map((s) => s.permission)).toEqual([undefined, "accept-edits"]);
});

test("no Use the default list where there is none, and its state is said", async ({ page, request }) => {
  await open(page, request, { setup: "default-missing", also: ["routes-empty"] });
  await edit(page, "k-docs");
  await expect(editor(page).getByRole("button", { name: "Use the default list…" })).toHaveCount(0);
  await editor(page).getByRole("radio", { name: "Default list" }).check();
  await expect(editor(page).locator(".lp-from")).toHaveText("Not set up yet. Linked to account order on Accounts.");
});

test("accounts that cannot be added here are counted, with the command", async ({ page, request }) => {
  await page.route(/\/api\/v2\/routes(\?.*)?$/, async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), addAccountsOmitted: 2 } });
  });
  await open(page, request);
  await page.locator("[data-limits-edit]").click();
  await expect(editor(page).locator(".lp-omitted")).toHaveText("2 metered or local accounts are not listed. Add them with looptender routes add --billing.");
});

test("a retired loop keeps its settings, under Retired at the end", async ({ page, request }, testInfo) => {
  await open(page, request);
  const retired = view(page).locator("[data-limits-retired]");
  await expect(retired.locator("summary").first()).toHaveText("Retired (2)");
  await expect(retired).not.toHaveAttribute("open");
  await retired.locator("summary").first().click();
  await expect(retired.locator(".lp-gone h3")).toHaveText(["Example old · Coordinator", "Example past · Coordinator"].map((t) => new RegExp(t.split(" · ")[0])));
  await expect(row(page, "k-past").getByRole("button", { name: /^Edit/ })).toHaveCount(0);
  await row(page, "k-old").locator(".lp-extra > summary").click();
  await noViolations(page, "[data-limits]");
  await retired.scrollIntoViewIfNeeded();
  await shoot(page, testInfo, "retired");
  await row(page, "k-old").locator('[data-loop-reserve-input="k-old"]').fill("30");
  await row(page, "k-old").locator('[data-loop-reserve-save="k-old"]').click();
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(row(page, "k-old")).toContainText("30% of usage");
  await row(page, "k-old").getByRole("button", { name: /^Edit fallbacks of/ }).click();
  await expect(editor(page).locator(".lp-who summary")).toContainText("Example old");
});

test("Accounts opens the default list, and a loop's detail opens its row", async ({ page, request }) => {
  await open(page, request);
  await page.goto("/s/dev/studio/accounts");
  await page.locator("[data-route-order-edit]").click();
  await expect(editor(page).getByRole("radio", { name: "Default list" })).toBeChecked();
  await expect(editor(page).locator(".lp-step")).toHaveCount(2);
  await editor(page).getByRole("button", { name: "Cancel" }).click();
  await page.reload();
  await expect(view(page).locator(".lp-row").first()).toBeVisible();
  await expect(editor(page)).toBeHidden();

  await page.goto("/s/dev/studio/?loop=k-batch");
  await page.locator(".loop-detail [data-loop-routes-edit]").click();
  await expect(page).toHaveURL(/\/routes\?loop=k-batch$/);
  await expect(row(page, "k-batch")).toHaveAttribute("aria-current", "true");
  await expect(row(page, "k-batch")).toBeInViewport();
  await expect(row(page, "k-batch").locator(".lp-open")).toBeFocused();
  await expect(row(page, "k-batch").locator(".lp-more")).toBeVisible();
  await noViolations(page, "[data-limits]");
  await row(page, "k-batch").locator(".lp-open").click();
  await page.locator("[data-routes-refresh]").click();
  await expect(row(page, "k-batch").locator(".lp-more")).toBeHidden();

  await page.goto("/s/dev/studio/routes?loop=k-old");
  await expect(row(page, "k-old")).toBeInViewport();
  await expect(row(page, "k-old")).toHaveAttribute("aria-current", "true");
  await page.goto("/s/dev/studio/routes?loop=k-missing");
  await expect(page.locator("[data-limits] [data-no-such-loop]")).toHaveText("No such loop. Showing all loops.");
  await expect(view(page).locator("[aria-current]")).toHaveCount(0);
});

test("a device with no coordinators can still set its default list", async ({ page, request }) => {
  await page.route(/\/limits\/setup/, async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), loops: [] } });
  });
  await open(page, request, { plan: "empty" });
  await page.locator("[data-limits-edit]").click();
  await expect(editor(page).locator(".lp-step")).toHaveCount(2);
  expect((await reviewed(page)).default).toBe(true);
});

test("the old sections show only when the core lacks a replacement, for reading and for changing", async ({ page, request }) => {
  await open(page, request);
  await expect(old(page).filter({ visible: true })).toHaveCount(0);
  await expect(page.locator("[data-routes-timing-chip]")).toBeVisible();

  await open(page, request, { setup: "older" });
  await expect(page.locator('[data-standard-rank="1"]')).toBeVisible();
  await expect(page.locator('[data-route-loop="k-api"]')).toBeVisible();
  await expect(page.locator("[data-routes-preview-section]")).toBeHidden();
  await expect(page.locator("[data-limits-edit]")).toHaveCount(0);

  await request.post("/fixture/limits-plan?value=older");
  await page.goto("/s/dev/studio/routes#h-routes-loops");
  await page.reload();
  await expect(page.locator("#h-routes-loops")).toBeInViewport();
  await expect(page.locator("[data-routes-preview-section]")).toBeVisible();
  await expect(view(page)).toBeHidden();
});

test("an archived loop's list does not keep the older sections", async ({ page, request }) => {
  await page.route(/\/limits\/setup/, async (route) => {
    const response = await route.fetch();
    const doc = await response.json();
    doc.loops = doc.loops.map((l) => (l.key === "k-past" ? { ...l, list: "own", can: false, text: "It is archived." } : l));
    await route.fulfill({ response, json: doc });
  });
  await open(page, request);
  await expect(row(page, "k-docs")).toBeVisible();
  await expect(old(page).filter({ visible: true })).toHaveCount(0);
});

test("a failed read does not bring the old sections back, and a session that cannot change has no dead link", async ({ page, request }) => {
  await page.route(/\/limits\/setup/, (route) => route.fulfill({ status: 500, body: "" }));
  await open(page, request);
  await expect(view(page).locator(".lp-row").first()).toBeVisible();
  await expect(old(page).filter({ visible: true })).toHaveCount(0);
  await page.unroute(/\/limits\/setup/);
  for (const also of ["changes?value=remote", "changes?value=controls", "person?value=false"]) {
    await open(page, request, { also: [also] });
    await expect(old(page).filter({ visible: true })).toHaveCount(0);
    await row(page, "k-docs").locator(".lp-open").click();
    await expect(row(page, "k-docs").locator(".lp-more")).toContainText("Own list");
    await expect(row(page, "k-docs").locator(".lp-more").getByText("Edit", { exact: true })).toHaveCount(0);
  }
});

for (const scheme of ["light", "dark"]) {
  test(`a new step's fields look like Studio's other fields, in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request);
    await page.locator("[data-limits-edit]").click();
    await editor(page).getByRole("button", { name: "Add step" }).click();
    const fields = editor(page).locator(".lp-form :is(select, input[type=text])");
    await expect(fields).toHaveCount(5);
    await expect(fields.nth(1)).toBeFocused();
    await expect(editor(page).getByRole("combobox", { name: "Model", exact: true }).locator("option:checked")).toHaveText("Choose");
    const looks = await fields.evaluateAll((all) =>
      all.map((field) => {
        const probe = document.createElement("i");
        probe.style.cssText = "color:var(--fg);background:var(--bg)";
        document.body.append(probe);
        const want = getComputedStyle(probe);
        const have = getComputedStyle(field);
        const same = have.color === want.color && have.backgroundColor === want.backgroundColor;
        probe.remove();
        return [have.paddingInlineStart, same];
      }),
    );
    expect(looks).toEqual(looks.map(() => ["10px", true]));
    await editor(page).locator(".lp-form").evaluate((n) => n.scrollIntoView({ block: "center" }));
    await shoot(page, testInfo, `add-step-${scheme}`);
  });
}

test("the new field, the two buttons and retired loops fit every width @layout", async ({ page, request }, testInfo) => {
  await open(page, request, { setup: "early" });
  await view(page).locator("[data-limits-retired] > summary").evaluate((b) => b.click());
  await row(page, "k-old").locator(".lp-extra > summary").evaluate((b) => b.click());
  await row(page, "k-docs").locator(".lp-open").evaluate((b) => b.click());
  await row(page, "k-docs").getByRole("button", { name: /^Edit fallbacks of/ }).evaluate((b) => b.click());
  await editor(page).locator('[data-at="edit-0"]').evaluate((b) => b.click());
  for (const width of [320, 390, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    const out = await page.evaluate(() =>
      ["#lp-edit", "[data-limits-retired]"].map((q) => {
        const root = document.querySelector(q);
        const edge = root.getBoundingClientRect();
        return [...root.querySelectorAll("*")].filter((n) => n.getClientRects().length && !n.closest(".visually-hidden") && n.getBoundingClientRect().right > edge.right + 1).length;
      }),
    );
    expect(out, String(width)).toEqual([0, 0]);
    await shoot(page, testInfo, `moves-${width}`);
  }
});
