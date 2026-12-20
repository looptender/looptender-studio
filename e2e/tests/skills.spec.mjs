import { expect, test } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const url = "/s/dev/studio/skills";
test.beforeEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

test("personal skills open on demand and review the exact edited copy", async ({ page }) => {
  const requests = [];
  page.on("request", (request) => {
    if (request.url().includes("/api/v2/skills/")) requests.push(request.postDataJSON());
  });
  await page.goto(url);
  const open = page.locator("[data-skill-open]");
  await expect(open).toHaveCount(2);
  expect(requests).toEqual([]);
  await open.first().click();
  const content = page.locator(".skill-source");
  await expect(content).toContainText("Claude Code");
  await open.last().click();
  await expect(content).toContainText("Agents");
  await page.locator("[data-skill-edit]").click();
  const editor = page.locator("#skill-text");
  const text = await editor.inputValue() + "Read <img src=example> literally.";
  await editor.fill(text);
  const review = page.getByRole("button", { name: "Review changes…" });
  await review.click();
  await expect(page.locator("#review-confirm")).toBeEnabled();
  await expect(page.locator("#skill-editor")).toHaveCSS("opacity", "0");
  const proposed = page.locator("#review-lines .review-line-block").last();
  await expect(proposed).toHaveJSProperty("textContent", text);
  await expect(proposed.locator("img")).toHaveCount(0);
  await page.locator("#review-cancel").click();
  await expect(page.locator("#review-lines")).toBeEmpty();
  await expect(page.locator("#skill-editor")).toHaveCSS("opacity", "1");
  await expect(editor).toHaveValue(text);
  await review.click();
  await page.locator("#review-confirm").click();
  await expect(page.locator("#skill-editor")).toBeHidden();
  await expect(page).toHaveURL(/skill=deploy/);
  await open.last().click();
  await expect(content).toContainText("<img src=example>");
  await expect(content.locator("img")).toHaveCount(0);
  expect(requests[4]).toEqual(requests[3]);
  expect(requests[4]).toMatchObject({ action: "edit", location: "~/.agents/skills", content: text });
  await open.first().click();
  await expect(content).toContainText("Claude Code");
  await expect(content).not.toContainText("literally");
});

test("new skill uses a personal folder, retains a cancelled draft and reopens after save", async ({ page }) => {
  await page.goto(url);
  await page.locator("[data-skill-new]").click();
  await page.locator("#skill-name").fill("example-checks");
  await page.locator("#skill-folder").selectOption("~/.codex/skills");
  await page.locator("#skill-description").fill("Check an example.");
  await page.locator("#skill-text").fill("Compare the examples.");
  page.once("dialog", (dialog) => dialog.dismiss());
  await page.keyboard.press("Escape");
  await expect(page.locator("#skill-text")).toHaveValue("Compare the examples.");
  const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze();
  expect(results.violations.map((v) => v.id)).toEqual([]);
  await page.getByRole("button", { name: "Review changes…" }).click();
  await expect(page.locator("#review")).toContainText("~/.codex/skills/example-checks/SKILL.md");
  await expect(page.locator("#review-lines .review-line-block").last()).toHaveJSProperty(
    "textContent", '---\nname: example-checks\ndescription: "Check an example."\n---\n\nCompare the examples.\n',
  );
  await page.locator("#review-confirm").click();
  await expect(page.locator("#skill-detail-title")).toHaveText("example-checks");
  await page.locator("[data-skill-open]").click();
  await expect(page.locator(".skill-source")).toContainText("Compare the examples.");
});

test("synced copies are read-only and changing rows keeps the filter", async ({ page, isMobile }) => {
  await page.goto(url);
  await page.locator("#skills-q").fill("pdf");
  await page.locator(".skill-row").filter({ hasText: "pdf" }).click();
  await expect(page.locator("#skill-detail-title")).toBeFocused();
  await expect(page.locator("#skills-q")).toHaveValue("pdf");
  await page.locator("[data-skill-open]").first().click();
  await expect(page.locator(".skill-source")).toContainText("name: pdf");
  await expect(page.locator("[data-skill-edit]")).toBeHidden();
  await page.locator("[data-skill-close]").click();
  if (isMobile) {
    await page.locator("[data-skill-back]").click();
    await expect(page.locator(".skill-row.selected")).toBeFocused();
  }
});

test("skill resize supports drag, keyboard, reload and reset", async ({ page, isMobile }) => {
  test.skip(isMobile, "The phone reader stacks.");
  await page.goto(url);
  const grip = page.getByRole("separator", { name: "Resize skill list" });
  const box = await grip.boundingBox();
  await page.mouse.move(box.x + 10, box.y + 30);
  await page.mouse.down();
  await page.mouse.move(box.x - 140, box.y + 30, { steps: 4 });
  await page.mouse.up();
  expect(Number(await grip.getAttribute("aria-valuenow"))).toBeLessThan(40);
  await grip.press("End");
  await page.reload();
  await expect(grip).toHaveAttribute("aria-valuenow", "65");
  await grip.press("ArrowLeft");
  await expect(grip).toHaveAttribute("aria-valuenow", "62");
  await grip.press("Enter");
  await expect(grip).toHaveAttribute("aria-valuenow", "45");
});

test("remote and read-only sessions do not expose skill actions", async ({ page, request }) => {
  for (const scope of ["person?value=false", "changes?value=off", "changes?value=remote"]) {
    await request.post("/fixture/reset");
    await request.post("/fixture/" + scope);
    await page.goto(url);
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    await expect(page.locator("[data-skill-new]")).toBeHidden();
    await expect(page.locator("[data-skill-open]").first()).toBeHidden();
  }
});

test("an older core keeps the inventory readable without document actions", async ({ page }) => {
  await page.route("**/api/v2/skills", (route) => route.fulfill({ json: { schemaVersion: 2 } }));
  await page.goto(url);
  await expect(page.locator("[data-skill-locked]")).toBeVisible();
  await expect(page.locator("[data-skill-new]")).toBeHidden();
  await expect(page.locator("#skill-detail-title")).toHaveText("deploy");
});

test("a late read cannot replace the chosen copy or reopen closed text", async ({ page }) => {
  let release;
  const hold = new Promise(resolve => { release = resolve; });
  await page.route("**/skills/read", async (route) => {
    const reply = await route.fetch();
    if (route.request().postDataJSON().location.includes("claude")) await hold;
    await route.fulfill({ response: reply });
  });
  await page.goto(url);
  const buttons = page.locator("[data-skill-open]");
  const first = page.waitForRequest("**/skills/read");
  await buttons.first().click();
  await first;
  await buttons.last().click();
  await expect(page.locator(".skill-source")).toContainText("Agents");
  const released = page.waitForResponse("**/skills/read");
  release();
  await released;
  await expect(page.locator(".skill-source")).toContainText("Agents");
  await page.locator("[data-skill-close]").click();
  await expect(page.locator(".skill-source")).toBeEmpty();
});
