// Run with Node's test runner and Playwright on the module path; see README.md.
// A plugin's own reset card (Open Design's, and any plugin whose action says
// its kind): the Usage card and the menu bar panel show one benefit block,
// the count that is ready and the invite rewards still owed, and its Use
// button asks in magpie's own sheet (resetsheet.js) instead of showing the
// plugin's confirm, a paragraph. A read-only Rewards sheet lists what is
// ready and what is still pending or in review, and spends nothing. The
// plugin's own label is not a second button on the card. English and
// Chinese, Chromium and WebKit, the Usage page at 900px and the panel at
// 440px; no backend, the API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(process.env.ASSET_DIR || path.resolve(__dirname, "../assets"));
const day = 864e5, base = Date.now();
const until = new Date(base + 8 * day).toISOString();
const due = new Date(base + 2 * day).toISOString();
const windows = [
  { name: "5 hours", used: 100, resetsAt: new Date(base + 3600e3).toISOString() },
  { name: "7 days", used: 60, resetsAt: new Date(base + 3 * day).toISOString() },
];
// the plugin's own words: a label of its own, and a confirm that is the
// paragraph the card must never show
const LABEL = "Use a banked reset (1 left)";
const CONFIRM = "Spends one of me@fake.example's banked resets and starts both windows again; this paragraph is the plugin's own and is not what magpie asks in.";
const HELP = "Get reset cards";
const URL_HELP = "https://fake.example/cards?acct=me%40fake.example";

// left is how many cards are ready; one invite reward is always pending
function card(left) {
  return {
    provider: "fakeco", name: "FakeCo", icon: "fakeco", user: "me@fake.example", plan: "Pro", kind: "subscription", windows,
    resets: { count: left, until, each: left ? [{ id: "card-1", until }] : [], rewards: [null, { status: "pending", dueAt: due, label: "qian_j***" }] },
    actions: [{ id: "use-reset", label: LABEL, confirm: CONFIRM, kind: "reset" }, { id: "help", label: HELP }],
  };
}

function serve(lang, seen) {
  const settings = { theme: "light", lang, tray: "panel", quotaLeft: false, currency: "usd", trayUsages: ["fakeco"], trayUsageEvery: 3 };
  let left = 1;
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    const json = (data, status = 200) => route.fulfill({ status, json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:false};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings });
    if (url.pathname === "/api/settings") return json(settings);
    if (url.pathname === "/api/usage/quotas") {
      seen.reads++;
      return json([card(left)]);
    }
    if (url.pathname === "/api/usage/plugin-action") {
      const b = JSON.parse(req.postData() || "{}");
      seen.pressed.push(b);
      if (b.id === "use-reset") left--;
      return json(b.id === "help" ? { url: URL_HELP } : {});
    }
    if (url.pathname === "/api/open") {
      seen.opened.push(JSON.parse(req.postData() || "{}").url);
      return json({});
    }
    if (url.pathname === "/api/groups") return json({ groups: [], models: [] });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await route.fulfill({ body: await fs.readFile(file).catch(() => ""), contentType });
  };
}

