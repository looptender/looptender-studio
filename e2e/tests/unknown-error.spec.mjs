import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const question = "q_00000000000000000000000000000001";
const snapshotRead = /\/api\/v2\/?$/;

async function open(page, request, value, { path = "?loop=k-site", person, changes } = {}) {
  await request.post("/fixture/reset");
  if (person) await request.post(`/fixture/person?value=${person}`);
  if (changes) await request.post(`/fixture/changes?value=${changes}`);
  await request.post(`/fixture/unknown-error?value=${value}`);
  const info = page.waitForResponse((r) => snapshotRead.test(r.url()));
  await page.goto(`/s/dev/studio/${path}`);
  await info;
  const detail = page.locator(".loop-detail");
  await expect(detail).toBeVisible();
  return {
    detail,
    error: detail.locator("[data-unknown-error]"),
    answer: detail.getByRole("button", { name: "Treat it as a limit…" }),
    again: detail.getByRole("button", { name: "Try again…" }),
    primary: detail.locator(".btn.primary"),
    dialog: page.locator("#review"),
    confirm: page.locator("#review-confirm"),
    result: page.locator("#review-result"),
  };
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}.png`) });
}

test.afterAll(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const path of ["?loop=k-site", "work?loop=k-site"]) {
  test(`an error is treated as a limit after one review, from ${path}`, async ({ page, request }, testInfo) => {
    const ui = await open(page, request, "limit", { path });
    await expect(ui.error).toContainText("HTTP 429");
    await expect(ui.error).toContainText("It looks like a limit.");
    await shoot(page, testInfo, `detail-${path.startsWith("work") ? "work" : "overview"}`);
    const [prepare] = await Promise.all([page.waitForRequest("**/loops/k-site/prepare"), ui.answer.click()]);
    expect(prepare.postDataJSON()).toEqual({ action: "resume", asLimit: question });
    await expect(ui.confirm).toHaveText("Treat it as a limit");
    await expect(ui.dialog).toContainText("The next check steps down from claude-opus-5-5 to claude-sonnet-5-5, on the same account, claude-b.");
    await expect(ui.dialog).toContainText("It counts as a usage limit once, for this error only. The counts of re-prompts and nudges start over.");
    await expect(ui.dialog).not.toContainText("Ends the wait");
    await expect(ui.dialog).toContainText("It creates no new BB thread.");
    await shoot(page, testInfo, `review-${path.startsWith("work") ? "work" : "overview"}`);
    const [confirm] = await Promise.all([page.waitForRequest("**/loops/k-site/confirm"), ui.confirm.click()]);
    expect(confirm.postDataJSON()).toEqual({ action: "resume" });
    await expect(ui.dialog).toBeHidden();
    await expect(ui.error).toHaveCount(0);
    await expect(ui.detail.locator('[data-action="resume"]')).toHaveCount(0);
  });
}

test("Try again is a plain resume and says nothing about a limit", async ({ page, request }) => {
  const ui = await open(page, request, "limit");
  const [prepare] = await Promise.all([page.waitForRequest("**/loops/k-site/prepare"), ui.again.click()]);
  expect(prepare.postDataJSON()).toEqual({ action: "resume" });
  await expect(ui.confirm).toHaveText("Try again");
});

test("a question that changed before the review closes the answer and reads the loop again", async ({ page, request }) => {
  const ui = await open(page, request, "limit");
  await request.post("/fixture/unknown-error?value=replaced");
  await ui.answer.click();
  await expect(ui.result).toContainText("another one is open now. Nothing was changed.");
  await expect(ui.confirm).toBeHidden();
  await expect(page.locator('[data-as-limit="q_00000000000000000000000000000002"]')).toHaveCount(1);
});

test("a question that closed before the confirm changes nothing", async ({ page, request }, testInfo) => {
  const ui = await open(page, request, "limit");
  await ui.answer.click();
  await expect(ui.confirm).toHaveText("Treat it as a limit");
  await request.post("/fixture/unknown-error?value=closed");
  await ui.confirm.click();
  await expect(ui.result).toContainText("Nothing was changed.");
  await expect(ui.confirm).toBeHidden();
  await expect(ui.error).toHaveCount(0);
  await shoot(page, testInfo, "closed");
});

test("a window that has reset since is said, and the other answer stays", async ({ page, request }) => {
  const ui = await open(page, request, "limit");
  await request.post("/fixture/unknown-error?value=window-reset");
  await ui.answer.click();
  await expect(ui.result).toContainText("That window has reset. Try again instead.");
  await expect(ui.confirm).toBeHidden();
  await expect(ui.again).toBeAttached();
});

test("an answer that could not be saved says so", async ({ page, request }) => {
  const ui = await open(page, request, "limit");
  await ui.answer.click();
  await expect(ui.confirm).toHaveText("Treat it as a limit");
  await request.post("/fixture/unknown-error?value=unsaved");
  await ui.confirm.click();
  await expect(ui.result).toContainText("could not be saved");
  await expect(ui.answer).toBeAttached();
});

test("an unread usage is said, never shown as a number", async ({ page, request }, testInfo) => {
  const ui = await open(page, request, "unread");
  await expect(ui.error).toContainText("Usage not read (timed out).");
  await expect(ui.error).not.toContainText("%");
  await expect(ui.answer).toBeVisible();
  await expect(ui.primary).toHaveText("Try again…");
  await shoot(page, testInfo, "unread");
});

test("the two answers sit together, one is filled and nothing below repeats or contradicts them", async ({ page, request }) => {
  let ui = await open(page, request, "limit");
  await expect(ui.answer).toBeVisible();
  await expect(ui.primary).toHaveText("Treat it as a limit…");
  await expect(ui.error.getByRole("button")).toHaveText(["Treat it as a limit…", "Try again…"]);
  await expect(ui.detail.getByRole("button", { name: "Resume…" })).toHaveCount(0);
  await expect(ui.detail.locator("[data-at-limit]")).toHaveCount(0);
  ui = await open(page, request, "no-fields");
  await expect(ui.error.getByText("Error", { exact: true })).toHaveCount(0);
  ui = await open(page, request, "");
  await expect(ui.detail.getByRole("button", { name: "Resume…" })).toHaveCount(1);
  await expect(ui.detail.getByRole("button", { name: "Try again…" })).toHaveCount(0);
});

test("the answer is offered only by the question and only to a person's local session", async ({ page, request }) => {
  let ui = await open(page, request, "not-offered");
  await expect(ui.error).toBeVisible();
  await expect(ui.answer).toHaveCount(0);
  ui = await open(page, request, "");
  await expect(ui.error).toHaveCount(0);
  for (const limits of [{ person: "false" }, { changes: "off" }, { changes: "remote" }]) {
    ui = await open(page, request, "limit", limits);
    await expect(ui.error).toBeVisible();
    await expect(page.locator('body[data-person="false"], body[data-mode="remote"]')).toHaveCount(1);
    await expect(ui.answer).toBeHidden();
  }
  ui = await open(page, request, "limit", { changes: "controls" });
  await expect(ui.answer).toBeVisible();
});

test("the reset is in the person's own time zone", async ({ browser, request }) => {
  const context = await browser.newContext({ timezoneId: "Asia/Bangkok" });
  const page = await context.newPage();
  const ui = await open(page, request, "limit");
  const time = ui.error.locator("time");
  const iso = await time.getAttribute("datetime");
  const local = new Date(iso).toLocaleTimeString("en-US", { hour: "2-digit", minute: "2-digit", timeZone: "Asia/Bangkok" });
  await expect(time).toContainText(local);
  await expect(ui.error).not.toContainText("UTC");
  await context.close();
});

test("after an update the focus stays on the button that had it", async ({ page, request }) => {
  const ui = await open(page, request, "limit");
  for (const button of [ui.again, ui.answer]) {
    await button.focus();
    await page.evaluate(() => {
      document.querySelector("[data-unknown-error]").dataset.old = "true";
    });
    await request.post("/fixture/host?level=ok");
    await expect(page.locator("[data-unknown-error][data-old]")).toHaveCount(0);
    await expect(button).toBeFocused();
  }
});

test("the answer passes axe and fits a narrow screen", async ({ page, request }) => {
  const ui = await open(page, request, "limit");
  await expect(ui.answer).toBeVisible();
  const { violations } = await new AxeBuilder({ page }).include("[data-unknown-error]").withTags(wcag).analyze();
  expect(violations).toEqual([]);
  await page.setViewportSize({ width: 320, height: 700 });
  expect(await ui.detail.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
});
