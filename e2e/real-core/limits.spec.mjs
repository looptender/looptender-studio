import { expect, test } from "@playwright/test";

const base = process.env.CORE_URL;
const core = `${base}/api/v2/limits/`;
const editor = (page) => page.locator("#lp-edit");
const review = (page) => page.locator("#lp-review");

async function open(page, request, world = "") {
  await request.post("/fixture/reset");
  await fetch(`${base}/world?value=${world}`);
  await page.route("**/api/v2/limits/**", async (route) => {
    const r = route.request();
    const answer = await fetch(core + r.url().split("/limits/")[1], { method: r.method(), body: r.postData() || undefined });
    const body = await answer.text();
    if (!answer.ok) console.log(world, r.url().split("/limits/")[1], answer.status, body, r.postData());
    await route.fulfill({ status: answer.status, contentType: answer.headers.get("content-type") || "", body });
  });
  await page.goto("/s/dev/studio/routes");
  await expect(page.locator("[data-limits] .lp-row").first()).toBeVisible();
}
async function shoot(page, name) {
  if (process.env.SCREENSHOT_DIR) await page.screenshot({ path: `${process.env.SCREENSHOT_DIR}/core-${name}.png` });
}

const row = (page, name) => page.locator("[data-limits] .lp-row").filter({ hasText: name });
const say = async (page, what) => console.log(`--- ${what}\n${(await review(page).innerText()).replace(/\n+/g, "\n")}`);

async function edit(page, name) {
  await row(page, name).locator(".lp-open").click();
  await row(page, name).getByRole("button", { name: /^Edit fallbacks of/ }).click();
  await expect(editor(page).locator(".lp-which")).toBeVisible();
}

test("set up a coordinator with no list, save, and read it back", async ({ page, request }) => {
  await open(page, request);
  await row(page, "example-atlas").getByRole("button", { name: /^Set up/ }).click();
  await expect(editor(page).locator(".lp-step")).toHaveCount(2);
  await shoot(page, "editor");
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).getByRole("button", { name: "Save for 1 coordinator" })).toBeEnabled();
  await say(page, "set up");
  await shoot(page, "review");
  await review(page).getByRole("button", { name: "Save for 1 coordinator" }).click();
  await expect(review(page).getByRole("heading")).toHaveText("Saved");
  await say(page, "saved");
  await review(page).getByRole("button", { name: "Done" }).click();
  await expect(row(page, "example-atlas").locator(".lp-steps li")).toHaveCount(2);
  await expect(row(page, "example-atlas").getByRole("button", { name: /^Check now/ })).toBeVisible();
});

test("sending back an unchanged own list changes nothing", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "example-own");
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).locator(".lp-each")).toContainText("No change.");
  await expect(review(page).getByRole("button", { name: "Nothing to save" })).toBeDisabled();
});

test("a follower that sends back the default list's steps gets a list of its own", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "example-api");
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).locator(".lp-each")).toContainText("It gets a list of its own");
  await expect(review(page).getByRole("button", { name: "Save for 1 coordinator" })).toBeEnabled();
  await say(page, "pin");
});

test("headless: add a codex step and reorder", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "example-cedar");
  await editor(page).getByRole("button", { name: /^Move down: Sonnet/ }).click();
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).getByRole("button", { name: /^Save for/ })).toBeEnabled();
  await say(page, "headless");
  await review(page).getByRole("button", { name: /^Save for/ }).click();
  await expect(review(page).getByRole("heading")).toHaveText("Saved");
});

test("the default list alone, then ticked beside a coordinator", async ({ page, request }) => {
  await open(page, request);
  await page.getByRole("button", { name: "Edit fallbacks", exact: true }).click();
  await editor(page).getByRole("button", { name: /^Edit: GPT/ }).click();
  await editor(page).getByRole("combobox", { name: "Permission", exact: true }).selectOption("");
  await editor(page).getByRole("combobox", { name: "Effort", exact: true }).selectOption("high");
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).getByRole("button", { name: "Save default list" })).toBeEnabled();
  await say(page, "default");
  await shoot(page, "default");
  await review(page).getByRole("button", { name: "Save default list" }).click();
  await expect(review(page).getByRole("heading")).toHaveText("Saved");
  await review(page).getByRole("button", { name: "Done" }).click();
  await row(page, "example-atlas").getByRole("button", { name: /^Set up/ }).click();
  await editor(page).getByRole("button", { name: /^Edit: Sonnet/ }).click();
  await editor(page).getByRole("combobox", { name: "Effort", exact: true }).selectOption("low");
  await editor(page).getByRole("button", { name: "Review" }).click();
  await review(page).getByRole("checkbox").check();
  await expect(review(page).locator(".lp-each li")).toHaveCount(3);
  await say(page, "both");
});

