import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function open(page, request, scheme, setup = []) {
  await request.post("/fixture/reset");
  for (const path of setup) await request.post(path);
  await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });
  await page.goto(studio + "work");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

async function noViolations(page) {
  const results = await new AxeBuilder({ page }).include("#work-coord-dialog").withTags(wcag).analyze();
  expect(results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

async function shoot(page, testInfo, name) {
  const file = `${testInfo.project.name}-${name}.png`;
  await page.screenshot({ path: testInfo.outputPath(file) });
  if (process.env.SCREENSHOT_DIR) {
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, file) });
  }
}

async function openDialog(page) {
  await page.locator("[data-work-coord-open]").click();
  await expect(page.locator("#work-coord-dialog")).toBeVisible();
  await expect(page.locator("#work-coord-project-pick option")).not.toHaveCount(0);
}

async function typeFolder(page, path) {
  await page.locator("#work-coord-project-pick").selectOption({ label: "Another folder…" });
  await page.locator("#work-coord-project").fill(path);
}

for (const scheme of ["light", "dark"]) {
  test(`new coordinator reviews and starts a coordinator for a new project in ${scheme}`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme);
    await openDialog(page);
    await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
    await expect(page.locator("#work-coord-project-hint")).toHaveText("/workspace/example-site · no coordinator yet");
    await expect(page.locator("#work-coord-clone-hint")).toBeVisible();
    await expect(page.locator("#work-coord-clone-hint")).toHaveText("Not on this device? Clone it with gh repo clone OWNER/NAME, then choose it with Another folder…");
    await expect(page.locator("#work-coord-slice-wrap")).toBeHidden();
    await expect(page.locator("#work-coord-runs")).toHaveValue("route:claude-opus-high");
    await expect(page.locator("#work-coord-launches")).toHaveText("2 of 6 coordinator launches in the last 24 hours on this device.");
    await expect(page.locator("#work-coord-chosen")).toHaveText("Standard agreement · Lanes on · Talks to 1 · Reports off");
    await page.locator("#work-coord-more summary").click();
    await expect(page.locator("#work-coord-report option[value=telegram]")).toBeDisabled();
    await page.locator("#work-coord-form input[name=agreement][value=local]").check();
    await expect(page.locator("#work-coord-chosen")).toContainText("Local only agreement");
    await page.locator("#work-coord-goal").fill("The example site ships its sign-in page.");
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-coordinator-form`);

    await page.locator("#work-coord-prepare").click();
    await expect(page.locator("#work-coord-review")).toBeVisible();
    await expect(page.locator("#work-coord-review-title")).toHaveText("Start Example site · Coordinator (Claude Code)?");
    await expect(page.locator("#work-coord-review-lines li")).toHaveCount(9);
    await expect(page.locator("#work-coord-review-lines")).toContainText("Talks to: Example API · Coordinator (messages, both ways).");
    await page.locator("#work-coord-first summary").click();
    await expect(page.locator("#work-coord-first-text")).toContainText("The example site ships its sign-in page.");
    await page.locator("#work-coord-commands summary").click();
    await expect(page.locator("#work-coord-command-list")).toContainText("/usr/bin/git");
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-coordinator-review`);

    await page.locator("#work-coord-confirm").click();
    await expect(page.locator("#work-coord-dialog")).toBeHidden();
    await expect(page.locator("#toast")).toContainText("The service manager took Example site · Coordinator (Claude Code)'s supervisor and it acknowledged starting. Its first turn is not confirmed yet");
  });
}

test("a typed project path cannot silently select another checkout", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  const folder = page.getByRole("textbox", { name: "Project folder" });
  const project = "/workspace/example-app";
  await typeFolder(page, project);
  await page.locator("#work-coord-more summary").click();
  await page.locator("#work-coord-form input[name=agreement][value=local]").check();
  const requests = [];
  page.on("request", (req) => {
    if (req.url().endsWith("/api/v2/") || req.url().endsWith("/work/new/coordinator/prepare")) requests.push(req);
  });
  for (const path of [project + " ", "\t" + project, project + "\u00a0", project + "\u0085", project + "\ufeff", "/workspace/example-\napp"]) {
    await folder.fill(path);
    await page.locator("#work-coord-prepare").click();
    await expect(folder).toHaveValue(path);
    await expect(folder).toBeFocused();
    await expect(folder).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("#work-coord-project-error")).toContainText("one line with no leading or trailing whitespace");
    await expect(page.locator("#work-coord-review")).toBeHidden();
    expect(requests).toHaveLength(0);
  }
  await folder.fill(project);
  await expect(page.locator("#work-coord-project-error")).toBeEmpty();
  await expect(folder).not.toHaveAttribute("aria-invalid", "true");
  await folder.press("Enter");
  await expect(page.locator("#work-coord-review-lines")).toContainText(project);
  expect(requests.map((req) => req.method())).toEqual(["GET", "POST"]);
  expect(requests[1].postDataJSON()).toMatchObject({ project, agreement: "local" });
});

