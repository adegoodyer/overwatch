// The live tests: a doc saved in a worktree shows in open pages with no reload (UAT 2.1, 2.6), search finds it (UAT 3.4) and a page left open
// says when overwatch stops and catches up when it is back (UAT 2.9). They run an overwatch of their own (scripts/e2e.sh).
const { test, expect } = require("@playwright/test");
const { spawn } = require("node:child_process");
const { mkdirSync, readFileSync, unlinkSync, writeFileSync } = require("node:fs");
const path = require("node:path");

const dir = process.env.LIVE_DIR;
const port = process.env.LIVE_PORT;
// how soon a save must show, in ms; a busy machine can allow itself longer
const within = Number(process.env.LIVE_WITHIN || 1000);
const base = `http://127.0.0.1:${port}`;

test.describe.configure({ mode: "serial" });

let server;
async function start() {
  for (const more of ["state", "sessions"]) mkdirSync(`${dir}-${more}`, { recursive: true });
  server = spawn(process.env.LIVE_BIN, ["serve"], {
    env: { ...process.env, OVERWATCH_CONFIG: path.join(dir, "overwatch.yaml"), OVERWATCH_STATE_DIR: `${dir}-state`, OVERWATCH_SESSIONS_DIR: `${dir}-sessions`, OVERWATCH_LISTEN: `127.0.0.1:${port}` },
    stdio: "ignore",
  });
  await expect(async () => expect((await fetch(`${base}/readyz`)).status).toBe(200)).toPass({ timeout: 10_000 });
}
async function stop() {
  const gone = new Promise((done) => server.once("exit", done));
  const asked = Date.now();
  server.kill("SIGTERM");
  await gone;
  return Date.now() - asked;
}

// edit changes a doc in the example's worktree
function edit(doc, from, to) {
  const file = path.join(dir, ".worktrees/feature-search/apps/ledger/docs", doc);
  const text = readFileSync(file, "utf8");
  expect(text).toContain(from);
  writeFileSync(file, text.replace(from, to));
}

test.beforeAll(start);
test.afterAll(stop);

test("ticking a criterion updates the overview, the project page and the feed", async ({ context }) => {
  const errors = [];
  const open = async (url) => {
    const page = await context.newPage();
    page.on("console", (m) => m.type() === "error" && errors.push(m.text()));
    page.on("pageerror", (e) => errors.push(String(e)));
    const stream = page.waitForResponse((r) => r.url().includes("/events"));
    await page.goto(base + url);
    await stream;
    await page.evaluate(() => {
      window.sameLoad = true;
      // when the page really changed: the assertions below only look every so often
      new MutationObserver(() => (window.changedAt ??= Date.now())).observe(document.getElementById("main"), { childList: true });
    });
    return page;
  };
  const overview = await open("/");
  const project = await open("/p/example/ledger?v=feature-search");
  const activity = await open("/activity");
  await expect(activity.locator("#main")).toContainText("Nothing has changed yet");
  const tests = project.locator(".panel").filter({ has: project.locator("#uat-h") });
  const count = async () => parseInt(await tests.locator(".panel-h .count").innerText(), 10);
  const before = await count();
  // a phase the reader opened stays open, and the keyboard stays where it was
  const phase = tests.locator("details").last();
  await phase.locator("summary").click();
  await project.locator(".tabs a").nth(1).focus();

  const saved = Date.now();
  edit("02-user-acceptance-tests.md", "| ⬜ |", "| ✅ |");
  for (const page of [overview, project, activity]) {
    const says = page === overview ? page.locator(".news li").first() : page.locator(".feed li").first();
    await expect(says).toContainText(page === overview ? "1 criterion met" : /criterion .* ticked/, { timeout: 5000 });
    expect((await page.evaluate(() => window.changedAt)) - saved).toBeLessThan(within);
  }
  await expect.poll(count).toBe(before + 1);
  await expect(phase).toHaveAttribute("open", "");
  await expect(project.locator(".tabs a").nth(1)).toBeFocused();
  for (const page of [overview, project, activity]) {
    expect(await page.evaluate(() => window.sameLoad)).toBe(true);
  }
  await expect(activity.locator(".feed li").first()).toContainText("feature-search");
  await activity.locator(".feed li a").first().click();
  await expect(activity).toHaveURL(/\/doc\/uat\?v=feature-search/);
  expect(errors).toEqual([]);
});

