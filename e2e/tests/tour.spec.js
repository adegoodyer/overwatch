// The tour at the top of the README, and its pictures of the home page, a prompt and a diff: Overwatch at work on the
// example repo, with made-up sessions and the prompts the hook would write. Every frame is the page as it was; only the
// caption and the pointer are drawn over it. task screenshots runs this and joins the frames into a GIF.
const { test, expect } = require("@playwright/test");
const { spawn } = require("node:child_process");
const { mkdtempSync, mkdirSync, readFileSync, readdirSync, renameSync, rmSync, utimesSync, writeFileSync } = require("node:fs");
const os = require("node:os");
const path = require("node:path");

test.skip(!process.env.DEMO_FRAMES, "task screenshots sets DEMO_FRAMES to where the frames go");
const [width, height, strip] = [1360, 680, 52];
test.use({ viewport: { width, height }, deviceScaleFactor: 1.5 });
test.describe.configure({ mode: "serial" });

const repo = process.env.LIVE_DIR;
const base = `http://127.0.0.1:${Number(process.env.LIVE_PORT) + 6}`;
const token = "made-up-token-for-the-tour-of-overwatch";
const at = (min) => new Date(Date.now() - min * 60_000).toISOString().replace(/\.\d+/, "");
const ledger = path.join(repo, ".worktrees/feature-search/apps/ledger/docs/03-roadmap.md");
const rota = path.join(repo, "apps/wallboard/docs/03-roadmap.md");

let dir, server, beat;
const put = (file, what) => {
  writeFileSync(`${dir}/.new`, typeof what === "string" ? what : JSON.stringify(what), { mode: 0o600 });
  renameSync(`${dir}/.new`, `${dir}/${file}`);
};
const session = (id, name, state, ago, file, trail, more = {}) =>
  put(`sessions/${id}.json`, { id, name, state, since: at(ago), last: "", trail: trail.map(([what, min]) => [what, at(min)]), path: `${repo}/${file}`, window: "VS Code: example", link: "vscode://file/home/you/src/example/", ...more });
// spells is a session's morning: in each stretch, from and to in minutes ago, it works and waits by turns, and between
// them it has nothing to do. The lengths are made up from the seed, so both colour schemes show the same.
const spells = (seed, ...stretches) => {
  const some = (least, most) => {
    seed = (seed * 16807) % 2147483647;
    return least + (seed / 2147483647) * (most - least);
  };
  const out = [];
  for (const [from, to] of stretches) {
    for (let t = from, busy = true; t > to; busy = !busy) {
      out.push([busy ? "busy" : "waiting", t]);
      t -= busy ? some(4, 17) : some(1, 8);
    }
    out.push(["idle", to]);
  }
  return out;
};
const importer = (state, ago, more) => session("a", "Second provider format", state, ago, ".worktrees/feature-search/apps/ledger/docs/03-roadmap.md", [...spells(11, [610, 480], [228, 131], [118, 9]), ["busy", 9], ...(ago < 9 ? [[state, ago]] : [])], more);
const rollouts = (state, ago, more) => session("b", "Stuck rollouts", state, ago, "apps/rollouts", [...spells(29, [660, 540], [236, 170], [142, 14]), ["busy", 14], ...(ago < 14 ? [[state, ago]] : [])], more);
const others = () => {
  session("c", "On-call panel", "busy", 6, "apps/wallboard/README.md", [...spells(47, [400, 300], [205, 160], [96, 6]), ["busy", 6]]);
  session("d", "Monthly restore drill", "idle", 4, "apps/drills/README.md", [...spells(83, [520, 390], [181, 60], [38, 4])], { running: 1 });
  session("e", "Expiry warnings", "idle", 21, "apps/certs/README.md", [...spells(61, [330, 262], [150, 21])], { last: "The warnings now go out 30 days before a certificate expires." });
};
let round = 0;
const ask = (what) => {
  const id = String(++round).padStart(32, "0");
  put(`prompts/asked/${id}.json`, { id, since: at(0), agent: false, too_long: false, questions: [], fields: [], ...what });
  return id;
};
const over = (id) => rmSync(`${dir}/prompts/asked/${id}.json`, { force: true });
const answered = (id) => expect.poll(() => readdirSync(`${dir}/prompts/answers`).includes(`${id}.json`)).toBe(true);