test("a known project keeps its agreement and needs a slice", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-api");
  await expect(page.locator("#work-coord-slice-wrap")).toBeVisible();
  await expect(page.locator("#work-coord-agreement-hint")).toContainText("Standard, confirmed by a person");
  await expect(page.locator("#work-coord-form input[name=agreement][value=standard]")).toBeChecked();
  await expect(page.locator("#work-coord-form input[name=agreement][value=local]")).toBeDisabled();
  await expect(page.locator("#work-coord-goal-wrap")).toBeHidden();
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-slice-error")).toContainText("Say in one line what this coordinator takes on");
  await expect(page.locator("#work-coord-slice")).toHaveAttribute("aria-invalid", "true");
  await page.locator("#work-coord-slice").fill("The public docs site only.");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review-title")).toHaveText("Start Example api · Coordinator 2 (Claude Code)?");
  await expect(page.locator("#work-coord-review-lines")).toContainText("Slice: The public docs site only.");
});

const refusals = [
  ["/workspace/example-submodules", "The project has submodules.", "Start this coordinator from a terminal with looptender init"],
  ["/workspace/example-worktrees", "keep separate settings for each worktree", "git config --unset extensions.worktreeConfig"],
  ["/workspace/example-filter", "define a filter driver", "remove it from the project's .git/config"],
  ["/workspace/example-hooks", "set a hooks folder", "remove it from the project's .git/config"],
  ["/workspace/example-partial", "partial clone", "Choose a full clone of the project, one made without --filter"],
  ["/workspace/example-alternates", "borrows objects from another repository", "made without --shared or --reference"],
  ["/workspace/example-dirty", "uncommitted changes", "Commit or stash the changes"],
  ["/workspace/example-again", "already exists, perhaps from an earlier launch", "remove it, then review again"],
  ["/workspace/nowhere", "The project folder cannot be found.", "Type the full path of the project's top folder"],
];

test("every project refusal says what to do about it", async ({ page, request }, testInfo) => {
  await open(page, request, "light");
  await openDialog(page);
  for (const [path, text, advice] of refusals) {
    await typeFolder(page, path);
    await page.locator("#work-coord-prepare").click();
    const note = page.locator("#work-coord-project-error");
    await expect(note).toContainText(text);
    await expect(note).toContainText(advice);
    await expect(page.locator("#work-coord-project")).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("#work-coord-review")).toBeHidden();
  }
  await shoot(page, testInfo, "coordinator-refused-project");
});

test("an unconfirmed agreement says how to confirm it", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-docs");
  await expect(page.locator("#work-coord-agreement-hint")).toContainText("Confirm it in a terminal with looptender project agreement set");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-agreement-error")).toContainText("Confirm the project's working agreement in a terminal");
});

const holds = [
  ["busy", "Another coordinator launch is running on this device.", "Wait for that launch to finish"],
  ["cap", "the most a day", "more than 24 hours old"],
  ["record", "The record of coordinator launches cannot be used", "coordinator-launches folder in Looptender's state folder"],
];

for (const [reason, text, advice] of holds) {
  test(`a ${reason} hold stops the review and says what to do`, async ({ page, request }, testInfo) => {
    await open(page, request, "light", [`/fixture/coordinator-hold?reason=${reason}`]);
    await openDialog(page);
    await expect(page.locator("#work-coord-hold")).toBeVisible();
    await expect(page.locator("#work-coord-hold-text")).toContainText(text);
    await expect(page.locator("#work-coord-hold-advice")).toContainText(advice);
    await expect(page.locator("#work-coord-prepare")).toBeDisabled();
    await noViolations(page);
    if (reason === "cap") await shoot(page, testInfo, "coordinator-hold-cap");
  });
}

test("a hold that starts after the review is refused at start with advice", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  await typeFolder(page, "/workspace/example-app");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review")).toBeVisible();
  await request.post("/fixture/coordinator-hold?reason=busy");
  await page.locator("#work-coord-confirm").click();
  await expect(page.locator("#work-coord-review-result")).toContainText("Another coordinator launch is running");
  await expect(page.locator("#work-coord-review-advice")).toContainText("Wait for that launch to finish");
});

for (const [outcome, text, advice] of [
  ["uncertain", "could not be confirmed. The loop is held for you", "Whether it started is unknown"],
  ["failed", "Preparing the Cortex memory failed", "Fix what the message names before trying again"],
]) {
  test(`a ${outcome} start says what to do and offers no retry`, async ({ page, request }, testInfo) => {
    await open(page, request, "light", [`/fixture/coordinator-outcome?value=${outcome}`]);
    await openDialog(page);
    await typeFolder(page, "/workspace/example-app");
    await page.locator("#work-coord-prepare").click();
    await page.locator("#work-coord-confirm").click();
    await expect(page.locator("#work-coord-review-result")).toContainText(text);
    await expect(page.locator("#work-coord-review-advice")).toContainText(advice);
    await expect(page.locator("#work-coord-confirm")).toBeHidden();
    await noViolations(page);
    if (outcome === "uncertain") await shoot(page, testInfo, "coordinator-uncertain");
  });
}

