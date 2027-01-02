import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const question = "Start the Looptender menu when you log in?";

async function visit(page, request, path, ...steps) {
  for (const step of ["reset", ...steps]) {
    expect((await request.post(`/fixture/${step}`)).ok()).toBe(true);
  }
  await page.goto(studio + path);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

async function confirmReview(page, title) {
  await expect(page.locator("#review")).toBeVisible();
  await expect(page.locator("#review")).toContainText(title);
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
}

async function menuLogin(request) {
  const doc = await (await request.get("/s/dev/api/v2/settings")).json();
  return doc.menuLogin;
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

test("Settings has no Menu section when the core does not offer start at login", async ({ page, request }) => {
  await visit(page, request, "settings");
  await expect(page.locator("[data-notify-mode-note]")).toHaveText("Review on this device");
  await expect(page.locator("[data-settings-menu]")).toBeHidden();
  await expect(page.locator("[data-menu-jump]")).toHaveCount(0);
});

test("the Start at login switch is off, turns on through a review and turns off again", async ({ page, request }) => {
  await visit(page, request, "settings", "menu-login?value=off");
  const toggle = page.locator("[data-menu-login-switch]");
  await expect(page.locator("[data-settings-menu]")).toBeVisible();
  await page.locator("[data-menu-jump]").click();
  await expect(page.locator("h2#h-menu:target")).toBeInViewport();
  await expect(page.locator(".section-jumps a").nth(1)).toHaveText("Notifications");
  await expect(page.locator(".section-jumps a").nth(2)).toHaveText("Menu");
  await expect(page.locator(".section-jumps a").nth(3)).toHaveText("Identifiers");
  await expect(toggle).toHaveRole("switch");
  await expect(toggle).toHaveAccessibleName("Start at login");
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await expect(toggle).toBeEnabled();
  await expect(page.locator("[data-menu-login-state]")).toHaveText("Off");
  await expect(page.locator("[data-menu-login-note]")).toBeHidden();
  const results = await new AxeBuilder({ page }).withTags(wcag).include("[data-settings-menu]").analyze();
  expect(results.violations).toEqual([]);

  await toggle.click();
  await confirmReview(page, "Start the menu at login");
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect(page.locator("[data-menu-login-state]")).toHaveText("On");
  expect(await menuLogin(request)).toMatchObject({ startAtLogin: true, asked: true });

  await toggle.click();
  await confirmReview(page, "Stop starting the menu at login");
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  expect(await menuLogin(request)).toMatchObject({ startAtLogin: false, asked: true });
});

test("closing the review leaves the switch as it was", async ({ page, request }) => {
  await visit(page, request, "settings", "menu-login?value=on");
  const toggle = page.locator("[data-menu-login-switch]");
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await toggle.click();
  await expect(page.locator("#review")).toBeVisible();
  await page.locator("#review-cancel").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  expect(await menuLogin(request)).toMatchObject({ startAtLogin: true });
});

test("a read-only session sees the switch and cannot use it", async ({ page, request }) => {
  await visit(page, request, "settings", "menu-login?value=on", "changes?value=off", "person?value=false");
  const toggle = page.locator("[data-menu-login-switch]");
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect(toggle).toBeDisabled();
  await expect(page.locator("[data-menu-login-note]")).toHaveText("Read-only");
});

for (const [name, steps] of [
  ["an agent's session", ["person?value=false"]],
  ["a session that only allows loop controls", ["changes?value=controls"]],
  ["an agent's session that only allows loop controls", ["changes?value=controls", "person?value=false"]],
]) {
  test(`${name} can turn Start at login off and cannot turn it on`, async ({ page, request }) => {
    await visit(page, request, "settings", "menu-login?value=on", ...steps);
    const toggle = page.getByRole("switch", { name: "Start at login" });
    await expect(toggle).toHaveAttribute("aria-checked", "true");
    await expect(toggle).toBeEnabled();
    await expect(page.locator("[data-menu-login-note]")).toHaveText("Off only");
    await toggle.click();
    await confirmReview(page, "Stop starting the menu at login");
    await expect(toggle).toHaveAttribute("aria-checked", "false");
    await expect(toggle).toBeDisabled();
    expect(await menuLogin(request)).toMatchObject({ startAtLogin: false });
    const refused = await request.post("/s/dev/api/v2/settings/prepare", {
      headers: { "X-Keepgoing-Form": (await (await request.get("/s/dev/api/v2/")).json()).form },
      data: { action: "set_menu_start_at_login", enabled: true },
    });
    expect(refused.status()).toBe(403);
    expect(await menuLogin(request)).toMatchObject({ startAtLogin: false });
  });
}

test("a setting that cannot be read is said and offers no switch", async ({ page, request }) => {
  await visit(page, request, "settings", "menu-login?value=unreadable");
  await expect(page.locator("[data-menu-login-problem]")).toHaveText("The Start at login setting cannot be read.");
  await expect(page.locator("[data-menu-login-switch]")).toBeHidden();
  await page.goto(studio);
  await expect(page.locator("[data-menu-login-ask]")).toHaveAttribute("data-state", "read");
  await expect(page.locator("[data-menu-login-ask]")).toBeHidden();
});

test("Overview asks once and Start at login opens a review", async ({ page, request }, testInfo) => {
  await visit(page, request, "", "menu-login?value=unasked");
  const card = page.locator("[data-menu-login-ask]");
  await expect(card).toBeVisible();
  await expect(card.locator("p")).toContainText("You can change this in Settings.");
  if (process.env.SCREENSHOT_DIR) {
    await card.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-login-question.png`) });
  }
  const heading = card.getByRole("heading", { name: question });
  await expect(heading).toBeVisible();
  await expect(heading).toHaveCSS("text-transform", "none");
  await expect(heading).toHaveCSS("font-family", await card.locator("p").evaluate((p) => getComputedStyle(p).fontFamily));
  await expect(card).toHaveAttribute("data-state", "asking");
  await expect(card.getByRole("button")).toHaveText(["Start at login…", "Not now…"]);
  await expect(card.getByRole("button", { name: "Start at login…", exact: true })).toBeVisible();
  await expect(card.getByRole("button", { name: "Not now…", exact: true })).toBeVisible();
  const results = await new AxeBuilder({ page }).withTags(wcag).include("[data-menu-login-ask]").analyze();
  expect(results.violations).toEqual([]);

  expect((await request.post("/fixture/advance")).ok()).toBe(true);
  await expect(card).toBeVisible();

  await card.getByRole("button", { name: "Start at login…", exact: true }).click();
  await confirmReview(page, "Start the menu at login");
  await expect(card).toHaveAttribute("data-state", "read");
  await expect(card).toBeHidden();
  expect(await menuLogin(request)).toMatchObject({ startAtLogin: true, asked: true });

  await page.reload();
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(card).toBeHidden();
});

test("Not now leaves start at login off and the question does not come back", async ({ page, request }) => {
  await visit(page, request, "", "menu-login?value=unasked");
  const card = page.locator("[data-menu-login-ask]");
  await card.getByRole("button", { name: "Not now…", exact: true }).click();
  await confirmReview(page, "Do not start the menu at login");
  await expect(card).toHaveAttribute("data-state", "read");
  await expect(card).toBeHidden();
  expect(await menuLogin(request)).toMatchObject({ startAtLogin: false, asked: true });

  await page.goto(studio + "settings");
  await expect(page.locator("[data-menu-login-switch]")).toHaveAttribute("aria-checked", "false");
});

function settingsReads(page) {
  const reads = [];
  page.on("request", (r) => {
    if (new URL(r.url()).pathname === "/s/dev/api/v2/settings") reads.push(r.url());
  });
  return reads;
}

for (const [name, steps] of [
  ["an answered question", ["menu-login?value=off"]],
  ["a core that does not offer it", []],
]) {
  test(`Overview reads the setting and does not ask with ${name}`, async ({ page, request }) => {
    const reads = settingsReads(page);
    await visit(page, request, "", ...steps);
    const card = page.locator("[data-menu-login-ask]");
    await expect(card).toHaveAttribute("data-state", "read");
    await expect(card).toBeHidden();
    expect(reads).toHaveLength(1);
  });
}

for (const [name, steps] of [
  ["an agent's session", ["menu-login?value=unasked", "person?value=false"]],
  ["a session that only allows loop controls", ["menu-login?value=unasked", "changes?value=controls"]],
  ["a read-only session", ["menu-login?value=unasked", "changes?value=off"]],
  ["a remote session", ["menu-login?value=unasked", "changes?value=remote", "person?value=false"]],
]) {
  test(`Overview neither reads the setting nor asks in ${name}`, async ({ page, request }) => {
    const reads = settingsReads(page);
    await visit(page, request, "", ...steps);
    const card = page.locator("[data-menu-login-ask]");
    await expect(card).toHaveAttribute("data-state", "none");
    await expect(card).toBeHidden();
    expect(reads).toHaveLength(0);
  });
}

test("Overview waits to know that the session is a person's before it reads or asks", async ({ page, request }) => {
  for (const step of ["reset", "menu-login?value=unasked"]) {
    expect((await request.post(`/fixture/${step}`)).ok()).toBe(true);
  }
  const reads = settingsReads(page);
  let release;
  const held = new Promise((resolve) => {
    release = resolve;
  });
  await page.route((url) => url.pathname === "/s/dev/api/v2/", async (route) => {
    await held;
    await route.continue();
  });
  await page.goto(studio);
  const card = page.locator("[data-menu-login-ask]");
  await expect(page.locator("#h-loops")).toBeVisible();
  await expect(card).toHaveAttribute("data-state", "session");
  await expect(card).toBeHidden();
  expect(reads).toHaveLength(0);
  release();
  await expect(card).toHaveAttribute("data-state", "asking");
  await expect(card).toBeVisible();
  expect(reads).toHaveLength(1);
});
