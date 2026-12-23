(function () {
  'use strict';

  function trackAssets(trackID, track, signal, canClearPreviews, onSaved) {
    const section = document.createElement('section');
    section.className = 'admin-track-assets';
    section.setAttribute('aria-label', '预览与文件');
    const header = document.createElement('div');
    header.className = 'admin-track-assets-heading';
    const fileRow = document.createElement('div');
    fileRow.className = 'admin-track-file';
    const assetURL = asset => '/admin/api/tracks/' + encodeURIComponent(trackID) + '/assets/' + asset;
    const label = document.createElement('strong');
    label.textContent = '原始轨迹文件';
    if (String(track.raw_track_url || '').trim()) {
      const download = document.createElement('a');
      download.className = 'btn btn-sm btn-outline-primary admin-track-download';
      download.href = assetURL('raw');
      download.download = '';
      download.title = '下载原始轨迹文件';
      download.setAttribute('aria-label', '下载原始轨迹文件');
      download.innerHTML = '<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3v12m-5-5 5 5 5-5M5 16v4h14v-4"/></svg>下载';
      const info = document.createElement('div'); info.className = 'admin-track-file-info';
      const metadata = document.createElement('span'); metadata.className = 'text-secondary'; metadata.setAttribute('role', 'status');
      const retry = document.createElement('button'); retry.type = 'button'; retry.className = 'btn btn-sm btn-link'; retry.textContent = '重试'; retry.hidden = true;
      info.append(label, metadata, retry); fileRow.append(info, download);
      let loading = false;
      section.loadMetadata = async function () {
        if (loading || signal.aborted) return;
        loading = true; retry.hidden = true; metadata.textContent = '正在读取文件信息…';
        const controller = new AbortController(), cancel = () => controller.abort();
        signal.addEventListener('abort', cancel, { once: true });
        const timer = setTimeout(cancel, 25000);
        try {
          const response = await fetch(assetURL('raw') + '?metadata=1', { signal: controller.signal });
          const result = await response.json();
          if (!response.ok) throw new Error('文件信息读取失败');
          const data = result.data || {}, bytes = data.file_size;
          if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) throw new Error('文件大小无效');
          const units = ['B', 'KB', 'MB', 'GB']; let size = bytes, unit = 0;
          while (size >= 1024 && unit < units.length - 1) { size /= 1024; unit++; }
          if (!signal.aborted) metadata.textContent = (data.file_type || '未知类型') + ' · ' + size.toLocaleString('zh-CN', { maximumFractionDigits: unit ? 2 : 0 }) + ' ' + units[unit];
        } catch (_) {
          if (!signal.aborted) { metadata.textContent = '文件信息读取失败'; retry.hidden = false; }
        } finally { clearTimeout(timer); signal.removeEventListener('abort', cancel); loading = false; }
      };
      retry.addEventListener('click', section.loadMetadata);
    } else {
      const missing = document.createElement('span');
      missing.className = 'text-secondary';
      missing.textContent = '缺失';
      fileRow.append(label, missing);
    }
    const grid = document.createElement('div');
    grid.className = 'admin-track-preview-grid';
    let previews = track.preview_images || {};
    const slots = [
      ['square_day_url', '日间方图'],
      ['square_night_url', '夜间方图'],
      ['landscape_day_url', '日间横图'],
      ['landscape_night_url', '夜间横图']
    ];
    const availability = document.createElement('div');
    availability.className = 'admin-track-preview-status';
    const hasPreview = key => Boolean(String(previews[key] || '').trim());
    function renderAvailability() {
      const missing = slots.filter(([key]) => !hasPreview(key)).map(([, name]) => name);
      availability.textContent = '预览图 ' + (slots.length - missing.length) + '/' + slots.length;
      if (missing.length) {
        const note = document.createElement('span');
        note.textContent = '缺少' + missing.join('、');
        availability.appendChild(note);
      }
    }
    renderAvailability();
    const figure = document.createElement('figure');
    figure.className = 'admin-track-preview-square';
    const stage = document.createElement('div');
    stage.className = 'admin-track-preview-image';
    stage.title = '日间方图';
    if (hasPreview('square_day_url')) {
      const image = document.createElement('img');
      image.src = assetURL('square_day');
      image.alt = '1:1 日间预览图';
      image.loading = 'lazy';
      image.tabIndex = 0;
      image.setAttribute('role', 'button');
      image.addEventListener('keydown', function (event) {
        if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); image.click(); }
      });
      image.addEventListener('error', function () {
        if (signal.aborted || !stage.contains(image)) return;
        const error = document.createElement('span');
        error.textContent = '加载失败';
        const retry = document.createElement('button');
        retry.type = 'button'; retry.className = 'btn btn-sm btn-outline-secondary'; retry.textContent = '重试';
        retry.addEventListener('click', function () { stage.replaceChildren(image); image.src = assetURL('square_day'); });
        stage.replaceChildren(error, retry);
      });
      stage.appendChild(image);
    } else {
      stage.textContent = '无';
    }
    if (canClearPreviews && slots.some(([key]) => hasPreview(key))) {
      const dropdown = document.createElement('div'); dropdown.className = 'dropdown';
      const more = document.createElement('button');
      more.type = 'button'; more.className = 'btn btn-sm btn-ghost-secondary dropdown-toggle';
      more.textContent = '更多'; more.dataset.adminMenu = '';
      more.setAttribute('aria-label', '预览图更多操作');
      more.setAttribute('aria-expanded', 'false');
      const menu = document.createElement('div'); menu.className = 'dropdown-menu dropdown-menu-end';
      const button = document.createElement('button');
      const clearLabel = '清空四种预览图';
      button.type = 'button'; button.className = 'dropdown-item text-danger'; button.textContent = clearLabel;
      menu.append(button); dropdown.append(more, menu); header.append(dropdown);
      const disposeMenu = () => AdminComponents.Dropdown.getInstance(more)?.dispose();
      signal.addEventListener('abort', disposeMenu, {once:true});
      button.addEventListener('click', async function () {
        if (button.disabled || signal.aborted) return;
        button.disabled = true;
        button.textContent = '清除中…';
        try {
          const response = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID) + '/previews', { method: 'DELETE', signal });
          const result = await response.json();
          if (signal.aborted) return;
          if (!response.ok) throw new Error(result.error || '预览图删除失败');
          if (result.code !== 0 || result.data?.affected_count !== 1) throw new Error('删除结果未确认，请重新打开详情核实');
        } catch (error) {
          if (!signal.aborted) {
            window.AdminUI.alert(error instanceof TypeError ? '删除结果未确认，请重新打开详情核实' : error.message, 'danger');
            button.disabled = false;
            button.textContent = clearLabel;
          }
          return;
        }
        previews = track.preview_images = {};
        renderAvailability();
        stage.textContent = '暂无预览图';
        disposeMenu();
        dropdown.remove();
        signal.removeEventListener('abort', disposeMenu);
        window.AdminUI.alert('预览图已清空', 'success');
        if (typeof onSaved === 'function') {
          try { await onSaved(); }
          catch (_) { if (!signal.aborted) window.AdminUI.alert('预览图已删除，列表刷新失败', 'warning'); }
        }
      });
    }
    figure.append(stage);
    grid.append(figure, availability);
    section.append(grid, fileRow, header);
    return section;
  }

  function trackOwner(track, payload) {
    const row = document.createElement('div'); row.className = 'admin-track-owner';
    const name = document.createElement('span');
    name.className = 'admin-track-owner-name';
    name.textContent = (payload.user_name || '').trim() || '未知用户';
    name.title = '上传用户：' + name.textContent;
    const avatar = document.createElement('span'); avatar.className = 'admin-track-avatar';
    avatar.setAttribute('aria-hidden', 'true');
    avatar.textContent = Array.from(name.textContent)[0];
    const url = payload.avatar_url || '';
    if (url.startsWith('/admin/api/static/avatars/') || url.startsWith('/admin/api/static/default_avatars/')) {
      const image = document.createElement('img');
      image.alt = ''; image.dataset.noPreview = 'true'; image.decoding = 'async';
      image.addEventListener('error', () => image.remove(), { once: true });
      image.src = url;
      avatar.appendChild(image);
    }
    const time = document.createElement('span');
    const end = AdminTime.date(track.start_time) === AdminTime.date(track.end_time)
      ? AdminTime.time(track.end_time) : AdminTime.dateTime(track.end_time);
    time.textContent = AdminTime.dateTime(track.start_time) + ' — ' + end;
    time.title = '运动时间（北京时间）';
    row.append(avatar, name, time);
    return row;
  }

  function trackMetrics(track) {
    const section = document.createElement('section'); section.className = 'admin-track-metrics';
    section.setAttribute('aria-label', '轨迹数据');
    const list = document.createElement('dl');
    const number = value => value == null || !Number.isFinite(Number(value)) ? '—'
      : Number(value).toLocaleString('zh-CN', { maximumFractionDigits: 2 });
    const seconds = Math.floor(track.duration);
    const duration = track.duration != null && Number.isFinite(seconds) && seconds >= 0
      ? [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60].map(n => String(n).padStart(2, '0')).join(':') : '—';
    [
      ['距离', number(track.distance == null ? null : track.distance / 1000), '公里'],
      ['时长', duration, ''],
      ['爬升', number(track.elevation_gain), '米']
    ].forEach(([label, value, unit]) => {
      const group = document.createElement('div');
      const term = document.createElement('dt'); term.textContent = label;
      const detail = document.createElement('dd'); detail.textContent = value;
      if (unit && value !== '—') {
        const suffix = document.createElement('small'); suffix.textContent = unit;
        detail.appendChild(suffix);
      }
      group.append(term, detail); list.appendChild(group);
    });
    const secondary = document.createElement('div');
    const speed = number(track.avg_speed_kmh), calories = number(track.calories_burned);
    for (const text of ['均速 ' + speed + (speed === '—' ? '' : ' 公里/小时'),
      '热量 ' + calories + (calories === '—' ? '' : ' 千卡')]) {
      const item = document.createElement('span'); item.textContent = text;
      secondary.appendChild(item);
    }
    section.append(list, secondary); return section;
  }

  async function openTrackEditor(trackID, options) {
    options = options || {};
    if (!trackID) return false;
    if (!window.AdminAccess.can('tracks', false)) { window.AdminUI.alert('没有轨迹管理的查看权限', 'warning'); return false; }
    const readOnly = !window.AdminAccess.can('tracks', true);
    let track = null, isDeleted = false, saved = null;
    let savedFields, adopted = null;
    const changed = values => savedFields && Array.from(values).some(([key, value]) => savedFields.get(key) !== value);
    async function saveTrack(values, signal) {
      // Adopted suggestions must keep the dedicated version check and AI adoption record.
      let savedDescription = false;
      if (adopted && values.description.trim() && values.description !== savedFields.get('description')) {
        const response = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID) + '/description', {
          method: 'PUT', headers: { 'Content-Type': 'application/json' }, signal,
          body: JSON.stringify({ description: values.description, ...adopted })
        }).catch(() => { throw new Error('说明保存结果未确认，请重新打开轨迹核实'); });
        const result = await response.json().catch(() => null);
        if (!result) throw new Error('说明保存结果未确认，请重新打开轨迹核实');
        if (!response.ok) throw new Error(result.error || '路线说明保存失败');
        if (!result.data?.saved) throw new Error('说明保存结果未确认，请重新打开轨迹核实');
        track.description = result.data.description;
        savedFields.set('description', values.description);
        adopted = null;
        savedDescription = true;
        if (!changed(Object.entries(values)) && !options.sourceFeedbackID) { saved = result; return; }
      }
      try {
        await saveFields(values, signal);
      } catch (error) {
        if (!savedDescription) throw error;
        try { await options.onSaved?.(); }
        catch (_) { throw new Error('说明已保存，其他修改未确认，列表刷新失败。'); }
        throw new Error('路线说明已保存，其他修改未确认：' + error.message);
      }
    }
    async function saveFields(values, signal) {
      const body = {
        source_feedback_id: options.sourceFeedbackID || undefined,
        session_id: values.session_id, title: values.title, city_code: values.city_code,
        shape_label: values.shape_label !== (track.shape_label || '') ? values.shape_label : undefined,
        locate_addr: values.locate_addr, track_type: values.track_type,
        coordinate_system: values.coordinate_system,
        description: values.description !== savedFields.get('description') ? values.description : undefined,
        status: Number(values.status)
      };
      const response = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID), {
        method: 'PUT', signal, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body)
      });
      const result = await response.json().catch(() => null);
      if (!response.ok) throw new Error(result?.error || '保存失败：HTTP ' + response.status);
      if (!result) throw new Error('保存结果未确认，请重新打开轨迹核对。');
      saved = result;
    }
    const values = await window.AdminUI.form({
      title: '轨迹详情', sheet: true,
      wide: true, className: 'admin-track-editor', waitForHidden: true,
      load: async function (signal, opened) {
        const trackResponse = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID), { signal: signal });
        if (!trackResponse.ok) throw new Error(trackResponse.status === 404 ? '该轨迹已删除或不存在' : '读取轨迹详情失败: ' + trackResponse.status);
        // Fetch during entry, but keep map setup and form layout off the animation frames.
        const trackPayload = ((await trackResponse.json()).data) || {};
        await opened;
        if (signal.aborted) throw new DOMException('Aborted', 'AbortError');
        track = trackPayload.track || trackPayload;
        const cities = Array.isArray(options.cities) ? options.cities.slice() : [];
        const cityNames = Object.create(null);
        cities.forEach(city => { cityNames[city.code] = city.name; });
        if (track.city_code && !cityNames[track.city_code]) cities.push({ code: track.city_code, name: trackPayload.city_name || '未知城市 (' + track.city_code + ')' });
        const cityFields = [{ value: '', label: '未设置' }].concat(cities.map(city => ({ value: city.code, label: city.name })));
        const typeNames = { hiking: '徒步', running: '跑步', climbing: '爬山', riding: '骑行', driving: '自驾' };
        const typeFields = Object.keys(typeNames).map(value => ({ value, label: typeNames[value] }));
        if (track.track_type && !typeNames[track.track_type]) typeFields.push({ value: track.track_type, label: track.track_type });
        const coordinateFields = [{ value: '', label: '未设置' }, { value: 'WGS84', label: 'WGS84' }, { value: 'GCJ02', label: 'GCJ02' }, { value: 'BD09', label: 'BD09' }];
        if (track.coordinate_system && !coordinateFields.some(item => item.value === track.coordinate_system)) coordinateFields.push({ value: track.coordinate_system, label: '历史值（' + track.coordinate_system + '）' });
        isDeleted = track.status === 0;
        let labelBadges = null, placeCandidates = null, mapPreview = null;
        let detailLayout, detailContent, shapeFields, patternPicker, patternValue, patternAdd, patternActions;
        let editorForm;
        const hasUnsavedChanges = () => !readOnly && !isDeleted && editorForm && changed(new FormData(editorForm));
        function renderLabelBadges() {
          if (!labelBadges) return;
          labelBadges.replaceChildren();
          (track.labels || []).filter(label => label.value !== false && !['sport', 'shape', 'scenic_spot'].includes(label.type)).forEach(label => {
            const badge = document.createElement('span'); badge.className = 'badge bg-secondary-lt';
            badge.textContent = label.name || label.type; labelBadges.appendChild(badge);
          });
          labelBadges.hidden = !labelBadges.childElementCount;
        }
        function updateScenicSpot(data) {
          if (signal.aborted) return;
          track.primary_scenic_spot = data.primary_scenic_spot || null;
          trackPayload.scenic_spot_id = data.scenic_spot_id;
          const labels = (track.labels || []).filter(label => label.type !== 'scenic_spot');
          const scenic = (data.labels || []).filter(label => label.type === 'scenic_spot');
          const shapeIndex = labels.findIndex(label => label.type === 'shape');
          labels.splice(shapeIndex < 0 ? labels.length : shapeIndex, 0, ...scenic);
          track.labels = labels;
          renderLabelBadges();
          if (placeCandidates) placeCandidates.setPrimarySpot(track.primary_scenic_spot, data.scenic_spot_id, data.place_recognition_status);
          if (mapPreview) mapPreview.setScenicSpot(track.primary_scenic_spot, data.scenic_spot_id);
        }
        async function refreshScenicSpot() {
          const response = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID), { signal: signal });
          const result = await response.json();
          if (!response.ok) throw new Error(result.error || '景点标签刷新失败');
          const data = result.data;
          updateScenicSpot({ primary_scenic_spot: data.track.primary_scenic_spot, labels: data.track.labels, scenic_spot_id: data.scenic_spot_id, place_recognition_status: data.place_recognition_status });
        }
        async function notifyScenicSpotChanged() {
          if (!signal.aborted && typeof options.onSaved === 'function') await options.onSaved();
        }
        const photoPanel = isDeleted || track.is_running ? null : AdminTrackPhotos.create(trackID, signal, photos => mapPreview?.setPhotos(photos));
        if (photoPanel) {
          photoPanel.onLocate = photo => mapPreview?.locatePhoto(photo);
          photoPanel.onReviewed = options.onPhotoReviewed;
        }
        const sport = (track.labels || []).find(label => label.type === 'sport');
        mapPreview = window.AdminTrackMapPreview ? window.AdminTrackMapPreview.create(trackPayload.geo, {
          trackID: trackID, coordinateSystem: track.coordinate_system, signal,
          strokeColor: sport?.theme_color, strokeColorDark: sport?.theme_color_dark, photoPanel,
          scenicSpotID: trackPayload.scenic_spot_id, primaryScenicSpot: track.primary_scenic_spot,
          canAssignScenicSpot: !readOnly && !isDeleted && window.AdminAccess.can('scenic_spots', true) && typeof trackPayload.scenic_spot_id === 'string',
          onScenicSpotAssigned: async function (data) { updateScenicSpot(data); await notifyScenicSpotChanged(); },
          onScenicSpotRefresh: refreshScenicSpot,
          onNearbyResults: function (state) { if (placeCandidates) placeCandidates.showNearby(state); }
        }) : null;
        const assets = trackAssets(trackID, track, signal, !readOnly && !isDeleted, options.onSaved);
        function setupRouteDescription(view) {
          const input = view.form.elements.description;
          input.rows = 2;
          const oldGroup = input.parentNode;
          const group = document.createElement('div'); group.className = oldGroup.className + ' admin-track-description';
          oldGroup.replaceWith(group);
          input.setAttribute('aria-label', '路线说明');
          const heading = document.createElement('div'); heading.className = 'admin-track-description-heading';
          const title = document.createElement('h3'); title.textContent = '路线说明'; heading.appendChild(title);
          const hint = document.createElement('p'); hint.className = 'text-secondary mb-0 mt-1';
          hint.setAttribute('role', 'status'); hint.setAttribute('aria-live', 'polite');
          group.append(heading, input, hint);
          if (readOnly || isDeleted) return;
          const button = document.createElement('button'); button.type = 'button'; button.className = 'btn btn-sm btn-link';
          button.title = '联网生成路线说明'; heading.appendChild(button);
          const candidateArea = document.createElement('section'); candidateArea.className = 'admin-track-description-candidate'; candidateArea.hidden = true;
          const candidateTitle = document.createElement('strong'); candidateTitle.textContent = 'AI 建议说明';
          const candidateInput = document.createElement('textarea'); candidateInput.className = 'form-control'; candidateInput.rows = 3; candidateInput.maxLength = 4000;
          candidateInput.setAttribute('aria-label', 'AI 建议说明');
          const sources = document.createElement('div'); sources.className = 'admin-track-description-sources';
          const actions = document.createElement('div'); actions.className = 'admin-track-description-actions';
          const apply = document.createElement('button'); apply.type = 'button'; apply.className = 'btn btn-sm btn-primary';
          apply.textContent = '代入说明';
          const note = document.createElement('span'); note.className = 'text-secondary'; note.textContent = '代入后，点击底部保存修改。';
          actions.append(apply, note); candidateArea.append(candidateTitle, candidateInput, sources, actions); group.appendChild(candidateArea);
          let revision = 0, candidateVersion = '', candidateTaskID = '', generating = false;
          view.form.addEventListener('input', function () { revision++; });
          view.form.addEventListener('change', function () { revision++; });
          function updateButtons() {
            button.disabled = generating;
            button.textContent = generating ? '正在生成…' : 'AI 生成';
            apply.disabled = generating || !candidateVersion || !candidateInput.value.trim();
          }
          candidateInput.addEventListener('input', updateButtons);
          button.addEventListener('click', async function (event) {
            event.preventDefault();
            if (generating || view.signal.aborted) return;
            const originalRevision = revision;
            const originalSpot = trackPayload.scenic_spot_id;
            const originalForm = new URLSearchParams(new FormData(view.form)).toString();
            generating = true; updateButtons(); hint.textContent = '正在检索地点背景并结合轨迹资料生成建议…';
            try {
              const response = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID) + '/description/generate', { method: 'POST', signal: view.signal });
              const result = await response.json();
              if (!response.ok) throw new Error(result.error || 'AI 联网填写失败');
              if (view.signal.aborted || !group.isConnected) return;
              if (revision !== originalRevision || trackPayload.scenic_spot_id !== originalSpot || new URLSearchParams(new FormData(view.form)).toString() !== originalForm) {
                hint.textContent = '生成期间资料有修改，本次建议未覆盖草稿。请保存资料后重新生成。';
                return;
              }
              const data = result.data || {};
              if (!String(data.description || '').trim() || !data.source_version) throw new Error('AI 未返回有效建议，原说明已保留');
              candidateInput.value = data.description; candidateVersion = data.source_version; candidateTaskID = data.task_id || '';
              candidateArea.hidden = false; sources.replaceChildren();
              hint.textContent = '';
              const sourceList = Array.isArray(data.sources) ? data.sources : [];
              if (sourceList.length) {
                const caption = document.createElement('span'); caption.textContent = '检索参考来源：'; sources.appendChild(caption);
                sourceList.forEach(function (source) {
                  let url;
                  try { url = new URL(source.url); } catch (_) { return; }
                  if (!['https:', 'http:'].includes(url.protocol) || url.username || url.password) return;
                  const link = document.createElement('a'); link.href = url.href; link.target = '_blank'; link.rel = 'noopener noreferrer';
                  link.textContent = source.title || url.hostname; sources.appendChild(link);
                });
              }
            } catch (error) {
              if (!view.signal.aborted && error.name !== 'AbortError') hint.textContent = error.message || 'AI 联网填写失败，原说明已保留';
            } finally {
              generating = false;
              if (!view.signal.aborted) updateButtons();
            }
          });
          apply.addEventListener('click', () => {
            if (generating || !candidateVersion || !candidateInput.value.trim() || view.signal.aborted) return;
            input.value = candidateInput.value.trim();
            adopted = { source_version: candidateVersion, task_id: candidateTaskID };
            input.dispatchEvent(new Event('input', { bubbles: true }));
            candidateArea.hidden = true;
            hint.textContent = '已代入，保存修改后生效。';
            input.focus();
          });
          updateButtons();
        }
        return {
          title: '轨迹详情', hasUnsavedChanges,
          readOnly: readOnly,
          onReady: function (view) {
            const header = view.root.querySelector('.modal-title');
            const recordID = document.createElement('span');
            recordID.className = 'admin-track-record-id';
            recordID.textContent = trackID;
            header.append(recordID, labelBadges);
            view.root.setAttribute('aria-label', '轨迹详情 ' + trackID);
            if (isDeleted) view.root.querySelector('.modal-footer [type=submit]')?.classList.replace('btn-primary', 'btn-danger');
            view.form.prepend(detailLayout);
            const editable = !readOnly && !isDeleted;
            if (isDeleted) view.form.querySelectorAll('input, select, textarea').forEach(field => { field.disabled = true; });
            const pattern = view.form.elements.shape_label, patternGroup = pattern.parentNode;
            patternAdd.hidden = !editable;
            pattern.setAttribute('aria-label', '图案标签'); pattern.readOnly = !editable; patternGroup.classList.add('admin-track-pattern-input');
            Array.from(patternGroup.childNodes).forEach(node => { if (node.nodeType === Node.TEXT_NODE) node.remove(); });
            const renderPattern = () => {
              const statuses = { waiting: '等待识别', running: '识别中', not_found: '未识别' };
              const value = pattern.value.trim();
              patternValue.textContent = value || statuses[trackPayload.label_generation?.shape_recognition_status] || '未设置';
              patternValue.title = patternValue.textContent;
              patternValue.classList.toggle('is-empty', !value);
            };
            pattern.addEventListener('input', renderPattern); pattern.addEventListener('change', renderPattern); renderPattern();
            pattern.addEventListener('keydown', event => {
              if (event.key === 'Enter' && !event.isComposing) { event.preventDefault(); patternPicker.open = false; patternPicker.querySelector('summary').focus(); }
            });
            if (editable) {
              const done = document.createElement('button'); done.type = 'button'; done.className = 'btn btn-sm btn-outline-primary'; done.textContent = '确定'; done.dataset.adminWrite = 'tracks';
              done.addEventListener('click', () => { patternPicker.open = false; patternPicker.querySelector('summary').focus(); });
              const clear = document.createElement('button'); clear.type = 'button'; clear.className = 'btn btn-sm btn-outline-secondary'; clear.textContent = '清除'; clear.dataset.adminWrite = 'tracks';
              clear.addEventListener('click', () => { pattern.value = ''; pattern.dispatchEvent(new Event('input', { bubbles: true })); pattern.dispatchEvent(new Event('change', { bubbles: true })); patternPicker.open = false; patternPicker.querySelector('summary').focus(); });
              const note = document.createElement('span'); note.className = 'text-secondary'; note.textContent = '保存后生效';
              patternActions.append(done, clear, note);
            }
            shapeFields.prepend(patternGroup);
            patternPicker.addEventListener('toggle', () => { if (patternPicker.open && editable) pattern.focus(); });
            view.form.addEventListener('toggle', event => {
              const picker = event.target;
              if (!picker.matches('.admin-track-label-picker') || !picker.open) return;
              view.form.querySelectorAll('.admin-track-label-picker[open]').forEach(other => { if (other !== picker) other.open = false; });
            }, true);
            view.form.addEventListener('keydown', event => {
              const picker = event.target.closest('.admin-track-label-picker[open]');
              if (event.key === 'Escape' && picker) { event.preventDefault(); event.stopPropagation(); picker.open = false; picker.querySelector('summary').focus(); }
            }, true);
            document.addEventListener('pointerdown', event => {
              view.form.querySelectorAll('.admin-track-label-picker[open]').forEach(picker => { if (!picker.contains(event.target)) picker.open = false; });
            }, { signal: view.signal });
            if (mapPreview) mapPreview.setCoordinateControl(view.form.elements.coordinate_system.parentNode);
            const fields = document.createElement('div'); fields.className = 'admin-track-basic-fields';
            for (const name of ['title', 'track_type', 'status', 'city_code', 'locate_addr']) {
              const group = view.form.elements[name].parentNode;
              if (name === 'title') group.classList.add('admin-track-field-wide');
              fields.appendChild(group);
            }
            detailContent.prepend(fields);
            setupRouteDescription(view);
            detailContent.appendChild(view.form.elements.description.parentNode);
            if (photoPanel) {
              view.form.appendChild(photoPanel.section);
              photoPanel.load();
            }
            const extras = document.createElement('div'); extras.className = 'admin-track-extras';
            extras.append(assets, view.form.elements.session_id.parentNode);
            view.form.appendChild(extras);
            editorForm = view.form;
            savedFields = new Map(new FormData(editorForm));
            assets.loadMetadata?.();
            if (Array.isArray(options.cities)) return;
            const select = view.form.elements.city_code;
            const hint = document.createElement('span'); hint.className = 'text-secondary d-block mt-1';
            select.parentNode.appendChild(hint);
            async function loadCities() {
              hint.replaceChildren(); hint.textContent = '正在加载城市选项…';
              try {
                const response = await fetch('/admin/api/cities', { signal: view.signal });
                if (!response.ok) throw new Error('城市选项加载失败');
                const items = ((await response.json()).data) || [];
                if (view.signal.aborted) return;
                const selected = select.value;
                items.forEach(city => { cityNames[city.code] = city.name; });
                if (selected && !items.some(city => city.code === selected)) items.push({ code: selected, name: cityNames[selected] || trackPayload.city_name || selected });
                select.replaceChildren(new Option('未设置', ''));
                items.forEach(city => select.add(new Option(city.name, city.code)));
                select.value = selected; hint.remove();
              } catch (error) {
                if (view.signal.aborted) return;
                hint.textContent = '城市选项加载失败，当前城市已保留。';
                const retry = document.createElement('button'); retry.type = 'button'; retry.className = 'btn btn-sm btn-link'; retry.textContent = '重试';
                retry.addEventListener('click', loadCities); hint.appendChild(retry);
              }
            }
            loadCities();
          },
          onClosed: function () { if (mapPreview) mapPreview.dispose(); if (placeCandidates) placeCandidates.dispose(); },
          waitForHidden: true,
          confirmText: isDeleted ? '彻底删除' : '保存修改',
          onSubmit: readOnly || isDeleted ? null : saveTrack,
          cancelText: isDeleted ? '恢复' : '下架轨迹',
          cancelDanger: !readOnly && !isDeleted,
          onCancel: readOnly ? null : isDeleted ? async function () {
            const confirmed = await window.AdminUI.confirm({ title: '恢复轨迹', message: '确认恢复轨迹 ' + trackID + '？恢复后状态为公开，并会重新排队地图索引；删除时清理的收藏与路线组成员关系不会恢复。', confirmText: '恢复轨迹' });
            if (!confirmed) return false;
            const response = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID) + '/restore', { method: 'POST' });
            if (!response.ok) {
              let message = '恢复失败: ' + response.status;
              try { const result = await response.json(); if (result && result.error) message += ' ' + result.error; } catch (_) {}
              window.AdminUI.alert(message, 'danger');
              return false;
            }
            window.AdminUI.alert('轨迹已恢复为公开状态', 'success');
            return 'restored';
          } : async function () {
            const confirmed = await window.AdminUI.confirm({ title: '下架轨迹', message: '确认下架轨迹 ' + trackID + '？数据保留，可在已下架筛选中恢复。下架会清理收藏和地图索引。' + (hasUnsavedChanges() ? '未保存的修改将丢失。' : ''), confirmText: '下架轨迹', danger: true });
            if (!confirmed) return false;
            const response = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID), { method: 'DELETE' });
            if (!response.ok) {
              let message = '下架失败: ' + response.status;
              try { const result = await response.json(); if (result && result.error) message += ' ' + result.error; } catch (_) {}
              window.AdminUI.alert(message, 'danger');
              return false;
            }
            window.AdminUI.alert('轨迹已下架', 'success');
            return 'deleted';
          },
          beforeFields: (function () {
            const wrapper = document.createElement('div');
            wrapper.className = 'admin-track-detail-side'; detailLayout = wrapper;
            const content = document.createElement('section');
            content.className = 'admin-track-main'; detailContent = content;
            labelBadges = document.createElement('span'); labelBadges.className = 'admin-track-badges';
            renderLabelBadges();
            const shapeSection = document.createElement('details'); shapeSection.className = 'admin-track-label-picker'; patternPicker = shapeSection;
            const shapeHeading = document.createElement('summary'); shapeHeading.className = 'admin-track-label-summary';
            const shapeTitle = document.createElement('span'); shapeTitle.className = 'admin-track-label-caption'; shapeTitle.textContent = '图案';
            const shapeValues = document.createElement('span'); shapeValues.className = 'admin-track-label-values';
            patternValue = document.createElement('span'); patternValue.className = 'admin-track-label-current';
            patternAdd = document.createElement('span'); patternAdd.className = 'admin-track-label-action'; patternAdd.textContent = '设置图案';
            shapeValues.append(patternValue); shapeHeading.append(shapeTitle, shapeValues, patternAdd);
            shapeFields = document.createElement('div'); shapeFields.className = 'admin-track-label-options';
            patternActions = document.createElement('div'); patternActions.className = 'd-flex flex-wrap gap-2'; shapeFields.appendChild(patternActions);
            shapeSection.append(shapeHeading, shapeFields);
            content.appendChild(shapeSection);
            placeCandidates = window.AdminTrackPlaceCandidates.create(trackID, { readOnly: readOnly || isDeleted,
              hasUnsavedChanges,
              onChanged: async function () { await refreshScenicSpot(); await notifyScenicSpotChanged(); },
              onAssigned: async function (data) { updateScenicSpot(data); await notifyScenicSpotChanged(); },
              scenicSpotID: trackPayload.scenic_spot_id, track: track, recognitionStatus: trackPayload.place_recognition_status });
            content.appendChild(placeCandidates);
            const route = document.createElement('section');
            route.className = 'admin-track-route';
            if (mapPreview) route.appendChild(mapPreview);
            route.append(trackOwner(track, trackPayload), trackMetrics(track));
            wrapper.append(route, content);
            return wrapper;
          })(),
          fields: [
            { name: 'session_id', label: '同行会话 ID', value: track.session_id },
            { name: 'shape_label', label: '图案标签', placeholder: '填写图案名称，留空表示无', value: track.shape_label || '', maxLength: 32 },
            { name: 'title', label: '轨迹标题', value: track.title, maxLength: 128 },
            { name: 'city_code', label: '城市', type: 'select', value: track.city_code, options: cityFields },
            { name: 'locate_addr', label: '位置描述', value: track.locate_addr, maxLength: 512 },
            { name: 'track_type', label: '运动类型', type: 'select', value: track.track_type, options: typeFields },
            { name: 'coordinate_system', label: '坐标系', type: 'select', value: track.coordinate_system, options: coordinateFields, onChange: function (value) { if (mapPreview) mapPreview.setCoordinateSystem(value); } },
            { name: 'description', label: '路线说明', type: 'textarea', value: track.description, maxLength: 4000, full: true },
            { name: 'status', label: '可见状态', type: 'select', value: track.status, options: [{ value: 0, label: '已下架' }, { value: 1, label: '公开' }, { value: 2, label: '私密' }].filter(item => (item.value === 0) === isDeleted) }
          ]
        };
      }
    });
    if (!values) return false;
    if (values._action === 'deleted') {
      if (typeof options.onDeleted === 'function') await options.onDeleted();
      return false;
    }
    if (values._action === 'restored') {
      if (typeof options.onSaved === 'function') await options.onSaved();
      return false;
    }
    if (isDeleted) {
      // 已下架轨迹的主按钮是「彻底删除」：双重确认后物理删除，不可恢复。
      const first = await window.AdminUI.confirm({ title: '彻底删除轨迹', message: '彻底删除 ' + trackID + ' 将物理删除数据库记录与关联数据（收藏、评论、点赞、索引、景点关联、投稿），并清理 OSS 原始文件与预览图，不可恢复。确认继续？', confirmText: '继续', danger: true });
      if (!first) return false;
      const second = await window.AdminUI.confirm({ title: '再次确认', message: '这是最后确认：' + trackID + ' 删除后服务端不再留存任何数据。', confirmText: '彻底删除', danger: true });
      if (!second) return false;
      const purgeResponse = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID) + '/purge', { method: 'POST' });
      if (!purgeResponse.ok) {
        let message = '彻底删除失败: ' + purgeResponse.status;
        try { const result = await purgeResponse.json(); if (result && result.error) message += ' ' + result.error; } catch (_) {}
        window.AdminUI.alert(message, 'danger');
        return false;
      }
      try {
        const result = await purgeResponse.json();
        const warning = result && result.data && result.data.oss_warning;
        window.AdminUI.alert(warning || '轨迹已彻底删除', warning ? 'warning' : 'success');
      } catch (_) {
        window.AdminUI.alert('轨迹已彻底删除', 'success');
      }
      if (typeof options.onDeleted === 'function') await options.onDeleted();
      return false;
    }
    if (!saved) return false;
    const warnings = [saved.learning_warning, saved.correction_warning].filter(Boolean);
    window.AdminUI.alert(warnings.length ? warnings.join('；') : '轨迹已保存', warnings.length ? 'warning' : 'success');
    try {
      if (typeof options.onSaved === 'function') await options.onSaved();
    } catch (_) {
      window.AdminUI.alert('轨迹已保存，列表刷新失败。', 'warning');
    }
    return true;
  }

  window.AdminTrackEditor = {
    open: function (trackID, options) {
      return window.AdminUI.runOnce('track-editor', function () { return openTrackEditor(trackID, options); });
    }
  };
})();