test("a session that cannot start a coordinator is shown the other ways", async ({ page, request }) => {
  await open(page, request, "light");
  await request.post("/fixture/person?value=false");
  await page.locator("[data-work-coord-open]").click();
  await expect(page.locator("#work-coord-elsewhere")).toBeVisible();
  await expect(page.locator("#work-coord-form")).toBeHidden();
  await expect(page.locator("#work-coord-elsewhere")).toContainText("looptender init");
  await noViolations(page);
});

async function reviewApp(page) {
  await typeFolder(page, "/workspace/example-app");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review")).toBeVisible();
}

function countConfirms(page) {
  const seen = { confirms: 0 };
  page.on("request", (req) => {
    if (req.method() === "POST" && req.url().endsWith("/work/new/coordinator/confirm")) seen.confirms++;
  });
  return seen;
}

test("a start whose hold could not be written shows core's stop command and claims no hold", async ({ page, request }) => {
  await open(page, request, "light", ["/fixture/coordinator-outcome?value=uncertain-unheld"]);
  await openDialog(page);
  await reviewApp(page);
  await page.locator("#work-coord-confirm").click();
  const panel = page.locator("#work-coord-review-problem");
  await expect(page.locator("#work-coord-review-result")).toContainText("so the loop is not held. Stop it with looptender stop -c '/home/example/.config/looptender/coordinators/example-app-coordinator/setup/looptender.yaml' before anything else.");
  await expect(panel).not.toContainText("held for you");
  await expect(page.locator("#work-coord-review-advice")).toContainText("Do what the message says first");
});

test("a lost confirm response claims no hold and offers only Close", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  await reviewApp(page);
  await page.route("**/work/new/coordinator/confirm", (route) => route.abort());
  await page.locator("#work-coord-confirm").click();
  await expect(page.locator("#work-coord-review-result")).toContainText("unknown whether the coordinator started");
  await expect(page.locator("#work-coord-review-problem")).not.toContainText("held for you");
  await expect(page.locator("#work-coord-done")).toBeVisible();
  await expect(page.locator("#work-coord-back")).toBeHidden();
  await expect(page.locator("#work-coord-confirm")).toBeHidden();
});

test("after an uncertain start no path presses Start again", async ({ page, request }) => {
  await open(page, request, "light", ["/fixture/coordinator-outcome?value=uncertain"]);
  const seen = countConfirms(page);
  await openDialog(page);
  await reviewApp(page);
  let release;
  const held = new Promise((resolve) => (release = resolve));
  await page.route("**/work/new/coordinator/confirm", async (route) => {
    await held;
    await route.continue();
  });
  await page.locator("#work-coord-confirm").click();
  await expect(page.locator("#work-coord-back")).toBeDisabled();
  await page.keyboard.press("Escape");
  await expect(page.locator("#work-coord-dialog")).toBeVisible();
  release();
  await expect(page.locator("#work-coord-review-result")).toContainText("could not be confirmed");
  await expect(page.locator("#work-coord-back")).toBeHidden();
  await expect(page.locator("#work-coord-confirm")).toBeHidden();
  await expect(page.locator("#work-coord-done")).toBeVisible();
  await page.evaluate(() => {
    document.getElementById("work-coord-back").click();
    document.getElementById("work-coord-confirm").click();
    document.getElementById("work-coord-form").requestSubmit();
  });
  await expect(page.locator("#work-coord-review")).toBeVisible();
  await page.locator("#work-coord-done").click();
  await expect(page.locator("#work-coord-dialog")).toBeHidden();
  await page.reload();
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await openDialog(page);
  await typeFolder(page, "/workspace/example-app");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-project-error")).toContainText("already exists, perhaps from an earlier launch");
  expect(seen.confirms).toBe(1);
});

test("a typed folder of a project with a coordinator reveals the share of the work", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  await typeFolder(page, "/workspace/example-api");
  await expect(page.locator("#work-coord-slice-wrap")).toBeHidden();
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-slice-wrap")).toBeVisible();
  await expect(page.locator("#work-coord-slice-error")).toContainText("which slice of the work");
  await expect(page.locator("#work-coord-slice")).toBeFocused();
  await page.locator("#work-coord-slice").fill("The public docs site only.");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review-lines")).toContainText("Slice: The public docs site only.");
});

test("a goal over 300 bytes is marked on the goal", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-goal").fill("例".repeat(101));
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-goal-error")).toContainText("The goal must be at most 300 bytes.");
  await expect(page.locator("#work-coord-goal")).toHaveAttribute("aria-invalid", "true");
  await page.locator("#work-coord-goal").fill("Short goal.");
  await page.route("**/work/new/coordinator/prepare", (route) =>
    route.fulfill({ json: { schemaVersion: 2, result: { outcome: "refused", field: "goal", text: "The goal must be one line of text. Nothing was started." } } }),
  );
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-goal-error")).toContainText("The goal must be one line of text.");
  await expect(page.locator("#work-coord-goal")).toHaveAttribute("aria-invalid", "true");
});

