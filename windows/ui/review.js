"use strict";
let progress;
const labels = { focused: "专注", neutral: "中性", distracted: "分心" };
function showGoals() {
  const target = day,
    plan = progress.Plan;
  const choices = cfg.Categories.filter((c) => !c.isIdle);
  modal(`${closeButton}<h2>每日目标 · ${target}</h2><div class="row">
 <label>专注目标（分钟）<input type="number" id="target" value="${plan.focus_minutes}"></label>
 <label>分心上限（分钟）<input type="number" id="limit" value="${plan.distraction_limit_minutes}"></label></div>
 ${choices.map((v, i) => `<div class="row"><label>${esc(v.name)}</label><select data-kind="${i}"><option value="">中性</option><option value="focus" ${plan.focus_categories.includes(v.name) ? "selected" : ""}>专注</option><option value="distraction" ${plan.distraction_categories?.includes(v.name) ? "selected" : ""}>分心</option></select></div>`).join("")}
 <p>仅统计本机时间，已评分的区间优先于分类。</p>
 <div class="row end"><button id="skipPlan">今天跳过</button><button id="savePlan" class="primary">设定目标</button></div>`);
  const names = (kind) =>
    all("[data-kind]")
      .filter((b) => b.value === kind)
      .map((b) => choices[b.dataset.kind].name);
  const set = async (p) => {
    await api.SetPlan(target, p);
    $("dialog").close();
    await render();
  };
  $("#savePlan").onclick = () =>
    set({
      focus_minutes: +$("#target").value,
      distraction_limit_minutes: +$("#limit").value,
      focus_categories: names("focus"),
      distraction_categories: names("distraction"),
    });
  $("#skipPlan").onclick = () => set({ ...plan, skipped: true });
}
function goalBar() {
  const p = progress;
  $("#plan").innerHTML =
    `<button id="goals">${p.Confirmed ? "调整目标" : "设定目标"}</button>
 <small>专注 ${duration(p.Focus)} / ${p.Plan.focus_minutes} 分</small>
 <progress max="${p.Plan.focus_minutes * 60}" value="${p.Focus}"></progress>
 <small>分心 ${duration(p.Distraction)} / ${p.Plan.distraction_limit_minutes} 分</small>
 <button id="review">回顾 ${Math.round((p.Reviewed * 100) / Math.max(p.Total, 1))}%</button>`;
  $("#goals").onclick = showGoals;
  $("#review").onclick = () => {
    const local = cards.filter((v) => v.owner === "local");
    if (!local.length) return toast("今天没有本机活动");
    rateCard(local.find((v) => coverage(v) < 1) || local[0], true);
  };
  if (cfg.GoalPrompts && p.Prompt && !$("dialog").open) showGoals();
}
const bounds = (v) => [
  Date.parse(v.startAt) / 1000,
  Date.parse(v.endAt) / 1000,
];
function coverage(v) {
  const [a, b] = bounds(v);
  return (
    (progress.Ratings || []).reduce(
      (n, r) => n + Math.max(0, Math.min(b, r.End) - Math.max(a, r.Start)),
      0,
    ) / Math.max(1, b - a)
  );
}
async function rateCard(v, loop = false) {
  const [start, end] = bounds(v);
  const frames = (await api.Frames(v.id)) || [];
  const relevant = (progress.Ratings || []).filter(
    (r) => r.Start < end && r.End > start,
  );
  modal(`${closeButton}<small>${esc(v.startTime)} – ${esc(v.endTime)}</small><h2>${esc(v.title)}</h2>
 ${frames.length ? '<img id="reviewShot" style="width:100%;max-height:28vh;object-fit:contain"><input aria-label="回顾画面" type="range" id="reviewSeek" style="width:100%" value="0" max="' + (frames.length - 1) + '">' : ""}
 <p>${esc(v.summary)}</p>
 ${relevant.map((r) => `<small>${when(r.Start)} – ${when(r.End)} · ${labels[r.Value]}</small><br>`).join("")}
 <div class="row"><label>起点（秒）<input type="number" id="rs" value="0"></label><label>终点（秒）<input type="number" id="re" value="${end - start}"></label></div>
 <div class="row wrap">${Object.entries(labels)
   .map(([val, label]) => `<button data-rating="${val}">${label}</button>`)
   .join("")}<button data-rating="">清除评分</button></div>`);
  if (frames.length) {
    const slider = $("#reviewSeek"),
      img = $("#reviewShot");
    slider.oninput = async () => {
      const n = slider.value;
      const data = await api.Image("local", v.day, String(frames[n]));
      if (slider.value === n) img.src = "data:image/jpeg;base64," + data;
    };
    slider.oninput();
  }
  all("[data-rating]").forEach(
    (b) =>
      (b.onclick = async () => {
        await api.Rate(
          v.id,
          start + Number($("#rs").value),
          start + Number($("#re").value),
          b.dataset.rating,
        );
        $("dialog").close();
        await render();
        if (loop && b.dataset.rating) {
          const next = cards.find(
            (c) => c.owner === "local" && c.id !== v.id && coverage(c) < 1,
          );
          if (next) rateCard(next, true);
        }
      }),
  );
}
