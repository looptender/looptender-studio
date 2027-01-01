import { expect, test } from "@playwright/test";

const base = process.env.CORE_URL;
const names = ["example-api", "example-docs", "example-site"];
const settings = {
  config: { version: 1, routes: ["claude-haiku-5-5", "claude-sonnet-5-5"].map((model) => ({ account: "acct-example", model, effort: "low" })), caps: { toolCalls: 8, seconds: 120, perDay: 60 }, retention: { days: 30, conversations: 500, dontKeep: false } },
  choices: [],
  status: {},
};
const active = { which: "active" };
const sonnet = [{ model: "sonnet 5.5", effort: "low" }];

test.beforeEach(async ({ page, request }, testInfo) => {
  const world = await fetch(`${base}/ask-world`);
  testInfo.skip(world.status === 404, "this core has no fallback setup in Ask");
  await request.post("/fixture/reset");
  await page.route(/\/api\/v2\/$/, async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), person: true, changes: "all", ask: { state: "ready", route: "Haiku 5.5 · Example A" } } });
  });
  await page.route(/\/api\/v2\/ask\/settings$/, (route) => route.fulfill({ json: settings }));
  await page.route(/\/api\/v2\/ask$/, async (route) => {
    if (route.request().method() !== "POST") return route.fulfill({ json: { state: "ready", byAccount: [], today: 0, perDay: 60 } });
    const answer = await fetch(`${base}/ask`, { method: "POST", body: route.request().postData() });
    return route.fulfill({ status: answer.ok ? 202 : answer.status, contentType: "application/json", body: await answer.text() });
  });
  await page.route(/\/api\/v2\/ask\/[^/]+\/events$/, async (route) => {
    const conversation = await (await fetch(`${base}/ask/${route.request().url().split("/").at(-2)}`)).text();
    return route.fulfill({ headers: { "Content-Type": "text/event-stream" }, body: `event: conversation\ndata: ${conversation}\n\n` });
  });
  await page.goto("/s/dev/studio/routes");
  await page.locator(".side-nav a.nav-ask").click();
  await expect(page.locator("#ask-input")).toBeEnabled();
});

const understands = (form) => fetch(`${base}/ask/form`, { method: "POST", body: JSON.stringify({ setup: "fallbacks", ...form }) });

async function says(page, question, form) {
  await understands(form);
  const before = await page.locator("[data-ask-setup]").count();
  await page.locator("#ask-input").fill(question);
  await page.locator("#ask-send").click();
  await expect(page.locator("[data-ask-setup]")).toHaveCount(before + 1);
}

const card = (page) => page.locator("[data-ask-setup]").last();
const box = (page, name) => card(page).getByRole("checkbox", { name: new RegExp(name) });

async function ticked(page, want) {
  await expect.poll(async () => Promise.all(names.map(async (name) => ((await box(page, name).isChecked()) ? name : "")))).toEqual(names.map((name) => (want.includes(name) ? name : "")));
}

test("an untick stays through a change to the steps and a larger model", async ({ page }) => {
  await says(page, "all active coordinators go to sonnet 5.5 low", { coordinators: active, steps: sonnet });
  await ticked(page, names);
  await box(page, "example-site").uncheck();
  await says(page, "make it high", { coordinators: active, steps: [{ model: "sonnet 5.5", effort: "high" }] });
  await ticked(page, ["example-api", "example-docs"]);
  await box(page, "example-docs").uncheck();
  await page.locator("[data-larger]").last().click();
  await expect(page.locator("[data-ask-setup]")).toHaveCount(3);
  await ticked(page, ["example-api"]);
});

test("a question about another coordinator does not bring back the ticks of the one before", async ({ page }) => {
  const site = { which: "named", names: ["example-site"] };
  await says(page, "example-api goes to sonnet 5.5 low", { coordinators: { which: "named", names: ["example-api"] }, steps: sonnet });
  await ticked(page, ["example-api"]);
  await says(page, "example-site goes to astra", { coordinators: site, steps: [{ model: "astra" }] });
  const choice = card(page).locator(".lp-opts button").first();
  const model = (await choice.innerText()).split("\n")[0];
  await understands({ coordinators: site, steps: [{ model }] });
  await choice.click();
  await expect(page.locator("[data-ask-setup]")).toHaveCount(3);
  await ticked(page, ["example-site"]);
});

test("leaving one coordinator out keeps the others as they were ticked", async ({ page }) => {
  await says(page, "all active coordinators go to sonnet 5.5 low", { coordinators: active, steps: sonnet });
  await box(page, "example-site").uncheck();
  await says(page, "leave example-api out", { coordinators: { ...active, except: ["example-api"] }, steps: sonnet });
  await ticked(page, ["example-docs"]);
});