// UAT 4.7: the reader's view, selection and open list are left alone.
test("ticking a step in a worktree updates its map", async ({ page }) => {
  const errors = [];
  page.on("console", (m) => m.type() === "error" && errors.push(m.text()));
  page.on("pageerror", (e) => errors.push(String(e)));
  const stream = page.waitForResponse((r) => r.url().includes("/events"));
  await page.goto(base + "/p/example/ledger/phases/map?v=feature-search");
  await stream;
  const map = page.locator(".map[data-drawn]");
  const label = (id) => map.evaluate((el, n) => el._cyreg.cy.nodes().filter((x) => (x.data("label") || "").replace("✓ ", "").startsWith(n)).first().data("label"), id);
  const view = () => map.evaluate((el) => [el._cyreg.cy.zoom(), el._cyreg.cy.pan()]);
  await map.focus();
  await page.keyboard.press("n");
  await page.keyboard.press("+");
  await page.click("#map-key summary");
  await page.click("[data-map=order]");
  const title = (await page.locator("#map-said").textContent()).split(" ")[0];
  const before = await view();
  const open = "| ⬜ | " + title + " ";
  expect(await label(title)).toMatch(/to do/);

  const saved = Date.now();
  edit("03-roadmap.md", open, open.replace("⬜", "✅ 2027-01-20"));
  await expect.poll(() => label(title), { timeout: 5000, intervals: [50] }).toMatch(/^✓/);
  expect(Date.now() - saved).toBeLessThan(within);
  await expect(page.locator("#map-said")).toContainText("done");
  expect(await view()).toEqual(before);
  expect(await map.evaluate((el) => el._cyreg.cy.$("edge.order").filter((e) => e.visible()).length)).toBe(0);

  edit("03-roadmap.md", open.replace("⬜", "✅ 2027-01-20"), open);
  await expect.poll(() => label(title), { timeout: 5000 }).toMatch(/to do/);
  expect(errors).toEqual([]);
});

test("a changed step can be searched for as soon as it is saved", async ({ request }) => {
  const found = async () => (await (await request.post(`${base}/search`, { form: { q: "marmalade" }, headers: { Origin: base } })).text()).includes("a second provider");
  expect(await found()).toBe(false);
  edit("03-roadmap.md", "a second provider's format", "a second provider's marmalade format");
  const saved = Date.now();
  while (!(await found()) && Date.now() - saved < 10_000) {
    await new Promise((r) => setTimeout(r, 20));
  }
  expect(Date.now() - saved).toBeLessThan(within);
  edit("03-roadmap.md", "marmalade ", "");
  await expect.poll(found).toBe(false);
});

test("a changed doc's diff follows the file", async ({ page }) => {
  const stream = page.waitForResponse((r) => r.url().includes("/events"));
  await page.goto(`${base}/p/example/ledger/doc/uat?v=feature-search`);
  await stream;
  await page.getByRole("link", { name: "Changes", exact: true }).click();
  await expect(page.locator(".hunk ins").first()).toContainText("✅");
  edit("02-user-acceptance-tests.md", "# ", "# Rewritten ");
  await expect(page.locator(".hunk ins").filter({ hasText: "Rewritten" })).toBeVisible();
});