test.beforeEach(async () => {
  dir = mkdtempSync(path.join(os.tmpdir(), "overwatch-tour-"));
  for (const d of ["sessions", "state", "prompts/asked", "prompts/answers"]) mkdirSync(`${dir}/${d}`, { recursive: true, mode: 0o700 });
  put("token", token);
  put("state/stars.json", { projects: { "example/ledger": true, "example/wallboard": true } });
  importer("busy", 9);
  rollouts("busy", 14);
  others();
  server = spawn(process.env.LIVE_BIN, ["serve"], {
    env: { ...process.env, OVERWATCH_CONFIG: `${repo}/overwatch.yaml`, OVERWATCH_STATE_DIR: `${dir}/state`, OVERWATCH_SESSIONS_DIR: `${dir}/sessions`, OVERWATCH_PROMPTS_DIR: `${dir}/prompts`, OVERWATCH_TOKEN_FILE: `${dir}/token`, OVERWATCH_LISTEN: new URL(base).host },
    stdio: "ignore",
  });
  beat = setInterval(() => { // as a hook that still waits does
    for (const f of readdirSync(`${dir}/prompts/asked`)) try { utimesSync(`${dir}/prompts/asked/${f}`, new Date(), new Date()); } catch { /* it has just been answered */ }
  }, 300);
  await expect(async () => expect((await fetch(`${base}/readyz`)).status).toBe(200)).toPass({ timeout: 20_000 });
});
test.afterEach(() => {
  clearInterval(beat);
  server?.kill("SIGTERM");
  rmSync(dir, { recursive: true, force: true });
});

