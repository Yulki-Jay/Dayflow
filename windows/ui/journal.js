"use strict";
const daysOf = (first) => Array.from({ length: 7 }, (_, i) => shift(first, i));
const weekday = (day) => "周" + "日一二三四五六"[dateOf(day).getDay()];
function weekGrid(first) {
  $("#page").innerHTML = `<div class="weekgrid">${daysOf(first)
    .map(
      (
        day,
      ) => `<div><button class="daylink" data-day="${day}">${weekday(day)} · ${day.slice(5)}</button>
 ${cards
   .filter((c) => c.day === day)
   .map(
     (c) =>
       `<button class="tile" style="--paint:${c.paint}" data-day="${day}" data-key="${esc(c.key)}"><small>${esc(c.startTime)}</small>${esc(c.title)}</button>`,
   )
   .join("")}</div>`,
    )
    .join("")}</div>`;
  all("[data-day]").forEach(
    (b) =>
      (b.onclick = () => {
        weekView = false;
        day = b.dataset.day;
        choice = b.dataset.key || "";
        render();
      }),
  );
}
function total(rows) {
  return rows.reduce((n, v) => n + v.seconds, 0);
}
function groups(rows, key) {
  const result = new Map();
  for (const row of rows) {
    const k = key(row);
    if (!result.has(k)) result.set(k, []);
    result.get(k).push(row);
  }
  return [...result].sort((a, b) => total(b[1]) - total(a[1]));
}
function bars(rows, key) {
  return (
    groups(rows, key)
      .slice(0, 10)
      .map(
        ([name, items]) =>
          `<div class="stat"><span>${esc(name)}</span><div><i style="width:${(100 * total(items)) / Math.max(1, total(rows))}%;background:${items[0].paint}"></i></div><small>${duration(total(items))}</small></div>`,
      )
      .join("") || "<p>暂无活动</p>"
  );
}
function heat(rows, byDay) {
  const list = byDay
    ? daysOf(monday(day)).map((d) => [
        weekday(d),
        rows.filter((v) => v.day === d),
      ])
    : groups(rows, (c) => c.category);
  if (!list.length) return "<p>暂无记录</p>";
  const times = Array.from({ length: 48 }, (_, n) => (n / 2 + 4) % 24);
  return (
    list
      .map(([label, items]) => {
        const slots = times.map((h) =>
          items.filter((v) => {
            const start = new Date(v.startAt);
            const hour = (start.getHours() + start.getMinutes() / 60 + 20) % 24;
            const slot = (h + 20) % 24;
            return hour < slot + 0.5 && hour + v.seconds / 3600 > slot;
          }),
        );
        return `<div class="heat"><small>${esc(label)}</small>${slots.map((s, i) => `<i title="${String(Math.floor(times[i])).padStart(2, "0")}:${i % 2 ? "30" : "00"} ${esc(s.map((v) => v.title).join(" · "))}" style="background:${s[0]?.paint || "#f1ede9"}"></i>`).join("")}</div>`;
      })
      .join("") +
    '<div class="axis"><span>04:00</span><span>10:00</span><span>16:00</span><span>22:00</span><span>04:00</span></div>'
  );
}
function weeklyPage(first) {
  const work = cards.filter((v) => !v.idle);
  const distracted = work.filter((v) => /distraction|分心/i.test(v.category));
  const apps = (v) => v.appSites?.primary || "其他";
  const switches = [];
  const previous = new Map();
  for (const v of work) {
    const last = previous.get(v.owner);
    if (
      last &&
      last.day === v.day &&
      Date.parse(v.startAt) - Date.parse(last.endAt) < 120000 &&
      apps(last) !== apps(v)
    )
      switches.push({ ...v, source: apps(last), target: apps(v) });
    previous.set(v.owner, v);
  }
  $("#page").innerHTML =
    `<div class="report"><h2>${first} — ${shift(first, 6)}</h2>
 <p>活动 ${duration(total(work))}　·　分心分类 ${duration(total(distracted))}　·　应用切换 ${switches.length} 次</p>
 <article><h2>每周工作流</h2>${heat(cards, true)}</article>
 <div class="cols"><article><h2>时间分布</h2>${bars(work, (v) => v.category)}</article><article><h2>常用应用</h2>${bars(work, apps)}</article>
 <article><h2>应用切换关系</h2>${interactions(work, switches, apps)}</article>
 <article><h2>分类与应用</h2>${distribution(work, apps)}</article></div><small>按来源累计，设备同时工作时会分别计时。热图使用本机时区。</small></div>`;
}
function unpack(payload) {
  try {
    const n = JSON.parse(payload);
    return [
      (n.highlights || []).map((i) => i.text).join("\n"),
      (n.tasks || []).map((i) => i.text).join("\n"),
      n.blockersBody || "",
    ];
  } catch {
    return [payload, "", ""];
  }
}
function daily() {
  const notes = journals.filter((j) => j.Day === day && j.Data.standups.length);
  const own = notes.find((j) => j.Owner === "local");
  const [high, tasks, blocks] = unpack(own?.Data.standups[0].payload || "{}");
  const yesterday = shift(day, -1);
  $("#page").innerHTML = `<div class="report"><h2>今天的工作流</h2>
 <article>${heat(
   cards.filter((c) => c.day === day),
   false,
 )}</article>
 <div class="row wrap"><h2>每日站会</h2><div class="spacer"></div><button id="generate">${cfg.AI ? "生成站会草稿" : "填入昨日活动"}</button><button id="copy">复制</button><button class="primary" id="saveNote">保存</button></div>
 <div class="cols"><article><h2>昨日进展</h2><textarea id="high" placeholder="每行一条进展">${esc(high)}</textarea></article>
 <article><h2>今日计划</h2><textarea id="tasks">${esc(tasks)}</textarea><h2>遇到的阻碍</h2><textarea id="blocks">${esc(blocks)}</textarea></article></div>
 ${notes
   .filter((j) => j.Owner !== "local")
   .map(
     (j) =>
       `<article><h2>${esc(ownerName(j.Owner))} · 只读</h2><p>${esc(unpack(j.Data.standups[0].payload).join("\n"))}</p></article>`,
   )
   .join("")}</div>`;
  const bulletIDs = new Map();
  if (own) {
    const note = JSON.parse(own.Data.standups[0].payload);
    for (const item of [...(note.highlights || []), ...(note.tasks || [])])
      bulletIDs.set(item.text, item.id);
  }
  const lines = (id) =>
    $(id)
      .value.split("\n")
      .filter(Boolean)
      .map((text, i) => {
        const key = id + "|" + i + "|" + text;
        const uuid =
          bulletIDs.get(key) || bulletIDs.get(text) || crypto.randomUUID();
        bulletIDs.delete(text);
        bulletIDs.set(key, uuid);
        return { id: uuid, text };
      });
  const noteDay = day;
  let timer;
  async function saveNote(showToast) {
    clearTimeout(timer);
    if (!$("#high") || noteDay !== day) return;
    const payload = {
      highlightsTitle: "昨日进展",
      tasksTitle: "今日计划",
      blockersTitle: "遇到的阻碍",
      highlights: lines("#high"),
      tasks: lines("#tasks"),
      blockersBody: $("#blocks").value,
    };
    const flush = pendingNote;
    await api.Note(noteDay, JSON.stringify(payload));
    if (flush === pendingNote) pendingNote = null;
    if (showToast) toast("日报已保存");
  }
  $("#saveNote").onclick = () => saveNote(true);
  all(".Daily textarea").forEach(
    (el) =>
      (el.oninput = () => {
        clearTimeout(timer);
        timer = setTimeout(() => saveNote(false), 600);
        pendingNote = () => saveNote(false);
      }),
  );
  $("#copy").onclick = async () => {
    await desktop.Copy(
      "昨日进展\n" +
        $("#high").value +
        "\n今日计划\n" +
        $("#tasks").value +
        "\n阻碍\n" +
        $("#blocks").value,
    );
    toast("已复制");
  };
  $("#generate").onclick = (e) =>
    operate(e.target, async () => {
      const target = $("#high");
      let draft = [
        cards
          .filter((v) => v.day === yesterday && !v.idle)
          .map((v) => v.title)
          .join("\n"),
        "",
        "",
      ];
      if (cfg.AI) {
        const out = await api.Ask(
          yesterday,
          day,
          "Today is " +
            day +
            ". Prepare a standup. Return JSON only with string fields yesterday, today and blockers. Separate items by line breaks. Leave unknown fields empty.",
          false,
        );
        const obj = JSON.parse(
          out.slice(out.indexOf("{"), out.lastIndexOf("}") + 1),
        );
        draft = [obj.yesterday, obj.today, obj.blockers];
      }
      if (!target.isConnected) return;
      if (!draft.some(Boolean)) {
        toast("没有可填入的活动");
        return;
      }
      ["#high", "#tasks", "#blocks"].forEach((id, i) => {
        if (draft[i])
          $(id).value = [$(id).value, draft[i]].filter(Boolean).join("\n");
      });
      await saveNote(false);
    });
}
async function chat(token) {
  const hist = (await api.History()) || [];
  if (token !== sequence) return;
  $("#page").innerHTML =
    `<div class="conversation"><div class="row wrap"><b>${cfg.AI ? "向时间线提问" : "离线关键词检索"}</b><div class="spacer"></div><input type="date" id="from" value="${shift(day, -6)}"> 至 ${day}<button id="clearChat">清空</button></div><div id="history">${hist.map((v, i) => `<p class="${i % 2 ? "reply" : "message"}">${esc(v)}</p>`).join("")}</div><div class="row"><input id="question" placeholder="${cfg.AI ? "本周有哪些值得回顾的工作？" : "输入应用名、标题或关键词"}"><button id="ask" class="primary">发送</button></div><small>${cfg.AI ? "提问会发送所选范围内各设备的活动摘要及最近三轮对话。" : "开启模型后可以用自然语言提问。"}</small></div>`;
  const history = $("#history");
  history.scrollTop = history.scrollHeight;
  $("#clearChat").onclick = () =>
    confirmAction("删除本机所有问答？", async () => {
      await api.ClearChat();
      render();
    });
  $("#question").onkeydown = (e) => {
    if (e.key === "Enter" && !e.isComposing) $("#ask").click();
  };
  $("#ask").onclick = (e) =>
    operate(e.target, async () => {
      const question = $("#question").value.trim();
      if (!question) return;
      const reply = await api.Ask($("#from").value, day, question, true);
      if (token !== sequence) return;
      history.insertAdjacentHTML(
        "beforeend",
        `<p class="message">${esc(question)}</p><p class="reply">${esc(reply)}</p>`,
      );
      history.scrollTop = history.scrollHeight;
      $("#question").value = "";
    });
}
function focusPage() {
  $("#page").innerHTML =
    `<div class="intro"><h2>${esc(st.Focus || "这一轮，专注做一件事")}</h2>
 <div id="clock">00:00</div>
 ${st.Until ? "" : '<label>目标<input id="task" placeholder="今天最重要的事"></label><label>分钟<input id="minutes" type="number" min="1" max="240" value="25"></label>'}
 <button class="primary" id="focus">${st.Until ? "结束专注" : "开始专注"}</button><p>计时结束后将收到桌面提醒。退出应用将结束计时。</p></div>`;
  $("#focus").onclick = async () => {
    const m = st.Until ? 0 : Number($("#minutes").value);
    if (!st.Until && (!Number.isInteger(m) || m < 1 || m > 240)) {
      toast("请输入 1 到 240 分钟");
      return;
    }
    await api.Focus($("#task")?.value || "专注", m);
    await refresh();
    focusPage();
  };
}
