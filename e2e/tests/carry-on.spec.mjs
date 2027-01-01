import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const details = ["?loop=k-docs", "work?loop=k-docs"];
const command = (n) => `looptender lanes spawn --id carry-on-${n} --route lane-docs --repo /work/example-app --base HEAD --branch lt/carry-on-${n} --prompt-file /private/example/example-docs-carry-on.md -c /private/example/looptender.yaml`;

async function setup(request, ...steps) {
  for (const step of ["reset", ...steps]) expect((await request.post(`/fixture/${step}`)).ok()).toBe(true);
}

async function visit(page, path) {
  const info = page.waitForResponse((r) => /\/api\/v2\/?$/.test(r.url()));
  await page.goto(studio + path);
  await info;
}

async function identifiers(page, on) {
  await visit(page, "settings");
  const toggle = page.getByRole("switch", { name: "Show identifiers in this tab" });
  if ((await toggle.getAttribute("aria-checked")) !== String(on)) await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", String(on));
}

const step = (page) => page.locator(".loop-detail [data-carry-on]");

async function readable(page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(0);
  const { violations } = await new AxeBuilder({ page }).include(".loop-detail").withTags(wcag).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`)).toEqual([]);
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const path of details) {
  test(`with identifiers off the command is absent and the page says how to see it, from ${path}`, async ({ page, request }) => {
    await setup(request, "carry-on?value=ready");
    await visit(page, path);
    await expect(step(page)).toContainText("The observed session is at a usage limit that resets at");
    await expect(step(page)).not.toContainText(/\d{4}-\d\d-\d\dT/);
    await expect(step(page)).toContainText("Not written yet");
    await expect(step(page).getByRole("link", { name: "Show identifiers in Settings" })).toBeVisible();
    expect(await page.content()).not.toContain("lanes spawn --id");
    await readable(page);
    await step(page).getByRole("link", { name: "Show identifiers in Settings" }).click();
    await expect(page).toHaveURL(/settings#h-identifiers$/);
  });

  test(`with identifiers shown the command can be copied and Studio sends nothing, from ${path}`, async ({ page, request }) => {
    await page.addInitScript(() => {
      Object.defineProperty(navigator, "clipboard", { value: { writeText: async (text) => { window.copied = text; } } });
    });
    await setup(request, "carry-on?value=brief");
    await identifiers(page, true);
    const posts = [];
    page.on("request", (r) => r.method() !== "GET" && posts.push(r.url()));
    await visit(page, path);
    await expect(step(page).locator("code")).toHaveText(command(1));
    await expect(step(page)).toContainText("Written");
    await expect(step(page)).toContainText("Run it yourself in a terminal. Studio never does.");
    await expect(step(page).locator("[data-carry-withheld]")).toBeHidden();
    await expect(step(page).getByRole("button")).toHaveCount(1);
    const copy = page.locator("#carry-on-copy");
    await expect(copy).toHaveAccessibleName("Copy command");
    await copy.click();
    await expect(copy).toContainText("Copied");
    expect(await page.evaluate(() => window.copied)).toBe(command(1));
    await readable(page);

    await request.post("/fixture/carry-on?value=next-lane");
    await expect(step(page).locator("code")).toHaveText(command(2));
    await expect(page.locator("#carry-on-copy")).toHaveAttribute("data-copy-command", command(2));
    expect(posts).toEqual([]);

    await request.post("/fixture/carry-on?value=");
    await expect(step(page)).toHaveCount(0);
  });
}

test("hiding identifiers removes the command, and a failed read offers another try", async ({ page, request }) => {
  await setup(request, "carry-on?value=ready");
  await identifiers(page, true);
  await page.route(/snapshot\?identifiers=1$/, (route) => route.fulfill({ status: 500, body: "" }));
  await visit(page, "?loop=k-docs");
  await expect(step(page)).toContainText("Can't read the command. HTTP 500");
  await page.unroute(/snapshot\?identifiers=1$/);
  await step(page).getByRole("button", { name: "Try again" }).click();
  await expect(step(page).locator("code")).toHaveText(command(1));
  await expect(page.locator("#carry-on-copy")).toBeFocused();
  await identifiers(page, false);
  await visit(page, "?loop=k-docs");
  await expect(step(page).getByRole("link", { name: "Show identifiers in Settings" })).toBeVisible();
  expect(await page.content()).not.toContain("lanes spawn --id");
});

test("a remote session is told where the command can be seen", async ({ page, request }) => {
  await setup(request, "carry-on?value=ready", "changes?value=remote");
  await visit(page, "?loop=k-docs");
  await expect(step(page)).toContainText("open Studio on the computer running Looptender");
  await expect(step(page).getByRole("link")).toBeHidden();
  await expect(step(page).locator("[data-carry-command]")).toBeHidden();
  await expect(step(page)).toHaveAttribute("data-carry-command-id", "");
});

for (const [value, words, line] of [
  ["needs-setup", "the loop needs a lane route", "Lanes not set up to carry on"],
  ["routes-spent", "No lane route of this loop can start now", "No lane route free to carry on"],
]) {
  test(`${value} shows the sentence only`, async ({ page, request }) => {
    await setup(request, `carry-on?value=${value}`);
    await identifiers(page, true);
    await visit(page, "");
    await expect(page.locator('tr.loop[data-key="k-docs"] [data-carry-on-line]')).toHaveText(line);
    await visit(page, "?loop=k-docs");
    await expect(step(page)).toContainText(words);
    await expect(step(page).locator("dl, a, button, code")).toHaveCount(0);
  });
}

test("carry-on screenshots", async ({ page, request }, testInfo) => {
  test.skip(!process.env.CARRY_ON_SHOTS || testInfo.project.name !== "desktop", "only on request");
  test.setTimeout(120000);
  mkdirSync(process.env.CARRY_ON_SHOTS, { recursive: true });
  const save = (name) => page.screenshot({ path: join(process.env.CARRY_ON_SHOTS, `${name}.png`) });
  await setup(request, "carry-on?value=ready");
  for (const shown of [false, true]) {
    await identifiers(page, shown);
    for (const colorScheme of ["light", "dark"]) {
      await page.emulateMedia({ colorScheme });
      for (const width of [540, 700, 1080]) {
        for (const height of [500, 700]) {
          await page.setViewportSize({ width, height });
          for (const [name, path] of [["overview", "?loop=k-docs"], ["work", "work?loop=k-docs"], ["list", ""]]) {
            if (name === "list" && shown) continue;
            await visit(page, path);
            if (shown) await expect(step(page).locator("code")).toBeVisible();
            if (name === "list") await page.locator('tr.loop[data-key="k-docs"]').scrollIntoViewIfNeeded();
            else await step(page).evaluate((el) => el.scrollIntoView({ block: "start" }));
            await save(`${colorScheme}-${width}x${height}-${name}${shown ? "-command" : ""}`);
          }
        }
      }
    }
  }
});
