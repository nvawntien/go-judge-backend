const { chromium } = require("playwright");
const fs = require("fs");
const root = "environment/.learning";
const base = "http://127.0.0.1:3200";
const accounts = JSON.parse(fs.readFileSync(root + "/accounts.json"));
const records = JSON.parse(fs.readFileSync(root + "/beyond.json"));
const screenshots = root + "/screenshots";
fs.mkdirSync(screenshots, { recursive: true, mode: 0o700 });

(async () => {
  if (Object.keys(records).length !== 4) throw new Error("Run the local pilot first");
  const browser = await chromium.launch();
  try {
    for (const name of ["lesson_user", "lesson_guest"]) {
      const paid = name === "lesson_guest";
      const context = await browser.newContext({
        viewport: paid ? { width: 1360, height: 900 } : { width: 390, height: 844 },
      });
      const page = await context.newPage();
      await page.goto(base + "/login");
      await page.locator('input[type="text"]').first().fill(name);
      await page.locator('input[type="password"]').fill(accounts[name]);
      await page.locator('button[type="submit"]').click();
      await page.waitForURL((u) => u.pathname !== "/login");
      for (const key of Object.keys(records)) {
        if (!/^[a-z-]+$/.test(key)) throw new Error("Invalid local key");
        await page.goto(base + "/library/" + key);
        if (paid) {
          await page.getByText(/1 \/ 1 nodes complete/).first().waitFor();
          await page.goto(base + "/library/" + key + "/nodes/practice");
          await page.getByText(/Practice 2 \/ 2/).first().waitFor();
          await page.getByRole("link", { name: "Take quiz" }).waitFor();
          await page.getByRole("link", { name: /^Solve / }).first().waitFor();
        } else {
          await page.getByText(/Full reading access requires membership/).waitFor();
          if (await page.getByRole("link", { name: /^(Take quiz|Solve )/ }).count())
            throw new Error("Unexpected paid content");
        }
        if (await page.evaluate(() => document.documentElement.scrollWidth > innerWidth))
          throw new Error("Topic overflow");
        await page.screenshot({ path: screenshots + "/" + key + (paid ? "-paid" : "-free") + ".png" });
        console.log(key, paid ? "complete" : "teaser");
      }
      await context.close();
    }
  } finally {
    await browser.close();
  }
})().catch((error) => {
  console.error(error.name, "local pilot verification failed");
  process.exitCode = 1;
});