test("a review that answers after the dialog was reopened is dropped", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  let release;
  const held = new Promise((resolve) => (release = resolve));
  let first = true;
  await page.route("**/work/new/coordinator/prepare", async (route) => {
    if (first) {
      first = false;
      await held;
    }
    await route.continue();
  });
  await typeFolder(page, "/workspace/example-app");
  await page.locator("#work-coord-prepare").click();
  await page.locator("#work-coord-form .work-new-head [data-work-coord-close]").click();
  await expect(page.locator("#work-coord-dialog")).toBeHidden();
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  const answered = page.waitForResponse((res) => res.url().endsWith("/work/new/coordinator/prepare"));
  release();
  await answered;
  await page.waitForTimeout(200);
  await expect(page.locator("#work-coord-form")).toBeVisible();
  await expect(page.locator("#work-coord-review")).toBeHidden();
  await expect(page.locator("#work-coord-project-pick")).toHaveValue("/workspace/example-site");
});

test("advice follows the field the core names", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  await page.route("**/work/new/coordinator/prepare", (route) =>
    route.fulfill({ json: { schemaVersion: 2, result: { outcome: "refused", field: "route", text: "The route's account folder cannot be found. Nothing was started." } } }),
  );
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-prepare").click();
  const note = page.locator("#work-coord-route-error");
  await expect(note).toContainText("check that account under Accounts");
  await expect(note).not.toContainText("Type the full path");
});

test("a launch lock that cannot be taken says where to look", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  await reviewApp(page);
  await request.post("/fixture/coordinator-hold?reason=lock");
  await page.locator("#work-coord-confirm").click();
  await expect(page.locator("#work-coord-review-result")).toContainText("The coordinator launch lock cannot be taken");
  await expect(page.locator("#work-coord-review-advice")).toContainText("coordinator-launches folder in Looptender's state folder");
});

const done = (extra = {}) => JSON.stringify({ schemaVersion: 2, result: { outcome: "done", text: "Started.", loop: "example-app-coordinator", ...extra } });
const unreadable = [
  ["an empty 200", { status: 200, body: "" }],
  ["an empty 502", { status: 502, body: "" }],
  ["a 502 carrying a done result", { status: 502, body: done() }],
  ["a 500 carrying a done result", { status: 500, body: done() }],
  ["a 201 carrying a done result", { status: 201, body: done() }],
  ["a 403 in plain text", { status: 403, body: "refused: not a person's session" }],
  ["a 404 page", { status: 404, body: "<html>not found</html>" }],
  ["a body that is not JSON", { status: 200, body: "<html>proxy</html>" }],
  ["an unknown outcome", { status: 200, body: JSON.stringify({ schemaVersion: 2, result: { outcome: "started", text: "Started." } }) }],
  ["a result without text", { status: 200, body: JSON.stringify({ schemaVersion: 2, result: { outcome: "done" } }) }],
  ["a result with an unknown field", { status: 200, body: done({ started: true }) }],
  ["an unknown refusal field", { status: 200, body: JSON.stringify({ schemaVersion: 2, result: { outcome: "refused", text: "No.", field: "name" } }) }],
  ["another schema version", { status: 200, body: JSON.stringify({ schemaVersion: 3, result: { outcome: "done", text: "Started." } }) }],
  ["no result at all", { status: 200, body: JSON.stringify({ schemaVersion: 2 }) }],
  ["a preview instead of a result", { status: 200, body: JSON.stringify({ schemaVersion: 2, preview: {}, result: { outcome: "done", text: "Started." } }) }],
  ["a network error", { abort: true }],
  ["no answer for three minutes", { hang: true }],
];

for (const [name, answer] of unreadable) {
  test(`a confirm answered with ${name} after the core started it is treated as unknown`, async ({ page, request }) => {
    if (answer.hang) await page.clock.install();
    await open(page, request, "light");
    await openDialog(page);
    await reviewApp(page);
    let real = "";
    await page.route("**/work/new/coordinator/confirm", async (route) => {
      const response = await route.fetch();
      real = (await response.json()).result.outcome;
      if (answer.hang) return;
      if (answer.abort) return route.abort();
      await route.fulfill({ status: answer.status, body: answer.body });
    });
    await page.locator("#work-coord-confirm").click();
    if (answer.hang) {
      await expect.poll(() => real).toBe("done");
      await page.clock.runFor(181000);
    }
    await expect(page.locator("#work-coord-review-result")).toContainText("unknown whether the coordinator started");
    expect(real).toBe("done");
    const panel = page.locator("#work-coord-review-problem");
    await expect(page.locator("#work-coord-review-advice")).toContainText("Whether it started is unknown");
    await expect(page.locator("#work-coord-review-advice")).toContainText("looptender status -c '/home/example/.config/looptender/coordinators/example-app-coordinator/setup/looptender.yaml'");
    await expect(panel).not.toContainText("review again");
    await expect(panel).not.toContainText("looptender init");
    await expect(panel).not.toContainText("held for you");
    await expect(page.locator("#work-coord-done")).toBeVisible();
    await expect(page.locator("#work-coord-confirm")).toBeHidden();
    await expect(page.locator("#work-coord-back")).toBeHidden();
  });
}