for (const scheme of ["light", "dark"]) {
  test(`tour, ${scheme}`, async ({ page }) => {
    test.setTimeout(90_000);
    const before = new Map([ledger, rota].map((f) => [f, readFileSync(f, "utf8")]));
    const tick = (file, id, date) => {
      const text = readFileSync(file, "utf8");
      expect(text).toContain(`| ⬜ | ${id} `);
      writeFileSync(file, text.replace(`| ⬜ | ${id} `, `| ✅ ${date} | ${id} `));
    };
    const out = path.join(process.env.DEMO_FRAMES, `tour-${scheme}`);
    mkdirSync(out, { recursive: true });
    await page.emulateMedia({ colorScheme: scheme, reducedMotion: "reduce" });

    let frame = 0;
    let caption = "";
    // shoot takes a frame shown for ms, with the pointer on an element when there is one to click next.
    const shoot = async (ms, on) => {
      await page.waitForTimeout(350);
      const b = on && (await on.boundingBox());
      await page.evaluate(([text, x, y, high]) => {
        const bar = document.createElement("div");
        bar.className = "tour";
        Object.assign(bar.style, { position: "fixed", inset: "auto 0 0 0", height: `${high}px`, zIndex: "90", display: "flex", alignItems: "center", justifyContent: "center", font: "600 19px var(--f-ui)", color: "var(--c-hl)", background: "var(--c-raised)", borderTop: "2px solid var(--c-acc)" });
        bar.textContent = text;
        document.body.append(bar);
        if (x === undefined) return;
        const hand = document.createElement("div");
        hand.className = "tour";
        Object.assign(hand.style, { position: "fixed", left: `${x}px`, top: `${y}px`, width: "24px", height: "32px", zIndex: "91", background: "#111", clipPath: "polygon(0 0, 0 78%, 24% 62%, 40% 100%, 56% 92%, 41% 57%, 75% 57%)", outline: "0" });
        const edge = hand.cloneNode();
        Object.assign(edge.style, { left: `${x - 2.5}px`, top: `${y - 4}px`, width: "31px", height: "41px", zIndex: "90", background: "#fff" });
        document.body.append(edge, hand);
      }, [caption, b?.x + b?.width / 2 || undefined, b?.y + b?.height / 2 || undefined, strip]);
      await page.screenshot({ path: path.join(out, `${String(frame++).padStart(2, "0")}-${ms}.png`) });
      await page.evaluate(() => document.querySelectorAll(".tour").forEach((e) => e.remove()));
    };
    // still is a picture for the README by itself, with no caption: the whole window, or the page beside the menu down to
    // the end of one part of it.
    const still = async (name, part) => {
      await page.waitForTimeout(350);
      const [main, b] = part ? [await page.locator("#main").boundingBox(), await part.boundingBox()] : [];
      await page.screenshot({ path: `../docs/images/${name}-${scheme}.png`, clip: b && { x: main.x, y: 0, width: width - main.x, height: b.y + b.height + 16 } });
    };
    const live = () => expect(page.locator("#live")).toHaveAccessibleName("Live updates: live");
    const menu = (name) => page.locator("header").getByRole("link", { name, exact: true });
    const card = page.locator("#main .card:visible");

    try {
      importer("busy", 9);
      rollouts("busy", 14);
      others();
      await page.goto(`${base}/signin`);
      await page.locator("input[type=password]").fill(token);
      await page.keyboard.press("Enter");
      await live();
      tick(rota, "2.2", "2027-01-16"); // so that something has changed
      await expect(page.locator("#main")).toContainText("2.2");

      caption = "Home: what waits for you, and what happened since you last looked";
      await still("home");
      await shoot(2800);
      await shoot(900, menu("Sessions"));

      await menu("Sessions").click();
      await live();
      rollouts("waiting", 2, { for: "permission" });
      importer("idle", 5, { last: "Which columns should the second importer keep?", asks: true });
      await expect(page.locator(".run").first()).toContainText("Stuck rollouts");
      await page.waitForTimeout(900);
      await still("timeline", page.locator(".lanes"));
      rollouts("busy", 14);
      importer("busy", 9);
      await expect(page.locator(".run.is-waiting")).toHaveCount(0);
      caption = "Sessions: when each one worked and when it waited for you, live";
      await shoot(3200);
      const hours = page.getByRole("navigation", { name: "Length of the timeline" });
      await shoot(900, hours.getByRole("link", { name: "12 h" }));
      await hours.getByRole("link", { name: "12 h" }).click();
      await expect(page.locator(".lanes")).toHaveAttribute("data-hours", "12");
      caption = "Look back over 12 hours, or closer at the last one";
      await shoot(2400);
      await hours.getByRole("link", { name: "4 h" }).click();
      await expect(page.locator(".lanes")).toHaveAttribute("data-hours", "4");

      const prompt = ask({ session: "b", tool: "Bash", fields: [{ name: "command", value: "kubectl rollout status deploy/web --timeout=60s" }, { name: "description", value: "Check whether the web rollout has finished" }] });
      rollouts("waiting", 0, { for: "permission" });
      await expect(card).toHaveCount(1);
      await page.waitForTimeout(900);
      caption = "A session needs a permission, so its prompt opens here";
      await still("sessions");
      await shoot(2800);
      caption = "Allow it without looking for the right window";
      const allow = card.getByRole("button", { name: "Allow once" });
      await shoot(1500, allow);
      await allow.click();
      await answered(prompt);
      rollouts("busy", 0);
      over(prompt);
      await expect(card).toHaveCount(0);
      await shoot(1500);

      const question = ask({ session: "a", tool: "AskUserQuestion", questions: [{ question: "Which columns should the second importer keep?", header: "Columns", multi: false, options: [
        { label: "Date, service and cost", description: "What the first importer keeps", preview: "" }, { label: "Every column", description: "More detail and a bigger table", preview: "" }] }] });
      importer("waiting", 0, { for: "an answer" });
      await expect(card).toHaveCount(1);
      await page.waitForTimeout(900);
      caption = "Answer its questions in the same place";
      await shoot(2800);
      const option = card.getByText("Date, service and cost", { exact: true });
      await shoot(1100, option);
      over(question);
      importer("busy", 0);
      await expect(card).toHaveCount(0);

      caption = "Projects: how far each plan has got";
      await shoot(800, menu("Projects"));
      await menu("Projects").click();
      await live();
      await shoot(2800);

      await page.goto(`${base}/p/example/ledger?v=feature-search`);
      await live();
      caption = "A project: its roadmap as it is in the session's own worktree";
      await shoot(2600);
      tick(ledger, "1.3", "2027-01-20");
      await expect(page.locator("#step-1\\.3")).toHaveClass(/finished/);
      caption = "The session ticks step 1.3, and the page follows within a second";
      await shoot(3000);

      await page.goto(`${base}/p/example/ledger/doc/roadmap?diff=1&v=feature-search`);
      await live();
      await still("changes");
      caption = "What that worktree changed, before it is merged";
      await shoot(2800);

      await page.goto(`${base}/p/example/wallboard/phases/map`);
      await expect(page.locator(".map[data-drawn]")).toBeVisible();
      caption = "The map: what is done, what comes next and what it waits for";
      await shoot(3600);
    } finally {
      for (const [f, text] of before) writeFileSync(f, text);
      for (const f of readdirSync(`${dir}/prompts/asked`)) over(f.replace(".json", ""));
    }
  });
}
