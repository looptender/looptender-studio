import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const prompt = "Summarise yesterday's changes in five lines.\n\n  Keep this indent.\n";
const command = "looptender schedule daemon";
const neverRan = "No schedule executor has ever run on the computer running Looptender, so no schedule runs, even when enabled.";

test.use({ timezoneId: "Europe/Berlin" });

async function open(page, request, setup = [], at = "") {
  await request.post(`/fixture/reset${at ? `?at=${at}` : ""}`);
  for (const path of setup) await request.post(path);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto(studio + "schedules");
}

async function openDialog(page) {
  await page.getByRole("button", { name: "Add schedule", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Add schedule" })).toBeVisible();
  await expect(page.locator("#sched-add-prepare")).toBeEnabled();
}

function field(page, name, options) {
  return page.locator("#sched-add-form").getByLabel(name, options);
}

async function fill(page, name = "Example digest") {
  await field(page, "Name", { exact: true }).fill(name);
  await field(page, "Prompt", { exact: true }).fill(prompt);
}

async function reviewed(page) {
  const sent = page.waitForRequest("**/schedules/add/prepare");
  await page.locator("#sched-add-prepare").click();
  const body = (await sent).postDataJSON();
  await expect(page.locator("#sched-add-review")).toBeVisible();
  return body;
}

async function saved(page, request) {
  const doc = await (await request.get("/s/dev/api/v2/schedules?identifiers=1")).json();
  return doc.schedules.filter((s) => s.id.startsWith("sch_"));
}

async function noViolations(page) {
  const results = await new AxeBuilder({ page }).include("#sched-add-dialog").withTags(wcag).analyze();
  expect(results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

async function fits(page) {
  const wide = await page.evaluate(() => {
    const dialog = document.querySelector("#sched-add-dialog");
    return { page: document.documentElement.scrollWidth - innerWidth, dialog: dialog.scrollWidth - dialog.clientWidth };
  });
  expect(wide.page).toBeLessThanOrEqual(0);
  expect(wide.dialog).toBeLessThanOrEqual(0);
}

async function shoot(page, testInfo, name) {
  const file = `${testInfo.project.name}-schedule-add-${name}.png`;
  await page.screenshot({ path: testInfo.outputPath(file) });
  if (process.env.SCREENSHOT_DIR) {
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, file) });
  }
}

for (const scheme of ["light", "dark"]) {
  test(`@layout a typed prompt becomes a saved, disabled schedule in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request);
    await openDialog(page);
    await expect(page.locator("#sched-add-form [data-sched-add-executor]")).toBeHidden();
    await fill(page);
    await expect(page.locator("#sched-add-words")).toHaveText("Every day at 09:00, Europe/Berlin time. Keeps this local time when the clocks change.");
    await expect(page.locator("#sched-add-chosen")).toHaveText("Runs the latest missed one · Stops after 30 min · Typed prompt");
    await noViolations(page);
    await fits(page);
    await shoot(page, testInfo, `${scheme}-form`);

    const body = await reviewed(page);
    expect(body).toEqual({
      name: "Example digest", route: "claude-sonnet", workdir: "/workspace/example-api", promptText: prompt,
      trigger: { kind: "cron", cron: "0 9 * * *", timezone: "Europe/Berlin" }, missed: "coalesce", timeout: "30m",
    });
    await expect(page.locator("#sched-add-review-title")).toBeFocused();
    await expect(page.locator("#sched-add-review-lines li")).toHaveCount(9);
    await expect(page.locator("#sched-add-review-lines li").first()).toHaveText("Saves this schedule disabled. Nothing runs until you enable it in a separate review.");
    await expect(page.locator("#sched-add-review-facts")).toContainText("Every day at 09:00, Europe/Berlin time");
    expect(await page.locator("#sched-add-review-prompt").textContent()).toBe(prompt);
    await noViolations(page);
    await fits(page);
    await shoot(page, testInfo, `${scheme}-review`);
    expect(await saved(page, request)).toHaveLength(0);

    const enabling = [];
    page.on("request", (req) => req.url().endsWith("/schedules/prepare") && enabling.push(req));
    await page.getByRole("button", { name: "Add disabled schedule" }).click();
    await expect(page.locator("#sched-add-result-title")).toHaveText("Saved, disabled");
    await expect(page.locator("#sched-add-result-title")).toBeFocused();
    await expect(page.locator("#sched-add-result-text")).toContainText("It is disabled; review and enable it on Schedules.");
    await noViolations(page);
    const [item] = await saved(page, request);
    expect(item).toMatchObject({ name: "Example digest", enabled: false, state: "disabled" });
    expect(enabling).toHaveLength(0);
    expect(await page.evaluate(() => sessionStorage.getItem("looptender-add-schedule"))).toBeNull();

    await page.getByRole("button", { name: "Review and enable…" }).click();
    await expect(page.locator("#review-title")).toHaveText('Enable schedule "Example digest"?');
    expect(enabling[0].postDataJSON()).toEqual({ action: "enable", id: item.id, revision: item.revision });
    expect((await saved(page, request))[0].enabled).toBe(false);
    await page.locator("#review-cancel").click();
    await expect(page.locator(`.schedule-row[data-schedule-id="${item.id}"]`)).toContainText("Disabled");
  });
}

const timings = [
  ["daily", async (page) => field(page, "Time", { exact: true }).fill("07:05"), { kind: "cron", cron: "5 7 * * *", timezone: "Europe/Berlin" }, "Every day at 07:05, Europe/Berlin time."],
  ["weekdays", async (page) => field(page, "Time zone").fill("America/New_York"), { kind: "cron", cron: "0 9 * * 1-5", timezone: "America/New_York" }, "Monday to Friday at 09:00, America/New_York time."],
  ["weekly", async (page) => field(page, "Day", { exact: true }).selectOption("Sunday"), { kind: "cron", cron: "0 9 * * 0", timezone: "Europe/Berlin" }, "Every Sunday at 09:00, Europe/Berlin time."],
  ["hours", async (page) => field(page, "Hours between runs").fill("8"), { kind: "every", every: "8h" }, "Every 8 hours, counted from your review."],
  ["cron", async (page) => page.getByRole("textbox", { name: "Cron expression" }).fill("30 6 1 * *"), { kind: "cron", cron: "30 6 1 * *", timezone: "Europe/Berlin" }, "Cron 30 6 1 * *, Europe/Berlin time. The review shows the next runs."],
];

for (const [repeat, set, trigger, words] of timings) {
  test(`${repeat} timing says when it runs and sends that trigger`, async ({ page, request }) => {
    await open(page, request);
    await openDialog(page);
    await fill(page);
    await field(page, "Repeats").selectOption(repeat);
    await set(page);
    await expect(page.locator("#sched-add-words")).toContainText(words);
    expect((await reviewed(page)).trigger).toEqual(trigger);
    await expect(page.locator("#sched-add-review-facts .sched-add-runs li")).toHaveCount(3);
  });
}

test("a daily time keeps its local hour across a clock change", async ({ page, request }) => {
  await open(page, request, [], "2026-03-27T10:00:00Z");
  await openDialog(page);
  await fill(page);
  expect((await reviewed(page)).trigger).toEqual({ kind: "cron", cron: "0 9 * * *", timezone: "Europe/Berlin" });
  const runs = page.locator("#sched-add-review-facts .sched-add-runs li");
  await expect(runs.nth(0)).toHaveText(/Sat, Mar 28, 2026, 09:00 GMT\+1/);
  await expect(runs.nth(1)).toHaveText(/Sun, Mar 29, 2026, 09:00 GMT\+2/);
  await expect(runs.nth(2)).toHaveText(/Mon, Mar 30, 2026, 09:00 GMT\+2/);
});

test("more options send a start time, a prompt file, the missed rule and the time limit", async ({ page, request }, testInfo) => {
  await open(page, request, [], "2026-03-27T10:00:00Z");
  await openDialog(page);
  await field(page, "Name", { exact: true }).fill("Example digest");
  await field(page, "Repeats").selectOption("hours");
  await page.locator("#sched-add-more > summary").click();
  await field(page, "Start time").fill("2026-03-30T09:00");
  await field(page, "Missed runs").selectOption("skip");
  await field(page, "Time limit, in minutes").fill("90");
  await field(page, "A file on this device").check();
  await field(page, "Prompt file path").fill("/workspace/prompts/digest.md");
  await field(page, "Folder", { exact: true }).selectOption({ label: "Another folder…" });
  await field(page, "Folder path").fill("/workspace/example-app");
  await field(page, "Route", { exact: true }).selectOption("codex-high");
  await expect(page.locator("#sched-add-prompt")).toBeHidden();
  await expect(page.locator("#sched-add-chosen")).toHaveText("Skips missed runs · Stops after 90 min · Prompt from a file · Start time set");
  await expect(page.locator("#sched-add-words")).toContainText("Every 6 hours, counted from Mon, Mar 30, 2026, 09:00 GMT+2 (Europe/Berlin).");
  await noViolations(page);
  await fits(page);
  await shoot(page, testInfo, "more-options");
  expect(await reviewed(page)).toEqual({
    name: "Example digest", route: "codex-high", workdir: "/workspace/example-app", promptFile: "/workspace/prompts/digest.md",
    trigger: { kind: "every", every: "6h", anchor: "2026-03-30T07:00:00Z" }, missed: "skip", timeout: "90m",
  });
  await expect(page.locator("#sched-add-review-prompt")).toBeHidden();
  await expect(page.locator("#sched-add-review-file")).toContainText("/workspace/prompts/digest.md");
  await expect(page.locator("#sched-add-review-file")).toContainText(/[0-9a-f]{64}/);
  await expect(page.locator("#sched-add-review-lines li[data-caveat]")).toHaveText(["Caution: The route's effort, high, is not passed to a scheduled Codex session in this version; the account's own setting applies."]);
});

test("entries Studio can check are caught at their field before anything is sent", async ({ page, request }) => {
  await open(page, request);
  await openDialog(page);
  const sent = [];
  page.on("request", (req) => req.method() === "POST" && sent.push(req));
  const review = page.locator("#sched-add-prepare");
  const at = async (field, input, text) => {
    await review.click();
    await expect(page.locator(`#sched-add-${field}-error`)).toContainText(text);
    await expect(input).toBeFocused();
    await expect(input).toHaveAttribute("aria-invalid", "true");
  };
  await at("name", page.locator("#sched-add-name"), "Give the schedule a name.");
  await page.locator("#sched-add-name").fill("Example digest");
  await page.locator("#sched-add-prompt").fill(" \n ");
  await at("prompt", page.locator("#sched-add-prompt"), "Type what each run should do.");
  await page.locator("#sched-add-prompt").fill("é".repeat(131073));
  await at("prompt", page.locator("#sched-add-prompt"), "The prompt is 262,146 bytes; the most is 262,144.");
  await page.locator("#sched-add-prompt").fill(prompt);
  await expect(page.locator("#sched-add-prompt-error")).toBeEmpty();
  await page.locator("#sched-add-folder-pick").selectOption({ label: "Another folder…" });
  await page.locator("#sched-add-folder").fill("~/example-app");
  await at("workdir", page.locator("#sched-add-folder"), "~ is not read here");
  await page.locator("#sched-add-folder").fill("/workspace/example-\napp");
  await at("workdir", page.locator("#sched-add-folder"), "one line with no leading or trailing whitespace");
  await page.locator("#sched-add-folder-pick").selectOption("/workspace/example-api");
  await page.locator("#sched-add-time").fill("");
  await at("trigger", page.locator("#sched-add-time"), "Choose a time.");
  await page.locator("#sched-add-repeat").selectOption("hours");
  await page.locator("#sched-add-hours").fill("0");
  await at("trigger", page.locator("#sched-add-hours"), "whole number of hours");
  await page.locator("#sched-add-hours").fill("6");
  await page.locator("#sched-add-more > summary").click();
  await page.locator("#sched-add-timeout").fill("241");
  await page.locator("#sched-add-more > summary").click();
  await at("timeout", page.locator("#sched-add-timeout"), "from 1 to 240");
  expect(sent).toHaveLength(0);
});

