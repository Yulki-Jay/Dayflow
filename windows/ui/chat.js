"use strict";
let conversation, chatFrom, chatUntil;
function markup(v) {
  return esc(v)
    .replace(/\*\*([^*\n]+)\*\*/g, "<strong>$1</strong>")
    .replace(/^#{1,4} (.+)$/gm, "<strong>$1</strong>")
    .replace(
      /\b(\d{4}-\d\d-\d\d)\b/g,
      '<button class="citation" data-date="$1">$1</button>',
    );
}
async function chat(token) {
  const threads = await api.Threads();
  if (token !== sequence) return;
  conversation ??= threads[0]?.ID || crypto.randomUUID();
  const current = threads.find((t) => t.ID === conversation);
  const hist = (await api.Messages(conversation)) || [];
  if (token !== sequence) return;
  if (day !== chatUntil) {
    chatUntil = day;
    chatFrom = shift(day, -6);
  }
  $("#page").innerHTML = `<div class="conversation">
 <div class="row wrap"><select id="threads" aria-label="对话历史" style="max-width:230px">${current ? "" : "<option>新对话</option>"}${threads.map((t) => `<option value="${esc(t.ID)}" ${t.ID === conversation ? "selected" : ""}>${esc(t.Title)}</option>`).join("")}</select>
 <button id="newChat">＋ 新对话</button>${current ? '<button id="rename">重命名</button><button id="clearChat">删除</button>' : ""}
 <div class="spacer"></div><input type="date" id="from" value="${chatFrom}"> 至 ${day}</div>
 <div id="history">${
   hist
     .map(
       (v, i) =>
         `<p class="${i % 2 ? "reply" : "message"}">${i % 2 ? markup(v) : esc(v)}</p>`,
     )
     .join("") ||
   `<div class="empty"><img src="icon.png" alt=""><h2>${cfg.AI ? "今天想回顾什么？" : "搜索本机和同步设备的活动"}</h2><p>${cfg.AI ? "可询问项目进展、时间分配和分心情况。" : "输入应用名或关键词，选择日期可跳转到当天。"}</p></div>`
 }</div>
 <div id="chatCharts"></div>
 <div class="row"><button id="stats">时间分布</button><input id="question" placeholder="${cfg.AI ? "问问你的工作日志" : "搜索关键词"}"><button class="primary" id="ask">发送</button><button id="cancelQuestion" hidden>取消</button></div>
 <small>${cfg.AI ? "将发送日期范围内各设备的活动摘要和本对话最近三轮内容。" : "问答历史保留在本机。开启模型后支持自然语言提问。"}</small></div>`;
  const area = $("#history");
  area.scrollTop = area.scrollHeight;
  area.onclick = (e) => {
    if (
      e.target.dataset.date &&
      Number.isFinite(dateOf(e.target.dataset.date).getTime())
    ) {
      weekView = false;
      navigate("Timeline", e.target.dataset.date);
    }
  };
  $("#from").onchange = (e) => (chatFrom = e.target.value);
  $("#threads").onchange = (e) => {
    conversation = e.target.value;
    render();
  };
  $("#newChat").onclick = () => {
    conversation = crypto.randomUUID();
    render();
  };
  if (current) {
    $("#clearChat").onclick = () =>
      confirmAction("删除本机这段对话？", async () => {
        await api.DeleteThread(conversation);
        conversation = null;
        render();
      });
    $("#rename").onclick = () => {
      modal(
        `${closeButton}<h2>对话标题</h2><div class="row"><input id="threadTitle" value="${esc(current.Title)}"><button id="saveTitle">保存</button></div>`,
      );
      $("#saveTitle").onclick = async () => {
        await api.RenameThread(conversation, $("#threadTitle").value);
        $("dialog").close();
        render();
      };
    };
  }
  $("#stats").onclick = async () => {
    const chart = $("#chatCharts");
    if (chart.children.length) {
      chart.innerHTML = "";
      return;
    }
    const rows = await api.Range(chatFrom, day);
    const items = rows.flatMap((j) =>
      j.Data.activities.map((v) => ({
        ...v,
        paint: color(
          j.Data.categories.find((c) => c.name === v.category)?.colorHex,
        ),
        seconds: (Date.parse(v.endAt) - Date.parse(v.startAt)) / 1000,
      })),
    );
    chart.innerHTML = `<article style="max-height:24vh;overflow:auto">${bars(items, (v) => v.category)}</article>`;
  };
  $("#cancelQuestion").onclick = () => api.CancelQuestion();
  $("#question").onkeydown = (e) => {
    if (e.key === "Enter" && !e.isComposing) $("#ask").click();
  };
  $("#ask").onclick = (e) =>
    operate(e.target, async () => {
      const q = $("#question").value.trim();
      if (!q) return;
      const cancel = $("#cancelQuestion");
      cancel.hidden = false;
      try {
        await api.Question(conversation, chatFrom, day, q);
        if (token === sequence) await render();
      } finally {
        cancel.hidden = true;
      }
    });
}