const runsOn = (value) => [`/fixture/coordinator-runs-on?value=${value}`];

function preparedPayloads(page) {
  const payloads = [];
  page.on("request", (req) => {
    if (req.method() === "POST" && req.url().endsWith("/work/new/coordinator/prepare")) payloads.push(req.postDataJSON());
  });
  return payloads;
}

for (const scheme of ["light", "dark"]) {
  test(`an account without any route reaches the review by keyboard in ${scheme}`, async ({ page, request }, testInfo) => {
    await open(page, request, scheme, runsOn("account"));
    const payloads = preparedPayloads(page);
    await openDialog(page);
    const dialog = page.getByRole("dialog", { name: "New coordinator" });
    await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
    await expect(dialog.getByRole("combobox", { name: "Runs on", exact: true })).toHaveValue("account:acct-1");
    await expect(dialog.getByRole("combobox", { name: "Model", exact: true })).toHaveValue("claude-opus-5-5");
    await expect(dialog.getByRole("combobox", { name: "Effort", exact: true })).toHaveValue("medium");
    await expect(page.locator("#work-coord-none")).toBeHidden();
    await expect(page.locator("#work-coord-runs-hint")).toHaveText("For this coordinator only. The standard routes stay as they are.");
    expect(await page.locator("#work-coord-dialog").evaluate((d) => d.scrollWidth - d.clientWidth)).toBeLessThanOrEqual(0);
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-coordinator-account`);
    await page.locator("#work-coord-goal").focus();
    await page.keyboard.type("Publish the fictional guide");
    await page.keyboard.press("Tab");
    await expect(page.locator("#work-coord-runs")).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.locator("#work-coord-model")).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.locator("#work-coord-effort")).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.locator("#work-coord-more summary")).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.locator("#work-coord-lanes")).toBeVisible();
    await noViolations(page);
    await page.keyboard.press("Enter");
    await expect(page.locator("#work-coord-lanes")).toBeHidden();
    await page.locator("#work-coord-goal").press("Enter");
    const lines = page.locator("#work-coord-review-lines");
    await expect(lines).toContainText("Starts one headless Claude Code session on claude-a (claude-opus-5-5, medium), for this coordinator only. The standard routes stay as they are.");
    await expect(lines).toContainText("the working agreement Standard");
    await expect(lines).toContainText("Lanes: on");
    await expect(lines).toContainText("Talks to: Example API · Coordinator");
    await expect(lines).toContainText("Reports: off.");
    expect(payloads).toEqual([
      {
        project: "/workspace/example-site",
        account: "acct-1",
        model: "claude-opus-5-5",
        effort: "medium",
        agreement: "standard",
        goal: "Publish the fictional guide",
        lanes: true,
        talksTo: ["k-api"],
        report: "off",
        slice: "",
      },
    ]);
    await page.locator("#work-coord-confirm").click();
    await expect(page.locator("#work-coord-dialog")).toBeHidden();
  });
}

test("a standard route is sent alone, as before", async ({ page, request }) => {
  await open(page, request, "light");
  const payloads = preparedPayloads(page);
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await expect(page.locator("#work-coord-runs optgroup")).toHaveCount(2);
  await page.locator("#work-coord-runs").selectOption("account:acct-2");
  await expect(page.locator("#work-coord-model option")).toHaveText(["Sonnet 5.5"]);
  await page.locator("#work-coord-runs").selectOption("route:claude-sonnet");
  await expect(page.locator("#work-coord-model")).toBeHidden();
  await expect(page.locator("#work-coord-effort")).toBeHidden();
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review-lines")).toContainText("on route claude-sonnet (claude-sonnet-5-5, medium)");
  expect(payloads).toEqual([
    { project: "/workspace/example-site", route: "claude-sonnet", agreement: "standard", goal: "", lanes: true, talksTo: ["k-api"], report: "off", slice: "" },
  ]);
});

test("several accounts and no route ask for a choice", async ({ page, request }) => {
  await open(page, request, "light", runsOn("accounts"));
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await expect(page.locator("#work-coord-runs option:checked")).toHaveText("Choose an account");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-account-error")).toHaveText("Choose where this coordinator runs.");
  await expect(page.locator("#work-coord-runs")).toBeFocused();
  await page.locator("#work-coord-runs").selectOption("account:acct-2");
  await expect(page.locator("#work-coord-account-error")).toBeEmpty();
  await expect(page.locator("#work-coord-runs")).not.toHaveAttribute("aria-invalid", "true");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review-lines")).toContainText("on claude-b (claude-sonnet-5-5, medium)");
});

test("the draft survives leaving to set up an account and coming back", async ({ page, request }, testInfo) => {
  await open(page, request, "light", runsOn("none"));
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-goal").fill("Publish the fictional guide");
  await page.locator("#work-coord-more summary").click();
  await page.locator("#work-coord-form input[name=agreement][value=local]").check();
  await page.locator("#work-coord-lanes").uncheck();
  await page.locator("#work-coord-peers input").first().uncheck();
  await page.locator("#work-coord-more summary").click();
  await expect(page.locator("#work-coord-none")).toHaveText("No account or route can run a coordinator yet. Set one up in Accounts");
  await expect(page.locator("#work-coord-runs")).toBeHidden();
  await expect(page.locator("#work-coord-prepare")).toBeDisabled();
  await noViolations(page);
  await shoot(page, testInfo, "coordinator-nothing-to-run-on");
  await page.locator("#work-coord-none-link").click();
  await expect(page).toHaveURL(/\/accounts$/);
  await request.post(runsOn("account")[0]);
  await page.goto(studio + "work");
  await openDialog(page);
  await expect(page.locator("#work-coord-draft")).toContainText("Kept from earlier in this tab.");
  await expect(page.locator("#work-coord-project-pick")).toHaveValue("/workspace/example-site");
  await expect(page.locator("#work-coord-goal")).toHaveValue("Publish the fictional guide");
  await expect(page.locator("#work-coord-chosen")).toHaveText("Local only agreement · Lanes off · Talks to none · Reports off");
  await expect(page.locator("#work-coord-runs")).toHaveValue("account:acct-1");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review")).toBeVisible();
  await page.locator("#work-coord-back").click();
  await expect(page.locator("#work-coord-goal")).toHaveValue("Publish the fictional guide");
  await page.locator("#work-coord-draft-clear").click();
  await expect(page.locator("#work-coord-draft")).toBeHidden();
  await expect(page.locator("#work-coord-goal")).toHaveValue("");
  await expect(page.locator("#work-coord-chosen")).toHaveText("Standard agreement · Lanes on · Talks to 1 · Reports off");
  await page.reload();
  await openDialog(page);
  await expect(page.locator("#work-coord-draft")).toBeHidden();
});

test("returning to an open dialog reads the options again", async ({ page, request }) => {
  await open(page, request, "light", runsOn("none"));
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-goal").fill("Publish the fictional guide");
  await request.post(runsOn("account")[0]);
  await page.evaluate(() => window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true })));
  await expect(page.locator("#work-coord-runs")).toHaveValue("account:acct-1");
  await expect(page.locator("#work-coord-prepare")).toBeEnabled();
  await expect(page.locator("#work-coord-goal")).toHaveValue("Publish the fictional guide");
  await expect(page.locator("#work-coord-project-pick")).toHaveValue("/workspace/example-site");
});

test("a restored page whose address changed reloads without reading the options, and keeps the draft", async ({ page, request }) => {
  await open(page, request, "light", runsOn("none"));
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-goal").fill("Publish the fictional guide");
  await request.post(runsOn("account")[0]);
  const reads = [];
  page.on("request", (req) => {
    if (req.url().endsWith("/work/new/coordinator/options")) reads.push(req.url());
  });
  const reloaded = page.waitForEvent("load");
  await page.evaluate(() => {
    history.replaceState(null, "", "work?filter=needs");
    window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
  });
  await reloaded;
  await expect(page).toHaveURL(/\/work\?filter=needs$/);
  await expect(page.locator("#work-coord-dialog")).toBeHidden();
  expect(reads).toHaveLength(0);
  await openDialog(page);
  await expect(page.locator("#work-coord-goal")).toHaveValue("Publish the fictional guide");
  await expect(page.locator("#work-coord-runs")).toHaveValue("account:acct-1");
});

test("the browser's Back from Accounts finds the draft and the new account", async ({ page, request }) => {
  await open(page, request, "light", runsOn("none"));
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-goal").fill("Publish the fictional guide");
  await page.locator("#work-coord-none-link").click();
  await expect(page).toHaveURL(/\/accounts$/);
  await request.post(runsOn("account")[0]);
  await page.goBack();
  await expect(page).toHaveURL(/\/work$/);
  if (!(await page.locator("#work-coord-dialog").isVisible())) await openDialog(page);
  await expect(page.locator("#work-coord-goal")).toHaveValue("Publish the fictional guide");
  await expect(page.locator("#work-coord-project-pick")).toHaveValue("/workspace/example-site");
  await expect(page.locator("#work-coord-runs")).toHaveValue("account:acct-1");
  await expect(page.locator("#work-coord-prepare")).toBeEnabled();
});

test("Back from the review keeps every field", async ({ page, request }) => {
  await open(page, request, "light", [...runsOn("accounts"), "/fixture/coordinator-telegram?value=true"]);
  await openDialog(page);
  await typeFolder(page, "/workspace/example-app");
  await page.locator("#work-coord-goal").fill("Publish the fictional guide");
  await page.locator("#work-coord-runs").selectOption("account:acct-1");
  await page.locator("#work-coord-model").selectOption("claude-sonnet-5-5");
  await page.locator("#work-coord-effort").selectOption("high");
  await page.locator("#work-coord-more summary").click();
  await page.locator("#work-coord-form input[name=agreement][value=local]").check();
  await page.locator("#work-coord-lanes").uncheck();
  await page.locator("#work-coord-peers input").first().uncheck();
  await page.locator("#work-coord-report").selectOption("off");
  const kept = async () => {
    await expect(page.locator("#work-coord-project")).toHaveValue("/workspace/example-app");
    await expect(page.locator("#work-coord-goal")).toHaveValue("Publish the fictional guide");
    await expect(page.locator("#work-coord-runs")).toHaveValue("account:acct-1");
    await expect(page.locator("#work-coord-model")).toHaveValue("claude-sonnet-5-5");
    await expect(page.locator("#work-coord-effort")).toHaveValue("high");
    await expect(page.locator("#work-coord-chosen")).toHaveText("Local only agreement · Lanes off · Talks to none · Reports off");
  };
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review-lines")).toContainText("on claude-a (claude-sonnet-5-5, high)");
  await page.locator("#work-coord-back").click();
  await kept();
  await page.keyboard.press("Escape");
  await page.reload();
  await openDialog(page);
  await kept();
});

test("a goal and agreement come back after looking at a project that already has them", async ({ page, request }) => {
  await open(page, request, "light");
  await openDialog(page);
  const pick = page.locator("#work-coord-project-pick");
  await pick.selectOption("/workspace/example-site");
  await page.locator("#work-coord-goal").fill("Publish the fictional guide");
  await page.locator("#work-coord-more summary").click();
  await page.locator("#work-coord-form input[name=agreement][value=local]").check();
  await pick.selectOption("/workspace/example-api");
  await expect(page.locator("#work-coord-goal")).toBeHidden();
  await expect(page.locator("#work-coord-chosen")).toContainText("Standard agreement");
  await pick.selectOption("/workspace/example-site");
  await expect(page.locator("#work-coord-goal")).toHaveValue("Publish the fictional guide");
  await expect(page.locator("#work-coord-form input[name=agreement][value=local]")).toBeChecked();
});

test("a kept account that is gone is not replaced silently", async ({ page, request }) => {
  await open(page, request, "light", runsOn("accounts"));
  await openDialog(page);
  await page.locator("#work-coord-runs").selectOption("account:acct-2");
  await page.keyboard.press("Escape");
  await request.post(runsOn("account")[0]);
  await openDialog(page);
  await expect(page.locator("#work-coord-runs option:checked")).toHaveText("Your earlier choice is gone. Choose again");
  await expect(page.locator("#work-coord-model")).toBeHidden();
});

test("a started coordinator leaves no draft", async ({ page, request }) => {
  await open(page, request, "light", ["/fixture/coordinator-outcome?value=uncertain"]);
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-goal").fill("Publish the fictional guide");
  await page.locator("#work-coord-prepare").click();
  await page.locator("#work-coord-confirm").click();
  await page.locator("#work-coord-done").click();
  await openDialog(page);
  await expect(page.locator("#work-coord-draft")).toBeHidden();
  await expect(page.locator("#work-coord-goal")).toHaveValue("");
});

for (const [field, input, advice] of [
  ["account", "#work-coord-runs", "check that account under Accounts"],
  ["model", "#work-coord-model", "Choose another model"],
  ["effort", "#work-coord-effort", "Choose another effort"],
  ["goal", "#work-coord-goal", "one line"],
  ["agreement", "#work-coord-form input[name=agreement][value=standard]", "Standard or Local only"],
  ["toolchains", "#work-coord-lanes", "Leave out the toolchains"],
  ["talksTo", "#work-coord-peers input", "read the coordinators running now"],
  ["report", "#work-coord-report", "pair Telegram"],
]) {
  test(`a refusal about ${field} lands on its field`, async ({ page, request }) => {
    await open(page, request, "light", runsOn("account"));
    await openDialog(page);
    await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
    await page.route("**/work/new/coordinator/prepare", (route) =>
      route.fulfill({ json: { schemaVersion: 2, result: { outcome: "refused", field, text: "Example refusal. Nothing was started." } } }),
    );
    await page.locator("#work-coord-prepare").click();
    await expect(page.locator(`#work-coord-${field}-error`)).toBeVisible();
    await expect(page.locator(`#work-coord-${field}-error`)).toContainText("Example refusal. Nothing was started.");
    await expect(page.locator(`#work-coord-${field}-error`)).toContainText(advice);
    await expect(page.locator(input).first()).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator(input).first()).toBeFocused();
    await noViolations(page);
  });
}