test("each refusal from core lands on its field", async ({ page, request }, testInfo) => {
  await open(page, request);
  await openDialog(page);
  await fill(page);
  const refused = async (field, input, text) => {
    await page.locator("#sched-add-prepare").click();
    await expect(page.locator(`#sched-add-${field}-error`)).toContainText(text);
    await expect(page.locator(`#sched-add-${field}-error`)).toContainText("No schedule was added.");
    await expect(input).toBeFocused();
    await expect(input).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("#sched-add-error")).toBeEmpty();
  };
  await page.locator("#sched-add-name").fill("n".repeat(81));
  await refused("name", page.locator("#sched-add-name"), "1 to 80 characters");
  await page.locator("#sched-add-name").fill("Example digest");
  await page.locator("#sched-add-folder-pick").selectOption({ label: "Another folder…" });
  await page.locator("#sched-add-folder").fill("/workspace/nowhere");
  await refused("workdir", page.locator("#sched-add-folder"), "existing folder");
  await page.locator("#sched-add-folder-pick").selectOption("/workspace/example-api");
  await page.locator("#sched-add-zone").fill("Example/Nowhere");
  await refused("timezone", page.locator("#sched-add-zone"), "not known on this device");
  await page.locator("#sched-add-zone").fill("Europe/Berlin");
  await page.locator("#sched-add-repeat").selectOption("cron");
  await page.locator("#sched-add-cron").fill("*/5 * * * *");
  await refused("trigger", page.locator("#sched-add-cron"), "less than 15m0s apart");
  await noViolations(page);
  await shoot(page, testInfo, "refused-trigger");
  await page.locator("#sched-add-cron").fill("0 9 * * *");
  await page.locator("#sched-add-more > summary").click();
  await field(page, "A file on this device").check();
  await page.locator("#sched-add-file").fill("/workspace/prompts/missing.md");
  await page.locator("#sched-add-more > summary").click();
  await refused("file", page.locator("#sched-add-file"), "cannot be read as a regular file");
  await field(page, "The text you type").check();
  for (const field of ["missed", "timeout"]) {
    await page.route("**/schedules/add/prepare", (route) => route.fulfill({ json: { schemaVersion: 2, result: { outcome: "refused", code: `${field}_invalid`, field, text: "Fictional refusal. No schedule was added." } } }), { times: 1 });
    await refused(field, page.locator(`#sched-add-${field}`), "Fictional refusal.");
  }
  await request.post("/fixture/schedule-add?value=route-gone");
  await refused("route", page.locator("#sched-add-route"), "Choose a route from the standard route list.");
  await expect(page.locator("#sched-add-route option")).toHaveText(["codex-high"]);
  expect(await saved(page, request)).toHaveLength(0);
});