test("a dismissed session stays away until it does something", async ({ page }) => {
  const file = path.join(`${dir}-sessions`, "dismissed-test.json");
  const write = (state, since) => writeFileSync(file, JSON.stringify({ id: "dismissed-test", name: "Closed tab", state, since, last: "", window: "VS Code: example" }));
  const row = page.locator(".run").filter({ hasText: "Closed tab" });
  try {
    write("idle", new Date(Date.now() - 6 * 3600_000).toISOString());
    const stream = page.waitForResponse((r) => r.url().includes("/events"));
    await page.goto(`${base}/sessions`);
    await stream;
    await page.locator(".hush summary").click();
    await page.evaluate(() => (window.same = true));
    await row.getByRole("button", { name: "Dismiss" }).click();
    await expect(row).toHaveCount(0);
    expect(await page.evaluate(() => window.same), "the page was loaded again").toBe(true);
    await expect(page.locator("#live")).toHaveAccessibleName("Live updates: live");
    write("busy", new Date().toISOString());
    await expect(row).toBeVisible(); // with no reload
    await expect(row.getByRole("button")).toHaveCount(0);
  } finally {
    unlinkSync(file);
  }
});

// A browser has six connections to one address, for all its tabs: a page left behind or in the background mustn't use them up.
test("pages left behind and tabs in the background leave room for a click", async ({ context }) => {
  await context.addInitScript(() => Object.defineProperty(document, "hidden", { get: () => window.away === true }));
  const quick = (page) => page.evaluate(() => Promise.race([fetch("/readyz").then((r) => r.status), new Promise((r) => setTimeout(() => r("stuck"), 3000))]));
  const page = await context.newPage();
  await page.goto(base);
  for (let i = 0; i < 8; i++) {
    await expect(page.locator("#live")).toHaveAccessibleName("Live updates: live");
    await page.evaluate(() => addEventListener("pagehide", () => { window.away = true; document.dispatchEvent(new Event("visibilitychange")); }));
    await page.locator(".site-nav a").nth(i % 2).click();
    await page.waitForLoadState();
  }
  expect(await quick(page)).toBe(200);
  const hide = (p, away) => p.evaluate((v) => { window.away = v; document.dispatchEvent(new Event("visibilitychange")); }, away);
  for (let i = 0; i < 7; i++) {
    const other = await context.newPage();
    await other.goto(base);
    await expect(other.locator("#live")).toHaveAccessibleName("Live updates: live");
    await hide(other, true);
  }
  expect(await quick(page)).toBe(200);
});

test("a session that needs you is in the title and, when asked for, a notification", async ({ page }) => {
  const file = path.join(`${dir}-sessions`, "alert-test.json");
  const write = (state, extra = {}) => writeFileSync(file, JSON.stringify({ id: "alert-test", name: "Alert me", state, since: new Date().toISOString(), last: "", window: "VS Code: example", link: "vscode://file/home/you/example/", ...extra }));
  await page.addInitScript(() => {
    window.told = [];
    window.Notification = class {
      static permission = "default";
      static requestPermission = async () => (window.Notification.permission = "granted");
      constructor(name, { body }) { window.told.push(`${name}: ${body}`); }
      close() {}
    };
    if (localStorage.getItem("overwatch.alerts") === "on") window.Notification.permission = "granted";
    document.hasFocus = () => false;
    Object.defineProperty(document, "hidden", { get: () => window.away === true });
  });
  await page.goto(`${base}/settings`);
  await page.locator("[data-alerts=on]").click();
  await expect(page.locator("[data-alerts=on]")).toHaveAttribute("aria-pressed", "true");
  try {
    write("busy");
    await page.goto(`${base}/sessions`);
    await expect(page.locator(".run").filter({ hasText: "Alert me" })).toBeVisible();
    await expect(page.locator("#live")).toHaveAccessibleName("Live updates: live");
    expect(await page.evaluate(() => window.told)).toEqual([]);
    const before = parseInt((await page.title()).match(/^\((\d+)\)/)?.[1] ?? "0", 10);
    await page.evaluate(() => { window.away = true; document.dispatchEvent(new Event("visibilitychange")); });
    write("waiting", { for: "an answer" });
    await expect.poll(() => page.evaluate(() => window.told)).toEqual(["Alert me: Waiting for an answer"]); // from the background
    expect(await page.title()).toBe(`(${before + 1}) Sessions - Overwatch`);
    // the first click is for the window, and what the second is for outlives a refresh
    await page.goto(`${base}/sessions`);
    const row = page.locator(".run").filter({ hasText: "Alert me" });
    const detail = page.locator("#main .card");
    await row.locator(".run-name a").click();
    await expect(detail.locator("h2")).toHaveText("Alert me");
    await page.evaluate(() => document.addEventListener("click", (e) => { (window.stopped ??= []).push(e.defaultPrevented); e.preventDefault(); }));
    await detail.locator("[data-chat]").click();
    await expect(detail.locator(".run-again")).toHaveText("Click again to open the chat");
    write("waiting", { for: "permission" });
    await expect(row).toContainText("waiting for permission");
    await expect(detail.locator(".run-again")).toHaveText("Click again to open the chat");
    await detail.locator("[data-chat]").click();
    expect(await page.evaluate(() => window.stopped)).toEqual([false, true]);
  } finally {
    unlinkSync(file);
  }
});

