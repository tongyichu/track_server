(function () {
  'use strict';
  const byId = id => document.getElementById(id);
  const dialog = byId('regionSubwayDialog');
  const status = byId('regionSubwayStatus');
  const content = byId('regionSubwayContent');
  const lineSelect = byId('regionSubwayLine');
  const directionSelect = byId('regionSubwayDirection');
  const canvas = byId('regionSubwayMap');
  const sourceColors = ['#2563eb', '#b54708', '#087e67', '#974b9e', '#be3455', '#396896'];
  let request;
  let grouped = new Map();
  let paths = [];

  const uniqueStations = paths => new Set(paths.flatMap(route => route.stops.map(stop => stop[0])));
  function currentPaths() {
    return grouped.get(lineSelect.value) || paths;
  }

  function draw() {
    const width = canvas.clientWidth, height = canvas.clientHeight;
    if (!width || !height || !paths.length) return;
    const density = window.devicePixelRatio || 1;
    canvas.width = Math.round(width * density);
    canvas.height = Math.round(height * density);
    const ctx = canvas.getContext('2d');
    ctx.scale(density, density);
    const selected = currentPaths();
    const visible = lineSelect.value ? [selected[Number(directionSelect.value) || 0]] : selected;
    let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
    for (const route of visible) for (const [x, y] of route.shape) {
      minX = Math.min(minX, x); maxX = Math.max(maxX, x);
      minY = Math.min(minY, y); maxY = Math.max(maxY, y);
    }
    const longitudeScale = Math.cos((minY + maxY) * Math.PI / 360);
    const zoom = Math.min((width - 30) / Math.max((maxX - minX) * longitudeScale, 0.001),
      (height - 30) / Math.max(maxY - minY, 0.001));
    const project = (x, y) => [width / 2 + (x - (minX + maxX) / 2) * zoom * longitudeScale,
      height / 2 - (y - (minY + maxY) / 2) * zoom];
    const names = [...grouped.keys()];
    for (const route of visible) {
      ctx.beginPath();
      route.shape.forEach(([x, y], index) => {
        const [px, py] = project(x, y);
        if (index === 0) ctx.moveTo(px, py);
        else ctx.lineTo(px, py);
      });
      ctx.strokeStyle = sourceColors[names.indexOf(route.name) % sourceColors.length];
      ctx.lineWidth = lineSelect.value ? 2.8 : 1.7;
      ctx.lineJoin = 'round';
      ctx.stroke();
      if (lineSelect.value) {
        ctx.fillStyle = ctx.strokeStyle;
        for (const [, x, y] of route.stops) {
          const [px, py] = project(x, y);
          ctx.beginPath();
          ctx.arc(px, py, 3, 0, 2 * Math.PI);
          ctx.fill();
        }
      }
    }
  }

  function renderStations() {
    const selected = currentPaths();
    const route = lineSelect.value && selected[Number(directionSelect.value) || 0];
    const names = route ? route.stops.map(stop => stop[0]) : [...uniqueStations(selected)].sort((a, b) => a.localeCompare(b, 'zh-CN'));
    byId('regionSubwayStationCount').textContent = route ? names.length + ' 个停靠点' : names.length + ' 个站点';
    const list = document.createDocumentFragment();
    for (const name of names) {
      const row = document.createElement('li');
      row.textContent = name;
      list.append(row);
    }
    byId('regionSubwayStops').replaceChildren(list);
    draw();
  }

  function renderDirections() {
    const selected = currentPaths();
    byId('regionSubwayDirectionField').hidden = !lineSelect.value || selected.length < 2;
    directionSelect.replaceChildren(...selected.map((route, index) => {
      const start = route.stops[0][0], end = route.stops.at(-1)[0];
      const direction = start === end ? start + ' · 经' + route.stops[1][0] : start + ' → ' + end;
      return new Option(direction, String(index));
    }));
    renderStations();
  }

  lineSelect.addEventListener('change', renderDirections);
  directionSelect.addEventListener('change', renderStations);
  new ResizeObserver(draw).observe(canvas);
  dialog.addEventListener('close', () => {
    request?.abort();
    request = null;
    paths = [];
    grouped.clear();
  });

  window.RegionSubway = {
    async open(region, name) {
      request?.abort();
      const active = new AbortController();
      request = active;
      byId('regionSubwayTitle').textContent = name + '地铁线网';
      content.hidden = true;
      status.textContent = '正在读取线网…';
      dialog.showModal();
      try {
        const response = await fetch('/admin/api/regions/subway-network?region_key=' + encodeURIComponent(region),
          { signal: active.signal });
        if (!response.ok) throw new Error('线网暂时无法读取');
        const data = await response.json();
        if (request !== active) return;
        if (!Array.isArray(data.paths) || !data.paths.length) throw new Error('线网暂无线路');
        paths = data.paths;
        grouped = new Map();
        for (const route of paths) {
          if (!grouped.has(route.name)) grouped.set(route.name, []);
          grouped.get(route.name).push(route);
        }
        lineSelect.replaceChildren(new Option('全部线路（' + grouped.size + '）', ''),
          ...[...grouped.keys()].sort((a, b) => a.localeCompare(b, 'zh-CN', { numeric: true }))
            .map(name => new Option(name, name)));
        byId('regionSubwayVersion').textContent = '数据版本 ' + AdminTime.date(data.version);
        content.hidden = false;
        status.textContent = '';
        renderDirections();
      } catch (error) {
        if (request === active && error.name !== 'AbortError') status.textContent = error.message;
      }
    }
  };
})();
