import { test, expect } from "@playwright/test";

const studio = "/s/dev/studio/";
const pages = ["./", "work", "accounts", "routes", "memory", "skills", "schedules", "settings", "#ask"];
const isPhone = (info) => info.project.name.startsWith("phone");

test("a Telegram outage is said under Notification choices and leaves the host card alone", async ({ page, request }) => {
  await request.post("/fixture/reset");
  await page.goto(studio + "settings");
  const problem = page.locator("[data-settings-notifications] [data-notify-problem]");
  await expect(page.locator("[data-host-level]")).toHaveText("Healthy");
  await expect(problem).toBeHidden();

  await request.post("/fixture/telegram?value=unreachable");
  await page.reload();
  await expect(problem).toBeVisible();
  await expect(problem).toContainText("Telegram could not be reached");
  await expect(page.locator("[data-host-level]")).toHaveText("Healthy");
  await expect(page.locator("[data-host-message]")).toHaveText("No active host notices.");
  await expect(page.locator("[data-settings-host]")).not.toContainText("Telegram");

  await page.goto(studio);
  await expect(page.locator("[data-host-banner]")).toContainText("Telegram could not be reached");
  await request.post("/fixture/reset");
});

for (const width of [800, 1080]) {
  for (const height of [300, 500, 700]) {
    test(`every item of the sidebar can be reached by keyboard and by scrolling at ${width} by ${height}`, async ({ page, request }, testInfo) => {
      test.skip(isPhone(testInfo), "a phone has tabs along the bottom");
      await request.post("/fixture/reset");
      await page.setViewportSize({ width, height });
      await page.goto(studio + "settings");
      await expect(page.locator("[data-live-state]").first()).toHaveAttribute("data-state", "live");
      await page.locator(".side .brand").focus();
      for (const href of pages) {
        await page.keyboard.press("Tab");
        const link = page.locator(`.side-nav a[href="${href}"]`);
        await expect(link).toBeFocused();
        await expect(link).toBeInViewport({ ratio: 1 });
        if (width === 800) {
          const gap = await link.evaluate((el) => {
            const label = el.querySelector(".nav-label").getBoundingClientRect();
            const box = el.getBoundingClientRect();
            return { middle: Math.abs(label.top + label.height / 2 - box.top - box.height / 2), right: label.left - box.right, width: label.width };
          });
          expect(gap.middle).toBeLessThanOrEqual(1.5);
          expect(gap.right).toBeGreaterThanOrEqual(0);
          expect(gap.width).toBeGreaterThan(20);
        }
      }
      const theme = page.locator("[data-theme-toggle]").locator("visible=true").first();
      await theme.focus();
      await expect(theme).toBeInViewport({ ratio: 1 });
      const side = page.locator("nav.side");
      await side.evaluate((el) => el.scrollTo(0, 0));
      await expect(page.locator(".side .brand")).toBeInViewport({ ratio: 1 });
      expect(await side.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
      if (height >= 500) {
        for (const href of pages) await expect(page.locator(`.side-nav a[href="${href}"]`)).toBeInViewport({ ratio: 1 });
      }
    });
  }
}