test("the core's own account refusal is shown when the account goes away before the review", async ({ page, request }) => {
  await open(page, request, "light", runsOn("accounts"));
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-runs").selectOption("account:acct-2");
  await request.post(runsOn("account")[0]);
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-account-error")).toContainText("That account cannot start a headless Claude Code session now.");
});

test("an older core offers its routes and is sent no account", async ({ page, request }) => {
  await open(page, request, "light", runsOn("older"));
  const payloads = preparedPayloads(page);
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await expect(page.locator("#work-coord-runs option")).toHaveCount(2);
  await expect(page.locator("#work-coord-runs")).toHaveValue("route:claude-opus-high");
  await expect(page.locator("#work-coord-model")).toBeHidden();
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review")).toBeVisible();
  expect(payloads).toHaveLength(1);
  expect(payloads[0].route).toBe("claude-opus-high");
  for (const key of ["account", "model", "effort"]) expect(payloads[0]).not.toHaveProperty(key);
});

test("an older core without a route points to Routes", async ({ page, request }) => {
  await open(page, request, "light", runsOn("older-none"));
  await openDialog(page);
  await expect(page.locator("#work-coord-none")).toHaveText("No headless Claude Code route is turned on. Turn one on in Routes");
  await expect(page.locator("#work-coord-none-link")).toHaveAttribute("href", "routes");
  await expect(page.locator("#work-coord-prepare")).toBeDisabled();
});