const statusIs = (page, want) => page.waitForFunction((want) => document.querySelector("#status")?.textContent.trim() === want, want, { timeout: 3000 })
  .catch(async () => assert.fail(`the status says ${JSON.stringify(await page.locator("#status").textContent())}, not ${JSON.stringify(want)}`));

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of ["en", "zh"]) {
    test(`${engine} ${lang}: a plugin's reset card is one benefit block, and asks in magpie's own sheet`, async (t) => {
      const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
      t.after(() => browser.close());
      const errors = [];

      const run = async (url, viewport) => {
        const seen = { reads: 0, pressed: [], opened: [] };
        const page = await (await browser.newContext({ viewport, reducedMotion: "reduce" })).newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        page.on("pageerror", (e) => errors.push(e.message));
        page.on("dialog", (d) => { errors.push("a browser dialog: " + d.message()); d.dismiss(); });
        await page.route("**/*", serve(lang, seen));
        await page.goto(url);
        const panel = url.includes("panel");
        if (panel) await page.locator('#ptabs [data-ptab="usage"]').click();
        const w = await page.evaluate((lang) => {
          const tr = (s) => (lang === "en" ? s : I18N[lang]?.[s]);
          return {
            ready: tr("1 reset card ready"), one: tr("reset card ready"), none: tr("0 reset cards"),
            rewards: tr("Rewards"), use: tr("Use a reset"), pending: tr("1 invite reward pending"),
            title: tr("Use a reset card?"), undone: tr("It can't be undone."), cancel: tr("Cancel"), done: tr("Done"),
            rewardsTitle: tr("Reset cards & rewards"), readyK: tr("Ready"), pendingK: tr("Pending"),
            hours: tr("Invite rewards arrive 48 hours after the friend subscribes."), open: tr("Open Open Design"),
          };
        }, lang);
        for (const [k, v] of Object.entries(w)) assert.ok(v, `${lang} has no words for ${k}`);

        // one block: the count, when the first runs out, the reward still owed
        const row = page.locator(panel ? ".pq-resets.rb" : ".quota-resets.rb");
        await row.locator(".rb-count").waitFor();
        assert.equal((await row.locator(".rb-count").textContent()).trim(), w.ready);
        assert.ok((await row.locator(".rb-sub").textContent()).trim(), "no expiry line");
        assert.ok((await row.locator(".rb-pending").textContent()).includes(w.pending), "the pending reward isn't told");
        assert.deepEqual((await row.locator(".rb-top button").allTextContents()).map((s) => s.trim()), [w.use, w.rewards]);
        // the plugin's paragraph is nowhere, and its label is no second button
        const said = await page.evaluate(() => document.body.textContent);
        assert.equal(said.includes(CONFIRM), false, "the plugin's long confirm is shown");
        assert.equal(said.includes(LABEL), false, "the plugin's reset label is a second button");
        // its other button keeps its own words, in the row after it
        const acts = page.locator(panel ? ".pq-acts" : ".quota-acts");
        assert.deepEqual((await acts.locator("button").allTextContents()).map((s) => s.trim()), [HELP]);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true, "nothing wider than the page");

        // the Rewards sheet: what is ready and what is still on its way, read-only
        await acts.waitFor();
        await page.locator(panel ? ".pq-resets.rb" : ".quota-resets.rb").locator("button", { hasText: w.rewards }).click();
        const list = page.locator(".reset-rewards");
        await list.waitFor();
        assert.equal((await list.locator(".ehead b").textContent()).trim(), w.rewardsTitle);
        assert.equal(await list.locator(".rr-row").count(), 2, "a line for the card ready and one for the reward");
        const first = list.locator(".rr-row").first();
        assert.equal((await first.locator(".rr-k").textContent()).trim(), w.readyK);
        assert.equal((await first.locator(".rr-v").textContent()).trim(), w.ready);
        const second = list.locator(".rr-row").nth(1);
        assert.equal((await second.locator(".rr-k").textContent()).trim(), w.pendingK);
        assert.equal((await second.locator(".rr-v").textContent()).trim(), "qian_j***");
        assert.ok((await second.locator(".rr-when").textContent()).trim(), "no due date on the reward");
        assert.ok((await list.textContent()).includes(w.hours), "the 48 hours aren't explained");
        assert.equal(await list.locator("button", { hasText: w.use }).count(), 0, "the rewards sheet offers a spend");
        assert.deepEqual(seen.pressed, [], "opening the rewards sheet ran something");
        // its one page is the plugin's own, and nothing is spent by it
        await list.locator("button", { hasText: w.open }).click();
        for (let i = 0; i < 40 && !seen.opened.length; i++) await new Promise((r) => setTimeout(r, 50));
        assert.deepEqual(seen.opened, [URL_HELP], "the vendor's own page wasn't opened");
        assert.deepEqual(seen.pressed.map((p) => p.id), ["help"], "the link spends a card");
        await list.locator("button", { hasText: w.done }).click();
        await list.waitFor({ state: "detached" });

        // the Use sheet: the account, the count large, what it clears, and Cancel first
        await row.locator("button", { hasText: w.use }).click();
        const sheet = page.locator(".reset-use");
        await sheet.waitFor();
        assert.equal((await sheet.locator(".ehead b").textContent()).trim(), w.title);
        assert.equal((await sheet.locator(".rb-big b").textContent()).trim(), "1");
        assert.equal((await sheet.locator(".rb-big span").textContent()).trim(), w.one);
        assert.equal((await sheet.locator(".rb-who").textContent()).trim(), "me@fake.example");
        const saidSheet = await sheet.textContent();
        assert.ok(saidSheet.includes(w.undone), "the sheet doesn't say it can't be undone");
        assert.ok(saidSheet.includes(w.pending), "the sheet doesn't say the reward is pending");
        assert.equal(saidSheet.includes(CONFIRM), false, "the sheet shows the plugin's long confirm");
        assert.equal(await page.evaluate(() => document.activeElement?.textContent?.trim()), w.cancel, "the focus isn't on Cancel");
        assert.equal(await page.evaluate(() => { const e = document.querySelector(".reset-use").getBoundingClientRect(); return e.right <= innerWidth && e.left >= 0; }), true, "the sheet fits");
        // Escape and Cancel run nothing
        await page.keyboard.press("Escape");
        await sheet.waitFor({ state: "detached" });
        await row.locator("button", { hasText: w.use }).click();
        await sheet.waitFor();
        await sheet.locator("button", { hasText: w.cancel }).click();
        await sheet.waitFor({ state: "detached" });
        assert.deepEqual(seen.pressed.map((p) => p.id), ["help"], "nothing runs before the user says so");

        // it runs: the plugin's action, said, and the card read again
        await row.locator("button", { hasText: w.use }).click();
        await sheet.waitFor();
        await sheet.locator("button.primary").click();
        await sheet.waitFor({ state: "detached" });
        await statusIs(page, "me@fake.example · " + w.use + ": " + w.done);
        await page.waitForFunction(({ sel, want }) => document.querySelector(sel + " .rb-count")?.textContent.trim() === want, { sel: panel ? ".pq-resets.rb" : ".quota-resets.rb", want: w.none }, { timeout: 3000 })
          .catch(async () => assert.fail(`the card still says ${(await row.locator(".rb-count").textContent()).trim()}`));
        assert.deepEqual(seen.pressed.map((p) => p.id), ["help", "use-reset"]);
        assert.deepEqual(seen.pressed[1], { provider: "fakeco", user: "me@fake.example", id: "use-reset" });
        // and the reward it is still owed is still there after a spend
        assert.ok((await row.locator(".rb-pending").textContent()).includes(w.pending));
        if (process.env.ARTIFACT_DIR) await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `reset-benefit-${engine}-${lang}-${viewport.width}.png`) });
        await page.context().close();
      };

      await run("http://magpie.test/?view=usage", { width: 900, height: 800 });
      await run("http://magpie.test/?mode=panel", { width: 440, height: 700 });
      assert.deepEqual(errors, []);
    });
  }
}
