import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { useFont } from "./fonts.mjs";

const studio = "/s/dev/studio/";
const command = "looptender studio --allow-changes";
const threadReason = "This Studio session was opened from a BB thread environment, not a person's terminal; open Studio from a plain terminal or relaunch LooptenderMenu from Finder.";
const limited = [
  {
    name: "controls",
    setup: ["changes?value=controls"],
    label: "Loop controls",
    says: ["You can start coordinators and lanes after review.", "You can pause, stop and resume loops.", "archive or move loops, go away", "accounts, routes, schedules or general settings"],
    omits: ["BB thread", "looptender studio stop"],
  },
  {
    name: "off",
    setup: ["changes?value=off", "person?value=false"],
    label: "Read-only",
    says: ["This session shows everything and changes nothing."],
    omits: ["BB thread", "looptender studio stop"],
  },
  {
    name: "non-person",
    setup: ["person?value=false"],
    label: "Limited session",
    says: ["Some actions are refused in this session.", threadReason, "looptender studio stop"],
    omits: ["Account and route management is off."],
  },
  {
    name: "non-person-controls",
    setup: ["person?value=false", "changes?value=controls"],
    label: "Limited session",
    says: ["Account and route management is off.", threadReason],
    omits: ["You can start coordinators and lanes", "You can pause, stop and resume loops."],
  },
  {
    name: "unknown",
    setup: ["changes?value=example-future"],
    label: "Access unknown",
    says: ["does not recognize this session's access"],
    omits: ["BB thread", "Account and route management is off."],
  },
];

