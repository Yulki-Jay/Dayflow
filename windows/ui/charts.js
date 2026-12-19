"use strict";
// Give small groups enough room for a label while keeping every link
// proportional to elapsed time. All routes are computed from local cards.
function distribution(rows, app) {
  const left = groups(rows, (c) => c.category);
  if (!left.length) return "<p>暂无活动</p>";
  const names = new Set(
    groups(rows, app)
      .slice(0, 9)
      .map(([name]) => name),
  );
  const bucket = (c) => (names.has(app(c)) ? app(c) : "其他");
  const right = groups(rows, bucket);
  const height = Math.max(225, Math.max(left.length, right.length) * 36);
  const scale =
    (height - 26 * Math.max(left.length, right.length)) /
    Math.max(1, total(rows));
  function layout(list) {
    let y = 10;
    const gap = (height - total(rows) * scale) / list.length;
    return list.map(([label, items]) => {
      const size = total(items) * scale;
      const item = { label, items, size, y, offset: y };
      y += size + gap;
      return item;
    });
  }
  const from = layout(left),
    to = layout(right);
  const links = [];
  for (const a of from) {
    for (const b of to) {
      const n = total(a.items.filter((v) => bucket(v) === b.label));
      if (!n) continue;
      const width = n * scale,
        y = a.offset + width / 2,
        z = b.offset + width / 2;
      links.push(
        `<path class="ribbon" fill="none" stroke="${a.items[0].paint}" stroke-width="${width}" d="M 147 ${y} C 235 ${y} 245 ${z} 330 ${z}"><title>${esc(a.label + " → " + b.label + " · " + duration(n))}</title></path>`,
      );
      a.offset += width;
      b.offset += width;
    }
  }
  const labels = (items, start) =>
    items
      .map(({ label, items, size, y }) => {
        const x = start ? 141 : 330,
          anchor = start ? "end" : "start",
          tx = start ? 133 : 344;
        const short = label.length > 16 ? label.slice(0, 15) + "…" : label;
        return `<g><title>${esc(label)}</title><rect x="${x}" y="${y}" width="6" height="${Math.max(1, size)}" fill="${items[0].paint}"/><text text-anchor="${anchor}" x="${tx}" y="${y + size / 2}">${esc(short)}<tspan x="${tx}" dy="13" fill="#82746a" font-size="10">${duration(total(items))}</tspan></text></g>`;
      })
      .join("");
  return `<svg viewBox="0 -6 480 ${height + 14}" aria-label="各分类流向应用的时间" role="img">${links.join("")}${labels(from, true)}${labels(to, false)}</svg>`;
}

function interactions(rows, switches, app) {
  const top = groups(rows, app).slice(0, 9);
  if (top.length < 2) return "<p>记录多个应用后可查看切换关系</p>";
  const nodes = top.map(([label, items], i) => {
    const angle = ((i - 1) * 2 * Math.PI) / (top.length - 1);
    return {
      label,
      items,
      x: i === 0 ? 205 : 205 + 143 * Math.cos(angle),
      y: i === 0 ? 146 : 146 + 108 * Math.sin(angle),
    };
  });
  const edges = [];
  for (const [i, a] of nodes.entries()) {
    for (const b of nodes.slice(i + 1)) {
      const count = switches.filter(
        (s) =>
          (s.source === a.label && s.target === b.label) ||
          (s.source === b.label && s.target === a.label),
      ).length;
      if (count)
        edges.push(
          `<path fill="none" stroke="${a.items[0].paint}" stroke-width="${Math.min(8, 1 + Math.log2(count))}" opacity=".7" d="M${a.x},${a.y} Q205 146 ${b.x},${b.y}"><title>${esc(a.label + " ↔ " + b.label)} · ${count} 次</title></path>`,
        );
    }
  }
  const dots = nodes
    .map(({ label, items, x, y }) => {
      const radius =
        13 + 14 * Math.sqrt(total(items) / Math.max(1, total(rows)));
      const name = label.length > 14 ? label.slice(0, 13) + "…" : label;
      return `<g><title>${esc(label + " · " + duration(total(items)))}</title><circle cx="${x}" cy="${y}" r="${radius}" fill="white" stroke="${items[0].paint}" stroke-width="2"/><text x="${x}" y="${y + 5}" font-weight="600" font-size="14">${esc(label.slice(0, 2))}</text><text x="${x}" y="${y + radius + 13}">${esc(name)}</text></g>`;
    })
    .join("");
  return `<svg viewBox="0 0 410 305" role="img" aria-label="应用切换次数" text-anchor="middle">${edges.join("")}${dots}</svg>`;
}
