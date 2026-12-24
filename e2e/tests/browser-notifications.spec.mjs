import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function setup(request, ...steps) {
  for (const step of ["reset", "menu?notifying=false", ...steps]) await fixture(request, step);
}

async function fixture(request, step) {
  expect((await request.post(`/fixture/${step}`)).ok()).toBe(true);
}

async function stub(page, permission, { answer = permission, broken = false } = {}) {
  await page.addInitScript(({ permission, answer, broken }) => {
    window.posted = [];
    window.asked = 0;
    if (permission === "unsupported") {
      delete window.Notification;
      return;
    }
    window.Notification = class extends EventTarget {
      static permission = permission;
      static async requestPermission() {
        window.asked++;
        this.permission = answer;
        return answer;
      }
      constructor(title, options) {
        super();
        if (broken) throw new TypeError("Illegal constructor");
        window.posted.push({ title, ...options });
        window.lastNotification = this;
      }
      close() {}
    };
  }, { permission, answer, broken });
}

async function visit(page, path) {
  await page.goto(studio + path);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

async function changeSetting(page, id) {
  await page.locator(`[data-settings-action="${id}"]`).click();
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
}

async function turnOn(page) {
  await visit(page, "settings");
  await changeSetting(page, "browser");
  await expect(page.locator('[data-setting-row="browser"] .chip')).toHaveText("On");
}

async function begin(page, request, value) {
  await fixture(request, `notices?value=${value}`);
  const count = value === "none" ? 0 : value.split(",").length;
  await expect.poll(() => page.evaluate(() => JSON.parse(document.getElementById("board-meta").dataset.notices).length)).toBe(count);
}

const bodies = (page) => page.evaluate(() => window.posted.map((n) => n.body));
const asked = (page) => page.evaluate(() => window.asked);

async function settled(page) {
  await page.waitForTimeout(400);
}

test.afterEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

test("a granted browser shows each new enabled notice once and none from page load", async ({ page, request }) => {
  await setup(request, "notices?value=limit");
  await stub(page, "granted");
  await turnOn(page);
  await visit(page, "");
  await settled(page);
  expect(await bodies(page)).toEqual([]);
  await begin(page, request, "limit,asked");
  await expect.poll(() => bodies(page)).toEqual(["A loop is asking you a question."]);
  expect(await page.evaluate(() => window.posted[0].title)).toBe("looptender");
  await fixture(request, "advance");
  await settled(page);
  expect(await bodies(page)).toHaveLength(1);
  await begin(page, request, "limit,asked,lane");
  await settled(page);
  expect(await bodies(page)).toHaveLength(1);
  await page.reload();
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await fixture(request, "advance");
  await settled(page);
  expect(await bodies(page)).toEqual([]);
});

test("notices of one group that begin together make one notification", async ({ page, request }) => {
  await setup(request, "notices?value=none");
  await stub(page, "granted");
  await turnOn(page);
  await begin(page, request, "asked,asked-docs");
  await expect.poll(() => bodies(page)).toEqual(["2 loops are asking you a question."]);
});

test("a cut-off read neither repeats a notice nor sets the starting list", async ({ page, request }) => {
  await setup(request, "notices?value=none&complete=false");
  await stub(page, "granted");
  await turnOn(page);
  await fixture(request, "notices?value=asked&complete=true");
  await settled(page);
  expect(await bodies(page)).toEqual([]);
  await begin(page, request, "asked,limit");
  await expect.poll(() => bodies(page)).toHaveLength(1);
  await fixture(request, "notices?value=none&complete=false");
  await settled(page);
  await begin(page, request, "none");
  await begin(page, request, "asked");
  await expect.poll(() => bodies(page)).toHaveLength(2);
});

test("a cut-off read that drops a notice does not show it again", async ({ page, request }) => {
  await setup(request, "notices?value=none");
  await stub(page, "granted");
  await turnOn(page);
  await begin(page, request, "asked");
  await expect.poll(() => bodies(page)).toHaveLength(1);
  const id = await page.evaluate(() => document.getElementById("board-meta").dataset.notices);
  await page.evaluate((ids) => {
    const meta = document.createElement("div");
    meta.dataset.notices = "[]";
    meta.dataset.noticesComplete = "false";
    applyMeta(meta);
    meta.dataset.notices = ids;
    meta.dataset.noticesComplete = "true";
    applyMeta(meta);
  }, id);
  await settled(page);
  expect(await bodies(page)).toHaveLength(1);
});

test("the macOS menu keeps the browser quiet and its notices are not shown later", async ({ page, request }) => {
  await setup(request, "menu?notifying=true", "notices?value=none");
  await stub(page, "granted");
  await turnOn(page);
  await expect(page.locator("[data-notify-browser-text]")).toHaveText("The macOS menu is notifying, so this browser stays quiet.");
  const read = page.waitForResponse((response) => response.url().endsWith("/api/v2/settings"));
  await begin(page, request, "asked");
  await read;
  await settled(page);
  expect(await bodies(page)).toEqual([]);
  await fixture(request, "menu?notifying=false");
  await fixture(request, "advance");
  await settled(page);
  expect(await bodies(page)).toEqual([]);
  await begin(page, request, "asked,limit");
  await expect.poll(() => bodies(page)).toEqual(["A loop stopped: usage limit."]);
});

test("permission is asked only on a click in Settings", async ({ page, request }, testInfo) => {
  await setup(request, "notices?value=none");
  await stub(page, "default", { answer: "granted" });
  await visit(page, "");
  await visit(page, "settings");
  const status = page.locator("[data-notify-browser-text]");
  const allow = page.getByRole("button", { name: "Allow in this browser…" });
  await expect(status).toHaveText("Browser notifications are off, so this browser shows none.");
  await expect(allow).toBeHidden();
  await changeSetting(page, "browser");
  await expect(status).toHaveText("This browser has not allowed notifications from Studio yet.");
  await begin(page, request, "asked");
  await settled(page);
  expect(await asked(page)).toBe(0);
  expect(await bodies(page)).toEqual([]);
  const results = await new AxeBuilder({ page }).include("[data-settings-notifications]").withTags(wcag).analyze();
  expect(results.violations.map((v) => v.id)).toEqual([]);
  if (process.env.SCREENSHOT_DIR) {
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.locator("[data-settings-notifications]").screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-notices.png`) });
  }
  await allow.click();
  expect(await asked(page)).toBe(1);
  await expect(allow).toBeHidden();
  await expect(status).toContainText("while a Studio page stays open");
  await settled(page);
  expect(await bodies(page)).toEqual([]);
  await begin(page, request, "asked,limit");
  await expect.poll(() => bodies(page)).toHaveLength(1);
});

for (const [name, permission, options, words] of [
  ["blocks them", "denied", {}, "This browser blocks notifications from Studio."],
  ["has no notifications", "unsupported", {}, "This browser cannot show notifications from this page."],
]) {
  test(`Settings says so when the browser ${name}`, async ({ page, request }) => {
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await setup(request, "notices?value=none");
    await stub(page, permission, options);
    await turnOn(page);
    await expect(page.locator("[data-notify-browser-text]")).toContainText(words);
    await expect(page.locator("[data-notify-allow]")).toBeHidden();
    await begin(page, request, "asked");
    await expect(page.locator(".settings-notice")).toHaveCount(1);
    expect(await bodies(page)).toEqual([]);
    expect(errors).toEqual([]);
  });
}

test("a browser that refuses to show one says so without an error", async ({ page, request }) => {
  const errors = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await setup(request, "notices?value=none");
  await stub(page, "granted", { broken: true });
  await turnOn(page);
  await begin(page, request, "asked");
  await expect(page.locator("[data-notify-browser-text]")).toHaveText("This browser cannot show notifications from this page.");
  expect(errors).toEqual([]);
});

test("names show in notices only with identifiers on and leave the list with them", async ({ page, request }) => {
  await setup(request, "notices?value=hold");
  await stub(page, "granted");
  await turnOn(page);
  const list = page.locator("[data-notify-notices]");
  await expect(list).toContainText("A loop was held.");
  await expect(list.locator(".sub")).toHaveText("just now");
  await expect(list.locator("a")).toHaveAttribute("href", "./?loop=k-docs");
  const toggle = page.getByRole("switch", { name: "Show identifiers in this tab" });
  await toggle.click();
  await expect(list).toContainText("Example Docs was held.");
  await begin(page, request, "asked");
  await expect.poll(() => bodies(page)).toEqual(["Example API is asking you a question."]);
  await expect(list).toContainText("Example Docs is no longer held.");
  await toggle.click();
  await expect(list).toContainText("A loop is asking you a question.");
  expect(await page.locator("[data-settings-notifications]").textContent()).not.toMatch(/Example (API|Docs)/);
});

test("a remote session never names a loop in a notice", async ({ page, request }) => {
  await setup(request, "notices?value=none");
  await stub(page, "granted");
  await turnOn(page);
  await fixture(request, "changes?value=remote");
  await visit(page, "settings");
  await begin(page, request, "asked");
  await expect.poll(() => bodies(page)).toEqual(["A loop is asking you a question."]);
  await expect(page.locator("[data-notify-notices]")).toContainText("A loop is asking you a question.");
});

test("a click on a notification opens its loop", async ({ page, request }) => {
  await setup(request, "notices?value=none");
  await stub(page, "granted");
  await turnOn(page);
  await begin(page, request, "asked");
  await expect.poll(() => bodies(page)).toHaveLength(1);
  await page.evaluate(() => window.lastNotification.dispatchEvent(new Event("click")));
  await expect(page).toHaveURL(/\/studio\/\?loop=k-api$/);
});

test("an older core changes nothing in Settings and is never asked for notices", async ({ page, request }) => {
  await setup(request);
  await stub(page, "granted");
  const reads = [];
  page.on("request", (r) => { if (r.url().includes("/api/v2/snapshot")) reads.push(r.url()); });
  await turnOn(page);
  await fixture(request, "advance");
  await settled(page);
  await expect(page.locator("[data-notify-browser]")).toBeHidden();
  await expect(page.locator("[data-notify-recent]")).toBeHidden();
  expect(reads).toEqual([]);
  expect(await bodies(page)).toEqual([]);
});
