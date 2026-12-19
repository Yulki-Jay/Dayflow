const { chromium } = require("playwright-core");
const { pathToFileURL } = require("node:url");
const assert = require("node:assert/strict");
const pending = [];
require("node:readline")
  .createInterface({ input: process.stdin })
  .on("line", (line) => pending.shift()(JSON.parse(line)));
(async () => {
  const browser = await chromium.launch({
    executablePath: process.env.DAYFLOW_BROWSER,
  });
  const p = await browser.newPage({ viewport: { width: 1210, height: 780 } });
  p.setDefaultTimeout(4500);
  const errors = [];
  p.on("pageerror", (e) => errors.push(String(e)));
  p.on("console", (msg) => {
    if (msg.type() === "error") errors.push(msg.text());
  });
  await p.exposeFunction(
    "invoke",
    (Method, Args) =>
      new Promise((resolve) => {
        pending.push(resolve);
        console.log(JSON.stringify({ Method, Args }));
      }),
  );
  await p.addInitScript(() => {
    window.go = {
      main: {
        Desktop: { AgentConfig: async () => "{}" },
        App: new Proxy(
          {},
          {
            get:
              (_, key) =>
              (...args) =>
                window.invoke(key, args),
          },
        ),
      },
    };
  });
  await p.goto(pathToFileURL("ui/index.html").href);
  const shot = async (name) => {
    if (process.env.SHOTS)
      await p.screenshot({ path: process.env.SHOTS + "/" + name + ".png" });
  };
  await p.waitForSelector("#later");
  await shot("welcome");
  await p.click("#later");
  await p.waitForSelector("#preview img");
  assert.equal(await p.locator(".entry").count(), 6);
  await p.click("#goals");
  await p.click("#savePlan");
  await p.click("#rate");
  await p.click("[data-rating=focused]");
  await p.waitForSelector("text=回顾 17%");
  await shot("timeline");
  await p.click("#edit");
  await p.fill("#title", "窗口 <b> 安全测试");
  await p.click("#save");
  await p.waitForSelector("text=窗口 <b> 安全测试");
  await p.fill("#search", "安全测试");
  assert.equal(await p.locator(".entry").count(), 1);
  await p.click("#switch");
  await p.click(".tile");
  await p.click("[data-page=Daily]");
  await p.fill("#high", "检查同步");
  await p.fill("#tasks", "完成打包");
  await p.click("#saveNote");
  await p.waitForSelector("text=日报已保存");
  await shot("daily");
  await p.fill("#blocks", "等待反馈");
  await p.click("[data-page=Weekly]");
  await p.waitForSelector(".stat");
  assert.equal(await p.locator(".heat").count(), 7);
  assert.equal(await p.locator(".Weekly svg").count(), 2);
  await p.locator(".Weekly svg").last().scrollIntoViewIfNeeded();
  await shot("weekly");
  await p.click("[data-page=Daily]");
  assert.equal(await p.inputValue("#tasks"), "完成打包");
  assert.equal(await p.inputValue("#blocks"), "等待反馈");
  await p.click("[data-page=Chat]");
  await p.fill("#question", "安全测试");
  await p.click("#ask");
  await p.waitForSelector(".reply");
  assert.match(await p.innerText(".reply"), /安全测试/);
  await p.click("#stats");
  await p.waitForSelector("#chatCharts .stat");
  await p.click("#newChat");
  await p.waitForSelector("#history .empty");
  await p.click("[data-page=Flow]");
  await p.click("#focus");
  await p.waitForSelector("text=结束专注");
  await p.click("[data-action=pause]");
  await p.click("[data-action=resume]");
  await p.click("[data-goal]");
  await p.click("[data-action=end]");
  await p.waitForSelector("text=1/1 完成");
  await p.click("[data-page=Agents]");
  await p.check("#access");
  await p.click("#accessSave");
  await p.waitForSelector("text=代理权限已更新");
  await p.click("[data-page=Settings]");
  await p.selectOption("#cTheme", "dark");
  await p.fill("#cInterval", "20");
  await p.click("#saveCfg");
  await p.waitForSelector("text=设置已保存");
  await p.setViewportSize({ width: 850, height: 580 });
  await shot("settings");
  await p.click("[data-page=Timeline]");
  await p.waitForSelector(".entry");
  await shot("narrow");
  assert.equal(await p.locator("html.dark").count(), 1);
  assert.deepEqual(errors, []);
  await browser.close();
  process.exit(0);
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
