import { mkdirSync } from "node:fs";
import { join } from "node:path";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { useFont } from "./fonts.mjs";

const studio = "/s/dev/studio/";
const wcag = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

async function openOlderRoutes(page, request) {
  await open(page, request, "work");
  await request.post("/fixture/limits-plan?value=older");
  await page.goto(studio + "routes");
  await expect(page.locator("[data-routes-preview-section]")).toBeVisible();
}

async function openOld(page, request, path) {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await page.goto(studio + path);
  await expect(page.locator("[data-routes-old]").first()).toBeVisible();
}

async function open(page, request, path = "") {
  await request.post("/fixture/reset");
  await page.goto(studio + path);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
}

async function shootView(page, testInfo, name) {
  const file = `${testInfo.project.name}-${name}.png`;
  await page.screenshot({ path: testInfo.outputPath(file) });
  if (process.env.SCREENSHOT_DIR) {
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({ path: join(process.env.SCREENSHOT_DIR, file) });
  }
}

async function noViolations(page) {
  const results = await new AxeBuilder({ page }).withTags(wcag).analyze();
  expect(
    results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target).join(", ")}`),
  ).toEqual([]);
}

async function shoot(page, testInfo, name) {
  const file = `${testInfo.project.name}-${name}.png`;
  await page.screenshot({ path: testInfo.outputPath(file), fullPage: true });
  if (process.env.SCREENSHOT_DIR) {
    mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
    await page.screenshot({
      path: join(process.env.SCREENSHOT_DIR, file),
      fullPage: true,
    });
  }
}

async function shootPart(locator, testInfo, name) {
  if (!process.env.SCREENSHOT_DIR) return;
  mkdirSync(process.env.SCREENSHOT_DIR, { recursive: true });
  await locator.screenshot({ path: join(process.env.SCREENSHOT_DIR, `${testInfo.project.name}-${name}-part.png`) });
}

function accountCell(page, account, index) {
  return page.locator(`tr[data-account="${account}"] td`).nth(index);
}

function needs(page) {
  return page.locator("a.needs-link b");
}

function isPhone(testInfo) {
  return testInfo.project.name === "phone";
}

test("overview shows needs, a usage strip for every account and the loops table", async ({ page, request }) => {
  await open(page, request);
  await expect(needs(page)).toHaveText("5");
  await expect(page.locator('[data-badge="needs"]')).toHaveCount(0);
  await expect(page.locator('[data-badge="work"] [data-badge-count]')).toHaveText("5");
  await expect(page.locator(".usage-card .usage-name")).toHaveText([
    "claude-a", "claude-b", "codex-a", "antigravity-a", "claude-c", "claude-d", "Grok Build",
  ]);
  await expect(page.locator(".usage-card .usage-provider")).toHaveText([
    "Claude Code", "Claude Code", "Codex", "Antigravity", "Claude Code", "Claude Code", "",
  ]);
  await expect(page.locator('.usage-card[data-account="claude-c"] .bar.stale')).toHaveCount(1);
  await expect(page.locator('.usage-card[data-account="antigravity-a"] .usage-window').first()).toContainText("No reading");
  const claudeA = page.locator('.usage-card[data-account="claude-a"] .usage-window');
  await expect(claudeA.locator(".uw-label")).toHaveText(["5h", "Week"]);
  await claudeA.locator(".uw-label button").nth(1).click();
  await expect(page.locator(".note-pop:popover-open")).toHaveText("Weekly window");
  await page.keyboard.press("Escape");
  await expect(claudeA.first().locator(".uw-value")).toHaveText("64%");
  await expect(claudeA.first().locator(".uw-label button")).toHaveAttribute("title", "5-hour window");
  await expect(page.locator("table.loops").first().locator("thead th")).toHaveText([
    "Loop", "State", "Route", /^Lanes\s*i?\s*BB lanes working, waiting or failed/, "Burn", "Checked",
  ]);
  await expect(page.locator('tr.loop[data-key="k-docs"] td.route .part')).toHaveText([
    "claude-a", "claude-sonnet-5-5",
  ]);
  await expect(page.locator('tr.loop[data-key="k-docs"] td.route')).toHaveText("claude-a · claude-sonnet-5-5");
  await expect(page.locator('tr.loop[data-key="k-site"] .cadence i.gate')).toHaveCount(2);
  await expect(page.locator('tr.loop[data-key="k-batch"] .cadence i.lim')).toHaveCount(1);
  await expect(page.locator('tr.loop[data-key="k-batch"] .cadence')).toHaveAttribute("title", "Current state, not check history");
  await expect(page.getByText("Sends")).toHaveCount(0);
});

test("a loop near its wake limit is listed to review and opens its detail", async ({ page, request }, testInfo) => {
  await open(page, request);
  const need = page.locator('li.need[data-key="k-docs"]');
  await expect(need.locator(".need-loop")).toHaveText("Example docs");
  await expect(need.locator(".chip")).toHaveText("near wake limit");
  await expect(need.locator(".reason")).toHaveText("It is close to its wake limit (186/200).");
  await need.getByRole("link", { name: "Review…" }).click();
  await expect(page).toHaveURL(/\?loop=k-docs$/);
  const detail = page.locator(".loop-detail");
  await expect(detail).toBeVisible();
  await expect(page.locator("#loop-title")).toBeFocused();
  await expect(detail.locator(".hint")).toHaveText("Wakes used 186 of 200");
  await expect(detail.locator(".hint")).toHaveClass(/\battn\b/);
  await expect(page.locator(".loop-layer .scrim")).toBeVisible({ visible: isPhone(testInfo) });
});

test("loop detail is a pane on wide windows and closes with Escape", async ({ page, request }, testInfo) => {
  await open(page, request);
  await page.locator('a.loop-link[href="?loop=k-api"]').click();
  const detail = page.locator(".loop-detail");
  await expect(detail).toBeVisible();
  await expect(detail.locator("#loop-title")).toHaveText("Example API · Coordinator");
  await expect(detail.locator(".ld-lanes li")).toHaveCount(3);
  await detail.locator(".hint").click();
  await expect(page.locator(".note-pop:popover-open")).toHaveText(
    "Messages Looptender sent to keep this loop going; it stops at the cap.",
  );
  await page.keyboard.press("Escape");
  await expect(page.locator(".note-pop:popover-open")).toHaveCount(0);
  if (!isPhone(testInfo)) {
    await expect(page.locator("#ask")).toBeHidden();
  }
  await page.keyboard.press("Escape");
  await expect(detail).toHaveCount(0);
  await expect(page).toHaveURL(new RegExp(`${studio}$`));
  await expect(page.locator('a.loop-link[href="?loop=k-api"]')).toBeFocused();
  if (!isPhone(testInfo)) {
    await expect(page.locator("#ask")).toBeVisible();
  }
});

test("ask is docked on the wide overview and opens elsewhere, unavailable without the core", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts");
  const ask = page.locator("#ask");
  await expect(ask).toBeHidden();
  if (isPhone(testInfo)) {
    await page.locator(".nav-more").click();
  }
  await page.locator(".side-nav a.nav-ask").click();
  await expect(ask).toBeVisible();
  await expect(ask).toContainText("Ask is not available in this session");
  await expect(page.locator("#ask-input")).toBeDisabled();
  await expect(page.locator("#ask-send")).toBeDisabled();
  await expect(page.locator("#ask-setup")).toBeHidden();
  await page.keyboard.press("Escape");
  await expect(ask).toBeHidden();
  await page.goto(studio);
  await expect(ask).toBeVisible({ visible: !isPhone(testInfo) });
});

test("Ask shows the session reason when the core supplies one", async ({ page, request }, testInfo) => {
  const reason = "Ask is unavailable in this read-only session. Open Studio from the menu.";
  let explanation = "";
  await page.route("**/api/v2/", (route) => route.fulfill({
    json: { schemaVersion: 2, changes: "off", person: true, askUnavailableReason: explanation },
  }));
  await open(page, request, "#ask");
  const status = page.locator("#ask-state-text");
  await expect(status).toHaveText("Ask is not available in this session");
  await shootView(page, testInfo, "ask-no-reason");
  explanation = reason;
  await page.reload();
  await expect(status).toHaveText(reason);
  await expect(page.locator("#ask-send")).toBeDisabled();
  await expect(page.locator("#ask-input")).toBeDisabled();
  await expect(page.locator("#ask-settings-open")).toBeHidden();
  await shootView(page, testInfo, "ask-reason");
});

test("work lists coordinators with their lanes and opens a lane read-only", async ({ page, request }, testInfo) => {
  await open(page, request, "work");
  await expect(page.locator("h1")).toHaveText("Work");
  await expect(page.locator(".work-table tr.coord")).toHaveCount(6);
  await expect(page.locator(".work-table tr.lane[data-lane]")).toHaveCount(9);
  await expect(page.locator(".work-table tr.group-head")).toHaveText([/Live\s*5/, /Paused or idle\s*1/]);
  await expect(page.locator(".work-table tr.coord.quiet")).toHaveCount(1);
  await expect(page.locator(".filters a", { hasText: "Retired" })).toHaveAttribute("href", "work?filter=retired");
  await expect(page.locator(".filters a")).toHaveText([/^All/, /^Needs you/, /^Running/, /^Settled/, /^Earlier lanes/, /^Retired/]);
  await expect(page.locator('.work-table tr.coord[data-key="k-site"]')).not.toHaveClass(/quiet/);
  await expect(page.locator('.filters a[aria-current="true"] b')).toHaveText(String(await page.locator(".work-table tr.coord, .work-table tr.lane[data-lane]").count()));
  const laneColour = (key, lane) => page.locator(`.work-table tr.coord[data-key="${key}"] ~ tr.lane[data-lane="${lane}"] td.state .state-line > span`).first().evaluate((el) => getComputedStyle(el).color);
  const failedColour = await laneColour("k-api", "bb-3");
  await page.goto(studio + "work?filter=earlier");
  await expect(page.locator('.work-table tr.lane.quiet[data-lane="bb-1"]')).toHaveCount(1);
  expect(await laneColour("k-paused", "bb-1")).toBe(failedColour);
  await page.goto(studio + "work");
  await expect(page.locator('[data-badge="work"] [data-badge-count]')).toHaveText("5");
  await page.locator(".filters a", { hasText: "Settled" }).click();
  await expect(page).toHaveURL(/work\?filter=settled$/);
  await expect(page.locator(".work-table tr.lane[data-lane]")).toHaveCount(2);
  await page.locator('tr[data-lane="usage-reading"] a.loop-link').click();
  const detail = page.locator(".work-detail");
  await expect(detail.locator("#loop-title")).toHaveText("usage-reading");
  await expect(detail.locator("#loop-title")).toBeFocused();
  await expect(detail).toContainText("prompt.md");
  await expect(detail.locator(".report-text")).toHaveCount(0);
  await detail.locator("a.open-link", { hasText: "Open report.md" }).click();
  await expect(detail.locator(".report-text")).toContainText("Opened example-app pull request 42");
  await expect(detail.locator("[data-action]")).toHaveCount(0);
  await expect(detail.locator("[data-work-transcript]")).toBeVisible();
  await expect(detail).toContainText("Supervision only · open in Claude Code");
  if (isPhone(testInfo)) {
    await expect(page.locator('.work-table td[data-label="Route"]').first()).toBeHidden();
  } else {
    await expect(page.locator("#ask")).toBeHidden();
  }
  await page.keyboard.press("Escape");
  await expect(page.locator(".work-detail")).toHaveCount(0);
  await expect(page).toHaveURL(/work\?filter=settled$/);
});

test("usage card bars line up across cards whatever their windows", async ({ page, request }, testInfo) => {
  await open(page, request);
  const cards = page.locator(".usage-card");
  await expect(cards).toHaveCount(7);
  for (const card of await cards.all()) {
    await expect(card.locator(".usage-window")).toHaveCount(2);
  }
  await expect(page.locator(".usage-strip")).not.toContainText(/primary|secondary/i);
  const rows = await cards.evaluateAll((els) =>
    els.map((el) => ({
      top: Math.round(el.getBoundingClientRect().top),
      bars: [...el.querySelectorAll(".usage-window .bar")].map((b) => Math.round(b.getBoundingClientRect().top - el.getBoundingClientRect().top)),
    })),
  );
  const byRow = new Map();
  for (const r of rows) {
    if (!byRow.has(r.top)) byRow.set(r.top, []);
    byRow.get(r.top).push(r.bars);
  }
  for (const group of byRow.values()) {
    for (const bars of group) {
      expect(bars).toEqual(group[0]);
    }
  }
  await shoot(page, testInfo, "usage-cards");
});

test("accounts lists every provider with usage bars", async ({ page, request }) => {
  await open(page, request, "accounts");
  await expect(page.locator("tr[data-account]")).toHaveCount(7);
  await expect(page.locator("table.accounts thead th").nth(1)).toHaveText("Tightest");
  await expect(page.locator("table.accounts thead th").nth(2)).toHaveText("Next");
  await expect(accountCell(page, "claude-a", 0).locator(".win-name")).toHaveText("5h");
  await accountCell(page, "claude-a", 0).locator(".win-name button").click();
  await expect(page.locator(".note-pop:popover-open")).toHaveText("5-hour window");
  await page.keyboard.press("Escape");
  await accountCell(page, "codex-a", 0).locator(".win-name button").focus();
  await page.keyboard.press("Enter");
  await expect(page.locator(".note-pop:popover-open")).toHaveText("Weekly window");
  await page.keyboard.press("Escape");
  await expect(accountCell(page, "claude-a", 0).locator(".win-value")).toHaveText("64%");
  await expect(accountCell(page, "codex-a", 0).locator(".win-name")).toHaveText("Week");
  await expect(accountCell(page, "claude-a", 3)).toContainText("9%/h");
  await expect(accountCell(page, "claude-a", 4)).toContainText("2d · Week");
  await expect(page.locator("main")).not.toContainText(/primary|secondary/i);
  await expect(accountCell(page, "antigravity-a", 6)).toContainText("no reading");
  await expect(page.locator('[data-account-group="antigravity"] [id^="note-col-read"]')).toContainText("antigravity-a reports no usage reading yet.");
  await page.locator('tr[data-account="Grok Build"] .note').click();
  await expect(page.locator(".note-pop:popover-open")).toHaveText(
    "No usage reader for this provider yet.",
  );
});

test("turning switching on asks which account is the default Claude Code login", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts");
  await request.post("/fixture/default-login?value=missing");
  await page.reload();
  const card = page.locator('[data-account-group="claude-code"]');
  await expect(card.locator("[data-switching-text]")).toHaveText("Switching: Off · 1 step left: name the default login");
  await expect(card).not.toContainText("looptender accounts add");
  await page.locator('[data-account-action="set_subscription_switching"]').click();
  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(dialog.locator("#review-title")).toHaveText("Step 1 of 2 · Default Claude Code login");
  const remedy = dialog.locator("#review-remedy");
  await expect(remedy).toBeVisible();
  const question = remedy.locator("#review-remedy-question");
  await expect(question).toHaveText("Which account is the default claude login?");
  await expect(question).toHaveAttribute("title", /Login folder: \/home\/example\/\.claude\nNot checked: no sign-in runs\./);
  await expect(remedy.locator("#review-remedy-why")).toBeHidden();
  const group = remedy.getByRole("group", { name: "Which account is the default claude login?" });
  await expect(group.getByRole("radio")).toHaveCount(5);
  await expect(remedy.locator(".review-remedy-option")).toHaveText(["claude-a", "claude-b", "claude-c", "claude-d", "New account"]);
  await expect(group.getByRole("radio", { name: "claude-a" })).toBeFocused();
  await expect(group.getByRole("radio").first()).not.toBeChecked();
  await expect(remedy.locator("#review-remedy-field")).toBeHidden();
  await expect(dialog).not.toContainText("/home/example/.claude");
  await expect(dialog).not.toContainText("Not compared");
  await expect(remedy.locator("#review-remedy-next")).toHaveText("Next · Step 2 of 2: turn switching on");
  await expect(dialog.locator("#review-confirm")).toBeHidden();
  await noViolations(page);
  await shoot(page, testInfo, "switching-needs-default-login");

  await expect(remedy.locator("#review-remedy-go")).toHaveText("Continue");
  await remedy.locator("#review-remedy-go").click();
  await expect(dialog.locator("#review-result")).toHaveText("Pick an account or New account.");

  await group.getByRole("radio", { name: "claude-b" }).check();
  await expect(remedy.locator("#review-remedy-only")).toHaveText("Not checked · adds no account");
  await expect(remedy.locator("#review-remedy-go")).toHaveText("Use this account");
  await expect(remedy.locator("#review-remedy-field")).toBeHidden();
  await noViolations(page);
  await shoot(page, testInfo, "switching-default-login-picked");
  await remedy.locator("#review-remedy-go").click();
  await expect(dialog.locator("#review-title")).toHaveText("Step 1 of 2 · Use this account for the default login?");
  await expect(dialog.locator("#review-lines")).toContainText("Marks claude-b as this computer's default Claude Code login");
  await expect(dialog.locator("#review-lines")).toContainText("Adds no account.");
  await expect(remedy).toBeHidden();
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-title")).toHaveText("Step 2 of 2 · Turn on subscription switching?");
  await shoot(page, testInfo, "switching-step-two");
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("[data-subscription-switching]")).toHaveAttribute("data-subscription-switching", "true");
  await expect(page.locator("#board tr[data-account]")).toHaveCount(7);

  await page.locator('[data-account-action="set_default_route_order"]').click();
  await expect(dialog.locator("#review-title")).not.toContainText("Step");
});

test("an account marked as the default login can be changed or cleared from its row", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts");
  await request.post("/fixture/default-login-mark?value=acct-1");
  await page.reload();
  const row = page.locator('#board tr[data-account="claude-a"]');
  await expect(row.locator("[data-default-login]")).toHaveText("default login · not checked");
  await noViolations(page);
  await shoot(page, testInfo, "default-login-marked-row");

  await row.locator('[data-account-action="set_default_login"]').click();
  const dialog = page.locator("#review");
  const remedy = dialog.locator("#review-remedy");
  await expect(dialog.locator("#review-title")).toHaveText("Default Claude Code login");
  const group = remedy.getByRole("group", { name: "Which account is the default claude login?" });
  await expect(remedy.locator(".review-remedy-option")).toHaveText(["claude-b", "claude-c", "claude-d"]);
  await expect(remedy.locator("#review-remedy-next")).toBeHidden();
  await expect(remedy.locator("#review-remedy-field")).toBeHidden();
  await expect(remedy.locator("#review-remedy-only")).toHaveText("Not checked · adds no account");
  await remedy.locator("#review-remedy-go").click();
  await expect(dialog.locator("#review-result")).toHaveText("Pick an account.");
  await group.getByRole("radio", { name: "claude-b" }).check();
  await noViolations(page);
  await remedy.locator("#review-remedy-go").click();
  await expect(dialog.locator("#review-title")).toHaveText("Use this account for the default login?");
  await expect(dialog.locator("#review-lines")).toContainText("Marks claude-b instead of claude-a");
  await expect(dialog.locator("#review-lines")).toContainText("Older looptender builds refuse the accounts file until the mark is cleared.");
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  const moved = page.locator('#board tr[data-account="claude-b"]');
  await expect(moved.locator("[data-default-login]")).toBeVisible();
  await expect(row.locator("[data-default-login]")).toHaveCount(0);

  await moved.locator('[data-account-action="clear_default_login"]').click();
  await expect(dialog.locator("#review-title")).toHaveText("Clear the default login mark?");
  await expect(dialog.locator("#review-lines")).toContainText("stop switching until the default login is named again");
  await noViolations(page);
  await shoot(page, testInfo, "default-login-clear-review");
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("[data-default-login]")).toHaveCount(0);
});

test("a new account name still adds the default Claude Code login", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/default-login?value=missing");
  await page.reload();
  await page.locator('[data-account-action="set_subscription_switching"]').click();
  const dialog = page.locator("#review");
  const remedy = dialog.locator("#review-remedy");
  await remedy.getByRole("radio", { name: "New account" }).check();
  const name = remedy.getByLabel("Name");
  await expect(name).toBeVisible();
  await expect(name).toHaveValue("Default login");
  await expect(remedy.locator("#review-remedy-only")).toHaveText("Adds it to Accounts · no sign-in");
  await expect(remedy.locator("#review-remedy-go")).toHaveText("Add to Accounts");
  await name.fill("   ");
  await remedy.locator("#review-remedy-go").click();
  await expect(dialog.locator("#review-result")).toHaveText("Enter a name.");
  await expect(name).toBeFocused();
  await name.fill("claude-a");
  await remedy.locator("#review-remedy-go").click();
  await expect(dialog.locator("#review-result")).toContainText("already named claude-a");
  await expect(dialog.locator("#review-title")).toHaveText("Step 1 of 2 · Default Claude Code login");
  await expect(remedy.getByRole("radio", { name: "New account" })).toBeChecked();
  await expect(name).toBeVisible();
  await name.fill("Example default");
  await remedy.locator("#review-remedy-go").click();
  await expect(dialog.locator("#review-title")).toHaveText("Step 1 of 2 · Add the default login as an account?");
  await expect(dialog.locator("#review-lines")).toContainText("Reads no credential and signs nothing in.");
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-title")).toHaveText("Step 2 of 2 · Turn on subscription switching?");
});

test("an account address scrolls to that account, marks it and keeps it marked live", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts?account=acct-4");
  const row = page.locator('table.accounts tr[data-account-id="acct-4"]');
  await expect(row).toHaveAttribute("aria-current", "true");
  await expect(row).toBeInViewport();
  await expect(row.locator('th[scope="row"]')).toBeFocused();
  await expect(page.locator("table.accounts tr[aria-current]")).toHaveCount(1);
  await expect(page.locator("[data-no-such-account]")).toHaveCount(0);
  await noViolations(page);
  await shoot(page, testInfo, "accounts-one-account");
  await row.evaluate((el) => {
    el.dataset.beforeRefresh = "1";
  });
  await request.post("/fixture/advance");
  await expect(page.locator("table.accounts tr[data-before-refresh]")).toHaveCount(0);
  await expect(row).toHaveAttribute("aria-current", "true");
  await expect(row.locator('th[scope="row"]')).toBeFocused();
});

for (const theme of ["light", "dark"]) {
  test(`a marked account stays visible without focus, at least 3:1 against other rows (${theme})`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: theme });
    await open(page, request, "accounts?account=acct-2");
    const row = page.locator('table.accounts tr[data-account-id="acct-2"]');
    await page.locator("h1").click();
    await expect(row.locator('th[scope="row"]')).not.toBeFocused();
    const ratio = await page.evaluate(() => {
      const channel = (v) => {
        const c = v / 255;
        return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
      };
      const luminance = (rgb) => {
        const [r, g, b] = rgb.match(/\d+(\.\d+)?/g).map(Number);
        return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
      };
      const marked = document.querySelector('tr[data-account-id="acct-2"]');
      const shadow = [marked.querySelector("td"), marked].map((el) => getComputedStyle(el).boxShadow).find((v) => v !== "none");
      const ring = shadow.match(/rgba?\([^)]*\)/)[0];
      let el = document.querySelector('tr[data-account-id="acct-3"]');
      let other = "rgba(0, 0, 0, 0)";
      while (el && /rgba\(0, 0, 0, 0\)|transparent/.test(other)) {
        other = getComputedStyle(el).backgroundColor;
        el = el.parentElement;
      }
      const [a, b] = [luminance(ring), luminance(other)].sort((x, y) => y - x);
      return (a + 0.05) / (b + 0.05);
    });
    expect(ratio).toBeGreaterThanOrEqual(3);
    await shoot(page, testInfo, `accounts-one-account-${theme}`);
  });
}

test("an unknown account address shows every account and says so", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts?account=acct-missing");
  await expect(page.locator("[data-no-such-account]")).toHaveText("No such account. Showing all accounts.");
  await expect(page.locator("table.accounts tbody tr")).toHaveCount(7);
  await expect(page.locator("table.accounts tr[aria-current]")).toHaveCount(0);
  await noViolations(page);
  await shoot(page, testInfo, "accounts-no-such-account");
});

test("the default-login name suggestion avoids a name already in Accounts", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/default-login?value=missing");
  await page.reload();
  await page.locator("#board tr[data-account]").first().evaluate((row) => {
    row.dataset.account = "Default login";
  });
  await page.locator('[data-account-action="set_subscription_switching"]').click();
  await page.getByRole("radio", { name: "New account" }).check();
  await expect(page.locator("#review-remedy-name")).toHaveValue("Default login 2");
});

test("turning switching on adds the default login's account to the router's set from the same dialog", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/default-login?value=outside-set");
  await page.reload();
  await expect(page.locator("[data-switching-text]")).toHaveText("Switching: Off · 1 step left: add example-default to the router's set");
  await expect(page.locator('[data-account-group="claude-code"]')).not.toContainText("router account add");
  await page.locator('[data-account-action="set_subscription_switching"]').click();
  const dialog = page.locator("#review");
  await expect(dialog.locator("#review-result")).toContainText("is not in the router's set");
  const remedy = dialog.locator("#review-remedy");
  await expect(remedy).toBeVisible();
  await expect(remedy.locator("#review-remedy-name")).toBeHidden();
  await expect(remedy.locator("#review-remedy-label")).toBeHidden();
  await expect(remedy.locator("#review-remedy-why")).toBeHidden();
  await expect(remedy.locator("#review-remedy-only")).toBeHidden();
  const go = remedy.locator("#review-remedy-go");
  await expect(go).toHaveText("Add it to the router's set");
  await expect(go).toBeFocused();
  await noViolations(page);
  await page.keyboard.press("Enter");
  await expect(dialog.locator("#review-title")).toHaveText("Add this account to the router's set?");
  await expect(remedy).toBeHidden();
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-title")).toHaveText("Turn on subscription switching?");
  await expect(dialog.locator("#review-lines")).toContainText("First installs the router service");
});

test("a reading that is not updating is faded, aged, gives no verdict and says why", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts");
  await expect(page.locator(".page-sub")).toContainText("3 live");
  await expect(page.locator(".page-sub button.hint")).toHaveText(["2 not updating", "1 can't update", "1 unknown"]);
  await expect(page.locator(".page-sub")).not.toContainText("not live");
  const frozen = page.locator('tr[data-account="claude-c"]');
  await expect(frozen).toHaveAttribute("data-stale", "");
  await expect(frozen.locator("[data-update-state]")).toContainText("not updating · program missing");
  await expect(frozen.locator("td.win.stale .win-value")).toHaveText("100%");
  await expect(frozen.locator("td.win.stale .win-age")).toHaveText("1h old");
  await expect(frozen).not.toContainText("used up");
  await expect(frozen.locator('[data-account-action="review_selection"]')).toHaveCount(0);
  await expect(frozen.locator('[data-account-action="use_current_program"]')).toHaveText("Use current Claude Code…");
  const review = page.locator('tr[data-account="claude-d"]');
  await expect(review.locator("[data-update-state]")).toContainText("not updating · review needed");
  await expect(review.locator(".refresh-warn")).toHaveCount(0);
  await expect(page.locator('tr[data-account="claude-a"] [data-update-state]')).toHaveCount(0);
  await shoot(page, testInfo, "accounts-not-updating");
  await noViolations(page);
  await review.locator('[data-account-action="review_selection"]').click();
  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(dialog.locator("#review-summary")).toContainText("Review the selection for claude-d");
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(review.locator('[data-account-action="review_selection"]')).toHaveCount(0);
  await frozen.locator('[data-account-action="use_current_program"]').click();
  await expect(dialog).toBeVisible();
  await expect(dialog.locator("#review-summary")).toContainText("Claude Code launcher, now 2.1.341");
  await expect(dialog).not.toContainText("/");
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(frozen.locator("[data-update-state]")).toHaveCount(0);
});

test("memory searches, shows the record and changes nothing", async ({ page, request }) => {
  await open(page, request, "memory");
  await expect(page.locator(".chip", { hasText: "private · loopback" })).toBeVisible();
  await expect(page.locator('[data-badge="due"] [data-badge-count]')).toHaveText("1");
  await page.locator("#memory-q").fill("route order");
  await page.locator("#memory-q").press("Enter");
  await expect(page).toHaveURL(/memory\?q=route\+order$/);
  await expect(page.locator(".result")).toHaveCount(3);
  await expect(page.locator(".record-title")).toHaveText("Route order for example-batch");
  await expect(page.locator(".mem-r")).toContainText("sha256:4f1c…e2a9");
  await page.locator(".mem-r a", { hasText: "Route order (Nov 20)" }).click();
  await expect(page.locator(".record-title")).toHaveText("Route order (Nov 20)");
  await expect(page.locator(".mem-r")).toContainText("Superseded by");
  const due = page.locator('li.due[data-due="recheck-codex-reset"]');
  await expect(page.locator("#h-due").locator("..")).toContainText("Read-only in Studio");
  for (const action of ["resolve", "defer"]) {
    const help = due.getByRole("button", { name: `How to ${action}` });
    await help.press("Enter");
    await expect(page.locator(".note-pop:popover-open code")).toHaveText(`looptender cortex obligation ${action}`);
    await page.keyboard.press("Escape");
    await expect(help).toBeFocused();
  }
  await page.reload();
  await expect(due).toHaveCount(1);
});

test("imported proposals are reviewed one by one through review and confirm", async ({ page, request }, testInfo) => {
  await open(page, request, "memory");
  const section = page.locator("[data-imports-root]");
  await expect(section.locator("#h-imports .count-badge")).toHaveText("3");
  const rejected = section.locator('[data-import-name="fact-sandbox.md"]');
  await expect(rejected).toContainText("Rejected by import check: secret_api_key");
  await expect(rejected.locator('button[data-import-action="accept"]')).toHaveCount(0);
  await expect(section.locator('button[data-import-action="accept-remaining"]')).toHaveCount(0);
  await expect(section.locator('button[data-import-action="request"]')).toHaveCount(0);
  await expect(section).toContainText("an import is already pending for this project");
  await noViolations(page);
  await shoot(page, testInfo, "memory-imports");
  const decision = section.locator('[data-import-name="decision-release-window.md"]');
  await expect(decision).toContainText("Your words: “releases go out on thursdays”");
  await decision.locator('button[data-import-action="accept"]').click();
  await expect(page.locator("#review-title")).toContainText("Accept into memory");
  await page.locator("#review-confirm").click();
  await expect(section.locator('[data-import-name="decision-release-window.md"]')).toHaveCount(0);
  await section.locator('[data-import-name="rule-changelog.md"] button[data-import-action="reject"]').click();
  await expect(page.locator("#review-title")).toContainText("Reject this proposal");
  await page.locator("#review-confirm").click();
  await expect(section.locator('[data-import-name="rule-changelog.md"]')).toHaveCount(0);
  await section.locator('button[data-import-action="accept-remaining"]').click();
  await page.locator("#review-confirm").click();
  await expect(section.locator('[data-import-name="obligation-export.md"]')).toHaveCount(0);
  await section.locator('button[data-import-action="request"]').click();
  await expect(page.locator("#review-lines")).toContainText("next full wake of example-api");
  await page.locator("#review-confirm").click();
  await expect(section).toContainText("requested · waiting for the loop's next full wake");
});

test("reviewing imported proposals by keyboard keeps focus on the next proposal", async ({ page, request }) => {
  await open(page, request, "memory");
  const section = page.locator("[data-imports-root]");
  const accept = section.locator('[data-import-name="decision-release-window.md"] button[data-import-action="accept"]');
  await accept.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#review-confirm")).toBeEnabled();
  await expect(page.locator("#review-cancel")).toBeFocused();
  const record = page.locator("#review-lines .review-line-block");
  await expect(record).toContainText('"claim": "Ship the example release on Thursdays only"');
  await expect(record).toHaveCSS("white-space", "pre-wrap");
  await expect(page.locator("#review-lines")).toContainText("decision-release-window.md (0123456789abcdef):");
  await page.locator("#review-confirm").focus();
  await page.keyboard.press("Enter");
  await expect(section.locator('[data-import-name="decision-release-window.md"]')).toHaveCount(0);
  await expect(section.locator('[data-import-name="rule-changelog.md"] button[data-import-action="accept"]')).toBeFocused();
  await expect(section.locator("[data-import-said]")).toHaveText("Accepted decision-release-window.md.");
  await expect(section.locator('[data-import-name="rule-changelog.md"] button[data-import-action="accept"]')).toBeInViewport();
  await page.keyboard.press("Tab");
  await expect(section.locator('[data-import-name="rule-changelog.md"] button[data-import-action="reject"]')).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.locator("#review-confirm")).toBeEnabled();
  await expect(page.locator("#review-lines .review-line-block")).toHaveCount(0);
  await page.locator("#review-confirm").focus();
  await page.keyboard.press("Enter");
  await expect(section.locator('[data-import-name="rule-changelog.md"]')).toHaveCount(0);
  await expect(section.locator('[data-import-name="obligation-export.md"] button[data-import-action="accept"]')).toBeFocused();
  await expect(section.locator("[data-import-said]")).toHaveText("Rejected rule-changelog.md.");
  await section.locator('button[data-import-action="accept-remaining"]').focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#review-confirm")).toBeEnabled();
  await page.locator("#review-confirm").focus();
  await page.keyboard.press("Enter");
  await expect(section.locator('[data-import-name="obligation-export.md"]')).toHaveCount(0);
  await expect(section.locator("#h-imports")).toBeFocused();
  await expect(section.locator("[data-import-said]")).toHaveText("Accepted 1 proposals.");
  await noViolations(page);
});

test("imported proposals offer no actions outside a person's session", async ({ page, request }) => {
  await page.route("**/s/dev/api/v2/", (route) =>
    route.fulfill({ json: { schemaVersion: 1, changes: "off", person: false, presence: false } }),
  );
  await open(page, request, "memory");
  const section = page.locator("[data-imports-root]");
  await expect(section).toContainText("Reviewing imports is a person's step");
  await expect(section.locator("button[data-import-action]")).toHaveCount(0);
});

test("shared rules open beside the project memory, read-only", async ({ page, request }, testInfo) => {
  await open(page, request, "memory");
  await page.locator(".index-card", { hasText: "Shared owner rules — every project" }).click();
  await expect(page).toHaveURL(/memory\?shared=1$/);
  await expect(page.locator(".mem-store.mem-shared")).toHaveAttribute("aria-current", "page");
  await expect(page.locator(".shared-rules .index-item")).toHaveCount(5);
  await expect(page.locator(".receipts .chip.good")).toContainText("Example Project");
  await expect(page.locator(".receipts .chip.older")).toContainText("rev 2");
  await expect(page.locator("#memory-q")).toHaveCount(0);
  await shoot(page, testInfo, "memory-shared");
  await page.locator(".shared-rules .index-card", { hasText: "Takeover checklist" }).click();
  await expect(page).toHaveURL(/rule=5/);
  await expect(page.locator(".record-title")).toHaveText("Takeover checklist");
  await expect(page.locator(".mem-r .claim")).toContainText("record a receipt");
  await noViolations(page);
  await shoot(page, testInfo, "memory-shared-rule");
  await open(page, request, "memory?record=takeover-reads-shared-rules");
  await page.locator(".mem-r .claim a", { hasText: "Shared rules" }).click();
  await expect(page).toHaveURL(/memory\?shared=1$/);
});

for (const scheme of ["light", "dark"]) {
  test(`no accessibility violations in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    for (const [name, path] of [
      ["overview", ""],
      ["loop", "?loop=k-api"],
      ["paused", "?loop=k-paused"],
      ["work", "work"],
      ["work-earlier", "work?filter=earlier"],
      ["work-lane", "work?loop=k-api&lane=usage-reading"],
      ["work-report", "work?loop=k-api&lane=usage-reading&report=1"],
      ["work-coordinator", "work?loop=k-site"],
      ["accounts", "accounts"],
      ["memory", "memory?q=route+order"],
      ["memory-shared", "memory?shared=1&rule=5"],
      ["skills", "skills"],
      ["schedules", "schedules"],
      ["settings", "settings"],
      ["ask", "memory#ask"],
    ]) {
      await open(page, request, path);
      await noViolations(page);
      await shoot(page, testInfo, `${scheme}-${name}`);
    }
    await open(page, request, "?loop=k-site");
    await page.locator('.loop-detail button[data-action="resume"]').click();
    await expect(page.locator("#review-confirm")).toBeEnabled();
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-review`);
  });
}

test("resume goes through review and confirm, and the page updates live", async ({ page, request }) => {
  await open(page, request, "?loop=k-site");
  await page.evaluate(() => {
    window.sameDocument = true;
  });
  await page.locator('.loop-detail button[data-action="resume"]').click();
  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-title")).toHaveText("Resume Example-site · Coordinator");
  await expect(page.locator("#review-lines")).toContainText("Clears: Its own thread asked for a person.");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toHaveText("Resumed Example-site · Coordinator.");
  await expect(page.locator(".loop-detail .ld-state")).toContainText("Supervising");
  await expect(needs(page)).toHaveText("4");
  await expect(page.locator('[data-badge="work"] [data-badge-count]')).toHaveText("4");
  expect(await page.evaluate(() => window.sameDocument)).toBe(true);
});

test("the Work badge and Needs you link follow live updates on one count", async ({ page, request }) => {
  await open(page, request, "work");
  await page.evaluate(() => {
    window.sameDocument = true;
  });
  const badge = page.locator('[data-badge="work"]');
  await expect(badge.locator("[data-badge-count]")).toHaveText("5");
  await request.post("/fixture/approvals?state=pending");
  await expect(badge.locator("[data-badge-count]")).toHaveText("7");
  await expect(page.locator(".filters a", { hasText: "Needs you" })).toContainText("7");
  await request.post("/fixture/empty");
  await expect(badge).toBeHidden();
  await expect(page.locator('[data-badge="needs"]')).toHaveCount(0);
  expect(await page.evaluate(() => window.sameDocument)).toBe(true);
});

test("pause from the loop detail goes through review", async ({ page, request }) => {
  await open(page, request, "?loop=k-api");
  await page.locator('.loop-detail button[data-action="pause"]').click();
  await expect(page.locator("#review-title")).toHaveText("Pause Example API · Coordinator");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toHaveText("Paused Example API · Coordinator.");
  await expect(page.locator(".loop-detail .ld-state")).toContainText("Paused");
});

test("overview has no needs-you banner and reaches Needs you in Work by keyboard", async ({ page, request }, testInfo) => {
  await open(page, request);
  await expect(page.locator("#h-needs")).toHaveCount(0);
  await expect(page.locator('li.need[data-key="k-site"], li.need[data-key="k-held"]')).toHaveCount(0);
  await expect(page.locator("li.need")).toHaveCount(1);
  await expect(page.locator('li.need[data-key="k-docs"]')).toContainText("near wake limit");
  for (const list of await page.locator(".need-list").all()) {
    expect(await list.evaluate((el) => getComputedStyle(el).backgroundColor)).toBe(
      await page.evaluate(() => {
        const probe = document.createElement("div");
        probe.style.background = "var(--surface)";
        document.body.append(probe);
        const value = getComputedStyle(probe).backgroundColor;
        probe.remove();
        return value;
      }),
    );
  }
  const link = page.locator("a.needs-link");
  await expect(link).toHaveAttribute("href", "work?filter=needs");
  let reached = false;
  for (let i = 0; i < 40 && !reached; i += 1) {
    await page.keyboard.press("Tab");
    reached = await link.evaluate((el) => el === document.activeElement);
  }
  expect(reached).toBe(true);
  await noViolations(page);
  await shoot(page, testInfo, "overview-no-banner");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/work\?filter=needs$/);
  await expect(page.locator('.filters a[aria-current="true"]')).toContainText("Needs you");
  await expect(page.locator('tr.loop[data-key="k-site"]')).toBeVisible();
  await expect(page.locator('tr.loop[data-key="k-held"]')).toBeVisible();
  await expect(page.locator('tr.loop[data-key="k-site"] [data-row-note]')).toContainText("Which pricing table");
  await expect(page.locator('tr.loop[data-key="k-held"] [data-row-note]')).toHaveText("Note withheld");
});

test("work coordinator detail resumes a held loop through review and confirm", async ({ page, request }, testInfo) => {
  await open(page, request, "work?filter=needs");
  await page.locator('tr.loop[data-key="k-site"] a.loop-link').click();
  const detail = page.locator(".work-detail");
  await expect(detail.locator("#loop-title")).toHaveText("Example-site · Coordinator");
  await expect(detail.locator(".ld-actions button")).toHaveText(["Resume…", "Stop…", "Archive…"]);
  await expect(detail.locator(".ld-actions-main button.primary")).toHaveText(["Resume…"]);
  const actionsBox = await detail.locator(".ld-actions").boundingBox();
  const detailBox = await detail.boundingBox();
  expect(actionsBox.x + actionsBox.width).toBeLessThanOrEqual(detailBox.x + detailBox.width);
  const note = detail.locator("[data-hold-note]");
  await expect(note.locator(".hold-note-head .age")).toHaveText("41h ago");
  await expect(note.locator(".hold-note-text")).toContainText("<b>the March draft</b>");
  const clamped = await note.locator(".hold-note-text").evaluate((el) => el.scrollHeight > el.clientHeight + 1);
  expect(clamped).toBe(true);
  await note.locator(".hold-note-more summary").click();
  const expanded = await note.locator(".hold-note-text").evaluate((el) => el.scrollHeight <= el.clientHeight + 1);
  expect(expanded).toBe(true);
  await expect(note.locator(".hold-note-more .more-close")).toBeVisible();
  await expect(note.locator(".hold-note-more .more-open")).toBeHidden();
  await shoot(page, testInfo, "work-hold-note");
  await note.locator(".hold-note-more summary").click();
  await expect(detail).not.toContainText("in Overview");
  await expect(detail).not.toContainText("Nothing here changes a loop");
  await noViolations(page);
  await shoot(page, testInfo, "work-controls");
  await detail.locator('button[data-action="resume"]').click();
  await expect(page.locator("#review-title")).toHaveText("Resume Example-site · Coordinator");
  await expect(page.locator("#review-lines")).toContainText("Clears: Its own thread asked for a person.");
  await noViolations(page);
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toHaveText("Resumed Example-site · Coordinator.");
  await expect(page.locator('[data-badge="work"] [data-badge-count]')).toHaveText("4");
});

test("work coordinator detail pauses, stops and archives through the same review", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api");
  const detail = page.locator(".work-detail");
  await expect(detail.locator(".ld-actions button")).toHaveText(["Pause…", "Stop…", "Archive…"]);
  await expect(detail.locator(".ld-actions-main button")).toHaveText(["Pause…"]);
  await expect(detail.locator(".ld-actions-more button")).toHaveText(["Stop…", "Archive…"]);
  await detail.locator('button[data-action="pause"]').click();
  await expect(page.locator("#review-title")).toHaveText("Pause Example API · Coordinator");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toHaveText("Paused Example API · Coordinator.");
  await expect(detail.locator(".ld-state")).toContainText("Paused");
  await detail.locator('button[data-action="stop"]').click();
  await expect(page.locator("#review-title")).toHaveText("Stop Example API · Coordinator");
  await page.locator("#review-cancel").click();
  await detail.locator('button[data-action="ignore"]').click();
  await expect(page.locator("#review-title")).toContainText("Example API · Coordinator");
  await page.locator("#review-cancel").click();
  await expect(detail.locator(".ld-state")).toContainText("Paused");
});

test("work coordinator detail shows the core's refusal and changes nothing", async ({ page, request }) => {
  await open(page, request, "work?loop=k-held");
  await request.post("/fixture/person?value=false");
  await page.locator('.work-detail button[data-action="resume"]').click();
  await expect(page.locator("#review-result")).toHaveText(
    "Resume needs a person's session on a panel a person started.",
  );
  await expect(page.locator("#review-confirm")).toBeHidden();
  await page.locator("#review-cancel").click();
  await expect(page.locator(".work-detail .ld-state")).toContainText("Waiting for you");
});

test("a read-only lane says so and links to its coordinator's controls", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api&lane=bb-3");
  const detail = page.locator(".work-detail");
  await expect(detail.locator(".ld-note")).toContainText("Read-only lane.");
  await expect(detail.locator("button[data-action]")).toHaveCount(0);
  await detail.locator(".ld-note a").click();
  await expect(page).toHaveURL(/work\?loop=k-api$/);
  await expect(page.locator('.work-detail button[data-action="pause"]')).toBeVisible();
});

test("a coordinator with a pending approval links from Work to To review", async ({ page, request }, testInfo) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/approvals?state=pending");
  await page.goto(studio + "work?loop=k-api");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  const link = page.locator(".work-detail .ld-review a");
  await expect(link).toHaveText("To review 1 →");
  await noViolations(page);
  await shoot(page, testInfo, "work-to-review");
  await link.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/#h-review$/);
  await expect(page.locator("#h-review")).toBeInViewport();
  await expect(page.locator('li.need.approval[data-approval-kind="handoff"]')).toBeVisible();
});

test("loops are titled by project and role, with the internal name only in the detail", async ({ page, request, context }, testInfo) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await open(page, request);
  await expect(page.locator('tr.loop[data-key="k-site"] a.loop-link')).toHaveText("Example-site · Coordinator");
  await expect(page.locator('tr.loop[data-key="k-batch"] a.loop-link')).toHaveText("Nightly report");
  await expect(page.locator('tr.loop[data-key="k-batch"] .name-sub')).toHaveText("codex-a");
  await expect(page.locator('tr.loop[data-key="k-paused"] .name-sub')).toHaveText("Antigravity");
  await expect(page.locator("main")).not.toContainText("example-site-coordinator-2");
  await page.locator('tr.loop[data-key="k-site"] a.loop-link').click();
  const id = page.locator(".loop-detail .ld-id");
  await expect(id.locator("code")).toHaveText("example-site-coordinator-2");
  await id.getByRole("button", { name: "Copy loop name" }).click();
  await expect(page.locator("#toast")).toHaveText("Loop name copied.");
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("example-site-coordinator-2");
  await noViolations(page);
  await shoot(page, testInfo, "loop-titles");
  await page.locator('.loop-detail button[data-action="resume"]').click();
  await expect(page.locator("#review-confirm")).toHaveText("Resume");
  await expect(page.locator("#review-title")).toContainText("Example-site · Coordinator");
  await expect(page.locator("#review-subtitle")).toHaveText("Loop name: example-site-coordinator-2");
  await noViolations(page);
  await page.locator("#review-cancel").click();
  await open(page, request, "work?loop=k-site");
  await expect(page.locator(".work-detail #loop-title")).toHaveText("Example-site · Coordinator");
  await expect(page.locator(".work-detail .ld-id code")).toHaveText("example-site-coordinator-2");
});

test("a refusal from the core is shown and nothing changes", async ({ page, request }) => {
  await open(page, request, "?loop=k-held");
  await request.post("/fixture/person?value=false");
  await page.locator('.loop-detail button[data-action="resume"]').click();
  await expect(page.locator("#review-result")).toHaveText(
    "Resume needs a person's session on a panel a person started.",
  );
  await expect(page.locator("#review-confirm")).toBeHidden();
  await page.locator("#review-cancel").click();
  await expect(page.locator('.loop-detail button[data-action="resume"]')).toHaveCount(1);
  await expect(needs(page)).toHaveText("5");
});

test("a loop that changed after review asks for a fresh review", async ({ page, request }) => {
  await open(page, request, "?loop=k-site");
  await page.locator('.loop-detail button[data-action="resume"]').click();
  await expect(page.locator("#review-confirm")).toHaveText("Resume");
  await request.post("/fixture/touch?key=k-site");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review-result")).toHaveText("The loop changed since this review.");
  await expect(page.locator("#review-confirm")).toHaveText("Review again");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review-confirm")).toHaveText("Resume");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toHaveText("Resumed Example-site · Coordinator.");
});

test("usage changes arrive over the live stream", async ({ page, request }) => {
  await open(page, request, "accounts");
  await expect(accountCell(page, "claude-a", 0).locator(".win-value")).toHaveText("64%");
  await request.post("/fixture/advance");
  await expect(accountCell(page, "claude-a", 0).locator(".win-value")).toHaveText("69%");
});

test("an expanded hold note stays open with focus through a live refresh", async ({ page, request }) => {
  await open(page, request, "work?loop=k-site");
  const toggle = page.locator("#hold-note-more-k-site-toggle");
  await toggle.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#hold-note-more-k-site")).toHaveJSProperty("open", true);
  await page.locator("[data-hold-note]").evaluate((el) => { el.dataset.beforeRefresh = "1"; });
  await request.post("/fixture/advance");
  await expect(page.locator("[data-hold-note][data-before-refresh]")).toHaveCount(0);
  await expect(page.locator("[data-hold-note]")).toHaveCount(1);
  await expect(page.locator("#hold-note-more-k-site")).toHaveJSProperty("open", true);
  await expect(toggle).toBeFocused();
});

test("primary actions are brand blue in both schemes", async ({ page, request }) => {
  const resume = page.locator('.loop-detail button[data-action="resume"]');
  await page.emulateMedia({ colorScheme: "light" });
  await open(page, request, "?loop=k-site");
  await expect(resume).toHaveCSS("background-color", "rgb(11, 101, 140)");
  await expect(resume).toHaveCSS("color", "rgb(255, 255, 255)");
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(resume).toHaveCSS("background-color", "rgb(86, 194, 240)");
});

test("skip link moves focus to the content", async ({ page, request }) => {
  await open(page, request);
  await page.keyboard.press("Tab");
  const skip = page.locator("a.skip");
  await expect(skip).toBeFocused();
  await expect(skip).toBeInViewport();
  await page.keyboard.press("Enter");
  await expect(page.locator("#board")).toBeFocused();
});

test("theme toggle cycles system, light and dark", async ({ page, request }) => {
  await open(page, request);
  const toggle = page.locator("[data-theme-toggle]:visible");
  await expect(toggle).toHaveText("Theme: System");
  await toggle.click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  await expect(toggle).toHaveText("Theme: Light");
  await toggle.click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await expect(page.locator("body")).toHaveCSS("background-color", "rgb(13, 16, 20)");
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
});

test("ask turns on from a suggested route, answers with checked sources and renders no markup", async ({ page, request }, testInfo) => {
  const conv = "0123456789abcdef";
  const state = { ask: { state: "off" }, routes: [], posted: null, asked: null };
  const exchange = (outcome, answer) => ({
    id: "fedcba9876543210",
    question: "What needs me?",
    outcome,
    routeIndex: 0,
    route: { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" },
    answer,
  });
  const answer = {
    parts: [{ t: "One loop needs you: " }, { loop: "k1" }, { t: " <b>not bold</b>" }],
    sources: [{ call: "call_1", label: "snapshot", readAt: "2026-12-07T09:00:00Z" }],
    structured: true,
  };
  await page.route(/\/api\/v2\/$/, (route) =>
    route.fulfill({ json: { schemaVersion: 2, changes: "controls", person: true, presence: false, form: "f", ask: state.ask } }),
  );
  await page.route(/\/api\/v2\/ask\/settings$/, async (route) => {
    if (route.request().method() === "POST") {
      state.posted = route.request().postDataJSON();
      state.routes = state.posted.config.routes;
      state.ask = { state: "ready", route: "Haiku 5.5 · Example B" };
      return route.fulfill({ json: { state: "ready" } });
    }
    return route.fulfill({
      json: {
        config: { version: 1, routes: state.routes, caps: { toolCalls: 8, seconds: 120, perDay: 60 }, retention: { days: 30, conversations: 500, dontKeep: false } },
        choices: [
          { account: "acct-a", label: "Example A", provider: "claude-code", supported: true, models: ["claude-haiku-5-5", "claude-sonnet-5-5"], weeklyRemainingPercent: 39 },
          { account: "acct-b", label: "Example B", provider: "claude-code", supported: true, models: ["claude-haiku-5-5", "claude-sonnet-5-5"], weeklyRemainingPercent: 82 },
          { account: "acct-c", label: "Example C", provider: "antigravity", supported: false, models: [] },
        ],
        suggested: { account: "acct-b", model: "claude-haiku-5-5", effort: "low" },
        status: {},
      },
    });
  });
  await page.route(/\/api\/v2\/ask$/, (route) => {
    if (route.request().method() === "POST") {
      state.asked = route.request().postDataJSON();
      return route.fulfill({ status: 202, json: { conversation: conv, exchange: "fedcba9876543210" } });
    }
    return route.fulfill({ json: { state: state.ask.state, byAccount: [], today: 0, perDay: 60 } });
  });
  await page.route(new RegExp(`/api/v2/ask/${conv}/events$`), (route) =>
    route.fulfill({
      headers: { "Content-Type": "text/event-stream" },
      body:
        `event: conversation\ndata: ${JSON.stringify({ id: conv, exchanges: [exchange("answering")] })}\n\n` +
        `event: exchange\ndata: ${JSON.stringify(exchange("answered", answer))}\n\n`,
    }),
  );
  await open(page, request, "accounts#ask");
  const ask = page.locator("#ask");
  await expect(ask).toContainText("Ask is off · choose a route");
  await expect(page.locator("#ask-setup")).toBeVisible();
  await expect(page.locator("#ask-account")).toHaveValue("acct-b");
  await expect(page.locator("#ask-account option:checked")).toHaveText("Example B · 82% of the week left");
  await shoot(page, testInfo, "ask-setup");
  await expect(page.locator("#ask-model option:checked")).toHaveText("Haiku 5.5 (suggested)");
  await expect(page.locator("#ask-setup-note")).toHaveText("Ask cannot answer on Example C yet.");
  await noViolations(page);
  await page.locator("#ask-larger").selectOption("claude-sonnet-5-5");
  await page.locator("#ask-save").click();
  await expect(ask).toContainText("Ready · Haiku 5.5 · Example B");
  expect(state.posted.config.routes).toEqual([
    { account: "acct-b", model: "claude-haiku-5-5", effort: "low" },
    { account: "acct-b", model: "claude-sonnet-5-5" },
  ]);
  await expect(page.locator("#ask-privacy")).toHaveText(
    "Answers come from Haiku 5.5 · Example B. Questions and what Ask reads go to Anthropic.",
  );
  await page.locator("#ask-input").fill("What needs me?");
  await page.locator("#ask-send").click();
  const turn = page.locator(".ask-turn");
  await expect(turn.locator(".ask-a")).toHaveText("One loop needs you: k1 <b>not bold</b>");
  await expect(turn.locator(".ask-a b")).toHaveCount(0);
  await expect(turn.locator(".ask-a a.ask-ref")).toHaveAttribute("href", "./?loop=k1");
  await expect(turn.locator(".ask-sources li")).toHaveText([/^snapshot · read /]);
  await expect(turn.locator(".ask-meta")).toContainText("Haiku 5.5 · Example B");
  await expect(turn.getByRole("button", { name: "Ask a larger model" })).toBeVisible();
  expect(state.asked).toEqual({ question: "What needs me?" });
  await expect(ask).not.toContainText("Claude Code");
  await noViolations(page);
  await shoot(page, testInfo, "ask-answered");
});

test("a question that could not start says why, with the detail in its tooltip", async ({ page, request }) => {
  const conv = "0123456789abcdef";
  const route = { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" };
  const detail = "No usable program was found for this account. Nothing was sent to the provider and the question was not counted.";
  const exchange = (outcome, extra) => ({ id: "fedcba9876543210", question: "What needs me?", outcome, routeIndex: 0, route, toolCalls: 0, ...extra });
  await page.route(/\/api\/v2\/$/, (r) =>
    r.fulfill({ json: { schemaVersion: 2, changes: "controls", person: true, presence: false, form: "f", ask: { state: "ready", route: "Haiku 5.5 · Example B" } } }),
  );
  await page.route(/\/api\/v2\/ask\/settings$/, (r) =>
    r.fulfill({
      json: {
        config: { version: 1, routes: [route], caps: { toolCalls: 8, seconds: 120, perDay: 60 }, retention: { days: 30, conversations: 500, dontKeep: false } },
        choices: [{ account: "acct-b", label: "Example B", provider: "claude-code", supported: true, models: ["claude-haiku-5-5"] }],
        status: {},
      },
    }),
  );
  await page.route(/\/api\/v2\/ask$/, (r) =>
    r.request().method() === "POST"
      ? r.fulfill({ status: 202, json: { conversation: conv, exchange: "fedcba9876543210" } })
      : r.fulfill({ json: { state: "ready", byAccount: [], today: 0, perDay: 60 } }),
  );
  await page.route(new RegExp(`/api/v2/ask/${conv}/events$`), (r) =>
    r.fulfill({
      headers: { "Content-Type": "text/event-stream" },
      body:
        `event: conversation\ndata: ${JSON.stringify({ id: conv, exchanges: [exchange("answering")] })}\n\n` +
        `event: exchange\ndata: ${JSON.stringify(exchange("unavailable", { errorClass: "program", reason: "Program not found", detail }))}\n\n`,
    }),
  );
  await open(page, request, "accounts#ask");
  await page.locator("#ask-input").fill("What needs me?");
  await page.locator("#ask-send").click();
  const answer = page.locator(".ask-turn .ask-a");
  await expect(answer).toHaveText(`Program not found: ${detail}`);
  await expect(answer.locator(".visually-hidden")).toHaveText(`: ${detail}`);
  await expect(answer).toHaveAttribute("title", detail);
  await expect(answer).toHaveAttribute("data-state", "problem");
  await expect(page.locator("#ask")).not.toContainText("could not use this route");
  await noViolations(page);
});

async function askSettingsPage(page, { ask, settings }) {
  await page.route(/\/api\/v2\/$/, (route) =>
    route.fulfill({ json: { schemaVersion: 2, changes: "controls", person: true, presence: false, form: "f", ask: ask() } }),
  );
  await page.route(/\/api\/v2\/ask\/settings$/, (route) => route.fulfill(settings()));
  await page.route(/\/api\/v2\/ask$/, (route) => route.fulfill({ json: { state: ask().state, byAccount: [], today: 0, perDay: 60 } }));
}

const askConfig = (routes) => ({
  version: 1,
  routes,
  caps: { toolCalls: 8, seconds: 120, perDay: 60 },
  retention: { days: 30, conversations: 500, dontKeep: false },
});

for (const [name, settings, note] of [
  ["no accounts", { json: { config: askConfig([]), choices: [], status: {} } }, "No accounts are set up yet. Add one in Accounts."],
  [
    "only accounts Ask cannot answer on",
    {
      json: {
        config: askConfig([]),
        choices: [
          { account: "acct-c", label: "Example C", provider: "codex", supported: false, models: [] },
          { account: "acct-d", label: "Example D", provider: "antigravity", supported: false, models: [] },
        ],
        status: {},
      },
    },
    "None of your accounts can answer Ask yet: Example C, Example D. Ask answers on Claude Code accounts.",
  ],
  [
    "a settings read that failed",
    { status: 500, json: { error: "the accounts list could not be read, so Ask cannot offer an account; check Accounts" } },
    "Ask settings could not be read: the accounts list could not be read, so Ask cannot offer an account; check Accounts.",
  ],
]) {
  test(`ask that is off says why with ${name} and keeps its settings open`, async ({ page, request }) => {
    await askSettingsPage(page, { ask: () => ({ state: "off" }), settings: () => settings });
    await open(page, request, "accounts#ask");
    await expect(page.locator("#ask")).toContainText("Ask is off · choose a route");
    await expect(page.locator("#ask-setup")).toBeVisible();
    await expect(page.locator("#ask-setup-note")).toHaveText(note);
    await expect(page.locator("#ask-settings-open")).toBeHidden();
    await expect(page.locator("#ask-save")).toBeDisabled();
    await noViolations(page);
  });
}

test("ask settings open and close from the Settings button once Ask is on", async ({ page, request }) => {
  await askSettingsPage(page, {
    ask: () => ({ state: "ready", route: "Haiku 5.5 · Example A" }),
    settings: () => ({
      json: {
        config: askConfig([{ account: "acct-a", model: "claude-haiku-5-5", effort: "low" }]),
        choices: [{ account: "acct-a", label: "Example A", provider: "claude-code", supported: true, models: ["claude-haiku-5-5"] }],
        status: {},
      },
    }),
  });
  await open(page, request, "accounts#ask");
  const button = page.locator("#ask-settings-open");
  await expect(page.locator("#ask")).toContainText("Ready · Haiku 5.5 · Example A");
  await expect(button).toBeVisible();
  await expect(button).toHaveAttribute("aria-expanded", "false");
  await expect(page.locator("#ask-setup")).toBeHidden();
  await button.click();
  await expect(page.locator("#ask-setup")).toBeVisible();
  await expect(button).toHaveAttribute("aria-expanded", "true");
  await expect(page.locator("#ask-account")).toHaveValue("acct-a");
  await button.click();
  await expect(page.locator("#ask-setup")).toBeHidden();
  await expect(button).toHaveAttribute("aria-expanded", "false");
});

for (const scheme of ["light", "dark"]) {
test(`lanes show their titles and fold finished or failed ones behind a count in ${scheme}`, async ({ page, request }, testInfo) => {
  await page.emulateMedia({ colorScheme: scheme });
  await open(page, request);
  const paused = page.locator('tr.loop[data-key="k-paused"]');
  await expect(paused).toBeVisible();
  const fold = page.locator("tr.lane.folded details.lane-fold");
  await expect(fold.locator("summary")).toHaveText(["Finished or failed 1", "Finished or failed 3"]);
  await expect(page.locator("tr.lane th.name")).toContainText(["changelog draft", "release notes check", "nightly report"]);
  const pausedFold = fold.nth(1);
  await expect(pausedFold.locator(".fold-name").first()).toBeHidden();
  await pausedFold.locator("summary").click();
  await expect(pausedFold.locator(".fold-name")).toHaveText(["migrate the settings page", "flaky test triage", "Lane 3"]);
  await expect(pausedFold.locator(".note").first()).toHaveAttribute("title", /before this loop was held/);
  await noViolations(page);
  await shoot(page, testInfo, `${scheme}-lanes-folded`);
  await page.locator('a.loop-link[href="?loop=k-paused"]').click();
  const detail = page.locator(".loop-detail");
  await expect(detail.locator(".lane-fold summary")).toHaveText("Finished or failed 3");
  await expect(detail.locator(":scope > .ld-lanes")).toHaveCount(0);
  await detail.locator(".lane-fold summary").click();
  await expect(detail.locator(".lane-reason").first()).toContainText("before this loop was held");
  await noViolations(page);
  await shoot(page, testInfo, `${scheme}-lanes-detail`);
});
}

test("a lane list that was not read is a dash, and the column says what it counts @layout", async ({ page, request }, testInfo) => {
  for (const scheme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request);
    const cell = page.locator('tr.loop[data-key="k-api"] td[data-label="Lanes"]');
    await expect(cell).toHaveText("3");
    await request.post("/fixture/lanes-unread?key=k-api");
    await page.evaluate(() => refreshBoard());
    await expect(cell).toContainText("—");
    await expect(cell.locator(".note")).toHaveAttribute("title", "No lane list from the last check. Looptender's own lanes are on Work.");
    await expect(page.locator("#note-col-lanes-active")).toContainText("Looptender's own lanes are on Work.");
    await cell.locator(".note").click();
    await expect(cell.locator(".note-pop")).toBeVisible();
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-lanes-unread`);
  }
});

test("accounts name every provider, with no reading where there is none", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts");
  await expect(page.locator(".account-group h2")).toHaveText(["Claude Code · 4 accounts", "Codex · 1 account", "Antigravity · 1 account", "Grok Build · 1 account"]);
  await expect(page.locator('[data-account-group="claude-code"] tr[data-account]')).toHaveCount(4);
  await expect(page.locator('[data-account-group="antigravity"] tr[data-account]')).toHaveAttribute("data-account", "antigravity-a");
  await expect(page.locator("main")).not.toContainText("Cursor");
  const codex = page.locator('[data-provider-use="codex"]');
  await expect(codex).toHaveAttribute("data-unknown-reasons", "no_entry bb_unreachable");
  await expect(codex.locator(".note")).toHaveAttribute("title", /BB not read \(bb_unreachable\): docs-page\./);
  await expect(page.locator('[data-provider-use="antigravity"]')).toContainText("no loop runs on it");
  await noViolations(page);
  await shoot(page, testInfo, "accounts-providers");
});

test("a remote session shows Remote, hides Ask and sends actions to the passkey review", async ({ page, request }) => {
  await page.route("**/s/dev/api/v2/", (route) =>
    route.fulfill({ json: { schemaVersion: 1, changes: "remote", person: false, presence: false } }),
  );
  await page.route("**/s/dev/loops/**", (route) =>
    route.fulfill({ contentType: "text/html", body: "<!doctype html><title>Loop</title><h1>Loop review</h1>" }),
  );
  await open(page, request, "accounts");
  await expect(page.locator("[data-mode-chip]:visible")).toHaveText("Remote");
  await expect(page.locator(".nav-ask")).toBeHidden();
  await expect(page.locator("[data-route-order-list]")).toBeVisible();
  await expect(page.locator('[data-account-action="set_default_route_order"]')).toBeHidden();
  await expect(page.locator("[data-route-order-edit]")).toBeHidden();
  await expect(page.locator('[data-account-action="set_subscription_switching"]')).toBeHidden();
  await expect(page.locator(".reserve-slider").first()).toBeHidden();
  await expect(page.locator(".order-btn").first()).toBeHidden();
  await expect(page.locator(".account-actions").first()).toBeHidden();
  await expect(page.locator('[data-account-action="refresh_quota"]').first()).toBeHidden();
  await expect(page.locator('[data-account-action="reauth"]').first()).toBeHidden();
  await expect(page.locator('tr[data-account="claude-a"] .reserve-value')).toHaveText("15%");
  await noViolations(page);

  await open(page, request, "?loop=k-api");
  await expect(page.locator(".loop-detail .route-mode-chip")).toHaveText("Follows default route order");
  await expect(page.locator('.loop-detail .ld-route-pin button[data-action="own"]')).toBeHidden();

  await open(page, request, "work");
  await expect(page.locator("[data-mode-chip]:visible")).toHaveText("Remote");
  await expect(page.locator("[data-work-new-open]")).toBeHidden();
  await expect(page.locator("[data-work-coord-open]")).toBeHidden();
  await noViolations(page);

  await open(page, request, "?loop=k-site");
  await expect(page.locator("[data-mode-chip]:visible")).toHaveText("Remote");
  await page.locator('.loop-detail button[data-action="resume"]').click();
  await expect(page).toHaveURL(/\/s\/dev\/loops\/k-site#resume$/);
  await expect(page.locator("#review")).toHaveCount(0);

  await open(page, request, "work?loop=k-site");
  await expect(page.locator(".work-detail .ld-ignore-btn")).toBeHidden();
  await page.locator('.work-detail button[data-action="resume"]').click();
  await expect(page).toHaveURL(/\/s\/dev\/loops\/k-site#resume$/);
  await expect(page.locator("#review")).toHaveCount(0);
});

for (const scheme of ["light", "dark"]) {
  test(`skills are grouped by name with their folders in plain words in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "skills");
    await expect(page.locator("h1")).toHaveText("Skills");
    await expect(page.locator(".page-sub")).toHaveText("6 skills · 3 in several folders · 1 differs · 1 broken link · 8 of 10 folders found");
    await expect(page.locator(".skill .skill-name")).toHaveText(["changelog-entry", "deploy", "old-release", "pdf", "release-notes", "review"]);
    const harnesses = page.locator(".skill-harnesses .chip");
    await expect(harnesses).toHaveText(["Claude Code 5", "Codex 1", "Gemini missing", "Antigravity 1", "Agents 1", "Grok Build missing", "Copilot 0"]);
    await harnesses.filter({ hasText: "Copilot" }).click();
    await expect(page.locator(".note-pop:popover-open")).toHaveText("~/.copilot/skills: empty");
    await page.keyboard.press("Escape");
    const deploy = page.locator('.skill[data-skill="deploy"]');
    await expect(deploy.locator(".chip")).toHaveText(["3 folders · Contents differ"]);
    await expect(deploy.locator(".skill-where")).toHaveText("~/.claude/skills · ~/.agents/skills · Routes 2, 4 · skills");
    await expect(page.locator('.skill[data-skill="review"] .chip')).toHaveText(["2 folders · Identical"]);
    await deploy.locator("a.skill-row").click();
    const detail = page.locator(".skills-detail");
    await expect(detail.locator("#skill-detail-title")).toHaveText("deploy");
    await expect(detail.locator(".skill-detail-meta")).toHaveText("In 3 folders · 2 harnesses");
    await expect(detail.locator(".digest-summary")).toHaveText("Contents differ · newest in ~/.claude/skills");
    await expect(detail.locator(".skill-copy-folder")).toHaveText(["~/.claude/skills", "~/.agents/skills", "Routes 2, 4 · skills"]);
    await expect(detail.locator(".skill-copy-item").first().locator(".chip")).toHaveText("Newest");
    await expect(detail.locator(".skill-copy-meta").first()).toHaveText("Claude Code · Your folder · Modified 2d ago · Differs");
    expect(await detail.innerText()).not.toContain("sha256");
    await detail.locator(".skill-copy-meta button").first().click();
    await expect(page.locator(".note-pop:popover-open")).toHaveText("Content hash sha256:3f2a9c0d41be, from SKILL.md only.");
    await page.keyboard.press("Escape");
    await detail.locator("h3 .note").focus();
    await page.keyboard.press("Enter");
    await expect(page.locator(".note-pop:popover-open")).toContainText("Being in a folder does not prove a harness loads the skill.");
    await page.keyboard.press("Escape");
    await expect(page.locator('.skill[data-skill="old-release"] .chip.warn')).toHaveText("1 broken link");
    expect(await page.locator("main").innerText()).not.toMatch(/Variant|digest|copies differ|sha256/);
    await expect(page.locator("main [data-action], main [data-account-action], main form[method='post']")).toHaveCount(0);
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-skills`);
    const routes = page.locator(".skill-routes .chip");
    await expect(routes).toHaveText(["Routes 2, 4 3 skills · 1 only here · 1 differs", "Route 3 0 skills · 1 not loaded"]);
    await routes.first().click();
    await expect(page).toHaveURL(/skills\?route=2$/);
    await expect(page.locator(".skill-route-line")).toHaveText("Routes 2, 4 · 3 skills · 1 only here · 1 differs vs ~/.claude/skills");
    await expect(page.locator(".skill .skill-name")).toHaveText(["deploy", "pdf", "release-notes"]);
    await expect(page.locator('.skill[data-skill="deploy"] .chip').first()).toHaveText("Differs");
    await expect(page.locator('.skill[data-skill="release-notes"] .chip')).toHaveText("Only Here");
    expect(await page.locator("main").innerText()).not.toMatch(/claude-second|accounts[/]/);
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-skills-route`);
    await page.locator(".skill-routes .chip.current").click();
    await expect(page).toHaveURL(/\/skills$/);
    await expect(page.locator(".skill-route-line")).toHaveCount(0);

    await page.locator('.skill[data-skill="review"] a.skill-row').click();
    await expect(detail.locator("#skill-detail-title")).toHaveText("review");
    await expect(detail.locator(".digest-summary")).toHaveText("Identical in 2 folders");
    await expect(detail.locator(".skill-copy-meta button")).toHaveText(["Identical", "Identical"]);
    await expect(detail.locator(".skill-copy-folder")).toHaveText(["~/.codex/skills", "example-app/.claude/skills"]);

    await page.locator(".skills-filters a", { hasText: "Differ" }).click();
    await expect(page).toHaveURL(/skills\?filter=differing$/);
    await expect(page.locator(".skill .skill-name")).toHaveText(["deploy"]);

    await page.locator(".skills-filters a", { hasText: "In several folders" }).click();
    await expect(page).toHaveURL(/skills\?filter=multiple$/);
    await expect(page.locator(".skill .skill-name")).toHaveText(["deploy", "pdf", "review"]);
    await page.locator('.skill[data-skill="pdf"] a.skill-row').click();
    await expect(detail.locator(".skill-copy-folder")).toHaveText(["~/.claude/skills/synced/aaaaaaaa…", "~/.claude/skills/synced/bbbbbbbb…", "Routes 2, 4 · skills"]);

    await page.locator(".skills-filters a", { hasText: "All" }).click();
    await expect(page).toHaveURL(/\/skills$/);
    await expect(page.locator(".skill .skill-name")).toHaveCount(6);
    await page.locator("#skills-q").fill("agents/skills");
    await expect(page.locator(".skill:visible .skill-name")).toHaveText(["deploy"]);
  });
}

function confirmsOf(page, action) {
  const seen = [];
  page.on("request", (req) => {
    if (req.method() !== "POST" || !req.url().endsWith("/api/v2/accounts/confirm")) return;
    const body = req.postDataJSON();
    if (body && body.action === action) seen.push(body);
  });
  return seen;
}

for (const scheme of ["light", "dark"]) {
  test(`accounts reorder and reserve save on change; route order changes go through review in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "accounts");
    const orders = confirmsOf(page, "set_account_order");
    const toggle = page.locator('button[role="switch"][data-account-action="set_default_route_order"]');
    await expect(toggle).toHaveAttribute("aria-checked", "false");
    await expect(toggle).toContainText("Off");
    await expect(page.locator("main").getByRole("button", { name: /save|apply/i })).toHaveCount(0);
    await noViolations(page);

    await page.locator('button[aria-label="Move claude-a down"]').click();
    await expect(page.locator("#review")).toBeHidden();
    await expect(page.locator("table.accounts tbody tr").nth(0)).toHaveAttribute("data-account", "claude-b");
    await expect(page.locator("table.accounts tbody tr").nth(1)).toHaveAttribute("data-account", "claude-a");
    await expect(page.locator('tr[data-account="claude-a"] [data-autosave-state="order"]')).toHaveText("Saved");
    await expect(page.locator('button[aria-label="Move claude-a down"]')).toBeFocused();
    expect(orders).toHaveLength(1);

    await toggle.click();
    await expect(page.locator("#review")).toBeVisible();
    await expect(page.locator("#review-title")).toContainText("Use Accounts order as the default route order");
    await page.locator("#review-confirm").click();
    await expect(page.locator("#review")).toBeHidden();
    await expect(toggle).toHaveAttribute("aria-checked", "true");
    await expect(toggle).toContainText("Linked");

    await page.locator('button[aria-label="Move claude-a up"]').click();
    await expect(page.locator("#review")).toBeVisible();
    await expect(page.locator("#review-title")).toContainText("Save new account priority order");
    await page.locator("#review-confirm").click();
    await expect(page.locator("#review")).toBeHidden();
    await expect(page.locator("table.accounts tbody tr").nth(0)).toHaveAttribute("data-account", "claude-a");

    const drags = await page.evaluateHandle(() => {
      const seen = [];
      for (const type of ["dragstart", "dragend"]) document.addEventListener(type, () => seen.push(type), true);
      return seen;
    });
    const toTop = (account) => page.locator(`tr[data-account="${account}"]`).evaluate((row) => row.scrollIntoView({ block: "start" }));
    await toTop("claude-c");
    await page
      .locator('tr[data-account="claude-c"] .drag-handle')
      .dragTo(page.locator('tr[data-account="codex-a"]'), { targetPosition: { x: 30, y: 8 } });
    expect(await drags.jsonValue()).toEqual(["dragstart", "dragend"]);
    await expect(page.locator("#review")).toBeHidden();
    await toTop("claude-a");
    await page.locator('tr[data-account="claude-c"] .drag-handle').dragTo(page.locator('tr[data-account="claude-a"]'));
    await expect(page.locator("#review")).toBeVisible();
    await page.locator("#review-confirm").click();
    await expect(page.locator("#review")).toBeHidden();
    await expect(page.locator("table.accounts tbody tr").nth(0)).toHaveAttribute("data-account", "claude-c");

    const reserves = confirmsOf(page, "set_account_reserve");
    const claudeRow = page.locator('tr[data-account="claude-a"]');
    const slider = claudeRow.locator("[data-reserve-slider]");
    await expect(slider).toHaveValue("15");
    await slider.fill("35");
    await expect(claudeRow.locator("[data-reserve-value]")).toHaveText("35%");
    await expect(claudeRow.locator('[data-autosave-state="reserve"]')).toHaveText("Saved");
    await expect(page.locator("#review")).toBeHidden();
    await expect(slider).toHaveValue("35");
    expect(reserves).toHaveLength(1);
    await expect(page.locator("main").getByRole("button", { name: /save|apply/i })).toHaveCount(0);
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-accounts-routing`);
  });
}

test("reserve slider saves once from the keyboard, announces it and keeps the row still", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts");
  const reserves = confirmsOf(page, "set_account_reserve");
  const row = page.locator('tr[data-account="claude-a"]');
  const slider = row.locator("[data-reserve-slider]");
  const state = row.locator('[data-autosave-state="reserve"]');
  await expect(state).toHaveAttribute("role", "status");
  await slider.scrollIntoViewIfNeeded();
  const rowBefore = await row.boundingBox();
  const cellBefore = await row.locator(".reserve-cell").boundingBox();
  const controlBefore = await row.locator(".reserve-control").boundingBox();
  const sliderBefore = await slider.boundingBox();
  await slider.focus();
  await page.keyboard.press("ArrowRight");
  await expect(row.locator("[data-reserve-value]")).toHaveText("20%");
  await expect(state).toHaveText("Saved");
  await expect(slider).toHaveValue("20");
  await expect(slider).toBeFocused();
  expect(reserves).toEqual([{ action: "set_account_reserve" }]);
  expect(await row.boundingBox()).toEqual(rowBefore);
  expect(await row.locator(".reserve-cell").boundingBox()).toEqual(cellBefore);
  expect(await row.locator(".reserve-control").boundingBox()).toEqual(controlBefore);
  expect(await slider.boundingBox()).toEqual(sliderBefore);
  await shoot(page, testInfo, "accounts-reserve-saved");
  await page.reload();
  await expect(page.locator('tr[data-account="claude-a"] [data-reserve-slider]')).toHaveValue("20");
});

test("pointer-dragging the reserve slider saves once on release without dragging the table row", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo), "desktop pointer drag check");
  await open(page, request, "accounts");
  const prepares = [];
  page.on("request", (req) => {
    if (req.method() === "POST" && req.url().endsWith("/api/v2/accounts/prepare")) prepares.push(req.postDataJSON());
  });
  const reserves = confirmsOf(page, "set_account_reserve");
  const row = page.locator('tr[data-account="claude-a"]');
  const slider = row.locator("[data-reserve-slider]");
  await expect(row).not.toHaveAttribute("draggable", "true");
  await expect(row.locator(".drag-handle")).toHaveAttribute("draggable", "true");
  const rowBefore = await row.boundingBox();
  const before = Number(await slider.inputValue());
  const box = await slider.boundingBox();
  expect(box).not.toBeNull();
  await page.mouse.move(box.x + box.width * 0.3, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width * 0.85, box.y + box.height / 2, { steps: 6 });
  expect(prepares).toHaveLength(0);
  await page.mouse.up();
  const after = Number(await slider.inputValue());
  expect(after).toBeGreaterThan(before);
  await expect(row.locator('[data-autosave-state="reserve"]')).toHaveText("Saved");
  await expect(row).not.toHaveClass(/dragging/);
  await expect(page.locator("#review")).toBeHidden();
  expect(prepares).toHaveLength(1);
  expect(prepares[0]).toMatchObject({ action: "set_account_reserve", reservePercent: after });
  expect(reserves).toHaveLength(1);
  expect(await row.boundingBox()).toEqual(rowBefore);
});

test("a reserve change made while an earlier one is in flight wins, and the stale review is never confirmed", async ({ page, request }) => {
  await open(page, request, "accounts");
  let release;
  const gate = new Promise((resolve) => (release = resolve));
  let held = 0;
  await page.route(/\/api\/v2\/accounts\/prepare$/, async (route) => {
    if (held === 0) {
      held += 1;
      await gate;
    }
    await route.continue();
  });
  const reserves = confirmsOf(page, "set_account_reserve");
  const row = page.locator('tr[data-account="claude-a"]');
  const slider = row.locator("[data-reserve-slider]");
  await slider.focus();
  await page.keyboard.press("ArrowRight");
  await expect(row.locator('[data-autosave-state="reserve"]')).toHaveText("Saving…");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await expect(row.locator("[data-reserve-value]")).toHaveText("30%");
  release();
  await expect(row.locator('[data-autosave-state="reserve"]')).toHaveText("Saved");
  await expect(slider).toHaveValue("30");
  expect(reserves).toHaveLength(1);
  await page.unrouteAll({ behavior: "ignoreErrors" });
  await page.reload();
  await expect(page.locator('tr[data-account="claude-a"] [data-reserve-slider]')).toHaveValue("30");
});

test("a reserve save that fails puts the slider back and says why", async ({ page, request }) => {
  await open(page, request, "accounts");
  await page.route(/\/api\/v2\/accounts\/confirm$/, (route) =>
    route.fulfill({
      json: {
        schemaVersion: 2,
        result: {
          outcome: "review_again",
          text: "The personal usage reserve changed since this review. Review again; nothing was changed.",
          retry: true,
        },
      },
    }),
  );
  const row = page.locator('tr[data-account="claude-a"]');
  const slider = row.locator("[data-reserve-slider]");
  await slider.scrollIntoViewIfNeeded();
  const rowBefore = await row.boundingBox();
  const controlBefore = await row.locator(".reserve-control").boundingBox();
  await slider.fill("40");
  const state = row.locator('[data-autosave-state="reserve"]');
  await expect(state).toContainText("Changed");
  await expect(state).toHaveAttribute("title", /changed since this review/);
  await expect(slider).toHaveValue("15");
  await expect(row.locator("[data-reserve-value]")).toHaveText("15%");
  await expect(page.locator("#review")).toBeHidden();
  expect(await row.boundingBox()).toEqual(rowBefore);
  expect(await row.locator(".reserve-control").boundingBox()).toEqual(controlBefore);
});

test("loop detail pins to own list and switches back to default route order through review", async ({ page, request }) => {
  await open(page, request, "?loop=k-api");
  const detail = page.locator(".loop-detail");
  await expect(detail.locator(".route-mode-chip")).toHaveText("Follows default route order");
  await detail.locator('button[data-action="own"]').click();
  await expect(page.locator("#review")).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("Pin Example API · Coordinator to its own route list");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(detail.locator(".route-mode-chip")).toHaveText("Pinned to own route list");
  await expect(detail.locator('button[data-action="follow_standard"]')).toBeVisible();

  await detail.locator('button[data-action="follow_standard"]').click();
  await expect(page.locator("#review")).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("Follow the Accounts default route order for Example API · Coordinator");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(detail.locator(".route-mode-chip")).toHaveText("Follows default route order");
  await noViolations(page);
});

test("failing controls refuse non-person routing changes and read-only changes", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/person?value=false");

  const toggle = page.locator('button[role="switch"][data-account-action="set_default_route_order"]');
  await toggle.click();
  await expect(page.locator("#review-result")).toContainText("Only a person");
  await expect(page.locator("#review-confirm")).toBeHidden();
  await page.locator("#review-cancel").click();
  await expect(toggle).toHaveAttribute("aria-checked", "false");

  await page.locator('button[aria-label="Move claude-a down"]').click();
  await expect(page.locator('tr[data-account="claude-a"] [data-autosave-state="order"]')).toContainText("Person only");
  await expect(page.locator("#review")).toBeHidden();
  await expect(page.locator("table.accounts tbody tr").nth(0)).toHaveAttribute("data-account", "claude-a");

  const claudeRow = page.locator('tr[data-account="claude-a"]');
  const reserveState = claudeRow.locator('[data-autosave-state="reserve"]');
  await claudeRow.locator("[data-reserve-slider]").fill("5");
  await expect(reserveState).toContainText("Person only");
  await expect(reserveState).toHaveAttribute("title", /Only a person can lower/);
  await expect(claudeRow.locator("[data-reserve-slider]")).toHaveValue("15");
  await expect(page.locator("#review")).toBeHidden();

  await claudeRow.locator("[data-reserve-slider]").fill("25");
  await expect(reserveState).toHaveText("Saved");
  await expect(claudeRow.locator("[data-reserve-slider]")).toHaveValue("25");

  await page.goto("/s/dev/studio/?loop=k-api");
  await page.locator('.loop-detail button[data-action="own"]').click();
  await expect(page.locator("#review-result")).toContainText("Only a person");
  await page.locator("#review-cancel").click();
  await expect(page.locator(".loop-detail .route-mode-chip")).toHaveText("Follows default route order");

  await request.post("/fixture/person?value=true");
  await request.post("/fixture/changes?value=controls");
  await page.goto("/s/dev/studio/accounts");
  await page.locator('button[role="switch"][data-account-action="set_default_route_order"]').click();
  await expect(page.locator("#review-result")).toContainText("--allow-changes");
  await page.locator("#review-cancel").click();
});

for (const viewport of [
  { width: 1280, height: 800 },
  { width: 1440, height: 900 },
]) {
  test(`no horizontal overflow at ${viewport.width}x${viewport.height} across all views`, async ({ page, request }, testInfo) => {
    test.skip(isPhone(testInfo), "desktop laptop viewport check");
    await page.setViewportSize(viewport);
    for (const [name, path] of [
      ["overview", ""],
      ["work", "work"],
      ["accounts", "accounts"],
      ["memory", "memory?q=route+order"],
      ["skills", "skills"],
      ["skills-ask", "skills#ask"],
    ]) {
      await open(page, request, path);
      if (name === "overview" || name === "skills-ask") {
        await expect(page.locator("#ask")).toBeVisible();
      }
      const metrics = await page.evaluate(() => {
        const doc = document.documentElement;
        const main = document.getElementById("board");
        const scrolls = [...document.querySelectorAll(".scroll")]
          .filter((el) => el.getBoundingClientRect().width > 0)
          .map((el) => ({
            label: el.getAttribute("aria-label") || "",
            scrollWidth: el.scrollWidth,
            clientWidth: el.clientWidth,
          }));
        return {
          docScroll: doc.scrollWidth,
          docClient: doc.clientWidth,
          mainScroll: main.scrollWidth,
          mainClient: main.clientWidth,
          scrolls,
        };
      });
      expect(metrics.docScroll, `${name} document horizontal overflow`).toBeLessThanOrEqual(metrics.docClient);
      expect(metrics.mainScroll, `${name} main horizontal overflow`).toBeLessThanOrEqual(metrics.mainClient);
      for (const s of metrics.scrolls) {
        expect(s.scrollWidth, `${name} ${s.label} table horizontal overflow`).toBeLessThanOrEqual(s.clientWidth);
      }
    }
  });
}

test("confirmation modal surfaces refusal reason, detail and lines instead of bare refused", async ({ page, request }) => {
  let step = 0;
  await page.route(/\/api\/v2\/loops\/k-site\/prepare$/, (route) => {
    step += 1;
    if (step === 1) {
      return route.fulfill({
        json: {
          schemaVersion: 2,
          result: {
            outcome: "refused",
            text: "refused",
            reason: "Only a person can resume this loop from a local terminal.",
          },
        },
      });
    }
    if (step === 2) {
      return route.fulfill({
        json: {
          schemaVersion: 2,
          result: {
            outcome: "refused",
            text: "Refused.",
            detail: "Start the panel with --allow-changes to modify loops.",
          },
        },
      });
    }
    if (step === 3) {
      return route.fulfill({
        json: {
          schemaVersion: 2,
          result: {
            outcome: "refused",
            text: "refused",
            lines: ["Loop is held on another device.", "Resume it from the primary device."],
          },
        },
      });
    }
    return route.fulfill({
      status: 403,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "refused",
        reason: "Session expired; reload the page and try again.",
      }),
    });
  });

  await open(page, request, "?loop=k-site");
  const trigger = page.locator('.loop-detail button[data-action="resume"]');

  await trigger.click();
  await expect(page.locator("#review-result")).toHaveText(
    "Only a person can resume this loop from a local terminal.",
  );
  await page.locator("#review-cancel").click();

  await trigger.click();
  await expect(page.locator("#review-result")).toHaveText(
    "Start the panel with --allow-changes to modify loops.",
  );
  await page.locator("#review-cancel").click();

  await trigger.click();
  await expect(page.locator("#review-result")).toHaveText(
    "Loop is held on another device.\nResume it from the primary device.",
  );
  await page.locator("#review-cancel").click();

  await trigger.click();
  await expect(page.locator("#review-result")).toHaveText(
    "Session expired; reload the page and try again.",
  );
  await page.locator("#review-cancel").click();
});

test("ask settings 403 surfaces the refusal reason instead of claiming no accounts exist", async ({ page, request }) => {
  await page.route(/\/api\/v2\/$/, (route) =>
    route.fulfill({
      json: {
        schemaVersion: 2,
        changes: "controls",
        person: false,
        presence: false,
        form: "f",
        ask: { state: "off" },
      },
    }),
  );
  await page.route(/\/api\/v2\/ask\/settings$/, (route) =>
    route.fulfill({
      status: 403,
      contentType: "application/json",
      body: JSON.stringify({
        error: "Only a person's local session can view or change Ask settings.",
      }),
    }),
  );
  await open(page, request, "accounts#ask");
  await expect(page.locator("#ask-setup")).toBeVisible();
  await expect(page.locator("#ask-setup-note")).toHaveText(
    "Only a person's local session can view or change Ask settings.",
  );
  await expect(page.locator("#ask-setup-note")).not.toContainText("No account Ask can answer on");
  await expect(page.locator("#ask-save")).toBeDisabled();
});

for (const scheme of ["light", "dark"]) {
  test(`ask confirm cards review and confirm loop and account proposals without auto-executing in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const conv = "0123456789abcdef";
    let calls = 0;
    const exchanges = [];
    const loopProposal = {
      kind: "loop",
      action: "pause",
      key: "k-api",
      target: "example-api",
      title: "Pause example-api",
      summary: "Not paused yet · review and confirm on this device.",
      preparePath: "api/v2/loops/k-api/prepare",
      confirmPath: "api/v2/loops/k-api/confirm",
      prepareBody: { action: "pause" },
      confirmBody: { action: "pause" },
    };
    const accountProposal = {
      kind: "account",
      action: "set_account_reserve",
      account: "acct-1",
      reservePercent: 30,
      target: "claude-a",
      title: "Set personal reserve on claude-a to 30%",
      summary: "Not changed yet · review and confirm on this device.",
      preparePath: "api/v2/accounts/prepare",
      confirmPath: "api/v2/accounts/confirm",
      prepareBody: { action: "set_account_reserve", account: "acct-1", reservePercent: 30 },
      confirmBody: { action: "set_account_reserve" },
      requiresAllowChanges: true,
    };
    await page.route(/\/api\/v2\/$/, (route) =>
      route.fulfill({
        json: {
          schemaVersion: 2,
          changes: "all",
          person: true,
          presence: false,
          form: "form-session-1",
          ask: { state: "ready", route: "Haiku 5.5 · Example B" },
        },
      }),
    );
    await page.route(/\/api\/v2\/ask\/settings$/, (route) =>
      route.fulfill({
        json: {
          config: {
            version: 1,
            routes: [{ account: "acct-b", model: "claude-haiku-5-5", effort: "low" }],
            caps: { toolCalls: 8, seconds: 120, perDay: 60 },
            retention: { days: 30, conversations: 500, dontKeep: false },
          },
          choices: [{ account: "acct-b", label: "Example B", provider: "claude-code", supported: true, models: ["claude-haiku-5-5"] }],
          status: {},
        },
      }),
    );
    const answers = [
      { text: "This pauses example-api.", prepare: loopProposal },
      { text: "This sets the reserve of claude-a to 30%.", prepare: accountProposal },
      {
        text: "This sets the reserve of claude-a to 35%.",
        prepare: {
          ...accountProposal,
          reservePercent: 35,
          title: "Set personal reserve on claude-a to 35%",
          prepareBody: { action: "set_account_reserve", account: "acct-1", reservePercent: 35 },
        },
      },
      {
        text: "A step's permission is chosen in the fallbacks editor.",
        open: { page: "routes", section: "fallbacks", loop: "k-api", target: "example-api", title: "Open Routes · Fallbacks · example-api" },
      },
      { text: "That is not a page.", open: { page: "https://example.com/", title: "Open example" } },
    ];
    const outcomes = [];
    const prepares = [];
    page.on("request", (req) => {
      if (req.method() === "POST" && /\/(loops\/[^/]+|accounts)\/prepare$/.test(new URL(req.url()).pathname)) prepares.push(req.url());
    });
    await page.route(/\/api\/v2\/ask$/, (route) => {
      if (route.request().method() === "POST") {
        const answer = answers[calls];
        calls += 1;
        const id = `ex-${calls}`;
        exchanges.push({
          id,
          question: route.request().postDataJSON().question,
          outcome: "answered",
          routeIndex: 0,
          route: { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" },
          answer: {
            parts: [{ t: answer.text }],
            sources: [{ call: "call_1", label: "snapshot", readAt: "2026-12-07T09:00:00Z" }],
            ...(answer.prepare ? { prepare: answer.prepare } : {}),
            ...(answer.open ? { open: answer.open } : {}),
          },
        });
        return route.fulfill({ status: 202, json: { conversation: conv, exchange: id } });
      }
      return route.fulfill({ json: { state: "ready", byAccount: [], today: calls, perDay: 60 } });
    });
    await page.route(new RegExp(`/api/v2/ask/${conv}/events$`), (route) =>
      route.fulfill({
        headers: { "Content-Type": "text/event-stream" },
        body: `event: conversation\ndata: ${JSON.stringify({ id: conv, exchanges })}\n\n`,
      }),
    );
    await page.route(new RegExp(`/api/v2/ask/${conv}/outcome$`), (route) => {
      const body = route.request().postDataJSON();
      outcomes.push(body);
      const ex = exchanges.find((e) => e.id === body.exchange);
      ex.prepared = { outcome: body.outcome, at: "2026-12-07T09:01:00Z" };
      return route.fulfill({ json: { exchange: ex.id, prepared: ex.prepared } });
    });
    await page.route(new RegExp(`/api/v2/ask/${conv}$`), (route) => route.fulfill({ json: { id: conv, exchanges } }));

    await open(page, request);
    const openAsk = async () => {
      if (isPhone(testInfo) && !page.url().endsWith("#ask")) {
        await page.locator(".nav-more").click();
        await page.locator(".side-nav a.nav-ask").click();
      }
      await expect(page.locator("#ask-input")).toBeEnabled();
    };
    await openAsk();
    await page.locator("#ask-input").fill("Pause example-api");
    await page.locator("#ask-send").click();

    const loopCard = page.locator('[data-ask-proposal="ex-1"]');
    await expect(loopCard).toHaveAttribute("data-phase", "review");
    await expect(loopCard.locator(".ask-prepare-title")).toContainText("Pause");
    await expect(loopCard.locator(".ask-prepare-chip")).toHaveText("Not changed yet");
    await expect(loopCard.locator('[data-ask-card="confirm"]')).toBeVisible();
    await expect(loopCard.locator('[data-ask-card="cancel"]')).toHaveText("Cancel");
    await expect(page.locator("#review")).toBeHidden();
    await expect(loopCard.locator('[data-ask-card="confirm"]')).not.toBeFocused();
    await expect(page.locator('tr.loop[data-key="k-api"] td.state')).toContainText("Supervising");
    expect(outcomes).toEqual([]);
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-ask-card-review`);

    await loopCard.locator('[data-ask-card="confirm"]').click();
    await expect(loopCard).toHaveAttribute("data-confirmed", "true");
    await expect(loopCard.locator(".ask-prepare-chip")).toHaveText("Confirmed");
    await expect(loopCard.locator(".ask-prepare-summary")).toHaveText("Paused example-api.");
    await expect(loopCard.locator("[data-ask-card]")).toHaveCount(0);
    await expect(page.locator("#review")).toBeHidden();
    await expect(page.locator('tr.loop[data-key="k-api"] td.state')).toContainText("Paused");
    await expect.poll(() => outcomes).toEqual([{ exchange: "ex-1", outcome: "confirmed" }]);

    await page.locator("#ask-input").fill("Set claude-a reserve to 30%");
    await page.locator("#ask-send").click();
    const acctCard = page.locator('[data-ask-proposal="ex-2"]');
    await expect(acctCard).toHaveAttribute("data-phase", "review");
    await expect(acctCard.locator(".ask-prepare-title")).toContainText("Change personal usage reserve for claude-a");
    await expect(loopCard).toHaveAttribute("data-confirmed", "true");
    await acctCard.locator('[data-ask-card="confirm"]').click();
    await expect(acctCard).toHaveAttribute("data-confirmed", "true");
    await expect(acctCard.locator(".ask-prepare-summary")).toHaveText("Personal reserve for claude-a set to 30%.");
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-ask-confirm-card`);

    await page.locator("#ask-input").fill("Set claude-a reserve to 35%");
    await page.locator("#ask-send").click();
    const cancelCard = page.locator('[data-ask-proposal="ex-3"]');
    await expect(cancelCard).toHaveAttribute("data-phase", "review");
    await cancelCard.locator('[data-ask-card="cancel"]').click();
    await expect(cancelCard).toHaveAttribute("data-phase", "ended");
    await expect(cancelCard.locator(".ask-prepare-chip")).toHaveText("Not changed");
    await expect(cancelCard.locator(".ask-prepare-summary")).toHaveText("Cancelled. Nothing changed.");
    await expect(cancelCard.locator('[data-ask-card="review"]')).toBeFocused();
    await expect.poll(() => outcomes.at(-1)).toEqual({ exchange: "ex-3", outcome: "cancelled" });
    await cancelCard.locator('[data-ask-card="review"]').click();
    await expect(cancelCard).toHaveAttribute("data-phase", "review");
    await expect(cancelCard.locator('[data-ask-card="confirm"]')).toBeFocused();
    await cancelCard.locator('[data-ask-card="cancel"]').click();
    await expect(cancelCard).toHaveAttribute("data-phase", "ended");

    await page.locator("#ask-input").fill("Where do I set a step's permission?");
    await page.locator("#ask-send").click();
    const link = page.locator('[data-exchange="ex-4"] .ask-open a');
    await expect(link).toHaveText("Open Routes · Fallbacks · example-api");
    await expect(link).toHaveAttribute("href", /\/routes\?loop=k-api#h-routes-standard$/);
    await page.locator("#ask-input").fill("Open example");
    await page.locator("#ask-send").click();
    await expect(page.locator('[data-exchange="ex-5"] .ask-a')).toHaveText("That is not a page.");
    await expect(page.locator('[data-exchange="ex-5"] .ask-open')).toHaveCount(0);
    await noViolations(page);

    const before = prepares.length;
    await page.reload();
    await openAsk();
    await expect(page.locator('[data-ask-proposal="ex-1"]')).toHaveAttribute("data-confirmed", "true");
    await expect(page.locator('[data-ask-proposal="ex-1"] .ask-prepare-chip')).toHaveText("Confirmed");
    await expect(page.locator('[data-ask-proposal="ex-1"] [data-ask-card]')).toHaveCount(0);
    await expect(page.locator('[data-ask-proposal="ex-3"] .ask-prepare-chip')).toHaveText("Not changed");
    await expect(page.locator('[data-ask-proposal="ex-3"] [data-ask-card="review"]')).toHaveText("Show again");
    expect(prepares.length).toBe(before);
  });
}

for (const scheme of ["light"]) {
  test(`an Ask card for a resume waits for Review and one from an earlier visit is not reviewed by itself in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const conv = "fedcba9876543210";
    const exchanges = [];
    const proposal = (action, key, target) => ({
      kind: "loop",
      action,
      key,
      target,
      title: `${action === "resume" ? "Resume" : "Pause"} ${target}`,
      summary: "Not changed yet · review and confirm on this device.",
      preparePath: `api/v2/loops/${key}/prepare`,
      confirmPath: `api/v2/loops/${key}/confirm`,
      prepareBody: { action },
      confirmBody: { action },
    });
    const prepares = [];
    page.on("request", (req) => {
      if (req.method() === "POST" && /\/loops\/[^/]+\/prepare$/.test(new URL(req.url()).pathname)) prepares.push(req.url());
    });
    await page.route(/\/api\/v2\/$/, (route) =>
      route.fulfill({ json: { schemaVersion: 2, changes: "all", person: true, presence: false, form: "form-session-1", ask: { state: "ready", route: "Haiku 5.5 · Example B" } } }),
    );
    await page.route(/\/api\/v2\/ask\/settings$/, (route) =>
      route.fulfill({
        json: {
          config: { version: 1, routes: [{ account: "acct-b", model: "claude-haiku-5-5", effort: "low" }], caps: { toolCalls: 8, seconds: 120, perDay: 60 }, retention: { days: 30, conversations: 500, dontKeep: false } },
          choices: [{ account: "acct-b", label: "Example B", provider: "claude-code", supported: true, models: ["claude-haiku-5-5"] }],
          status: {},
        },
      }),
    );
    await page.route(/\/api\/v2\/ask$/, (route) => {
      if (route.request().method() !== "POST") return route.fulfill({ json: { state: "ready", byAccount: [], today: exchanges.length, perDay: 60 } });
      const id = `ex-${exchanges.length + 1}`;
      exchanges.push({
        id,
        question: route.request().postDataJSON().question,
        outcome: "answered",
        routeIndex: 0,
        route: { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" },
        answer: { parts: [{ t: "This resumes example-site." }], sources: [], prepare: proposal("resume", "k-site", "example-site") },
      });
      return route.fulfill({ status: 202, json: { conversation: conv, exchange: id } });
    });
    await page.route(new RegExp(`/api/v2/ask/${conv}/events$`), (route) =>
      route.fulfill({ headers: { "Content-Type": "text/event-stream" }, body: `event: conversation\ndata: ${JSON.stringify({ id: conv, exchanges })}\n\n` }),
    );
    await page.route(new RegExp(`/api/v2/ask/${conv}/outcome$`), (route) => route.fulfill({ status: 404, json: { error: "no such answer" } }));
    await page.route(new RegExp(`/api/v2/ask/${conv}$`), (route) =>
      route.fulfill({
        json: {
          id: conv,
          exchanges: [
            ...exchanges,
            {
              id: "ex-old",
              question: "Pause example-api",
              outcome: "answered",
              routeIndex: 0,
              route: { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" },
              answer: { parts: [{ t: "This pauses example-api." }], sources: [], prepare: proposal("pause", "k-api", "example-api") },
            },
          ],
        },
      }),
    );

    await open(page, request);
    const openAsk = async () => {
      if (isPhone(testInfo) && !page.url().endsWith("#ask")) {
        await page.locator(".nav-more").click();
        await page.locator(".side-nav a.nav-ask").click();
      }
      await expect(page.locator("#ask-input")).toBeEnabled();
    };
    await openAsk();
    await page.locator("#ask-input").fill("Resume example-site");
    await page.locator("#ask-send").click();
    const card = page.locator('[data-ask-proposal="ex-1"]');
    await expect(card).toHaveAttribute("data-phase", "idle");
    await expect(card.locator('[data-ask-card="review"]')).toHaveText("Review");
    expect(prepares).toEqual([]);
    await card.locator('[data-ask-card="review"]').click();
    await expect(card).toHaveAttribute("data-phase", "review");
    await expect(card.locator('[data-ask-card="confirm"]')).toBeFocused();
    expect(prepares.length).toBe(1);
    await noViolations(page);

    await page.reload();
    await openAsk();
    const old = page.locator('[data-ask-proposal="ex-old"]');
    await expect(old).toHaveAttribute("data-phase", "idle");
    await expect(old.locator('[data-ask-card="review"]')).toHaveText("Review");
    await expect(page.locator('tr.loop[data-key="k-api"] td.state')).toContainText("Supervising");
    expect(prepares.length).toBe(1);
  });
}

async function askCardPage(page, request, testInfo, opts = {}) {
  const conv = opts.conv;
  const exchanges = [];
  const posts = [];
  const outcomes = [];
  const proposal = {
    kind: "loop",
    action: "pause",
    key: "k-api",
    target: "example-api",
    title: "Pause example-api",
    summary: "Not paused yet · review and confirm on this device.",
    preparePath: "api/v2/loops/k-api/prepare",
    confirmPath: "api/v2/loops/k-api/confirm",
    prepareBody: { action: "pause" },
    confirmBody: { action: "pause" },
    ...(opts.proposal || {}),
  };
  const info = { schemaVersion: 2, changes: "all", person: true, presence: false, form: "form-session-1", ask: { state: "ready", route: "Haiku 5.5 · Example B" }, ...(opts.info || {}) };
  await page.route(/\/api\/v2\/$/, (route) => route.fulfill({ json: info }));
  await page.route(/\/api\/v2\/ask\/settings$/, (route) =>
    route.fulfill({
      json: {
        config: { version: 1, routes: [{ account: "acct-b", model: "claude-haiku-5-5", effort: "low" }], caps: { toolCalls: 8, seconds: 120, perDay: 60 }, retention: { days: 30, conversations: 500, dontKeep: false } },
        choices: [{ account: "acct-b", label: "Example B", provider: "claude-code", supported: true, models: ["claude-haiku-5-5"] }],
        status: {},
      },
    }),
  );
  await page.route(/\/api\/v2\/(loops\/k-api|schedules|away|settings|routes)\/(prepare|confirm)$/, (route) => {
    const step = new URL(route.request().url()).pathname.split("/").pop();
    posts.push({ step, body: route.request().postDataJSON(), form: route.request().headers()["x-keepgoing-form"] });
    const n = posts.filter((p) => p.step === step).length;
    if (step === "prepare") {
      const own = opts.prepare ? opts.prepare(n) : null;
      return route.fulfill({
        json: own || {
          schemaVersion: 2,
          preview: { action: "pause", key: "k-api", title: "Pause example-api?", lines: [[{ t: "example-api will be paused." }]], confirm: "Pause", form: `form-review-${n}`, expiresAt: new Date(Date.now() + (opts.expiresIn || 120000)).toISOString() },
        },
      });
    }
    const own = opts.confirm ? opts.confirm(n) : null;
    return route.fulfill({ json: own || { schemaVersion: 2, result: { outcome: "done", text: "Paused example-api." } } });
  });
  await page.route(/\/api\/v2\/ask$/, (route) => {
    if (route.request().method() !== "POST") return route.fulfill({ json: { state: "ready", byAccount: [], today: exchanges.length, perDay: 60 } });
    const id = `ex-${exchanges.length + 1}`;
    exchanges.push({
      id,
      question: route.request().postDataJSON().question,
      outcome: "answered",
      routeIndex: 0,
      route: { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" },
      answer: { parts: [{ t: `Answer ${exchanges.length + 1}.` }], sources: [], prepare: proposal },
    });
    return route.fulfill({ status: 202, json: { conversation: conv, exchange: id } });
  });
  await page.route(new RegExp(`/api/v2/ask/${conv}/events$`), (route) =>
    route.fulfill({ headers: { "Content-Type": "text/event-stream" }, body: `event: conversation\ndata: ${JSON.stringify({ id: conv, exchanges })}\n\n` }),
  );
  await page.route(new RegExp(`/api/v2/ask/${conv}/outcome$`), (route) => {
    const body = route.request().postDataJSON();
    outcomes.push(body.outcome);
    if (opts.outcomeFails && outcomes.length <= opts.outcomeFails) return route.abort();
    const prepared = { outcome: body.outcome, at: "2026-12-07T09:01:00Z" };
    exchanges.find((ex) => ex.id === body.exchange).prepared = prepared;
    return route.fulfill({ json: { exchange: body.exchange, prepared } });
  });
  await page.route(new RegExp(`/api/v2/ask/${conv}$`), (route) => route.fulfill({ json: { id: conv, exchanges } }));
  const openAsk = async () => {
    if (isPhone(testInfo) && !page.url().endsWith("#ask")) {
      await page.locator(".nav-more").click();
      await page.locator(".side-nav a.nav-ask").click();
    }
    await expect(page.locator("#ask-input")).toBeEnabled();
  };
  await open(page, request);
  await openAsk();
  const send = async () => {
    const n = exchanges.length + 1;
    await page.locator("#ask-input").fill(`Pause example-api, question ${n}`);
    await page.locator("#ask-send").click();
    await expect(page.locator(`[data-exchange="ex-${n}"] .ask-a`)).toContainText(`Answer ${n}.`);
    return page.locator(`[data-ask-proposal="ex-${n}"]`);
  };
  return { posts, outcomes, send, openAsk };
}

test("an Ask card sends one confirm for a double click and shows the core's own words for a result", async ({ page, request }, testInfo) => {
  const results = [
    { schemaVersion: 2, result: { outcome: "failed", text: "The pause could not be saved." } },
    { schemaVersion: 2, result: { outcome: "review_again", text: "The loop changed since this review. Nothing was changed; review again.", retry: true } },
  ];
  const ask = await askCardPage(page, request, testInfo, {
    conv: "00112233445566aa",
    confirm: (n) => results[n - 1],
    prepare: (n) => (n === 3 ? { schemaVersion: 2, result: { outcome: "unchanged", text: "example-api is already paused. Nothing was changed." } } : null),
  });

  const first = await ask.send();
  await expect(first).toHaveAttribute("data-phase", "review");
  await expect(page.locator("#ask-card-live")).toHaveText("Review ready: Pause example-api. Nothing changes until you confirm.");
  await expect(first.getByRole("button", { name: "Pause: Pause example-api" })).toBeVisible();
  await expect(first.getByRole("button", { name: "Cancel: Pause example-api" })).toBeVisible();
  await noViolations(page);
  await first.locator('[data-ask-card="confirm"]').evaluate((button) => {
    button.click();
    button.click();
  });
  await expect(first).toHaveAttribute("data-phase", "ended");
  await expect(first.locator(".ask-prepare-summary")).toHaveText("The pause could not be saved.");
  await expect(first.locator(".ask-prepare-chip")).toHaveText("Not known");
  await expect(page.locator("#ask-card-live")).toHaveText("Pause example-api: The pause could not be saved.");
  expect(ask.posts.filter((p) => p.step === "confirm").length).toBe(1);
  await expect.poll(() => ask.outcomes).toEqual(["uncertain"]);

  const second = await ask.send();
  await expect(second).toHaveAttribute("data-phase", "review");
  await second.locator('[data-ask-card="confirm"]').click();
  await expect(second.locator(".ask-prepare-summary")).toHaveText("The loop changed since this review. Nothing was changed; review again.");
  await expect(second.locator(".ask-prepare-chip")).toHaveText("Not changed");
  await expect(second.locator('[data-ask-card="review"]')).toHaveText("Show again");
  await expect.poll(() => ask.outcomes).toEqual(["uncertain", "changed"]);

  const third = await ask.send();
  await expect(third).toHaveAttribute("data-phase", "ended");
  await expect(third.locator(".ask-prepare-summary")).toHaveText("example-api is already paused. Nothing was changed.");
  await expect(third.locator(".ask-prepare-chip")).toHaveText("Not changed");
  expect(ask.posts.filter((p) => p.step === "confirm").length).toBe(2);
});

test("an Ask card's review expires by itself and nothing is confirmed", async ({ page, request }, testInfo) => {
  const ask = await askCardPage(page, request, testInfo, { conv: "00112233445566bb", expiresIn: 1500 });
  const card = await ask.send();
  await expect(card).toHaveAttribute("data-phase", "review");
  await expect(card).toHaveAttribute("data-phase", "ended");
  await expect(card.locator(".ask-prepare-summary")).toHaveText("This review expired. Nothing changed.");
  await expect(card.locator('[data-ask-card="confirm"]')).toHaveCount(0);
  await expect(card.locator('[data-ask-card="review"]')).toHaveText("Show again");
  expect(ask.posts.filter((p) => p.step === "confirm").length).toBe(0);
  expect(ask.outcomes).toEqual([]);
});

test("an Ask card in a read-only session reads no review and opens the Read-only help", async ({ page, request }, testInfo) => {
  const ask = await askCardPage(page, request, testInfo, { conv: "00112233445566cc", info: { changes: "off", form: "" } });
  const card = await ask.send();
  await expect(card).toHaveAttribute("data-phase", "ended");
  await expect(card.locator(".ask-prepare-summary")).toHaveText("Changes are off, so nothing can be changed here. Choose Read-only to see how to turn them on.");
  await expect(card.locator('[data-ask-card="review"]')).toHaveCount(0);
  await card.locator('[data-ask-card="access"]').click();
  await expect(page.locator("#access-about")).toBeVisible();
  expect(ask.posts.length).toBe(0);
  expect(ask.outcomes).toEqual([]);
});

test("an Ask card for a change beyond loop controls reads no review in a controls-only session", async ({ page, request }, testInfo) => {
  const ask = await askCardPage(page, request, testInfo, {
    conv: "00112233445566dd",
    info: { changes: "controls" },
    proposal: { action: "own", title: "Pin example-api to its own routes", prepareBody: { action: "own" }, confirmBody: { action: "own" }, requiresAllowChanges: true },
  });
  const card = await ask.send();
  await expect(card).toHaveAttribute("data-phase", "ended");
  await expect(card.locator(".ask-prepare-summary")).toHaveText("This session only allows loop controls: pause, stop and resume. This cannot be changed here.");
  await expect(card.locator("[data-ask-card]")).toHaveCount(0);
  expect(ask.posts.length).toBe(0);
});

test("an Ask card whose result could not be recorded says its state is not known after a reload", async ({ page, request }, testInfo) => {
  const ask = await askCardPage(page, request, testInfo, { conv: "00112233445566ee", outcomeFails: 99 });
  const card = await ask.send();
  await expect(card).toHaveAttribute("data-phase", "review");
  await card.locator('[data-ask-card="confirm"]').click();
  await expect(card).toHaveAttribute("data-confirmed", "true");
  await expect.poll(() => ask.outcomes.length).toBeGreaterThan(0);
  await page.reload();
  await ask.openAsk();
  const again = page.locator('[data-ask-proposal="ex-1"]');
  await expect(again.locator(".ask-prepare-chip")).toHaveText("Not known");
  await expect(again.locator(".ask-prepare-summary")).toHaveText("The last result of this card could not be recorded, so its state is not known. Check before trying again.");
  await expect(again).not.toHaveAttribute("data-confirmed", "true");
});

test("an Ask card records its result again after a failed try", async ({ page, request }, testInfo) => {
  const ask = await askCardPage(page, request, testInfo, { conv: "00112233445566ff", outcomeFails: 1 });
  const card = await ask.send();
  await expect(card).toHaveAttribute("data-phase", "review");
  await card.locator('[data-ask-card="confirm"]').click();
  await expect(card).toHaveAttribute("data-confirmed", "true");
  await expect.poll(() => ask.outcomes, { timeout: 8000 }).toEqual(["confirmed", "confirmed"]);
  await page.reload();
  await ask.openAsk();
  await expect(page.locator('[data-ask-proposal="ex-1"]')).toHaveAttribute("data-confirmed", "true");
});

const askNewKinds = [
  { name: "a schedule", family: "schedules", proposal: { kind: "schedule", action: "disable", id: "sch-nightly", key: undefined, title: "Disable the schedule Nightly triage", prepareBody: { action: "disable", id: "sch-nightly" }, confirmBody: { action: "disable", id: "sch-nightly" } } },
  { name: "away mode", family: "away", proposal: { kind: "away", action: "end", key: undefined, title: "End away mode", prepareBody: { action: "end" }, confirmBody: { action: "end" } } },
  { name: "Start at login", family: "settings", proposal: { kind: "settings", action: "set_menu_start_at_login", key: undefined, enabled: false, title: "Stop starting the menu at login", prepareBody: { action: "set_menu_start_at_login", enabled: false }, confirmBody: { action: "set_menu_start_at_login" } } },
  { name: "a send allowance", family: "routes", proposal: { kind: "loop", action: "set_send_allowance", allowance: 40, title: "Lower the send allowance for example-api to 40", prepareBody: { action: "set_send_allowance", loop: "k-api", allowance: 40, lowerOnly: true }, confirmBody: { action: "set_send_allowance", loop: "k-api" }, requiresAllowChanges: true } },
];

for (const [i, kind] of askNewKinds.entries()) {
  const proposal = { ...kind.proposal, preparePath: `api/v2/${kind.family}/prepare`, confirmPath: `api/v2/${kind.family}/confirm` };

  test(`an Ask card for ${kind.name} shows the core's refusal in a session an agent started`, async ({ page, request }, testInfo) => {
    const refusal = "This change is refused from an agent's session. Nothing was changed.";
    const ask = await askCardPage(page, request, testInfo, {
      conv: `0011223344556${i}a1`,
      info: { person: false },
      proposal,
      prepare: () => ({ schemaVersion: 2, result: { outcome: "refused", text: refusal } }),
    });
    const card = await ask.send();
    await expect(card).toHaveAttribute("data-phase", "ended");
    await expect(card.locator(".ask-prepare-summary")).toHaveText(refusal);
    await expect(card.locator(".ask-prepare-chip")).toHaveText("Not changed");
    await expect(card.locator('[data-ask-card="confirm"]')).toHaveCount(0);
    expect(ask.posts.map((p) => p.step)).toEqual(["prepare"]);
    expect(ask.posts[0].body).toEqual(proposal.prepareBody);
    await expect.poll(() => ask.outcomes).toEqual(["refused"]);
  });

  test(`an Ask card for ${kind.name} reads no review in a read-only session`, async ({ page, request }, testInfo) => {
    const ask = await askCardPage(page, request, testInfo, { conv: `0011223344556${i}b2`, info: { changes: "off", form: "" }, proposal });
    const card = await ask.send();
    await expect(card).toHaveAttribute("data-phase", "ended");
    await expect(card.locator(".ask-prepare-summary")).toHaveText("Changes are off, so nothing can be changed here. Choose Read-only to see how to turn them on.");
    await expect(card.locator('[data-ask-card="access"]')).toHaveText("Read-only");
    expect(ask.posts.length).toBe(0);
    expect(ask.outcomes).toEqual([]);
  });
}

test("Ask cards for a schedule, away mode, Start at login, a send allowance and a fallback step use their own reviews, and anything else shows no card", async ({ page, request }, testInfo) => {
  const conv = "fedcba9876543210";
  const exchanges = [];
  const card = (kind, action, family, title, prepareBody, confirmBody, extra = {}) => ({
    kind,
    action,
    target: "example",
    title,
    summary: "Not changed yet · review and confirm on this device.",
    preparePath: `api/v2/${family}/prepare`,
    confirmPath: `api/v2/${family}/confirm`,
    prepareBody,
    confirmBody,
    ...extra,
  });
  const schedule = card("schedule", "disable", "schedules", "Disable the schedule Nightly triage", { action: "disable", id: "sch-nightly" }, { action: "disable", id: "sch-nightly" }, { id: "sch-nightly" });
  const answers = [
    schedule,
    card("away", "end", "away", "End away mode", { action: "end" }, { action: "end" }),
    card("settings", "set_menu_start_at_login", "settings", "Stop starting the menu at login", { action: "set_menu_start_at_login", enabled: false }, { action: "set_menu_start_at_login" }, { enabled: false }),
    card("loop", "set_send_allowance", "routes", "Lower the send allowance for example-api to 40", { action: "set_send_allowance", loop: "k-api", allowance: 40, lowerOnly: true }, { action: "set_send_allowance", loop: "k-api" }, { key: "k-api", allowance: 40, requiresAllowChanges: true }),
    card("loop", "step_off", "routes", "Turn off the step Codex gpt-5-codex for example-api", { action: "off", loop: "k-api", rank: 2, model: "gpt-5-codex" }, { action: "off", loop: "k-api" }, { key: "k-api", requiresAllowChanges: true }),
    card("loop", "step_on", "routes", "Turn on the step Codex gpt-5-codex for example-api", { action: "on", loop: "k-api", rank: 2, model: "gpt-5-codex" }, { action: "on", loop: "k-api" }, { key: "k-api", requiresAllowChanges: true }),
    card("settings", "set_menu_start_at_login", "settings", "Start the menu at login", { action: "set_menu_start_at_login", enabled: true }, { action: "set_menu_start_at_login" }, { enabled: true }),
    card("loop", "step_off", "loops/k-api", "Turn off the step Codex gpt-5-codex for example-api", { action: "off", loop: "k-api", rank: 2, model: "gpt-5-codex" }, { action: "off", loop: "k-api" }, { key: "k-api" }),
    card("loop", "step_remove", "routes", "Remove the step Codex gpt-5-codex for example-api", { action: "remove", loop: "k-api", rank: 2, model: "gpt-5-codex" }, { action: "remove", loop: "k-api" }, { key: "k-api" }),
    card("schedule", "enable", "schedules", "Enable the schedule Nightly triage", { action: "enable", id: "sch-nightly" }, { action: "enable", id: "sch-nightly" }),
    card("away", "start", "away", "Go away", { action: "start" }, { action: "start" }),
    card("schedule", "disable", "loops/k-api", "Disable the schedule Nightly triage", { action: "pause" }, { action: "pause" }),
    { ...schedule, preparePath: "api/v2/schedules/add/prepare" },
    { ...schedule, confirmPath: "api/v2/routes/confirm" },
    card("work", "start_lane", "schedules", "Start a lane", {}, {}),
  ];
  const posts = [];
  await page.route(/\/api\/v2\/$/, (route) =>
    route.fulfill({ json: { schemaVersion: 2, changes: "all", person: true, presence: false, form: "form-session-1", ask: { state: "ready", route: "Haiku 5.5 · Example B" } } }),
  );
  await page.route(/\/api\/v2\/ask\/settings$/, (route) =>
    route.fulfill({
      json: {
        config: { version: 1, routes: [{ account: "acct-b", model: "claude-haiku-5-5", effort: "low" }], caps: { toolCalls: 8, seconds: 120, perDay: 60 }, retention: { days: 30, conversations: 500, dontKeep: false } },
        choices: [{ account: "acct-b", label: "Example B", provider: "claude-code", supported: true, models: ["claude-haiku-5-5"] }],
        status: {},
      },
    }),
  );
  await page.route(/\/api\/v2\/(schedules|away|settings|routes)\/(prepare|confirm)$/, (route) => {
    const url = new URL(route.request().url());
    const [family, step] = url.pathname.split("/").slice(-2);
    posts.push({ family, step, body: route.request().postDataJSON(), form: route.request().headers()["x-keepgoing-form"] });
    if (step === "prepare") {
      return route.fulfill({
        json: { schemaVersion: 2, preview: { action: "example", key: family, title: `Review of ${family}`, lines: [[{ t: `The ${family} review line.` }]], confirm: "Confirm", form: `form-${family}`, expiresAt: new Date(Date.now() + 120000).toISOString() } },
      });
    }
    return route.fulfill({ json: { schemaVersion: 2, result: { outcome: "done", text: `Done in ${family}.` } } });
  });
  await page.route(/\/api\/v2\/ask$/, (route) => {
    if (route.request().method() !== "POST") return route.fulfill({ json: { state: "ready", byAccount: [], today: exchanges.length, perDay: 60 } });
    const id = `ex-${exchanges.length + 1}`;
    exchanges.push({
      id,
      question: route.request().postDataJSON().question,
      outcome: "answered",
      routeIndex: 0,
      route: { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" },
      answer: { parts: [{ t: `Answer ${exchanges.length + 1}.` }], sources: [], prepare: answers[exchanges.length] },
    });
    return route.fulfill({ status: 202, json: { conversation: conv, exchange: id } });
  });
  await page.route(new RegExp(`/api/v2/ask/${conv}/events$`), (route) =>
    route.fulfill({ headers: { "Content-Type": "text/event-stream" }, body: `event: conversation\ndata: ${JSON.stringify({ id: conv, exchanges })}\n\n` }),
  );
  await page.route(new RegExp(`/api/v2/ask/${conv}/outcome$`), (route) => route.fulfill({ json: { exchange: route.request().postDataJSON().exchange, prepared: { outcome: route.request().postDataJSON().outcome, at: "2026-12-07T09:01:00Z" } } }));
  await page.route(new RegExp(`/api/v2/ask/${conv}$`), (route) => route.fulfill({ json: { id: conv, exchanges } }));

  await open(page, request);
  if (isPhone(testInfo)) {
    await page.locator(".nav-more").click();
    await page.locator(".side-nav a.nav-ask").click();
  }
  await expect(page.locator("#ask-input")).toBeEnabled();
  const send = async (n) => {
    await page.locator("#ask-input").fill(`Question ${n}`);
    await page.locator("#ask-send").click();
    await expect(page.locator(`[data-exchange="ex-${n}"] .ask-a`)).toContainText(`Answer ${n}.`);
  };
  const families = ["schedules", "away", "settings", "routes", "routes", "routes"];
  for (const [i, family] of families.entries()) {
    const n = i + 1;
    await send(n);
    const shown = page.locator(`[data-ask-proposal="ex-${n}"]`);
    await expect(shown).toHaveAttribute("data-phase", "review");
    await expect(shown).toContainText(`The ${family} review line.`);
    await shown.locator('[data-ask-card="confirm"]').click();
    await expect(shown).toHaveAttribute("data-confirmed", "true");
    await expect(shown.locator(".ask-prepare-summary")).toHaveText(`Done in ${family}.`);
    expect(posts.slice(-2)).toEqual([
      { family, step: "prepare", body: answers[i].prepareBody, form: "form-session-1" },
      { family, step: "confirm", body: answers[i].confirmBody, form: `form-${family}` },
    ]);
  }
  await noViolations(page);
  for (let n = families.length + 1; n <= answers.length; n += 1) {
    await send(n);
    await expect(page.locator(`[data-ask-proposal="ex-${n}"]`)).toHaveCount(0);
  }
  expect(posts.length).toBe(families.length * 2);
});

test("An Ask card for several loops pauses only the loops still ticked, and reads the review again when a tick changes", async ({ page, request }, testInfo) => {
  const conv = "0123456789fedcba";
  const exchanges = [];
  const loops = [
    { key: "k-api", name: "example-api" },
    { key: "k-docs", name: "example-docs" },
    { key: "k-site", name: "example-site" },
  ];
  const several = (list, extra = {}) => ({
    kind: "loops",
    action: "pause",
    loops: list,
    target: `${list.length} loops`,
    title: `Pause ${list.length} loops`,
    summary: "Not paused yet · review and confirm on this device.",
    preparePath: "api/v2/loops/all/prepare",
    confirmPath: "api/v2/loops/all/confirm",
    prepareBody: { action: "pause", only: list.map((l) => l.key) },
    confirmBody: { action: "pause" },
    ...extra,
  });
  const answers = [
    several(loops),
    several(loops),
    several(loops.slice(0, 1)),
    several(loops, { prepareBody: { action: "pause", only: ["k-api", "k-docs"] } }),
    several(loops, { prepareBody: { action: "pause" } }),
    several(loops, { action: "stop", prepareBody: { action: "stop", only: loops.map((l) => l.key) }, confirmBody: { action: "stop" } }),
    several(loops, { preparePath: "api/v2/loops/k-api/prepare" }),
    several([loops[0], loops[0]]),
    several([loops[0], { key: "k-docs", name: "" }]),
    { ...several(loops), kind: "loop", key: "k-api", loops: undefined, prepareBody: { action: "pause" } },
  ];
  const posts = [];
  await page.route(/\/api\/v2\/$/, (route) =>
    route.fulfill({ json: { schemaVersion: 2, changes: "all", person: true, presence: false, form: "form-session-1", ask: { state: "ready", route: "Haiku 5.5 · Example B" } } }),
  );
  await page.route(/\/api\/v2\/ask\/settings$/, (route) =>
    route.fulfill({
      json: {
        config: { version: 1, routes: [{ account: "acct-b", model: "claude-haiku-5-5", effort: "low" }], caps: { toolCalls: 8, seconds: 120, perDay: 60 }, retention: { days: 30, conversations: 500, dontKeep: false } },
        choices: [{ account: "acct-b", label: "Example B", provider: "claude-code", supported: true, models: ["claude-haiku-5-5"] }],
        status: {},
      },
    }),
  );
  await page.route(/\/api\/v2\/loops\/[^/]+\/(prepare|confirm)$/, (route) => {
    const [target, step] = new URL(route.request().url()).pathname.split("/").slice(-2);
    const body = route.request().postDataJSON();
    posts.push({ target, step, body, form: route.request().headers()["x-keepgoing-form"] });
    if (step === "prepare") {
      const names = loops.filter((l) => body.only.includes(l.key)).map((l) => l.name);
      return route.fulfill({
        json: {
          schemaVersion: 2,
          preview: {
            action: "pause",
            key: "all",
            title: `Pause ${names.length} ${names.length === 1 ? "loop" : "loops"}?`,
            lines: names.map((name) => [{ t: `${name} will be paused.` }]),
            confirm: `Pause ${names.length} ${names.length === 1 ? "Loop" : "Loops"}`,
            form: `form-review-${posts.length}`,
            expiresAt: new Date(Date.now() + 120000).toISOString(),
          },
        },
      });
    }
    return route.fulfill({ json: { schemaVersion: 2, result: { outcome: "done", text: "Paused the loops the review showed." } } });
  });
  await page.route(/\/api\/v2\/ask$/, (route) => {
    if (route.request().method() !== "POST") return route.fulfill({ json: { state: "ready", byAccount: [], today: exchanges.length, perDay: 60 } });
    const id = `ex-${exchanges.length + 1}`;
    exchanges.push({
      id,
      question: route.request().postDataJSON().question,
      outcome: "answered",
      routeIndex: 0,
      route: { account: "acct-b", label: "Example B", provider: "claude-code", model: "claude-haiku-5-5", effort: "low" },
      answer: { parts: [{ t: `Answer ${exchanges.length + 1}.` }], sources: [], prepare: answers[exchanges.length] },
    });
    return route.fulfill({ status: 202, json: { conversation: conv, exchange: id } });
  });
  await page.route(new RegExp(`/api/v2/ask/${conv}/events$`), (route) =>
    route.fulfill({ headers: { "Content-Type": "text/event-stream" }, body: `event: conversation\ndata: ${JSON.stringify({ id: conv, exchanges })}\n\n` }),
  );
  await page.route(new RegExp(`/api/v2/ask/${conv}/outcome$`), (route) => route.fulfill({ json: { exchange: route.request().postDataJSON().exchange, prepared: { outcome: route.request().postDataJSON().outcome, at: "2026-12-07T09:01:00Z" } } }));
  await page.route(new RegExp(`/api/v2/ask/${conv}$`), (route) => route.fulfill({ json: { id: conv, exchanges } }));

  await open(page, request);
  if (isPhone(testInfo)) {
    await page.locator(".nav-more").click();
    await page.locator(".side-nav a.nav-ask").click();
  }
  await expect(page.locator("#ask-input")).toBeEnabled();
  const send = async (n) => {
    await page.locator("#ask-input").fill(`Question ${n}`);
    await page.locator("#ask-send").click();
    await expect(page.locator(`[data-exchange="ex-${n}"] .ask-a`)).toContainText(`Answer ${n}.`);
  };

  await send(1);
  const first = page.locator('[data-ask-proposal="ex-1"]');
  await expect(first).toHaveAttribute("data-phase", "review");
  await expect(first.locator(".ask-prepare-title")).toHaveText("Pause 3 loops?");
  await expect(first.getByRole("group", { name: "Loops to pause" }).getByRole("checkbox")).toHaveCount(3);
  for (const l of loops) await expect(first.getByRole("checkbox", { name: l.name })).toBeChecked();
  expect(posts).toEqual([{ target: "all", step: "prepare", body: { action: "pause", only: ["k-api", "k-docs", "k-site"] }, form: "form-session-1" }]);
  await first.getByRole("checkbox", { name: "example-docs" }).uncheck();
  await expect(first.locator(".ask-prepare-title")).toHaveText("Pause 2 loops?");
  await expect(first).toHaveAttribute("data-phase", "review");
  await expect(first.getByRole("checkbox", { name: "example-docs" })).toBeFocused();
  await expect(first.getByRole("checkbox", { name: "example-docs" })).not.toBeChecked();
  await expect(first.locator(".ask-prepare-lines")).not.toContainText("example-docs");
  await expect(first.locator(".ask-prepare-lines")).toContainText("example-site will be paused.");
  expect(posts[1]).toEqual({ target: "all", step: "prepare", body: { action: "pause", only: ["k-api", "k-site"] }, form: "form-session-1" });
  await noViolations(page);
  await first.locator('[data-ask-card="confirm"]').click();
  await expect(first).toHaveAttribute("data-confirmed", "true");
  await expect(first.locator(".ask-prepare-summary")).toHaveText("Paused the loops the review showed.");
  await expect(first.getByRole("checkbox")).toHaveCount(0);
  expect(posts.length).toBe(3);
  expect(posts[2]).toEqual({ target: "all", step: "confirm", body: { action: "pause" }, form: "form-review-2" });

  await send(2);
  const second = page.locator('[data-ask-proposal="ex-2"]');
  await expect(second).toHaveAttribute("data-phase", "review");
  for (const l of loops) {
    await second.getByRole("checkbox", { name: l.name }).uncheck();
  }
  await expect(second).toHaveAttribute("data-phase", "idle");
  await expect(second.locator(".ask-prepare-summary")).toHaveText("Tick at least one loop to pause. Nothing changed.");
  await expect(second.locator('[data-ask-card="review"]')).toBeDisabled();
  await expect(second.locator('[data-ask-card="confirm"]')).toHaveCount(0);
  const before = posts.length;
  await second.getByRole("checkbox", { name: "example-site" }).check();
  await expect(second.locator(".ask-prepare-title")).toHaveText("Pause 1 of 3 loops");
  await expect(second.locator('[data-ask-card="review"]')).toBeEnabled();
  expect(posts.length).toBe(before);
  await second.locator('[data-ask-card="review"]').click();
  await expect(second).toHaveAttribute("data-phase", "review");
  await expect(second.locator(".ask-prepare-title")).toHaveText("Pause 1 loop?");
  expect(posts.at(-1)).toEqual({ target: "all", step: "prepare", body: { action: "pause", only: ["k-site"] }, form: "form-session-1" });
  await second.locator('[data-ask-card="cancel"]').click();
  await expect(second).toHaveAttribute("data-phase", "ended");
  await noViolations(page);
  const sent = posts.length;
  expect(posts.filter((p) => p.step === "confirm").length).toBe(1);

  for (let n = 3; n <= answers.length; n += 1) {
    await send(n);
    await expect(page.locator(`[data-ask-proposal="ex-${n}"]`)).toHaveCount(0);
  }
  expect(posts.length).toBe(sent);
});

for (const scheme of ["light", "dark"]) {
  test(`work new lane form prepares, surfaces stronger-route warning, and confirms in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "work");
    const openBtn = page.locator("[data-work-new-open]");
    await expect(openBtn).toBeVisible();
    await openBtn.click();

    const dialog = page.locator("#work-new-dialog");
    await expect(dialog).toBeVisible();
    await expect(page.locator("#work-new-brief")).toBeFocused();
    await expect(page.locator("#work-new-more")).not.toHaveAttribute("open", "");
    await noViolations(page);

    await page.locator("#work-new-parent").selectOption("k-paused");
    await page.locator("#work-new-brief").fill("Check held refusal.");
    await expect(page.locator("#work-new-branch")).toHaveValue("lane/check-held-refusal");
    await page.locator("#work-new-prepare").click();
    await expect(page.locator("#work-new-parent-error")).toContainText("paused");
    await expect(page.locator("#work-new-parent")).toHaveAttribute("aria-invalid", "true");
    await expect(page.locator("#work-new-brief")).toHaveValue("Check held refusal.");

    await page.locator("#work-new-parent").selectOption("k-api");
    await expect(page.locator("#work-new-lead")).toContainText("Example API · Coordinator (Claude Code) hands to a helper conversation");
    await expect(page.locator("#work-new-parent option[value=k-api]")).toHaveText("Example API · Coordinator (Claude Code) · Supervising");
    await expect(page.locator("#work-new-repo-pick")).toHaveValue("/workspace/example-api");
    await expect(page.locator("#work-new-repo-hint")).toHaveText("/workspace/example-api · on main");
    await expect(page.locator("#work-new-base-pick")).toHaveValue("origin/main");
    await page.locator("#work-new-repo-pick").selectOption("/workspace/example-api-site");
    await expect(page.locator("#work-new-base-pick")).toHaveValue("origin/trunk");
    await page.locator("#work-new-repo-pick").selectOption("/workspace/example-api");

    await page.locator("#work-new-branch").fill("has space");
    await page.locator("#work-new-brief").fill("Polish the API docs and run go test.");
    await expect(page.locator("#work-new-branch")).toHaveValue("has space");
    await page.locator("#work-new-prepare").click();
    await expect(page.locator("#work-new-branch-error")).toContainText("such as lane/fix-docs-links");
    await expect(page.locator("#work-new-branch")).toHaveAttribute("aria-invalid", "true");
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-work-new-field-error`);
    await shootPart(page.locator("#work-new-dialog"), testInfo, `${scheme}-work-new-field-error`);

    await page.locator("#work-new-branch").fill("cb/docs-polish");
    await page.locator("#work-new-more summary").click();
    await page.locator("#work-new-id").fill("docs-polish");
    await page.locator("#work-new-prepare").click();

    await expect(page.locator("#work-new-review")).toBeVisible();
    await expect(page.locator("#work-new-review-title")).toHaveText("Start lane docs-polish under Example API · Coordinator?");
    await expect(page.locator("#work-new-stronger")).toBeHidden();
    await expect(page.locator("#work-new-confirm")).toBeEnabled();
    await noViolations(page);
    await page.locator("#work-new-confirm").click();

    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toHaveText("Started lane docs-polish under Example API · Coordinator.");
    await expect(page.locator('tr.lane[data-lane="docs-polish"]')).toBeVisible();

    await openBtn.click();
    await page.locator("#work-new-parent").selectOption("k-docs");
    await expect(page.locator("#work-new-repo-pick")).toHaveValue("/workspace/example-docs");
    await page.locator("#work-new-brief").fill("Audit docs architecture on a stronger model.");
    await page.locator("#work-new-branch").fill("cb/opus-review");
    await page.locator("#work-new-more summary").click();
    await page.locator("#work-new-id").fill("opus-review");
    await page.locator("#work-new-route-mode").selectOption("custom");
    await page.locator("#work-new-route-custom").fill("claude-opus-high");
    await page.locator("#work-new-prepare").click();

    await expect(page.locator("#work-new-review")).toBeVisible();
    const stronger = page.locator("#work-new-stronger");
    await expect(stronger).toBeVisible();
    await expect(stronger).toContainText("stronger model");
    const confirmBtn = page.locator("#work-new-confirm");
    await expect(confirmBtn).toHaveText("Confirm stronger route on this device");
    await expect(confirmBtn).toBeDisabled();
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-work-new-stronger-review`);

    await page.locator("#work-new-stronger-confirm").check();
    await expect(confirmBtn).toBeEnabled();
    await confirmBtn.click();

    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toHaveText("Started lane opus-review under example-docs.");
    await expect(page.locator('tr.lane[data-lane="opus-review"]')).toBeVisible();
  });

  test(`work new lane confirms after typing only a task brief in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "work?loop=k-api");
    const detail = page.getByRole("dialog", { name: "Example API · Coordinator" });
    if (await detail.isVisible()) await page.keyboard.press("Escape");
    await page.locator("[data-work-new-open]").click();
    const dialog = page.locator("#work-new-dialog");
    await expect(dialog).toBeVisible();
    await expect(page.locator("#work-new-parent")).toHaveValue("k-api");
    await expect(page.locator("#work-new-repo-pick")).toHaveValue("/workspace/example-api");
    await page.locator("#work-new-brief").fill("Fix the broken links in the docs index.");
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-work-new-dialog`);
    await shootPart(page.locator("#work-new-dialog"), testInfo, `${scheme}-work-new-dialog`);
    await page.locator("#work-new-prepare").click();
    await expect(page.locator("#work-new-review")).toBeVisible();
    await expect(page.locator("#work-new-review-facts")).toContainText("lane/fix-the-broken-links-in ← origin/main");
    await page.locator("#work-new-confirm").click();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toHaveText("Started lane lane-fix-the-broken-links-in under Example API · Coordinator.");
    await expect(page.locator('tr.lane[data-lane="lane-fix-the-broken-links-in"]')).toBeVisible();
  });

  test(`work new lane sends a typed path when Another path is chosen in ${scheme}`, async ({ page, request }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "work?loop=k-api");
    const detail = page.getByRole("dialog", { name: "Example API · Coordinator" });
    if (await detail.isVisible()) await page.keyboard.press("Escape");
    await page.locator("[data-work-new-open]").click();
    await expect(page.locator("#work-new-dialog")).toBeVisible();
    await page.locator("#work-new-repo-pick").selectOption({ label: "Another path…" });
    const typed = page.locator("#work-new-repo");
    await expect(typed).toBeVisible();
    await typed.fill("/workspace/typed-repository");
    await page.locator("#work-new-base").fill("origin/release");
    await page.locator("#work-new-brief").fill("Fix the broken links in the docs index.");
    const prepare = page.waitForRequest((req) => req.url().endsWith("/work/new/prepare") && req.method() === "POST");
    await page.locator("#work-new-prepare").click();
    const body = (await prepare).postDataJSON();
    expect(body).toMatchObject({ repo: "/workspace/typed-repository", base: "origin/release" });
  });
}

async function openLaneForPrepare(page, request) {
  const bodies = [];
  await page.route("**/work/new/prepare", (route) => {
    bodies.push(route.request().postDataJSON());
    return route.fulfill({ json: { schemaVersion: 2, result: { outcome: "refused", text: "Captured request " + bodies.length } } });
  });
  await open(page, request, "work?loop=k-api");
  const detail = page.getByRole("dialog", { name: "Example API · Coordinator" });
  if (await detail.isVisible()) await page.keyboard.press("Escape");
  await page.locator("[data-work-new-open]").click();
  await page.locator("#work-new-brief").fill("Check the docs index.");
  return bodies;
}

test("work new lane preserves typed paths and refs without joining lines", async ({ page, request }) => {
  const bodies = await openLaneForPrepare(page, request);
  await page.locator("#work-new-repo-pick").selectOption({ label: "Another path…" });
  const repo = page.locator("#work-new-repo");
  const base = page.locator("#work-new-base");
  await repo.fill("/workspace/example-\napi");
  await page.locator("#work-new-prepare").click();
  await expect(page.locator("#work-new-repo-error")).toContainText("one line");
  await expect(repo).toBeFocused();
  await repo.fill("/workspace/example-api ");
  await base.fill("origin/ma\nin");
  await page.locator("#work-new-prepare").click();
  await expect(page.locator("#work-new-base-error")).toContainText("one line");
  await expect(base).toBeFocused();
  expect(bodies).toHaveLength(0);

  await base.fill("origin/release\u00a0");
  await base.press("Enter");
  await expect(page.locator("#work-new-error")).toHaveText("Captured request 1");
  expect(bodies[0]).toMatchObject({ repo: "/workspace/example-api ", base: "origin/release\u00a0" });
  await repo.fill("/workspace/example-api\u00a0");
  await base.fill("\u2003topic");
  await repo.press("Enter");
  await expect(page.locator("#work-new-error")).toHaveText("Captured request 2");
  expect(bodies[1]).toMatchObject({ repo: "/workspace/example-api\u00a0", base: "\u2003topic" });
});

test("work new lane needs an explicit ref without a matching default", async ({ page, request }) => {
  const path = "/workspace/example-api";
  const unreadable = "The branch named by origin/HEAD could not be matched to a local ref.";
  const exact = "origin/release\u00a0";
  const repositories = [
    { path, name: "example-api", defaultBase: "", bases: [], unreadable },
    { path: "/workspace/site", name: "site", defaultBase: "", bases: ["origin/main", exact] },
    { path: "/workspace/docs", name: "docs", defaultBase: exact, bases: ["origin/release", exact] },
  ];
  await page.route(/\/work\/new\/options\?parent=k-api$/, (route) =>
    route.fulfill({ json: { schemaVersion: 2, parent: "k-api", repositories } }),
  );
  const bodies = await openLaneForPrepare(page, request);
  const repo = page.locator("#work-new-repo-pick");
  const pick = page.locator("#work-new-base-pick");
  const base = page.locator("#work-new-base");
  const prepare = page.locator("#work-new-prepare");
  await expect(page.locator("#work-new-repo-hint")).toContainText(unreadable);
  await expect(base).toHaveValue("");
  await prepare.click();
  await expect(page.locator("#work-new-base-error")).toContainText("Choose or type");
  await expect(base).toBeFocused();
  expect(bodies).toHaveLength(0);
  await base.fill("origin/main");
  await prepare.click();
  await expect(page.locator("#work-new-error")).toHaveText("Captured request 1");
  expect(bodies[0]).toMatchObject({ repo: path, base: "origin/main" });

  await repo.selectOption("/workspace/site");
  await expect(base).toHaveValue("");
  await prepare.click();
  await expect(page.locator("#work-new-base-error")).toContainText("Choose or type");
  expect(bodies).toHaveLength(1);
  await pick.selectOption(exact);
  await prepare.click();
  await expect(page.locator("#work-new-error")).toHaveText("Captured request 2");
  expect(bodies[1]).toMatchObject({ repo: "/workspace/site", base: exact });

  await repo.selectOption("/workspace/docs");
  await expect(pick).toHaveValue(exact);
  await pick.selectOption("origin/release");
  await prepare.click();
  await expect(page.locator("#work-new-error")).toHaveText("Captured request 3");
  expect(bodies[2]).toMatchObject({ repo: "/workspace/docs", base: "origin/release" });
  await pick.selectOption({ label: "Another branch or ref…" });
  await base.fill("\u00a0");
  await prepare.click();
  await expect(page.locator("#work-new-error")).toHaveText("Captured request 4");
  expect(bodies[3]).toMatchObject({ repo: "/workspace/docs", base: "\u00a0" });

  await repo.selectOption({ label: "Another path…" });
  await page.locator("#work-new-repo").fill(path);
  await prepare.click();
  await expect(page.locator("#work-new-base-error")).toContainText("Choose or type");
  expect(bodies).toHaveLength(4);
});

for (const outcome of ["failure", "success"]) {
  test("work new lane keeps a typed ref across a delayed options " + outcome, async ({ page, request }) => {
    const path = "/workspace/example-docs";
    const ref = "origin/release\u00a0";
    const repositories = [
      { path: "/workspace/other", name: "other", defaultBase: "origin/main", bases: ["origin/main"] },
      { path, name: "example-docs", defaultBase: "main", bases: ["main", ref] },
    ];
    let release;
    const ready = new Promise((resolve) => { release = resolve; });
    await page.route(/\/work\/new\/options\?parent=k-docs$/, async (route) => {
      await ready;
      return route.fulfill(outcome === "success"
        ? { json: { schemaVersion: 2, parent: "k-docs", repositories } }
        : { status: 503, body: "Options unavailable" });
    });
    const bodies = await openLaneForPrepare(page, request);
    const repo = page.locator("#work-new-repo");
    const base = page.locator("#work-new-base");
    const prepare = page.locator("#work-new-prepare");
    try {
      await page.locator("#work-new-parent").selectOption("k-docs");
      await repo.fill(path);
      await base.fill(ref);
      await expect(prepare).toBeDisabled();
      await base.press("Enter");
    } finally {
      release();
    }
    await expect(prepare).toBeEnabled();
    await expect(repo).toBeVisible();
    await expect(repo).toHaveValue(path);
    await expect(base).toBeVisible();
    await expect(base).toHaveValue(ref);
    expect(bodies).toHaveLength(0);
    await prepare.click();
    await expect(page.locator("#work-new-error")).toHaveText("Captured request 1");
    expect(bodies[0]).toMatchObject({ parent: "k-docs", repo: path, base: ref });
    if (outcome === "failure") {
      await base.fill("");
      await prepare.click();
      await expect(page.locator("#work-new-error")).toHaveText("Captured request 2");
      expect(bodies[1]).not.toHaveProperty("base");
    } else {
      await page.locator("#work-new-repo-pick").selectOption(path);
      await expect(page.locator("#work-new-base-pick")).toHaveValue("main");
    }
  });
}

test("work new lane requires a ref for an alternate spelling without rewriting it", async ({ page, request }) => {
  const path = "/workspace/example-api";
  const valid = "/workspace/site";
  const repositories = [
    { path, name: "example-api", defaultBase: "origin/main", bases: [], unreadable: "Its branches could not be read with git." },
    { path: valid, name: "site", defaultBase: "origin/trunk", bases: ["origin/trunk"] },
  ];
  await page.route(/\/work\/new\/options\?parent=k-api$/, (route) =>
    route.fulfill({ json: { schemaVersion: 2, parent: "k-api", repositories } }),
  );
  const bodies = await openLaneForPrepare(page, request);
  await page.locator("#work-new-repo-pick").selectOption({ label: "Another path…" });
  const repo = page.locator("#work-new-repo");
  const base = page.locator("#work-new-base");
  const prepare = page.locator("#work-new-prepare");
  for (const typed of [path, path + "/./", path + "/"]) {
    await repo.fill(typed);
    await prepare.click();
    await expect(page.locator("#work-new-base-error")).toContainText("Choose or type");
    await expect(base).toBeFocused();
    await expect(repo).toHaveValue(typed);
    expect(bodies).toHaveLength(0);
  }
  await base.fill("origin/main");
  await prepare.click();
  await expect(page.locator("#work-new-error")).toHaveText("Captured request 1");
  expect(bodies[0]).toMatchObject({ repo: path + "/", base: "origin/main" });
  await repo.fill(valid);
  await base.fill("");
  await prepare.click();
  await expect(page.locator("#work-new-error")).toHaveText("Captured request 2");
  expect(bodies[1].repo).toBe(valid);
  expect(bodies[1]).not.toHaveProperty("base");
});

test("work new lane button is hidden in non-person local sessions", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/person?value=false");
  await page.goto(studio + "work");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-work-new-open]")).toBeHidden();
  await expect(page.locator("[data-work-coord-open]")).toBeHidden();
});

test("work lane streams transcript, expands tool and raw drawers, and avoids duplicate seqs", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api&lane=docs-page");
  const section = page.locator("[data-work-transcript]");
  await expect(section).toBeVisible();
  await expect(section.locator("[data-wt-live]")).toHaveText("live");

  await expect(section.locator(".wt-user")).toContainText("Write the fictional docs page for example-app.");
  await expect(section.locator(".wt-assistant")).toContainText(
    "Reading the existing docs layout and checking navigation links.",
  );

  const tool = section.locator("details.wt-tool").first();
  await expect(tool).not.toHaveAttribute("open", "");
  await expect(tool.locator("summary")).toContainText("read docs/index.md");
  await tool.locator("summary").click();
  await expect(tool).toHaveAttribute("open", "");
  await expect(tool).toContainText("Read 48 lines from docs/index.md");
  await expect(tool.locator("pre").first()).toContainText('"path":"docs/index.md"');

  const raw = section.locator("details.wt-raw").first();
  await expect(raw).not.toHaveAttribute("open", "");
  await expect(raw.locator("summary")).toContainText("Raw fallback");
  await raw.locator("summary").click();
  await expect(raw).toHaveAttribute("open", "");
  await expect(raw.locator("pre")).toContainText("vendor.trace");

  await request.post("/fixture/work-event?loop=k-api&lane=docs-page", {
    data: { kind: "message.assistant", text: "Streamed update from live SSE." },
  });
  await expect(section.locator(".wt-assistant", { hasText: "Streamed update from live SSE." })).toHaveCount(1);

  const seqs = await section.locator("[data-wt-log] > li[data-seq]").evaluateAll((els) =>
    els.map((el) => el.dataset.seq),
  );
  expect(new Set(seqs).size).toBe(seqs.length);
});

test("work lane transcript renders untrusted payloads as text with zero XSS", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api&lane=docs-page");
  const payload = '<img src=x onerror="window.__workXss=1"><script>window.__workXss=2</script>';
  await request.post("/fixture/work-event?loop=k-api&lane=docs-page", {
    data: { kind: "message.assistant", text: payload },
  });
  await request.post("/fixture/work-event?loop=k-api&lane=docs-page", {
    data: { kind: "tool.call", toolCallId: "tc-xss", toolName: "shell", summary: payload, payload },
  });
  await request.post("/fixture/work-event?loop=k-api&lane=docs-page", {
    data: { kind: "raw.fallback", reason: payload, raw: payload },
  });
  await request.post("/fixture/work-event?loop=k-api&lane=docs-page", {
    data: { kind: "permission.requested", requestId: "perm-xss", summary: payload, risk: "elevated" },
  });

  const section = page.locator("[data-work-transcript]");
  await expect(section.locator('[data-wt-pending-card="perm-xss"] .wt-pending-summary')).toHaveText(payload);
  await expect(section.locator(".wt-assistant", { hasText: payload })).toHaveCount(1);
  await expect(section.locator("script, img")).toHaveCount(0);
  expect(await page.evaluate(() => window.__workXss)).toBeUndefined();
});

test("work lane approve, deny, reply, queue and interrupt go through prepare and confirm", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api&lane=docs-page");
  const section = page.locator("[data-work-transcript]");
  const permCard = section.locator('[data-wt-pending-card="perm-1"]');
  await expect(permCard).toBeVisible();
  await expect(permCard).toContainText("Elevated risk");

  await permCard.locator('input[type="radio"][value="allow_session"]').check();
  await permCard.getByRole("button", { name: "Approve…" }).click();
  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(dialog.locator(".review-elevated")).toContainText("Elevated risk");
  await expect(dialog.locator("#review-lines")).toContainText("Option: allow_session");
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toHaveText("Recorded approve.");
  await expect(permCard).toHaveCount(0);
  await expect(section.locator(".wt-status", { hasText: "Approved · allow_session · local" })).toBeVisible();

  const qCard = section.locator('[data-wt-pending-card="q-1"]');
  await expect(qCard).toBeVisible();
  await qCard.getByRole("button", { name: "Deny…" }).click();
  await expect(dialog).toBeVisible();
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(qCard).toHaveCount(0);

  await section.locator("[data-wt-input]").fill("Focus on the CLI examples next.");
  await section.getByRole("button", { name: "Reply…" }).click();
  await expect(dialog).toBeVisible();
  await expect(dialog.locator("#review-lines")).toContainText("Focus on the CLI examples next.");
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(section.locator("[data-wt-input]")).toHaveValue("");
  await expect(section.locator(".wt-user", { hasText: "Focus on the CLI examples next." })).toBeVisible();

  await section.locator("[data-wt-input]").fill("Then verify links.");
  await section.getByRole("button", { name: "Queue…" }).click();
  await expect(dialog).toBeVisible();
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(section.locator(".wt-user", { hasText: "Then verify links." })).toBeVisible();

  await section.getByRole("button", { name: "Interrupt…" }).click();
  await expect(dialog).toBeVisible();
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(section.locator(".wt-status", { hasText: "Turn ended · interrupted" })).toBeVisible();

  await request.post("/fixture/person?value=false");
  await section.locator("[data-wt-input]").fill("Should be refused.");
  await section.getByRole("button", { name: "Reply…" }).click();
  await expect(dialog.locator("#review-result")).toContainText("person");
  await expect(dialog.locator("#review-confirm")).toBeHidden();
  await dialog.locator("#review-cancel").click();
});

test("work lane remote Tailscale passkey step-up requires assertion for approve and not interrupt", async ({ page, request }) => {
  await page.addInitScript(() => {
    window.__passkeyCalls = 0;
    window.__passkeyShouldFail = false;
    const enc = (str) => new TextEncoder().encode(str).buffer;
    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: {
        get: async () => {
          window.__passkeyCalls += 1;
          if (window.__passkeyShouldFail) {
            throw new Error("Passkey verification was cancelled.");
          }
          return {
            id: "pk-fixture-1",
            rawId: enc("pk-fixture-1"),
            type: "public-key",
            response: {
              clientDataJSON: enc('{"type":"webauthn.get"}'),
              authenticatorData: enc("authdata"),
              signature: enc("sig"),
            },
          };
        },
      },
    });
  });

  await request.post("/fixture/reset");
  await request.post("/fixture/changes?value=remote");
  await page.goto(studio + "work?loop=k-api&lane=docs-page");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-mode-chip]:visible").first()).toHaveText("Remote");

  const section = page.locator("[data-work-transcript]");
  const permCard = section.locator('[data-wt-pending-card="perm-1"]');
  const dialog = page.locator("#review");

  await page.evaluate(() => {
    window.__passkeyShouldFail = true;
  });
  await permCard.getByRole("button", { name: "Approve…" }).click();
  await expect(dialog).toBeVisible();
  await expect(dialog.locator("#review-lines")).toContainText("fresh passkey verification is required");
  await expect(dialog.locator("#review-confirm")).toHaveText("Confirm with passkey");
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-result")).toContainText("Nothing was changed.");
  await expect(permCard).toBeVisible();

  await page.evaluate(() => {
    window.__passkeyShouldFail = false;
    const get = navigator.credentials.get;
    navigator.credentials.get = async () => {
      await new Promise((resolve) => (window.__passkeyTouch = resolve));
      return get();
    };
  });
  await page.setViewportSize({ width: 390, height: 260 });
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-confirm")).toHaveText("Confirm with passkey");
  await dialog.locator("#review-body").evaluate((b) => b.scrollTo(0, 0));
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-result")).toHaveText("Waiting for your passkey…");
  expect(await dialog.locator("#review-body").evaluate((b) => b.scrollHeight - b.clientHeight)).toBeGreaterThan(20);
  await expect.poll(() => shownInReview(page, "#review-result")).toBe(true);
  await page.evaluate(() => window.__passkeyTouch());
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toHaveText("Recorded approve.");
  await expect(permCard).toHaveCount(0);
  expect(await page.evaluate(() => window.__passkeyCalls)).toBe(2);

  await section.getByRole("button", { name: "Interrupt…" }).click();
  await expect(dialog).toBeVisible();
  await expect(dialog.locator("#review-confirm")).toHaveText("Interrupt");
  await dialog.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  expect(await page.evaluate(() => window.__passkeyCalls)).toBe(2);
});

for (const scheme of ["light", "dark"]) {
  test(`work lane transcript has zero axe violations and zero horizontal overflow in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const sizes = isPhone(testInfo)
      ? [{ width: 390, height: 844 }, { width: 320, height: 568 }]
      : [{ width: 1440, height: 900 }, { width: 1280, height: 800 }];

    for (const size of sizes) {
      await page.setViewportSize(size);
      await open(page, request, "work?loop=k-api&lane=docs-page");
      await expect(page.locator('[data-wt-pending-card="perm-1"]')).toBeVisible();
      await noViolations(page);
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(overflow).toBe(false);
    }

    await page.setViewportSize(sizes[0]);
    await page.locator('[data-wt-pending-card="perm-1"]').getByRole("button", { name: "Approve…" }).click();
    await expect(page.locator("#review-confirm")).toBeEnabled();
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-work-lane-chat`);
  });
}


for (const scheme of ["light", "dark"]) {
  test(`work lane diff, PR checks and quota header render cleanly with zero overflow or axe violations in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const sizes = isPhone(testInfo)
      ? [{ width: 390, height: 844 }]
      : [{ width: 1440, height: 900 }, { width: 1280, height: 800 }];

    for (const size of sizes) {
      await page.setViewportSize(size);
      await open(page, request, "work?loop=k-api&lane=docs-page");
      const header = page.locator("[data-work-header]");
      await expect(header).toBeVisible();
      await expect(header).toContainText("Claude Code");
      await expect(header).toContainText("claude-a");
      await expect(header).toContainText("claude-sonnet-5-5 (high)");
      await expect(header).toContainText("5h 64%");
      await expect(header).toContainText("15% reserve · ok");

      const diffTab = page.locator('[role="tab"][data-wt-tab="diff"]');
      await diffTab.click();
      await expect(diffTab).toHaveAttribute("aria-selected", "true");
      const diffPanel = page.locator("[data-work-diff]");
      await expect(diffPanel).toBeVisible();
      await expect(diffPanel.locator("[data-wd-git]")).toContainText("cb/docs-page");
      await expect(diffPanel.locator("[data-wd-git]")).toContainText("origin/main");
      await expect(diffPanel.locator("[data-wd-git]")).toContainText("2 ahead · 0 behind");
      await expect(diffPanel.locator("[data-wd-git]")).toContainText("dirty · 1 staged, 1 unstaged");
      await expect(diffPanel.locator("[data-wd-pr] a")).toHaveText("example-org/example-app#42");
      await expect(diffPanel.locator("[data-wd-pr] a")).toHaveAttribute(
        "href",
        "https://github.com/example-org/example-app/pull/42",
      );
      await expect(diffPanel.locator("[data-wd-pr]")).toContainText("9/9 passed");
      await expect(diffPanel.locator(".wd-file-row")).toHaveCount(3);
      await expect(diffPanel.locator(".wd-file-row").nth(0)).toContainText("docs/index.md");
      await expect(diffPanel.locator(".wd-file-row").nth(0)).toContainText("+2 -1");
      await expect(diffPanel.locator(".wd-file-row").nth(2)).toContainText("binary");
      await expect(diffPanel.locator("[data-wd-diff]")).toContainText("+See the updated quickstart");
      await expect(diffPanel.locator("[data-wd-truncated]")).toBeHidden();
      await expect(diffPanel.locator("textarea, input, [contenteditable]")).toHaveCount(0);

      await noViolations(page);
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(overflow).toBe(false);
    }

    await page.setViewportSize(sizes[0]);
    await shoot(page, testInfo, `${scheme}-work-lane-diff`);
  });
}

test("work lane diff shows truncated notice and prevents XSS on untrusted diff output", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api&lane=usage-reading");
  await page.locator('[role="tab"][data-wt-tab="diff"]').click();
  const diffPanel = page.locator("[data-work-diff]");
  await expect(diffPanel.locator("[data-wd-truncated]")).toBeVisible();
  await expect(diffPanel.locator("[data-wd-truncated]")).toContainText("Diff truncated");

  const payload = '<img src=x onerror="window.__diffXss=1"><script>window.__diffXss=2</script>';
  await request.post("/fixture/work-diff?loop=k-api&lane=usage-reading", {
    data: {
      branch: payload,
      base: "origin/main",
      baseResolved: true,
      ahead: 1,
      behind: 0,
      dirty: false,
      files: [{ path: payload, status: "modified", additions: 1, deletions: 0 }],
      diff: `@@ -1 +1 @@\n+${payload}\n`,
      diffBytes: payload.length + 14,
      diffLines: 2,
      truncated: true,
      pr: {
        status: "open",
        repo: payload,
        number: 99,
        url: "javascript:alert(1)",
        prState: "OPEN",
      },
    },
  });

  await diffPanel.locator("[data-wd-refresh]").click();
  await expect(diffPanel.locator("[data-wd-diff]")).toContainText(payload);
  await expect(diffPanel.locator(".wd-file-path").first()).toHaveText(payload);
  await expect(diffPanel.locator("[data-wd-pr] a")).toHaveCount(0);
  await expect(diffPanel.locator("script, img")).toHaveCount(0);
  expect(await page.evaluate(() => window.__diffXss)).toBeUndefined();
});

for (const scheme of ["light", "dark"]) {
  test(`accounts ghost Refresh sends no modal, canReauth gates Re-auth, and Re-auth modal shows Copy link in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "accounts");

    const claudeRow = page.locator('tr[data-account="claude-a"]');
    const codexRow = page.locator('tr[data-account="codex-a"]');
    const antigravityRow = page.locator('tr[data-account="antigravity-a"]');

    await expect(page.locator('[data-account-action="refresh_quota"]')).toHaveCount(0);
    await expect(claudeRow.locator("td.read-cell [data-account-refresh]")).toBeVisible();
    await expect(claudeRow.locator('[data-account-action="reauth"]')).toHaveCount(0);
    await expect(antigravityRow.locator('[data-account-action="reauth"]')).toHaveCount(0);
    await expect(codexRow.locator("td.read-cell [data-account-refresh]")).toBeVisible();
    await expect(codexRow.locator('[data-account-action="reauth"]')).toBeVisible();
    await expect(codexRow.locator(".refresh-warn")).toContainText("Login expired.");

    const dialog = page.locator("#review");
    await claudeRow.locator("td.read-cell [data-account-refresh]").click();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toHaveText("Refreshed usage reading for claude-a.");
    await page.evaluate(() => window.scrollTo(0, 0));
    await noViolations(page);

    await codexRow.locator('[data-account-action="reauth"]').click();
    await expect(dialog).toBeVisible();
    await expect(dialog.locator("#review-summary")).toBeVisible();
    await expect(dialog.locator("#review-summary")).toContainText("Start isolated sign-in for codex-a");
    const details = dialog.locator("#review-details");
    await expect(details).toBeVisible();
    await expect(details).not.toHaveAttribute("open", "");
    await details.locator("summary").click();
    await expect(details).toHaveAttribute("open", "");
    await noViolations(page);
    await dialog.locator("#review-confirm").click();

    const reauthBox = dialog.locator("#review-reauth");
    await expect(reauthBox).toBeVisible();
    await expect(reauthBox).toContainText("waiting");
    await expect(reauthBox.locator("[data-reauth-copy]")).toBeVisible();
    await expect(reauthBox.locator("a.open-link")).toHaveAttribute(
      "href",
      new RegExp("^https://auth\\.example\\.com/sign-in/"),
    );
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-accounts-reauth`);

    await reauthBox.locator("[data-reauth-cancel]").click();
    await expect(reauthBox).toContainText("cancelled");
    await expect(dialog.locator("#review-result")).toContainText("Cancelled provider sign-in for codex-a.");
    await dialog.locator("#review-cancel").click();
    await expect(dialog).toBeHidden();
  });
}

test("a finished re-auth closes the dialog by itself and the pending dialog offers Close", async ({ page, request }) => {
  await open(page, request, "accounts");
  const codexRow = page.locator('tr[data-account="codex-a"]');
  const dialog = page.locator("#review");
  await codexRow.locator('[data-account-action="reauth"]').click();
  await expect(dialog).toBeVisible();
  const confirmed = page.waitForResponse((r) => r.url().includes("accounts/confirm"));
  await dialog.locator("#review-confirm").click();
  const reply = await (await confirmed).json();
  const reauthBox = dialog.locator("#review-reauth");
  await expect(reauthBox).toContainText("browser profile");
  await expect(dialog.locator("#review-cancel")).toHaveText("Close");
  const done = await request.post(`/fixture/reauth-complete?attempt=${encodeURIComponent(reply.connect.id)}`);
  expect(done.ok()).toBeTruthy();
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toContainText("Signed in.");
  await expect(dialog.locator("#review-cancel")).toHaveText("Cancel");
});

async function startCodexReauth(page, request) {
  await open(page, request, "accounts");
  const dialog = page.locator("#review");
  await page.locator('tr[data-account="codex-a"] [data-account-action="reauth"]').click();
  await expect(dialog).toBeVisible();
  const confirmed = page.waitForResponse((r) => r.url().includes("accounts/confirm"));
  await dialog.locator("#review-confirm").click();
  const reply = await (await confirmed).json();
  await expect(dialog.locator("#review-reauth")).toContainText("browser profile");
  return { dialog, attempt: reply.connect.id };
}

test("a failed re-auth says why in plain words and that nothing was added", async ({ page, request }) => {
  const { dialog, attempt } = await startCodexReauth(page, request);
  const failed = await request.post(`/fixture/reauth-fail?attempt=${encodeURIComponent(attempt)}&reason=sign_in_address_rejected`);
  expect(failed.ok()).toBeTruthy();
  const box = dialog.locator("#review-reauth");
  await expect(box).toContainText("failed");
  await expect(box).toContainText("did not come from the provider's sign-in");
  await expect(box).not.toContainText("sign_in_address_rejected");
  await expect(box.locator("a.open-link")).toHaveCount(0);
  await expect(dialog.locator("#review-result")).toContainText("Nothing was added to Looptender.");
  await dialog.locator("#review-cancel").click();
  await expect(dialog).toBeHidden();
});

for (const how of ["Close", "Escape"]) {
  test(`${how} during a re-auth cancels the sign-in`, async ({ page, request }) => {
    const { dialog } = await startCodexReauth(page, request);
    const cancelled = page.waitForRequest((r) => r.url().includes("accounts/reauth/cancel"));
    if (how === "Close") {
      await dialog.locator("#review-cancel").click();
    } else {
      await page.keyboard.press("Escape");
    }
    await cancelled;
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toContainText("Sign-in cancelled.");
  });
}

test("accounts refresh and re-auth actions are hidden in non-person, controls-only, and remote sessions", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/person?value=false");
  await page.goto(studio + "accounts");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator(".ghost-refresh").first()).toBeHidden();
  await expect(page.locator(".account-actions").first()).toBeHidden();

  await request.post("/fixture/reset");
  await request.post("/fixture/changes?value=controls");
  await page.goto(studio + "accounts");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator(".ghost-refresh").first()).toBeHidden();
  await expect(page.locator(".account-actions").first()).toBeHidden();

  await request.post("/fixture/reset");
  await request.post("/fixture/changes?value=remote");
  await page.goto(studio + "accounts");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator(".ghost-refresh").first()).toBeHidden();
  await expect(page.locator(".account-actions").first()).toBeHidden();
});

for (const scheme of ["light", "dark"]) {
  test(`accounts connect flow previews caveat, completes sign-in and adds row in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "accounts");

    const connectBtn = page.locator("[data-account-connect]");
    await expect(connectBtn).toBeVisible();
    await expect(connectBtn).toHaveText("Connect account…");
    await connectBtn.click();

    const dialog = page.locator("#review");
    await expect(dialog).toBeVisible();
    await expect(dialog.locator("#review-connect")).toBeVisible();
    await expect(dialog.locator("#review-confirm")).toHaveText("Review…");
    await noViolations(page);

    await dialog.locator("#review-connect-provider").selectOption("codex");
    await dialog.locator("#review-connect-label").fill("work-codex");
    await dialog.locator("#review-confirm").click();

    await expect(dialog.locator("#review-connect")).toBeHidden();
    await expect(dialog.locator("#review-title")).toHaveText("Connect work-codex?");
    await expect(dialog.locator("#review-lines [data-caveat]")).toContainText("already have a Codex account");
    await expect(dialog.locator("#review-confirm")).toHaveText("Start sign-in");
    await noViolations(page);

    const confirmed = page.waitForResponse((r) => r.url().includes("accounts/confirm"));
    await dialog.locator("#review-confirm").click();
    const reply = await (await confirmed).json();
    const reauthBox = dialog.locator("#review-reauth");
    await expect(reauthBox).toBeVisible();
    await expect(reauthBox).toContainText("waiting");
    await expect(reauthBox.locator("[data-reauth-copy]")).toBeVisible();
    await expect(reauthBox.locator("a.open-link")).toHaveAttribute(
      "href",
      new RegExp("^https://auth\\.example\\.com/connect/"),
    );
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-accounts-connect`);

    const done = await request.post(`/fixture/connect-complete?attempt=${encodeURIComponent(reply.connect.id)}`);
    expect(done.ok()).toBeTruthy();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toContainText("Signed in.");
    await expect(page.locator('tr[data-account="work-codex"]')).toBeVisible();
    await noViolations(page);
  });
}

test("accounts connect keeps overlong labels intact and reviews exactly 120 UTF-8 bytes", async ({ page, request }) => {
  await open(page, request, "accounts");
  const prepares = [];
  page.on("request", (req) => {
    if (req.method() === "POST" && req.url().endsWith("/api/v2/accounts/prepare")) prepares.push(req.postDataJSON());
  });
  const confirms = confirmsOf(page, "connect_another_account");
  await page.locator("[data-account-connect]").click();
  const dialog = page.locator("#review");
  await dialog.locator("#review-connect-provider").selectOption("codex");
  const label = dialog.locator("#review-connect-label");
  await expect(dialog.locator("#review-connect-hint")).toContainText("120 UTF-8 bytes");
  const exact = "ก".repeat(40);
  for (const value of ["a".repeat(121), exact + "a"]) {
    await label.fill("");
    await page.keyboard.insertText(value);
    await expect(label).toHaveValue(value);
    await dialog.locator("#review-confirm").click();
    await expect(dialog.locator("#review-result")).toContainText("120 UTF-8 bytes");
    await expect(label).toBeFocused();
    await expect(label).toHaveValue(value);
    expect(prepares).toHaveLength(0);
  }
  await label.fill(exact);
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-title")).toHaveText(`Connect ${exact}?`);
  await expect(dialog.locator("#review-confirm")).toHaveText("Start sign-in");
  await dialog.locator("#review-cancel").click();
  await expect(dialog).toBeHidden();
  expect(prepares).toEqual([{ action: "connect_another_account", provider: "codex", label: exact }]);
  expect(confirms).toHaveLength(0);
});

test("accounts connect waiting sign-in can be cancelled via button or Escape", async ({ page, request }) => {
  await open(page, request, "accounts");
  const dialog = page.locator("#review");

  await page.locator("[data-account-connect]").click();
  await dialog.locator("#review-connect-provider").selectOption("claude-code");
  await dialog.locator("#review-connect-label").fill("cancel-claude");
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-confirm")).toHaveText("Start sign-in");
  await dialog.locator("#review-confirm").click();
  const box = dialog.locator("#review-reauth");
  await expect(box).toContainText("waiting");

  const cancelBtnReq = page.waitForRequest((r) => r.url().includes("accounts/connect/cancel"));
  await box.locator("[data-reauth-cancel]").click();
  await cancelBtnReq;
  await expect(box).toContainText("cancelled");
  await dialog.locator("#review-cancel").click();
  await expect(dialog).toBeHidden();

  await page.locator("[data-account-connect]").click();
  await dialog.locator("#review-connect-provider").selectOption("codex");
  await dialog.locator("#review-connect-label").fill("escape-codex");
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-confirm")).toHaveText("Start sign-in");
  await dialog.locator("#review-confirm").click();
  await expect(box).toContainText("waiting");

  const escReq = page.waitForRequest((r) => r.url().includes("accounts/connect/cancel"));
  await page.keyboard.press("Escape");
  await escReq;
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toContainText("Sign-in cancelled.");
});

test("accounts connect works in empty accounts state and hides when unavailable or restricted", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/accounts-empty");
  await page.goto(studio + "accounts");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator(".calm-line")).toContainText("No accounts yet.");
  await expect(page.locator("[data-account-connect]")).toBeVisible();
  await page.locator("[data-account-connect]").click();
  const dialog = page.locator("#review");
  await dialog.locator("#review-connect-provider").selectOption("codex");
  await dialog.locator("#review-connect-label").fill("first-codex");
  await dialog.locator("#review-confirm").click();
  await expect(dialog.locator("#review-title")).toHaveText("Connect first-codex?");
  await expect(dialog.locator("#review-lines [data-caveat]")).toHaveCount(0);
  await dialog.locator("#review-cancel").click();

  await request.post("/fixture/connect-providers?value=");
  await page.goto(studio + "accounts");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-account-connect]")).toHaveCount(0);

  for (const setup of [
    "/fixture/person?value=false",
    "/fixture/changes?value=controls",
    "/fixture/changes?value=off",
    "/fixture/changes?value=remote",
  ]) {
    await request.post("/fixture/reset");
    await request.post(setup);
    await page.goto(studio + "accounts");
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await expect(page.locator("[data-account-connect]")).toBeHidden();
  }
});

for (const scheme of ["light", "dark"]) {
  test(`S5 loop detail renders limits, freshness, assignments, repository, Archive/Unarchive and bulk Pause/Stop all in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "?loop=k-api");

    const detail = page.locator(".loop-detail");
    await expect(detail).toBeVisible();
    await expect(detail.locator("[data-loop-limits]")).toContainText("Send allowance");
    await expect(detail.locator("[data-loop-freshness]")).toContainText("Current build");
    await expect(detail.locator("[data-loop-assignments]")).toContainText("2 direct lanes acknowledged.");
    await expect(detail.locator("[data-loop-repository]")).toContainText("~/work/example-app");
    await expect(detail.locator("[data-loop-repository] a.open-link")).toHaveAttribute(
      "href",
      "https://github.com/example-org/example-app",
    );
    await expect(detail.locator(".ld-ignore-btn")).toHaveText("Archive…");
    await noViolations(page);

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
    );
    expect(overflow).toBe(false);

    await detail.locator(".ld-ignore-btn").click();
    const dialog = page.locator("#review");
    await expect(dialog).toBeVisible();
    await dialog.locator("#review-confirm").click();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toHaveText("Archived Example API · Coordinator.");
    await expect(detail.locator("[data-loop-ignored]")).toHaveText("Archived");
    await expect(detail.locator(".ld-ignore-btn")).toHaveText("Unarchive…");

    await detail.locator(".ld-ignore-btn").click();
    await expect(dialog).toBeVisible();
    await dialog.locator("#review-confirm").click();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toHaveText("Unarchived Example API · Coordinator.");

    await detail.locator("[data-close]").click();
    await expect(detail).toBeHidden();

    const bulk = page.locator(".bulk-actions");
    await expect(bulk.locator('[data-action="pause"][data-key="all"]')).toBeVisible();
    await expect(bulk.locator('[data-action="stop"][data-key="all"]')).toBeVisible();
    await bulk.locator('[data-action="pause"][data-key="all"]').click();
    await expect(dialog).toBeVisible();
    await expect(dialog.locator("#review-title")).toContainText("Pause all loops");
    await noViolations(page);
    await dialog.locator("#review-confirm").click();
    await expect(dialog.locator("#review-result")).toContainText("2 loops were left out and not paused");
    await expect(dialog).toBeVisible();
    await noViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await shoot(page, testInfo, `${scheme}-overview-s5`);
  });
}

test("S5 archive button is hidden in non-person, controls-only, and remote sessions", async ({ page, request }) => {
  for (const setup of [
    "/fixture/person?value=false",
    "/fixture/changes?value=controls",
    "/fixture/changes?value=remote",
  ]) {
    await request.post("/fixture/reset");
    await request.post(setup);
    await page.goto(studio + "?loop=k-api");
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await expect(page.locator(".loop-detail .ld-ignore-btn")).toBeHidden();
  }
});

test("work lane checkpoint disables mid-turn and completes local prepare/confirm with reserve banner", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api&lane=docs-page");
  const strip = page.locator("[data-wc-strip]");
  await expect(strip).toBeVisible();
  await expect(strip).toHaveAttribute("data-at-boundary", "false");
  await expect(strip.locator("[data-wc-open]")).toBeDisabled();
  await expect(strip.locator("[data-wc-boundary-text]")).toContainText("Resolve it before checkpointing.");
  await expect(page.locator("[data-wc-reserve-banner]")).toBeHidden();

  await open(page, request, "work?loop=k-api&lane=usage-reading");
  const banner = page.locator("[data-wc-reserve-banner]");
  await expect(banner).toBeVisible();
  await expect(banner).toContainText("15% personal reserve");
  await expect(banner.locator("[data-wc-open]")).toBeEnabled();

  await banner.locator("[data-wc-open]").click();
  const dialog = page.locator("#work-checkpoint-dialog");
  await expect(dialog).toBeVisible();
  await dialog.locator("#wc-route-pick").selectOption("route:codex-high-a");
  await dialog.locator("#wc-note").fill('<img src=x onerror="window.__xss=1"> carry over');
  await dialog.locator("#wc-prepare").click();

  await expect(dialog.locator("#wc-review")).toBeVisible();
  await expect(dialog.locator("#wc-review-summary")).toContainText("codex-high-a");
  await expect(dialog.locator("#wc-review-facts")).toContainText("codex-high-a · gpt-5.3-codex (high) · account codex-a");
  await expect(dialog.locator("#wc-review-facts")).toContainText("chk-");
  await expect(dialog.locator("#wc-review-facts")).toContainText("cb/usage-reading ← origin/main");
  await expect(dialog.locator("#wc-review-facts")).toContainText("example-app (MEMORY.md)");
  await expect(dialog.locator("#wc-review-lines")).toContainText('<img src=x onerror="window.__xss=1"> carry over');
  await expect(dialog.locator("#wc-review-lines img")).toHaveCount(0);
  expect(await page.evaluate(() => Boolean(window.__xss))).toBe(false);

  await dialog.locator("#wc-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toContainText("Recorded checkpoint chk-");
  await expect(page.locator("[data-wc-boundary-text]")).toContainText("Last checkpoint chk-");

  await banner.locator("[data-wc-reserve-dismiss]").click();
  await expect(banner).toBeHidden();
});

test("work lane checkpoint enforces remote passkey step-up with X-Looptender-Form", async ({ page, request }) => {
  await page.addInitScript(() => {
    window.__chkPasskeyCalls = 0;
    window.__chkPasskeyFail = false;
    const enc = (str) => new TextEncoder().encode(str).buffer;
    Object.defineProperty(navigator, "credentials", {
      configurable: true,
      value: {
        get: async () => {
          window.__chkPasskeyCalls += 1;
          if (window.__chkPasskeyFail) {
            throw new Error("Passkey verification was cancelled.");
          }
          return {
            id: "pk-chk-1",
            rawId: enc("pk-chk-1"),
            type: "public-key",
            response: {
              clientDataJSON: enc('{"type":"webauthn.get"}'),
              authenticatorData: enc("authdata"),
              signature: enc("sig"),
            },
          };
        },
      },
    });
  });

  await request.post("/fixture/reset");
  await request.post("/fixture/headless-routes");
  await request.post("/fixture/changes?value=remote");
  await page.goto(studio + "work?loop=k-api&lane=usage-reading");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-mode-chip]:visible").first()).toHaveText("Remote");

  const seenHeaders = [];
  page.on("request", (req) => {
    if (req.url().includes("/checkpoint/")) {
      seenHeaders.push({
        url: req.url(),
        remoteForm: req.headers()["x-looptender-form"] || "",
        localForm: req.headers()["x-keepgoing-form"] || "",
      });
    }
  });

  await page.locator("[data-wc-strip] [data-wc-open]").click();
  const dialog = page.locator("#work-checkpoint-dialog");
  await expect(dialog).toBeVisible();
  await dialog.locator("#wc-route").fill("claude-opus-headless");
  await dialog.locator("#wc-spawn").check();
  await dialog.locator("#wc-prepare").click();

  await expect(dialog.locator("#wc-review")).toBeVisible();
  await expect(dialog.locator("#wc-review-passkey")).toBeVisible();
  await expect(dialog.locator("#wc-confirm")).toHaveText("Confirm with passkey");
  await expect(dialog.locator("#wc-stronger")).toBeVisible();
  await expect(dialog.locator("#wc-confirm")).toBeDisabled();
  expect(await page.evaluate(() => window.__chkPasskeyCalls)).toBe(0);
  await dialog.locator("#wc-stronger-confirm").check();

  await page.evaluate(() => {
    window.__chkPasskeyFail = true;
  });
  await dialog.locator("#wc-confirm").click();
  await expect(dialog.locator("#wc-review-result")).toContainText("Nothing was changed.");
  await expect(dialog.locator("#wc-confirm")).toHaveText("Review again");

  await page.evaluate(() => {
    window.__chkPasskeyFail = false;
  });
  await dialog.locator("#wc-confirm").click();
  await expect(dialog.locator("#wc-confirm")).toHaveText("Confirm with passkey");
  await expect(dialog.locator("#wc-stronger-confirm")).not.toBeChecked();
  await expect(dialog.locator("#wc-confirm")).toBeDisabled();
  await dialog.locator("#wc-stronger-confirm").check();
  await dialog.locator("#wc-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toContainText("started successor lane");
  expect(await page.evaluate(() => window.__chkPasskeyCalls)).toBe(2);
  expect(seenHeaders.length).toBeGreaterThanOrEqual(2);
  for (const h of seenHeaders) {
    expect(h.remoteForm).not.toBe("");
    expect(h.localForm).toBe("");
  }
});

async function reviewHandoff(page, request, route) {
  await open(page, request, "work?loop=k-api&lane=usage-reading");
  await request.post("/fixture/headless-routes");
  const sent = [];
  page.on("request", (req) => {
    if (req.url().endsWith("/checkpoint/confirm")) sent.push(req.postDataJSON());
  });
  await page.locator("[data-wc-strip] [data-wc-open]").click();
  const dialog = page.locator("#work-checkpoint-dialog");
  await dialog.locator("#wc-route-pick").selectOption(`route:${route}`);
  await dialog.locator("#wc-spawn").check();
  await dialog.locator("#wc-prepare").click();
  await expect(dialog.locator("#wc-review")).toBeVisible();
  return {
    dialog,
    sent,
    warning: dialog.locator("#wc-stronger"),
    check: dialog.getByRole("checkbox", { name: "I confirm starting this lane on a stronger route than its coordinator." }),
    confirm: dialog.locator("#wc-confirm"),
  };
}

for (const scheme of ["light", "dark"]) {
  test(`a handoff to a stronger route waits for its tick in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const { dialog, sent, warning, check, confirm } = await reviewHandoff(page, request, "claude-opus-headless");
    await expect(warning).toContainText("Selected lane route (claude-opus-5-5 (high)) uses higher effort than the parent loop (claude-opus-5-5).");
    await expect(check).not.toBeChecked();
    await expect(confirm).toBeDisabled();
    await noViolations(page);
    expect(await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
    await warning.scrollIntoViewIfNeeded();
    await shootView(page, testInfo, `${scheme}-work-checkpoint-stronger`);

    await check.check();
    await expect(confirm).toBeEnabled();
    await check.uncheck();
    await expect(confirm).toBeDisabled();
    await check.check();

    await dialog.locator("#wc-back").click();
    await dialog.locator("#wc-prepare").click();
    await expect(dialog.locator("#wc-review")).toBeVisible();
    await expect(check).not.toBeChecked();
    await expect(confirm).toBeDisabled();
    expect(sent).toEqual([]);

    await check.check();
    await confirm.click();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toContainText("started successor lane");
    expect(sent).toEqual([{ form: expect.any(String), confirmStrongerRoute: true }]);
  });
}

test("a handoff that is not stronger does not ask and sends no confirmation", async ({ page, request }) => {
  const { dialog, sent, warning, confirm } = await reviewHandoff(page, request, "claude-sonnet-headless");
  await expect(warning).toBeHidden();
  await expect(confirm).toBeEnabled();
  await confirm.click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toContainText("started successor lane");
  expect(sent).toEqual([{ form: expect.any(String) }]);
});

test("a refused stronger handoff starts nothing and its next review is unticked", async ({ page, request }) => {
  const { dialog, warning, check, confirm } = await reviewHandoff(page, request, "claude-opus-headless");
  await page.route("**/checkpoint/confirm", async (route) => {
    const { confirmStrongerRoute, ...body } = route.request().postDataJSON();
    await route.continue({ postData: JSON.stringify(body) });
  }, { times: 1 });
  await check.check();
  await confirm.click();
  await expect(dialog.locator("#wc-review-result")).toContainText("Review again; nothing was started.");
  await expect(confirm).toHaveText("Review again");
  await expect(check).toBeDisabled();
  await confirm.click();
  await expect(confirm).toHaveText("Confirm checkpoint");
  await expect(warning).toBeVisible();
  await expect(check).toBeEnabled();
  await expect(check).not.toBeChecked();
  await expect(confirm).toBeDisabled();
});

test("a handoff asks on the next review when the parent's route became weaker", async ({ page, request }) => {
  const { dialog, sent, warning, check, confirm } = await reviewHandoff(page, request, "claude-sonnet-headless");
  await expect(warning).toBeHidden();
  await request.post("/fixture/parent-model?key=k-api&value=claude-haiku-5-5");
  await confirm.click();
  await expect(dialog.locator("#wc-review-result")).toContainText("route changed since this review");
  await expect(confirm).toHaveText("Review again");
  await confirm.click();
  await expect(warning).toContainText("stronger model");
  await expect(check).not.toBeChecked();
  await expect(confirm).toBeDisabled();
  await check.check();
  await confirm.click();
  await expect(dialog).toBeHidden();
  expect(sent).toEqual([{ form: expect.any(String) }, { form: expect.any(String), confirmStrongerRoute: true }]);
});

test("the stronger-route tick cannot reopen a confirmation that is on its way", async ({ page, request }) => {
  const { dialog, sent, check, confirm } = await reviewHandoff(page, request, "claude-opus-headless");
  let release;
  const held = new Promise((resolve) => { release = resolve; });
  await page.route("**/checkpoint/confirm", async (route) => {
    await held;
    await route.continue();
  });
  await check.check();
  await confirm.click();
  await expect(check).toBeDisabled();
  await expect(confirm).toBeDisabled();
  release();
  await expect(dialog).toBeHidden();
  expect(sent).toHaveLength(1);
});

for (const scheme of ["light", "dark"]) {
  test(`work lane checkpoint banner and modal have zero axe violations and zero horizontal overflow in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const sizes = isPhone(testInfo)
      ? [{ width: 390, height: 844 }]
      : [{ width: 1440, height: 900 }, { width: 1280, height: 800 }];

    for (const size of sizes) {
      await page.setViewportSize(size);
      await open(page, request, "work?loop=k-api&lane=usage-reading");
      await expect(page.locator("[data-wc-reserve-banner]")).toBeVisible();
      await expect(page.locator("[data-wc-strip]")).toBeVisible();
      await noViolations(page);
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(overflow).toBe(false);
    }

    await page.setViewportSize(sizes[0]);
    await page.locator("[data-wc-strip] [data-wc-open]").click();
    const dialog = page.locator("#work-checkpoint-dialog");
    await expect(dialog).toBeVisible();
    await noViolations(page);
    await dialog.locator("#wc-route-pick").selectOption("route:codex-high-a");
    await dialog.locator("#wc-prepare").click();
    await expect(dialog.locator("#wc-review")).toBeVisible();
    await noViolations(page);
    await shoot(page, testInfo, `${scheme}-work-checkpoint-review`);
  });
}

for (const scheme of ["light", "dark"]) {
  test(`memory index is multi-column, due badge matches rendered items, and long record detail scrolls cleanly in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const sizes = isPhone(testInfo)
      ? [{ width: 390, height: 844 }]
      : [{ width: 1440, height: 900 }, { width: 1280, height: 800 }];

    for (const size of sizes) {
      await page.setViewportSize(size);
      await open(page, request, "memory?record=shared-owner-rules-record");

      const dueItems = await page.locator("ul.due-list li.due").count();
      await expect(page.locator("#h-due .count-badge")).toHaveText(String(dueItems));
      await expect(page.locator('[data-badge="due"] [data-badge-count]')).toHaveText("1");

      const layout = await page.evaluate(() => {
        const decisions = document.querySelector(".mem-decisions")?.getBoundingClientRect();
        const index = document.querySelector("ul.index")?.getBoundingClientRect();
        const cards = [...document.querySelectorAll("ul.index .index-item")].slice(0, 3).map((el) => {
          const r = el.getBoundingClientRect();
          return { x: r.x, y: r.y, width: r.width, height: r.height };
        });
        const aside = document.querySelector("aside.mem-r");
        const asideRect = aside?.getBoundingClientRect();
        return {
          decisionsBottom: decisions ? decisions.bottom : 0,
          indexTop: index ? index.top : 0,
          cards,
          asideHeight: asideRect ? asideRect.height : 0,
          asideScrollHeight: aside ? aside.scrollHeight : 0,
          asideClientHeight: aside ? aside.clientHeight : 0,
          asideScrollWidth: aside ? aside.scrollWidth : 0,
          asideClientWidth: aside ? aside.clientWidth : 0,
          docOverflow: document.documentElement.scrollWidth > window.innerWidth,
        };
      });

      expect(layout.docOverflow).toBe(false);
      expect(layout.asideScrollWidth).toBeLessThanOrEqual(layout.asideClientWidth);
      expect(layout.decisionsBottom).toBeLessThanOrEqual(layout.indexTop + 4);
      expect(layout.cards.length).toBeGreaterThanOrEqual(3);

      if (isPhone(testInfo)) {
        expect(layout.cards[1].y).toBeGreaterThanOrEqual(layout.cards[0].y + layout.cards[0].height - 2);
      } else {
        expect(Math.abs(layout.cards[1].y - layout.cards[0].y)).toBeLessThan(4);
        expect(layout.cards[1].x).toBeGreaterThan(layout.cards[0].x);
        expect(layout.asideHeight).toBeLessThanOrEqual(size.height - 40);
        expect(layout.asideScrollHeight).toBeGreaterThan(layout.asideClientHeight);
        const scrolled = await page.evaluate(() => {
          const aside = document.querySelector("aside.mem-r");
          aside.scrollTop = 120;
          return aside.scrollTop;
        });
        expect(scrolled).toBeGreaterThan(0);
      }

      const selectedCard = page.locator('.index-item[data-record="shared-owner-rules-record"]');
      await expect(selectedCard).toHaveClass(/selected/);
      await expect(selectedCard.locator("a.index-card")).toHaveAttribute("aria-current", "true");
      expect(await page.locator("aside.mem-r .claim p").count()).toBeGreaterThanOrEqual(4);
      await noViolations(page);
    }

    await page.setViewportSize(sizes[0]);
    if (!isPhone(testInfo)) {
      await page.evaluate(() => {
        const aside = document.querySelector("aside.mem-r");
        if (aside) aside.scrollTop = 0;
      });
    }
    await shoot(page, testInfo, `${scheme}-memory-long-record`);
  });
}

test("memory cards open in place and preserve list position on return and support popstate", async ({ page, request }, testInfo) => {
  await page.setViewportSize(isPhone(testInfo) ? { width: 390, height: 844 } : { width: 1440, height: 900 });
  await open(page, request, "memory");
  await page.evaluate(() => {
    window.__sameMemoryDoc = true;
  });
  const firstCard = page.locator('.index-item[data-record="shared-owner-rules-record"] a.index-card');
  const secondCard = page.locator('.index-item[data-record="lane-handoff-pointer"] a.index-card');
  await firstCard.scrollIntoViewIfNeeded();
  await page.evaluate(() => {
    if (window.scrollY < 200) window.scrollTo(0, 320);
  });
  const beforeScroll = await page.evaluate(() => window.scrollY);
  expect(beforeScroll).toBeGreaterThan(0);

  await firstCard.click();
  await expect(page).toHaveURL(/memory\?record=shared-owner-rules-record$/);
  await expect(page.locator("aside.mem-r #record-title")).toHaveText("Shared owner rules record");
  await expect(page.locator('.index-item[data-record="shared-owner-rules-record"]')).toHaveClass(/selected/);
  await expect(firstCard).toHaveAttribute("aria-current", "true");

  expect(await page.evaluate(() => window.__sameMemoryDoc)).toBe(true);
  if (isPhone(testInfo)) {
    await expect(page.locator("aside.mem-r #record-title")).toBeInViewport();
    await page.getByRole("button", { name: "Back to list" }).click();
    await expect(firstCard).toBeFocused();
  }
  const afterFirstScroll = await page.evaluate(() => window.scrollY);
  expect(Math.abs(afterFirstScroll - beforeScroll)).toBeLessThanOrEqual(2);

  if (!isPhone(testInfo)) {
    await page.evaluate(() => {
      document.querySelector("aside.mem-r").scrollTop = 120;
    });
  }

  await secondCard.scrollIntoViewIfNeeded();
  const beforeSecondScroll = await page.evaluate(() => window.scrollY);
  expect(beforeSecondScroll).toBeGreaterThan(0);

  await secondCard.click();
  await expect(page).toHaveURL(/memory\?record=lane-handoff-pointer$/);
  await expect(page.locator("aside.mem-r #record-title")).toHaveText("Lane handoff pointer convention");
  await expect(page.locator('.index-item[data-record="lane-handoff-pointer"]')).toHaveClass(/selected/);
  await expect(page.locator('.index-item[data-record="shared-owner-rules-record"]')).not.toHaveClass(/selected/);
  expect(await page.evaluate(() => window.__sameMemoryDoc)).toBe(true);
  expect(await page.evaluate(() => document.querySelector("aside.mem-r").scrollTop)).toBe(0);
  if (isPhone(testInfo)) {
    await expect(page.locator("aside.mem-r #record-title")).toBeInViewport();
    await page.getByRole("button", { name: "Back to list" }).click();
    await expect(secondCard).toBeFocused();
  }
  const afterSecondScroll = await page.evaluate(() => window.scrollY);
  expect(Math.abs(afterSecondScroll - beforeSecondScroll)).toBeLessThanOrEqual(2);

  await page.goBack();
  await expect(page).toHaveURL(/memory\?record=shared-owner-rules-record$/);
  await expect(page.locator("aside.mem-r #record-title")).toHaveText("Shared owner rules record");
  await expect(page.locator('.index-item[data-record="shared-owner-rules-record"]')).toHaveClass(/selected/);
  expect(await page.evaluate(() => window.__sameMemoryDoc)).toBe(true);

  await page.goForward();
  await expect(page).toHaveURL(/memory\?record=lane-handoff-pointer$/);
  await expect(page.locator("aside.mem-r #record-title")).toHaveText("Lane handoff pointer convention");
  await expect(page.locator('.index-item[data-record="lane-handoff-pointer"]')).toHaveClass(/selected/);
  expect(await page.evaluate(() => window.__sameMemoryDoc)).toBe(true);
});

test("schedules lists owned schedules, respects redaction, and enables/disables via review modal", async ({ page, request }) => {
  await open(page, request, "schedules");
  await expect(page.locator("h1")).toHaveText("Schedules");
  await expect(page.locator('[data-schedules-list] .schedule-row')).toHaveCount(4);

  const morning = page.locator('.schedule-row[data-schedule-id="morning-digest"]');
  await expect(morning).toContainText("Morning digest");
  await expect(morning).toContainText("Weekdays 09:00 UTC");
  await expect(morning.getByText("Weekdays 09:00 UTC")).toHaveAttribute("title", "0 9 * * 1-5 (UTC)");
  await expect(morning.getByText("2 runs", { exact: true })).toBeVisible();
  await expect(morning).toContainText("Enabled");
  await expect(morning).toContainText("example-docs");
  await expect(morning).not.toContainText("~/work/example-app");

  const hygiene = page.locator('.schedule-row[data-schedule-id="weekly-hygiene"]');
  await expect(hygiene).toContainText("Held");
  await expect(hygiene).toContainText("Previous occurrence ended with an unknown outcome.");

  const nightly = page.locator('.schedule-row[data-schedule-id="nightly-audit"]');
  await expect(nightly).toContainText("Disabled");
  await nightly.locator('button[data-schedule-action="enable"]').click();

  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("Enable schedule");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("#toast")).toContainText("Enabled schedule");
  await expect(nightly).toContainText("Enabled");
  await expect(nightly.locator('button[data-schedule-action="disable"]')).toBeVisible();

  await morning.locator('button[data-schedule-action="disable"]').click();
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("Disable schedule");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(morning).toContainText("Disabled");
  await expect(morning.locator('button[data-schedule-action="enable"]')).toBeVisible();
});

test("schedules hides write actions in remote, controls-only, and non-person sessions", async ({ page, request }) => {
  for (const setup of [
    "/fixture/changes?value=remote",
    "/fixture/changes?value=controls",
    "/fixture/person?value=false",
  ]) {
    await request.post("/fixture/reset");
    await request.post(setup);
    await page.goto(studio + "schedules");
    await expect(page.locator('[data-schedules-list] .schedule-row')).toHaveCount(4);
    await expect(page.locator("[data-schedule-action]")).toHaveCount(0);
  }
});

test("settings renders host notice, notification toggles, outbound channels, and identifiers preference", async ({ page, request }, testInfo) => {
  await open(page, request);
  await expect(page.locator("[data-host-banner]")).toHaveCount(0);

  await request.post("/fixture/host?level=warning");
  await expect(page.locator("[data-host-banner]")).toBeVisible();
  await expect(page.locator("[data-host-banner]")).toContainText("The computer running Looptender is busy");

  await page.locator('[data-host-banner] a[href="settings"]').click();
  await expect(page).toHaveURL(/settings$/);
  await expect(page.locator("h1")).toHaveText("Settings");
  await expect(page.locator("#h-host")).toHaveText("Device load and disk");
  await expect(page.locator("[data-host-level]")).toHaveText("Warning");
  await shootView(page, testInfo, "settings-device");
  await expect(page.locator("[data-host-facts]")).toContainText("7.2 on 8 cores (0.9 per core)");
  await expect(page.locator("[data-host-facts]").getByText(/18%/)).toHaveCount(1);
  await expect(page.locator("[data-host-facts]")).toContainText("8.4 GB free of 500 GB");
  await expect(page.locator("[data-host-facts]")).not.toContainText(/memory 18% free|pressure/);

  await expect(page.locator("[data-notify-channels]")).toContainText("Telegram");
  await expect(page.locator("[data-notify-channels]")).toContainText("Webhook");
  await expect(page.locator("[data-notify-channels]")).toContainText("example-api");

  const browserRow = page.locator('[data-setting-row="browser"]');
  await expect(browserRow).toContainText("Off");
  await browserRow.locator('[data-settings-action="browser"]').click();
  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("Enable browser notifications");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(browserRow).toContainText("On");

  const quietRow = page.locator('[data-setting-row="quiet"]');
  await quietRow.locator('[data-settings-action="quiet"]').click();
  await expect(dialog).toBeVisible();
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(quietRow).toContainText("On");

  await expect(page.locator("[data-ident-state]")).toHaveText("Withheld");
  const identBtn = page.locator("[data-ident-toggle]");
  await expect(identBtn).toHaveAttribute("aria-checked", "false");
  await identBtn.click();
  await expect(page.locator("[data-ident-state]")).toHaveText("Shown");
  await expect(identBtn).toHaveAttribute("aria-checked", "true");

  await page.goto(studio + "schedules");
  await expect(page.locator('.schedule-row[data-schedule-id="morning-digest"]')).toContainText("~/work/example-app");
});

test("settings always shows Touch ID / password availability, with the reason in view", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await page.goto(studio + "settings");
  const state = page.locator("[data-settings-presence] [data-presence-state]");
  await expect(state).toHaveText("Available");
  await expect(state).toHaveClass(/\bgood\b/);
  const reason = page.locator("[data-settings-presence] [data-presence-reason]");
  await expect(reason).toBeHidden();

  await request.post("/fixture/presence?value=false");
  await page.reload();
  await expect(state).toHaveText("Not available");
  await expect(state).toHaveClass(/\bmuted\b/);
  await expect(reason).toBeVisible();
  await expect(reason).toHaveText("OS user-presence helper is not installed or verified on this device. You can still reject approvals that need it, but not grant them.");

  await request.post("/fixture/changes?value=remote");
  await page.reload();
  await expect(state).toHaveText("Unknown");
  await expect(reason).toContainText("local Studio session");
  await request.post("/fixture/changes?value=all");

  await page.route(/\/api\/v2\/approvals$/, (route) => route.fulfill({ status: 500, body: "" }));
  await page.route(/\/api\/v2\/settings$/, (route) => route.fulfill({ status: 500, body: "" }));
  await page.reload();
  await expect(page.locator("[data-settings-root] .error-line")).toContainText("HTTP 500");
  await expect(state).toHaveText("Unknown");
  await expect(state).toHaveClass(/\bmuted\b/);
  await expect(reason).toContainText("could not be read");

  await page.unroute(/\/api\/v2\/approvals$/);
  await page.route(/\/api\/v2\/approvals$/, (route) => route.abort());
  await page.reload();
  await expect(state).toHaveText("Unknown");
  await request.post("/fixture/reset");
});

test("settings hides write actions and identifiers toggle in remote mode", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/changes?value=remote");
  await page.goto(studio + "settings");
  await expect(page.locator("[data-notify-mode-note]")).toHaveText("Read-only");
  await expect(page.locator("[data-notify-mode-note]")).toHaveAttribute("title", "Read-only in remote Studio sessions.");
  await expect(page.locator("[data-settings-action]")).toHaveCount(0);
  await expect(page.locator("[data-ident-toggle]")).toHaveCount(0);
  await expect(page.locator("[data-ident-state]")).toHaveText("Withheld");
  await expect(page.locator("[data-settings-identifiers]")).toContainText("unavailable in remote Studio sessions");
});

for (const [mode, show] of [["all", false], ["all", true], ["remote", false]]) {
  test(`settings explains transcript access with identifiers ${show ? "shown" : "withheld"} in ${mode} mode`, async ({ page, request }) => {
    await request.post("/fixture/reset");
    const configured = await request.post(`/fixture/changes?value=${mode}`);
    expect(configured.ok()).toBe(true);
    await page.goto(studio + "settings");
    await expect(page.locator("[data-ident-state]")).toHaveText("Withheld");
    await expect(page.locator("[data-ident-toggle]")).toHaveCount(mode === "remote" ? 0 : 1);
    const summary = page.locator("[data-ident-summary]");
    await expect(summary).toBeVisible();
    await expect(summary).toContainText("recorded transcript");
    await expect(summary).toContainText("code changes");
    await expect(summary).toContainText("before you select Diff & PR");
    await expect(summary).not.toContainText("transcripts are never returned");
    if (mode === "all") {
      await expect(summary).toContainText("route and account IDs even with identifiers hidden");
      await expect(summary).not.toContainText(/skill/i);
      const controls = page.locator("[data-ident-controls]");
      const toggle = controls.getByRole("switch", { name: "Show identifiers in this tab" });
      const endpoints = controls.locator("[data-ident-endpoints]");
      const trigger = endpoints.locator("summary");
      const items = endpoints.locator("li");
      await expect(toggle).toBeVisible();
      await expect(trigger).toHaveText("Affected API endpoints");
      await expect(items.first()).toBeHidden();
      await toggle.focus();
      await page.keyboard.press("Tab");
      await expect(trigger).toBeFocused();
      await page.keyboard.press("Enter");
      await expect(items).toHaveText([
        "api/v2/snapshot",
        "api/v2/events",
        "api/v2/skills",
        "api/v2/schedules",
        "api/v2/routes",
        "api/v2/routes/preview",
        "api/v2/approvals",
        "api/v2/away",
      ]);
      for (const item of await items.all()) await expect(item).toBeVisible();
      if (show) {
        await toggle.press("Space");
        await expect(page.locator("[data-ident-state]")).toHaveText("Shown");
        await expect(toggle).toBeFocused();
        await expect(toggle).toHaveAttribute("aria-checked", "true");
        await expect(items.first()).toBeVisible();
      }
      await trigger.press("Enter");
      await expect(items.first()).toBeHidden();
      await expect(summary).toBeVisible();
    } else {
      await expect(page.locator("[data-ident-endpoints]")).toHaveCount(0);
      await expect(page.locator("[data-ident-controls]").getByRole("switch", { includeHidden: true })).toHaveCount(0);
    }
    const diff = page.waitForResponse("**/work/k-api/lanes/docs-page/diff");
    await page.goto(studio + "work?loop=k-api&lane=docs-page");
    const response = await diff;
    expect(response.status()).toBe(200);
    const doc = await response.json();
    expect(doc.diff).toContain("docs/index.md");
    expect(doc.header.accountId).toBeTruthy();
    await expect(page.locator("#wt-tab-transcript")).toHaveAttribute("aria-selected", "true");
    const message = page.locator("[data-work-transcript] .wt-user");
    await expect(message).toBeVisible();
    await expect(message).toContainText("Write the fictional docs page for example-app.");
  });
}

for (const [session, setup] of [["non-person", "person?value=false"], ["read-only", "changes?value=off"]]) {
  test(`settings describes the transcript without promising diff access in a ${session} local session`, async ({ page, request }) => {
    await request.post("/fixture/reset");
    expect((await request.post("/fixture/" + setup)).ok()).toBe(true);
    await page.goto(studio + "settings");
    const summary = page.locator("[data-ident-summary]");
    await expect(summary).toContainText("recorded transcript");
    await expect(summary).not.toContainText("code changes");
    const diff = page.waitForResponse("**/work/k-api/lanes/docs-page/diff");
    await page.goto(studio + "work?loop=k-api&lane=docs-page");
    expect((await diff).status()).toBe(403);
    await expect(page.locator("[data-work-transcript] .wt-user")).toContainText("Write the fictional docs page");
  });
}

for (const late of ["success", "http error", "network error"]) {
  test(`settings keeps the latest identifier choice after a delayed ${late}`, async ({ page, request }) => {
    await request.post("/fixture/reset");
    await page.goto(studio + "settings");
    const toggle = page.locator("[data-ident-toggle]");
    const label = page.locator("[data-ident-state]");
    const endpoints = page.locator("[data-ident-endpoints]");
    const shown = late === "success";
    if (shown) {
      await toggle.click();
      await expect(label).toHaveText("Shown");
    }
    await endpoints.locator("summary").click();
    await page.evaluate(async (late) => {
      const original = window.fetch;
      const response = await original("../api/v2/settings");
      const stale = await response.json();
      stale.identifiers.withheldSummary = "Stale disclosure";
      let first = true;
      window.fetch = async (url, options) => {
        if (!String(url).includes("/api/v2/settings")) return original(url, options);
        if (!first) {
          const current = await original(url, options);
          const doc = await current.json();
          doc.identifiers.withheldSummary = "Current disclosure";
          return new Response(JSON.stringify(doc));
        }
        first = false;
        const delayed = new Promise((resolve, reject) => {
          window.releaseSettings = () => {
            if (late === "network error") reject(new Error("offline"));
            else if (late === "http error") resolve(new Response("", { status: 503 }));
            else resolve(stale);
          };
        });
        if (late === "success") return { ok: true, json: () => delayed };
        return delayed;
      };
    }, late);
    await toggle.focus();
    await page.keyboard.press("Space");
    await expect(toggle).toHaveAttribute("aria-checked", String(!shown));
    await expect(label).toHaveText(shown ? "Withheld" : "Shown");
    await page.keyboard.press("Space");
    const disclosure = page.locator("[data-ident-summary]");
    await expect(disclosure).toHaveText("Current disclosure");
    await page.evaluate(() => window.releaseSettings());
    await expect(toggle).toBeFocused();
    await expect(toggle).toHaveAttribute("aria-checked", String(shown));
    await expect(label).toHaveText(shown ? "Shown" : "Withheld");
    await expect(disclosure).toHaveText("Current disclosure");
    await expect(endpoints).toHaveJSProperty("open", true);
    const next = page.waitForRequest("**/api/v2/schedules*");
    await page.goto(studio + "schedules");
    expect(new URL((await next).url()).searchParams.get("identifiers")).toBe(shown ? "1" : null);
  });
}

for (const method of ["setItem", "removeItem"]) {
  test(`settings shows the stored identifier choice when ${method} fails`, async ({ page, request }) => {
    await request.post("/fixture/reset");
    await page.goto(studio + "settings");
    const toggle = page.locator("[data-ident-toggle]");
    const shown = method === "removeItem";
    if (shown) await toggle.click();
    await expect(toggle).toHaveAttribute("aria-checked", String(shown));
    await page.evaluate((method) => {
      Storage.prototype[method] = () => { throw new Error("storage blocked"); };
    }, method);
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-checked", String(shown));
    await expect(page.locator("[data-ident-state]")).toHaveText(shown ? "Shown" : "Withheld");
    await expect(page.locator("[data-ident-controls] [role=alert]")).toContainText("could not save");
    const next = page.waitForRequest("**/api/v2/schedules*");
    await page.goto(studio + "schedules");
    expect(new URL((await next).url()).searchParams.get("identifiers")).toBe(shown ? "1" : null);
  });
}

for (const outage of ["one read", "activation"]) {
  test(`settings protects an opt-out when storage fails for ${outage}`, async ({ page, request }) => {
    await request.post("/fixture/reset");
    await page.goto(studio + "settings");
    const toggle = page.locator("[data-ident-toggle]");
    const label = page.locator("[data-ident-state]");
    await toggle.press("Space");
    await expect(label).toHaveText("Shown");
    await page.evaluate((outage) => {
      const { getItem, removeItem } = Storage.prototype;
      window.recoverStorage = () => Object.assign(Storage.prototype, { getItem, removeItem });
      Storage.prototype.getItem = function (key) {
        if (key !== "looptender-studio-identifiers") return getItem.call(this, key);
        if (outage === "one read") window.recoverStorage();
        throw new Error("storage unavailable");
      };
      if (outage === "activation") Storage.prototype.removeItem = () => { throw new Error("storage unavailable"); };
    }, outage);
    await toggle.press("Space");
    if (outage === "activation") {
      await expect(label).toHaveText("Unconfirmed");
      await expect(toggle).toHaveAccessibleName("Withhold identifiers");
      await expect(toggle).toBeFocused();
      await expect(page.locator("[data-ident-controls] [role=alert]")).toContainText("could not verify");
      await page.evaluate(() => { window.recoverStorage(); });
      await toggle.press("Space");
    }
    await expect(toggle).toHaveAttribute("aria-checked", "false");
    await expect(label).toHaveText("Withheld");
    const next = page.waitForRequest("**/api/v2/schedules*");
    await page.goto(studio + "schedules");
    expect(new URL((await next).url()).searchParams.has("identifiers")).toBe(false);
  });
}

test("settings lets you reverse the identifier choice after a failed refresh", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await page.goto(studio + "settings");
  const toggle = page.locator("[data-ident-toggle]");
  const endpoints = page.locator("[data-ident-endpoints]");
  await endpoints.locator("summary").click();
  await page.route("**/api/v2/settings?identifiers=1", (route) => route.fulfill({ status: 503 }));
  await toggle.press("Space");
  const error = page.locator("[data-settings-identifiers] [role=alert]");
  await expect(error).toContainText("HTTP 503");
  await expect(toggle).toBeFocused();
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect(endpoints).toHaveJSProperty("open", true);
  await expect(page.locator("[data-settings-notifications]")).toBeHidden();
  await toggle.press("Space");
  await expect(page.locator("[data-settings-notifications]")).toBeVisible();
  await expect(error).toHaveCount(0);
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  const next = page.waitForRequest("**/api/v2/schedules*");
  await page.goto(studio + "schedules");
  expect(new URL((await next).url()).searchParams.has("identifiers")).toBe(false);
});

test("settings identifiers leave the editable Skills inventory request unflagged", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await page.goto(studio + "settings");
  await page.locator("[data-ident-toggle]").click();
  await expect(page.locator("[data-ident-state]")).toHaveText("Shown");
  const next = page.waitForRequest("**/api/v2/skills*");
  await page.goto(studio + "skills");
  expect(new URL((await next).url()).searchParams.has("identifiers")).toBe(false);
});

test("settings keeps literal endpoint paths open when identifiers switch back off", async ({ page, request }, testInfo) => {
  await request.post("/fixture/reset");
  const path = "api/v2/work/<key>/lanes/<lane>";
  await page.route("**/api/v2/settings*", async (route) => {
    const response = await route.fetch();
    const json = await response.json();
    json.identifiers.appliesTo = [path];
    await route.fulfill({ response, json });
  });
  await page.goto(studio + "settings");
  const controls = page.locator("[data-ident-controls]");
  const trigger = controls.locator("summary");
  if (testInfo.project.use.hasTouch) await trigger.tap();
  else await trigger.click();
  const toggle = controls.getByRole("switch");
  for (const state of ["true", "false"]) {
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-checked", state);
    await expect(controls.locator("li")).toBeVisible();
    await expect(controls.locator("li")).toHaveText(path);
  }
});

for (const scheme of ["light", "dark"]) {
  test(`schedules and settings have zero overflow and zero axe violations in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const sizes = isPhone(testInfo)
      ? [{ width: 390, height: 844 }]
      : [
          { width: 1440, height: 900 },
          { width: 1280, height: 800 },
        ];
    for (const size of sizes) {
      await page.setViewportSize(size);
      for (const path of ["schedules", "settings"]) {
        await open(page, request, path);
        if (path === "schedules") {
          await expect(page.locator('[data-schedules-list] .schedule-row')).toHaveCount(4);
        } else {
          await expect(page.locator('[data-setting-row="browser"]')).toBeVisible();
        }
        const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
        expect(overflow, `${path} ${scheme} ${size.width}x${size.height} overflow`).toBeLessThanOrEqual(0);
        await noViolations(page);
      }
    }
  });
}

test("S3 routes screen renders standard routes, what-if preview with zero side effects, and local person edits", async ({ page, request }) => {
  await openOlderRoutes(page, request);
  await expect(page.locator("h1")).toHaveText("Routes");
  await expect(page.locator('.side-nav a[href="routes"]')).toHaveAttribute("aria-current", "page");
  await expect(page.locator("[data-routes-timing-chip]")).toHaveText("Timing switch on");
  await expect(page.locator('[data-standard-rank="1"]')).toContainText("Claude Code · claude-opus-5-5");
  await expect(page.locator('[data-route-loop="k-api"]')).toContainText("Following standard");
  await expect(page.locator('[data-route-loop="k-docs"]')).toContainText("Own route list");

  let postCountDuringPreview = 0;
  const trackPost = (req) => {
    if (req.method() === "POST" && req.url().includes("/routes")) {
      postCountDuringPreview += 1;
    }
  };
  page.on("request", trackPost);
  await page.locator('[data-rp-limited] input[value="1"]').check();
  await page.locator("[data-rp-run]").click();
  await expect(page.locator("[data-rp-verdict]")).toContainText("Switches to rank #2");
  expect(postCountDuringPreview).toBe(0);
  page.off("request", trackPost);

  const csrfHeaders = [];
  page.on("request", (req) => {
    if (req.method() === "POST" && req.url().includes("/api/v2/routes/")) {
      csrfHeaders.push(req.headers()["x-keepgoing-form"] || "");
    }
  });

  await page.locator('[data-routes-timing-action="timing_off"]').click();
  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("Turn device timing switch off");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("[data-routes-timing-chip]")).toHaveText("Timing switch off");

  await page.locator('[data-standard-rank="1"] [data-route-toggle="off"]').click();
  await expect(dialog).toBeVisible();
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator('[data-standard-rank="1"]')).toContainText("Off");

  await page.locator('[data-loop-reserve-input="k-api"]').fill("25");
  await page.locator('[data-loop-reserve-save="k-api"]').click();
  await expect(dialog).toBeVisible();
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator('[data-route-loop="k-api"]')).toContainText("25% reserve");

  expect(csrfHeaders.length).toBeGreaterThanOrEqual(6);
  for (const h of csrfHeaders) {
    expect(h).not.toBe("");
  }
});

for (const scheme of ["light", "dark"]) {
  test(`routes loop picker groups by project and hides retired loops in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await openOlderRoutes(page, request);
    const scope = page.locator("[data-rp-scope]");
    await expect(scope.locator('optgroup[label="Example API"] option[value="loop:k-api"]')).toHaveText("Coordinator");
    await expect(scope.locator('option[value="loop:k-api"]')).toHaveAttribute("title", "Loop name: example-api");
    await expect(scope.locator('option[value="loop:k-old"]')).toHaveCount(0);
    await expect(scope.locator("option", { hasText: "Loop: " })).toHaveCount(0);
    await expect(page.locator('[data-route-loop="k-old"]')).toHaveCount(0);
    await expect(page.locator(".routes-loop-group").first()).toHaveText("Example API");
    await expect(page.locator(".retired-toggle")).toHaveCount(1);
    await expect(page.locator("[data-routes-retired] .retired-toggle")).toHaveText("Show retired (1)");
    await expect(page.locator('[data-route-loop="k-api"] .routes-loop-name')).toHaveText("Coordinator");
    await noViolations(page);
    await shoot(page, testInfo, `routes-loops-${scheme}`);

    await page.locator("[data-routes-retired] input").check();
    await expect(scope.locator('option[value="loop:k-old"]')).toHaveText("Example old (Off)");
    await expect(page.locator('[data-route-loop="k-old"]')).toContainText("Off");
    await noViolations(page);
    await shoot(page, testInfo, `routes-loops-retired-${scheme}`);

    await open(page, request, "work");
    await page.locator("[data-work-new-open]").click();
    const parent = page.locator("#work-new-parent");
    await expect(parent.locator('optgroup[label="Example API"] option[value="k-api"]')).toContainText("Coordinator");
    await expect(parent.locator('option[value="k-old"]')).toHaveCount(0);
  });
}

test("S3 routes hides write actions in remote, controls-only, and non-person sessions while keeping preview", async ({ page, request }) => {
  for (const setup of [
    "/fixture/changes?value=remote",
    "/fixture/changes?value=controls",
    "/fixture/person?value=false",
  ]) {
    await request.post("/fixture/reset");
    await request.post(setup);
    await request.post("/fixture/limits-plan?value=older");
    await page.goto(studio + "routes");
    await expect(page.locator('[data-standard-rank="1"]')).toBeVisible();
    await expect(page.locator("[data-routes-timing-action]")).toHaveCount(0);
    await expect(page.locator("[data-route-move]")).toHaveCount(0);
    await expect(page.locator("[data-route-toggle]")).toHaveCount(0);
    await expect(page.locator("[data-loop-route-action]")).toHaveCount(0);
    await expect(page.locator("[data-loop-allowance-save]")).toHaveCount(0);
    await expect(page.locator("[data-loop-reserve-save]")).toHaveCount(0);
    await page.locator('[data-rp-limited] input[value="1"]').check();
    await page.locator("[data-rp-run]").click();
    await expect(page.locator("[data-rp-verdict]")).toContainText("Switches to rank #2");
  }
});

test("S4 approvals in Needs you wires grant presence note, prompt-free withdraw/reject, fail-closed presence, and remote hiding", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/approvals?state=pending");
  await page.goto(studio);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");

  const enrollRow = page.locator('li.need.approval[data-approval-subkind="enroll"]');
  const withdrawRow = page.locator('li.need.approval[data-approval-subkind="withdraw"]');
  const handoffRow = page.locator('li.need.approval[data-approval-kind="handoff"]');
  await expect(enrollRow).toBeVisible();
  await expect(withdrawRow).toBeVisible();
  await expect(handoffRow).toBeVisible();

  const drawer = page.locator("[data-approvals-drawer]");
  await expect(drawer).toBeVisible();
  await drawer.locator("summary").click();
  await expect(drawer).toContainText("OS user presence available");

  const dialog = page.locator("#review");
  await enrollRow.locator('button[data-approval-action="approve"]').click();
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-presence")).toBeVisible();
  await expect(page.locator("#review-presence")).toContainText("Touch ID or your system password");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(enrollRow).toHaveCount(0);

  await withdrawRow.locator('button[data-approval-action="approve"]').click();
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-presence")).toBeHidden();
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(withdrawRow).toHaveCount(0);

  await handoffRow.locator('button[data-approval-action="reject"]').click();
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-presence")).toBeHidden();
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(handoffRow).toHaveCount(0);

  await request.post("/fixture/reset");
  await request.post("/fixture/approvals?state=pending");
  await request.post("/fixture/presence?value=false");
  await page.goto(studio);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");

  const enrollDisabled = page.locator('li.need.approval[data-approval-subkind="enroll"] button[data-approval-action="approve"]');
  await expect(enrollDisabled).toBeDisabled();
  await expect(page.locator('li.need.approval[data-approval-subkind="enroll"] [data-approval-note]')).toContainText("OS user-presence helper");
  await expect(page.locator('li.need.approval[data-approval-subkind="enroll"] button[data-approval-action="reject"]')).toBeEnabled();
  await expect(page.locator('li.need.approval[data-approval-subkind="withdraw"] button[data-approval-action="approve"]')).toBeEnabled();

  for (const setup of [
    "/fixture/changes?value=remote",
    "/fixture/changes?value=controls",
    "/fixture/person?value=false",
  ]) {
    await request.post("/fixture/reset");
    await request.post("/fixture/approvals?state=pending");
    await request.post(setup);
    await page.goto(studio);
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await expect(page.locator('li.need.approval')).toHaveCount(3);
    await expect(page.locator('button[data-approval-action]')).toHaveCount(0);
  }
});

for (const scheme of ["light", "dark"]) {
  test(`S3 routes and S4 approvals have zero overflow and zero axe violations in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    const sizes = isPhone(testInfo)
      ? [{ width: 390, height: 844 }]
      : [
          { width: 1440, height: 900 },
          { width: 1280, height: 800 },
        ];
    for (const size of sizes) {
      await page.setViewportSize(size);
      await openOlderRoutes(page, request);
      await expect(page.locator('[data-standard-rank="1"]')).toBeVisible();
      await page.locator('[data-rp-limited] input[value="1"]').check();
      await page.locator("[data-rp-run]").click();
      await expect(page.locator("[data-rp-verdict]")).toBeVisible();
      const routesOverflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(routesOverflow, `routes ${scheme} ${size.width}x${size.height} overflow`).toBeLessThanOrEqual(0);
      await noViolations(page);

      await request.post("/fixture/reset");
      await request.post("/fixture/approvals?state=pending");
      await page.goto(studio);
      await expect(page.locator('li.need.approval[data-approval-subkind="enroll"]')).toBeVisible();
      const approvalsOverflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(approvalsOverflow, `approvals ${scheme} ${size.width}x${size.height} overflow`).toBeLessThanOrEqual(0);
      await noViolations(page);
    }
  });
}

test("loop detail moves a loop to another route through core's review and shows only what core reports", async ({ page, request }, testInfo) => {
  await open(page, request, "?loop=k-api");
  const detail = page.locator(".loop-detail");
  const pick = detail.locator(".ld-move-pick");
  await expect(detail.locator("[data-move-waiting]")).toHaveCount(0);
  await expect(detail.locator("[data-move-outcome]")).toHaveCount(0);
  await pick.locator("summary").click();
  await expect(pick.locator(".ld-move-route")).toHaveText(["claude-in-place", "codex-headless"]);
  await expect(pick.locator(".ld-move-mode")).toHaveText(["Switches this thread in place", "Briefs its own session"]);
  await expect(pick.locator('button[data-route="claude-b-thread"]')).toHaveCount(0);
  await noViolations(page);
  await shoot(page, testInfo, "move-pick");
  await shootPart(detail, testInfo, "move-pick");

  await pick.locator('button[data-route="codex-headless"]').click();
  await expect(page.locator("#review")).toBeVisible();
  await expect(page.locator("#review-title")).toHaveText("Move Example API · Coordinator to codex-headless?");
  await expect(page.locator("#review-lines")).toContainText("Moves from primary to codex-headless on the loop's next check, at most once.");
  await expect(page.locator("#review-lines")).toContainText("Briefs the route's own session.");
  await expect(page.locator("#review-lines")).toContainText("The conversation it leaves is not stopped, archived or messaged.");
  await expect(page.locator("#review-confirm")).toHaveText("Move");
  await noViolations(page);
  await shoot(page, testInfo, "move-review");
  await shootPart(page.locator("#review"), testInfo, "move-review");
  await page.locator("#review-cancel").click();
  await expect(detail.locator("[data-move-waiting]")).toHaveCount(0);

  await pick.locator('button[data-route="codex-headless"]').click();
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(page.locator("#toast")).toContainText("Example API · Coordinator moves to codex-headless on its next check.");
  const waiting = detail.locator("[data-move-waiting]");
  await expect(waiting.locator(".chip")).toHaveText("Waiting");
  await expect(waiting).toContainText("Move to codex-headless: Waits for the loop's next check.");
  await expect(detail.locator("[data-move-outcome]")).toHaveCount(0);
  await noViolations(page);
  await shoot(page, testInfo, "move-waiting");
  await shootPart(detail, testInfo, "move-waiting");

  await request.post("/fixture/move-check?key=k-api&outcome=moved");
  await expect(detail.locator("[data-move-waiting]")).toHaveCount(0);
  const outcome = detail.locator('[data-move-outcome="moved"]');
  await expect(outcome.locator(".chip")).toHaveText("Moved");
  await expect(outcome).toContainText("Move to codex-headless: Moved as a person asked.");
  await expect(detail.locator(".ld-route")).toContainText("codex-headless");
  await detail.locator(".ld-move-pick summary").click();
  await expect(detail.locator('.ld-move-pick button[data-route="codex-headless"]')).toHaveCount(0);
  await noViolations(page);
  await shoot(page, testInfo, "move-moved");
  await shootPart(detail, testInfo, "move-moved");
});

test("a move core refuses shows the reason and records nothing", async ({ page, request }) => {
  await open(page, request, "?loop=k-api");
  const detail = page.locator(".loop-detail");
  await detail.locator(".ld-move-pick summary").click();
  await request.post("/fixture/move-block?key=k-api&reason=network_down");
  await detail.locator('button[data-route="codex-headless"]').click();
  await expect(page.locator("#review-result")).toHaveText("The network is down, so the move to codex-headless was dropped. Nothing was asked.");
  await expect(page.locator("#review-confirm")).toBeHidden();
  await page.locator("#review-cancel").click();
  await expect(detail.locator("[data-move-waiting]")).toHaveCount(0);

  await page.goto(studio + "?loop=k-held");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator(".loop-detail [data-loop-move]")).toHaveCount(0);
  await expect(page.locator(".loop-detail .ld-move-pick")).toHaveCount(0);
});

test("a waiting move the next check will drop says so", async ({ page, request }, testInfo) => {
  await open(page, request, "?loop=k-api");
  const detail = page.locator(".loop-detail");
  await detail.locator(".ld-move-pick summary").click();
  await detail.locator('button[data-route="codex-headless"]').click();
  await page.locator("#review-confirm").click();
  await expect(detail.locator("[data-move-waiting]")).toContainText("Waits for the loop's next check.");
  await request.post("/fixture/move-drop?key=k-api&drop=expired");
  const waiting = detail.locator("[data-move-waiting][data-move-dropping]");
  await expect(waiting.locator(".chip")).toHaveText("Will be dropped");
  await expect(waiting).toContainText("It has waited more than 30 minutes, so the next check drops it.");
  await expect(waiting).not.toContainText("Waits for the loop's next check.");
  await noViolations(page);
  await shootPart(detail, testInfo, "move-dropping");
});

test("move to another provider offers BB's choices so nothing is typed, and core reviews the pick", async ({ page, request }, testInfo) => {
  await open(page, request, "?loop=k-docs");
  const detail = page.locator(".loop-detail");
  const pick = detail.locator(".ld-move-provider");
  await pick.locator("summary").click();
  const box = pick.locator("[data-move-choices]");
  await expect(box).toContainText("Now on Claude Code · claude-sonnet-5-5 · medium");
  await expect(box.locator('input[type="radio"]')).toHaveCount(1);
  await expect(box.getByLabel("Codex")).toBeChecked();
  await expect(box.getByLabel("Model")).toHaveValue("example-codex-model");
  await expect(box.getByLabel("Effort")).toHaveValue("medium");
  await box.getByLabel("Model").selectOption("example-codex-small");
  await expect(box.getByLabel("Effort")).toHaveCount(0);
  await box.getByLabel("Model").selectOption("example-codex-model");
  await box.getByLabel("Effort").selectOption("high");
  await noViolations(page);
  await shoot(page, testInfo, "move-provider-pick");
  await shootPart(detail, testInfo, "move-provider-pick");

  await box.getByRole("button", { name: "Review move…" }).click();
  await expect(page.locator("#review")).toBeVisible();
  await expect(page.locator("#review-title")).toHaveText("Move Example docs to codex?");
  await expect(page.locator("#review-lines")).toContainText("Adds the route move-codex-example: a new BB thread on codex, model example-codex-model, effort high, permission mode accept-edits");
  await expect(page.locator("#review-lines")).toContainText("nobody types anything");
  await expect(page.locator("#review-lines")).toContainText("A person's move does not count toward the 3 threads this loop may start by itself.");
  await expect(page.locator("#review-confirm")).toHaveText("Move");
  await noViolations(page);
  await shoot(page, testInfo, "move-provider-review");
  await shootPart(page.locator("#review"), testInfo, "move-provider-review");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(page.locator("#toast")).toContainText("Example docs moves to a new BB thread on codex on its next check.");
  const waiting = detail.locator("[data-move-waiting]");
  await expect(waiting).toContainText("Move to move-codex-example: Waits for the loop's next check.");
  await noViolations(page);
  await shootPart(detail, testInfo, "move-provider-waiting");
});

test("move to another provider shows an unreadable provider and core's refusal, and is absent where core does not offer it", async ({ page, request }) => {
  await open(page, request, "?loop=k-docs");
  await request.post("/fixture/move-to-unreadable?provider=codex");
  const pick = page.locator(".loop-detail .ld-move-provider");
  await pick.locator("summary").click();
  const box = pick.locator("[data-move-choices]");
  await expect(box).toContainText("BB's list can't be read");
  await expect(box.locator('input[type="radio"][value="codex"]')).toBeDisabled();
  await expect(box).toContainText("BB lists no model for another provider now.");
  await expect(box.getByRole("button", { name: "Review move…" })).toHaveCount(0);

  await page.goto(studio + "?loop=k-api");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator(".loop-detail .ld-move-pick").first()).toBeAttached();
  await expect(page.locator(".loop-detail .ld-move-provider")).toHaveCount(0);

  await request.post("/fixture/person?value=false");
  await page.goto(studio + "?loop=k-docs");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator(".loop-detail .ld-move-provider")).toHaveCount(0);
});

test("a person renews the threads a person's move may start through core's review", async ({ page, request }, testInfo) => {
  await open(page, request, "?loop=k-api");
  const detail = page.locator(".loop-detail");
  const line = detail.locator("[data-person-moves]");
  await expect(line).toContainText("3 of 3 threads a person's move may start are used.");
  const renew = detail.getByRole("button", { name: "Renew person moves…" });
  await expect(renew).toBeVisible();
  await noViolations(page);
  await shootPart(detail, testInfo, "person-moves-used");
  await renew.click();
  await expect(page.locator("#review-title")).toHaveText("Renew person moves for Example API · Coordinator?");
  await expect(page.locator("#review-lines")).toContainText("back to 0 of 3; 3 are used now");
  await expect(page.locator("#review-confirm")).toHaveText("Renew");
  await shootPart(page.locator("#review"), testInfo, "person-moves-review");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(page.locator("#toast")).toContainText("may start 3 more threads by a person's move.");
  await expect(detail.locator("[data-person-moves]")).toHaveCount(0);
  await expect(detail.getByRole("button", { name: "Renew person moves…" })).toHaveCount(0);

  await request.post("/fixture/person-moves?key=k-api&unreadable=true");
  await expect(detail.locator("[data-person-moves]")).toContainText("can't be read");
  await expect(detail.getByRole("button", { name: "Renew person moves…" })).toBeVisible();

  await request.post("/fixture/person?value=false");
  await page.goto(studio + "?loop=k-api");
  await expect(page.locator('body[data-person="false"]')).toHaveCount(1);
  await expect(page.locator(".loop-detail [data-person-moves]")).toBeVisible();
  await expect(page.locator(".loop-detail .ld-move-renew")).toHaveCount(0);
});

test("the move menu and its review work from the keyboard", async ({ page, request }) => {
  await open(page, request, "?loop=k-api");
  const pick = page.locator(".loop-detail .ld-move-pick");
  const summary = pick.locator("summary");
  await summary.focus();
  await page.keyboard.press("Enter");
  await expect(pick).toHaveAttribute("open", "");
  await page.keyboard.press("Space");
  await expect(pick).not.toHaveAttribute("open", "");
  await page.keyboard.press("Space");
  await expect(pick).toHaveAttribute("open", "");
  await page.keyboard.press("Tab");
  await expect(pick.locator('button[data-route="claude-in-place"]')).toBeFocused();
  await page.keyboard.press("Tab");
  const target = pick.locator('button[data-route="codex-headless"]');
  await expect(target).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.locator("#review")).toBeVisible();
  await expect(page.locator("#review-title")).toHaveText("Move Example API · Coordinator to codex-headless?");
  await page.keyboard.press("Escape");
  await expect(page.locator("#review")).toBeHidden();
  await expect(target).toBeFocused();
  await expect(page.locator(".loop-detail [data-move-waiting]")).toHaveCount(0);
});

for (const [outcome, label, text] of [
  ["not_moved", "Not moved", "The route could not take over, so nothing moved."],
  ["held", "Held for you", "The move's outcome is unknown, so the loop holds for you."],
  ["failed", "Failed", "The move failed; the loop's log has the error."],
  ["refused", "Dropped", "The check decided something other than waiting, so the move was dropped."],
]) {
  test(`a move's ${outcome} outcome shows as core reports it`, async ({ page, request }, testInfo) => {
    await open(page, request, "?loop=k-api");
    const detail = page.locator(".loop-detail");
    await detail.locator(".ld-move-pick summary").click();
    await detail.locator('button[data-route="codex-headless"]').click();
    await page.locator("#review-confirm").click();
    await expect(detail.locator("[data-move-waiting]")).toBeVisible();
    await request.post(`/fixture/move-check?key=k-api&outcome=${outcome}`);
    const shown = detail.locator(`[data-move-outcome="${outcome}"]`);
    await expect(shown.locator(".chip")).toHaveText(label);
    await expect(shown).toContainText(text);
    await expect(detail.locator("[data-move-waiting]")).toHaveCount(0);
    await expect(detail.locator(".ld-route")).not.toContainText("codex-headless");
    if (outcome === "failed") {
      await noViolations(page);
      await shoot(page, testInfo, "move-failed");
      await shootPart(detail, testInfo, "move-failed");
    }
  });
}

test("a board read that answers after a newer push does not put the older board back", async ({ page, request }) => {
  await open(page, request, "?loop=k-api");
  const detail = page.locator(".loop-detail");
  let release;
  const held = new Promise((resolve) => { release = resolve; });
  let read;
  const readDone = new Promise((resolve) => { read = resolve; });
  await page.route(/\/board\?/, async (route) => {
    const response = await route.fetch();
    read();
    await held;
    await route.fulfill({ response });
  });
  await detail.locator(".ld-move-pick summary").click();
  await detail.locator('button[data-route="codex-headless"]').click();
  await page.locator("#review-confirm").click();
  await readDone;
  await request.post("/fixture/move-check?key=k-api&outcome=failed");
  const shown = detail.locator('[data-move-outcome="failed"]');
  await expect(shown).toContainText("The move failed; the loop's log has the error.");
  const finished = page.waitForEvent("requestfinished", (r) => /\/board\?/.test(r.url()));
  release();
  await finished;
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  await expect(shown).toHaveCount(1);
  await expect(detail.locator("[data-move-waiting]")).toHaveCount(0);
});

test("the move list is not rendered in remote and controls-only sessions, with the outcome still shown", async ({ page, request }) => {
  for (const [setup, ready] of [["/fixture/changes?value=remote", 'body[data-mode="remote"]'], ["/fixture/changes?value=controls", 'body[data-changes="controls"]']]) {
    await request.post("/fixture/reset");
    await request.post(setup);
    await page.goto(studio + "?loop=k-docs");
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await expect(page.locator(ready)).toHaveCount(1);
    await expect(page.locator(".loop-detail .ld-move-pick")).toHaveCount(0);
    await expect(page.locator(".loop-detail button[data-action=\"move\"]")).toHaveCount(0);
    await expect(page.locator('.loop-detail [data-move-outcome="refused"]')).toBeVisible();
  }
});

test("the move list is a person's: not rendered for a non-person session or a read-only panel", async ({ page, request }) => {
  await open(page, request, "?loop=k-docs");
  const detail = page.locator(".loop-detail");
  await expect(detail.locator(".ld-move-pick")).toHaveCount(2);
  await expect(detail.locator(".ld-move-provider")).toBeVisible();
  await expect(detail.locator('[data-move-outcome="refused"]')).toContainText("Move to codex-headless: The network was down, so the move was dropped.");
  await request.post("/fixture/person?value=false");
  await page.goto(studio + "?loop=k-docs");
  await expect(page.locator('body[data-person="false"]')).toHaveCount(1);
  await expect(page.locator(".loop-detail .ld-move-pick")).toHaveCount(0);
  await expect(page.locator('.loop-detail [data-move-outcome="refused"]')).toBeVisible();
  await request.post("/fixture/person?value=true");
  await request.post("/fixture/changes?value=off");
  await page.goto(studio + "?loop=k-docs");
  await expect(page.locator('body[data-person="false"]')).toHaveCount(1);
  await expect(page.locator(".loop-detail .ld-move-pick")).toHaveCount(0);
});

async function openPick(detail) {
  const pick = detail.locator(".ld-open-pick");
  if (!(await pick.evaluate((d) => d.open))) {
    await pick.locator("summary").click();
  }
  return pick;
}

test("while a turn runs no way to type into the session is offered, the Codex app included", async ({ page, request }, testInfo) => {
  await open(page, request, "?loop=k-batch");
  const detail = page.locator(".loop-detail");
  const session = detail.locator("[data-loop-session]");
  await expect(session.locator("[data-session-turn]")).toHaveText("Turn running");
  await expect(session.locator(".ld-session-id")).toHaveText("Copy ID");
  await expect(session.locator(".ld-session-id")).toHaveAttribute("data-copy-session-id", "00000000-0000-4000-8000-0000000000aa");
  const pick = await openPick(detail);
  const app = pick.locator('li[data-way="codex-app"]');
  const term = pick.locator('li[data-way="codex-terminal"]');
  await expect(app.locator(".ld-open-note").first()).toHaveText("A turn is running now, so this way is withheld: it lets you type into the session. Wait for the turn to end.");
  await expect(app.locator('button[data-action="open_session"]')).toHaveCount(0);
  await expect(app).toContainText("Tried");
  await expect(app).toContainText("Default login only");
  await expect(term.locator("[data-open-unverified]")).toHaveText("Unverified");
  await expect(pick.locator(".ld-open-command")).toHaveCount(0);
  await expect(pick.locator("button[data-copy-command]")).toHaveCount(0);
  await expect(pick.locator('button[data-action="open_pause"]')).toHaveText("Pause for me…");
  await noViolations(page);
  await shoot(page, testInfo, "open-running");
  await shootPart(detail, testInfo, "open-running");
});

test("pause for me, wait for the turn, open, then hand back only that pause", async ({ page, request }, testInfo) => {
  await open(page, request, "?loop=k-batch");
  const detail = page.locator(".loop-detail");
  await (await openPick(detail)).locator('button[data-action="open_pause"]').click();
  await expect(page.locator("#review-title")).toHaveText("Pause example-batch to open its session?");
  await expect(page.locator("#review-lines")).toContainText("A running turn is not stopped.");
  await expect(page.locator("#review-lines")).toContainText("Hand back lifts only this pause.");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toContainText("example-batch is paused for you.");
  await expect(detail.locator("[data-session-person-open]")).toContainText("Paused while you have it open.");
  const main = detail.locator(".ld-actions-main");
  await expect(main.locator("button").first()).toHaveText("Hand back…");
  await expect(main.locator('button[data-action="open_hand_back"]')).toHaveClass(/\bprimary\b/);
  await expect(main.locator('button[data-action="resume"]')).not.toHaveClass(/\bprimary\b/);
  await expect(detail.locator(".ld-actions .btn.primary")).toHaveCount(1);
  const app = (await openPick(detail)).locator('li[data-way="codex-app"]');
  await expect(app.locator('button[data-action="open_session"]')).toHaveCount(0);

  await request.post("/fixture/turn-end?key=k-batch");
  await expect(detail.locator("[data-session-turn]")).toHaveText("No turn running");
  const pick = await openPick(detail);
  const term = pick.locator('li[data-way="codex-terminal"]');
  await expect(term.locator(".ld-open-command")).toHaveText("cd ~/work/example-batch && env -u CODEX_HOME codex resume 00000000-0000-4000-8000-0000000000aa");
  await expect(term.locator("button[data-copy-command]")).toHaveCount(1);
  await expect(term.locator('button[data-action="open_session"]')).toHaveCount(0);
  await expect(pick.locator('button[data-action="open_pause"]')).toHaveCount(0);
  await noViolations(page);
  await shoot(page, testInfo, "open-paused");
  await shootPart(detail, testInfo, "open-paused");

  await pick.locator('li[data-way="codex-app"] button[data-action="open_session"]').click();
  await expect(page.locator("#review-title")).toHaveText("Open example-batch in Codex app?");
  await expect(page.locator("#review-lines")).toContainText("Hand the session back when you are done.");
  await shootPart(page.locator("#review"), testInfo, "open-review");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toContainText("Opened example-batch's session in Codex app.");

  await detail.locator('button[data-action="open_hand_back"]').click();
  await expect(page.locator("#review-title")).toHaveText("Hand example-batch's session back?");
  await expect(page.locator("#review-lines")).toContainText("a hold set while you had the session stays.");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toContainText("Handed example-batch's session back; only your pause was lifted.");
  await expect(detail.locator("[data-session-person-open]")).toHaveCount(0);
  await expect(detail.locator('button[data-action="open_hand_back"]')).toHaveCount(0);
  await expect((await openPick(detail)).locator('button[data-action="open_pause"]')).toHaveText("Pause for me…");
});

test("a loop already held opens on that hold, and a Claude route on its own config folder offers the terminal, not Claude desktop", async ({ page, request }, testInfo) => {
  await open(page, request, "?loop=k-held");
  const detail = page.locator(".loop-detail");
  await expect(detail.locator("[data-session-held]")).toHaveText("Heldfor you · no wakes");
  const pick = await openPick(detail);
  await expect(pick.locator('button[data-action="open_pause"]')).toHaveCount(0);
  const desk = pick.locator('li[data-way="claude-desktop"]');
  await expect(desk).toHaveAttribute("data-withheld", "");
  await expect(desk.locator("button")).toHaveCount(0);
  await expect(desk.locator(".ld-open-command")).toHaveCount(0);
  await expect(desk.locator(".ld-open-note").first()).toContainText("its own CLAUDE_CONFIG_DIR");
  const term = pick.locator('li[data-way="claude-code-terminal"]');
  await expect(term.locator(".ld-open-command")).toHaveText("cd ~/work/example-held && CLAUDE_CONFIG_DIR=~/accounts/example-b claude --resume 00000000-0000-4000-8000-0000000000aa");
  await expect(term.locator("[data-open-setup]")).toContainText("first-run setup");
  await expect(detail.locator('button[data-action="open_hand_back"]')).toHaveCount(0);
  await noViolations(page);
  await shootPart(detail, testInfo, "open-other-login");
});

test("the open control is absent from the document for a non-person session", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/person?value=false");
  await page.goto(studio + "?loop=k-batch");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  const detail = page.locator(".loop-detail");
  await expect(detail.locator("[data-session-turn]")).toHaveText("Turn running");
  await expect(detail.locator(".ld-open-pick")).toHaveCount(0);
  await expect(detail.locator('button[data-action="open_session"]')).toHaveCount(0);
  await expect(detail.locator('button[data-action="open_hand_back"]')).toHaveCount(0);
});

test("a hold set while you have the session stays when you hand it back, from the Work page", async ({ page, request }, testInfo) => {
  await open(page, request, "work?loop=k-paused");
  const detail = page.locator(".loop-detail");
  await expect(detail.locator("[data-session-person-open]")).toContainText("Open by you");
  await expect(detail.locator("[data-session-readonly]")).toHaveCount(0);
  await request.post("/fixture/await-user?key=k-paused&note=Fictional%20question%20for%20the%20person");
  await expect(detail.locator("[data-session-held]")).toHaveText("Pausedheld for you · no wakes");
  await expect(detail.locator("[data-session-person-open]")).toContainText("Open by you");
  await noViolations(page);
  await shootPart(detail, testInfo, "open-work-newer-hold");
  await detail.locator('button[data-action="open_hand_back"]').click();
  await expect(page.locator("#review-title")).toHaveText("Hand example-paused's session back?");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#toast")).toContainText("It is still awaiting user");
  await expect(detail.locator("[data-session-person-open]")).toHaveCount(0);
  await expect(detail.locator("[data-session-held]")).toHaveText("Heldfor you · no wakes");
  await expect(detail.locator('button[data-action="open_hand_back"]')).toHaveCount(0);
});

test("with changes off the session is shown read-only and says why", async ({ page, request }, testInfo) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/changes?value=off");
  await page.goto(studio + "work?loop=k-paused");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  const detail = page.locator(".loop-detail");
  await expect(detail.locator("[data-session-turn]")).toHaveText("No turn running");
  await expect(detail.locator("[data-session-person-open]")).toContainText("Open by you");
  await expect(detail.locator("[data-session-readonly]")).toContainText("with changes on");
  await expect(detail.locator('button[data-action="open_hand_back"]')).toHaveCount(0);
  await expect(detail.locator(".ld-open-pick")).toHaveCount(0);
  await shootPart(detail, testInfo, "open-changes-off");
});

test("loop detail actions, Stop, Archive and Copy share the action area's edges", async ({ page, request }) => {
  for (const key of ["k-api", "k-site", "k-paused", "k-old", "k-batch", "k-held"]) {
    await open(page, request, `?loop=${key}`);
    const detail = page.locator(".loop-detail");
    await detail.locator(".ld-actions").scrollIntoViewIfNeeded();
    const edges = await detail.evaluate((root) => {
      const area = root.querySelector(".ld-actions").getBoundingClientRect();
      const text = (el) => {
        const range = document.createRange();
        range.selectNodeContents(el.firstChild);
        return range.getBoundingClientRect();
      };
      const box = (sel) => root.querySelector(sel)?.getBoundingClientRect() ?? null;
      const main = [...root.querySelectorAll(".ld-actions-main .btn")].map((b) => b.getBoundingClientRect());
      const stop = root.querySelector(".ld-stop-btn");
      const ignore = root.querySelector(".ld-ignore-btn");
      return {
        left: area.left,
        right: area.right,
        mainLeft: main.length ? main[0].left : null,
        mainRight: main.length ? main[main.length - 1].right : null,
        mainCount: main.length,
        primaries: root.querySelectorAll(".ld-actions .btn.primary").length,
        open: box(".ld-actions > .ld-open-pick > summary"),
        openBesideStop: Boolean(root.querySelector(".ld-actions-more .ld-open-pick, .ld-actions-main .ld-open-pick")),
        stopLeft: stop ? text(stop).left : null,
        ignoreRight: ignore ? text(ignore).right : null,
        idLeft: box(".ld-id code").left,
        copyRight: text(root.querySelector("[data-copy-loop-name]")).right,
      };
    });
    const near = (value, edge, what) => expect(Math.abs(value - edge), `${key}: ${what}`).toBeLessThanOrEqual(2);
    if (edges.mainCount) {
      near(edges.mainLeft, edges.left, "main row left");
      if (edges.mainCount === 2) near(edges.mainRight, edges.right, "main row right");
    }
    expect(edges.primaries, `${key}: one primary at most`).toBeLessThanOrEqual(1);
    expect(edges.openBesideStop, `${key}: Open session shares a row`).toBe(false);
    if (edges.open) {
      near(edges.open.left, edges.left, "Open session left");
      near(edges.open.right, edges.right, "Open session right");
    }
    if (edges.stopLeft !== null) near(edges.stopLeft, edges.left, "Stop… label left");
    near(edges.ignoreRight, edges.right, "Archive… label right");
    near(edges.idLeft, edges.left, "loop name left");
    near(edges.copyRight, edges.right, "Copy label right");
  }
});

test("a first run says how to start a loop", async ({ page, request }, testInfo) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/empty");
  await page.goto(studio);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  const firstRun = page.locator("#first-run");
  await expect(firstRun).toContainText("No loops yet.");
  await expect(firstRun).toContainText("looptender init");
  await expect(firstRun).toContainText("Add to Looptender");
  await expect(firstRun).toContainText("Start background supervision");
  await expect(page.locator("main")).toContainText("No accounts yet.");
  await expect(page.locator("main")).not.toContainText("No active loops.");
  await noViolations(page);
  await shoot(page, testInfo, "first-run");
  await request.post("/fixture/reset");
});

for (const scheme of ["light", "dark"]) {
  test(`selects keep room for the arrow and stay inside their field with long option text in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await openOlderRoutes(page, request);
    await page.locator("#rp-host").evaluate((select) => {
      const option = document.createElement("option");
      option.textContent = "Headless on a fictional host with a very long name at example.com that keeps going";
      select.prepend(option);
      select.selectedIndex = 0;
    });
    const fields = await page.locator('.routes-field select[id^="rp-"]').evaluateAll((selects) =>
      selects.map((select) => {
        const style = getComputedStyle(select);
        const box = select.getBoundingClientRect();
        const field = select.parentElement.getBoundingClientRect();
        return {
          id: select.id,
          endSpace: parseFloat(style.paddingInlineEnd),
          arrow: style.backgroundImage.startsWith("url("),
          inside: box.right <= field.right + 0.5 && box.right <= document.documentElement.clientWidth,
        };
      }),
    );
    expect(fields).toEqual([
      { id: "rp-scope", endSpace: 34, arrow: true, inside: true },
      { id: "rp-host", endSpace: 34, arrow: true, inside: true },
    ]);
    await page.locator("#rp-host").focus();
    await expect(page.locator("#rp-host")).toHaveCSS("outline-style", "solid");
    await noViolations(page);
    await shootPart(page.locator(".routes-preview-controls"), testInfo, `${scheme}-routes-selects`);
  });
}

test("every page is reachable from the phone tab bar by touch and by keyboard", async ({ page, request }, testInfo) => {
  test.skip(!isPhone(testInfo), "the tab bar is the phone layout");
  for (const width of [360, 390]) {
    await page.setViewportSize({ width, height: 760 });
    for (const [href, title] of [["skills", "Skills"], ["schedules", "Schedules"], ["settings", "Settings"]]) {
      await open(page, request, "accounts");
      const more = page.locator(".nav-more");
      await expect(more).toBeInViewport({ ratio: 1 });
      await expect(page.locator(`.side-nav a[href="${href}"]`)).toBeHidden();
      await more.tap();
      await expect(more).toHaveAttribute("aria-expanded", "true");
      const link = page.locator(`.side-nav a[href="${href}"]`);
      await expect(link).toBeInViewport({ ratio: 1 });
      await link.tap();
      await expect(page.locator("h1")).toHaveText(title);
      await expect(page.locator(".nav-more")).toHaveAttribute("data-current", "");
    }
    await open(page, request, "accounts");
    for (const item of await page.locator(".side-nav > li:visible").all()) {
      await expect(item).toBeInViewport({ ratio: 1 });
    }
    await page.locator('.side-nav a[href="memory"]').focus();
    await page.keyboard.press("Tab");
    await expect(page.locator(".nav-more")).toBeFocused();
    await page.keyboard.press("Enter");
    await page.keyboard.press("Tab");
    await expect(page.locator('.side-nav a[href="skills"]')).toBeFocused();
    await expect(page.locator('.side-nav a[href="skills"]')).toBeInViewport({ ratio: 1 });
    await page.keyboard.press("Escape");
    await expect(page.locator(".nav-more")).toBeFocused();
    await expect(page.locator(".nav-more")).toHaveAttribute("aria-expanded", "false");
    await expect(page.locator('.side-nav a[href="skills"]')).toBeHidden();
    await page.locator(".nav-more").click();
    await page.locator(".side-nav a.nav-ask").click();
    await expect(page.locator("#ask")).toBeVisible();
    await noViolations(page);
  }
  await shootPart(page.locator("nav.side"), testInfo, "tab-bar-more");
});

for (const direction of ["ltr", "rtl"]) {
  test(`the account stays visible while scrolling to Reserve and tabbing back (${direction})`, async ({ page, request }, testInfo) => {
    await page.setViewportSize({ width: 768, height: 900 });
    await open(page, request, "accounts");
    await page.evaluate((dir) => { document.documentElement.dir = dir; }, direction);
    const row = page.locator('tr[data-account="claude-a"]');
    const name = row.getByRole("rowheader");
    const box = page.locator(".scroll").filter({ has: row });
    const left = await name.evaluate((el) => el.getBoundingClientRect().left);
    await box.evaluate((el, dir) => el.scrollTo({ left: dir === "rtl" ? -el.scrollWidth : el.scrollWidth }), direction);
    await expect(box).toHaveAttribute("data-cue-start", "");
    await expect(box).toHaveCSS("mask-image", "none");
    await expect(name).toBeInViewport({ ratio: 1 });
    expect(await name.evaluate((el) => el.getBoundingClientRect().left)).toBeCloseTo(left);
    await shootView(page, testInfo, `accounts-scrolled-${direction}`);
    const grip = row.locator(".drag-handle");
    await grip.dispatchEvent("dragstart");
    await expect(row).toHaveClass(/dragging/);
    await expect(row).toHaveCSS("opacity", "1");
    await expect(name).toHaveCSS("opacity", "1");
    await expect(name).toHaveCSS("background-color", /^rgb\(/);
    await shootView(page, testInfo, `accounts-dragging-${direction}`);
    await grip.dispatchEvent("dragend");
    const slider = row.locator("[data-reserve-slider]");
    await slider.focus();
    await expect(slider).toBeInViewport({ ratio: 1 });
    const burn = row.getByRole("button", { name: "About burn for claude-a" });
    for (let i = 0; i < 8 && !(await burn.evaluate((el) => el === document.activeElement)); i++) {
      await page.keyboard.press("Shift+Tab");
    }
    await expect(burn).toBeFocused();
    const gap = await burn.evaluate((el) => {
      const name = el.closest("tr").cells[0].getBoundingClientRect();
      const control = el.getBoundingClientRect();
      return document.documentElement.dir === "rtl" ? name.left - control.right : control.left - name.right;
    });
    expect(gap).toBeGreaterThan(0);
  });
}

test("no page scrolls sideways from 360 px up, and wide tables scroll in their own box with a cue", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo), "widths are set here");
  for (const width of [360, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    for (const path of ["", "work", "accounts", "routes", "memory", "skills", "schedules", "settings"]) {
      await open(page, request, path);
      await page.waitForFunction(() => boardVersion.seq > 0);
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
      expect(overflow, `${path || "overview"} at ${width}px`).toBeLessThanOrEqual(0);
    }
  }
  await page.setViewportSize({ width: 1024, height: 900 });
  await open(page, request, "accounts");
  const box = page.locator("table.accounts").first().locator("xpath=..");
  await expect(box).toHaveAttribute("data-cue-end", "");
  await expect(box).not.toHaveAttribute("data-cue-start", "");
  const slider = page.locator('tr[data-account="claude-d"] [data-reserve-slider]');
  await slider.focus();
  await expect(slider).toBeInViewport({ ratio: 1 });
  const inside = await slider.evaluate((el) => {
    const s = el.getBoundingClientRect();
    const b = el.closest(".scroll").getBoundingClientRect();
    return s.left >= b.left && s.right <= b.right;
  });
  expect(inside).toBe(true);
  await expect(box).toHaveCSS("mask-image", "none");
  const down = page.locator('tr[data-account="claude-a"] button[data-move="down"]');
  await down.focus();
  await expect(down).toBeInViewport({ ratio: 1 });
  await box.evaluate((el) => el.scrollTo({ left: el.scrollWidth }));
  await expect(box).not.toHaveAttribute("data-cue-end", "");
  await expect(box).toHaveAttribute("data-cue-start", "");
  await page.setViewportSize({ width: 1440, height: 900 });
  await open(page, request, "accounts");
  await expect(page.locator("table.accounts").first().locator("xpath=..")).not.toHaveAttribute("data-cue-end", "");
});

test("info buttons are named after what they explain", async ({ page, request }) => {
  await open(page, request, "accounts");
  await expect(page.locator('tr[data-account="claude-a"] td[data-label="Burn"] .note')).toHaveAttribute("aria-label", "About burn for claude-a");
  await expect(page.locator('tr[data-account="antigravity-a"] td[data-label="Read"] .note')).toHaveAttribute("aria-label", "About read for antigravity-a");
  await expect(page.locator('tr[data-account="claude-c"] [data-update-state] .note')).toHaveAttribute("aria-label", "About updates for claude-c");
  await expect(page.locator('tr[data-account="claude-a"] .win-name button').first()).toHaveAttribute("tabindex", "-1");
  await open(page, request);
  await expect(page.locator('tr.loop[data-key="k-api"] td[data-label="Burn"] .note')).toHaveAttribute("aria-label", "About burn for Example API · Coordinator");
});

test("the standard routes table shows every row control without scrolling at laptop widths", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo), "laptop widths");
  for (const width of [1024, 1280]) {
    await page.setViewportSize({ width, height: 900 });
    await openOld(page, request, "routes");
    const table = page.locator("table.routes-table").first();
    await expect(table.locator("tbody tr").first()).toBeVisible();
    const report = await table.evaluate((el) => {
      const box = el.closest(".scroll");
      const b = box.getBoundingClientRect();
      const clipped = [...el.querySelectorAll("tbody button, tbody input, tbody .chip")]
        .filter((c) => c.getClientRects().length)
        .filter((c) => {
          const r = c.getBoundingClientRect();
          return r.left < b.left - 0.5 || r.right > b.right + 0.5;
        })
        .map((c) => c.getAttribute("aria-label") || c.textContent.trim());
      return { room: box.scrollWidth - box.clientWidth, clipped };
    });
    expect(report.room, `routes table scrolls at ${width}px`).toBeLessThanOrEqual(0);
    expect(report.clipped, `clipped controls at ${width}px`).toEqual([]);
  }
});

for (const width of [390, 1024]) {
  test(`an open loop sheet keeps focus inside at ${width}px and hands it back to the link that opened it`, async ({ page, request }, testInfo) => {
    test.skip(isPhone(testInfo) !== (width === 390), "one width per project");
    await page.setViewportSize({ width, height: 800 });
    await open(page, request, "work");
    const opener = page.locator('tr.loop[data-key="k-site"] a.loop-link');
    const href = await opener.getAttribute("href");
    await opener.click();
    const sheet = page.locator(".loop-detail");
    await expect(page.locator("#loop-title")).toBeFocused();
    await expect(sheet).toHaveAttribute("role", "dialog");
    await expect(sheet).toHaveAttribute("aria-modal", "true");
    expect(await page.locator(".filters").evaluate((el) => Boolean(el.closest("[inert]")))).toBe(true);
    for (let i = 0; i < 30; i += 1) {
      await page.keyboard.press("Tab");
      const inside = await page.evaluate(() => {
        const a = document.activeElement;
        return Boolean(a && (a.closest(".loop-detail") || a === document.body));
      });
      expect(inside, `Tab ${i + 1} stays in the sheet`).toBe(true);
    }
    await page.keyboard.press("Escape");
    await expect(sheet).toHaveCount(0);
    await expect(page.locator(`#board a[data-nav][href="${href}"]`).first()).toBeFocused();
    expect(await page.locator(".filters").evaluate((el) => Boolean(el.closest("[inert]")))).toBe(false);
  });
}

test("phones keep the column explanations as a short key under the table", async ({ page, request }, testInfo) => {
  test.skip(!isPhone(testInfo), "the key is the phone layout");
  await open(page, request, "accounts");
  const key = page.locator(".phone-key");
  await expect(key).toBeVisible();
  await expect(key.locator("div")).toHaveText([
    "BurnShare of a window used per hour.",
    "Reserve0–50% of fresh windows kept for you.",
    "No readingantigravity-a and Grok Build report no usage reading yet.",
  ]);
  await open(page, request, "work");
  await expect(page.locator(".phone-key div")).toHaveText([
    "UsageA dash means no reading.",
    "DimmedNothing for 24h, or never active and not live.",
  ]);
  await page.setViewportSize({ width: 1024, height: 800 });
  await expect(page.locator(".phone-key")).toBeHidden();
});

test("without JavaScript the phone tab bar wraps and every page stays on screen", async ({ browser }, testInfo) => {
  test.skip(!isPhone(testInfo), "the tab bar is the phone layout");
  const context = await browser.newContext({ ...testInfo.project.use, javaScriptEnabled: false });
  const page = await context.newPage();
  for (const width of [360, 390]) {
    await page.setViewportSize({ width, height: 760 });
    await page.goto(studio + "accounts");
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(overflow, `page overflow at ${width}px`).toBeLessThanOrEqual(0);
    await expect(page.locator(".nav-more")).toBeHidden();
    for (const href of ["./", "work", "accounts", "routes", "memory", "skills", "schedules", "settings"]) {
      await expect(page.locator(`.side-nav a[href="${href}"]`)).toBeInViewport({ ratio: 1 });
    }
  }
  await context.close();
});

test("the icon sidebar names each page on hover and on focus", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo), "the icon sidebar is 761 to 960 px");
  await page.setViewportSize({ width: 860, height: 800 });
  await open(page, request, "accounts");
  const label = (href) => page.locator(`.side-nav a[href="${href}"] .nav-label`);
  const shown = (loc) => loc.evaluate((el) => el.getBoundingClientRect().width > 20 && getComputedStyle(el).clipPath === "none");
  expect(await shown(label("routes"))).toBe(false);
  await page.locator('.side-nav a[href="routes"]').hover();
  expect(await shown(label("routes"))).toBe(true);
  await expect(label("routes")).toBeInViewport({ ratio: 1 });
  await page.mouse.move(600, 400);
  await page.locator('.side-nav a[href="memory"]').focus();
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Tab");
  expect(await shown(label("memory"))).toBe(true);
});

test("the More tab says it holds the current page, and the scroll fade is off in forced colours", async ({ page, request }, testInfo) => {
  if (isPhone(testInfo)) {
    await open(page, request, "schedules");
    const more = page.locator(".nav-more");
    await expect(more).toHaveAccessibleName("More, holds the current page");
    const mark = await more.evaluate((el) => getComputedStyle(el, "::before").borderTopWidth);
    expect(mark).toBe("3px");
    await open(page, request, "accounts");
    await expect(page.locator(".nav-more")).toHaveAccessibleName("More");
    return;
  }
  await page.setViewportSize({ width: 1024, height: 900 });
  await open(page, request, "accounts");
  const box = page.locator("table.accounts").first().locator("xpath=..");
  await expect(box).toHaveAttribute("data-cue-end", "");
  await expect(box).not.toHaveCSS("mask-image", "none");
  await page.emulateMedia({ forcedColors: "active" });
  await expect(box).toHaveCSS("mask-image", "none");
});

test("account controls say what they cover and each loop says what happens at a limit", async ({ page, request }) => {
  await open(page, request, "accounts");
  await expect(page.locator('[data-account-group="claude-code"] [data-switching-covers]')).toHaveText("covers 2 of 4");
  await expect(page.locator("[data-route-order-loops]")).toHaveText("3 loops follow · 3 don't");
  await noViolations(page);
  await page.goto(studio + "?loop=k-api");
  await expect(page.locator(".loop-detail [data-at-limit]")).toContainText("next at 85%: Codex · gpt-5.3-codex · other provider");
  await noViolations(page);
});

test("the default route order has its own strip, and each provider says whether it can switch", async ({ page, request }) => {
  await open(page, request, "accounts");
  const strip = page.locator("#default-route-order");
  await expect(strip.locator("[data-route-order-list] li")).toHaveText(["1claude-a", "2codex-anew thread", "3claude-b", "4Grok Buildnew threadoff"]);
  await expect(page.locator('tr[data-account="claude-b"] .route-tag')).toHaveText("route 3");
  await page.locator('tr[data-account="claude-b"] .route-tag').click();
  await expect(page).toHaveURL(/accounts#default-route-order$/);
  await expect(strip).toBeInViewport();
  await expect(page.locator('[data-account-group="codex"] [data-provider-switch]')).toContainText("CLI only");
  await expect(page.locator('[data-account-group="antigravity"] [data-provider-switch]')).toContainText("n/a");
  await expect(page.locator('button[role="switch"][data-account-action="set_subscription_switching"]')).toHaveCount(1);
  await expect(page.getByRole("switch", { name: "Claude Code · 4 accounts Switch at a limit" })).toBeVisible();
  await strip.locator("[data-route-order-loops]").click();
  await expect(strip.locator("li", { hasText: "Example Docs" })).toContainText("own list");
  await request.post("/fixture/advance");
  await expect(strip.locator("details")).toHaveAttribute("open", "");
  await noViolations(page);
  await strip.locator("[data-route-order-edit]").click();
  await expect(page.locator("#lp-edit").getByRole("radio", { name: "Default list" })).toBeChecked();
  await expect(page).toHaveURL(/routes#when-a-limit-hits$/);
});

test("a linked order that differs is written only after its review, and keeps routes between providers", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/default-routes-differ");
  await page.reload();
  const names = page.locator("[data-route-order-list] .route-order-name");
  const differ = page.locator("[data-route-order-differ]");
  await expect(names).toHaveText(["claude-b", "codex-a", "claude-a", "Grok Build"]);
  await expect(differ).toContainText("Order differs from the account order");
  await noViolations(page);
  const orders = confirmsOf(page, "set_account_order");
  const prepared = page.waitForRequest((req) => req.url().endsWith("/api/v2/accounts/prepare"));
  await differ.getByRole("button", { name: "Use account order…" }).click();
  expect((await prepared).postDataJSON().ids).toEqual(["acct-1", "acct-2", "acct-3", "acct-5", "acct-6", "acct-7", "acct-4"]);
  await expect(page.locator("#review-confirm")).toBeVisible();
  expect(orders).toHaveLength(0);
  await expect(names).toHaveText(["claude-b", "codex-a", "claude-a", "Grok Build"]);
  await page.locator("#review-confirm").click();
  await expect(differ).toHaveCount(0);
  await expect(names).toHaveText(["claude-a", "codex-a", "claude-b", "Grok Build"]);
});

test("moving an account changes places only with its own provider's accounts", async ({ page, request }) => {
  await open(page, request, "accounts");
  const prepared = page.waitForRequest((req) => req.url().endsWith("/api/v2/accounts/prepare"));
  await page.locator('button[aria-label="Move claude-b down"]').click();
  expect((await prepared).postDataJSON().ids).toEqual(["acct-1", "acct-6", "acct-3", "acct-5", "acct-2", "acct-7", "acct-4"]);
  await expect(page.locator('tr[data-account="claude-b"] [data-autosave-state="order"]')).toHaveText("Saved");
  await expect(page.locator('tr[data-account="codex-a"] .order-btn')).toHaveCount(0);
});

async function enlargeText(page, selector) {
  await page.evaluate((within) => {
    const bars = document.querySelectorAll(within);
    const texts = [...bars].flatMap((bar) => [bar, ...bar.querySelectorAll("*")]);
    const sizes = texts.map((e) => parseFloat(getComputedStyle(e).fontSize));
    texts.forEach((e, i) => (e.style.fontSize = `${sizes[i] * 2}px`));
  }, selector);
}

const phonePages = ["", "work", "accounts", "routes", "memory", "skills", "schedules", "settings"];
for (const [path, enlarged] of phonePages.flatMap((p) => [[p, false], [p, true]])) {
  test(`on a phone the fixed bars never cover the focused control on ${path || "overview"}${enlarged ? " with text at 200%" : ""}`, async ({ page, request }, testInfo) => {
    test.skip(testInfo.project.name !== "phone", "only the phone layout has fixed bars");
    test.slow();
    await open(page, request, path);
    if (enlarged) {
      const before = await page.locator(".phone-top").evaluate((bar) => bar.offsetHeight);
      await enlargeText(page, ".phone-top, .side");
      expect(await page.locator(".phone-top").evaluate((bar) => bar.offsetHeight)).toBeGreaterThan(before + 8);
    }
    const covered = async () =>
      page.evaluate(() => {
        const control = document.activeElement;
        if (!control || control === document.body || control.closest(".phone-top, .side")) return "";
        const box = control.getBoundingClientRect();
        if (control.matches(".skip")) {
          const shown = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
          return shown === control ? "" : "Skip to content";
        }
        const top = document.querySelector(".phone-top").getBoundingClientRect().bottom;
        const bottom = document.querySelector(".side").getBoundingClientRect().top;
        if (box.height > bottom - top || (box.top >= top && box.bottom <= bottom)) return "";
        return (control.getAttribute("aria-label") || control.textContent).trim().slice(0, 60);
      });
    const found = [];
    for (const key of ["Tab", "Shift+Tab"]) {
      for (let i = 0; i < 90; i++) {
        await page.keyboard.press(key);
        const name = await covered();
        if (name) found.push(`${key}: ${name}`);
      }
      await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    }
    expect(found).toEqual([]);
  });
}

test("a control half under the phone's top bar moves clear of it when it takes focus", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.name !== "phone", "only the phone layout has fixed bars");
  await open(page, request, "accounts");
  const followers = page.locator("[data-route-order-loops]");
  const bar = page.locator(".phone-top");
  await page.locator("[data-route-order-edit]").focus();
  await followers.evaluate((e) => {
    const barBottom = document.querySelector(".phone-top").getBoundingClientRect().bottom;
    window.scrollBy(0, e.getBoundingClientRect().top - barBottom + 12);
  });
  expect((await followers.boundingBox()).y).toBeLessThan((await bar.boundingBox()).height);
  await page.keyboard.press("Tab");
  await expect(followers).toBeFocused();
  const top = await bar.boundingBox();
  expect((await followers.boundingBox()).y).toBeGreaterThanOrEqual(top.y + top.height);
});

test("the space kept for the phone's tab bar includes the screen's safe area", async ({ page, request }, testInfo) => {
  test.skip(testInfo.project.name !== "phone", "only the phone layout has fixed bars");
  await open(page, request, "accounts");
  const kept = () =>
    page.evaluate(() => ({
      bar: document.querySelector("nav.side").offsetHeight,
      padding: parseFloat(getComputedStyle(document.documentElement).scrollPaddingBottom),
    }));
  const before = await kept();
  expect(before.padding).toBe(before.bar + 8);
  const session = await page.context().newCDPSession(page);
  await session.send("Emulation.setSafeAreaInsetsOverride", { insets: { bottom: 34, bottomMax: 34 } });
  await expect.poll(async () => (await kept()).bar).toBe(before.bar + 34);
  await expect.poll(async () => (await kept()).padding).toBe(before.bar + 42);
});

const shortScreens = [
  { name: "at 390x330", width: 390, height: 330 },
  { name: "at 390x360", width: 390, height: 360 },
  { name: "at 320 px with text at 200%", width: 320, height: 568, enlarged: true },
];

async function openTallReview(page, request, size) {
  await page.setViewportSize({ width: size.width, height: size.height });
  await open(page, request, "accounts");
  if (size.enlarged) await enlargeText(page, "#review");
  await page.locator('button[role="switch"][data-account-action="set_subscription_switching"]').click();
  await expect(page.locator("#review-confirm")).toBeFocused();
}

async function shownInReview(page, selector) {
  const box = await page.locator(selector).boundingBox();
  const body = await page.locator("#review-body").boundingBox();
  return Boolean(box) && box.height > 0 && box.y >= body.y - 0.5 && box.y + box.height <= body.y + body.height + 0.5;
}

async function reviewOverflow(page) {
  return page.locator("#review-body").evaluate((b) => Math.max(b.scrollWidth - b.clientWidth, b.parentElement.scrollWidth - b.parentElement.clientWidth));
}

const longLoopName = `Example ${"very-long-coordinator-name-".repeat(6)}end`;
for (const action of ["stop", "pause"]) {
  for (const long of [false, true]) {
    test(`the ${action} review shows its limits and button without scrolling at 390x330${long ? " with a long loop name" : ""} @layout`, async ({ page, request }, testInfo) => {
      await page.setViewportSize({ width: 390, height: 330 });
      await open(page, request, "work?loop=k-api");
      const button = page.locator(`.work-detail button[data-action="${action}"]`);
      if (long) {
        await button.evaluate((b, name) => {
          b.dataset.loop = name;
        }, longLoopName);
      }
      await button.click();
      const dialog = page.locator("#review");
      const confirm = dialog.locator("#review-confirm");
      await expect(confirm).toHaveText(action === "stop" ? "Stop" : "Pause");
      await expect(confirm).toBeFocused();
      const body = dialog.locator("#review-body");
      const lines = dialog.locator("#review-lines > li");
      await expect(lines).toHaveCount(2);
      await expect(lines.first()).toContainText(action === "stop" ? "This review cannot confirm that the session stopped." : "Nothing is sent until you resume it.");
      await expect(lines.last()).toContainText(action === "stop" ? "will keep running, and 4 queued messages may run." : "its lanes keep going.");
      expect(await body.evaluate((b) => b.scrollTop)).toBe(0);
      for (const line of ["#review-lines > li:first-child", "#review-lines > li:last-child"]) expect(await shownInReview(page, line)).toBe(true);
      for (const shown of [dialog.locator("#review-title"), confirm, dialog.locator("#review-cancel")]) await expect(shown).toBeInViewport({ ratio: 1 });
      const name = long ? longLoopName : "Example API · Coordinator";
      const title = dialog.locator("#review-title");
      await expect(dialog.getByRole("heading", { name: new RegExp(name.replace(/[.·]/g, ".")) })).toBeVisible();
      if (long) {
        expect(await title.textContent()).toMatch(/^(Stop|Pause) Example .*….*name-end$/);
        expect(await title.evaluate((e) => e.scrollHeight - e.clientHeight)).toBeLessThanOrEqual(2);
      } else {
        await expect(title).toContainText(name);
      }
      const details = dialog.locator("#review-details");
      await expect(details).not.toHaveAttribute("open", "");
      if (!long) {
        expect(await body.evaluate((b) => b.scrollHeight - b.clientHeight)).toBeLessThanOrEqual(0);
        await expect(dialog.locator("#review-more")).toBeHidden();
      }
      await noViolations(page);
      await shoot(page, testInfo, `review-${action}-390x330${long ? "-long" : ""}`);
      await details.locator("summary").click();
      await expect(details).toContainText("Now: Supervising.");
      await expect(details).toContainText("This review expires at");
      if (long) await expect(details.locator("li").first()).toContainText(longLoopName);
      else await expect(details).not.toContainText(name);
    });
  }
}

test.beforeEach(async ({ page }, testInfo) => {
  if (testInfo.project.use.wideFont) await useFont(page, "wide");
});

async function openHoldReview(page, request, { action, all, width, height, enlarged }) {
  await page.setViewportSize({ width, height });
  await open(page, request, all ? "" : "work?loop=k-api");
  if (enlarged) await enlargeText(page, "#review");
  await page.locator(all ? `.bulk-actions [data-action="${action}"][data-key="all"]` : `.work-detail button[data-action="${action}"]`).click();
  await expect(page.locator("#review-confirm")).toBeFocused();
  await expect(page.locator("#review-lines > li")).toHaveCount(2);
  expect(await page.locator("#review-body").evaluate((b) => b.scrollTop)).toBe(0);
  for (const shown of ["#review-title", "#review-cancel", "#review-confirm"]) await expect(page.locator(shown)).toBeInViewport({ ratio: 1 });
  expect(await reviewOverflow(page)).toBeLessThanOrEqual(0);
}

for (const action of ["stop", "pause"]) {
  for (const all of [false, true]) {
    const what = `${action}${all ? " all" : ""}`;
    if (all) {
      test(`the ${what} review shows its limits and buttons without scrolling at 390x330 @layout`, async ({ page, request }, testInfo) => {
        await openHoldReview(page, request, { action, all, width: 390, height: 330 });
        for (const line of ["first", "last"]) expect(await shownInReview(page, `#review-lines > li:${line}-child`)).toBe(true);
        expect(await page.locator("#review-body").evaluate((b) => b.scrollHeight - b.clientHeight)).toBeLessThanOrEqual(0);
        await expect(page.locator("#review-lines > li").first()).toContainText(`2 loops are left out, not ${action === "stop" ? "stopped" : "paused"} (1 mid-check, 1 unreadable).`);
        await expect(page.locator("#review-details")).toContainText("loops:");
        for (const name of ["example-notes", "example-docs"]) await expect(page.locator("#review-details")).toContainText(`${name} will not be`);
        await noViolations(page);
        await shoot(page, testInfo, `review-${action}-all-390x330`);
        await page.locator("#review-confirm").click();
        const said = page.locator("#review").getByText(`2 loops were left out and not ${action === "stop" ? "stopped" : "paused"} (1 mid-check, 1 unreadable).`);
        await expect(said).toBeInViewport();
      });
    }

    const tooLong = all && action === "stop";
    test(`the ${what} review shows ${tooLong ? "its first limit and says there is more" : "both limits"} without scrolling at 390x844 with text at 200% @layout`, async ({ page, request }) => {
      await openHoldReview(page, request, { action, all, width: 390, height: 844, enlarged: true });
      if (tooLong) await expect(page.locator("#review-more")).toBeInViewport({ ratio: 1 });
      for (const line of tooLong ? ["first"] : ["first", "last"]) expect(await shownInReview(page, `#review-lines > li:${line}-child`)).toBe(true);
    });

    test(`the ${what} review starts its limits in view at 390x330 with text at 200% in a wide font and scrolls to the rest @layout`, async ({ page, request }, testInfo) => {
      await useFont(page, "wide");
      await openHoldReview(page, request, { action, all, width: 390, height: 330, enlarged: true });
      const rowsInView = await page.locator("#review-lines").evaluate((list) => {
        const range = document.createRange();
        range.selectNodeContents(list);
        const fold = document.getElementById("review-body").getBoundingClientRect().bottom;
        return new Set([...range.getClientRects()].filter((r) => r.height < 80 && r.bottom <= fold + 1).map((r) => Math.round(r.top))).size;
      });
      expect(rowsInView).toBeGreaterThanOrEqual(2);
      const more = page.locator("#review-more");
      await expect(more).toHaveText("More below");
      await expect(more).toBeInViewport({ ratio: 1 });
      if (!all) await expect(page.locator("#review-details")).toContainText("Loop name: example-api");
      if (all) {
        const countInView = await page.locator("#review-lines > li").first().evaluate((line) => {
          const text = line.firstChild.nodeType === Node.TEXT_NODE ? line.firstChild : line.querySelector("*").firstChild;
          const range = document.createRange();
          range.setStart(text, 0);
          range.setEnd(text, text.data.indexOf(" ("));
          return range.toString() + (range.getBoundingClientRect().bottom <= document.getElementById("review-body").getBoundingClientRect().bottom + 1 ? " in view" : " cut off");
        });
        expect(countInView).toBe(`2 loops are left out, not ${action === "stop" ? "stopped" : "paused"} in view`);
      }
      await shoot(page, testInfo, `review-${action}${all ? "-all" : ""}-390x330-200`);
      for (let i = 0; i < 20 && !(await shownInReview(page, "#review-details summary")); i++) {
        await page.keyboard.press("ArrowDown");
        await page.waitForTimeout(40);
      }
      await expect(page.locator("#review-details summary")).toBeInViewport();
      await expect(page.locator("#review-confirm")).toBeFocused();
      await noViolations(page);
    });
  }
}

test("the pause all review fits at 390x330 with text at 200% in a condensed font, so it shows no cue @layout", async ({ page, request }) => {
  await useFont(page, "condensed");
  await openHoldReview(page, request, { action: "pause", all: true, width: 390, height: 330, enlarged: true });
  expect(await page.locator("#review-body").evaluate((b) => b.scrollHeight - b.clientHeight)).toBeLessThanOrEqual(0);
  await expect(page.locator("#review-more")).toBeHidden();
  for (const line of ["first", "last"]) expect(await shownInReview(page, `#review-lines > li:${line}-child`)).toBe(true);
  await expect(page.locator("#review-lines > li").first()).toContainText("2 loops are left out, not paused (1 mid-check, 1 unreadable).");
});

const longConfirmLabels = {
  "the longest fixed label": "Confirm stronger route on this device",
  "a sign-in label": "Start provider sign-in",
  "a label with the longest loop name core sends": `Approve and create ${longLoopName.slice(0, 120)}`,
};
for (const [kind, label] of Object.entries(longConfirmLabels)) {
  test(`${kind} keeps Cancel next to confirm and both inside the review at 320x568 with text at 200% in a wide font @layout`, async ({ page, request }) => {
    await useFont(page, "wide");
    await page.setViewportSize({ width: 320, height: 568 });
    await open(page, request, "work?loop=k-api");
    await enlargeText(page, "#review");
    await page.locator('.work-detail button[data-action="stop"]').click();
    const confirm = page.locator("#review-confirm");
    await expect(confirm).toBeFocused();
    await confirm.evaluate((button, text) => {
      button.textContent = text;
    }, label);
    const dialog = await page.locator("#review").boundingBox();
    const boxes = [];
    for (const id of ["#review-cancel", "#review-confirm"]) {
      const box = await page.locator(id).boundingBox();
      expect(box.x).toBeGreaterThanOrEqual(dialog.x - 0.5);
      expect(box.x + box.width).toBeLessThanOrEqual(dialog.x + dialog.width + 0.5);
      await expect(page.locator(id)).toBeInViewport({ ratio: 1 });
      boxes.push(box);
    }
    const [cancel, ok] = boxes;
    const beside = Math.abs(cancel.y - ok.y) < 1 && ok.x - (cancel.x + cancel.width) >= 0 && ok.x - (cancel.x + cancel.width) <= 9;
    const above = cancel.y + cancel.height <= ok.y && ok.y - (cancel.y + cancel.height) <= 9;
    expect(beside || above).toBe(true);
    expect(await page.locator("#review .dialog-actions").evaluate((row) => row.scrollWidth - row.clientWidth)).toBeLessThanOrEqual(0);
    if (!label.includes(longLoopName.slice(0, 20))) expect(await confirm.evaluate((button) => button.scrollHeight - button.clientHeight)).toBeLessThanOrEqual(1);
    await expect(confirm).toHaveAccessibleName(label);
  });
}

for (const enlarged of [false, true]) {
  test(`a cut stop title keeps the end that tells loops apart at 390x330${enlarged ? " with text at 200%" : ""} @layout`, async ({ page, request }, testInfo) => {
    await page.setViewportSize({ width: 390, height: 330 });
    await open(page, request, "work?loop=k-api");
    if (enlarged) await enlargeText(page, "#review");
    const name = `Example Notes ${enlarged ? "" : "with a much longer project name than usual, ".repeat(2)}· Coordinator 2 (Codex)`;
    const button = page.locator('.work-detail button[data-action="stop"]');
    await button.evaluate((b, value) => {
      b.dataset.loop = value;
    }, name);
    await button.click();
    await expect(page.locator("#review-confirm")).toBeFocused();
    const title = page.locator("#review-title");
    await expect(title).toBeInViewport({ ratio: 1 });
    expect(await title.textContent()).toMatch(/^Stop Example.*2 \(Codex\)$/);
    expect(await title.evaluate((e) => e.scrollHeight - e.clientHeight)).toBeLessThanOrEqual(2);
    await expect(page.getByRole("heading", { name: `Stop ${name}` })).toBeVisible();
    expect(await reviewOverflow(page)).toBeLessThanOrEqual(0);
    const id = page.locator("#review-subtitle");
    await expect(id).toHaveText("Loop name: example-api");
    await expect(id).toBeInViewport({ ratio: 1 });
    await noViolations(page);
    await shoot(page, testInfo, `review-stop-390x330-name${enlarged ? "-200" : ""}`);
  });
}

test("names that differ only in the middle are cut alike, and the loop's own name shows beside the cut title @layout", async ({ page, request }) => {
  await page.setViewportSize({ width: 390, height: 330 });
  await open(page, request, "work?loop=k-api");
  const shown = [];
  for (const middle of ["alpha", "beta"]) {
    const name = `Example Notes with a much longer project name than usual for ${middle}, with a much longer project name than usual · Coordinator 2 (Codex)`;
    const button = page.locator('.work-detail button[data-action="stop"]');
    await button.evaluate((b, value) => {
      b.dataset.loop = value;
    }, name);
    await button.click();
    await expect(page.locator("#review-confirm")).toBeFocused();
    const id = page.locator("#review-subtitle");
    await expect(id).toHaveText("Loop name: example-api");
    await expect(id).toBeInViewport({ ratio: 1 });
    await expect(page.locator("#review-details li").first()).toHaveText(`Stop ${name}`);
    shown.push(await page.locator("#review-title").textContent());
    await page.keyboard.press("Escape");
    await expect(page.locator("#review")).not.toHaveAttribute("open", "");
  }
  expect(shown[0]).toContain("…");
  expect(shown[0]).toBe(shown[1]);
});

test("a lane action review closed at its end opens again at its title", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api&lane=docs-page");
  const approve = page.locator('[data-wt-pending-card="perm-1"]').getByRole("button", { name: "Approve…" });
  const dialog = page.locator("#review");
  const body = dialog.locator("#review-body");
  await approve.click();
  await expect(dialog.locator("#review-confirm")).toBeFocused();
  await page.setViewportSize({ width: 320, height: 256 });
  await enlargeText(page, "#review");
  await body.evaluate((b) => b.scrollTo(0, b.scrollHeight));
  expect(await body.evaluate((b) => b.scrollTop)).toBeGreaterThan(40);
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await approve.click();
  await expect(dialog.locator("#review-lines")).toContainText("Option:");
  await expect(dialog.locator("#review-confirm")).toBeEnabled();
  expect(await body.evaluate((b) => b.scrollTop)).toBe(0);
});

test("a lane action review after a cut stop review keeps none of its title rules", async ({ page, request }) => {
  await open(page, request, "work?loop=k-api&lane=docs-page");
  const dialog = page.locator("#review");
  await dialog.evaluate((d) => {
    d.classList.add("review-hold", "review-tight");
    d.querySelector("#review-title").setAttribute("aria-label", "Stop example-loop");
  });
  await page.locator('[data-wt-pending-card="perm-1"]').getByRole("button", { name: "Approve…" }).click();
  await expect(dialog.locator("#review-lines")).toContainText("Option:");
  await expect(dialog).not.toHaveClass(/review-(hold|tight)/);
  await expect(dialog.locator("#review-title")).not.toHaveAttribute("aria-label");
});

test("a tall review closed at its end opens again at its title", async ({ page, request }) => {
  await openTallReview(page, request, { width: 320, height: 256, enlarged: true });
  const dialog = page.locator("#review");
  const body = dialog.locator("#review-body");
  const position = () => body.evaluate((b) => b.scrollTop);
  for (let i = 0; i < 2; i++) {
    expect(await position()).toBe(0);
    await body.evaluate((b) => b.scrollTo(0, b.scrollHeight));
    await expect(dialog.locator("#review-more")).toBeHidden();
    expect(await position()).toBeGreaterThan(100);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await page.locator('button[role="switch"][data-account-action="set_subscription_switching"]').click();
    await expect(dialog.locator("#review-confirm")).toBeFocused();
  }
  expect(await position()).toBe(0);
  await expect(dialog.locator("#review-more")).toHaveText("1 caveat below");
});

for (const size of shortScreens) {
  test(`a tall review opens at its title and says what is still below ${size.name}`, async ({ page, request }, testInfo) => {
    await openTallReview(page, request, size);
    const dialog = page.locator("#review");
    const body = dialog.locator("#review-body");
    const confirm = dialog.locator("#review-confirm");
    const more = dialog.locator("#review-more");
    expect(await body.evaluate((b) => b.scrollTop)).toBe(0);
    for (const shown of [dialog.locator("#review-title"), confirm, more]) await expect(shown).toBeInViewport({ ratio: 1 });
    await expect(more).toHaveText("1 caveat below");
    await expect(confirm).toBeEnabled();
    await expect(confirm).toHaveAccessibleDescription("1 caveat below");
    await expect(dialog.locator("#review-read-status")).toHaveText("1 caveat below");
    expect(await reviewOverflow(page)).toBeLessThanOrEqual(0);
    const actions = await dialog.locator(".dialog-actions").boundingBox();
    expect(actions.height).toBeLessThan((await dialog.boundingBox()).height / 2);
    if (!size.enlarged) expect((await dialog.locator("#review-cancel").boundingBox()).y).toBe((await confirm.boundingBox()).y);
    await noViolations(page);
    await shoot(page, testInfo, `review-more-${size.width}x${size.height}`);

    const confirms = confirmsOf(page, "set_subscription_switching");
    await page.keyboard.press("Shift+Tab");
    await page.keyboard.press("Shift+Tab");
    await expect(more).toBeFocused();
    for (let i = 0; i < 20 && (await more.isVisible()); i++) {
      await page.keyboard.press("Enter");
      await page.waitForTimeout(60);
    }
    await expect(more).toBeHidden();
    await expect(body).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(dialog).toBeVisible();
    expect(confirms).toHaveLength(0);
    await expect(confirm).toHaveAccessibleDescription("");
    await expect(dialog.locator("#review-read-status")).toHaveText("End of the review.");
    const end = await dialog.locator("#review-lines li").last().boundingBox();
    expect(end.y + end.height).toBeLessThanOrEqual((await dialog.locator(".dialog-actions").boundingBox()).y + 0.5);
    await noViolations(page);
    await page.keyboard.press("Home");
    await expect(more).toHaveText("1 caveat below");
    await confirm.focus();
    for (let i = 0; i < 20 && (await more.isVisible()); i++) {
      await page.keyboard.press("PageDown");
      await page.waitForTimeout(60);
    }
    await expect(more).toBeHidden();
    await expect(confirm).toBeFocused();
    await expect(body).toHaveAccessibleName("Turn on subscription switching?");
    await expect(body).toHaveRole("region");
    expect(confirms).toHaveLength(0);
  });

  test(`a refused confirm shows its reason above the review's buttons ${size.name}`, async ({ page, request }) => {
    await openTallReview(page, request, size);
    const text = "The router service could not be installed. Nothing was changed.";
    await page.route("**/api/v2/accounts/confirm", (route) =>
      route.fulfill({ json: { schemaVersion: 1, result: { outcome: "refused", text } } }),
    );
    await page.locator("#review-confirm").click();
    await expect(page.locator("#review-result")).toHaveText(text);
    await expect.poll(() => shownInReview(page, "#review-result")).toBe(true);
  });
}

test("a review shows a long name, a path and a command exactly, with no added hyphen and no overflow", async ({ page, request }) => {
  const lines = [
    "Account administration-documentation-configuration continues in documentation configuration.",
    "Reads /home/example/projects/administration/documentation/configuration-reference.md",
    "Runs looptender init --directory /home/example/administration --succeeds example-documentation-loop",
  ];
  await page.route("**/api/v2/accounts/prepare", async (route) => {
    const response = await route.fetch();
    const reply = await response.json();
    if (reply.preview) {
      reply.preview.title = "Turn on subscription switching for administration-documentation-configuration?";
      reply.preview.lines = lines.map((t) => [{ t }]);
      delete reply.preview.caveats;
    }
    await route.fulfill({ response, json: reply });
  });
  for (const enlarged of [false, true]) {
    await openTallReview(page, request, { width: 320, height: 568, enlarged });
    const body = page.locator("#review-body");
    expect(await page.locator("#review-lines li").allInnerTexts()).toEqual(lines);
    expect(await reviewOverflow(page)).toBeLessThanOrEqual(0);
    await page.setViewportSize({ width: 320, height: 2400 });
    await expect(page.locator("#review-more")).toBeHidden();
    const drawnWith = async (hyphens) => {
      await page.locator("#review").evaluate((d, value) => {
        for (const e of [d, ...d.querySelectorAll("*")]) e.style.hyphens = value;
      }, hyphens);
      return body.screenshot({ animations: "disabled" });
    };
    await drawnWith("none");
    await drawnWith("auto");
    const exact = await drawnWith("none");
    await drawnWith("auto");
    expect((await drawnWith("")).equals(exact)).toBe(true);
    await page.locator("#review").evaluate((d) => {
      for (const e of d.querySelectorAll("h2, li, button")) e.style.letterSpacing = "6px";
    });
    expect(await reviewOverflow(page)).toBeLessThanOrEqual(0);
  }
});

test("a review whose core marks no caveat says only that there is more, and one that fits says nothing", async ({ page, request }) => {
  await page.route("**/api/v2/accounts/prepare", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    if (body.preview) delete body.preview.caveats;
    await route.fulfill({ response, json: body });
  });
  await openTallReview(page, request, shortScreens[0]);
  await expect(page.locator("#review-more")).toHaveText("More below");
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.locator("#review-more")).toBeHidden();
  await expect(page.locator("#review-confirm")).toHaveAccessibleDescription("");
});

test("on a short screen the default login step shows its refusal and keeps its focused button clear", async ({ page, request }) => {
  await page.setViewportSize({ width: 390, height: 500 });
  await open(page, request, "accounts");
  await request.post("/fixture/default-login?value=missing");
  await page.locator('button[role="switch"][data-account-action="set_subscription_switching"]').click();
  await expect(page.locator("#review-remedy")).toBeVisible();
  const asNew = page.locator('#review-remedy-options input[value="new"]');
  if (await asNew.count()) await asNew.check();
  await page.locator("#review-remedy-name").fill("");
  await page.locator("#review-remedy-go").click();
  await expect(page.locator("#review-result")).toHaveText("Enter a name.");
  await expect.poll(() => shownInReview(page, "#review-result")).toBe(true);
  await page.setViewportSize({ width: 390, height: 360 });
  await page.locator("#review-body").evaluate((b) => b.scrollTo(0, 0));
  await page.locator("#review-remedy-name").focus();
  await page.keyboard.press("Tab");
  await expect(page.locator("#review-remedy-go")).toBeFocused();
  expect(await shownInReview(page, "#review-remedy-go")).toBe(true);
  await page.setViewportSize({ width: 390, height: 330 });
  await page.locator("#review-body").evaluate((b) => b.scrollTo(0, 0));
  const more = page.locator("#review-more");
  await expect(more).toBeVisible();
  await more.focus();
  for (let i = 0; i < 20 && (await more.isVisible()); i++) {
    await page.keyboard.press("Enter");
    await page.waitForTimeout(60);
  }
  await expect(more).toBeHidden();
  await expect(page.locator("#review-body")).toBeFocused();
});

test("on a short screen a re-auth result is shown above the review's buttons", async ({ page, request }) => {
  await page.setViewportSize({ width: 390, height: 360 });
  await open(page, request, "accounts");
  await page.locator('tr[data-account="codex-a"] [data-account-action="reauth"]').click();
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review-reauth")).toBeVisible();
  await expect(page.locator("#review-result")).not.toBeEmpty();
  await expect.poll(() => shownInReview(page, "#review-result")).toBe(true);
});

test("the review's text never reaches the rows its buttons are in", async ({ page, request }) => {
  await openTallReview(page, request, shortScreens[0]);
  const body = page.locator("#review-body");
  for (let height = 326; height <= 336; height++) {
    await page.setViewportSize({ width: 390, height });
    for (let top = 0; top <= 48; top += 8) {
      const gap = await body.evaluate((b, y) => {
        b.scrollTo(0, y);
        const actions = b.parentElement.querySelector(".dialog-actions");
        const clipped = getComputedStyle(b).overflowY !== "visible" && !actions.contains(b) && !b.contains(actions);
        return clipped ? actions.getBoundingClientRect().top - b.getBoundingClientRect().bottom : -1;
      }, top);
      expect(gap, `at ${height} px, scrolled ${top}`).toBeGreaterThanOrEqual(0);
    }
  }
});

test("an empty default route order is one state, and loops say they wait", async ({ page, request }, testInfo) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await request.post("/fixture/routes-empty");
  await page.goto(studio + "routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-routes-standard-chip]")).toHaveText("Empty");
  await expect(page.locator("[data-routes-followers]")).toHaveText(/^\d+ loops? following · Linked to account order · nothing to order yet$/);
  await expect(page.locator("[data-routes-standard-body]")).toHaveText("No routes yet.");
  await expect(page.getByText("Not configured")).toHaveCount(0);
  await expect(page.getByText("Default route order active")).toHaveCount(0);
  await expect(page.locator('[data-route-loop="k-api"] [data-at-limit]')).toContainText("waits for reset · no other route");
  await shoot(page, testInfo, "routes-empty-order");
  await noViolations(page);
  await page.goto(studio + "accounts");
  await expect(page.locator("[data-route-order-loops]")).toHaveText("3 loops follow · 3 don't");
});

test("at-limit notes open, and each kind keeps its chip on the live Routes page", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await page.goto(studio + "?loop=k-api");
  const detail = page.locator(".loop-detail [data-at-limit]");
  await detail.locator("button.note").click();
  await expect(detail.locator(".note-pop")).toBeVisible();
  await expect(detail.locator(".note-pop")).toContainText("It moves before the limit, at 85% use");
  await page.keyboard.press("Escape");

  await page.goto(studio + "routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  const card = page.locator('[data-route-loop="k-api"] [data-at-limit]');
  await expect(card.locator(".chip")).toHaveClass(/\bgood\b/);
  await card.locator("button.note").click();
  await expect(page.locator("#route-at-limit-k-api")).toBeVisible();
  await page.keyboard.press("Escape");

  await request.post("/fixture/new-thread-cap");
  await page.reload();
  await expect(card.locator(".chip")).toHaveText("holds for you · new-thread cap used");
  await expect(card.locator(".chip")).toHaveClass(/\battn\b/);

  await request.post("/fixture/reset");
  await request.post("/fixture/routes-empty");
  await page.reload();
  await expect(card.locator(".chip")).toHaveText("waits for reset · no other route");
  await expect(card.locator(".chip")).toHaveClass(/\blimit\b/);
});

test("a person adds a route to an empty default route order and to a loop's own list", async ({ page, request }, testInfo) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await request.post("/fixture/routes-empty");
  await page.goto(studio + "routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator('[data-route-add-reason="follows_standard"]')).toHaveCount(0);
  const bbWhy = page.locator('[data-route-loop="k-docs"] [data-route-add-reason="conversation_loop"]');
  await expect(bbWhy.locator(".routes-add-reason-text")).toHaveText("Add route · BB thread: use the router");
  const whyButton = bbWhy.getByRole("button", { name: "Why: Add route · BB thread: use the router" });
  const whyPop = bbWhy.locator(".note-pop");
  await expect(whyPop).toBeHidden();
  await whyButton.focus();
  await page.keyboard.press("Enter");
  await expect(whyPop).toBeVisible();
  await expect(whyPop).toHaveText(/subscription switching/);
  await page.keyboard.press("Escape");
  await expect(whyPop).toBeHidden();
  await whyButton.click();
  await expect(whyPop).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(whyPop).toBeHidden();
  await expect(page.locator('[data-route-add-open="k-docs"]')).toHaveCount(0);

  const toggle = page.locator('[data-route-add-open="standard"]');
  await toggle.click();
  await expect(toggle).toHaveText("Close add route");
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  const form = page.locator('[data-route-add-form="standard"]');
  await expect(form).toBeVisible();
  await expect(form.locator(".routes-add-title")).toHaveText("Add a route to the default route order");
  await expect(form.locator('select[name="account"]')).toBeFocused();
  await expect(form.locator('select[name="account"] option[value="acct-7"]')).toHaveCount(0);
  await expect(form.locator(".routes-add-note")).toHaveText("1 metered or local account not listed: metered and local routes are added with looptender routes add --billing for now.");
  await form.locator('select[name="account"]').selectOption("acct-2");
  await expect(form.locator('input[name="limit"]')).toHaveValue("");
  await form.locator('[data-route-add-review="standard"]').click();
  await expect(form.locator(".routes-add-error")).toHaveText("Model: enter a plain name.");
  await expect(form.locator('input[name="model"]')).toHaveAttribute("aria-invalid", "true");
  await expect(form.locator('input[name="model"]')).toHaveAttribute("aria-describedby", await form.locator(".routes-add-error").getAttribute("id"));
  await expect(form.locator('input[name="model"]')).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(form).toBeHidden();
  await expect(toggle).toBeFocused();
  await expect(toggle).toHaveText("+ Add route…");

  await toggle.click();
  await form.locator('select[name="account"]').selectOption("acct-2");
  await form.locator('input[name="model"]').fill("claude-sonnet-5-5");
  await expect(form.locator('input[name="model"]')).not.toHaveAttribute("aria-invalid", "true");
  await form.locator('select[name="effort"]').selectOption("medium");
  await form.locator('input[name="limit"]').fill("claude-pro-b");
  const selects = await form.locator("select").evaluateAll((list) =>
    list.map((select) => {
      const box = select.getBoundingClientRect();
      const field = select.parentElement.getBoundingClientRect();
      return {
        name: select.name,
        endSpace: parseFloat(getComputedStyle(select).paddingInlineEnd),
        inside: box.width > 0 && box.right <= field.right + 0.5 && box.right <= document.documentElement.clientWidth,
      };
    }),
  );
  expect(selects).toEqual([
    { name: "account", endSpace: 34, inside: true },
    { name: "effort", endSpace: 34, inside: true },
  ]);
  await form.scrollIntoViewIfNeeded();
  await form.evaluate((node) => window.scrollTo(0, node.getBoundingClientRect().top + window.scrollY - 80));
  await shootPart(form, testInfo, "routes-add-form");
  await form.locator('[data-route-add-review="standard"]').click();
  const dialog = page.locator("#review");
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("Add a route to the default route order");
  await shootPart(dialog, testInfo, "routes-add-review");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator("[data-routes-standard-chip]")).not.toHaveText("Empty");
  await expect(page.locator('[data-standard-rank="1"]')).toContainText("claude-sonnet-5-5");

  await page.locator('[data-route-add-open="k-batch"]').click();
  const loopForm = page.locator('[data-route-add-form="k-batch"]');
  await expect(loopForm).toBeVisible();
  await expect(loopForm.locator(".routes-add-title")).toHaveText("Add a route to Nightly report's own list");
  await expect(loopForm.locator('select[name="effort"]')).toHaveValue("");
  await loopForm.locator('select[name="account"]').selectOption("acct-3");
  await loopForm.locator('input[name="model"]').fill("gpt-5.3-codex");
  await loopForm.locator('input[name="limit"]').fill("codex-plus-a");
  await loopForm.locator('[data-route-add-review="k-batch"]').click();
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-title")).toContainText("Add a route to Nightly report");
  await page.locator("#review-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(page.locator('[data-route-loop="k-batch"]')).toContainText("Own route list");
  await page.evaluate(() => window.scrollTo(0, 0));
  await noViolations(page);
});

test("a loop's detail opens its own routes, where a person adds one after a review", async ({ page, request }, testInfo) => {
  await open(page, request, "?loop=k-batch");
  await request.post("/fixture/limits-plan?value=older");
  const link = page.locator(".loop-detail [data-loop-routes-edit]");
  await expect(link).toHaveText("Edit routes…");
  await link.scrollIntoViewIfNeeded();
  await shootView(page, testInfo, "loop-detail-edit-routes");
  await link.click();
  await expect(page).toHaveURL(/\/routes\?loop=k-batch$/);
  const row = page.locator('[data-route-loop="k-batch"]');
  await expect(row).toHaveAttribute("aria-current", "true");
  await expect(row).toBeInViewport();
  await expect(row.locator(".routes-loop-name")).toBeFocused();
  await expect(page.locator("[data-route-loop][aria-current]")).toHaveCount(1);
  await expect(page.locator("[data-no-such-loop]")).toHaveCount(0);
  await shootView(page, testInfo, "routes-one-loop");
  await noViolations(page);

  await page.keyboard.press("Tab");
  while (!(await page.evaluate(() => document.activeElement.matches("[data-route-add-open]")))) await page.keyboard.press("Tab");
  await expect(row.locator("[data-route-add-open]")).toBeFocused();
  await page.keyboard.press("Enter");
  const form = row.locator("[data-route-add-form]");
  await form.locator('select[name="account"]').selectOption("acct-3");
  await form.locator('input[name="model"]').fill("gpt-5.3-codex");
  await form.locator('input[name="limit"]').fill("codex-plus-a");
  await form.locator("[data-route-add-review]").click();
  await expect(page.locator("#review-title")).toContainText("Add a route to Nightly report");
  await shootView(page, testInfo, "routes-one-loop-review");
  await expect(row).not.toContainText("Own route list");
  await page.locator("#review-confirm").click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(row).toContainText("Own route list");
  await expect(row).toHaveAttribute("aria-current", "true");
});

test("a routes address for one loop shows a retired loop, a BB loop's reason, or says there is no such loop", async ({ page, request }, testInfo) => {
  await openOld(page, request, "routes?loop=k-old");
  const old = page.locator('[data-route-loop="k-old"]');
  await expect(old).toHaveAttribute("aria-current", "true");
  await expect(old).toBeInViewport();
  await page.getByRole("checkbox", { name: /Show retired/ }).click();
  await expect(old).toHaveCount(0);

  await page.goto(studio + "routes?loop=k-docs");
  const bb = page.locator('[data-route-loop="k-docs"]');
  await expect(bb).toHaveAttribute("aria-current", "true");
  await expect(bb.locator('[data-route-add-reason="conversation_loop"]')).toBeVisible();

  await page.goto(studio + "routes?loop=k-missing");
  const missing = page.locator("[data-no-such-loop]");
  await expect(missing).toHaveText("No such loop. Showing all loops.");
  await expect(page.locator("[data-route-loop][aria-current]")).toHaveCount(0);
  await expect(page.locator("[data-route-loop]").first()).toBeVisible();
  await expect(missing).toBeInViewport();
  await shootView(page, testInfo, "routes-no-such-loop");
  await noViolations(page);

  await page.goto(studio + "routes");
  await expect(page.locator('[data-route-loop="k-batch"] [data-route-add-open]')).toBeVisible();
  await expect(page.locator("[data-no-such-loop], [data-route-loop][aria-current]")).toHaveCount(0);
});

test("a loop's detail offers Edit routes only where a person can change them", async ({ page, request }) => {
  for (const setup of ["person?value=false", "changes?value=remote", "changes?value=controls", "changes?value=off"]) {
    await open(page, request, "?loop=k-batch");
    const link = page.locator(".loop-detail [data-loop-routes-edit]");
    await expect(link).toBeVisible();
    await request.post(`/fixture/${setup}`);
    await page.reload();
    await expect(page.locator(".loop-detail .route-mode-chip")).toBeVisible();
    await expect(link).toBeHidden();
  }
});

test("adding a route pre-fills the limit label used on that account, and shows a refusal and a review again", async ({ page, request }, testInfo) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await page.goto(studio + "routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await page.locator('[data-route-add-open="standard"]').click();
  const form = page.locator('[data-route-add-form="standard"]');
  await form.locator('select[name="account"]').selectOption("acct-2");
  await expect(form.locator('input[name="limit"]')).toHaveValue("claude-pro-b");
  await form.locator('select[name="account"]').selectOption("acct-6");
  await expect(form.locator('input[name="limit"]')).toHaveValue("");

  await page.route("**/api/v2/routes/prepare", (route) => {
    const body = JSON.parse(route.request().postData() || "{}");
    body.account = "acct-7";
    return route.continue({ postData: JSON.stringify(body) });
  });
  await form.locator('input[name="model"]').fill("claude-sonnet-5-5");
  await form.locator('input[name="limit"]').fill("claude-metered");
  await form.locator('[data-route-add-review="standard"]').click();
  const dialog = page.locator("#review");
  await expect(dialog.locator("#review-result")).toHaveText("This account is recorded as metered or local. Metered and local routes are added with `looptender routes add --billing` for now. Nothing was changed.");
  await shootPart(dialog, testInfo, "routes-add-refused");
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await page.unroute("**/api/v2/routes/prepare");

  await form.locator('select[name="account"]').selectOption("acct-2");
  await form.locator('input[name="limit"]').fill("claude-pro-other");
  await form.locator('[data-route-add-review="standard"]').click();
  await expect(page.locator("#review-confirm")).toHaveText("Add route");
  await expect(page.locator("#review-lines")).toContainText(/Order before: 1\. [^,]+ on [^,]+,/);
  await expect(page.locator("#review-summary")).toHaveText("Warning: routes already on claude-b use the limit label claude-pro-b, not claude-pro-other. Different labels record separate limits; use the same label if these routes share one.");
  await expect(page.locator("#review-lines")).not.toContainText("Warning");
  await expect(page.locator("#review-lines")).toContainText("Grok Build · grok-build,");
  await expect(page.locator("#review-lines")).not.toContainText("on Grok Build");
  await request.post("/fixture/reset");
  await page.locator("#review-confirm").click();
  await expect(dialog.locator("#review-result")).toContainText("Review again");
  await expect(page.locator("#review-confirm")).toHaveText("Review again");
});

test("add route keeps a slash in the reviewed and saved model on both lists", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await request.post("/fixture/routes-empty");
  await page.goto(studio + "routes");
  const dialog = page.locator("#review");
  let confirmCalls = 0;
  page.on("request", (req) => {
    if (req.url().endsWith("/api/v2/routes/confirm")) confirmCalls++;
  });
  for (const [key, account, model, row] of [
    ["standard", "acct-2", "example-org/example-model", '[data-standard-rank="1"]'],
    ["k-batch", "acct-3", "example-org/batch-model", '[data-route-loop="k-batch"] .routes-fb-label'],
  ]) {
    await page.locator(`[data-route-add-open="${key}"]`).click();
    const form = page.locator(`[data-route-add-form="${key}"]`);
    await form.locator('select[name="account"]').selectOption(account);
    await form.locator('input[name="limit"]').fill("pool-a");
    const review = form.locator("[data-route-add-review]");
    async function previewModel(value) {
      await form.locator('input[name="model"]').fill(value);
      const [prepared] = await Promise.all([
        page.waitForResponse("**/api/v2/routes/prepare"),
        review.click(),
      ]);
      await expect(dialog.locator("#review-lines")).toContainText(`Model: ${value}. Effort:`);
      const { preview } = await prepared.json();
      expect(Boolean(preview?.form)).toBe(true);
      return preview.form;
    }

    async function savedModels() {
      const response = await request.get("/s/dev/api/v2/routes");
      expect(response.ok()).toBe(true);
      const { standard, loops } = await response.json();
      const list = key === "standard" ? standard : loops.find((loop) => loop.key === key);
      return list.routes.map((route) => route.model);
    }

    const before = confirmCalls;
    const cancelled = await previewModel(`example-org/cancelled-${key}`);
    await page.locator("#review-cancel").click();
    await expect(dialog).toBeHidden();
    expect(confirmCalls).toBe(before);
    expect(await savedModels()).toEqual([]);

    const current = await previewModel(model);
    expect(current !== cancelled).toBe(true);
    const [confirmation] = await Promise.all([
      page.waitForRequest("**/api/v2/routes/confirm"),
      page.locator("#review-confirm").click(),
    ]);
    const submitted = await confirmation.headerValue("X-Keepgoing-Form");
    expect(submitted === current).toBe(true);
    await expect(dialog).toBeHidden();
    await expect(page.locator(row).filter({ hasText: model })).toBeVisible();
    expect(confirmCalls).toBe(before + 1);
    expect(await savedModels()).toEqual([model]);
  }
});

test("add route form rejects invalid inputs before review via keyboard and pointer", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await request.post("/fixture/route-add-efforts?value=older");
  await page.goto(studio + "routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  let prepareCalls = 0;
  await page.route("**/api/v2/routes/prepare", (route) => {
    prepareCalls++;
    return route.continue();
  });

  await page.locator('[data-route-add-open="standard"]').click();
  const form = page.locator('[data-route-add-form="standard"]');
  const err = form.locator(".routes-add-error");
  const model = form.locator('input[name="model"]');
  const effort = form.locator('input[name="effort"]');
  const limit = form.locator('input[name="limit"]');
  const at = form.locator('input[name="at"]');
  const reviewBtn = form.locator('[data-route-add-review="standard"]');
  const dialog = page.locator("#review");

  await form.locator('select[name="account"]').selectOption("acct-2");
  await expect(limit).toHaveValue("claude-pro-b");

  await model.fill("-model");
  await reviewBtn.click();
  await expect(err).toHaveText("Model: cannot start with a hyphen.");
  await expect(model).toHaveAttribute("aria-invalid", "true");
  await expect(model).toBeFocused();
  await expect(dialog).toBeHidden();
  expect(prepareCalls).toBe(0);

  await model.fill("m".repeat(129));
  await model.press("Enter");
  await expect(err).toHaveText("Model: at most 128 bytes.");
  await expect(model).toHaveAttribute("aria-invalid", "true");
  await expect(dialog).toBeHidden();
  expect(prepareCalls).toBe(0);

  await model.fill("org/my model");
  await reviewBtn.click();
  await expect(err).toHaveText("Model: plain name without spaces or control characters.");
  await expect(model).toHaveAttribute("aria-invalid", "true");
  expect(prepareCalls).toBe(0);

  await model.fill("org/model");
  await effort.fill("high/max");
  await effort.press("Enter");
  await expect(err).toHaveText("Effort: plain name without spaces, slashes, or control characters.");
  await expect(effort).toBeFocused();
  expect(prepareCalls).toBe(0);

  await model.fill("claude-sonnet-4-5@20250929");
  await effort.fill("-high");
  await reviewBtn.click();
  await expect(err).toHaveText("Effort: cannot start with a hyphen.");
  await expect(effort).toHaveAttribute("aria-invalid", "true");
  await expect(effort).toBeFocused();
  expect(prepareCalls).toBe(0);

  await effort.fill("e".repeat(65));
  await effort.press("Enter");
  await expect(err).toHaveText("Effort: at most 64 bytes.");
  await expect(effort).toHaveAttribute("aria-invalid", "true");
  expect(prepareCalls).toBe(0);

  await effort.fill("e".repeat(64));
  await limit.fill("bad@limit");
  await reviewBtn.click();
  await expect(err).toHaveText("Limit label: letters, digits, dots, underscores, or hyphens.");
  await expect(limit).toHaveAttribute("aria-invalid", "true");
  await expect(limit).toBeFocused();
  expect(prepareCalls).toBe(0);

  await limit.fill("l".repeat(129));
  await limit.press("Enter");
  await expect(err).toHaveText("Limit label: at most 128 bytes.");
  await expect(limit).toHaveAttribute("aria-invalid", "true");
  expect(prepareCalls).toBe(0);

  await limit.fill("l".repeat(128));
  await at.fill("6");
  await reviewBtn.click();
  await expect(err).toHaveText("At #: a whole number between 1 and 5.");
  await expect(at).toHaveAttribute("aria-invalid", "true");
  await expect(at).toBeFocused();
  await expect(dialog).toBeHidden();
  expect(prepareCalls).toBe(0);

  await model.fill("m".repeat(128));
  await at.fill("5");
  await at.press("Enter");
  await expect(err).toBeHidden();
  await expect(dialog).toBeVisible();
  await expect(page.locator("#review-confirm")).toHaveText("Add route");
  expect(prepareCalls).toBe(1);
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await page.unroute("**/api/v2/routes/prepare");
});

test("a default route order written with no routes is Empty on the live Routes page", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/limits-plan?value=older");
  await page.goto(studio + "routes");
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(page.locator("[data-routes-standard-chip]")).toHaveText("Configured");
  await request.post("/fixture/routes-written-empty");
  await page.reload();
  await expect(page.locator("[data-routes-standard-chip]")).toHaveText("Empty");
  await expect(page.locator("[data-routes-standard-body]")).toHaveText("No routes yet.");
  await expect(page.locator("[data-routes-followers]")).toHaveText(/Linked to account order · nothing to order yet$/);
  await expect(page.locator('[data-route-loop="k-api"] [data-at-limit] .chip')).toHaveText("waits for reset · no other route");
});

test("with subscription switching on, a Claude Code loop's at-limit note names the router", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/switching?value=true");
  await page.goto(studio + "?loop=k-api");
  const detail = page.locator(".loop-detail [data-at-limit]");
  await expect(detail.locator(".chip")).toHaveText("next at 85%: Codex · gpt-5.3-codex · other provider");
  await detail.locator("button.note").click();
  await expect(detail.locator(".note-pop")).toContainText("the router moves it to the next Claude Code subscription with room first");
  await noViolations(page);
});

test("resizing across 1180 px with a loop sheet open turns the modal state on and off", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo), "widths are set here");
  await page.setViewportSize({ width: 1280, height: 800 });
  await open(page, request, "?loop=k-api");
  const sheet = page.locator(".loop-detail");
  const nav = page.locator(".side-nav");
  const inert = (loc) => loc.evaluate((el) => Boolean(el.closest("[inert]")));
  await expect(sheet).not.toHaveAttribute("role", "dialog");
  expect(await inert(nav)).toBe(false);
  await page.setViewportSize({ width: 1024, height: 800 });
  await expect(sheet).toHaveAttribute("role", "dialog");
  await expect.poll(() => inert(nav)).toBe(true);
  expect(await inert(page.locator("[data-live-state]"))).toBe(false);
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect(sheet).not.toHaveAttribute("role", "dialog");
  await expect.poll(() => inert(nav)).toBe(false);
});

test("a button that stops being the primary action changes colour without a transition", async ({ page, request }) => {
  await page.addInitScript(() => {
    window.primaryDropAnimations = [];
    new MutationObserver((records) => {
      for (const r of records) {
        const el = r.target;
        if (r.attributeName === "class" && r.oldValue?.split(" ").includes("primary") && !el.classList.contains("primary")) {
          requestAnimationFrame(() => window.primaryDropAnimations.push(el.getAnimations().length));
        }
      }
    }).observe(document, { subtree: true, attributes: true, attributeFilter: ["class"], attributeOldValue: true });
  });
  await open(page, request, "?loop=k-paused");
  await expect(page.locator('.loop-detail button[data-action="open_hand_back"]')).toBeVisible();
  await expect(page.locator('.loop-detail button[data-action="resume"]')).not.toHaveClass(/primary/);
  await expect.poll(() => page.evaluate(() => window.primaryDropAnimations.length)).toBeGreaterThan(0);
  expect(await page.evaluate(() => window.primaryDropAnimations.every((n) => n === 0))).toBe(true);
});

test("the scroll fade is as wide as what is left to scroll", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo), "widths are set here");
  await page.setViewportSize({ width: 1024, height: 900 });
  await open(page, request, "accounts");
  const box = page.locator("table.accounts").first().locator("xpath=..");
  await expect(box).toHaveAttribute("data-cue-end", "");
  const room = await box.evaluate((el) => el.scrollWidth - el.clientWidth);
  expect(room).toBeGreaterThan(40);
  await expect.poll(() => box.evaluate((el) => el.style.getPropertyValue("--cue-end"))).toBe(`${Math.min(72, room)}px`);
  await box.evaluate((el) => el.scrollTo({ left: el.scrollWidth - el.clientWidth - 30 }));
  await expect.poll(() => box.evaluate((el) => el.style.getPropertyValue("--cue-end"))).toBe("30px");
});

test("the More row closes when focus leaves it and on a tap outside it", async ({ page, request }, testInfo) => {
  test.skip(!isPhone(testInfo), "the tab bar is the phone layout");
  await open(page, request, "accounts");
  const more = page.locator(".nav-more");
  await more.tap();
  await expect(more).toHaveAttribute("aria-expanded", "true");
  await expect(more).toBeFocused();
  await page.locator(".phone-top").dispatchEvent("click");
  await expect(more).toHaveAttribute("aria-expanded", "false");
  await expect(more).toBeFocused();
  await expect(page.locator('.side-nav a[href="skills"]')).toBeHidden();
  await more.tap();
  await expect(more).toHaveAttribute("aria-expanded", "true");
  await page.locator("main a, main button").first().focus();
  await expect(more).toHaveAttribute("aria-expanded", "false");
});

test("a due item keeps a neutral row and its amber chip", async ({ page, request }) => {
  await open(page, request, "memory");
  const due = page.locator("li.due.attn").first();
  await expect(due).toBeVisible();
  const backgrounds = await due.evaluate((el) => [getComputedStyle(el).backgroundColor, getComputedStyle(el.parentElement).backgroundColor]);
  expect(["rgba(0, 0, 0, 0)", backgrounds[1]]).toContain(backgrounds[0]);
});

test("every info button uses the one ringed icon and says what it explains", async ({ page, request }) => {
  await openOld(page, request, "routes");
  const timing = page.locator(".routes-timing-title .note");
  await expect(timing).toHaveAttribute("aria-label", "About the device timing switch");
  await expect(timing.locator(".note-i")).toHaveCount(1);
  await expect(page.locator(".at-limit .note").first()).toHaveAttribute("aria-label", "About what happens at a limit");
  const bare = await page.evaluate(() => [...document.querySelectorAll("button.note")].filter((b) => !b.querySelector(".note-i")).length);
  expect(bare).toBe(0);
});

function loopNameReport(squeeze) {
  const table = document.querySelector("table.loops");
  if (squeeze) table.style.width = "1px";
  const broken = [];
  for (const cell of table.querySelectorAll("tbody th.name")) {
    const walker = document.createTreeWalker(cell, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      for (const m of node.data.matchAll(/[^\s\-‐]+/g)) {
        const range = document.createRange();
        range.setStart(node, m.index);
        range.setEnd(node, m.index + m[0].length);
        const lines = new Set([...range.getClientRects()].map((r) => Math.round(r.top)));
        if (lines.size > 1) broken.push(m[0]);
      }
    }
  }
  const box = table.closest(".scroll");
  return { wrap: getComputedStyle(table.querySelector("tbody th.name")).overflowWrap, room: box.scrollWidth - box.clientWidth, broken };
}

test("the overview loops table fits beside the side panel and never breaks a loop name inside a word", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo), "widths are set here");
  for (const width of [1180, 1200, 1280, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await open(page, request);
    await request.post("/fixture/long-names");
    await expect(page.locator('a.loop-link[href="?loop=k-onboarding"]')).toBeVisible();
    const report = await page.evaluate(loopNameReport, false);
    expect(report.broken, `words broken at ${width}px`).toEqual([]);
    expect(report.room, `loops table at ${width}px`).toBeLessThanOrEqual(0);
    await request.post("/fixture/carry-on?value=needs-setup");
    await expect(page.locator("[data-carry-on-line]")).toBeVisible();
    const waiting = await page.evaluate(loopNameReport, false);
    expect(waiting.room, `loops table with a carry-on line at ${width}px`).toBeLessThanOrEqual(0);
  }
  const squeezed = await page.evaluate(loopNameReport, true);
  expect(squeezed.wrap).toBe("break-word");
  expect(squeezed.broken, "words broken in a table squeezed to its narrowest").toEqual([]);
});

test("the work table fits beside the side panel at 1180 px", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo), "widths are set here");
  await page.setViewportSize({ width: 1180, height: 900 });
  await open(page, request, "work");
  const room = await page.locator(".work-table").evaluate((table) => {
    const box = table.closest(".scroll");
    return box.scrollWidth - box.clientWidth;
  });
  expect(room).toBeLessThanOrEqual(0);
});

test("every line under an account name starts at the name's left edge, including Ask's count @layout", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts");
  const labels = await page.locator("table.accounts tbody tr[data-account]").evaluateAll((rows) => rows.map((row) => row.dataset.account));
  expect(labels.length).toBeGreaterThan(1);
  await page.route(/\/api\/v2\/$/, (route) =>
    route.fulfill({ json: { schemaVersion: 2, changes: "controls", person: true, presence: false, form: "f", ask: { state: "ready", route: "Haiku 5.5 · Example B" } } }),
  );
  await page.route(/\/api\/v2\/ask$/, (route) =>
    route.fulfill({ json: { state: "ready", byAccount: labels.map((label, i) => ({ label, questions: i + 1 })), today: 3, perDay: 60 } }),
  );
  await page.reload();
  await expect(page.locator(".ask-use")).toHaveCount(labels.length);
  const misplaced = await page.locator("table.accounts tbody tr[data-account] th").evaluateAll((cells) =>
    cells.flatMap((cell) => {
      const name = cell.querySelector(".account-label").getBoundingClientRect();
      const lines = [...cell.querySelectorAll(".account-ident > *, .ask-use")].filter((e) => e.getBoundingClientRect().top >= name.bottom - 1 && e.getBoundingClientRect().width > 0);
      return lines.filter((e) => Math.abs(e.getBoundingClientRect().left - name.left) > 1).map((e) => `${cell.closest("tr").dataset.account}: ${e.className} at ${Math.round(e.getBoundingClientRect().left)}, name at ${Math.round(name.left)}`);
    }),
  );
  expect(misplaced).toEqual([]);
  expect(await page.locator(".ask-use").count()).toBe(labels.length);
  await expect(page.locator(".ask-use").first()).toHaveText("Ask · 1 question today");
  for (const colorScheme of ["light", "dark"]) {
    await page.emulateMedia({ colorScheme });
    await shootPart(page.locator("table.accounts").first(), testInfo, `accounts-ask-lines-${colorScheme}`);
  }
});

for (const scheme of ["light", "dark"]) {
  test(`the default login line checks the sign-in on one click and shows the result in place in ${scheme} @layout`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await open(page, request, "accounts");
    await request.post("/fixture/default-login-mark?value=acct-1");
    await request.post("/fixture/login-age?value=acct-1&hours=-1");
    await page.reload();
    const line = page.locator('[data-login-line="entry-acct-1"]');
    await expect(line.locator(".login-line-text")).toHaveText("Not confirmed which account the default login is. It was never checked.");
    await expect(line.locator(".login-check-hint")).toHaveText("reads the sign-in, changes nothing");
    await expect(line.locator(".login-check-hint")).toBeVisible();
    const button = line.getByRole("button", { name: "Check sign-in" });
    await expect(button).toBeVisible();
    const box = await line.boundingBox();
    const viewport = page.viewportSize();
    expect(box.x + box.width).toBeLessThanOrEqual(viewport.width);
    await noViolations(page);
    await shootPart(page.locator('[data-account-group="claude-code"] .account-group-head'), testInfo, `default-login-check-before-${scheme}`);

    await button.click();
    await expect(page.locator("#review")).toBeHidden();
    await expect(line.locator(".login-line-text")).toHaveText("Checked claude-a just now: no other entry has this login.");
    await expect(line.getByRole("button")).toHaveCount(0);
    await expect(page.locator('#board tr[data-account="claude-a"] [data-account-login]')).toContainText("no other entry has this login");
    await noViolations(page);
    await shootPart(page.locator('[data-account-group="claude-code"] .account-group-head'), testInfo, `default-login-check-after-${scheme}`);
  });
}

test("Check all checks each unchecked entry once and marks the entries that share a login", async ({ page, request }, testInfo) => {
  await open(page, request, "accounts");
  await request.post("/fixture/login-share?value=acct-6,acct-7");
  await page.reload();
  const line = page.locator('[data-login-line="all-claude-code"]');
  await expect(line.locator(".login-line-text")).toHaveText("2 entries not checked: they may share one login and one allowance.");
  await expect(page.locator('#board tr[data-account="claude-c"] [data-account-login]')).toHaveCount(0);
  await expect(page.locator('#board tr[data-account="claude-c"] [data-usage-shared]')).toHaveCount(0);
  await line.getByRole("button", { name: "Check all" }).click();
  await expect(page.locator("#review")).toBeHidden();
  await expect(page.locator("#toast")).toHaveText("Checked 2 entries.");
  await expect(line).toHaveCount(0);
  const c = page.locator('#board tr[data-account="claude-c"]');
  const d = page.locator('#board tr[data-account="claude-d"]');
  await expect(c.locator("[data-account-login]")).toContainText("Same login as claude-d");
  await expect(c.locator("[data-usage-shared]")).toHaveText("usage shared with claude-d");
  await expect(d.locator("[data-account-login]")).toContainText("Same login as claude-c");
  await expect(d.locator("[data-usage-shared]")).toHaveText("usage shared with claude-c");
  const name = await c.locator(".account-label").boundingBox();
  const login = await c.locator("[data-account-login]").boundingBox();
  expect(Math.abs(login.x - name.x)).toBeLessThanOrEqual(1);
  await noViolations(page);
  await shoot(page, testInfo, "accounts-check-all-same-login");
});

for (const [kind, found] of [
  ["failed", "the provider reports no login for this entry. Nothing was recorded."],
  ["uncertain", "the provider did not say whether this entry is signed in. Nothing was recorded."],
]) {
  test(`a ${kind} sign-in check is served by the core, so it outlasts a live refresh, a reload and a second window`, async ({ page, request, context }) => {
    await open(page, request, "accounts");
    await request.post("/fixture/default-login-mark?value=acct-1");
    await request.post("/fixture/login-age?value=acct-1&hours=-1");
    await request.post(`/fixture/login-fail?value=acct-1&kind=${kind}`);
    await page.reload();
    const line = page.locator('[data-login-line="entry-acct-1"]');
    await expect(line.locator("[data-login-result]")).toHaveText("");
    await line.getByRole("button", { name: "Check sign-in" }).click();
    const said = `Checked claude-a just now: ${found}`;
    await expect(line.locator("[data-login-result]")).toHaveText(said);
    await expect(line.locator(".login-line-text")).toHaveText("Not confirmed which account the default login is. It was never checked.");
    await expect(line.getByRole("button", { name: "Check sign-in" })).toBeEnabled();
    await expect(page.locator('#board tr[data-account="claude-a"] [data-account-login]')).toHaveCount(0);

    await request.post("/fixture/login-age?value=acct-2&hours=2");
    await expect(page.locator('#board tr[data-account="claude-b"] [data-account-login]')).toContainText("checked 2h ago");
    await expect(line.locator("[data-login-result]")).toHaveText(said);

    await page.reload();
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await expect(line.locator("[data-login-result]")).toHaveText(said);

    const second = await context.newPage();
    await second.goto(studio + "accounts");
    await expect(second.locator('[data-login-line="entry-acct-1"] [data-login-result]')).toHaveText(said);
    await second.close();
  });
}

test("Check all with one success and one failure keeps a line naming the failure, also after a reload", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/login-fail?value=acct-7");
  await page.reload();
  await page.locator('[data-login-line="all-claude-code"]').getByRole("button", { name: "Check all" }).click();
  const failed = page.locator('[data-login-line="check-acct-7"]');
  const said = "the provider reports no login for this entry. Nothing was recorded.";
  await expect(failed.locator(".login-line-text")).toHaveText("claude-d: sign-in checked just now.");
  await expect(failed.locator("[data-login-result]")).toHaveText(said);
  await expect(failed.getByRole("button", { name: "Check sign-in" })).toBeVisible();
  await expect(page.locator('[data-login-line="all-claude-code"]')).toHaveCount(0);
  await expect(page.locator('#board tr[data-account="claude-c"] [data-account-login]')).toContainText("no other entry has this login");
  await expect(page.locator('#board tr[data-account="claude-d"] [data-account-login]')).toHaveCount(0);

  await request.post("/fixture/login-age?value=acct-2&hours=2");
  await expect(page.locator('#board tr[data-account="claude-b"] [data-account-login]')).toContainText("checked 2h ago");
  await expect(failed.locator("[data-login-result]")).toHaveText(said);
  await page.reload();
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await expect(failed.locator(".login-line-text")).toHaveText("claude-d: sign-in checked just now.");
  await expect(failed.locator("[data-login-result]")).toHaveText(said);
  await noViolations(page);
});

test("Check all names a check that got no answer even when another entry's failure is served", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/login-fail?value=acct-7");
  await page.reload();
  await page.route("**/accounts/check", (route) =>
    route.request().postData().includes("acct-6") ? route.abort() : route.continue(),
  );
  await page.locator('[data-login-line="all-claude-code"]').getByRole("button", { name: "Check all" }).click();
  await expect(page.locator('[data-login-line="check-acct-7"] [data-login-result]')).toHaveText("the provider reports no login for this entry. Nothing was recorded.");
  await expect(page.locator("#toast")).toHaveText("Checked 1 of 2 entries. claude-c: Looptender did not answer.");
});

test("a single sign-in check that gets no answer says so in its own line", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/default-login-mark?value=acct-1");
  await request.post("/fixture/login-age?value=acct-1&hours=-1");
  await page.reload();
  await page.route("**/accounts/check", (route) => route.abort());
  const line = page.locator('[data-login-line="entry-acct-1"]');
  await line.getByRole("button", { name: "Check sign-in" }).click();
  await expect(line.locator("[data-login-result]")).toHaveText("Looptender did not answer.");
  await expect(line.locator(".login-line-text")).toHaveText("Not confirmed which account the default login is. It was never checked.");
  await expect(line.getByRole("button", { name: "Check sign-in" })).toBeEnabled();
});

test("a sign-in check from a session that cannot make changes runs nothing", async ({ page, request }) => {
  await open(page, request, "accounts");
  await request.post("/fixture/login-age?value=acct-1&hours=72");
  await request.post("/fixture/changes?value=remote");
  await page.reload();
  const line = page.locator('[data-login-line="entry-acct-1"]');
  await expect(line.locator(".login-line-text")).toHaveText("Not confirmed which login claude-a uses. It was last checked 3d ago.");
  await line.getByRole("button", { name: "Check sign-in" }).click();
  await expect(line.locator("[data-login-result]")).toHaveText("Only a person's local Studio session can check a sign-in.");
  await expect(line.locator(".login-line-text")).toContainText("last checked 3d ago");
});

for (const scheme of ["light", "dark"]) {
  test(`the footer shows the short version, Settings carries the full build, and a current page shows no status in ${scheme}`, async ({ page, request, context }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    await request.post("/fixture/reset");
    await request.post("/fixture/build?value=v0.5.0%2Bmain.0123456789ab");
    await page.goto(studio);
    const live = page.locator("[data-live-state]");
    await expect(live).toHaveCount(1);
    await expect(live).toHaveAttribute("data-state", "live");
    await expect(live).toHaveText("");
    await expect(live).toBeHidden();
    await expect(page.locator(".side-foot")).not.toContainText(/\blive\b/i);
    await expect(page.locator(".phone-top")).not.toContainText(/\blive\b/i);
    await expect(page.locator(".phone-top")).not.toContainText("read ");
    const build = page.locator(".side-foot .build");
    if (isPhone(testInfo)) {
      await expect(build).toBeHidden();
    } else {
      await expect(build).toHaveText("v0.5.0 · preview");
      await expect(build).toHaveAttribute("title", "Build v0.5.0+main.0123456789ab");
      await expect(page.locator(".side-foot")).not.toContainText("read ");
    }
    await shootView(page, testInfo, `footer-${scheme}`);

    await page.goto(studio + "settings");
    const about = page.locator("[data-settings-about]");
    await expect(about.locator("[data-about-version]")).toHaveText("v0.5.0 · preview");
    await expect(about.locator("[data-about-build]")).toHaveText("v0.5.0+main.0123456789ab");
    await about.getByRole("button", { name: "Copy build" }).click();
    await expect(page.locator("#toast")).toHaveText("Build copied.");
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("v0.5.0+main.0123456789ab");
    await noViolations(page);
    await about.scrollIntoViewIfNeeded();
    await shootView(page, testInfo, `about-${scheme}`);
  });

  test(`a page that is not receiving updates says so where everyone hears it in ${scheme}`, async ({ page, request }, testInfo) => {
    await page.emulateMedia({ colorScheme: scheme });
    await request.post("/fixture/reset");
    await page.route("**/events*", (route) => route.abort());
    await page.goto(studio);
    const live = page.locator("[data-live-state]");
    await expect(live).toHaveAttribute("data-state", "off");
    await expect(live).toHaveAttribute("role", "status");
    await expect(live).toHaveAttribute("aria-live", "polite");
    await expect(live).toBeVisible();
    await expect(live.locator(".live-text")).toHaveText("Not updating");
    await expect(live).toHaveAttribute("title", /^Last read \d+s ago\. Reconnecting; if this stays, check that Looptender is running, then reload the page\.$/);
    await expect(live.locator(".live-detail")).toHaveText(". Reconnecting; if this stays, check that Looptender is running, then reload the page.");
    await expect(live.locator(".live-detail")).toHaveClass(/visually-hidden/);
    await expect(live.getByRole("button", { name: "Reload" })).toBeVisible();
    const box = await live.locator(".live-text").boundingBox();
    expect(box.height).toBeLessThan(24);
    await noViolations(page);
    await shootView(page, testInfo, `not-updating-${scheme}`);
    await page.evaluate(() => { window.beforeReload = true; });
    await live.getByRole("button", { name: "Reload" }).click();
    await expect.poll(() => page.evaluate(() => window.beforeReload)).toBeUndefined();
    await expect(live).toHaveAttribute("data-state", "off");
    await page.unroute("**/events*");
    await expect(live).toHaveAttribute("data-state", "live", { timeout: 20000 });
    await expect(live).toHaveText("");
    await expect(live).toBeHidden();
  });
}

test("a page whose updates stop arriving says so, and clears when they return", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await page.clock.install();
  await page.goto(studio);
  const live = page.locator("[data-live-state]");
  await expect(live).toHaveAttribute("data-state", "live");
  await page.clock.fastForward("01:00");
  await expect(live).toHaveAttribute("data-state", "stalled");
  await expect(live.locator(".live-text")).toHaveText("Not updating · 1m");
  await expect(live).toHaveAttribute("title", "Last read 1m ago. Updates have stopped; reload the page.");
  await expect(live.locator(".live-detail")).toHaveText(". Updates have stopped; reload the page.");
  await expect(live).toHaveText("", { timeout: 25000 });
  await expect(live).toHaveAttribute("data-state", "live");
});

test("the loop's installed-build notice still compares the full builds", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await request.post("/fixture/build?value=v0.5.0%2Bmain.0123456789ab&installed=v0.5.0%2Bmain.fedcba987654");
  await page.goto(studio + "?loop=k-api");
  const freshness = page.locator(".loop-detail [data-loop-freshness]");
  await expect(freshness).toContainText("Restart needed");
  await expect(freshness).toContainText("running v0.5.0+main.0123456789ab · installed v0.5.0+main.fedcba987654");
  await expect(freshness).toContainText("The installed build differs from the running one.");
  await request.post("/fixture/build?value=v0.5.0");
  await page.goto(studio + "?loop=k-api");
  await expect(freshness).toContainText("Current build");
});

test("the not-updating line and its Reload stay inside the sidebar with a wide font and a two-digit age @layout", async ({ page, request }, testInfo) => {
  test.skip(isPhone(testInfo) || testInfo.project.name === "phone-wide-font", "the sidebar is the desktop layout");
  await request.post("/fixture/reset");
  await useFont(page, "wide");
  await page.clock.install();
  await page.route("**/events*", (route) => route.abort());
  await page.goto(studio);
  const live = page.locator("[data-live-state]");
  await expect(live).toHaveAttribute("data-state", "off");
  await page.clock.fastForward("59:00");
  await expect(live.locator(".live-text")).toHaveText("Not updating · 59m");
  const side = await page.locator("nav.side").boundingBox();
  for (const part of [live.locator(".live-text"), live.getByRole("button", { name: "Reload" })]) {
    const box = await part.boundingBox();
    expect(box.x + box.width).toBeLessThanOrEqual(side.x + side.width);
  }
});

for (const scheme of ["light", "dark"]) {
  test(`accounts Remove… previews caveats, supports cancel, and removes on confirm in ${scheme}`, async ({ page, request }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await request.post("/fixture/reset");
    await page.goto(studio + "accounts");
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");

    const row = page.locator('tr[data-account="claude-a"]');
    const removeBtn = row.locator('[data-account-action="remove"]');
    await expect(removeBtn).toBeVisible();
    await expect(removeBtn).toHaveText("Remove…");

    await removeBtn.click();
    const dialog = page.locator("#review");
    await expect(dialog).toBeVisible();
    await expect(dialog.locator("#review-title")).toHaveText("Remove claude-a from the catalog?");
    await expect(dialog.locator("#review-summary")).toContainText("Remove claude-a");
    await expect(dialog.locator("#review-lines")).toContainText("accounts.json");
    const caveat = dialog.locator('#review-lines > li[data-caveat="true"]');
    await expect(caveat).toHaveCount(1);
    await expect(caveat).toContainText("example-api, example-docs");
    await noViolations(page);

    await dialog.locator("#review-cancel").click();
    await expect(dialog).toBeHidden();
    await expect(row).toBeVisible();

    await removeBtn.click();
    await expect(dialog).toBeVisible();
    await expect(dialog.locator("#review-confirm")).toHaveText("Remove account");
    await dialog.locator("#review-confirm").click();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toContainText("Removed claude-a from the account catalog.");
    await expect(page.locator('tr[data-account="claude-a"]')).toHaveCount(0);
    await expect(page.locator('tr[data-account="claude-b"]')).toBeVisible();
  });
}

test("accounts Remove… is hidden in read-only, controls-only, non-person, and remote sessions", async ({ page, request }) => {
  for (const setup of [
    "/fixture/changes?value=off",
    "/fixture/changes?value=controls",
    "/fixture/person?value=false",
    "/fixture/changes?value=remote",
  ]) {
    await request.post("/fixture/reset");
    await request.post(setup);
    await page.goto(studio + "accounts");
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await expect(page.locator('[data-account-action="remove"]').first()).toBeHidden();
  }
});

for (const scheme of ["light", "dark"]) {
  test(`accounts Pause polling… pauses usage updates and Poll usage… resumes them in ${scheme}`, async ({ page, request }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await request.post("/fixture/reset");
    await page.goto(studio + "accounts");
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");

    const row = page.locator('tr[data-account="claude-a"]');
    const pauseBtn = row.locator('[data-account-action="pause_usage_updates"]');
    await expect(pauseBtn).toBeVisible();
    await expect(pauseBtn).toHaveText("Pause polling…");
    await expect(row.locator('[data-account-action="keep_usage_updated"]')).toHaveCount(0);

    await pauseBtn.click();
    const dialog = page.locator("#review");
    await expect(dialog).toBeVisible();
    await expect(dialog.locator("#review-title")).toHaveText("Pause automatic usage updates?");
    await expect(dialog.locator("#review-summary")).toContainText("claude-a");
    await expect(dialog.locator("#review-lines")).toContainText("default-on updates");
    await expect(dialog.locator("#review-lines")).toContainText("original timestamps");
    await expect(dialog.locator("#review-confirm")).toHaveText("Pause usage updates");
    await noViolations(page);

    await dialog.locator("#review-confirm").click();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toContainText("Automatic usage updates paused. Saved evidence retains its time.");
    await expect(row.locator("[data-update-state]")).toContainText("not updating · paused");
    await expect(row.locator('[data-account-action="pause_usage_updates"]')).toHaveCount(0);

    const pollBtn = row.locator('[data-account-action="keep_usage_updated"]');
    await expect(pollBtn).toBeVisible();
    await expect(pollBtn).toHaveText("Poll usage…");
    await noViolations(page);

    await pollBtn.click();
    await expect(dialog).toBeVisible();
    await expect(dialog.locator("#review-title")).toHaveText("Poll usage for claude-a?");
    await expect(dialog.locator("#review-confirm")).toHaveText("Poll usage");
    await dialog.locator("#review-confirm").click();
    await expect(dialog).toBeHidden();
    await expect(page.locator("#toast")).toContainText("Usage polling is on for this selection.");
    await expect(row.locator('[data-account-action="keep_usage_updated"]')).toHaveCount(0);
    await expect(row.locator('[data-account-action="pause_usage_updates"]')).toBeVisible();
  });
}

test("accounts Pause polling… is hidden in read-only, controls-only, non-person, and remote sessions", async ({ page, request }) => {
  for (const setup of [
    "/fixture/changes?value=off",
    "/fixture/changes?value=controls",
    "/fixture/person?value=false",
    "/fixture/changes?value=remote",
  ]) {
    await request.post("/fixture/reset");
    await request.post(setup);
    await page.goto(studio + "accounts");
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await expect(page.locator('[data-account-action="pause_usage_updates"]').first()).toBeHidden();
  }
});

test("device activity fits the available width with large partial counts @layout", async ({ page, request }) => {
  const counts = { silent: Number.MAX_SAFE_INTEGER, withheld: 2, sent: 0, resets: 0, activityPartial: true, resetsPartial: true };
  await page.route("**/api/v2/activity", (route) => route.fulfill({
    json: { schemaVersion: 2, from: "2026-12-28T00:00:00Z", readAt: "2027-01-03T10:05:00Z", registered: 128, counted: 100, counts },
  }));
  await open(page, request);
  const panel = page.locator("[data-device-activity]");
  await expect(panel.locator("li").nth(2)).toHaveText("9,007,199,254,740,991+ quiet checks");
  await expect(panel.locator("button.note")).toHaveAttribute("title", /28 Dec 2026.*3 Jan 2027.*10:05 UTC/);
  await page.evaluate(() => document.fonts.ready);
  expect(await panel.evaluate((box) => box.scrollWidth <= box.clientWidth + 1)).toBe(true);
  await noViolations(page);
});
