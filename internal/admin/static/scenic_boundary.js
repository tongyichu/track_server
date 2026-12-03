(function () {
  'use strict';
  const $ = id => document.getElementById(id);
  const sourceLabel = {openstreetmap: 'OpenStreetMap', manual: '地图绘制', geojson: 'GeoJSON'};
  const mapColor = '#1766c2';
  const maxBytes = 384 * 1024;

  function toBoundaryGeometry(value) {
    function extract(item) {
      if (item?.type === 'FeatureCollection' && Array.isArray(item.features)) return item.features.flatMap(extract);
      if (item?.type === 'Feature') return extract(item.geometry);
      if (item?.type === 'Polygon' && Array.isArray(item.coordinates)) return [item.coordinates];
      if (item?.type === 'MultiPolygon' && Array.isArray(item.coordinates)) return item.coordinates;
      throw new Error('请选择包含 Polygon 或 MultiPolygon 的 WGS84 GeoJSON。');
    }
    const polygons = extract(value);
    if (!polygons.length) throw new Error('文件没有可预览的多边形。');
    let count = 0;
    for (const polygon of polygons) {
      if (!Array.isArray(polygon) || !polygon.length) throw new Error('文件包含空多边形。');
      for (const ring of polygon) {
        if (!Array.isArray(ring) || ring.length < 4) throw new Error('多边形轮廓至少需要三个不同的点。');
        for (const point of ring) {
          if (!Array.isArray(point) || !Number.isFinite(point[0]) || !Number.isFinite(point[1]) ||
              Math.abs(point[0]) > 180 || Math.abs(point[1]) > 90) throw new Error('坐标无效，经度应在纬度前。');
          if (++count > 8000) throw new Error('边界节点过多，请先简化轮廓。');
        }
        if (ring[0][0] !== ring.at(-1)[0] || ring[0][1] !== ring.at(-1)[1]) throw new Error('GeoJSON 轮廓没有闭合。');
      }
    }
    return polygons.length === 1 ? {type: 'Polygon', coordinates: polygons[0]} : {type: 'MultiPolygon', coordinates: polygons};
  }

  function create({api, loadMapSDK, toGCJ02, notify}) {
    let spot, saved, draft, points, map, AMap, request, mapRequest, lookup, writing, overlays = [], candidates = [];
    let importSequence = 0, conflict = false;
    const main = $('scenicBoundary');
    const content = $('scenicBoundaryContent');
    const toggle = $('toggleScenicBoundary');
    const canvas = $('scenicBoundaryMap');
    const status = $('scenicBoundaryMessage');
    const canWrite = () => spot?.status === 'active' && window.AdminAccess.can('scenic_spots', true);
    const endpoint = () => '/scenic-spots/' + encodeURIComponent(spot.id) + '/boundary';
    const hasDraft = () => Boolean(draft || points?.length);

    function renderButtons() {
      const editable = canWrite() && !!saved && !writing && !conflict;
      $('findScenicBoundary').disabled = !editable || !!lookup || !!points;
      $('findScenicBoundary').textContent = lookup ? '查找中…' : '查找边界';
      $('drawScenicBoundary').disabled = !editable || !map || !!points;
      $('importScenicBoundary').disabled = !editable || !!points;
      $('scenicBoundaryCandidates').disabled = !editable || !!points;
      $('undoScenicBoundaryPoint').hidden = !points;
      $('undoScenicBoundaryPoint').disabled = !points?.length;
      $('finishScenicBoundaryDrawing').hidden = !points;
      $('finishScenicBoundaryDrawing').disabled = (points?.length || 0) < 3;
      $('resetScenicBoundary').hidden = !draft && !points;
      $('resetScenicBoundary').disabled = !!writing;
      $('saveScenicBoundary').disabled = !editable || !draft || !!points;
      $('saveScenicBoundary').textContent = writing ? '保存中…' : '保存范围';
      canvas.classList.toggle('is-drawing', !!points);
      toggle.textContent = content.hidden ? '查看范围' : '收起范围';
      toggle.setAttribute('aria-expanded', String(!content.hidden));
      $('scenicBoundarySummary').textContent = hasDraft() ? '有未保存的边界' : !saved ? '仅用于限制园内环线' :
        saved.boundary ? '已设置 · ' + (sourceLabel[saved.boundary.source] || '园区边界') : '尚未设置';
    }

    function displayGeometry(boundary, isPreview) {
      if (!boundary) return [];
      const geometry = boundary.geometry;
      const polygons = geometry.type === 'Polygon' ? [geometry.coordinates] : geometry.coordinates;
      return polygons.map(polygon => {
        const rings = polygon.map(ring => ring.map(([lng, lat]) => {
          if (boundary.coordinate_system === 'gcj02') return [lng, lat];
          const p = toGCJ02(lat, lng, 'WGS84');
          return [p.lng, p.lat];
        }));
        return new AMap.Polygon({path: rings.length === 1 ? rings[0] : rings, bubble: true, clickable: false,
          strokeColor: isPreview ? mapColor : '#496575', strokeWeight: 2,
          fillColor: isPreview ? mapColor : '#496575', fillOpacity: isPreview ? .22 : .14});
      });
    }

    function renderMap(fit) {
      if (!map || content.hidden) return;
      if (overlays.length) map.remove(overlays);
      overlays = [];
      if (!points) {
        overlays = displayGeometry(draft || saved?.boundary, !!draft);
      } else {
        if (points.length > 1) overlays.push(new AMap.Polyline({
          path: points.length > 2 ? [...points, points[0]] : points, strokeColor: mapColor, strokeWeight: 2,
          bubble: true, clickable: false
        }));
        for (const coord of points.length <= 48 ? points : [points[0], points.at(-1)]) {
          overlays.push(new AMap.CircleMarker({center: coord, radius: 4, fillColor: mapColor, fillOpacity: 1,
            strokeColor: '#fff', strokeWeight: 1, strokeOpacity: 1, bubble: true, clickable: false}));
        }
      }
      if (overlays.length) {
        map.add(overlays);
        if (fit) map.setFitView(overlays, true, [32, 32, 32, 32], 17);
      }
    }

    function clearCandidates() {
      candidates = [];
      $('scenicBoundaryCandidates').replaceChildren();
      $('scenicBoundaryOptions').hidden = true;
    }

    function bind(next) {
      for (const controller of [request, mapRequest, lookup, writing]) controller?.abort();
      request = mapRequest = lookup = writing = null;
      map?.destroy();
      map = AMap = null;
      spot = next?.id ? next : null;
      saved = draft = points = null;
      conflict = false;
      importSequence++;
      overlays = [];
      clearCandidates();
      main.hidden = !spot;
      content.hidden = true;
      $('scenicBoundaryMapMessage').hidden = true;
      $('reloadScenicBoundary').hidden = true;
      status.textContent = '';
      renderButtons();
    }

    async function loadStored() {
      request?.abort();
      const ctl = request = new AbortController();
      const owner = spot;
      status.textContent = '正在读取园区范围…';
      $('reloadScenicBoundary').hidden = true;
      try {
        const next = await api(endpoint(), {signal: ctl.signal});
        if (ctl.signal.aborted || owner !== spot) return;
        saved = next;
        conflict = false;
        status.textContent = saved.boundary ? '当前边界只用于环线规划，不改变景点归属。' : '可查找、手绘或导入园区范围。';
        renderMap(true);
      } catch (error) {
        if (ctl.signal.aborted || owner !== spot) return;
        status.textContent = '无法读取范围，请重试。';
        $('reloadScenicBoundary').hidden = false;
      } finally {
        if (request === ctl) request = null;
        renderButtons();
      }
    }

    async function loadMap() {
      if (map) {
        map.resize();
        renderMap(false);
        return;
      }
      if (mapRequest) return;
      const ctl = mapRequest = new AbortController();
      const owner = spot;
      $('scenicBoundaryMapMessage').hidden = true;
      canvas.setAttribute('aria-busy', 'true');
      try {
        const config = await api('/scenic-spots/map-config', {signal: ctl.signal});
        if (!config.configured) throw new Error('高德地图未配置。');
        const sdk = await loadMapSDK(config);
        if (ctl.signal.aborted || owner !== spot) return;
        AMap = sdk;
        const lat = Number(spot.latitude), lng = Number(spot.longitude);
        const located = Number.isFinite(lat) && Number.isFinite(lng) && lat !== 0 && lng !== 0;
        const position = located ? toGCJ02(lat, lng, String(spot.coordinate_system || '').toUpperCase()) : {lat: 35.86, lng: 104.19};
        map = new AMap.Map(canvas, {center: [position.lng, position.lat], zoom: located ? 14 : 4, resizeEnable: true});
        map.addControl(new AMap.Scale());
        if (located) map.add(new AMap.Marker({position: [position.lng, position.lat], clickable: false}));
        map.on('click', event => {
          if (!points || !canWrite()) return;
          const point = [event.lnglat.getLng(), event.lnglat.getLat()];
          if (points.length >= 7999 || points.some(p => p[0] === point[0] && p[1] === point[1])) return;
          points.push(point);
          status.textContent = '已添加 ' + points.length + ' 个点。沿园区边界依次落点。';
          renderMap(false);
          renderButtons();
        });
        renderMap(true);
      } catch (error) {
        if (ctl.signal.aborted || owner !== spot) return;
        $('scenicBoundaryMapError').textContent = error.message || '地图暂时无法加载。';
        $('scenicBoundaryMapMessage').hidden = false;
      } finally {
        if (mapRequest === ctl) mapRequest = null;
        canvas.setAttribute('aria-busy', 'false');
        renderButtons();
      }
    }

    function showDraft(value, hint) {
      points = null;
      draft = value;
      status.textContent = hint || '待保存，确认轮廓后再保存范围。';
      renderMap(true);
      renderButtons();
    }

    async function findCandidates() {
      if (!canWrite() || !saved || lookup || writing || conflict || points) return;
      const owner = spot;
      const ctl = lookup = new AbortController();
      status.textContent = '正在查找附近的同名园区边界…';
      renderButtons();
      try {
        const result = await api(endpoint() + '/candidates', {method: 'POST', signal: ctl.signal});
        if (ctl.signal.aborted || owner !== spot) return;
        clearCandidates();
        candidates = result.items || [];
        if (!candidates.length) {
          status.textContent = '没有找到匹配的边界，可以地图绘制或导入 GeoJSON。';
          return;
        }
        const select = $('scenicBoundaryCandidates');
        select.append(new Option('选择候选以预览', ''));
        candidates.forEach((item, index) => {
          const area = Number(item.area_km2).toLocaleString(undefined, {maximumFractionDigits: 2});
          select.append(new Option(item.name + ' · ' + area + ' km² · 中心相距 ' + item.distance_m + ' 米', String(index)));
        });
        $('scenicBoundaryOptions').hidden = false;
        if (!draft && !points) {
          select.value = '0';
          showDraft(candidates[0].boundary, '已预览候选。确认是园区轮廓后再保存。');
        } else {
          status.textContent = '已找到候选，选择一条可预览。当前草稿未更改。';
        }
      } catch (error) {
        if (!ctl.signal.aborted && owner === spot) status.textContent = error.message;
      } finally {
        if (lookup === ctl) lookup = null;
        renderButtons();
      }
    }

    async function saveDraft() {
      if (!canWrite() || !draft || !saved || writing || conflict || points) return;
      lookup?.abort();
      lookup = null;
      importSequence++;
      const owner = spot;
      const ctl = writing = new AbortController();
      status.textContent = '正在保存园区范围…';
      renderButtons();
      try {
        const body = JSON.stringify({...draft, expected_version: saved.version});
        const next = await api(endpoint(), {method: 'PUT', headers: {'Content-Type': 'application/json'}, body, signal: ctl.signal});
        if (ctl.signal.aborted || owner !== spot) return;
        saved = next;
        draft = null;
        clearCandidates();
        status.textContent = '范围已保存，客户端下次读取时生效。';
        renderMap(false);
        notify('园区范围已保存', 'success');
      } catch (error) {
        if (ctl.signal.aborted || owner !== spot) return;
        conflict = error.status === 409;
        if (conflict) $('reloadScenicBoundary').hidden = false;
        status.textContent = conflict ? '范围已被更新。重新读取后再修改，当前草稿未保存。' : error.message;
      } finally {
        if (writing === ctl) writing = null;
        renderButtons();
      }
    }

    toggle.onclick = () => {
      if (!spot) return;
      content.hidden = !content.hidden;
      renderButtons();
      if (!content.hidden) {
        if (!saved && !request) loadStored();
        loadMap();
      }
    };
    $('retryScenicBoundaryMap').onclick = loadMap;
    $('reloadScenicBoundary').onclick = () => {
      if (hasDraft() && !window.confirm('重新读取会丢弃当前边界草稿，继续吗？')) return;
      draft = points = null;
      clearCandidates();
      loadStored();
    };
    $('findScenicBoundary').onclick = findCandidates;
    $('scenicBoundaryCandidates').onchange = event => {
      if (event.target.value === '' || !canWrite() || writing || points) return;
      const item = candidates[Number(event.target.value)];
      if (item) showDraft(item.boundary, '已预览候选。确认是园区轮廓后再保存。');
    };
    $('drawScenicBoundary').onclick = () => {
      if (!canWrite() || !map || writing || points || conflict) return;
      importSequence++;
      points = [];
      status.textContent = '沿园区边界依次点击，至少落三个点。';
      renderMap(false);
      renderButtons();
    };
    $('undoScenicBoundaryPoint').onclick = () => {
      points?.pop();
      status.textContent = '已添加 ' + (points?.length || 0) + ' 个点。沿园区边界依次落点。';
      renderMap(false);
      renderButtons();
    };
    $('finishScenicBoundaryDrawing').onclick = () => {
      if (!canWrite() || !points || points.length < 3) return;
      const ring = [...points, points[0]];
      clearCandidates();
      showDraft({source: 'manual', coordinate_system: 'gcj02', geometry: {type: 'Polygon', coordinates: [ring]}});
    };
    $('importScenicBoundary').onclick = () => $('scenicBoundaryFile').click();
    $('scenicBoundaryFile').onchange = async event => {
      const file = event.target.files?.[0];
      event.target.value = '';
      if (!file || !canWrite() || points || writing || conflict) return;
      const sequence = ++importSequence, owner = spot;
      try {
        if (file.size > maxBytes) throw new Error('文件过大，请先简化轮廓。');
        const text = (await file.text()).replace(/^\uFEFF/, '');
        if (owner !== spot || sequence !== importSequence || writing || points) return;
        const geometry = toBoundaryGeometry(JSON.parse(text));
        clearCandidates();
        showDraft({source: 'geojson', coordinate_system: 'wgs84', geometry}, '已预览导入的 WGS84 边界，尚未保存。');
      } catch (error) {
        if (owner === spot && sequence === importSequence) status.textContent = error instanceof SyntaxError ? 'GeoJSON 文件格式无效。' : error.message;
      }
    };
    $('resetScenicBoundary').onclick = () => {
      importSequence++;
      draft = points = null;
      clearCandidates();
      status.textContent = '已放弃当前草稿。';
      renderMap(true);
      renderButtons();
    };
    $('saveScenicBoundary').onclick = saveDraft;
    return {bind, hasDraft, isSaving: () => !!writing};
  }

  window.AdminScenicBoundary = {create};
})();