test("without a usable route the form gives way to the reason and a link to Routes", async ({ page, request }, testInfo) => {
  await open(page, request, ["/fixture/schedule-add?value=no-route"]);
  await page.getByRole("button", { name: "Add schedule", exact: true }).click();
  await expect(page.locator("#sched-add-stopped-text")).toContainText("no Claude Code or Codex route a schedule can use");
  await expect(page.locator("#sched-add-stopped [data-sched-add-unavailable] li")).toHaveCount(2);
  await expect(page.locator("#sched-add-form")).toBeHidden();
  await noViolations(page);
  await fits(page);
  await shoot(page, testInfo, "no-route");
  await page.getByRole("link", { name: "Open Routes" }).click();
  await expect(page.locator("h1")).toHaveText("Routes");
});

for (const [value, text] of [["routes-unreadable", "standard route list cannot be read"], ["store", "schedules on this device cannot be read"], ["full", "already has 200 schedules"]]) {
  test(`a ${value} problem stands in place of the form`, async ({ page, request }) => {
    await open(page, request, [`/fixture/schedule-add?value=${value}`]);
    await page.getByRole("button", { name: "Add schedule", exact: true }).click();
    await expect(page.locator("#sched-add-stopped-text")).toContainText(text);
    await expect(page.locator("#sched-add-form")).toBeHidden();
  });
}

