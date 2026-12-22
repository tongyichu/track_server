(function () {

  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  }
  function statusText(s) {
    if (s === 0) return '已下架';
    if (s === 1) return '公开';
    if (s === 2) return '私密';
    return String(s);
  }
  var cityOptions = [];
  var cityNameByCode = Object.create(null);
  var typeNameByCode = { hiking: '徒步', running: '跑步', climbing: '爬山', riding: '骑行', driving: '自驾' };
  var typeVisuals = {
    hiking: { color: '#16a34a', icon: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m3 20 6-11 4 6 3-4 5 9H3Z"/><path d="m8 20 4-6 3 3"/></svg>' },
    running: { color: '#2563eb', icon: '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="14.5" cy="4.5" r="2"/><path d="m12 8-3 4 4 2 2 5m-6-7-4 1m7-5 4 3 3 1m-9 2-3 5"/></svg>' },
    climbing: { color: '#ea580c', icon: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m3 20 7-14 4 8 2-4 5 10H3Z"/><path d="m9 20 3-6 3 2"/></svg>' },
    riding: { color: '#9333ea', icon: '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="6" cy="17" r="3.5"/><circle cx="18" cy="17" r="3.5"/><path d="m6 17 4-7h4l4 7m-8-7 4 7H6m5-10h3"/></svg>' },
    driving: { color: '#0f766e', icon: '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 11 1.5-5h11L19 11l2 2v5h-2v-2H5v2H3v-5l2-2Z"/><path d="M6.5 11h11M6 14h.01M18 14h.01"/></svg>' }
  };
  function safeImageURL(s) {
    s = String(s || '').trim();
    if (s.indexOf('/admin/api/static/') === 0 || s.indexOf('https://') === 0 || s.indexOf('http://') === 0) {
      return s;
    }
    return '';
  }

  function renderTrackLabels(cell, labels) {
    var group = document.createElement('div');
    group.className = 'track-labels';
    (labels || []).forEach(function (label) {
      if (!label || !label.value || !label.name) return;
      var badge = document.createElement('span');
      badge.className = 'track-type-badge';
      var sport = label.type === 'sport' && typeVisuals[label.code];
      var color = /^#[0-9a-f]{6}$/i.test(label.theme_color) ? label.theme_color : (sport && sport.color) || '#64748b';
      badge.style.setProperty('--track-type-color', color);
      if (sport && sport.icon) badge.innerHTML = sport.icon;
      var name = document.createElement('span');
      name.textContent = label.name;
      badge.appendChild(name);
      group.appendChild(badge);
    });
    if (!group.childElementCount) group.textContent = '—';
    cell.appendChild(group);
  }

  function trackCells(it, showLabels) {
    var type = typeVisuals[it.track_type] || { color: '#64748b', icon: '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="8"/><path d="M12 8v8m-4-4h8"/></svg>' };
    var screenshotURL = safeImageURL(it.preview_images && it.preview_images.landscape_day_url);
    var screenshotCell = screenshotURL
        ? '<span class="track-shot"><img src="' + esc(screenshotURL) + '" alt="轨迹图" loading="lazy"></span>'
        : '<span class="hint">无</span>';
    var avatarURL = safeImageURL(it.avatar_url);
    var avatar = avatarURL ? '<img class="track-avatar" src="' + esc(avatarURL) + '" alt="" loading="lazy">' : '<span class="track-avatar-fallback">' + esc((it.user_name || '用').slice(0, 1)) + '</span>';
    var statusClass = it.status === 1 ? 'bg-green-lt' : it.status === 0 ? 'bg-red-lt' : 'bg-secondary-lt';
    var title = esc(it.title || '未命名轨迹'), city = esc(trackCityName(it));
    var typeName = esc(typeNameByCode[it.track_type] || it.track_type || '未知');
    var user = esc(it.user_name || '未知用户');
    return '<td class="track-title-cell"><button type="button" class="track-row-title" aria-haspopup="dialog" title="' + title + '">' + title + '</button>' +
        '<span class="track-id">' + esc(it.id) + '</span>' +
        '<span class="track-compact-meta">' + city + ' · ' + (showLabels ? '' : typeName + ' · ') + user + '</span></td>' +
        '<td class="track-desktop-meta"><span class="track-row-city" title="' + esc(it.city_code || '') + '">' + city + '</span>' +
        (showLabels ? '</td><td class="track-labels-cell"></td>' :
          '<span class="track-type-badge" style="--track-type-color:' + type.color + '">' + type.icon + '<span>' + typeName + '</span></span></td>') +
        '<td class="track-desktop-meta"><span class="track-user">' + avatar + '<span>' + user + '</span></span></td>' +
        '<td class="track-preview-cell">' + screenshotCell + '</td>' +
        '<td class="track-status-cell"><span class="badge ' + statusClass + '">' + esc(statusText(it.status)) + '</span></td>';
  }

  function trackCityName(track) {
    var code = String(track.city_code || '').trim();
    var name = String(track.city_name || '').trim() || cityNameByCode[code];
    if (name) return name;
    return code ? '未匹配城市（' + code + '）' : '未填写城市';
  }

  var pageSize = 20;
  var cursorStack = [null];
  var pageIndex = 0;
  var lastNextCursor = null;
  var totalCount = 0;
  var searchKeyword = '', searchUserName = '', openingByID = false;

  var tbody = document.getElementById('trackList');
  var prevBtn = document.getElementById('prevBtn');
  var nextBtn = document.getElementById('nextBtn');
  var refreshBtn = document.getElementById('refreshBtn');
  var searchBtn = document.getElementById('searchBtn');
  var titleFilter = document.getElementById('titleFilter');
  var userNameFilter = document.getElementById('userNameFilter');
  var trackTypeFilter = document.getElementById('trackTypeFilter');
  var cityFilter = document.getElementById('cityFilter');
  var provinceFilter = document.getElementById('provinceFilter');
  var regionPicker = AdminRegionPicker.enhance(provinceFilter, cityFilter, []);
  var statusFilter = document.getElementById('statusFilter');
  var featuredFilter = document.getElementById('featuredFilter');
  var missingFilter = document.getElementById('missingFilter');
  var pageRequest = 0;
  var pageController = null;
  var renderedTrackRows = new Map();
  var trackTypeOptionsKey = '';
  var missingCountsKey = '';
  var filterGroups = [trackTypeFilter, statusFilter, featuredFilter, missingFilter];

  function filterValue(group) {
    return group.querySelector('input:checked')?.value || '';
  }

  function renderOptions(group, options) {
    var selected = filterValue(group);
    var labels = options.map(function (option) {
      var label = document.createElement('label');
      var input = document.createElement('input');
      input.type = 'radio';
      input.name = group.id + 'Choice';
      input.value = option[0];
      input.checked = input.value === selected;
      var text = document.createElement('span');
      text.textContent = option[1];
      if (group === missingFilter) text.appendChild(document.createElement('small'));
      label.append(input, text);
      return label;
    });
    group.replaceChildren(...labels);
    if (!group.querySelector('input:checked')) group.querySelector('input').checked = true;
  }

  renderOptions(trackTypeFilter, [['', '全部']]);
  renderOptions(statusFilter, [['', '未下架'], ['1', '公开'], ['2', '私密'], ['0', '已下架']]);
  renderOptions(featuredFilter, [['', '全部'], ['1', '精品'], ['0', '非精品']]);
  renderOptions(missingFilter, [
    ['', '全部'], ['place_candidate', '待确认景点'], ['scenic_spot', '未关联景点'],
    ['description', '缺简介'], ['city', '缺城市'], ['previews', '缺预览图']
  ]);

  function renderMissingCounts(counts) {
    missingFilter.querySelectorAll('label').forEach(function (label) {
      var key = label.querySelector('input').value || 'all';
      var value = counts && counts[key];
      var count = typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value.toLocaleString() : '—';
      var target = label.querySelector('small');
      if (target.textContent !== count) target.textContent = count;
    });
  }
  var trackListError = document.getElementById('trackListError');
  var pageHint = document.getElementById('pageHint');
  var totalHint = document.getElementById('totalHint');
  var lookupStatus = document.getElementById('trackLookupStatus');
  var resultsTable = document.getElementById('trackResultsTable');

  function setupDisclosure(buttonID, panelID) {
    var button = document.getElementById(buttonID), panel = document.getElementById(panelID);
    button.addEventListener('click', function () {
      panel.hidden = !panel.hidden;
      button.setAttribute('aria-expanded', String(!panel.hidden));
    });
  }
  setupDisclosure('trackImportToggle', 'trackImportPanel');
  setupDisclosure('trackStatsToggle', 'trackStatsPanel');

  refreshBtn.addEventListener('click', function () {
    resetSearch();
  });
  function resetSearch() {
    liveSearch.cancel();
    searchKeyword = titleFilter.value.trim();
    searchUserName = userNameFilter.value.trim();
    cursorStack = [null];
    pageIndex = 0;
    return loadPage();
  }
  var trackIDPattern = /^NO\.[0-9A-Z]{8}$/;
  document.getElementById('trackSearchForm').addEventListener('submit', async function (event) {
    event.preventDefault();
    if (openingByID) return;
    resetSearch();
    var trackID = searchKeyword.toUpperCase();
    if (!trackIDPattern.test(trackID)) return;
    lookupStatus.hidden = false;
    lookupStatus.textContent = '正在打开 ' + trackID + '…';
    openingByID = true; searchBtn.disabled = true;
    try { await citiesLoaded; await editTrack(trackID); }
    catch (err) { AdminUI.alert('读取轨迹失败: ' + (err.message || err), 'danger'); }
    finally {
      openingByID = false; searchBtn.disabled = false; lookupStatus.hidden = true;
    }
  });
  var liveSearch = AdminSearch.bind([titleFilter, userNameFilter], resetSearch, function () {
    if (pageController) pageController.abort();
    prevBtn.disabled = true; nextBtn.disabled = true;
  });
  document.getElementById('trackClearFilters').addEventListener('click', function () {
    titleFilter.value = ''; userNameFilter.value = '';
    filterGroups.forEach(function (group) { group.querySelector('input').checked = true; });
    provinceFilter.value = ''; populateCityOptions(cityOptions, '');
    regionPicker.close(); regionPicker.sync();
    lookupStatus.hidden = true; resetSearch(); titleFilter.focus();
  });
  filterGroups.forEach(function (group) { group.addEventListener('change', resetSearch); });
  cityFilter.addEventListener('change', resetSearch);
  provinceFilter.addEventListener('change', function () {
    populateCityOptions(cityOptions, provinceFilter.value);
    resetSearch();
  });
  prevBtn.addEventListener('click', function () {
    if (pageIndex <= 0) return;
    pageIndex -= 1;
    cursorStack = cursorStack.slice(0, pageIndex + 1);
    loadPage(true);
  });
  nextBtn.addEventListener('click', function () {
    if (!lastNextCursor) return;
    pageIndex += 1;
    cursorStack[pageIndex] = lastNextCursor;
    loadPage(true);
  });

  function populateTrackTypeOptions(types) {
    if (!Array.isArray(types)) return;
    var key = JSON.stringify(types);
    if (key === trackTypeOptionsKey) return;
    var options = [['', '全部']];
    types.forEach(function (type) {
      if (!type.code || !type.name) return;
      typeNameByCode[type.code] = type.name;
      options.push([type.code, type.name]);
    });
    renderOptions(trackTypeFilter, options);
    trackTypeOptionsKey = key;
  }

  function renderTrackRows(items) {
    var rows = items.map(function (item) {
      var markup = trackCells(item, true), cached = renderedTrackRows.get(item.id);
      var labelsKey = JSON.stringify(item.labels);
      if (cached && cached.markup === markup && cached.labelsKey === labelsKey) return cached.row;
      var row = document.createElement('tr'); row.innerHTML = markup;
      renderTrackLabels(row.querySelector('.track-labels-cell'), item.labels);
      row.dataset.trackId = item.id;
      row.setAttribute('data-no-preview', '');
      renderedTrackRows.set(item.id, { markup: markup, labelsKey: labelsKey, row: row }); return row;
    });
    var ids = new Set(items.map(function (item) { return item.id; }));
    renderedTrackRows.forEach(function (_, id) { if (!ids.has(id)) renderedTrackRows.delete(id); });
    if (!rows.length) {
      var empty = document.createElement('tr'), cell = document.createElement('td');
      cell.colSpan = 6; cell.className = 'track-empty'; cell.textContent = '当前筛选条件下暂无轨迹'; empty.appendChild(cell); rows.push(empty);
    }
    var wanted = new Set(rows);
    Array.from(tbody.children).forEach(function (row) { if (!wanted.has(row)) row.remove(); });
    rows.forEach(function (row, index) { if (tbody.children[index] !== row) tbody.insertBefore(row, tbody.children[index] || null); });
  }

  async function loadPage(scrollToResults) {
    var request = ++pageRequest;
    if (pageController) pageController.abort();
    var controller = new AbortController(); pageController = controller;
    resultsTable.setAttribute('aria-busy', 'true');
    prevBtn.disabled = true; nextBtn.disabled = true;
    trackListError.hidden = true; trackListError.textContent = '';
    var hints = { scenic_spot: '未关联景点包含正常的非景区轨迹，可结合其他条件筛选。', previews: '四种日夜预览图中任意一张缺失，即视为预览图不完整。' };
    var sport = filterValue(trackTypeFilter), status = filterValue(statusFilter);
    var featured = filterValue(featuredFilter), missing = filterValue(missingFilter);
    var params = new URLSearchParams();
    params.set('limit', String(pageSize));
    if (searchKeyword) params.set('q', searchKeyword);
    if (searchUserName) params.set('user_name', searchUserName);
    if (sport) params.set('track_type', sport);
    if (provinceFilter.value) params.set('province_code', provinceFilter.value);
    if (cityFilter.value) params.set('city_code', cityFilter.value);
    if (status) params.set('status', status);
    if (featured) params.set('is_featured', featured);
    var countsKey = params.toString();
    if (missingCountsKey !== countsKey) { renderMissingCounts(null); document.getElementById('missingCountsError').hidden = true; }
    if (missing) params.set('missing', missing);
    var cur = cursorStack[pageIndex];
    if (cur) {
      params.set('cursor_start_time', cur.start_time);
      params.set('cursor_id', String(cur.id));
    }
    try {
      var resp = await fetch('/admin/api/tracks?' + params.toString(), { signal: controller.signal });
      var payload = await resp.json().catch(function () { return {}; });
      if (request !== pageRequest || controller.signal.aborted) return;
      if (!resp.ok) throw new Error(payload.error || String(resp.status));
      var data = payload.data || {}, items = data.items || [];
      populateTrackTypeOptions(data.track_types);
      renderMissingCounts(data.missing_counts);
      missingCountsKey = countsKey;
      document.getElementById('missingCountsError').hidden = !data.missing_counts_unavailable;
      totalCount = data.total || 0;
      lastNextCursor = data.next_cursor || null;
      renderTrackRows(items);
      var hint = document.getElementById('missingHint');
      hint.textContent = hints[missing] || '';
      hint.hidden = !hint.textContent;
      prevBtn.disabled = pageIndex <= 0;
      nextBtn.disabled = !lastNextCursor;
      pageHint.textContent = '第 ' + (pageIndex + 1) + ' 页（' + items.length + ' 条）';
      totalHint.textContent = '共 ' + totalCount + ' 条' + (status ? '' : '未下架') + '轨迹';
      if (scrollToResults === true) resultsTable.scrollIntoView({ block: 'start' });
    } catch (error) {
      if (request !== pageRequest || controller.signal.aborted) return;
      trackListError.textContent = '加载失败，已保留上次列表；请搜索或刷新重试：' + (error.message || error);
      trackListError.hidden = false;
    } finally {
      if (request === pageRequest) {
        pageController = null;
        resultsTable.setAttribute('aria-busy', 'false');
      }
    }
  }

  window.addEventListener('pagehide', function () {
    if (pageController) pageController.abort();
  });

  async function handleTrackEdit(ev) {
    var row = ev.target.closest('tr[data-track-id]');
    if (!row || (ev.detail && !window.getSelection().isCollapsed)) return;
    row.querySelector('.track-row-title').focus({preventScroll:true});
    try {
      await editTrack(row.dataset.trackId);
    } catch (err) {
      AdminUI.alert('读取轨迹失败: ' + (err.message || err), 'danger');
    }
  }
  tbody.addEventListener('click', handleTrackEdit);
  document.getElementById('trackImportResults').addEventListener('click', handleTrackEdit);

  var importResults = [];
  function renderImportResults() {
    var node = document.getElementById('trackImportResults');
    var okCount = importResults.filter(function (r) { return !r.error; }).length;
    node.innerHTML = '<p class="hint">共 ' + importResults.length + ' 个文件，成功 ' + okCount + ' 个，失败 ' + (importResults.length - okCount) + ' 个。</p>' +
      '<div class="table-responsive"><table class="data table track-import-result-table"><thead><tr>' +
      '<th>文件名</th><th>轨迹</th><th>地区 / 类型</th><th>归属人</th><th>轨迹图</th><th>状态</th><th>导入结果</th>' +
      '</tr></thead><tbody>' + importResults.map(function (r) {
        var cells = r.error
          ? '<td colspan="5" data-label="错误原因" class="track-import-result-fail">' + esc(r.error) + '</td>'
          : r.removed ? '<td colspan="5" data-label="轨迹" class="hint">轨迹已彻底删除</td>' : trackCells(r.track);
        var rowAttrs = r.error || r.removed ? '' : ' data-no-preview data-track-id="' + esc(r.track.id) + '"';
        return '<tr' + rowAttrs + '><td class="track-import-file-name">' + esc(r.file_name) + '</td>' + cells +
          '<td data-label="导入结果"><span class="badge ' + (r.error ? 'bg-red-lt' : 'bg-green-lt') + '">' + (r.error ? '失败' : '成功') + '</span></td></tr>';
      }).join('') + '</tbody></table></div>';
    node.hidden = false;
  }

  async function refreshImportedTrack(trackID) {
    var result = importResults.find(function (r) { return !r.error && r.track_id === trackID; });
    if (!result) return;
    try {
      var response = await fetch('/admin/api/tracks/' + encodeURIComponent(trackID));
      if (importResults.indexOf(result) < 0) return;
      if (response.status === 404) {
        result.removed = true;
      } else {
        if (!response.ok) throw new Error(String(response.status));
        var data = ((await response.json()).data) || {};
        if (importResults.indexOf(result) < 0) return;
        result.track = Object.assign({}, result.track, data.track);
        result.track.city_name = data.city_name || '';
        var previews = result.track.preview_images || {};
        result.track.preview_images = Object.assign({}, previews, {
          landscape_day_url: (previews.landscape_day_url || '').replace(/^\/api\/v1\/static\//, '/admin/api/static/')
        });
      }
      renderImportResults();
    } catch (error) {
      AdminUI.alert('导入结果刷新失败，请重新打开轨迹核实: ' + (error.message || error), 'warning');
    }
  }

  async function editTrack(trackID) {
    function refreshLists() { return Promise.all([liveSearch.pending ? resetSearch() : loadPage(), refreshImportedTrack(trackID)]); }
    return window.AdminTrackEditor.open(trackID, { cities: cityOptions, onSaved: refreshLists, onDeleted: refreshLists });
  }

  function populateCityOptions(regions, provinceCode) {
    cityFilter.replaceChildren(new Option('全部城市', ''));
    regions.filter(function (item) {
      return item.level === 'city' && (!provinceCode || item.province_code === provinceCode);
    }).forEach(function (city) {
      cityFilter.add(new Option(city.name, city.code));
    });
  }

  async function loadCities() {
    try {
      var resp = await fetch('/admin/api/cities');
      if (!resp.ok) throw new Error(String(resp.status));
      var data = ((await resp.json()).data) || [];
      cityOptions = data;
      data.forEach(function (item) { cityNameByCode[item.code] = item.name; });
      data.filter(function (item) { return item.level === 'province'; })
        .forEach(function (item) { provinceFilter.add(new Option(item.name, item.code)); });
      populateCityOptions(data, '');
      regionPicker.setRegions(data);
      return data;
    } catch (err) {
      AdminUI.alert('城市列表加载失败: ' + (err.message || err), 'danger');
      return [];
    }
  }

  var citiesLoaded = loadCities();
  citiesLoaded.then(function () { if (!pageRequest && !liveSearch.pending) loadPage(); });
  var linkedTrackID = new URLSearchParams(window.location.search).get('track_id');
  if (linkedTrackID) {
    if (trackIDPattern.test(linkedTrackID)) {
      citiesLoaded.then(function () { return editTrack(linkedTrackID); }).catch(function (err) {
        AdminUI.alert('读取轨迹失败: ' + (err.message || err), 'danger');
      });
    } else {
      AdminUI.alert('轨迹 ID 无效', 'danger');
    }
  }

  // ── 批量导入 ────────────────────────────────────────────────
  (function setupTrackImport() {
    if (!document.getElementById('trackImportPanel')) return;
    var ownerToggle = document.getElementById('trackImportOwnerToggle');
    var ownerCurrent = document.getElementById('trackImportOwnerCurrent');
    var ownerMenu = document.getElementById('trackImportOwnerMenu');
    var ownerPopup;
    var typeSelect = document.getElementById('trackImportType');
    var coordSelect = document.getElementById('trackImportCoord');
    var fileInput = document.getElementById('trackImportFiles');
    var fileHint = document.getElementById('trackImportFileHint');
    var submitBtn = document.getElementById('trackImportSubmit');
    var errorNode = document.getElementById('trackImportError');
    var resultsNode = document.getElementById('trackImportResults');
    var selectedOwner = null;
    var ownersLoaded = false;
    var importing = false;

    function ownerHTML(user) {
      var avatar = user && user.avatar_url ? '<img src="' + esc(user.avatar_url) + '" alt="" class="companion-avatar" />' : '';
      return '<span class="track-import-owner-option">' + avatar + '<span>' + esc(user ? user.nickname || ('用户 ' + user.id) : '') + '</span></span>';
    }
    function updateSubmitState() {
      submitBtn.disabled = importing || !selectedOwner || !fileInput.files.length;
    }
    function closeOwnerMenu() {
      ownerPopup?.close();
      ownerPopup = null;
      ownerMenu.hidden = true;
      ownerToggle.setAttribute('aria-expanded', 'false');
    }
    function loadOwners() {
      if (ownersLoaded) return Promise.resolve();
      ownerMenu.innerHTML = '<li class="hint">正在加载内部人员…</li>';
      return fetch('/admin/api/users?is_internal=true&limit=100')
        .then(function (resp) { if (!resp.ok) throw new Error(String(resp.status)); return resp.json(); })
        .then(function (payload) {
          ownersLoaded = true;
          var items = (payload.data && payload.data.items) || [];
          ownerMenu.innerHTML = '';
          if (!items.length) {
            ownerMenu.innerHTML = '<li class="hint">暂无内部人员，请先在用户管理标记。</li>';
            return;
          }
          items.forEach(function (user) {
            var li = document.createElement('li');
            li.setAttribute('role', 'option');
            li.innerHTML = ownerHTML(user);
            li.addEventListener('click', function () {
              selectedOwner = user;
              ownerCurrent.innerHTML = ownerHTML(user);
              closeOwnerMenu();
              updateSubmitState();
            });
            ownerMenu.appendChild(li);
          });
        })
        .catch(function () {
          ownerMenu.innerHTML = '<li class="hint">内部人员加载失败，请重新打开。</li>';
        });
    }
    ownerToggle.addEventListener('click', function () {
      var open = ownerMenu.hidden;
      closeOwnerMenu();
      if (open) {
        ownerMenu.hidden = false;
        ownerPopup = AdminComponents.anchorPopup(ownerToggle, ownerMenu, { matchWidth: true, minWidth: 240, maxHeight: 280 });
        ownerToggle.setAttribute('aria-expanded', 'true');
        loadOwners();
      }
    });
    document.addEventListener('click', function (event) {
      if (!ownerMenu.hidden && !document.getElementById('trackImportOwner').contains(event.target)) closeOwnerMenu();
    });
    window.addEventListener('pagehide', closeOwnerMenu);

    fileInput.addEventListener('change', function () {
      var count = fileInput.files.length;
      fileHint.textContent = count ? '已选择 ' + count + ' 个文件' : '';
      fileHint.hidden = !count;
      updateSubmitState();
    });
    submitBtn.addEventListener('click', function () {
      if (importing || !selectedOwner || !fileInput.files.length) return;
      if (fileInput.files.length > 50) {
        errorNode.textContent = '单次最多导入 50 个文件。';
        errorNode.hidden = false;
        return;
      }
      importing = true;
      updateSubmitState();
      submitBtn.textContent = '正在导入…';
      errorNode.hidden = true;
      resultsNode.hidden = true;
      importResults = [];
      var importOwner = selectedOwner;
      var importType = typeSelect.value;
      var form = new FormData();
      Array.from(fileInput.files).forEach(function (file) { form.append('files', file, file.name); });
      form.append('owner_user_id', String(importOwner.id));
      form.append('track_type', importType);
      form.append('coordinate_system', coordSelect.value);
      fetch('/admin/api/tracks/import', { method: 'POST', body: form })
        .then(function (resp) {
          return resp.json().then(function (payload) {
            if (!resp.ok) throw new Error((payload && payload.error) || ('请求失败（' + resp.status + '）'));
            return payload;
          });
        })
        .then(function (payload) {
          var results = (payload.data && payload.data.results) || [];
          var okCount = results.filter(function (r) { return !r.error; }).length;
          importResults = results.map(function (r) {
            if (!r.error) {
              r.track = Object.assign({ id: r.track_id, title: r.title, track_type: importType }, r.track, {
                user_name: importOwner.nickname || '未知用户', avatar_url: importOwner.avatar_url
              });
            }
            return r;
          });
          renderImportResults();
          if (okCount) {
            cursorStack = [null];
            pageIndex = 0;
            loadPage();
          }
        })
        .catch(function (err) {
          errorNode.textContent = '导入失败：' + (err.message || err);
          errorNode.hidden = false;
        })
        .finally(function () {
          importing = false;
          submitBtn.textContent = '开始导入';
          updateSubmitState();
        });
    });
  })();
})();
