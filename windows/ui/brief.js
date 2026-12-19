"use strict";
async function openBrief(target) {
  const brief = await api.Brief(target);
  const section = (title, items) =>
    items?.length
      ? `<h3>${title}</h3>${items.map((v) => `<p>${esc(v)}</p>`).join("")}`
      : "";
  const taskList = (brief.Tasks || [])
    .map(
      (v, i) =>
        `<label class="toggle"><input type="checkbox" data-task="${i}" ${brief.Checked?.[i] ? "checked" : ""}>${esc(v)}</label>`,
    )
    .join("");
  const d = modal(`${closeButton}<h2>${target} · 晨间简报</h2>
 ${brief.Day ? `<small>活动来源 · 本机 ${brief.Source}</small>${taskList ? "<h3>今日计划</h3>" + taskList : ""}${section("已完成", brief.Highlights)}${section("继续跟进", brief.Tracking)}${section("团队决策", brief.Decisions)}${section("阻碍", brief.Blockers ? [brief.Blockers] : [])}` : "<p>从最近三天的本机活动中选取最近的工作日。启用模型时会一并参考并发送最近三份站会。</p>"}
 <div class="row wrap"><button id="createBrief">${brief.Day ? "重新生成" : "生成简报"}</button>${brief.Day ? '<button id="toNote" class="primary">追加到站会</button>' : ""}</div>`);
  all("[data-task]").forEach(
    (el) =>
      (el.onchange = () => api.CheckTask(target, +el.dataset.task, el.checked)),
  );
  $("#createBrief").onclick = (e) =>
    operate(e.target, async () => {
      await api.GenerateBrief(target);
      if (d.open && e.target.isConnected) {
        d.close();
        await openBrief(target);
      }
    });
  if ($("#toNote"))
    $("#toNote").onclick = () => {
      for (const [id, v] of [
        ["#high", brief.Highlights],
        ["#tasks", brief.Tasks],
        ["#blocks", [brief.Blockers]],
      ]) {
        $(id).value = [$(id).value, ...(v || [])].filter(Boolean).join("\n");
      }
      d.close();
      $("#saveNote").click();
    };
}
