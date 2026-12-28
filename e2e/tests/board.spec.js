const { test, expect } = require("@playwright/test");

test("the overview lists every example project with its status", async ({ page }) => {
  await page.goto("/projects");
  const rows = page.locator("table.projects tbody tr");
  await expect(rows).toHaveCount(7);
  await expect(page.locator('a.pname[href="/p/example/ledger"]')).toBeVisible();
  await expect(rows.filter({ hasText: "ledger" }).locator(".pill")).toHaveText("building");
  await expect(rows.filter({ hasText: "certs" }).locator(".pill")).toHaveText("live");
  await expect(rows.filter({ hasText: "beacon" })).toContainText("draft in feature-search");
  await expect(rows.filter({ hasText: "ledger" })).toContainText("changed in feature-search");
  await expect(rows.filter({ hasText: "ledger" })).toContainText("3 / 5"); // steps done on master
});

test("what the checks found is counted on the overview and listed on the project", async ({ page }) => {
  await page.goto("/projects");
  const rollouts = page.locator("table.projects tbody tr").filter({ hasText: "rollouts" });
  await expect(rollouts.locator('[data-label="Checks"]')).toContainText(/\d+ warnings/);
  await rollouts.getByRole("link", { name: "rollouts", exact: true }).click();
  const panel = page.locator("section").filter({ has: page.getByRole("heading", { name: "To check" }) });
  await expect(panel).toContainText("step 1.2 is on line 9 as well as line 10");
  await expect(panel).toContainText("apps/rollouts/docs/03-roadmap.md line 10");
  await expect(page.locator(".items li").filter({ hasText: "stuck rollouts" })).toHaveCount(1); // and both rows still show
  await expect(page.locator(".items li").filter({ hasText: /1\.2\s+the list/ })).toHaveCount(1);
});

test("a worktree's version shows its own progress", async ({ page }) => {
  await page.goto("/p/example/ledger");
  await page.getByRole("link", { name: /feature-search/ }).click();
  await expect(page).toHaveURL(/\?v=feature-search/);
  await expect(page.locator(".panel-h").filter({ hasText: "Roadmap" })).toContainText("4 / 5 steps");
  await expect(page.locator(".tabs")).toContainText("changed");
});

test("a doc shows its diagram for the theme overwatch is set to", async ({ page }) => {
  await page.goto("/p/example/ledger/doc/spec");
  const light = page.locator(".themed .theme-light");
  const dark = page.locator(".themed .theme-dark");
  await expect(light).toBeVisible();
  await expect(dark).toBeHidden();
  await page.getByRole("button", { name: "Switch: light or dark" }).click();
  await expect(dark).toBeVisible();
  await expect(light).toBeHidden();
  const res = await page.request.get(await dark.getAttribute("src"));
  expect(res.status()).toBe(200);
});

test("overwatch's own 404 page", async ({ page }) => {
  const res = await page.goto("/no-such-page");
  expect(res.status()).toBe(404);
  await expect(page.locator("h1")).toHaveText("Not found");
});

test("a search query in the URL never reaches the log", async ({ page }) => {
  // scripts/e2e.sh searches the log for this text once the tests are done (UAT X.3)
  await page.goto("/projects?q=secret-search-text");
  await expect(page.locator("h1")).toHaveText("Projects");
});

test("a click anywhere on a project's row opens it, and the row's own links still work", async ({ page }) => {
  await page.goto("/projects");
  const ledger = page.locator("table.projects tbody tr").filter({ hasText: "ledger" });
  await ledger.click({ position: { x: 20, y: 5 } }); // a corner of the row, not on any of its words
  await expect(page).toHaveURL(/\/p\/example\/ledger$/);
  await page.goBack();
  await ledger.getByRole("link", { name: "changed in feature-search" }).click();
  await expect(page).toHaveURL(/\/p\/example\/ledger\?v=feature-search$/);
});

