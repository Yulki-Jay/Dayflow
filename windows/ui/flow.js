"use strict";
const when = (seconds) =>
  new Date(seconds * 1000).toLocaleTimeString([], {
    hour: "2-digit",
    minute: "2-digit",
  });
function flowMedia() {
  const assets = ["flow_bath_loop", "flow_fire_loop", "flow_wave_loop"];
  const chosen = assets[(new Date().getSeconds() / 20) | 0] || assets[0];
  return `<video class="flow-creature" autoplay muted loop playsinline aria-label="Flow visual"><source src="flow/${chosen}.mp4" type="video/mp4"></video>`;
}
function flowLog(f) {
  return f.Events.map(
    (item) => `<p><small>${when(item.At)}</small>　${esc(item.Detail)}</p>`,
  ).join("");
}
async function focusPage(token) {
  const sessions = await api.Sessions();
  if (token !== sequence) return;
  const f = sessions.find((v) => !v.End);
  const active = f
    ? `<div class="row"><h2>${f.Paused ? "专注已暂停" : "正在专注"}</h2><div class="spacer"></div><small>${when(f.Start)} 开始</small></div>
 <div id="clock" style="text-align:center">${duration(f.Rest || Math.max(0, f.Until - Date.now() / 1000))}</div>
 ${f.Goals.map((v, i) => `<label class="toggle"><input data-goal="${i}" type="checkbox" ${v.Done ? "checked" : ""}>${esc(v.Text)}</label>`).join("")}
 <div class="row wrap"><button data-action="${f.Paused ? "resume" : "pause"}">${f.Paused ? "继续" : "暂停"}</button><button data-action="watch">${f.Watch ? "关闭智能检查" : "开启智能检查"}</button><button id="focus" class="primary" data-action="end">结束专注</button></div>
 <p>${f.Watch ? (st.Recording ? "每分钟使用最近一次有效采样核对目标。" : "记录已暂停，智能检查等待恢复。") : "智能检查已关闭"}</p>${flowLog(f)}`
    : `<h2>这一轮想完成什么？</h2><textarea id="task" placeholder="每行一个目标"></textarea>
 <div class="row wrap"><label>分钟<input id="minutes" type="number" min="1" max="240" value="25"></label><label>提醒方式<select id="style"><option value="gentle">温和 · 持续偏离再提醒</option><option value="direct">直接 · 发现偏离即提醒</option></select></label></div>
 <label class="toggle"><input id="watch" type="checkbox" ${!cfg.AI || !st.Recording ? "disabled" : ""}>每分钟智能检查目标</label>
 <p>开启后会向当前模型发送目标、窗口信息与最近的提醒记录。启用视觉时附带当前截图。需要开启模型和记录。</p>
 <button class="primary" id="focus">开始专注</button>`;
  $("#page").innerHTML =
    `<div class="report"><div class="cols"><article>${active}${flowMedia()}</article><article><h2>专注回顾</h2>
 ${
   sessions
     .filter((v) => v.End)
     .map(
       (v) =>
         `<details><summary>${new Date(v.Start * 1000).toLocaleDateString()} · ${when(v.Start)} – ${when(v.End)}　${v.Goals.filter((g) => g.Done).length}/${v.Goals.length} 完成</summary>${v.Goals.map((g) => `<p>${g.Done ? "✓" : "○"} ${esc(g.Text)}</p>`).join("")}${flowLog(v)}</details>`,
     )
     .join("") || "<p>结束后可在这里查看目标和分心记录。</p>"
 }</article></div></div>`;
  if (!f)
    $("#focus").onclick = async () => {
      await api.StartFlow(
        $("#task").value,
        Number($("#minutes").value),
        $("#style").value,
        $("#watch").checked,
      );
      await refresh();
    };
  else
    all("[data-action],[data-goal]").forEach(
      (b) =>
        (b.onclick = async () => {
          await api.FlowAction(
            f.ID,
            b.dataset.action || "goal",
            Number(b.dataset.goal || 0),
          );
          await refresh();
        }),
    );
}
