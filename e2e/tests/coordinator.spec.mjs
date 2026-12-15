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
    await expect(page.locator("#toast")).toContainText("Started Example site · Coordinator (Claude Code).");
  });
}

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
  ["uncertain", "could not be confirmed", "it is held for you and nothing is retried"],
  ["failed", "Nothing was started", "must be removed before the project can be launched again"],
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