test("what changes glides to its place, and stands still for a reader who asked for less motion", async ({ page }) => {
  const file = path.join(`${dir}-sessions`, "glide-test.json");
  const write = (state, ago) => writeFileSync(file, JSON.stringify({ id: "glide-test", name: "Glide", state, for: "permission", since: new Date(Date.now() - ago * 1000).toISOString(), last: "", window: "VS Code: example" }));
  await page.addInitScript(() => {
    window.moved = [];
    const was = Element.prototype.animate;
    Element.prototype.animate = function (frames, opts) { window.moved.push(this.dataset?.move ?? this.tagName); return was.call(this, frames, opts); };
  });
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  try {
    for (const reducedMotion of ["no-preference", "reduce"]) {
      await page.emulateMedia({ reducedMotion });
      write("busy", 60);
      await page.goto(`${base}/sessions`);
      await expect(page.locator("#live")).toHaveAccessibleName("Live updates: live");
      const row = page.locator(".run").filter({ hasText: "Glide" });
      await expect(row).toHaveClass(/is-busy/);
      await page.evaluate(() => (window.moved.length = 0));
      write("waiting", 3600);
      await expect(row).toHaveClass(/is-waiting/);
      expect((await page.evaluate(() => window.moved)).length > 0).toBe(reducedMotion === "no-preference");
    }
    // the bars move by themselves
    const x = () => page.locator(".run rect[data-to]").first().getAttribute("x");
    if (await page.locator(".run rect[data-to]").count()) {
      const before = await x();
      await expect.poll(x, { timeout: 12_000 }).not.toBe(before);
    }
    expect(errors).toEqual([]);
  } finally {
    unlinkSync(file);
  }
});

test("an open page says when overwatch stops and catches up when it is back", async ({ page }) => {
  await page.goto(`${base}/p/example/ledger?v=feature-search`);
  const banner = page.locator("#live-stopped");
  await expect(banner).toBeHidden();
  const mark = page.locator("#live");
  await expect(mark).toHaveAccessibleName("Live updates: live");
  await mark.click();
  const info = page.locator("#live-info");
  await expect(info).toContainText("updates by itself");
  expect(await stop()).toBeLessThan(3000); // an open page doesn't hold the stop up
  await expect(banner).toBeVisible();
  await expect(banner).toContainText("Live updates stopped");
  await expect(mark).toHaveAccessibleName("Live updates: stopped");
  await expect(info).toContainText("may be out of date"); // it stays open and follows
  await page.keyboard.press("Escape");
  await expect(info).toBeHidden();
  edit("03-roadmap.md", "| ⬜ |", "| ✅ |");
  await start();
  await expect(banner).toBeHidden({ timeout: 10_000 });
  await expect(mark).toHaveAccessibleName("Live updates: live");
  await expect(page.locator(".panel-h").filter({ hasText: "Roadmap" })).toContainText("5 / 5 steps");
  await page.goto(`${base}/activity`); // what changed before the stop is still there
  await expect(page.locator(".feed")).toContainText(/criterion .* ticked/);
});

