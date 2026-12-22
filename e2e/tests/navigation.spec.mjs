import { expect, test } from "@playwright/test";

const root = "/s/dev/studio/";
const first = "shared-owner-rules-record";
const second = "lane-handoff-pointer";

const surfaces = {
  overview: {
    start: root,
    read: "**/board?*",
    older: { link: '#board a.loop-link[href="?loop=k-api"]', url: /\/studio\/\?loop=k-api$/, title: "Example API · Coordinator" },
    newer: { link: 'li.need[data-key="k-docs"] a[data-nav]', url: /\/studio\/\?loop=k-docs$/, title: "Example docs" },
    heading: "#loop-title",
  },
  memory: {
    start: `${root}memory`,
    read: "**/memory/record?*",
    older: { link: `.index-item[data-record="${first}"] a.index-card`, url: new RegExp(`memory\\?record=${first}$`), title: "Shared owner rules record" },
    newer: { link: `.index-item[data-record="${second}"] a.index-card`, url: new RegExp(`memory\\?record=${second}$`), title: "Lane handoff pointer convention" },
    heading: "aside.mem-r #record-title",
  },
};

const failures = ["connection", "status", "body"];

async function finish(route, failure) {
  if (failure === "connection") return route.abort("connectionfailed");
  if (failure === "status") return route.fulfill({ status: 503, body: "offline" });
  return route.continue();
}

async function breakBodies(page) {
  await page.evaluate(() => {
    const text = Response.prototype.text;
    Response.prototype.text = function () {
      if (/\/(board|memory\/record)\?/.test(this.url)) {
        return text.call(this).then(() => Promise.reject(new TypeError("body dropped")));
      }
      return text.call(this);
    };
  });
}

async function failReads(page, surface, failure) {
  if (failure === "body") await breakBodies(page);
  await page.route(surface.read, (route) => finish(route, failure));
}

async function holdNextRead(page, pattern) {
  let release;
  let arrived;
  const released = new Promise((resolve) => { release = resolve; });
  const seen = new Promise((resolve) => { arrived = resolve; });
  await page.route(pattern, async (route) => {
    arrived();
    const failure = await released;
    await finish(route, failure).catch(() => {});
  }, { times: 1 });
  return { seen, release };
}

async function start(page, surface) {
  await page.goto(surface.start);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await page.evaluate(() => { window.__samePage = true; });
}

async function open(page, surface, item) {
  await page.locator(item.link).first().click();
  await shows(page, surface, item);
}

async function shows(page, surface, item) {
  await expect(page).toHaveURL(item.url);
  await expect(page.locator(surface.heading)).toHaveText(item.title);
}

async function settle(page) {
  await page.waitForTimeout(400);
  await page.waitForLoadState("load");
}

const samePage = (page) => page.evaluate(() => window.__samePage === true);
const entries = (page) => page.evaluate(() => history.length);

test.beforeEach(async ({ request }) => {
  await request.post("/fixture/reset");
});

for (const [name, surface] of Object.entries(surfaces)) {
  for (const failure of failures) {
    test(`${name}: Back shows its own page after a ${failure} failure and keeps Forward`, async ({ page }) => {
      await start(page, surface);
      await open(page, surface, surface.older);
      if (name === "memory") await open(page, surface, surface.newer);
      const top = name === "memory" ? surface.newer : surface.older;
      const before = await entries(page);
      await failReads(page, surface, failure);

      await page.goBack();
      if (name === "memory") {
        await shows(page, surface, surface.older);
      } else {
        await expect(page).toHaveURL(/\/studio\/$/);
        await expect(page.locator(surface.heading)).toHaveCount(0);
      }
      await settle(page);
      expect(await entries(page)).toBe(before);

      await page.unrouteAll();
      await page.goForward();
      await shows(page, surface, top);
    });

    test(`${name}: a click opens its page after a ${failure} failure and adds one entry`, async ({ page }) => {
      await start(page, surface);
      const before = await entries(page);
      await failReads(page, surface, failure);
      await page.locator(surface.older.link).first().click();
      await shows(page, surface, surface.older);
      await settle(page);
      expect(await entries(page)).toBe(before + 1);
      await page.unrouteAll();
      await page.goBack();
      await expect(page).toHaveURL(new RegExp(`${surface.start}$`));
    });

    test(`${name}: a late ${failure} failure leaves the newer page alone`, async ({ page }) => {
      await start(page, surface);
      const held = await holdNextRead(page, surface.read);
      await page.locator(surface.older.link).first().click();
      await held.seen;
      await open(page, surface, surface.newer);
      if (failure === "body") await breakBodies(page);
      held.release(failure);
      await settle(page);
      await shows(page, surface, surface.newer);
      expect(await samePage(page)).toBe(true);
    });
  }

  for (const outcome of ["success", "connection", "status"]) {
    test(`${name}: Back then Forward ignores the late ${outcome} of Back`, async ({ page }) => {
      await start(page, surface);
      await open(page, surface, surface.older);
      const top = name === "memory" ? surface.newer : surface.older;
      if (name === "memory") await open(page, surface, top);
      await page.route("**/events?*", (route) => route.abort());
      const before = await entries(page);
      const held = await holdNextRead(page, surface.read);
      await page.goBack();
      await held.seen;
      await page.goForward();
      await expect(page).toHaveURL(top.url);
      held.release(outcome);
      await settle(page);
      await shows(page, surface, top);
      expect(await samePage(page)).toBe(true);
      expect(await entries(page)).toBe(before);
    });
  }

  test(`${name}: a late failure does not replace a page the person is leaving for`, async ({ page }) => {
    await start(page, surface);
    const held = await holdNextRead(page, surface.read);
    const leaving = await holdNextRead(page, "**/studio/settings");
    await page.locator(surface.older.link).first().click();
    await held.seen;
    await page.evaluate(() => { document.querySelector('nav a[href$="settings"]').click(); });
    await leaving.seen;
    held.release("status");
    await page.waitForTimeout(400);
    leaving.release("success");
    await expect(page).toHaveURL(/\/studio\/settings$/);
    await settle(page);
    await expect(page).toHaveURL(/\/studio\/settings$/);
  });

  test(`${name}: a click during a recovery load wins`, async ({ page }) => {
    await start(page, surface);
    await page.route(surface.read, (route) => finish(route, "status"), { times: 1 });
    const loading = await holdNextRead(page, (url) => surface.older.url.test(url.href));
    await page.evaluate(([older, newer]) => {
      addEventListener("beforeunload", () => {
        setTimeout(() => document.querySelector(newer).click(), 200);
      }, { once: true });
      setTimeout(() => document.querySelector(older).click());
    }, [surface.older.link, surface.newer.link]);
    await loading.seen;
    await page.waitForTimeout(600);
    loading.release("success");
    await settle(page);
    await shows(page, surface, surface.newer);
    expect(await samePage(page)).toBe(true);
    await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
    expect(await page.evaluate(() => reconnect.source.readyState)).toBe(1);
  });
}

