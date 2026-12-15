const { chromium } = require("playwright");
const fs = require("fs"),
  dest = "environment/.learning/screenshots";
fs.mkdirSync(dest, { recursive: true, mode: 0o700 });
const paid = process.argv[2] === "premium";
const profile = fs.existsSync("environment/.learning/migrations/submission/00004_practice_tracks.sql");
if (paid && !profile) throw new Error("prepare-premium fixture required");
const activity = fs.existsSync("environment/.learning/migrations/learning/00003_activity.sql");
const base = activity ? "http://127.0.0.1:3300" : profile
    ? "http://127.0.0.1:3200"
    : "http://127.0.0.1:3100",
  name = paid ? "lesson_guest" : "lesson_user";
(async () => {
  const browser = await chromium.launch({ headless: true });
  const c = await browser.newContext({
    viewport: { width: 1440, height: 1000 },
  });
  let p = await c.newPage();
  const watch = (page) => page.setDefaultTimeout(30000);
  watch(p);
  const snap = async (n) => {
    await p.waitForTimeout(600);
    await p.screenshot({ path: dest + (paid ? "/premium-" : "/") + n + ".png", fullPage: true });
  };
  const text = (t) => p.getByText(t, { exact: true }).first();
  const button = (t) => p.getByRole("button", { name: t, exact: true }).first();
  const goto = async (path) => p.goto(base + path, { timeout: 45000 });
  try {
    await goto("/login");
    await p.locator('input[type="text"]').first().fill(name);
    await p
      .locator('input[type="password"]')
      .fill(
        JSON.parse(fs.readFileSync("environment/.learning/accounts.json"))[
          name
        ],
      );
    await p.locator('button[type="submit"]').click();
    await p.waitForURL((u) => u.pathname != "/login");
    if (paid) {
      await goto("/membership");
      await p.getByRole("button", { name: /^(Activate|Renew) membership$/ }).waitFor();
      if (await button("Activate membership").isVisible()) {
        await button("Activate membership").click();
        await button("Confirm mock checkout").click();
        await p.getByText(/Premium receipt/).first().waitFor();
      }
    }
    await goto("/library");
    await text(paid ? "Page tables" : "First Steps in Algorithms").waitFor();
    await snap("01-library");
    await text(paid ? "Page tables" : "First Steps in Algorithms").click();
    await p
      .getByRole("button", { name: /follow roadmap/i })
      .first()
      .waitFor();
    if (await button("Follow roadmap").isVisible())
      await button("Follow roadmap").click();
    await button("Unfollow roadmap").waitFor();
    await snap("02-roadmap");
    const solve = paid ? "Solve Virtual Page Index" : "Solve River Crossing";
    if (paid) {
      await text("Page numbers").click();
    } else {
      await text("Understanding input").click();
      await p
        .getByRole("button", { name: /reading/i })
        .first()
        .waitFor();
      if (await button("Mark reading done").isEnabled())
        await button("Mark reading done").click();
      await text("Reading marked done").waitFor();
      await snap("03-reading");
      await goto("/");
      await text("Continue: Adding distances").waitFor();
      await snap("04-continue");
      await text("Continue: Adding distances").click();
    }
    await text(solve).waitFor();
    if (await button("Mark reading done").isEnabled())
      await button("Mark reading done").click();
    await text("Reading marked done").waitFor();
    await snap("05-practice");
    const refreshUntil = async (expected) => {
      for (let i = 0; i < 10; i++) {
        await button("Refresh progress").click();
        await button("Refresh progress").waitFor();
        if (await p.getByText(expected).first().isVisible()) return;
        await p.waitForTimeout(1000);
      }
      throw new Error("Missing practice credit");
    };
    const lesson = p;
    const launch = async (t) => {
      const event = c.waitForEvent("page", { timeout: 15000 });
      await text(t).click();
      p = await event;
      watch(p);
      await p.waitForLoadState("domcontentloaded");
    };
    await launch(solve);
    await button("Submit").waitFor();
    await p.locator("textarea").first().waitFor({ state: "attached" });
    const editor = p.locator("textarea").first();
    await editor.focus();
    await p.keyboard.press("Control+a");
    await p.keyboard.insertText(
      'package main\nimport "fmt"\nfunc main(){var a,b int;fmt.Scan(&a,&b);fmt.Println(a+b)}'.replace("a+b", paid ? "a/b" : "a+b"),
    );
    await button("Submit").click();
    await p
      .getByText(/^accepted$/i)
      .first()
      .waitFor({ timeout: 45000 });
    await snap("06-accepted");
    await p.close();
    p = lesson;
    await refreshUntil(/Practice 1 \/ 2/);
    await snap("07-credit");
    await launch("Take quiz");
    await p.getByRole("radio").first().check();
    await button("Submit answer").click();
    await text("Correct").waitFor();
    await snap("08-quiz");
    await p.close();
    p = lesson;
    await refreshUntil(/Practice 2 \/ 2/);
    await snap("09-complete");
    await goto("/library");
    await p.getByText(paid ? /1 \/ 1 nodes complete/ : /2 \/ 2 nodes complete/).first().waitFor();
    await snap("10-progress");
    if (activity && !paid) {
      await goto("/profile");
      const section = p.getByRole("region", { name: "Learning activity" });
      await section.getByText("Level 1 · 12 XP", { exact: true }).waitFor();
      await section.getByText("Current streak 1 day · Longest streak 1 day").waitFor();
      await p.reload();
      await section.getByText("Level 1 · 12 XP", { exact: true }).waitFor();
      await snap("11-profile");
    }
    console.log("COMPLETE");
  } catch (e) {
    console.error(
      e.name,
      "Learning journey failed at",
      new URL(p.url()).pathname,
    );
    process.exitCode = 1;
  } finally {
    await browser.close();
  }
})();