const unavailableLines = ["claude-c · Check its sign-in on Accounts first.", "claude-d · Needs a review on Accounts."];

test("accounts that cannot run a coordinator are named beside one that can", async ({ page, request }, testInfo) => {
  await open(page, request, "light", runsOn("some-unavailable"));
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await expect(page.locator("#work-coord-runs")).toHaveValue("account:acct-1");
  await expect(page.locator("#work-coord-runs option")).toHaveCount(1);
  await expect(page.locator("#work-coord-unavailable li")).toHaveText(unavailableLines);
  await expect(page.locator("#work-coord-unavailable a")).toHaveAttribute("href", "accounts");
  await expect(page.locator("#work-coord-unavailable-title")).toBeHidden();
  await noViolations(page);
  await shoot(page, testInfo, "coordinator-some-unavailable");
  await page.locator("#work-coord-prepare").click();
  await expect(page.locator("#work-coord-review-lines")).toContainText("on claude-a (claude-opus-5-5, medium)");
});

test("when every account is unavailable the reasons replace the empty line", async ({ page, request }, testInfo) => {
  await open(page, request, "light", runsOn("all-unavailable"));
  await openDialog(page);
  await page.locator("#work-coord-project-pick").selectOption("/workspace/example-site");
  await page.locator("#work-coord-goal").fill("Publish the fictional guide");
  await expect(page.locator("#work-coord-unavailable li")).toHaveText(unavailableLines);
  await expect(page.locator("#work-coord-unavailable-title")).toBeVisible();
  await expect(page.locator("#work-coord-none")).toBeHidden();
  await expect(page.locator("#work-coord-runs")).toBeHidden();
  await expect(page.locator("#work-coord-prepare")).toBeDisabled();
  await noViolations(page);
  await shoot(page, testInfo, "coordinator-all-unavailable");
  await page.locator("#work-coord-unavailable a").click();
  await expect(page).toHaveURL(/\/accounts$/);
  await request.post(runsOn("account")[0]);
  await page.goto(studio + "work");
  await openDialog(page);
  await expect(page.locator("#work-coord-goal")).toHaveValue("Publish the fictional guide");
  await expect(page.locator("#work-coord-runs")).toHaveValue("account:acct-1");
  await expect(page.locator("#work-coord-unavailable")).toBeHidden();
});

