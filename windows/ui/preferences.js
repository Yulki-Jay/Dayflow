"use strict";
const mode = matchMedia("(prefers-color-scheme: dark)");
let icons = {};
function applyAppearance() {
  const dark = cfg?.Theme === "dark" || (cfg?.Theme === "auto" && mode.matches);
  document.documentElement.classList.toggle("dark", dark);
}
mode.onchange = applyAppearance;
function iconFor(v) {
  const png = icons[v.appSites?.primary];
  return cfg.ShowIcons && v.owner === "local" && typeof png === "string"
    ? `<img width="20" height="20" class="appicon" src="data:image/png;base64,${png}" alt="">`
    : "";
}
function guide() {
  modal(`${closeButton}<h2>第一天使用 Dayflow</h2>
 <p>1　开启记录，在其他应用中工作。任务栏托盘图标可随时暂停。</p>
 <p>2　默认约 15 分钟生成第一批卡片，也可立即分析。原始截图保留时间和隐私规则在设置中调整。</p>
 <p>3　点击卡片查看画面，使用“回顾”评价专注程度。每天凌晨四点进入新的一天。</p>
 <p>4　到日报填入进展，或在问答中搜索。启用云端模型前请先检查发送范围。</p>
 <button class="primary" data-close>知道了</button>`);
}
function maintenance() {
  $("#cTheme").value = cfg.Theme || "auto";
  $("#cTheme").onchange = (e) => {
    const prior = cfg.Theme;
    cfg.Theme = e.target.value;
    applyAppearance();
    cfg.Theme = prior;
  };
  $("#tour").onclick = guide;
  $("#openFolder").onclick = () => desktop.OpenData();
  $("#rerun").onclick = () => {
    const target = $("#rerunDate").value;
    confirmAction(
      "用当前已保存的模型重新生成 " +
        target +
        " 所有仍有采样的本机卡片？成功后将替换手动修改。",
      async () => {
        await operate($("#rerun"), async () =>
          toast(await api.Reprocess(target)),
        );
      },
    );
  };
  $("#stopAnalysis").onclick = () => api.CancelAnalysis();
}