test("Back with a fragment in the address recovers the page", async ({ page }) => {
  const surface = surfaces.overview;
  await page.goto(`${root}#board`);
  await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
  await open(page, surface, surface.older);
  await failReads(page, surface, "connection");
  await page.goBack();
  await expect(page).toHaveURL(/\/studio\/#board$/);
  await expect(page.locator(surface.heading)).toHaveCount(0);
});

test("changing the fragment keeps a click that is still loading", async ({ page }) => {
  const surface = surfaces.overview;
  await start(page, surface);
  const held = await holdNextRead(page, surface.read);
  await page.locator(surface.older.link).first().click();
  await held.seen;
  await page.evaluate(() => { location.hash = "board"; });
  await expect(page).toHaveURL(/#board$/);
  held.release("success");
  await shows(page, surface, surface.older);
  expect(await samePage(page)).toBe(true);
});

test("a refresh started on one page never fills the next", async ({ page }) => {
  const surface = surfaces.overview;
  await start(page, surface);
  await page.route("**/events?*", (route) => route.abort());
  const held = await holdNextRead(page, surface.read);
  await page.evaluate(() => { refreshBoard(); });
  await held.seen;
  await open(page, surface, surface.older);
  held.release("success");
  await settle(page);
  await shows(page, surface, surface.older);
});

test("a refresh during Back reads the page still shown", async ({ page }) => {
  const surface = surfaces.overview;
  await start(page, surface);
  await open(page, surface, surface.older);
  await page.route("**/events?*", (route) => route.abort());
  const held = await holdNextRead(page, surface.read);
  await page.goBack();
  await held.seen;
  await page.evaluate(() => refreshBoard());
  await page.goForward();
  held.release("success");
  await settle(page);
  await shows(page, surface, surface.older);
});

test("a restored page whose Back was interrupted reads its own address", async ({ page }) => {
  const surface = surfaces.overview;
  await start(page, surface);
  await open(page, surface, surface.older);
  await page.route("**/events?*", (route) => route.abort());
  const held = await holdNextRead(page, surface.read);
  await page.goBack();
  await held.seen;
  await page.evaluate(() => {
    dispatchEvent(new Event("beforeunload"));
    dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
  });
  await expect(page.locator(surface.heading)).toHaveCount(0);
  await expect(page).toHaveURL(/\/studio\/$/);
  held.release("connection");
});

test("Memory: a click during the reload for an earlier search wins", async ({ page }) => {
  const surface = surfaces.memory;
  await start(page, surface);
  await page.evaluate(() => { history.replaceState(null, "", "memory?q=handoff"); });
  await open(page, surface, surface.older);
  const loading = await holdNextRead(page, "**/memory?q=handoff");
  await page.evaluate((newer) => {
    addEventListener("beforeunload", () => {
      setTimeout(() => document.querySelector(newer).click(), 200);
    }, { once: true });
    setTimeout(() => history.back());
  }, surface.newer.link);
  await loading.seen;
  await page.waitForTimeout(600);
  loading.release("success");
  await settle(page);
  await shows(page, surface, surface.newer);
});
