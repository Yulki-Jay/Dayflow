"use strict";
function threadList(threads) {
  const state = {
    inProgress: "进行中",
    reviewReady: "待检查",
    blocked: "待跟进",
    completed: "已结束",
  };
  let last = null;
  $("#recap").innerHTML =
    threads
      .map((t) => {
        const project = t.Project || "其他项目";
        const heading = project === last ? "" : `<h2>${esc(project)}</h2>`;
        last = project;
        return `${heading}<details><summary>${esc(t.Source)} · ${esc(state[t.State])}　${esc(t.Title)}</summary>
 <p>${esc(t.Outcome)}</p><input aria-label="回放对话" type="range" min="0" max="${t.Turns.length - 1}" value="${t.Turns.length - 1}" style="width:100%">
 ${t.Turns.map((v) => `<p class="${v.Role === "user" ? "message" : "reply"}">${esc(v.Text)}</p>`).join("")}</details>`;
      })
      .join("") || "<p>这一天没有可回顾的会话。</p>";
  all("#recap input").forEach(
    (el) =>
      (el.oninput = () =>
        el.parentElement
          .querySelectorAll(".message,.reply")
          .forEach((p, i) => (p.hidden = i > +el.value))),
  );
}
function bindRecap(token) {
  $("#localRecap").onclick = (e) =>
    operate(e.target, async () => {
      const list = await api.AgentRecap(day, false);
      if (token === sequence) threadList(list);
    });
  $("#summarizeRecap").onclick = () =>
    confirmAction(
      "把当天的项目名与对话摘录发送到当前模型，生成工作回顾？",
      async () => {
        const list = await api.AgentRecap(day, true);
        if (token === sequence) threadList(list);
      },
    );
}
