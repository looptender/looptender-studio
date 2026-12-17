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
    await expect(page.locator("#work-coord-route")).toHaveValue("claude-opus-high");
    await expect(page.locator("#work-coord-launches")).toHaveText("2 of 6 coordinator launches in the last 24 hours on this device.");
    await expect(page.locator("#work-coord-report option[value=telegram]")).toBeDisabled();
    await page.locator("#work-coord-form input[name=agreement][value=local]").check();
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