for (const [state, text] of [["never_ran", neverRan], ["not_running", "No schedule executor is running on the computer running Looptender"]]) {
  test(`@layout with the executor ${state} every step says so and gives the command`, async ({ page, request, context }, testInfo) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await open(page, request, [`/fixture/schedule-executor?state=${state}`]);
    await expect(page.locator("[data-schedules-executor]")).toContainText(text);
    await openDialog(page);
    const form = page.locator("#sched-add-form [data-sched-add-executor]");
    await expect(form).toContainText(text);
    await expect(form.locator("code")).toHaveText(command);
    if (state === "not_running") await expect(form).toContainText("Last seen");
    await form.getByRole("button", { name: "Copy command" }).click();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(command);
    await noViolations(page);
    await fits(page);
    await shoot(page, testInfo, `${state}-form`);
    await fill(page);
    await reviewed(page);
    await expect(page.locator("#sched-add-review-lines li[data-caveat]")).toContainText(`Caution: ${text}`);
    await expect(page.locator("#sched-add-review [data-sched-add-executor] code")).toHaveText(command);
    await noViolations(page);
    await page.locator("#sched-add-confirm").click();
    await expect(page.locator("#sched-add-result-title")).toHaveText("Saved, disabled");
    await expect(page.locator("#sched-add-result-text")).toContainText(text);
    await expect(page.locator("#sched-add-result [data-sched-add-executor] code")).toHaveText(command);
    await noViolations(page);
    await fits(page);
    await shoot(page, testInfo, `${state}-result`);
  });
}