test("the decisions are one tab, and each leads to the next", async ({ page }) => {
  await page.goto("/p/example/ledger");
  const tabs = page.locator(".tabs");
  await expect(tabs).not.toContainText("ADR");
  await tabs.getByRole("link", { name: /^Decisions/ }).click();
  await expect(page).toHaveURL(/\/ledger\/decisions$/);
  await page.getByRole("link", { name: /^ADR 0001/ }).click();
  await expect(tabs.locator("[aria-current]")).toContainText("Decisions");
  await page.locator('.pager a[rel="next"]').click();
  await expect(page).toHaveURL(/adr-0002$/);
  await expect(page.locator('.pager a[rel="prev"]')).toContainText("ADR 0001");
});

test("the filters are behind a button, and one that is on can be removed without opening it", async ({ page }) => {
  await page.goto("/projects");
  const rows = page.locator("table.projects tbody tr");
  const live = page.locator(".filters").getByRole("link", { name: /^live/ });
  await expect(live).toBeHidden();
  await page.locator(".menu summary").click();
  await expect(live).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(live).toBeHidden();
  await page.locator(".menu summary").click();
  await live.click();
  await expect(page).toHaveURL(/\?status=live$/);
  await expect(rows).toHaveCount(2);
  await page.getByRole("link", { name: /status: live/ }).click();
  await expect(rows).toHaveCount(7);
});

test("a heading sorts, says which way and turns round", async ({ page }) => {
  await page.goto("/projects");
  const heading = (name) => page.locator("table.projects").getByRole("columnheader", { name });
  const names = () => page.locator("table.projects a.pname").allInnerTexts();
  await expect(heading("Project")).toHaveAttribute("aria-sort", "ascending");
  expect(await names()).toEqual(["beacon", "certs", "drills", "ledger", "rollouts", "shared", "wallboard"]);
  await heading("Steps").getByRole("link").click();
  await expect(heading("Steps")).toHaveAttribute("aria-sort", "descending");
  await expect(heading("Steps")).toContainText("↓");
  expect(await names()).toEqual(["certs", "rollouts", "ledger", "wallboard", "beacon", "drills", "shared"]); // no roadmap comes last
  await heading("Steps").getByRole("link").click();
  await expect(heading("Steps")).toHaveAttribute("aria-sort", "ascending");
  expect(await names()).toEqual(["wallboard", "ledger", "rollouts", "certs", "beacon", "drills", "shared"]);
});