test("a starred project goes to the top of every list, in every open page and after a restart", async ({ page, context }) => {
  await page.goto(`${base}/projects`);
  const names = page.locator("table.projects .pname");
  const usual = await names.allInnerTexts();
  const last = usual[usual.length - 1];
  const other = await context.newPage();
  await other.goto(`${base}/phases`);
  await expect(other.locator("#live")).toHaveAccessibleName("Live updates: live");
  await page.evaluate(() => (window.same = true));
  const star = page.getByRole("button", { name: `Star ${last}`, exact: true });
  await star.click();
  await expect(names.first()).toHaveText(last);
  await expect(star).toHaveAttribute("aria-pressed", "true");
  await expect(star).toBeFocused();
  expect(await page.evaluate(() => window.same), "the page was loaded again").toBe(true);
  await expect(other.locator(".proj h2").first()).toHaveText(last);
  await stop();
  await start();
  await page.goto(`${base}/projects`); // after a restart
  await expect(names.first()).toHaveText(last);
  await page.goto(`${base}/settings`); // which doesn't update by itself, so its stars turn on the spot
  await page.getByRole("group", { name: "Starred projects first" }).getByRole("button", { name: "Off" }).click();
  await page.goto(`${base}/projects`);
  expect(await names.allInnerTexts()).toEqual(usual);
  await page.goto(`${base}/settings`);
  await page.getByRole("group", { name: "Starred projects first" }).getByRole("button", { name: "On", exact: true }).click();
  await star.click();
  await expect(star).toHaveAttribute("aria-pressed", "false");
  await page.goto(`${base}/projects`);
  expect(await names.allInnerTexts()).toEqual(usual);
});

test("a star chosen while reading a roadmap leaves that roadmap open", async ({ page }) => {
  await page.goto(`${base}/roadmaps`);
  const last = page.locator(".reader-list a").last();
  const reading = decodeURIComponent((await last.getAttribute("href")).split("/").pop());
  await last.click();
  await expect(page.locator(".reader-h h2")).toHaveText(reading); // the page changes in place, so the click doesn't wait for it
  const star = page.locator(".reader-h").getByRole("button", { name: `Star ${reading}` });
  await star.click();
  await expect(page.locator(".reader-name").first()).toContainText(reading);
  await expect(page.locator(".reader-h h2")).toHaveText(reading);
  await star.click();
  await expect(page.locator(".reader-name").last()).toContainText(reading);
});

test("the project menu on Activity is a narrow list under its button, with the names in line at the left", async ({ page }) => {
  for (const project of ["ledger", "rollouts", "certs"]) {
    const file = path.join(dir, "apps", project, "README.md");
    writeFileSync(file, readFileSync(file, "utf8") + "\nOne more line.\n");
  }
  const menu = page.locator(".feed-filters .menu nav"); // by role it is missing while closed
  const button = page.locator(".feed-filters .menu summary");
  await expect(async () => {
    await page.goto(`${base}/activity`);
    expect(await menu.locator("a").count()).toBeGreaterThanOrEqual(4); // All and the three
  }).toPass({ timeout: 10_000 });
  for (const width of [1360, 360]) {
    await page.setViewportSize({ width, height: 768 });
    await page.goto(`${base}/activity`);
    await button.click();
    const [box, under] = [await menu.boundingBox(), await button.boundingBox()];
    expect(box.width, `at ${width}`).toBeLessThan(330);
    expect(box.y).toBeGreaterThanOrEqual(under.y + under.height);
    expect(Math.abs(box.x + box.width - under.x - under.width)).toBeLessThan(1);
    const names = await menu.locator("a").evaluateAll((links) => links.map((a) => {
      const text = document.createRange();
      text.selectNodeContents(a);
      return { left: Math.round(text.getBoundingClientRect().x), height: a.getBoundingClientRect().height };
    }));
    expect(new Set(names.map((n) => n.left)).size, "the names line up").toBe(1);
    if (width === 360) for (const n of names) expect(n.height).toBeGreaterThanOrEqual(44);
  }
  await menu.getByRole("link", { name: /^rollouts/ }).click();
  await expect(page.locator(".feed-filters .chip")).toContainText("rollouts");
});