test("an expired review returns to the form with its contents", async ({ page, request }) => {
  await open(page, request);
  await openDialog(page);
  await fill(page);
  await page.locator("#sched-add-repeat").selectOption("weekly");
  await reviewed(page);
  await request.post("/fixture/schedule-add?value=expired");
  await page.locator("#sched-add-confirm").click();
  await expect(page.locator("#sched-add-error")).toContainText("Review it again; no schedule was added.");
  await expect(page.locator("#sched-add-prompt")).toHaveValue(prompt);
  await expect(page.locator("#sched-add-repeat")).toHaveValue("weekly");
  expect(await saved(page, request)).toHaveLength(0);
  await request.post("/fixture/schedule-add");
  await reviewed(page);
  await page.locator("#sched-add-confirm").click();
  await expect(page.locator("#sched-add-result-title")).toHaveText("Saved, disabled");
  expect(await saved(page, request)).toHaveLength(1);
});

test("a definition that changed reads the choices again before another review", async ({ page, request }) => {
  await open(page, request);
  await openDialog(page);
  await fill(page);
  await page.locator("#sched-add-route").selectOption("claude-sonnet");
  await reviewed(page);
  await request.post("/fixture/schedule-add?value=route-gone");
  const options = page.waitForRequest("**/schedules/add/options");
  await page.locator("#sched-add-confirm").click();
  await options;
  await expect(page.locator("#sched-add-error")).toContainText("changed since this review");
  await expect(page.locator("#sched-add-route option:checked")).toHaveText("Your earlier choice is gone. Choose again");
  await expect(page.locator("#sched-add-prompt")).toHaveValue(prompt);
});

for (const [value, text] of [["prompt-failed", "The prompt could not be written"], ["failed", "The schedule could not be saved"], ["full", "already has 200 schedules"]]) {
  test(`a ${value} save says nothing was added and keeps the form`, async ({ page, request }) => {
    await open(page, request);
    await openDialog(page);
    await fill(page);
    await reviewed(page);
    await request.post(`/fixture/schedule-add?value=${value}`);
    await page.locator("#sched-add-confirm").click();
    await expect(page.locator("#sched-add-error")).toContainText(text);
    await expect(page.locator("#sched-add-prompt")).toHaveValue(prompt);
    expect(await saved(page, request)).toHaveLength(0);
  });
}

test("an unclear save is a caution with the id and is never sent again", async ({ page, request }, testInfo) => {
  await open(page, request);
  await openDialog(page);
  await fill(page);
  await reviewed(page);
  await request.post("/fixture/schedule-add?value=uncertain");
  const posts = [];
  page.on("request", (req) => req.method() === "POST" && posts.push(req.url()));
  await page.locator("#sched-add-confirm").click();
  await expect(page.locator("#sched-add-result-title")).toHaveText("Check this schedule");
  const [item] = await saved(page, request);
  await expect(page.locator("#sched-add-result-text")).toContainText("it may not last");
  await expect(page.locator("#sched-add-result-text")).toContainText("It is in the list now.");
  await expect(page.locator("#sched-add-result-text")).toContainText(`ID: ${item.id}`);
  await expect(page.locator("#sched-add-enable")).toBeHidden();
  await expect(page.locator(`.schedule-row[data-schedule-id="${item.id}"]`)).toHaveCount(1);
  expect(posts).toHaveLength(1);
  await noViolations(page);
  await shoot(page, testInfo, "uncertain");
});