test("a row shows the project's next step, which opens there", async ({ page }) => {
  await page.goto("/projects");
  const next = page.locator("table.projects tbody tr").filter({ hasText: "ledger" }).locator(".next-step");
  await expect(next).toContainText("1.2 CSV import");
  await next.click();
  await expect(page).toHaveURL(/\/ledger#step-1\.2$/);
  await expect(page.locator(":target")).toContainText("CSV import");
});

test("projects without a plan are listed too, and the filter can leave them out or show only them", async ({ page }) => {
  await page.goto("/projects?sort=-decisions");
  const rows = page.locator("table.projects tbody tr");
  const shared = rows.filter({ has: page.locator("a.pname", { hasText: "shared" }) });
  await expect(rows).toHaveCount(7);
  await expect(shared).toHaveCount(1);
  const pick = async (name) => {
    await page.locator(".menu summary").click();
    await page.locator(".filters").getByRole("link", { name }).click();
  };
  await pick(/^With a plan/);
  await expect(page).toHaveURL(/plan=with&sort=-decisions$/); // the sort stays
  await expect(rows).toHaveCount(6);
  await expect(shared).toHaveCount(0);
  await pick(/^Without a plan/);
  await expect(rows).toHaveCount(1);
  await expect(shared).toHaveCount(1);
  await page.getByRole("link", { name: /^without a plan/ }).click(); // the filter that is on
  await expect(rows).toHaveCount(7);
});

test("the strip leads to the projects with warnings", async ({ page }) => {
  await page.goto("/projects");
  const strip = page.getByRole("list", { name: "At a glance" });
  await strip.getByRole("link", { name: /warnings? in/ }).click();
  await expect(page).toHaveURL(/\?checks=warnings$/);
  await expect(page.locator("a.pname").filter({ hasText: "rollouts" })).toBeVisible();
  const [, projects] = (await strip.textContent()).match(/in (\d+) projects?/);
  expect(Number(projects)).toBeLessThan(7); // so the filter has something to leave out
  await expect(page.locator("a.pname")).toHaveCount(Number(projects));
  await page.locator("table.projects th").filter({ hasText: "Steps" }).getByRole("link").click();
  await expect(page).toHaveURL(/checks=warnings&sort=-steps/);
  await page.getByRole("link", { name: /with warnings/ }).click();
  await expect(page).toHaveURL(/\?sort=-steps$/);
});

test("on a wide screen nothing runs into the arrow or wraps", async ({ page }) => {
  for (const width of [1245, 1960]) {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/projects");
    const bad = await page.evaluate(() => {
      const out = [];
      for (const td of document.querySelectorAll("table.board.cards tr.row-link > :last-child, table.board.cards .pie .count")) {
        const box = td.closest("td").getBoundingClientRect();
        const text = document.createRange();
        text.selectNodeContents(td);
        const room = td.matches(".count") ? 0 : 28;
        if (text.getBoundingClientRect().right > box.right - room + 1) out.push(td.textContent.trim());
      }
      return out;
    });
    expect(bad, `at ${width}px`).toEqual([]);
  }
});

test("Sessions has those that need you first, each with its timeline, and opens a card for the one chosen", async ({ page }) => {
  await page.goto("/projects");
  await page.locator(".site-nav").getByRole("link", { name: "Sessions" }).click();
  await expect(page.locator("h1")).toHaveText("Sessions");
  await expect(page.locator(".site-nav [aria-current] > span")).toHaveText("Sessions");
  const run = page.locator(".run");
  await expect(page.locator(".run-name")).toHaveText(["Stuck rollouts", "Second provider format", "On-call panel"]);
  await expect(run.first()).toContainText("waiting for permission");
  await expect(run.nth(2)).toContainText("working");
  await expect(page.locator(".run-time").nth(1)).toHaveText(/^\d+ min$/);
  // the last bar of each ends now, at the right-hand edge
  for (const at of [0, 1, 2]) {
    const [track, bar] = [await run.nth(at).locator(".track").boundingBox(), await run.nth(at).locator("rect").last().boundingBox()];
    expect(Math.abs(track.x + track.width - 2 - bar.x - bar.width)).toBeLessThan(2.5);
  }
  await expect(run.nth(1).locator("rect.waiting")).toHaveCount(2);
  const detail = page.locator("#main .card");
  await expect(detail).toHaveCount(0); // none has a prompt that can be answered here
  await page.evaluate(() => (window.same = true)); // choosing one doesn't load the page again
  await run.nth(1).locator("a").click();
  await expect(detail.locator("h2")).toHaveText("Second provider format");
  await expect(detail).toContainText("Which columns should I keep?");
  await expect(page).toHaveURL(/open=a/);
  await expect(run.nth(1).locator("a")).toBeFocused();
  await page.getByRole("navigation", { name: "Length of the timeline" }).getByRole("link", { name: "1 h", exact: true }).click();
  await expect(page.locator(".lanes")).toHaveAttribute("data-hours", "1");
  await expect(run.nth(1).locator("rect")).toHaveCount(2);
  expect(await page.evaluate(() => window.same)).toBe(true);
  await expect(page.locator(".free")).toContainText("Every project with steps left has a session."); // all three have one
  await expect(page.getByRole("heading", { name: "Recent changes" })).toBeVisible();
  await detail.getByRole("link", { name: "ledger" }).click();
  await expect(page).toHaveURL(/\/p\/example\/ledger\?v=feature-search$/);
});

test("your steps are split into those you can start and those that wait, which say for what", async ({ page }) => {
  await page.goto("/yours"); // where it was up to v0.6
  await expect(page).toHaveURL(/\/steps$/);
  await expect(page.locator("h1")).toHaveText("Your steps");
  await expect(page.locator(".site-nav a > span")).toHaveText(["Home", "Sessions", "Projects", "Roadmaps", "Phases", "Steps", "Worktrees", "Activity", "Usage"]);
  await expect(page.getByRole("heading", { name: "Recent changes" })).toHaveCount(0);
  const part = (name) => page.locator("section").filter({ has: page.getByRole("heading", { name }) });
  await expect(part("Ready for you").locator("li")).toHaveCount(1);
  await expect(part("Ready for you")).toContainText("stuck rollouts");
  await expect(part("Coming up")).toContainText("a second provider's format");
  await expect(part("Coming up")).toContainText("Waits for 1.2 CSV import for the first provider");
  await expect(part("Coming up")).not.toContainText("Accounts and Imports");
  await expect(part("Ready for you").locator(".mine-part")).toHaveText("say how long is stuck");
  await part("Ready for you").getByRole("link").click();
  await expect(page).toHaveURL(/\/p\/example\/rollouts#/);
});

test("Roadmaps lists every project's roadmap beside the one being read", async ({ page }) => {
  await page.goto("/projects");
  await page.locator(".site-nav").getByRole("link", { name: "Roadmaps" }).click();
  await expect(page).toHaveURL(/\/roadmaps$/);
  await expect(page.locator(".site-nav [aria-current] > span")).toHaveText("Roadmaps");
  const list = page.getByRole("navigation", { name: "Roadmaps", exact: true });
  await list.getByRole("link", { name: "ledger" }).click();
  await expect(list.locator("[aria-current]")).toContainText("ledger");
  await expect(page.locator(".prose")).toContainText("a second provider's format");
  await expect(page.locator(".reader-h h2")).toHaveText("ledger");
  await expect(page.locator(".reader-h")).toContainText(/\d+ \/ \d+ steps/);
  await page.setViewportSize({ width: 1500, height: 800 }); // with the room, its sections are beside it
  const outline = page.getByRole("navigation", { name: "On this page" });
  await expect(outline.locator(".on")).toHaveCount(1);
  await outline.locator(".on a").click();
  await expect(page).toHaveURL(/#./);
  await page.getByRole("navigation", { name: "Versions of this roadmap" }).getByRole("link", { name: "feature-search" }).click();
  await expect(page).toHaveURL(/\/roadmaps\/example\/ledger\?v=feature-search$/);
  await page.setViewportSize({ width: 390, height: 800 }); // one at a time on a phone
  await expect(list).toBeHidden();
  await page.getByRole("link", { name: "All roadmaps" }).click();
  await expect(list).toBeVisible();
  await expect(page.locator(".prose")).toBeHidden();
});

test("the roadmaps are in alphabetical order and can be searched", async ({ page }) => {
  await page.goto("/roadmaps");
  const names = page.locator(".reader-name:visible");
  const all = await names.evaluateAll((n) => n.map((x) => x.firstChild.textContent.trim()));
  expect(all.length).toBeGreaterThan(1);
  expect(all).toEqual([...all].sort((a, b) => a.localeCompare(b)));
  const heights = await page.locator(".reader-list li").evaluateAll((n) => n.map((x) => x.getBoundingClientRect().height));
  expect(Math.max(...heights)).toBeLessThanOrEqual(40); // a line each, so a long list fits
  const box = page.getByRole("textbox", { name: "Find a roadmap" });
  await box.fill("LEDG");
  await expect(names).toHaveCount(1);
  await box.press("Enter");
  await expect(page).toHaveURL(/\/roadmaps\/example\/ledger$/);
  await box.fill("marmalade");
  await expect(names).toHaveCount(0);
  await expect(page.locator(".reader-list [role=status]")).toContainText("No roadmap matches");
  await box.press("Enter");
  await expect(page).toHaveURL(/\/search\?q=marmalade$/);
});

test("the sessions' labels, times and timelines are in columns", async ({ page }) => {
  for (const width of [920, 1360]) {
    await page.setViewportSize({ width, height: 800 });
    await page.goto("/sessions");
    const edges = await page.locator(".run").evaluateAll((all) => all.map((r) => [".run-state", ".run-time", ".track"].map((s) => Math.round(r.querySelector(s).getBoundingClientRect().right)).join(" ")));
    expect(edges.length).toBe(3); // two can be dismissed and one can't
    expect(new Set(edges).size, `at ${width}: ${edges}`).toBe(1);
  }
});

test("Home has what waits for you, to choose from by kind, and what happened, with nothing about sessions", async ({ page }) => {
  await page.goto("/projects");
  await page.locator(".brand").click();
  await expect(page.locator("h1")).toHaveText("Home");
  await expect(page.locator(".site-nav [aria-current] > span")).toHaveText("Home");
  const waits = page.getByRole("region", { name: /^Waiting for you/ });
  const total = Number(await waits.locator("h2 .count").innerText());
  expect(await waits.locator("li.wait:not(details *)").count()).toBeLessThanOrEqual(total);
  await expect(page.locator("#main")).not.toContainText("Second provider format");
  await waits.getByRole("navigation", { name: "Kind" }).getByRole("link", { name: /^Do/ }).click();
  await expect(page).toHaveURL(/kind=Do/);
  await expect(waits.locator(".wait-kind").first()).toHaveText("Do");
  await expect(waits.locator(".wait-kind", { hasNotText: "Do" }).filter({ visible: true })).toHaveCount(0);
  await expect(page.getByRole("region", { name: "Since you last looked" }).getByRole("link", { name: "Every change" })).toBeVisible();
  await waits.getByRole("link", { name: /stuck rollouts/ }).click();
  await expect(page).toHaveURL(/\/p\/example\/rollouts#step-1\.2/);
});

test("the list on Home is sorted the way that is chosen, with what is put first on top", async ({ page }) => {
  await page.goto("/");
  const lines = page.locator(".brief > section:first-child > .waits > .wait");
  const order = () => lines.locator(".wait-what > a").allInnerTexts();
  const menu = page.locator(".sorting");
  await expect(menu.locator("summary")).toContainText("Strategy:");
  await expect(menu.locator("summary")).toHaveText(/Finish what's started/);
  const usual = await order();
  await menu.locator("summary").click();
  const updated = page.waitForResponse((r) => new URL(r.url()).pathname === "/" && r.request().headers()["hx-request"] === "true");
  await page.evaluate(() => document.querySelector("#main").dispatchEvent(new Event("sse:board")));
  await updated;
  await page.waitForTimeout(300);
  await expect(menu.locator("form"), "it stays open while the page updates").toBeVisible();
  await menu.getByRole("button", { name: /^By kind/ }).click();
  await expect(menu.locator("summary")).toHaveText(/By kind/);
  await expect(menu.locator("form")).toBeHidden();
  const kinds = await lines.locator(".wait-kind").allInnerTexts();
  const rank = kinds.map((k) => ["Do", "Decide", "Check", "Review", "Merge", "Tidy"].indexOf(k));
  expect(rank).toEqual([...rank].sort((a, b) => a - b));
  await menu.locator("summary").click();
  await menu.getByRole("button", { name: /^Finish/ }).click();
  await expect.poll(order).toEqual(usual);

  const last = usual.at(-1);
  await page.getByRole("button", { name: `Do first: ${last}` }).click();
  await expect.poll(async () => (await order())[0]).toBe(last);
  await page.reload();
  expect((await order())[0]).toBe(last);
  await expect(page).toHaveURL(/\/$/); // a click on the button isn't one on the line
  await page.getByRole("button", { name: `Do first: ${last}` }).click();
  await expect.poll(order).toEqual(usual);
});

test("the key above a doc's changes is two words in the line, not bars across the page", async ({ page }) => {
  await page.goto("/p/example/ledger/doc/roadmap?diff=1&v=feature-search");
  for (const el of ["ins", "del"]) expect((await page.locator(`${el}.swatch`).boundingBox()).width).toBeLessThan(120);
});

test("a project's page says where it stands, with its releases and facts on pages of their own", async ({ page }) => {
  await page.goto("/p/example/ledger");
  const glance = page.getByRole("list", { name: "At a glance" });
  await expect(glance).toContainText(/Steps done\s*3 of 5/);
  await expect(glance).toContainText(/Latest release\s*v0\.2\.0\s*16 Jan 2027, 1 change since/);
  await expect(page.locator("dl.facts")).toHaveCount(0);
  await glance.getByRole("link", { name: /Latest release/ }).click();
  await expect(page).toHaveURL(/\/p\/example\/ledger\/releases$/);
  const rows = page.locator(".rels > li");
  await expect(rows).toHaveCount(3);
  await expect(rows.nth(0)).toContainText("Not released yet");
  await expect(rows.nth(1)).toContainText("Sign-in and Accounts");
  await expect(rows.nth(1).getByText("a statement uploaded twice")).toBeVisible(); // the latest is open
  await expect(rows.nth(2).getByText("the first page")).toBeHidden();
  await rows.nth(2).locator("summary").click();
  await expect(rows.nth(2).getByText("the first page")).toBeVisible();
  await page.locator(".tabs").getByRole("link", { name: "Facts" }).click();
  await expect(page.locator("dl.facts")).toContainText(/Type\s*personal service/);
  await expect(page.locator(".tabs [aria-current=page]")).toHaveText("Facts");
});

test("Do first shows on the line being pointed at or reached with the keyboard, and stays on one that is chosen", async ({ page }) => {
  await page.goto("/");
  // by its name, because other tests put lines first at the same time
  const line = page.locator(".wait", { hasText: "Poll the clusters every minute" });
  const form = line.locator(".star-form");
  await page.mouse.move(0, 0);
  await expect(form).toHaveCSS("opacity", "0");
  await line.hover();
  await expect(form).toHaveCSS("opacity", "1");
  await page.mouse.move(0, 0);
  await expect(form).toHaveCSS("opacity", "0");
  await line.getByRole("button").focus();
  await expect(form).toHaveCSS("opacity", "1");
  await line.getByRole("button").evaluate((b) => { b.blur(); b.setAttribute("aria-pressed", "true"); });
  await expect(form).toHaveCSS("opacity", "1");
});

test("a refresh leaves the keyboard on the line it was on", async ({ page }) => {
  // every refresh brings a page that differs, so that none is left alone
  let n = 0;
  await page.route("**/*", async (r) => {
    if (!r.request().headers()["hx-request"]) return r.fallback();
    const got = await r.fetch();
    await r.fulfill({ response: got, body: (await got.text()).replace("</h1>", ` ${++n}</h1>`) });
  });
  await page.goto("/");
  await expect(page.locator("#live")).toHaveAccessibleName("Live updates: live");
  const button = page.getByRole("button", { name: "Do first: Poll the clusters every minute" });
  await button.focus();
  await page.evaluate(() => {
    document.addEventListener("htmx:afterSwap", () => (window.swapped = true));
    document.getElementById("main").dispatchEvent(new CustomEvent("sse:board"));
  });
  await expect.poll(() => page.evaluate(() => window.swapped)).toBe(true);
  await expect(button).toBeFocused();
});
