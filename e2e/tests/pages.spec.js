// Going from page to page changes only the content (web/ts/pages.ts).
const { test, expect } = require("@playwright/test");

const nav = (page, name) => page.locator(".site-nav a", { hasText: name }).click();
const stay = (page) => page.evaluate(() => (window.stayed = true));
const stayed = (page) => page.evaluate(() => window.stayed === true);

test("the menu, the scripts and the connection stay while the content changes", async ({ page }) => {
  const problems = [];
  const streams = [];
  page.on("console", (m) => m.type() === "error" && problems.push(m.text()));
  page.on("pageerror", (e) => problems.push(String(e)));
  page.on("request", (r) => r.url().includes("/events") && streams.push(r.url()));
  await page.goto("/");
  await expect(page.locator("#live")).toHaveAccessibleName("Live updates: live");
  await stay(page);
  for (const [name, title] of [["Sessions", "Sessions"], ["Projects", "Projects"], ["Roadmaps", "Roadmaps"], ["Phases", "Phases"], ["Steps", "Your steps"], ["Worktrees", "Worktrees"], ["Activity", "Activity"], ["Usage", "Usage"], ["Home", "Home"]]) {
    await nav(page, name);
    await expect(page).toHaveTitle(new RegExp(`${title} - Overwatch$`));
    await expect(page.locator(".site-nav [aria-current] > span")).toHaveText(name);
  }
  expect(await stayed(page)).toBe(true);
  expect(streams).toHaveLength(1);
  expect(problems).toEqual([]);
});

test("Back and Forward go to the page and the place on it", async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 400 });
  await page.goto("/");
  await stay(page);
  await nav(page, "Phases");
  await expect(page.locator("h1")).toHaveText("Phases");
  await page.evaluate(() => scrollTo(0, 200));
  await nav(page, "Worktrees");
  await expect(page.locator("h1")).toHaveText("Worktrees");
  expect(await page.evaluate(() => scrollY)).toBe(0);
  await page.goBack();
  await expect(page.locator("h1")).toHaveText("Phases");
  await expect.poll(() => page.evaluate(() => scrollY)).toBe(200);
  await page.goForward();
  await expect(page.locator("h1")).toHaveText("Worktrees");
  expect(await stayed(page)).toBe(true);
});

test("a link to a place on another page goes there, and the keyboard goes with it", async ({ page }) => {
  await page.goto("/");
  await stay(page);
  await page.locator("#main .wait a[href*='#']").first().click();
  await expect(page).toHaveURL(/#/);
  await expect(page.locator(":target")).toBeInViewport();
  expect(await stayed(page)).toBe(true);
  await nav(page, "Projects");
  await page.locator("#main table").getByRole("link", { name: "ledger", exact: true }).click();
  await expect(page.locator("h1")).toBeFocused();
});

test("Settings works when it is reached from another page", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Settings", exact: true }).click();
  await expect(page.locator("h1")).toHaveText("Settings");
  await expect(page.locator("#live")).toBeHidden();
  const dark = page.getByRole("button", { name: "Dark", exact: true });
  await dark.click();
  await expect(dark).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await nav(page, "Home");
  await expect(page.locator("#live")).toBeVisible();
});

test("a map loads as a page of its own, and so does what can't be fetched", async ({ page }) => {
  await page.goto("/phases");
  await stay(page);
  await page.locator(".proj-map").last().click();
  await expect(page.locator(".map[data-drawn]")).toBeVisible();
  expect(await stayed(page)).toBe(false);
  await page.goto("/");
  await stay(page);
  await page.route("**/projects", (r) => (r.request().resourceType() === "fetch" ? r.abort() : r.continue()));
  await nav(page, "Projects");
  await expect(page.locator("h1")).toHaveText("Projects");
  expect(await stayed(page)).toBe(false);
});
