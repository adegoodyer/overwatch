// The Usage page on the example's made-up usage (examples/make-usage.sh).
const { test, expect } = require("@playwright/test");

const number = (s) => Number(s.replace("%", "").replace("−", "-"));

test("every grouping adds up to the share of the week used (UAT 6.7)", async ({ page }) => {
  for (const [by, group] of [["By phase", "Phase"], ["By project", "Project"], ["By model", "Model"]]) {
    await page.goto("/usage");
    await page.getByRole("navigation", { name: "Group by" }).getByRole("link", { name: by }).click();
    const table = page.getByRole("region", { name: `What each ${group.toLowerCase()} cost` }).getByRole("table");
    const used = 1 + (await table.locator("thead th").allTextContents()).indexOf("Used");
    const rows = (await table.locator(`tbody tr > :nth-child(${used})`).allTextContents()).map(number);
    const all = number(await table.locator(`tfoot tr > :nth-child(${used})`).textContent());
    expect(all).toBe(74);
    expect(Math.abs(rows.reduce((a, b) => a + b, 0) - all), by).toBeLessThanOrEqual(0.05 * rows.length);
  }
});

test("the burndown says its figures in words, and the days are named (UAT 6.9)", async ({ page }) => {
  await page.goto("/usage");
  await expect(page.getByRole("heading", { name: "26% left" })).toBeVisible();
  await expect(page.getByRole("img", { name: /from 100% at the start to 26%\. .*even pace.*reset/ })).toBeVisible();
  const first = page.locator(".burn-days time").first();
  expect(await first.textContent()).toBe(await first.evaluate((t) => new Date(t.dateTime).toLocaleDateString("en-GB", { weekday: "short" })));
});

test("a heavy chat is told to start afresh only while it runs (UAT 6.12)", async ({ page }) => {
  await page.goto("/usage");
  const chats = page.getByRole("region", { name: "Heavy chats" });
  await expect(chats.getByRole("row", { name: /Second provider format/ })).toContainText("start a fresh chat");
  await expect(chats.getByRole("row", { name: /Stuck rollouts/ })).not.toContainText("start a fresh chat");
});

test("the week before is a click away", async ({ page }) => {
  await page.goto("/usage");
  await page.getByRole("link", { name: "Week before" }).click();
  await expect(page.locator("h1")).toHaveText("3 steps finished with 59.2% of the week");
  await page.getByRole("link", { name: "Week after" }).click();
  await expect(page).toHaveURL(/\/usage$/);
});

test("it fits a phone and a large text size", async ({ page }) => {
  for (const [width, size] of [[360, "m"], [360, "xl"], [1100, "xl"], [1440, "m"]]) {
    await page.setViewportSize({ width, height: 800 });
    await page.goto("/usage");
    await page.evaluate((s) => document.documentElement.setAttribute("data-text-size", s), size);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), `${width} ${size}`).toBeLessThanOrEqual(0);
  }
});

test("a choice changes the page in place, its highlight slides and Back undoes it", async ({ page }) => {
  await page.goto("/usage");
  await page.evaluate(() => {
    window.stayed = true;
    document.addEventListener("htmx:afterSwap", () => (window.slid = document.getAnimations().some((a) => a.effect.pseudoElement === "::before")));
  });
  const by = page.getByRole("navigation", { name: "Group by" });
  await by.getByRole("link", { name: "By model" }).click();
  await expect(page.getByRole("heading", { name: "What each model cost" })).toBeVisible();
  await expect(page).toHaveURL(/by=model/);
  await expect(by.getByRole("link", { name: "By model" })).toHaveAttribute("aria-current", /.+/);
  expect(await page.evaluate(() => [window.stayed, window.slid])).toEqual([true, true]);
  await page.goBack();
  await expect(page.getByRole("heading", { name: "What each phase cost" })).toBeVisible();
  expect(await page.evaluate(() => window.stayed)).toBe(true);
});

test("the highlight doesn't slide for a reader who asked for less motion", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/usage");
  await page.evaluate(() => document.addEventListener("htmx:afterSwap", () => (window.slid = document.getAnimations().length)));
  await page.getByRole("link", { name: "By model" }).click();
  await expect(page.getByRole("heading", { name: "What each model cost" })).toBeVisible();
  expect(await page.evaluate(() => window.slid)).toBe(0);
});
