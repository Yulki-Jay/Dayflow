"use strict";
async function agentsPage(token) {
  const config = await desktop.AgentConfig();
  if (token !== sequence) return;
  $("#page").innerHTML = `<div class="report settings">
 <article><h2>代理工作回顾</h2>
 <p>按日读取这台电脑的 Claude Code 和 Codex 对话记录。仅在点击时读取。默认在本地按项目整理，不保存对话副本。</p>
 <div class="row"><button id="localRecap">本地回顾</button><button id="summarizeRecap">用模型总结</button></div>
 <div id="recap"></div></article><article><h2>连接本地 AI 代理</h2>
 <p>允许同一 Windows 用户下的 MCP 客户端在 Dayflow 运行时查询本机时间线、摘要、日报与分类。此权限不包含截图或同步设备。</p>
 <label class="toggle"><input id="access" type="checkbox" ${cfg.Agents ? "checked" : ""}>允许读取日志</label>
 <label class="toggle"><input id="edits" type="checkbox" ${cfg.AgentEdits ? "checked" : ""}>允许修改分类、目标和活动，包括永久删除活动与截图</label>
 <button id="accessSave" class="primary">保存权限</button>
 <p>${esc(st.PipeError || "最近调用 · " + (st.LastTool || "暂无"))}</p></article>
 <article><h2>客户端配置</h2><p>将 dayflow 合入客户端的 mcpServers，保存后重启客户端。撤销权限会阻止后续请求。</p>
 <textarea readonly style="height:185px">${esc(config)}</textarea>
 <button id="copyConfig">复制配置</button></article></div>`;
  bindRecap(token);
  const sync = () => {
    $("#edits").disabled = !$("#access").checked;
    if (!$("#access").checked) $("#edits").checked = false;
  };
  $("#access").onchange = sync;
  sync();
  $("#accessSave").onclick = async () => {
    await api.Save(
      { ...cfg, Agents: $("#access").checked, AgentEdits: $("#edits").checked },
      "",
      "",
      false,
      false,
    );
    cfg = await api.Settings();
    toast("代理权限已更新");
  };
  $("#copyConfig").onclick = async () => {
    await desktop.Copy(config);
    toast("已复制");
  };
}
