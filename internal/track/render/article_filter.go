package render

// This script only consumes the validated category options emitted by Track.
// Keep label matching, gap handling and symbol visibility in sync with
// web/src/components/markdown/chartCrossFilter.ts.
const articleFilterScript = `
(() => {
  const groups = new Map();
  const finite = item => Number.isFinite(item?.value ?? item);
  charts.forEach((option, index) => {
    const link = option._trackFigure?.crossFilter;
    if (!link) return;
    const key = option.xAxis?.type === "category" ? "xAxis" : "yAxis";
    const labels = option[key].data || [];
    const available = new Set();
    labels.forEach((label, i) => {
      if (label.trim() && option.series?.some(s => finite(s.data[i]))) available.add(label);
    });
    if (!groups.has(link.group)) groups.set(link.group, []);
    groups.get(link.group).push({
      role: link.role, chart: instances[index], host: instances[index].getDom(),
      option, key, labels, available
    });
  });

  // Always project from the original series. Repeated labels can have different
  // positions and gaps on every target, including horizontal bar charts.
  function draw(target, selection) {
    const { host, chart, option, key, labels, available, status } = target;
    const positions = [];
    if (selection !== null) labels.forEach((label, i) => {
      if (label === selection) positions.push(i);
    });
    if (selection !== null && !available.has(selection)) {
      host.hidden = true;
      status.textContent = (positions.length ? "No readings for " : "No matching category for ") + selection + ".";
      return;
    }
    let next = option;
    if (selection !== null) {
      const subset = data => positions.map(i => data[i]);
      const axis = { ...option[key], data: subset(labels) };
      const series = option.series.map(s => {
        const line = { ...s, data: subset(s.data) };
        if (line.type === "line") {
          line.showSymbol = true;
          line.showAllSymbol = true;
          line.connectNulls = false;
          if (line.symbol === "none") line.symbol = "circle";
          if (line.symbolSize === 0) line.symbolSize = 7;
        }
        return line;
      });
      next = { ...option, [key]: axis, series };
      delete next.dataZoom;
    }
    if (host.hidden) {
      host.hidden = false;
      chart.resize();
    }
    chart.setOption(next, { notMerge: true });
  }

  for (const [group, members] of groups) {
    const sources = members.filter(m => m.role === "source");
    const targets = members.filter(m => m.role === "target");
    if (!sources.length || !targets.length) continue;
    const source = sources[0];
    const menu = document.createElement("select");
    let selected = null;
    const choose = value => {
      selected = value === selected ? null : value;
      menu.value = selected ?? "";
      for (const m of members) m.clear.disabled = selected === null;
      for (const target of targets) {
        target.status.textContent = group + " · " + (selected ?? "All categories");
        draw(target, selected);
      }
    };

    for (const m of members) {
      const controls = document.createElement("div");
      controls.className = "chart-filter";
      m.host.before(controls);
      if (sources.length > 1) {
        controls.setAttribute("role", "status");
        controls.textContent = "Multiple sources for " + group + ". Use one source chart.";
        continue;
      }
      if (m === source) {
        const label = document.createElement("label");
        label.append("Filter by " + group + " ", menu);
        menu.add(new Option("All categories", ""));
        for (const value of source.available) menu.add(new Option(value, value));
        menu.disabled = !source.available.size;
        menu.onchange = () => choose(menu.value || null);
        controls.append(label);
        source.chart.on("click", event => {
          if (event.componentType !== "series" || !finite(event.data)) return;
          const value = source.labels[event.dataIndex];
          if (source.available.has(value)) choose(value);
        });
      } else {
        m.status = document.createElement("span");
        m.status.setAttribute("role", "status");
        m.status.textContent = group + " · All categories";
        controls.append(m.status);
      }
      const clear = document.createElement("button");
      clear.type = "button";
      clear.textContent = "Clear";
      clear.setAttribute("aria-label", "Clear " + group + " filter");
      clear.disabled = true;
      clear.onclick = () => choose(null);
      m.clear = clear;
      controls.append(" ", clear);
    }
  }
})();
`