test("a refused default list, and a permission that changes only when it is chosen", async ({ page, request }) => {
  await open(page, request, "refused");
  await page.getByRole("button", { name: "Edit fallbacks", exact: true }).click();
  await editor(page).getByRole("button", { name: /^Edit: Sonnet/ }).click();
  await editor(page).getByRole("button", { name: "Remove" }).click();
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).getByRole("button", { name: "Nothing to save" })).toBeDisabled();
  await say(page, "refused");
  await open(page, request, "two-permissions");
  await page.getByRole("button", { name: "Edit fallbacks", exact: true }).click();
  await editor(page).getByRole("button", { name: /^Edit: GPT/ }).click();
  await editor(page).getByRole("combobox", { name: "Permission", exact: true }).selectOption("");
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page)).toContainText("The default list already has these steps.");
  await expect(review(page).getByRole("button", { name: "Nothing to save" })).toBeDisabled();
  await say(page, "two permissions");
  await review(page).getByRole("button", { name: "Back" }).click();
  await editor(page).getByRole("combobox", { name: "Permission", exact: true }).selectOption("full");
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).getByRole("button", { name: "Save default list" })).toBeEnabled();
  await expect(review(page)).toContainText("Step 2 gets another permission: full. It was editing files only.");
  await say(page, "chosen");
});

test("several at once and a check that says how many", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "example-cedar");
  await editor(page).locator(".lp-who summary").click();
  await expect(editor(page).locator(".lp-picks")).not.toContainText("example-off");
  await expect(editor(page).getByRole("checkbox", { name: /example-watched/ })).toBeDisabled();
  await editor(page).getByRole("checkbox", { name: /example-atlas/ }).check();
  await editor(page).getByRole("checkbox", { name: /example-own/ }).check();
  await editor(page).getByRole("button", { name: "Review" }).click();
  await expect(review(page).getByRole("button", { name: /^Save for/ })).toBeEnabled();
  await say(page, "several");
  await shoot(page, "several");
  await review(page).getByRole("button", { name: /^Save for/ }).click();
  await say(page, "several saved");
});

test("a step without a chosen permission never gets more than the list it replaces", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "example-cedar");
  await editor(page).locator(".lp-who summary").click();
  await editor(page).getByRole("checkbox", { name: /example-own/ }).check();
  await editor(page).getByRole("button", { name: "Review" }).click();
  const own = review(page).locator(".lp-each li").filter({ hasText: "example-own" });
  await expect(own).toContainText("Step 2 gets editing files only, as in the list it had. The coordinator has full now.");
  await expect(review(page)).not.toContainText("Full permission, more than now");
  await say(page, "keeps editing files only");
});

test("Leaving early is saved, read back and cleared", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "example-cedar");
  const early = editor(page).getByRole("textbox", { name: "Leave this model early at, % used" });
  const change = async (value, sentence) => {
    await editor(page).getByRole("button", { name: /^Edit: / }).first().click();
    await early.fill(value);
    await editor(page).getByRole("button", { name: "Review" }).click();
    await expect(review(page).getByRole("button", { name: "Save for 1 coordinator" })).toBeEnabled();
    await expect(review(page).locator(".lp-each")).toContainText(sentence);
    await say(page, `early ${value || "empty"}`);
    await review(page).getByRole("button", { name: "Save for 1 coordinator" }).click();
    await expect(review(page).getByRole("heading")).toHaveText("Saved");
    await review(page).getByRole("button", { name: "Done" }).click();
    await row(page, "example-cedar").getByRole("button", { name: /^Edit fallbacks of/ }).click();
    await expect(editor(page).locator(".lp-step").first()).toBeVisible();
  };
  await change("70", "Step 1 moves on early, at 70% used.");
  await expect(editor(page).locator(".lp-step").first()).toContainText("leaves early at 70%");
  await change("", "Step 1 no longer moves on early. It did at 70% used.");
  await expect(editor(page).locator(".lp-step").first()).not.toContainText("early");
});

test("a coordinator with its own list goes back to the default list", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "example-own");
  await editor(page).getByRole("button", { name: "Use the default list…" }).click();
  await expect(review(page).getByRole("button", { name: "Save for 1 coordinator" })).toBeEnabled();
  await say(page, "use the default list");
  await review(page).getByRole("button", { name: "Save for 1 coordinator" }).click();
  await expect(review(page).getByRole("heading")).toHaveText("Saved");
  await review(page).getByRole("button", { name: "Done" }).click();
  await expect(row(page, "example-own").locator(".lp-more")).toContainText("Default list");
});

test("after the reset can change without copying the default list", async ({ page, request }) => {
  await open(page, request);
  await edit(page, "example-api");
  const group = editor(page).getByRole("group", { name: "After the reset" });
  test.skip(!(await group.count()), "this core has no choice after the reset");
  const automatic = group.getByRole("radio", { name: /first pick/ });
  await automatic.check();
  const sent = page.waitForRequest(/\/limits\/prepare$/);
  await editor(page).getByRole("button", { name: "Review" }).click();
  expect((await sent).postDataJSON()).toEqual({ loops: [expect.any(String)], goBack: "automatic" });
  await expect(review(page)).toContainText(/Goes back to .+ by itself once its limit has reset\./);
  await review(page).getByRole("button", { name: /^Save for/ }).click();
  await review(page).getByRole("button", { name: "Done" }).click();
  await page.reload();
  await edit(page, "example-api");
  await expect(automatic).toBeChecked();
  await expect(editor(page).getByText("Use the default list…")).toHaveCount(0);
});
