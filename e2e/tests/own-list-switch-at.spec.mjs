import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const routesRead = /\/api\/v2\/routes(\?.*)?$/;
const second = "Claude Code · claude-sonnet-5-5 (medium)";

async function open(page, request, { fixture = [], edit } = {}) {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  for (const path of fixture) await request.post(`/fixture/${path}`);
  if (edit) {
    await page.route(routesRead, async (route) => {
      const response = await route.fetch();
      const doc = await response.json();
      edit(doc.loops.find((l) => l.key === "k-docs"), doc);
      await route.fulfill({ response, json: doc });
    });
  }
  await page.goto("/s/dev/studio/routes");
  await expect(page.locator("[data-routes-mode-note]")).toBeVisible();
  const card = page.locator('[data-route-loop="k-docs"]');
  return {
    card,
    input: (rank) => card.locator(`[data-route-switch-input="${rank}"]`),
    set: (rank) => card.locator(`[data-route-switch-save="${rank}"]`),
    row: (rank) => card.locator(".routes-fb-item").nth(rank - 2),
    dialog: page.locator("#review"),
    confirm: page.locator("#review-confirm"),
    summary: page.locator("#review-summary"),
  };
}

async function prepared(page, ui, rank) {
  const [req] = await Promise.all([page.waitForRequest("**/api/v2/routes/prepare"), ui.set(rank).click()]);
  return req.postDataJSON();
}

async function changeElsewhere(request, body) {
  const { form } = await (await request.get("/s/dev/api/v2/")).json();
  const send = async (step, header, data) =>
    (await request.post(`/s/dev/api/v2/routes/${step}`, { headers: { "X-Keepgoing-Form": header }, data })).json();
  const { preview } = await send("prepare", form, { loop: "k-docs", ...body });
  const { result } = await send("confirm", preview.form, { action: body.action, loop: "k-docs" });
  expect(result.outcome).toBe("done");
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

test("a route's switch-at value on a loop's own list is set in one review", async ({ page, request }, testInfo) => {
  const ui = await open(page, request);
  const posts = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().includes("/api/v2/routes/")) posts.push(r.url());
  });
  await expect(ui.input(2)).toHaveValue("80");
  await expect(ui.input(3)).toHaveValue("");
  await ui.input(3).fill("55");
  await ui.input(2).fill("70");
  await ui.input(2).blur();
  expect(posts).toEqual([]);
  await ui.card.scrollIntoViewIfNeeded();
  await shoot(page, testInfo, "own-list");

  expect(await prepared(page, ui, 2)).toEqual({
    action: "ladder",
    loop: "k-docs",
    order: ["primary", "claude-sonnet-b", "codex-high-a"],
    disabled: [],
    switchAt: { "claude-sonnet-b": 0.7 },
    expectedRevision: "loop-k-docs-rev-1",
  });
  await expect(ui.input(3)).toHaveValue("");
  await expect(ui.confirm).toBeEnabled();
  await expect(ui.summary).toHaveText(`Switch at for ${second}: 80% → 70%.`);
  await shoot(page, testInfo, "own-list-review");
  const [confirmed] = await Promise.all([page.waitForRequest("**/api/v2/routes/confirm"), ui.confirm.click()]);
  expect(confirmed.postDataJSON()).toEqual({ action: "ladder", loop: "k-docs" });
  await expect(ui.dialog).toBeHidden();
  await expect(ui.input(2)).toHaveValue("70");
  await expect(ui.input(3)).toHaveValue("");
  await expect(page.locator('[data-standard-rank="1"] [data-route-switch-input]')).toHaveValue("85");
});

test("an empty switch-at value means no early switch, and cancelling saves nothing", async ({ page, request }) => {
  const ui = await open(page, request);
  await ui.input(2).fill("");
  expect((await prepared(page, ui, 2)).switchAt).toEqual({});
  await expect(ui.summary).toHaveText(`Switch at for ${second}: 80% → no early switch.`);
  await page.locator("#review-cancel").click();
  await page.locator("[data-routes-refresh]").click();
  await expect(ui.input(2)).toHaveValue("80");

  await ui.input(2).fill("");
  await prepared(page, ui, 2);
  await ui.confirm.click();
  await expect(ui.dialog).toBeHidden();
  await expect(ui.input(2)).toHaveValue("");
});

test("other routes keep their exact values and a route that is off stays off", async ({ page, request }) => {
  const ui = await open(page, request, {
    edit: (loop) => {
      loop.routes[0].switchAt = 0.855;
      loop.routes[1].disabled = true;
      loop.first.switchAt = 0.9;
    },
  });
  await expect(ui.card).toContainText("claude-sonnet-5-5 (medium) · switch 90%");
  await expect(ui.input(2)).toHaveValue("86");
  await ui.input(3).fill("75");
  const body = await prepared(page, ui, 3);
  expect(body.disabled).toEqual(["codex-high-a"]);
  expect(body.switchAt).toEqual({ "claude-sonnet-b": 0.855, "codex-high-a": 0.75 });
  await page.locator("#review-cancel").click();
  await ui.input(3).fill("");
  expect((await prepared(page, ui, 2)).switchAt).toEqual({ "claude-sonnet-b": 0.855 });
});

