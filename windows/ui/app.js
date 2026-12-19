"use strict";
const $ = (s) => document.querySelector(s),
  all = (s) => Array.from(document.querySelectorAll(s));
const esc = (v) =>
  String(v ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
const color = (v) => (/^#[a-fA-F0-9]{6}$/.test(v) ? v : "#8894aa");
const pages = {
  Timeline: "时间线",
  Daily: "日报",
  Weekly: "周报",
  Chat: "问答",
  Flow: "专注",
  Agents: "代理",
  Settings: "设置",
};
const dateOf = (d) => new Date(d + "T12:00:00");
const shift = (d, i) => {
  const t = dateOf(d);
  t.setDate(t.getDate() + i);
  return [
    t.getFullYear(),
    String(t.getMonth() + 1).padStart(2, "0"),
    String(t.getDate()).padStart(2, "0"),
  ].join("-");
};
const monday = (d) => shift(d, -((dateOf(d).getDay() + 6) % 7));
const duration = (n) => {
  if (n < 60) return Math.round(n) + " 秒";
  const m = Math.round(n / 60);
  return m >= 60
    ? Math.floor(m / 60) + " 小时 " + (m % 60) + " 分钟"
    : m
      ? m + " 分钟"
      : Math.round(n) + " 秒";
};
const ownerName = (o) =>
  o === "local" ? "本机" : o === "mac" ? "Mac" : "Windows · " + o.slice(0, 8);
const api = window.go.main.App,
  desktop = window.go.main.Desktop;
let pendingNote;
let page = "Timeline",
  day,
  st,
  cfg,
  journals = [],
  cards = [],
  filter = "",
  choice = "",
  query = "",
  source = "",
  sequence = 0,
  playing,
  toastTimer,
  weekView = false;
function toast(text) {
  const t = $("#toast");
  t.textContent = String(text);
  t.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.hidden = true), 5200);
}
window.onunhandledrejection = (e) => {
  toast(e.reason);
  console.error(e.reason);
};
function modal(html) {
  const d = $("dialog");
  d.innerHTML = html;
  d.showModal();
  return d;
}
const closeButton =
  '<button class="close" aria-label="关闭" data-close>×</button>';
