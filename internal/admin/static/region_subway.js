(function () {
  'use strict';
  const byId = id => document.getElementById(id);
  const dialog = byId('regionSubwayDialog');
  const status = byId('regionSubwayStatus');
  const content = byId('regionSubwayContent');
  const lineSelect = byId('regionSubwayLine');
  const directionSelect = byId('regionSubwayDirection');
  const mapHost = byId('regionSubwayMap');
  const mapFeedback = byId('regionSubwayMapFeedback');
  const mapStatus = byId('regionSubwayMapStatus');
  const retryMap = byId('regionSubwayMapRetry');
  const refreshButton = byId('regionSubwayRefresh');
  const colors = ['#2563eb', '#b54708', '#087e67', '#974b9e', '#be3455', '#396896'];
  let session;
  let paths = [];
  let grouped = new Map();
  let stations = [];
  let selection = null;
  let stationButtons = new Map();
  let map, amap, selectionMarker;
  let routeOverlays = [];
  let stationMarkers = [];
  let mapLoading = false;

  function selectedRoute() {
    return grouped.get(lineSelect.value)?.[Number(directionSelect.value) || 0];
  }

  function fitMap() {
    if (map && routeOverlays.length) map.setFitView(routeOverlays, true, [32, 36, 36, 36], 16);
  }

  function selectStation(station, focusMap = true) {
    if (selection) stationButtons.get(selection.key)?.setAttribute('aria-pressed', 'false');
    selection = station;
    const button = stationButtons.get(station.key);
    button?.setAttribute('aria-pressed', 'true');
    button?.scrollIntoView({ block: 'nearest', behavior: 'auto' });
    if (!map) return;
    if (!selectionMarker) {
      selectionMarker = new amap.CircleMarker({
        center: station.point, radius: 9, fillColor: '#1746bd', fillOpacity: 1,
        strokeColor: '#ffffff', strokeWeight: 3, strokeOpacity: 1, zIndex: 140
      });
      map.add(selectionMarker);
    } else {
      selectionMarker.setCenter(station.point);
    }
    if (focusMap) map.setZoomAndCenter(Math.max(map.getZoom(), 15), station.point);
  }

  function drawMap() {
    if (!map) return;
    const oldOverlays = [...routeOverlays, ...stationMarkers];
    if (selectionMarker) oldOverlays.push(selectionMarker);
    if (oldOverlays.length) map.remove(oldOverlays);
    selectionMarker = null;
    const route = selectedRoute();
    const names = [...grouped.keys()];
    routeOverlays = (route ? [route] : paths).map(path => new amap.Polyline({
      path: path.shape, strokeColor: colors[names.indexOf(path.name) % colors.length],
      strokeWeight: route ? 5 : 3, strokeOpacity: route ? 0.98 : 0.78,
      lineJoin: 'round', lineCap: 'round', zIndex: 70
    }));
    stationMarkers = stations.map(station => {
      const marker = new amap.CircleMarker({
        center: station.point, radius: route ? 4 : 3, fillColor: '#ffffff', fillOpacity: 1,
        strokeColor: '#425674', strokeWeight: 1.5, strokeOpacity: 1, zIndex: 90
      });
      marker.on('click', () => selectStation(station, false));
      return marker;
    });
    map.add([...routeOverlays, ...stationMarkers]);
    fitMap();
    if (selection) selectStation(selection, false);
  }

  function renderStations() {
    const route = selectedRoute();
    const stops = route?.stops || [...new Map(paths.flatMap(path => path.stops).map(stop => [stop[0], stop])).values()]
      .sort((a, b) => a[0].localeCompare(b[0], 'zh-CN'));
    stations = stops.map(([name, lng, lat], index) => ({ key: index, name, point: [lng, lat] }));
    selection = null;
    byId('regionSubwayStationCount').textContent = stations.length + (route ? ' 个停靠点' : ' 个站点');
    stationButtons = new Map();
    const list = document.createDocumentFragment();
    for (const station of stations) {
      const row = document.createElement('li');
      const button = document.createElement('button');
      button.type = 'button';
      button.textContent = station.name;
      button.setAttribute('aria-pressed', 'false');
      button.addEventListener('click', () => selectStation(station));
      stationButtons.set(station.key, button);
      row.append(button);
      list.append(row);
    }
    byId('regionSubwayStops').replaceChildren(list);
    drawMap();
  }

  function renderDirections(relation) {
    const alternatives = grouped.get(lineSelect.value) || [];
    byId('regionSubwayDirectionField').hidden = alternatives.length < 2;
    directionSelect.replaceChildren(...alternatives.map((route, index) => {
      const start = route.stops[0][0], end = route.stops.at(-1)[0];
      return new Option(start === end ? start + ' · 经' + route.stops[1][0] : start + ' → ' + end, String(index));
    }));
    const selectedIndex = relation ? alternatives.findIndex(route => route.relation === relation) : -1;
    if (selectedIndex >= 0) directionSelect.value = String(selectedIndex);
    renderStations();
  }

  async function loadMap(active) {
    if (map || mapLoading || session !== active) return;
    mapLoading = true;
    mapFeedback.hidden = false;
    retryMap.hidden = true;
    mapStatus.textContent = '正在加载地图…';
    try {
      const response = await fetch('/admin/api/regions/map-config', { signal: active.controller.signal });
      if (!response.ok) throw new Error('地图配置读取失败');
      const { data } = await response.json();
      if (!data?.configured) throw new Error('高德地图服务未配置');
      const sdk = await AdminTrackMapPreview.loadAMapSDK(data);
      if (session !== active || !dialog.open) return;
      amap = sdk;
      map = new amap.Map(mapHost, {
        center: paths[0].shape[0], zoom: 11, resizeEnable: true,
        dragEnable: true, zoomEnable: true, scrollWheel: true, touchZoom: true
      });
      if (amap.Scale) map.addControl(new amap.Scale());
      drawMap();
      byId('regionSubwayMapControls').hidden = false;
      mapFeedback.hidden = true;
    } catch (error) {
      if (session !== active || error.name === 'AbortError') return;
      map?.destroy();
      map = null;
      mapHost.replaceChildren();
      mapStatus.textContent = error.message || '地图暂时无法加载';
      retryMap.hidden = false;
    } finally {
      if (session === active) mapLoading = false;
    }
  }

  async function loadNetwork(active) {
    const response = await fetch('/admin/api/regions/subway-network?coordinate_system=GCJ02&region_key=' +
      encodeURIComponent(active.region), { signal: active.controller.signal });
    if (!response.ok) throw new Error('线网暂时无法读取');
    const data = await response.json();
    if (session !== active || !dialog.open) return;
    if (!Array.isArray(data.paths) || !data.paths.length) throw new Error('线网暂无线路');
    const savedLine = lineSelect.value, savedRelation = selectedRoute()?.relation;
    paths = data.paths;
    grouped = new Map();
    for (const route of paths) {
      if (!grouped.has(route.name)) grouped.set(route.name, []);
      grouped.get(route.name).push(route);
    }
    lineSelect.replaceChildren(new Option('全部线路（' + grouped.size + '）', ''),
      ...[...grouped.keys()].sort((a, b) => a.localeCompare(b, 'zh-CN', { numeric: true }))
        .map(name => new Option(name, name)));
    if (grouped.has(savedLine)) lineSelect.value = savedLine;
    byId('regionSubwayVersion').textContent = '数据版本 ' + AdminTime.date(data.version);
    content.hidden = false;
    renderDirections(savedRelation);
  }

  lineSelect.addEventListener('change', () => renderDirections());
  directionSelect.addEventListener('change', renderStations);
  byId('regionSubwayZoomIn').addEventListener('click', () => map?.zoomIn());
  byId('regionSubwayZoomOut').addEventListener('click', () => map?.zoomOut());
  byId('regionSubwayFit').addEventListener('click', fitMap);
  retryMap.addEventListener('click', () => { if (session) loadMap(session); });

  refreshButton.addEventListener('click', async () => {
    const active = session;
    if (!active || refreshButton.disabled) return;
    refreshButton.disabled = true;
    status.classList.remove('text-danger');
    status.textContent = '正在检查最新线路和站点…';
    let updated = false;
    try {
      const response = await fetch('/admin/api/regions/subway-network/' + encodeURIComponent(active.region) + '/refresh',
        { method: 'POST', signal: active.controller.signal });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error || '更新失败，已保留当前版本');
      if (session !== active) return;
      updated = result.data.changed;
      await loadNetwork(active);
      if (session !== active) return;
      status.textContent = updated ? '线网已更新 · 新增 ' + result.data.added_lines +
        ' 条线路、' + result.data.added_stations + ' 个站点' : '来源暂无更新';
    } catch (error) {
      if (session !== active || error.name === 'AbortError') return;
      status.textContent = updated ? '线网已更新，重新打开弹窗可查看新数据' : error.message;
      status.classList.add('text-danger');
    } finally {
      if (session === active) refreshButton.disabled = false;
    }
  });

  dialog.addEventListener('close', () => {
    session?.controller.abort();
    session = null;
    map?.destroy();
    map = amap = selectionMarker = null;
    routeOverlays = stationMarkers = [];
    mapLoading = false;
    paths = stations = [];
    grouped.clear();
    stationButtons.clear();
    byId('regionSubwayStops').replaceChildren();
    lineSelect.replaceChildren();
    mapHost.replaceChildren();
  });

  window.RegionSubway = {
    async open(region, name) {
      if (dialog.open) return;
      const active = { region, controller: new AbortController() };
      session = active;
      byId('regionSubwayTitle').textContent = name + '地铁线网';
      content.hidden = true;
      byId('regionSubwayMapControls').hidden = true;
      refreshButton.hidden = !window.AdminAccess?.can('regions', true);
      refreshButton.disabled = true;
      status.classList.remove('text-danger');
      status.textContent = '正在读取线网…';
      dialog.showModal();
      try {
        await loadNetwork(active);
        if (session !== active) return;
        status.textContent = '';
        refreshButton.disabled = false;
        loadMap(active);
      } catch (error) {
        if (session !== active || error.name === 'AbortError') return;
        status.textContent = error.message;
        status.classList.add('text-danger');
      }
    }
  };
})();