for (const value of ["older", "older-none"]) {
  test(`an older core (${value}) shows no unavailable accounts`, async ({ page, request }) => {
    await open(page, request, "light", runsOn(value));
    await openDialog(page);
    await expect(page.locator("#work-coord-unavailable")).toHaveCount(1);
    await expect(page.locator("#work-coord-unavailable")).toBeHidden();
    await expect(page.locator("#work-coord-none")).toBeVisible({ visible: value === "older-none" });
  });
}

for (const [value, labels] of [
  ["route-accounts", [
    "claude-opus-high — claude-opus-5-5 · high — claude-a",
    "claude-sonnet — claude-sonnet-5-5 · medium — claude-b",
    "claude-haiku — claude-haiku-5-5 · low",
  ]],
  ["older", [
    "claude-opus-high — claude-opus-5-5 · high",
    "claude-sonnet — claude-sonnet-5-5 · medium",
  ]],
]) {
  test(`Runs on names a route's account and never shows its ID with ${value}`, async ({ page, request }) => {
    await open(page, request, "light", runsOn(value));
    await openDialog(page);
    await expect(page.locator('#work-coord-runs option[value^="route:"]')).toHaveText(labels);
    await expect(page.locator("#work-coord-runs")).toHaveValue("route:claude-opus-high");
    await expect(page.locator("#work-coord-runs")).not.toContainText("acct-");
  });
}
