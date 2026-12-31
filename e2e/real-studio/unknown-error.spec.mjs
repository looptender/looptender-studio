import { mkdirSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "@playwright/test";

let page0, key;

async function act(request, name) {
  expect((await request.post(`/act/${name}`)).ok()).toBe(true);
}

async function answered(request) {
  return (await request.get("/answer")).text();
}

async function open(page, request, { path = "studio/", person = true, ...acts } = {}) {
  await act(request, "ask");
  for (const name of acts.then || []) await act(request, name);
  if (!person) await page.context().addCookies([{ name: "not-a-person", value: "true", url: process.env.CORE_URL }]);
  const info = page.waitForResponse((r) => /\/api\/v2\/?$/.test(r.url()));
  await page.goto(`${page0}${path}?loop=${key}`);
  await info;
  const detail = page.locator(".loop-detail");
  return {
    detail,
    error: detail.locator("[data-unknown-error]"),
    answer: detail.getByRole("button", { name: "Treat it as a limit…" }),
    again: detail.getByRole("button", { name: "Try again…" }),
    dialog: page.locator("#review"),
    confirm: page.locator("#review-confirm"),
    result: page.locator("#review-result"),
  };
}

async function shoot(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `core-${testInfo.project.name}-${name}.png`) });
}

const say = async (ui, what) => console.log(`--- ${what}\n${(await ui.dialog.innerText()).replace(/\n+/g, "\n")}`);

test.beforeAll(async ({ request }) => {
  [page0, key] = (await (await request.get("/where")).text()).split(" ");
  if (!page0.endsWith("/")) page0 += "/";
});

for (const path of ["studio/", "studio/work"]) {
  test(`the real core records the limit answer, from ${path}`, async ({ page, request }, testInfo) => {
    const ui = await open(page, request, { path });
    await expect(ui.error).toContainText("example_new_code");
    await expect(ui.error).toContainText("It looks like a limit");
    await expect(ui.error).not.toContainText("T00:00:00Z");
    await expect(ui.detail).toContainText("Looptender does not recognise this error.");
    await expect(page.locator("body")).not.toContainText("seven_day");
    console.log(`--- detail\n${(await ui.error.innerText()).replace(/\n+/g, "\n")}`);
    await shoot(page, testInfo, `detail-${path === "studio/" ? "overview" : "work"}`);
    await ui.answer.click();
    await expect(ui.confirm).toHaveText("Treat it as a limit");
    await expect(ui.dialog).toContainText("It counts as a usage limit once, for this error only. The counts of re-prompts and nudges start over.");
    await expect(ui.dialog).not.toContainText("Ends the wait");
    await expect(ui.dialog).not.toContainText("T00:00:00Z");
    await say(ui, "as a limit");
    await shoot(page, testInfo, "review");
    expect(await answered(request)).toContain("answered=false waiting=true");
    await ui.confirm.click();
    await expect(ui.dialog).toBeHidden();
    expect(await answered(request)).toContain("answered=true waiting=false");
    await expect(ui.error).toHaveCount(0);
  });
}

test("Try again resumes and records no limit answer", async ({ page, request }) => {
  const ui = await open(page, request);
  await ui.again.click();
  await expect(ui.confirm).toHaveText("Try again");
  await expect(ui.dialog).toContainText("Ends the wait for your answer.");
  await say(ui, "try again");
  await ui.confirm.click();
  await expect(ui.dialog).toBeHidden();
  expect(await answered(request)).toContain("answered=false waiting=false");
});

for (const [name, sentence] of [["replace", "another one is open now"], ["close", "is closed or another one"], ["window-reset", "That window has reset. Try again instead."], ["unsaved", "could not be saved"]]) {
  test(`${name} between the review and the confirm changes nothing`, async ({ page, request }) => {
    const ui = await open(page, request);
    await ui.answer.click();
    await expect(ui.confirm).toHaveText("Treat it as a limit");
    await act(request, name);
    await ui.confirm.click();
    await expect(ui.result).toContainText(sentence);
    await expect(ui.result).toContainText("Nothing was changed");
    await expect(ui.confirm).toBeHidden();
    expect(await answered(request)).toContain("waiting=true");
  });
}

test("a question that changed before the review is refused there", async ({ page, request }) => {
  const ui = await open(page, request);
  const old = await ui.answer.getAttribute("data-as-limit");
  await act(request, "replace");
  await ui.answer.click();
  await expect(ui.result).toContainText("another one is open now");
  await expect(ui.confirm).toBeHidden();
  await expect(ui.answer).not.toHaveAttribute("data-as-limit", old);
});

for (const [name, sentence, blocks] of [["stopped", "This also ends the stop.", 0], ["paused", "This also ends the pause.", 1], ["off", "Supervision is off for this loop, so nothing happens until it is enabled.", 0]]) {
  test(`a loop that is ${name} ${blocks ? "still asks" : "asks nothing"}, and the review of one ${name} since says so`, async ({ page, request }) => {
    let ui = await open(page, request, { then: [name] });
    await expect(ui.detail).toBeVisible();
    await expect(ui.error).toHaveCount(blocks);
    ui = await open(page, request);
    await act(request, name);
    await ui.answer.click();
    await expect(ui.dialog).toContainText(sentence);
    await say(ui, name);
  });
}

test("the answer is not offered without it, nor to a session no person opened", async ({ page, request }) => {
  let ui = await open(page, request, { then: ["not-offered"] });
  await expect(ui.again).toBeVisible();
  await expect(ui.answer).toHaveCount(0);
  ui = await open(page, request, { person: false });
  await expect(ui.error).toBeVisible();
  await expect(page.locator('body[data-person="false"]')).toHaveCount(1);
  await expect(ui.answer).toBeHidden();
});
