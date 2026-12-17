const { chromium } = require("playwright"),
  fs = require("fs");
if (
  !fs.existsSync("environment/.learning/migrations/learning/00004_design.sql")
)
  throw new Error("Requires the local design fixture");
const base = "http://127.0.0.1:4100",
  dir = "environment/.learning/",
  pw = JSON.parse(fs.readFileSync(dir + "accounts.json"));
(async () => {
  let b = await chromium.launch();
  try {
    async function open(name) {
      const p = await b.newPage({ viewport: { width: 1390, height: 1010 } });
      p.setDefaultTimeout(17000);
      await p.goto(base + "/login");
      await p.locator('input[type="text"]').first().fill(name);
      await p.locator('input[type="password"]').fill(pw[name]);
      await p.locator('button[type="submit"]').click();
      await p.waitForURL((u) => u.pathname != "/login");
      await p.goto(base + "/system-design");
      await p.getByRole("button", { name: /Short links/ }).click();
      return p;
    }
    const p = await open("lesson_user");
    const btn = (page, name) => page.getByRole("button", { name, exact: true });
    for (const n of ["Client", "Gateway", "Database"])
      await btn(p, "+ " + n).click();
    const from = btn(p, "Gateway"),
      box = await from.boundingBox();
    await p.mouse.move(box.x + 25, box.y + 20);
    await p.mouse.down();
    await p.mouse.move(box.x + 90, box.y + 162, { steps: 8 });
    await p.mouse.up();
    for (const [x, y, label] of [
      ["Client", "Gateway", "GET /s"],
      ["Gateway", "Database", "Lookup + TTL"],
    ]) {
      await btn(p, x).click();
      await p.getByLabel("Connection label").fill(label);
      await btn(p, "Connect").click();
      await btn(p, y).click();
    }
    await p
      .locator("textarea")
      .first()
      .fill(
        "Generate a unique short code on insert. Redirect only while its deadline is in the future. Cache records with a bounded TTL and fall back to storage when the cache is unavailable.",
      );
    await p.screenshot({ path: dir + "board.png", fullPage: true });
    await btn(p, "Submit for grading").click();
    await p.getByText("Submitted for grading.").waitFor();
    console.log("browser submitted");
    const m = await open("design_reviewer");
    await m.locator("input[name=points]").first().waitFor();
    for (let i = 0; i < 5; i++)
      await m
        .locator("input[name=points]")
        .nth(i)
        .fill(String(20 - i));
    await m
      .locator("[name=feedback]")
      .fill(
        "Add a rate limit for cold cache bursts and specify a recovery time.",
      );
    await m.screenshot({ path: dir + "review.png", fullPage: true });
    await btn(m, "Publish final grade").click();
    await m.getByText("Grade saved.").waitFor();
    await p.reload();
    await p.getByText(/Graded · 90/).waitFor();
    const grade = p.getByText(/Graded · 90/);
    if (!(await grade.locator("..").evaluate((el) => el.open)))
      await grade.click();
    await p.getByText(/Add a rate limit for cold cache bursts/).waitFor();
    await p.screenshot({ path: dir + "graded.png", fullPage: true });
    console.log("browser grade 90 visible on reload");
  } finally {
    await b.close();
  }
})().catch((e) => {
  console.error("Design browser journey failed", e.name);
  process.exitCode = 1;
});