test("a lost answer is asked for once more and settles as already saved", async ({ page, request }) => {
  await open(page, request);
  await openDialog(page);
  await fill(page);
  await reviewed(page);
  const bodies = [];
  await page.route("**/schedules/add/confirm", async (route) => {
    bodies.push([route.request().headers()["x-keepgoing-form"], route.request().postData()]);
    if (bodies.length > 1) return route.continue();
    await route.fetch();
    await route.abort();
  });
  await page.locator("#sched-add-confirm").click();
  await expect(page.locator("#sched-add-result-title")).toHaveText("Already saved");
  await expect(page.locator("#sched-add-result-text")).toContainText("nothing was added again");
  expect(bodies).toHaveLength(2);
  expect(bodies[1]).toEqual(bodies[0]);
  expect(await saved(page, request)).toHaveLength(1);
});

test("with every answer lost Studio looks in the list", async ({ page, request }) => {
  await open(page, request, ["/fixture/schedule-executor?state=never_ran"]);
  for (const reaches of [true, false]) {
    await openDialog(page);
    await fill(page);
    await reviewed(page);
    let asked = 0;
    await page.route("**/schedules/add/confirm", async (route) => {
      asked++;
      if (reaches) await route.fetch();
      await route.abort();
    });
    await page.locator("#sched-add-confirm").click();
    const text = page.locator("#sched-add-result-text");
    if (reaches) {
      await expect(page.locator("#sched-add-result-title")).toHaveText("Already saved");
      await expect(text).toContainText("this schedule is in the list");
      await expect(text).toContainText(neverRan);
    } else {
      await expect(page.locator("#sched-add-result-title")).toHaveText("Check this schedule");
      await expect(text).toContainText("It is not in the list now.");
      await expect(page.locator("#sched-add-enable")).toBeHidden();
    }
    expect(asked).toBe(2);
    await page.unroute("**/schedules/add/confirm");
    await page.locator("#sched-add-result .btn", { hasText: "Close" }).click();
  }
  expect(await saved(page, request)).toHaveLength(1);
});

test("a repeated confirm sends once and the dialog stays until it is answered", async ({ page, request }) => {
  await open(page, request);
  await openDialog(page);
  await fill(page);
  await reviewed(page);
  let release;
  const held = new Promise((resolve) => (release = resolve));
  let sent = 0;
  await page.route("**/schedules/add/confirm", async (route) => {
    sent++;
    await held;
    await route.continue();
  });
  await page.locator("#sched-add-confirm").evaluate((button) => {
    button.click();
    button.click();
  });
  await expect(page.locator("#sched-add-confirm")).toBeDisabled();
  await expect(page.locator("#sched-add-back")).toBeDisabled();
  await page.keyboard.press("Escape");
  await expect(page.locator("#sched-add-dialog")).toBeVisible();
  release();
  await expect(page.locator("#sched-add-result-title")).toHaveText("Saved, disabled");
  expect(sent).toBe(1);
  expect(await saved(page, request)).toHaveLength(1);
});

test("what was typed survives Back and a visit to Routes, in this tab only", async ({ page, request, context }) => {
  await open(page, request);
  await openDialog(page);
  await expect(page.locator("#sched-add-draft")).toBeHidden();
  await fill(page);
  await page.locator("#sched-add-folder-pick").selectOption("/workspace/example-site");
  await page.locator("#sched-add-route").selectOption("codex-high");
  await page.locator("#sched-add-repeat").selectOption("weekly");
  await page.locator("#sched-add-day").selectOption("Friday");
  await reviewed(page);
  await page.locator("#sched-add-back").click();
  await expect(page.locator("#sched-add-prompt")).toHaveValue(prompt);
  await page.locator("#sched-add-other-routes summary").click();
  await page.locator("#sched-add-form").getByRole("link", { name: "Open Routes" }).click();
  await expect(page.locator("h1")).toHaveText("Routes");
  await page.goto(studio + "schedules");
  await openDialog(page);
  await expect(page.locator("#sched-add-draft")).toBeVisible();
  await expect(page.locator("#sched-add-name")).toHaveValue("Example digest");
  await expect(page.locator("#sched-add-prompt")).toHaveValue(prompt);
  await expect(page.locator("#sched-add-folder-pick")).toHaveValue("/workspace/example-site");
  await expect(page.locator("#sched-add-route")).toHaveValue("codex-high");
  await expect(page.locator("#sched-add-day")).toHaveValue("5");
  const other = await context.newPage();
  await other.goto(studio + "schedules");
  await openDialog(other);
  await expect(other.locator("#sched-add-prompt")).toHaveValue("");
  expect(await other.evaluate(() => JSON.stringify(localStorage))).not.toContain("Summarise");
  await other.close();
  await page.getByRole("button", { name: "Clear the kept entries" }).click();
  await expect(page.locator("#sched-add-prompt")).toHaveValue("");
  expect(await page.evaluate(() => sessionStorage.getItem("looptender-add-schedule"))).toBeNull();
});