document.addEventListener("click", (e) => {
  if (e.target.closest("[data-close]")) $("dialog").close();
});
function confirmAction(message, fn) {
  modal(
    `<h2>${esc(message)}</h2><div class="row end"><button data-close>取消</button><button id="confirm" class="primary">确定</button></div>`,
  );
  $("#confirm").onclick = async () => {
    $("dialog").close();
    await fn();
  };
}
async function operate(btn, fn) {
  if (btn.disabled) return;
  const old = btn.textContent;
  btn.disabled = true;
  btn.textContent = "处理中…";
  try {
    await fn();
  } finally {
    btn.disabled = false;
    btn.textContent = old;
  }
}
async function refresh() {
  const prev = st;
  st = await api.Status();
  if (!day) day = st.Today;
  if (
    !prev ||
    prev.Recording !== st.Recording ||
    prev.ToolRev !== st.ToolRev ||
    prev.Today !== st.Today
  )
    cfg = await api.Settings();
  applyAppearance();
  if (!cfg.Onboarded) return;
  const rec = $("#record");
  if (rec) {
    rec.classList.toggle("on", st.Recording);
    rec.textContent = st.Recording ? "暂停记录" : "开始记录";
  }
  const remaining = st.Rest || st.Until - Math.floor(Date.now() / 1000);
  if ($("#clock"))
    $("#clock").textContent =
      remaining > 0
        ? String(Math.floor(remaining / 60)).padStart(2, "0") +
          ":" +
          String(remaining % 60).padStart(2, "0")
        : "00:00";
  $("footer").textContent = [
    st.DailyError ||
      st.Video ||
      st.Capture ||
      st.Analysis ||
      (!st.Recording
        ? st.ResumeAt
          ? "暂停至 " + new Date(st.ResumeAt * 1000).toLocaleTimeString()
          : "记录已暂停"
        : st.LastCapture
          ? "最近采样 " + st.LastCapture
          : "等待符合条件的前台窗口"),
    st.Analyzing ? st.Reprocess || "正在分析" : st.Pending + " 次采样待分析",
    remaining > 0 ? "专注中 · " + st.Focus : "",
    st.Syncing ? "同步中" : st.DAV,
  ]
    .filter(Boolean)
    .join("　·　");
  if (
    prev &&
    page === "Timeline" &&
    !$("dialog").open &&
    !playing &&
    !query &&
    (prev.Pending > st.Pending ||
      (prev.Syncing && !st.Syncing) ||
      prev.ToolRev !== st.ToolRev ||
      prev.Today !== st.Today)
  ) {
    if (day === prev.Today) day = st.Today;
    await render();
  }
  if (page === "Flow" && prev && prev.FlowRev !== st.FlowRev) await render();
}
async function navigate(p, d = day) {
  if (pendingNote) {
    await pendingNote();
    pendingNote = null;
  }
  page = p;
  day = d;
  choice = "";
  query = "";
  filter = "";
  source = "";
  await render();
}
async function render() {
  const token = ++sequence;
  applyAppearance();
  clearInterval(playing);
  playing = null;
  if (!cfg.Onboarded) {
    welcome();
    return;
  }
  $("nav").innerHTML =
    `<img src="icon.png" class="brand" alt="Dayflow">${Object.entries(pages)
      .map(
        ([p, label]) =>
          `<button data-page="${p}" class="${p === page ? "active" : ""}"><i>${p === "Settings" ? "⚙" : `<img alt="" src="${p}.${p === "Timeline" ? "png" : "svg"}">`}</i>${label}</button>`,
      )
      .join("")}`;
  all("[data-page]").forEach(
    (b) => (b.onclick = () => navigate(b.dataset.page)),
  );
  const weekly = page === "Weekly" || (page === "Timeline" && weekView);
  const range = weekly ? monday(day) : day;
  $("header").innerHTML =
    `<h1>${page === "Timeline" ? "Timeline" : pages[page]}</h1>
 ${page === "Timeline" ? `<button id="switch">${weekView ? "日视图" : "周视图"}</button>` : ""}
 <div class="spacer"></div>
 ${["Settings", "Flow"].includes(page) ? "" : `<button id="today">今天</button><button id="prev" aria-label="上一天">‹</button><input type="date" id="day" value="${day}"><button id="next" aria-label="下一天">›</button>`}
 <button id="record" class="${st.Recording ? "on" : ""}">${st.Recording ? "暂停记录" : "开始记录"}</button>`;
  if ($("#day")) {
    $("#day").onchange = (e) => {
      if (e.target.value) navigate(page, e.target.value);
    };
    $("#prev").onclick = () => navigate(page, shift(day, weekly ? -7 : -1));
    $("#next").onclick = () => navigate(page, shift(day, weekly ? 7 : 1));
    $("#today").onclick = () => navigate(page, st.Today);
  }
  if ($("#switch"))
    $("#switch").onclick = () => {
      weekView = !weekView;
      render();
    };
  $("#record").onclick = async () => {
    await api.Record(!st.Recording);
    await refresh();
  };
  const host = $("#page");
  host.className = page;
  if (page === "Agents") {
    await agentsPage(token);
    return;
  }
  if (page === "Settings") {
    settings();
    return;
  }
  if (page === "Chat") {
    await chat(token);
    return;
  }
  if (page === "Flow") {
    await focusPage(token);
    return;
  }
  const rows = await api.Range(
    page === "Daily" ? shift(day, -1) : range,
    weekly ? shift(range, 6) : day,
  );
  if (token !== sequence) return;
  journals = rows;
  cards = rows
    .flatMap((j) =>
      j.Data.activities.map((v) => {
        const cat = j.Data.categories.find((c) => c.name === v.category);
        return {
          ...v,
          owner: j.Owner,
          key: j.Owner + "-" + v.id,
          paint: color(cat?.colorHex),
          idle: cat?.isIdle || v.category === "Idle",
          seconds: Math.max(
            0,
            (Date.parse(v.endAt) - Date.parse(v.startAt)) / 1000,
          ),
        };
      }),
    )
    .sort((a, b) => Date.parse(a.startAt) - Date.parse(b.startAt));
  if (page === "Daily") daily();
  else if (page === "Weekly") weeklyPage(range);
  else if (weekView) weekGrid(range);
  else {
    [progress, icons] = await Promise.all([
      api.Progress(day),
      cfg.ShowIcons ? api.Icons() : {},
    ]);
    if (token !== sequence) return;
    timeline();
    goalBar();
  }
  host.scrollTop = 0;
}
function welcome() {
  $("nav").innerHTML = "";
  $("#page").innerHTML =
    `<div class="intro"><img src="icon.png" alt=""><h1>欢迎使用 Dayflow</h1>
 <h2>从今天开始，回顾你的时间</h2>
 <p>开始后，每 10 秒记录前台窗口标题和所在显示器的画面，每 15 分钟整理成活动卡片。其他可见窗口也可能入镜。请在处理敏感信息时暂停。</p>
 <p>默认仅保存在这台电脑，截图最多保留 7 天或 2 GB。模型和 WebDAV 均需单独开启。关闭窗口会最小化到托盘，退出请使用托盘菜单。</p>
 <div class="row"><button id="later">先查看，不录制</button><button id="begin" class="primary">同意并开始记录</button></div></div>`;
  async function start(enabled) {
    cfg.Zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
    cfg.Enabled = enabled;
    await api.Save(cfg, "", "", false, false);
    cfg = await api.Settings();
    await refresh();
    await render();
    if (enabled) guide();
  }
  $("#begin").onclick = () => start(true);
  $("#later").onclick = () => start(false);
}
function timeline() {
  $("#page").innerHTML =
    `<div class="timeline"><div class="log"><div class="row"><input type="search" id="search" placeholder="搜索标题、摘要、应用" value="${esc(query)}"><select id="source"><option value="">所有设备</option>${Array.from(
      new Set(journals.map((j) => j.Owner)),
    )
      .map(
        (o) =>
          `<option value="${esc(o)}" ${source === o ? "selected" : ""}>${esc(ownerName(o))}</option>`,
      )
      .join(
        "",
      )}</select><button id="analyze">立即分析</button></div><div id="plan" class="row wrap"></div><div id="filters"></div><div id="entries"></div></div><aside></aside></div>`;
  $("#search").oninput = (e) => {
    query = e.target.value;
    entries();
  };
  $("#source").onchange = (e) => {
    source = e.target.value;
    entries();
  };
  $("#analyze").onclick = (e) =>
    operate(e.target, async () => {
      try {
        await api.Analyze(0);
      } finally {
        await refresh();
        await render();
      }
    });
  entries();
}
function entries() {
  const cats = Array.from(
    new Set([
      "",
      ...cfg.Categories.map((c) => c.name),
      ...cards.map((v) => v.category),
    ]),
  );
  $("#filters").innerHTML = cats
    .map(
      (c, i) =>
        `<button data-cat="${i}" class="${filter === c ? "active" : ""}">${esc(c || "全部活动")}</button>`,
    )
    .join("");
  all("[data-cat]").forEach(
    (b) =>
      (b.onclick = () => {
        filter = cats[b.dataset.cat];
        entries();
      }),
  );
  const visible = cards.filter(
    (v) =>
      (!filter || filter === v.category) &&
      (!source || v.owner === source) &&
      [v.title, v.summary, v.detail, v.detailedSummary, v.appSites?.primary]
        .join(" ")
        .toLowerCase()
        .includes(query.toLowerCase()),
  );
  $("#entries").innerHTML =
    visible
      .map(
        (v, i) =>
          `<button class="entry" data-entry="${i}" style="--paint:${v.paint};--height:${Math.min(132, 56 + v.seconds / 50)}px"><time>${esc(v.startTime)}</time><div><b>${iconFor(v)}${esc(v.title)}</b><small>${esc([v.category, v.appSites?.primary, duration(v.seconds), v.owner !== "local" ? ownerName(v.owner) : ""].filter(Boolean).join(" · "))}</small></div></button>`,
      )
      .join("") ||
    `<div class="empty"><h2>${cards.length ? "没有匹配的活动" : "这一天还没有活动"}</h2><p>${cards.length ? "试试其他分类或关键词。" : day === st.Today ? "切换到其他应用开始工作。采样后可立即分析，或等待自动整理。" : "可切换日期或在设置中同步其他设备的记录。"}</p></div>`;
  const select = (i) => {
    all("[data-entry]").forEach((b, n) =>
      b.classList.toggle("selected", n === i),
    );
    choice = visible[i]?.key || "";
    detail(visible[i]);
  };
  all("[data-entry]").forEach(
    (b) => (b.onclick = () => select(Number(b.dataset.entry))),
  );
  select(
    Math.max(
      0,
      visible.findIndex((v) => v.key === choice),
    ),
  );
  if (!choice) $("#entries").scrollTop = 0;
}
async function detail(v) {
  clearInterval(playing);
  playing = null;
  const local = v?.owner === "local";
  const aside = $("aside");
  if (!v) {
    aside.innerHTML = `<div class="empty"><img src="icon.png" alt=""><p>选择活动查看摘要和截图</p></div>`;
    return;
  }
  aside.innerHTML = `<small>${esc(ownerName(v.owner))}　·　${esc(v.category)}</small>
 <h2>${esc(v.title)}</h2><p>${esc(v.startTime)} – ${esc(v.endTime)} · ${duration(v.seconds)}</p>
 <div id="media"></div><h3>摘要</h3><p>${esc(v.summary)}</p>
 ${v.detailedSummary ? `<details open><summary>活动详情</summary><p>${esc(v.detailedSummary)}</p></details>` : ""}
 ${(v.distractions || []).map((x) => `<h3>分心 · ${esc(x.title)}</h3><p>${esc(x.startTime)} – ${esc(x.endTime)}　${esc(x.summary)}</p>`).join("")}
 ${local ? `<div class="row wrap"><button id="video">导出延时视频</button><button id="rate">评分</button><button id="edit">编辑</button><button id="retry">重新分析</button><button id="delete">删除</button></div>` : "<small>来自同步设备，仅供查看</small>"}`;
  if (local) {
    $("#video").onclick = (e) =>
      operate(e.target, () => desktop.Timelapse(v.id));
    $("#rate").onclick = () => rateCard(v);
    $("#edit").onclick = () => editCard(v);
    $("#retry").onclick = () =>
      confirmAction("使用当前模型重新分析并替换这张卡片？", async () => {
        await api.Analyze(v.id);
        await render();
      });
    $("#delete").onclick = () =>
      confirmAction("删除本机卡片及其截图？已上传的媒体将保留。", async () => {
        await api.Delete(v.id);
        await render();
      });
  }
  const media = $("#media");
  let frames = [];
  if (local) frames = ((await api.Frames(v.id)) || []).map((id) => ({ id }));
  else {
    const m = journals.find((j) => j.Owner === v.owner && j.Day === v.day)?.Data
      .media;
    frames = (m?.frames || [])
      .filter(
        (f) =>
          Date.parse(f.capturedAt) >= Date.parse(v.startAt) &&
          Date.parse(f.capturedAt) < Date.parse(v.endAt),
      )
      .map((f) => ({ id: f.assetID, offset: f.frameIndex }));
    const thumb = m?.thumbnails?.find((t) => t.activityID === v.id);
    if (!frames.length && thumb) frames = [{ id: thumb.assetID }];
  }
  if (!media.isConnected) return;
  if (!frames.length) {
    media.innerHTML = "<small>没有可用的录制画面</small>";
    return;
  }
  media.innerHTML = `<div id="preview"></div><div class="row"><button id="play" aria-label="播放">▶</button><input type="range" min="0" max="${frames.length - 1}" value="0" aria-label="截图进度"><small></small></div>`;
  const preview = $("#preview"),
    slider = $("#media input"),
    play = $("#play");
  let lastID = "",
    ticket = 0;
  async function seek() {
    const i = +slider.value,
      f = frames[i],
      n = ++ticket;
    media.querySelector("small").textContent = i + 1 + "/" + frames.length;
    if (f.id !== lastID) {
      const data = await api.Image(v.owner, v.day, String(f.id));
      if (!media.isConnected || n !== ticket) return;
      lastID = f.id;
      preview.innerHTML =
        f.offset == null
          ? `<img alt="活动截图" src="data:image/jpeg;base64,${data}">`
          : `<video muted src="data:video/mp4;base64,${data}"></video>`;
      preview.firstChild.onerror = () => {
        preview.textContent = "无法解码画面，请检查 HEVC 支持";
      };
      preview.onclick = () => preview.requestFullscreen();
    }
    if (f.offset != null && preview.querySelector("video"))
      preview.firstChild.currentTime = f.offset;
  }
  slider.oninput = seek;
  play.onclick = () => {
    if (playing) {
      clearInterval(playing);
      playing = null;
      play.textContent = "▶";
      return;
    }
    play.textContent = "Ⅱ";
    playing = setInterval(() => {
      slider.value = (+slider.value + 1) % frames.length;
      seek();
    }, 850);
  };
  if (local) await seek();
  else {
    preview.innerHTML = "<button>载入远端画面</button>";
    preview.firstChild.onclick = seek;
  }
}
function editCard(v) {
  modal(
    `${closeButton}<h2>编辑活动</h2><label>标题<input id="title" value="${esc(v.title)}"></label><label>分类<select id="category">${Array.from(
      new Set([v.category, ...cfg.Categories.map((c) => c.name)]),
    )
      .map((n) => `<option>${esc(n)}</option>`)
      .join(
        "",
      )}</select></label><label>摘要<textarea id="summary">${esc(v.summary)}</textarea></label><button class="primary" id="save">保存</button>`,
  );
  $("#save").onclick = async () => {
    await api.Edit(
      v.id,
      $("#title").value,
      $("#category").value,
      $("#summary").value,
    );
    $("dialog").close();
    await render();
  };
}
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape" && playing) $("#play")?.click();
  if ($("dialog").open || e.target.matches("input,textarea,select")) return;
  if (e.key === "ArrowLeft" || e.key === "ArrowRight")
    $(e.key === "ArrowLeft" ? "#prev" : "#next")?.click();
  if (e.ctrlKey && e.key === "f" && $("#search")) {
    e.preventDefault();
    $("#search").focus();
  }
});
async function init() {
  await refresh();
  await render();
  setInterval(refresh, 2000);
}
init();
