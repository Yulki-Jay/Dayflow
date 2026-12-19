"use strict";
function settings() {
  const field = (key, label, type = "text", placeholder = "") =>
    `<label>${label}<input id="c${key}" type="${type}" autocomplete="off" placeholder="${esc(placeholder)}" value="${esc(cfg[key])}"></label>`;
  const toggle = (key, label) =>
    `<label class="toggle"><input type="checkbox" id="c${key}" ${cfg[key] ? "checked" : ""}>${label}</label>`;
  const rules = { ...cfg.Rules };
  const categories = cfg.Categories.map((v) => ({ ...v }));
  $("#page").innerHTML = `<div class="report settings">
 <div class="row wrap"><b>Dayflow for Windows</b><div class="spacer"></div><button id="exit">退出应用</button><button class="primary" id="saveCfg">保存设置</button></div>
 <article><h2>应用偏好</h2>
 <div class="row"><label>外观<select id="cTheme"><option value="auto">跟随系统</option><option value="light">浅色</option><option value="dark">深色</option></select></label><button id="tour">使用指南</button><button id="openFolder">打开数据目录</button></div>
 ${toggle("ShowIcons", "在时间线显示本机应用图标")}
 ${toggle("GoalPrompts", "有三天活动后提示设置每日目标")}
 </article>
 <article><h2>记录与隐私</h2>
 ${toggle("Startup", "登录 Windows 时启动并最小化到托盘")}
 <div class="row wrap">${field("Interval", "采样间隔（1–60 秒）", "number")}${field("Retention", "截图保留天数", "number")}${field("LimitMB", "截图容量上限（MB）", "number")}</div>
 ${toggle("HEVC", "后台压缩已分析画面为 HEVC 片段")}
 <p>压缩、解码和延时视频导出需要 PATH 中提供 FFmpeg（libx265 和 libx264）。启用后请保留该工具。压缩失败会保留原图。</p>
 <label>最大截图高度<select id="cHeight"><option value="1080">1080 px</option><option value="720">720 px</option></select></label>
 ${toggle("PrivateWindows", "跳过标题标明隐私模式的浏览器窗口")}
 <details><summary>屏蔽网站和敏感信息</summary>
 <p>勾选网站类型或填写域名后，将在本机读取支持的浏览器地址栏。无法确定地址时跳过该帧。下列清单无法覆盖所有网站。</p>
 <div class="row wrap">${Object.entries({
   bankingAndFinance: "银行和金融",
   health: "医疗",
   governmentAndTax: "政务和税务",
   dating: "交友",
   adult: "成人",
   cryptoWallets: "数字钱包",
 })
   .map(
     ([id, name]) =>
       `<label class="toggle"><input type="checkbox" value="${id}" data-site ${cfg.BlockedSites?.includes(id) ? "checked" : ""}>${name}</label>`,
   )
   .join("")}</div>
 ${field("Domains", "额外屏蔽域名，用英文逗号分隔")}
 ${toggle("Shield", "在本机使用 Windows OCR 遮挡敏感文本")}
 ${field("MaskTerms", "额外遮挡关键词，用英文逗号分隔")}
 <p>需要 Windows OCR 语言包。识别失败会放弃该帧。规则无法识别全部敏感信息，仅影响之后的录制。</p></details>
 ${field("Exclude", "排除前台应用名或标题关键词，用英文逗号分隔")}
 <p>记录前台窗口所在的整块屏幕，排除规则无法遮挡其他可见窗口。截图和时间线保存在 %LOCALAPPDATA%&#92;Dayflow 内，未单独加密。</p>
 <div class="row"><small>截图占用 ${(st.Bytes / 1048576).toFixed(1)} MB</small><button id="purge">清除本机截图</button></div></article>
 <article><h2>模型</h2>
<label>服务<select id="cProvider"><option value="compatible">OpenAI 兼容接口</option><option value="ollama">Ollama</option><option value="lmstudio">LM Studio</option><option value="gemini">Google Gemini</option><option value="codex">ChatGPT · Codex CLI</option><option value="claude">Claude Code CLI</option></select></label>
 ${toggle("AI", "启用智能分析，发送窗口标题与活动信息")}
 ${toggle("Vision", "额外发送每批最多 12 张截图，需要视觉模型")}
 <p>默认使用本机 Ollama。LM Studio 通常使用 http://127.0.0.1:1234/v1 。远程接口请使用 HTTPS。更换地址需重新填写密钥。</p>
 ${field("Endpoint", "接口地址（含 /v1 或完整 chat/completions 路径）")}
 <div class="row wrap">${field("Model", "模型 ID")}${field("Language", "输出语言")}</div>
 ${field("Key", "API Key", "password", st.HasKey ? "已保存，留空保留" : "可留空")}
 ${toggle("Forget", "删除已保存的密钥")}
 <label>补充摘要要求<textarea id="cCardPrompt">${esc(cfg.CardPrompt)}</textarea></label>
 <p id="cliHelp">命令行模式需要已登录的原生 EXE。数据将交给此工具及其模型服务，Codex 图片会写入临时目录并在调用结束时清除。</p>
 ${toggle("AutoDaily", "自动生成晨间简报和站会草稿")}
 <small>从最近三天选择有至少 180 分钟本机活动的一天。启用模型后会发送该日活动和最近三份站会。</small>
 <button id="test">保存并测试模型</button></article>
 <article><h2>活动分类</h2><p>说明供模型参考。离线模式按顺序匹配主要应用名和标题关键词，多个关键词以英文逗号分隔。没有匹配时使用首个分类。修改仅影响新卡片。</p><div id="categories"></div><button id="add">＋ 添加分类</button></article>
 <article><h2>WebDAV 同步</h2>
 <p>同一目录中的 Mac 和其他 Windows 活动会以只读方式显示。本机标识 <code>${esc(st.Device)}</code></p>
 ${field("Server", "服务器地址", "url", "https://example.org/dav/")}
 <div class="row wrap">${field("User", "用户名")}${field("Password", "密码", "password", st.HasPassword ? "已保存，留空保留" : "")}</div>
 ${toggle("ForgetDAV", "删除已保存的密码")}
 <div class="row wrap">${field("Folder", "远程文件夹")}${field("Filename", "每日 JSON 文件名")}</div>
 ${toggle("AutoSync", "启动时及每 15 分钟同步时间线与日报")}
 ${toggle("Media", "上传截图及缩略图（远端无端到端加密）")}
 <p>手动同步也会发布本机全部留存日期。关闭媒体或本机清理不会删除远端媒体。请勿与他人共享目录。</p>
 <div class="row wrap"><button id="sync">保存并立即同步</button><button id="cancelSync">取消同步</button><button id="clearPeers">清除同步缓存</button></div>
 </article>
 <article><h2>重新分析</h2><p>按卡片依次处理，取消会保留已经完成的更新。模型失败或原始采样已过期的卡片保持原样。</p><div class="row wrap"><input id="rerunDate" type="date" value="${day}"><button id="rerun">重新分析当天</button><button id="stopAnalysis">取消分析</button></div></article>
 <article><h2>导出 Markdown</h2><div class="row wrap"><input type="date" id="from" value="${day}">至<input type="date" id="to" value="${day}"><button id="export">导出时间线</button></div></article></div>`;
  maintenance();
  $("#cHeight").value = cfg.Height;
  const provider = $("#cProvider");
  provider.value = cfg.Provider || "compatible";
  const presets = {
    gemini: [
      "https://generativelanguage.googleapis.com/v1beta",
      "gemini-2.5-flash",
    ],
    ollama: ["http://127.0.0.1:11434/v1", "qwen2.5vl:7b"],
    lmstudio: ["http://127.0.0.1:1234/v1", ""],
    compatible: ["https://api.openai.com/v1", ""],
    codex: [cfg.Endpoint, "gpt-5"],
    claude: [cfg.Endpoint, "sonnet"],
  };
  function displayProvider() {
    const cli = ["claude", "codex"].includes(provider.value);
    for (const id of ["#cEndpoint", "#cKey", "#cForget"])
      $(id).closest("label").style.display = cli ? "none" : "";
    $("#cliHelp").hidden = !cli;
  }
  provider.onchange = () => {
    const [endpoint, model] = presets[provider.value];
    $("#cEndpoint").value = endpoint;
    $("#cModel").value = model;
    $("#cKey").value = "";
    displayProvider();
  };
  displayProvider();
  function draw() {
    $("#categories").innerHTML = categories
      .map(
        (c, i) =>
          `<div class="row category"><input type="color" aria-label="颜色" value="${color(c.colorHex)}"><input aria-label="分类名称" value="${esc(c.name)}" ${c.isSystem ? "disabled" : ""}><input placeholder="分类说明" value="${esc(c.description)}">${c.isIdle ? "" : `<input aria-label="离线关键词" placeholder="离线关键词" value="${esc(rules[c.id])}">`}${!c.isSystem && i !== 0 ? '<button aria-label="移除">×</button>' : ""}</div>`,
      )
      .join("");
    all(".category").forEach((r, i) => {
      r.oninput = () => {
        const [paint, name, desc, keywords] = r.querySelectorAll("input");
        if (keywords) rules[categories[i].id] = keywords.value;
        Object.assign(categories[i], {
          name: name.value,
          colorHex: paint.value,
          description: desc.value,
        });
      };
      const remove = r.querySelector("button");
      if (remove)
        remove.onclick = () => {
          categories.splice(i, 1);
          draw();
        };
    });
  }
  draw();
  $("#add").onclick = () => {
    categories.splice(-1, 0, {
      id: crypto.randomUUID(),
      name: "",
      colorHex: "#d692ec",
      description: "",
      isSystem: false,
      isIdle: false,
    });
    draw();
  };
  async function save() {
    const c = {
      ...cfg,
      Zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
      Rules: Object.fromEntries(
        categories.map((c) => [c.id, rules[c.id] || ""]),
      ),
      Categories: categories.map((v, i) => ({ ...v, order: i })),
    };
    for (const key of Object.keys(cfg)) {
      const input = $("#c" + key);
      if (input)
        c[key] =
          input.type === "checkbox"
            ? input.checked
            : input.type === "number"
              ? Number(input.value)
              : input.value.trim();
    }
    c.Height = Number(c.Height);
    c.BlockedSites = all("[data-site]:checked").map((v) => v.value);
    await api.Save(
      c,
      $("#cKey").value,
      $("#cPassword").value,
      $("#cForget").checked,
      $("#cForgetDAV").checked,
    );
    cfg = await api.Settings();
    await refresh();
    if (page === "Settings") {
      const pos = $("#page").scrollTop;
      settings();
      $("#page").scrollTop = pos;
    }
    toast("设置已保存");
  }
  $("#saveCfg").onclick = save;
  $("#exit").onclick = () => desktop.Quit();
  $("#test").onclick = async () => {
    await save();
    await operate($("#test"), async () => toast(await api.TestModel()));
  };
  $("#sync").onclick = async () => {
    if (st.Syncing) {
      toast("同步正在进行");
      return;
    }
    await save();
    await operate($("#sync"), async () => {
      await api.Sync();
      await refresh();
      toast("同步完成");
    });
  };
  $("#cancelSync").onclick = () => api.CancelSync();
  $("#clearPeers").onclick = () =>
    confirmAction(
      "移除本机缓存的所有远程快照？下次同步会重新拉取。",
      async () => {
        await api.ClearPeers();
        toast("已清除同步缓存");
      },
    );
  $("#purge").onclick = () =>
    confirmAction(
      "清除所有本机截图？活动卡片与已上传的媒体会保留。",
      async () => {
        await api.ClearImages();
        await refresh();
        settings();
      },
    );
  $("#export").onclick = () => desktop.Export($("#from").value, $("#to").value);
}