test("a review names another route whose saved 100% the core stores as no early switch", async ({ page, request }) => {
  const ui = await open(page, request, { edit: (loop) => (loop.routes[1].switchAt = 1) });
  await ui.input(2).fill("70");
  expect((await prepared(page, ui, 2)).switchAt).toEqual({ "claude-sonnet-b": 0.7 });
  await expect(ui.summary).toHaveText(
    `Switch at for ${second}: 80% → 70%. Switch at for Codex · gpt-5.3-codex (high): 100% → no early switch.`,
  );
});

test("a value outside 0 to 100, or not a whole number, opens no review", async ({ page, request }) => {
  const ui = await open(page, request);
  for (const value of ["101", "-1", "70.5"]) {
    await ui.input(2).fill(value);
    await ui.set(2).click();
    await expect(ui.dialog).toBeHidden();
  }
  await ui.input(2).fill("");
  await ui.input(2).pressSequentially("-");
  await ui.set(2).click();
  await expect(ui.dialog).toBeHidden();
});

test("a list changed elsewhere is read again before another review", async ({ page, request }) => {
  const ui = await open(page, request);
  await changeElsewhere(request, {
    action: "ladder",
    order: ["primary", "claude-sonnet-b", "codex-high-a"],
    switchAt: { "claude-sonnet-b": 0.6 },
  });
  await ui.input(2).fill("70");
  expect((await prepared(page, ui, 2)).expectedRevision).toBe("loop-k-docs-rev-1");
  await expect(page.locator("#review-result")).toContainText("Routes changed elsewhere");
  await expect(ui.confirm).toBeHidden();
  await expect(ui.input(2)).toHaveValue("60");
  await page.locator("#review-cancel").click();

  await ui.input(2).fill("70");
  expect((await prepared(page, ui, 2)).expectedRevision).toBe("loop-k-docs-rev-2");
  await expect(ui.summary).toHaveText(`Switch at for ${second}: 60% → 70%.`);
  await changeElsewhere(request, { action: "off", id: "codex-high-a" });
  await ui.confirm.click();
  await expect(ui.confirm).toHaveText("Review again");
  await ui.confirm.click();
  await expect(ui.confirm).toBeHidden();
  await expect(ui.input(2)).toHaveValue("60");
  await expect(ui.row(3)).toContainText("Off");
});

test("a loop that follows the standard list says where its switch-at values are edited", async ({ page, request }) => {
  await open(page, request);
  const follower = page.locator('[data-route-loop="k-api"]');
  await expect(follower.locator("[data-route-switch-input]")).toHaveCount(0);
  await expect(follower.locator(".routes-fb-item").first()).toContainText("switch 85%");
  await expect(follower.locator('[data-route-switch-note="standard"]')).toHaveText("Edit switch values in Standard routes.");
  await follower.locator('[data-route-switch-note="standard"] a').click();
  await expect(page).toHaveURL(/\/routes#h-routes-standard$/);
});

test("a route the control cannot change shows its value alone", async ({ page, request }) => {
  const ui = await open(page, request, {
    edit: (loop) => {
      loop.routes[1].provider = "cursor";
      loop.routes[1].providerName = "Grok Build";
      loop.routes[1].switchAt = 0.9;
    },
  });
  await expect(ui.input(2)).toBeVisible();
  await expect(ui.input(3)).toHaveCount(0);
  await expect(ui.row(3)).toContainText("switch 90%");
});

for (const [name, edit] of [
  ["runs on a route no longer in its list", (loop) => (loop.routes[0].notInList = true)],
  ["cannot be changed now", (loop) => (loop.canReason = "ownership_or_transfer")],
  ["comes without a revision", (loop) => delete loop.revision],
]) {
  test(`a loop that ${name} shows its switch-at values without the control`, async ({ page, request }) => {
    const ui = await open(page, request, { edit });
    await expect(ui.row(2)).toContainText("switch 80%");
    await expect(ui.card.locator("[data-route-switch-input], [data-route-switch-note]")).toHaveCount(0);
  });
}

for (const step of ["changes?value=off", "changes?value=controls", "changes?value=remote", "person?value=false"]) {
  test(`a session with ${step} shows switch-at values without the control`, async ({ page, request }) => {
    const ui = await open(page, request, { fixture: [step] });
    await expect(page.locator("[data-routes-mode-note]")).toHaveText("Read-only");
    await expect(ui.row(2)).toContainText("switch 80%");
    await expect(page.locator("[data-route-switch-input], [data-route-switch-note]")).toHaveCount(0);
  });
}

test("the switch-at control fits and has no accessibility violations @layout", async ({ page, request }) => {
  const ui = await open(page, request);
  await expect(ui.input(2)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
  const { violations } = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
});