test("an empty list offers the one Add schedule button", async ({ page, request }, testInfo) => {
  await open(page, request, ["/fixture/schedules-empty"]);
  await expect(page.locator(".calm-line")).toBeVisible();
  await expect(page.getByRole("button", { name: "Add schedule", exact: true })).toHaveCount(1);
  await expect(page.locator("[data-schedules-root] [data-schedule-add]")).toBeVisible();
  await shoot(page, testInfo, "empty");
  await openDialog(page);
  await fill(page);
  await reviewed(page);
  await page.locator("#sched-add-confirm").click();
  await page.locator("#sched-add-result .btn", { hasText: "Close" }).click();
  await expect(page.locator(".schedule-row")).toHaveCount(1);
  await expect(page.locator(".page-head-actions [data-schedule-add]")).toBeVisible();
});

test("an older core keeps the page as it was", async ({ page, request }) => {
  for (const setup of [[], ["/fixture/schedules-empty"]]) {
    await request.post("/fixture/reset");
    await request.post("/fixture/schedule-add?value=older");
    for (const path of setup) await request.post(path);
    const options = page.waitForResponse("**/schedules/add/options");
    await page.goto(studio + "schedules");
    expect((await options).status()).toBe(404);
    await expect(page.locator(setup.length ? ".calm-line" : ".schedule-row").first()).toBeVisible();
    await expect(page.getByRole("button", { name: "Add schedule", exact: true })).toHaveCount(0);
  }
});

test("a session that may not change things is never offered the form", async ({ page, request }) => {
  for (const setup of ["changes?value=remote", "changes?value=controls", "changes?value=off", "person?value=false"]) {
    await request.post("/fixture/reset");
    await request.post(`/fixture/${setup}`);
    const asked = [];
    page.on("request", (req) => req.url().includes("/schedules/add/") && asked.push(req.url()));
    await page.goto(studio + "schedules");
    await expect(page.locator("[data-schedules-list] .schedule-row")).toHaveCount(4);
    await expect(page.locator("[data-schedules-meta] .chip").first()).toHaveText("Executor seen recently");
    await expect(page.getByRole("button", { name: "Add schedule", exact: true })).toHaveCount(0);
    expect(asked).toHaveLength(0);
  }
});

test("a session that stops being allowed is told why at the review", async ({ page, request }) => {
  await open(page, request);
  await openDialog(page);
  await fill(page);
  await request.post("/fixture/person?value=false");
  await page.locator("#sched-add-prepare").click();
  await expect(page.locator("#sched-add-error")).not.toBeEmpty();
  await expect(page.locator("#sched-add-review")).toBeHidden();
  await request.post("/fixture/person?value=true");
  await reviewed(page);
  await request.post("/fixture/person?value=false");
  await page.locator("#sched-add-confirm").click();
  await expect(page.locator("#sched-add-error")).toContainText("Only a person's local Studio session can add a schedule. No schedule was added.");
});

test("the whole flow works from the keyboard", async ({ page, request }) => {
  await open(page, request);
  const opener = page.getByRole("button", { name: "Add schedule", exact: true });
  await expect(opener).toBeVisible();
  await opener.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#sched-add-prepare")).toBeEnabled();
  await page.keyboard.press("Escape");
  await expect(page.locator("#sched-add-dialog")).toBeHidden();
  await expect(opener).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.locator("#sched-add-title")).toBeFocused();
  await expect(page.locator("#sched-add-prepare")).toBeEnabled();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await expect(page.locator("#sched-add-name")).toBeFocused();
  await page.keyboard.type("Example digest");
  await page.keyboard.press("Tab");
  await page.keyboard.type("Summarise the day.");
  await page.locator("#sched-add-name").focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#sched-add-review-title")).toBeFocused();
  await page.locator("#sched-add-confirm").focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#sched-add-result-title")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(opener).toBeFocused();
});