async function visit(page, request, setup, path = "") {
  await request.post("/fixture/reset");
  for (const step of setup) {
    expect((await request.post(`/fixture/${step}`)).ok()).toBe(true);
  }
  const info = page.waitForResponse((response) => response.url().endsWith("/s/dev/api/v2/"));
  await page.goto(studio + path);
  await info;
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

async function save(page, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-access-${name}.png`) });
}

test.beforeEach(async ({ page }, testInfo) => {
  if (testInfo.project.name === "desktop") await page.setViewportSize({ width: 1366, height: 768 });
});

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const mode of limited) {
  test(`a ${mode.name} session names its access and says how to switch`, async ({ page, request }, testInfo) => {
    await visit(page, request, mode.setup);
    const open = page.locator("[data-access-open]:visible");
    await expect(open).toHaveCount(1);
    await expect(open).toHaveText(mode.label);
    await expect(open).toHaveAccessibleName(`${mode.label}: what this session can do and how to switch`);
    await expect(open).toBeInViewport({ ratio: 1 });
    await expect(page.locator("[data-mode-chip]:visible")).toHaveCount(0);

    await open.focus();
    await page.keyboard.press("Enter");
    const about = page.getByRole("dialog", { name: mode.label });
    await expect(about).toBeVisible();
    await expect(about).toBeInViewport({ ratio: 1 });
    for (const text of [...mode.says, "Open Studio in the macOS menu", command, "Switching disconnects open Studio pages."]) {
      await expect(about).toContainText(text, { useInnerText: true });
    }
    for (const text of mode.omits) {
      await expect(about).not.toContainText(text, { useInnerText: true });
    }
    await expect(about.getByRole("button")).toHaveCount(1);
    await expect(about.getByRole("link")).toHaveCount(0);
    await page.keyboard.press("Tab");
    await expect(about.getByRole("button", { name: "Copy command" })).toBeFocused();
    const axe = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(axe.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(page.viewportSize().width);
    await save(page, testInfo, mode.name);

    await page.keyboard.press("Escape");
    await expect(about).toBeHidden();
    await expect(open).toBeFocused();
  });
}

test("a missing form does not imply a read-only session", async ({ page, request }) => {
  await visit(page, request, []);
  for (const [info, message] of [
    [{}, "Studio couldn’t check access. Reload and try again."],
    [{ changes: "controls", person: true }, "Studio couldn’t prepare this change with Loop controls."],
    [{ changes: "all" }, "Studio couldn’t prepare this change. Reload and try again."],
    [{ changes: "remote" }, "This change is unavailable in a remote session."],
    [{ changes: "off" }, "Changes are off in this session."],
  ]) {
    await page.route("**/s/dev/api/v2/", (route) => route.fulfill({ json: info }), { times: 1 });
    await page.locator('[data-action="pause"][data-key="all"]').click();
    await expect(page.locator("#review-result")).toContainText(message);
    await expect(page.locator("#review-confirm")).toBeHidden();
    await page.keyboard.press("Escape");
  }
});

test("read-only loop and account actions open access help without a review", async ({ page, request }, testInfo) => {
  const posts = [];
  page.on("request", (req) => {
    if (req.method() === "POST") posts.push(req.url());
  });
  for (const [path, selector, name] of [
    ["", '[data-action="pause"][data-key="all"]', "pause"],
    ["accounts", 'button[data-account-action="set_default_route_order"]', "account"],
    ["work?loop=k-api", '.work-detail button[data-action="stop"]', "drawer"],
  ]) {
    await visit(page, request, ["changes?value=off"], path);
    await expect(page.locator("body")).toHaveAttribute("data-changes", "off");
    const action = page.locator(selector).first();
    await action.press("Enter");
    const about = page.getByRole("dialog", { name: "Read-only" });
    await expect(about).toContainText(command);
    await page.keyboard.press("Tab");
    await expect(about.getByRole("button", { name: "Copy command" })).toBeFocused();
    await expect(page.locator("#review")).toBeHidden();
    await save(page, testInfo, name);
    await page.keyboard.press("Escape");
    await expect(action).toBeFocused();
    await action.click();
    await about.getByRole("button", { name: "Close" }).click();
    await expect(about).toBeHidden();
  }
  expect(posts).toEqual([]);
});

test("a saved read-only label does not override a fresh reply or hide a refusal", async ({ page, request }) => {
  await visit(page, request, ["changes?value=off"]);
  await expect(page.locator("body")).toHaveAttribute("data-changes", "off");
  const action = page.locator('[data-action="pause"][data-key="all"]');
  const reason = "The example session has expired.";
  await page.route("**/s/dev/api/v2/", (route) => route.fulfill({
    status: 403, json: { result: { outcome: "refused", reason } },
  }), { times: 1 });
  await action.click();
  await expect(page.locator("#review-result")).toContainText(reason);
  await expect(page.locator("#review-confirm")).toBeHidden();
  await page.keyboard.press("Escape");
  await request.post("/fixture/changes?value=all");
  await action.click();
  await expect(page.locator("#review-confirm")).toBeEnabled();
  await page.keyboard.press("Escape");
});

test("read-only help explains the reason and returns focus to Pause all in the away summary", async ({ page, request }, testInfo) => {
  await visit(page, request, ["changes?value=off", "away?state=away"]);
  await expect(page.locator("body")).toHaveAttribute("data-changes", "off");
  await page.locator(".away-indicator:visible").click();
  const pause = page.locator("[data-away-pause-all]");
  const reason = "Only the person who opened this session can make changes.";
  await page.route("**/s/dev/api/v2/", (route) => route.fulfill({ json: { changes: "off", reason } }), { times: 1 });
  await pause.click();
  await expect(page.locator("#access-about")).toContainText(reason);
  await save(page, testInfo, "away-pause");
  await page.keyboard.press("Escape");
  await expect(pause).toBeFocused();
  await expect(page.locator("#away-summary")).toBeVisible();
});

test("full management in a person's session shows no access label", async ({ page, request }) => {
  await visit(page, request, []);
  await expect(page.locator('body[data-changes="all"]')).toHaveCount(1);
  await expect(page.locator("[data-access-open]:visible, [data-mode-chip]:visible")).toHaveCount(0);
});

test("a remote session keeps only its Remote label", async ({ page, request }) => {
  await visit(page, request, ["changes?value=remote", "person?value=false"]);
  await expect(page.locator("[data-mode-chip]:visible")).toHaveText("Remote");
  await expect(page.locator("[data-access-open]:visible")).toHaveCount(0);
});

test("a missing changes value and a missing reason still show limited access", async ({ page, request }) => {
  let info = { schemaVersion: 2, person: true, presence: false };
  await page.route("**/s/dev/api/v2/", (route) => route.fulfill({ json: info }));
  await visit(page, request, []);
  await expect(page.locator("[data-access-open]:visible")).toHaveText("Access unknown");
  info = { schemaVersion: 2, changes: "all", person: false, presence: false };
  await visit(page, request, []);
  const open = page.locator("[data-access-open]:visible");
  await expect(open).toHaveText("Limited session");
  await open.click();
  await expect(page.locator("[data-access-reason]")).toHaveText("Looptender does not count this session as a person's.");
});

for (const font of ["default", "wide"]) {
  test(`the label fits beside the away state in the narrow layouts with the ${font} font`, async ({ page, request }) => {
    if (font === "wide") await useFont(page, "wide");
    for (const width of [320, 390, 430, 800]) {
      await page.setViewportSize({ width, height: 844 });
      for (const away of ["none", "away", "away-extended"]) {
        await visit(page, request, ["changes?value=controls", `away?state=${away}`]);
        const open = page.locator("[data-access-open]:visible");
        await expect(open).toBeInViewport({ ratio: 1 });
        await expect(open).toHaveAccessibleName("Loop controls: what this session can do and how to switch");
        await page.evaluate(() => document.fonts.ready);
        expect.soft(await page.evaluate(() => document.documentElement.scrollWidth), `${width}px, ${away}`).toBeLessThanOrEqual(width);
        await open.click();
        await expect(page.locator("#access-about")).toBeInViewport({ ratio: 1 });
      }
    }
  });
}

test("a recent schedule executor is described as seen recently", async ({ page, request }) => {
  await visit(page, request, [], "schedules");
  await expect(page.locator("[data-schedules-meta] .chip").first()).toHaveText("Executor seen recently");
});
