(function () {
  'use strict';
  const $ = id => document.getElementById(id);
  const state = { current: null, list: [], listCursor: "", listTotal: 0, listHasMore: false, newSpot: false, saving: false, pendingCoordinates: null, map: null, mapMarker: null, mapOriginalPosition: null, selectingMapLocation: false, mapSDKPromise: null, amapPluginPromises: {}, regions: null, districtSearch: null, placeSearch: null, poiSearchPoint: null, poiDraft: null, relatedSpot: null, relatedCursor: '' };
  let baselineFormSnapshot = null, aiDescriptionController = null;
  function abortDescriptionGeneration() {if (aiDescriptionController) aiDescriptionController.abort();aiDescriptionController=null;$('generateDescriptionBtn').disabled=false;$('generateDescriptionBtn').removeAttribute('aria-disabled');}

  async function api(path, options) {
    const response = await fetch('/admin/api' + path, Object.assign({ credentials: 'same-origin' }, options || {}));
    const payload = await response.json().catch(() => ({}));
    if (!response.ok || payload.code && payload.code !== 0) {
      const error = new Error(payload.error || ('请求失败：' + response.status));
      error.status = response.status;
      throw error;
    }
    return payload.data;
  }
  function toast(message, tone) { if (window.AdminUI) window.AdminUI.alert(message, tone); else window.alert(message); }
  function isManual(spot) { if(spot.edit_mode==='manual'||spot.edit_mode==='automatic')return spot.edit_mode==='manual';if(spot.manual_edited)return true;if((spot.sources||[]).some(source=>source&&source.status==='active'&&source.provider_id))return false;return spot.provider_data_status!=='synced'&&!!(spot.name||spot.category||spot.address||spot.description||(spot.photos||[]).length); }
  function modeLabel(spot) { return isManual(spot) ? '人工' : '自动'; }
  function showEditMode(spot) { $('detailMode').textContent = modeLabel(spot); }
  function photoURL(url) { return (url||'').startsWith('/api/v1/static/')?url.replace('/api/v1/static/','/admin/api/static/'):url; }
  function spotCities(spot) { const cities=spot.related_cities&&spot.related_cities.length?spot.related_cities:[spot.city_name].filter(Boolean);return [...new Set(cities)]; }

  let statsRequest = 0, statsLoaded = false, statisticsDays = 30, loadedDays = 30;
  let listController = null, listQuery = null, providerSyncController = null;
  function filterMissing(key) {
    $('missingFilter').value = key;
    $('searchInput').value = '';
    $('statusFilter').value = '';
    $('provinceFilter').value = '';
    updateCityOptions();
    $('cityFilter').value = '';
    loadList();
    document.querySelector('.scenic-directory-header').scrollIntoView({ block: 'start' });
    $('missingFilter').focus({ preventScroll: true });
  }
  async function loadStats() {
    const request = ++statsRequest, button = $('refreshStatsBtn');
    button.disabled = true;
    button.textContent = '刷新中…';
    window.AdminScenicSpotCharts.setLoading(true);
    $('statsError').hidden = true;
    try {
      const data = await api('/scenic-spots/statistics?days=' + statisticsDays, { cache: 'no-store' });
      if (request !== statsRequest) return;
      const total = Number(data.total_spots || 0), incomplete = Number(data.incomplete_spots || 0);
      $('statsSpotTotal').textContent = total.toLocaleString();
      $('statsCityTotal').textContent = Number(data.covered_cities || 0).toLocaleString();
      $('statsLinkedTracks').textContent = Number(data.linked_tracks || 0).toLocaleString();
      $('statsIncomplete').textContent = incomplete.toLocaleString();
      $('statsIncompleteNote').textContent = '占 ' + (total ? (incomplete * 100 / total).toFixed(1) : '0.0') + '% · 点击查看';
      const time = AdminTime.time(data.as_of, '');
      $('statsUpdated').textContent = '当前有效景点目录' + (time ? ' · 更新于 ' + time : '');
      loadedDays = data.trend.days;
      window.AdminScenicSpotCharts.render(data, spotID => loadSpot(spotID));
      statsLoaded = true;
    } catch (error) {
      if (request !== statsRequest) return;
      $('statsError').textContent = (statsLoaded ? '刷新失败，仍显示上次数据：' : '统计加载失败：') + error.message;
      $('statsError').hidden = false;
      statisticsDays = loadedDays;
      updateTrendButtons();
      if (!statsLoaded) {
        window.AdminScenicSpotCharts.showError('统计暂不可用，请刷新重试。');
      }
    } finally {
      if (request === statsRequest) { button.disabled = false; button.textContent = '刷新数据'; window.AdminScenicSpotCharts.setLoading(false); }
    }
  }

  function updateTrendButtons() {
    document.querySelectorAll('[data-scenic-days]').forEach(button => {
      const active = Number(button.dataset.scenicDays) === statisticsDays;
      button.classList.toggle('active', active);
      button.setAttribute('aria-pressed', String(active));
    });
  }
  document.querySelectorAll('[data-scenic-days]').forEach(button => {
    button.addEventListener('click', () => {
      const days = Number(button.dataset.scenicDays);
      if (days === statisticsDays) return;
      statisticsDays = days;
      updateTrendButtons();
      loadStats();
    });
  });

  function setListMessage(message) {
    const row = document.createElement('tr');
    const cell = row.insertCell();
    cell.colSpan = 6;
    cell.className = 'p-3 scenic-hint';
    cell.textContent = message;
    $('spotRows').replaceChildren(row);
  }

  function renderList() {
    const count = state.list.length.toLocaleString();
    const total = state.listTotal.toLocaleString();
    $('spotCount').textContent = state.listHasMore ? '已显示 '+count+' / '+total+' 处' : '共 '+total+' 处';
    if (!state.list.length) return setListMessage('没有匹配的景点');

    const rows = document.createDocumentFragment();
    for (const spot of state.list) {
      const row = document.createElement('tr');
      row.dataset.spotId = spot.id;
      const name = document.createElement('button');
      name.type = 'button';
      name.className = 'scenic-catalog-link';
      name.textContent = spot.name || '待补充名称';
      name.setAttribute('aria-haspopup', 'dialog');
      name.setAttribute('aria-controls', 'detailModal');
      row.addEventListener('click', event => {
        const control = event.target.closest('button, a');
        if (control && control !== name) return;
        if (event.detail && window.getSelection()?.type === 'Range') return;
        loadSpot(spot.id, name);
      });
      const nameCell = row.insertCell();
      nameCell.className = 'name-cell';
      nameCell.append(name);
      const city = row.insertCell();
      city.className = 'city-cell';
      city.textContent = (spot.related_city_labels || spotCities(spot)).join('、') || '—';
      const grade = row.insertCell();
      grade.className = 'scenic-grade';
      grade.textContent = spot.scenic_grade || '—';
      const mode = row.insertCell();
      mode.className = 'scenic-mode';
      mode.textContent = modeLabel(spot);
      const photos = row.insertCell();
      const photoCount = Number(spot.photo_count || 0);
      photos.className = 'scenic-number scenic-photos';
      const photoValue = document.createElement('span');
      photoValue.className = 'scenic-photo-count';
      photoValue.textContent = photoCount.toLocaleString();
      photos.append(photoValue);
      if (!photoCount) {
        photos.classList.add('scenic-missing-photos');
        const missing = document.createElement('span');
        missing.className = 'scenic-mobile-no-photos';
        missing.textContent = '无图片';
        photos.append(missing);
      }
      const tracks = row.insertCell();
      tracks.className = 'scenic-number scenic-tracks';
      const trackCount = Number(spot.related_track_count || 0);
      if (AdminAccess.can('tracks', false)) {
        const related = document.createElement('button');
        related.type = 'button';
        related.className = 'btn btn-sm btn-outline-secondary';
        related.setAttribute('aria-haspopup', 'dialog');
        related.setAttribute('aria-controls', 'relatedTracksModal');
        setRelatedTrackLabel(related, trackCount, name.textContent);
        related.dataset.relatedSpotId = spot.id;
        related.addEventListener('click', () => openRelatedTracks(spot));
        tracks.append(related);
      } else {
        tracks.textContent = relatedTrackLabel(trackCount);
      }
      rows.append(row);
    }
    $('spotRows').replaceChildren(rows);
  }
  function updateCityOptions() {
    const select = $('cityFilter'), current = select.value, province = $('provinceFilter').value;
    const regions = (state.regions || []).filter(item => !province || item.province_code === province || item.code === province);
    select.replaceChildren(new Option('全部城市', ''));
    regions.forEach(item => select.add(new Option(item.name, item.code)));
    if (regions.some(item => item.code === current)) select.value = current;
  }
  async function loadFilterRegions() {
    try {
      const regions = await loadRegions();
      regions.filter(item => item.level === 'province').forEach(item => $('provinceFilter').add(new Option(item.name, item.code)));
      updateCityOptions();
      AdminRegionPicker.enhance($('provinceFilter'), $('cityFilter'), regions);
    } catch (error) { toast('省市选项加载失败：' + error.message, 'danger'); }
  }
  async function loadList(append) {
    append = append === true;
    if (append && (!listQuery || !state.listHasMore)) return;
    if (!append) liveSearch.cancel();
    listController?.abort();
    const controller = listController = new AbortController();
    const button = $('loadMoreSpotsBtn');
    button.disabled = true;
    $('spotCount').textContent = append ? '正在加载更多…' : '正在查询…';
    const params = new URLSearchParams(append ? listQuery : {q: $('searchInput').value.trim(), limit: '100', view: 'summary'});
    if (append) params.set('cursor', state.listCursor);
    else {
      const filters = {province_code: 'provinceFilter', city_code: 'cityFilter', missing: 'missingFilter', edit_mode: 'statusFilter'};
      for (const [key, id] of Object.entries(filters)) if ($(id).value) params.set(key, $(id).value);
    }
    try {
      const data = await api('/scenic-spots?' + params, {signal: controller.signal});
      if (controller.signal.aborted) return;
      if (!append) listQuery = params;
      state.list = append ? state.list.concat(data.items || []) : data.items || [];
      state.listTotal = Number(data.total || 0);
      state.listCursor = data.next_cursor || '';
      state.listHasMore = Boolean(data.has_more && state.listCursor && state.list.length < state.listTotal);
      renderList();
    } catch (error) {
      if (controller.signal.aborted) return;
      toast(error.message, 'danger');
      $('spotCount').textContent = listQuery ? '加载失败，仍显示上次结果' : '加载失败';
      if (!listQuery) setListMessage('请点击「查询」重试');
    } finally {
      if (controller === listController && !controller.signal.aborted) {
        button.disabled = false;
        button.hidden = !state.listHasMore;
      }
    }
  }
  const trackTypeNames={hiking:'徒步',running:'跑步',climbing:'爬山',riding:'骑行',driving:'自驾'};
  const trackTypeColors={hiking:'#16a34a',running:'#2563eb',climbing:'#ea580c',riding:'#9333ea',driving:'#0f766e'};
  let trackCityNames=null;
  function relatedTrackLabel(count) { return '相关轨迹(' + count + ')'; }
  function setRelatedTrackLabel(button, count, spotName) {
    button.textContent = relatedTrackLabel(count);
    button.setAttribute('aria-label', spotName + '的' + button.textContent);
  }
  function updateRelatedTrackCount(spotID, count) {
    const spot = state.list.find(item => item.id === spotID);
    if (spot) spot.related_track_count = count;
    if (state.relatedSpot && state.relatedSpot.id === spotID) state.relatedSpot.related_track_count = count;
    document.querySelectorAll('[data-related-spot-id]').forEach(button => {
      if (button.dataset.relatedSpotId !== spotID) return;
      setRelatedTrackLabel(button, count, spot?.name || state.relatedSpot?.name || '景点');
    });
  }
  let relatedPanelController = null;
  function openRelatedTracks(spot) {
    detailController?.abort();
    return loadRelatedPanel(spot);
  }
  async function loadRelatedPanel(spot){if($('relatedTracksModal').open)return;if(relatedPanelController)relatedPanelController.abort();const controller=relatedPanelController=new AbortController();state.relatedSpot=spot;state.relatedCursor='';$('relatedTracksTitle').textContent=(spot.name||'待补充名称')+' · 相关轨迹';$('relatedTracksList').replaceChildren();$('relatedTracksHint').textContent='加载中…';$('loadMoreRelatedTracksBtn').hidden=true;$('relatedTracksModal').showModal();if(!trackCityNames){try{const cities=state.regions||await api('/cities',{signal:controller.signal});trackCityNames=Object.fromEntries((cities||[]).map(city=>[city.code,city.name]));}catch(_){if(controller.signal.aborted)return;trackCityNames={};}}if(controller.signal.aborted||!$('relatedTracksModal').open||state.relatedSpot!==spot)return;await loadRelatedTracks(false);}
  let relatedRequest=0,relatedController=null;
  async function loadRelatedTracks(append){if(!state.relatedSpot)return;if(relatedController)relatedController.abort();const controller=relatedController=new AbortController(),request=++relatedRequest;const spotID=state.relatedSpot.id;const button=$('loadMoreRelatedTracksBtn');button.disabled=true;try{const params=new URLSearchParams({limit:'50'});if(state.relatedCursor)params.set('cursor',state.relatedCursor);const data=await api('/scenic-spots/'+encodeURIComponent(spotID)+'/tracks?'+params,{signal:controller.signal});if(request!==relatedRequest||!state.relatedSpot||state.relatedSpot.id!==spotID)return;const items=data.items||[],host=$('relatedTracksList');if(!append)host.replaceChildren();items.forEach(track=>{const row=document.createElement('tr');row.dataset.trackId=track.track_id;const avatarCell=document.createElement('td');avatarCell.className='track-user-cell';const avatar=document.createElement('span');avatar.className='track-user';if(track.avatar_url){const image=document.createElement('img');image.className='track-avatar';image.loading='lazy';image.src=photoURL(track.avatar_url);image.alt='';avatar.appendChild(image);}else{const fallback=document.createElement('span');fallback.className='track-avatar-fallback';fallback.textContent=(track.user_name||'用').slice(0,1);avatar.appendChild(fallback);}const userName=document.createElement('span');userName.textContent=track.user_name||'未知用户';avatar.appendChild(userName);avatarCell.appendChild(avatar);const imageCell=document.createElement('td');imageCell.className='track-preview';const imageURL=photoURL(track.preview_images&&track.preview_images.landscape_day_url);if(imageURL){const image=document.createElement('img');image.loading='lazy';image.src=imageURL;image.alt='轨迹图';imageCell.appendChild(image);}else{imageCell.textContent='无';}const city=trackCityNames&&trackCityNames[track.city_code]||'未知城市';const typeColor=trackTypeColors[track.track_type]||'#64748b';const typeCell=document.createElement('td');const typeBadge=document.createElement('span');typeBadge.className='track-type-badge';typeBadge.style.setProperty('--track-type-color',typeColor);const typeIcon=document.createElement('span');typeIcon.textContent='●';typeBadge.append(typeIcon,document.createTextNode(trackTypeNames[track.track_type]||track.track_type||'未知'));typeCell.appendChild(typeBadge);const columns=[track.id,city,track.title,typeCell,avatarCell,imageCell,track.status===1?'正常':track.status===2?'私密':track.status===0?'已下架':track.status];columns.forEach(value=>{if(value instanceof HTMLElement){row.appendChild(value);return;}const cell=document.createElement('td');cell.textContent=value===undefined||value===null||value===''?'—':String(value);row.appendChild(cell);});const action=document.createElement('td');const edit=document.createElement('button');edit.type='button';edit.className='btn btn-sm btn-outline-primary';edit.textContent=AdminAccess.can('tracks',true)?'编辑':'查看';edit.addEventListener('click',event=>{event.stopPropagation();openTrackEditor(track.track_id);});action.appendChild(edit);row.appendChild(action);row.addEventListener('click',()=>openTrackEditor(track.track_id));host.appendChild(row);});if(!items.length&&!append){const empty=document.createElement('tr');empty.innerHTML='<td colspan="8" class="p-3 scenic-hint">该景点暂未关联轨迹</td>';host.appendChild(empty);}state.relatedCursor=data.next_cursor||'';const total=Number(data.total||0);$('relatedTracksHint').textContent='共 '+total.toLocaleString()+' 条 · 已加载 '+host.querySelectorAll('tr[data-track-id]').length+' 条';updateRelatedTrackCount(spotID,total);button.hidden=!data.has_more||!state.relatedCursor;}catch(error){if(request===relatedRequest&&!controller.signal.aborted)$('relatedTracksHint').textContent='加载失败：'+error.message;}finally{if(request===relatedRequest)button.disabled=false;}}
  function formatDate(value){return AdminTime.dateTime(value,'');}
  function openTrackEditor(trackID) {
    return AdminUI.runOnce('scenic-track-editor', async function () {
      const modal = $('relatedTracksModal'), spot = state.relatedSpot;
      modal.close();
      try {
        await window.AdminTrackEditor.open(trackID, { cities: state.regions || undefined, waitForHidden: true,
          onSaved: () => loadRelatedTracks(false), onDeleted: () => loadRelatedTracks(false) });
      } catch (error) { toast('读取轨迹详情失败：' + error.message, 'danger'); }
      finally { if (state.relatedSpot === spot && !modal.open) modal.showModal(); }
    });
  }

  async function syncProviderContent() {
    if (!AdminAccess.can('scenic_spots', true)) return;
    const button = $('syncProviderBtn');
    button.disabled = true;
    try {
      const confirmed = await AdminUI.confirm({
        title: '同步供应商资料',
        message: '分批检查景点目录，补充供应商资料和图片。同步结果将在本页显示。',
        confirmText: '开始同步'
      });
      if (confirmed && AdminAccess.can('scenic_spots', true)) await runProviderSync();
    } finally { button.disabled = false; }
  }

  async function runProviderSync() {
    const controller = providerSyncController = new AbortController();
    const progress = $('providerSyncProgress'); progress.hidden = false;
    progress.textContent = '正在同步供应商资料和图片…';
    let cursor = '', scanned = 0, synced = 0, coordinates = 0, grades = 0, photos = 0, photosFailed = 0, noSource = 0, failed = 0, errorMessage = '';
    const summary = () => '已扫描 ' + scanned + ' 处，新增资料 ' + synced + ' 处，补齐坐标 ' + coordinates + ' 处，补齐等级 ' + grades + ' 处，图片存储 ' + photos + ' 张，图片失败 ' + photosFailed + ' 张，缺少来源 ' + noSource + ' 处，失败 ' + failed + ' 次';
    try {
      while (true) {
        try {
          const params = new URLSearchParams({ limit: '1' });
          if (cursor) params.set('cursor', cursor);
          const result = await api('/scenic-spots/provider-content/backfill?' + params, { method: 'POST', signal: controller.signal });
          if (controller.signal.aborted) return;
          scanned += result.scanned || 0; synced += result.synced || 0;
          coordinates += result.coordinates || 0; grades += result.grades || 0;
          photos += result.photos_cached || 0; photosFailed += result.photos_failed || 0;
          noSource += result.no_source || 0; failed += result.failed || 0;
          progress.textContent = '供应商资料同步：' + summary();
          if (!result.has_more) break;
          cursor = result.next_cursor || '';
          if (!cursor) break;
        } catch (error) {
          if (controller.signal.aborted) return;
          errorMessage = error.message;
          break;
        }
      }
      await Promise.all([loadList(), loadStats()]);
      progress.textContent = errorMessage ? '同步中断：' + errorMessage + '。' + summary() : '同步完成 · ' + summary();
    } finally { providerSyncController = null; }
  }

  function fillForm(spot) {
    abortDescriptionGeneration();
    baselineFormSnapshot=null;
    $('deleteSpotError').hidden=true;
    state.current=spot;if(!$('detailModal').open)$('detailModal').showModal();$('detailTitle').textContent=state.newSpot?'新建景点':(spot.name||'待补充名称');
    $('aiDescriptionCandidate').hidden=true;$('aiDescriptionCandidateText').textContent='';delete $('descriptionInput').dataset.aiTaskId;delete $('aiDescriptionCandidateText').dataset.aiTaskId;
    $('detailMeta').textContent=spot.id?'内部 ID：'+spot.id:'保存后生成内部景点 ID';showEditMode(spot);
    $('nameInput').value=spot.name||'';$('categoryInput').value=spot.category||'';$('addressInput').value=spot.address||'';$('descriptionInput').value=spot.description||'';$('scenicGradeInput').value=spot.scenic_grade||'';$('scenicGradeHint').textContent=spot.scenic_grade_source==='manual'?'人工维护，自动采集不会覆盖':spot.scenic_grade_status==='synced'?'来自高德':spot.scenic_grade_status==='unavailable'?'暂无可用等级信息':spot.scenic_grade_status==='failed'?'等级采集失败，后续同步时重试':'保存后自动采集';
    const cities=spotCities(spot);$('cityInfo').textContent=cities.length?cities.join('、'):'暂无';
    releaseScenicMap();
    resetLocationDraft(spot);
    $('newCityFields').hidden = !state.newSpot;
    $('poiDraftPanel').hidden = true;
    $('providerPhotoPanel').hidden = true;
    $('providerPhotoCandidates').replaceChildren();
    $('copySpotIdBtn').disabled = !spot.id;
    if (state.newSpot) {
      populateRegionSelectors(spot.city_code || '');
      openScenicMap();
    }
    $('providerNameHint').textContent='';$('providerCategoryHint').textContent='';$('providerAddressHint').textContent='';$('providerDescriptionHint').textContent='';
    clearPhotoPreview();
    if (state.newSpot) photoEditor.load(spot.photos || []);
    ScenicGallery.open(spot.id, spot.photos, {photoURL, canLeave: canLeavePhotos, focusEditor: focusPhotoEditor});
    captureFormBaseline();
  }
  function resetLocationDraft(spot) {
    state.pendingCoordinates = suggestedMapAddress = null;
    const lat = Number(spot.latitude), lng = Number(spot.longitude);
    const hasCoordinates = Number.isFinite(lat) && Number.isFinite(lng) && lat !== 0 && lng !== 0;
    renderCoordinateInfo();
    $('coordinateMapError').hidden = true;
    $('coordinateMapImage').hidden = !hasCoordinates || !spot.id;
    $('coordinateMapImage').removeAttribute('src');
    $('chooseMapLocationBtn').textContent = hasCoordinates ? '重新选点' : '选择位置';
    $('resetMapLocationBtn').hidden = true;
  }
  function toGCJ02(lat,lng,system){if(system!=='WGS84')return{lat,lng};const inside=lng>=72.004&&lng<=137.8347&&lat>=0.8293&&lat<=55.8271;if(!inside)return{lat,lng};let x=lng-105,y=lat-35,a=-100+2*x+3*y+.2*y*y+.1*x*y+.2*Math.sqrt(Math.abs(x));a+=(20*Math.sin(6*x*Math.PI)+20*Math.sin(2*x*Math.PI))*2/3;a+=(20*Math.sin(y*Math.PI)+40*Math.sin(y/3*Math.PI))*2/3;a+=(160*Math.sin(y/12*Math.PI)+320*Math.sin(y*Math.PI/30))*2/3;let b=300+x+2*y+.1*x*x+.1*x*y+.1*Math.sqrt(Math.abs(x));b+=(20*Math.sin(6*x*Math.PI)+20*Math.sin(2*x*Math.PI))*2/3;b+=(20*Math.sin(x*Math.PI)+40*Math.sin(x/3*Math.PI))*2/3;b+=(150*Math.sin(x/12*Math.PI)+300*Math.sin(x/30*Math.PI))*2/3;const rad=lat/180*Math.PI,magic=1-.00669342162296594323*Math.sin(rad)**2,root=Math.sqrt(magic);return{lat:lat+a*180/((6378245*(1-.00669342162296594323))/(magic*root)*Math.PI),lng:lng+b*180/(6378245/root*Math.cos(rad)*Math.PI)};}
  function loadAMapSDK(config){if(window.AMap)return Promise.resolve(window.AMap);if(state.mapSDKPromise)return state.mapSDKPromise;state.mapSDKPromise=new Promise((resolve,reject)=>{window._AMapSecurityConfig={serviceHost:window.location.origin+config.service_host};const script=document.createElement('script');script.src='https://webapi.amap.com/maps?v=2.0&key='+encodeURIComponent(config.key)+'&plugin=AMap.Scale,AMap.ToolBar';script.onload=()=>window.AMap?resolve(window.AMap):reject(new Error('高德地图 SDK 未就绪'));script.onerror=()=>reject(new Error('高德地图 SDK 加载失败'));document.head.appendChild(script);});return state.mapSDKPromise;}
  function loadAMapPlugin(name){if(window.AMap&&window.AMap[name])return Promise.resolve(window.AMap[name]);if(state.amapPluginPromises[name])return state.amapPluginPromises[name];state.amapPluginPromises[name]=new Promise((resolve,reject)=>{if(!window.AMap){reject(new Error('高德地图未就绪'));return;}window.AMap.plugin(['AMap.'+name],()=>window.AMap[name]?resolve(window.AMap[name]):reject(new Error('高德地图插件不可用：'+name)));});return state.amapPluginPromises[name];}
  function setMapSelectionMode(enabled) {
    state.selectingMapLocation = enabled;
    $('coordinateMapCanvas').classList.toggle('selecting-location', enabled);
    $('chooseMapLocationBtn').textContent = enabled ? '取消选点'
      : state.mapOriginalPosition?.hasCoordinates ? '重新选点' : '选择位置';
    $('coordinateMapActionHint').textContent = enabled
      ? state.newSpot ? '点击地图查找附近景点' : '点击地图上的新位置'
      : '';
  }

  function coordinateLabel(lat, lng, system) {
    return lat.toFixed(6) + '，' + lng.toFixed(6) + ' · ' + (system || '未知坐标系');
  }

  function renderCoordinateInfo() {
    const spot = state.current, pending = state.pendingCoordinates;
    const lat = Number(spot.latitude), lng = Number(spot.longitude);
    const hasCoordinates = Number.isFinite(lat) && Number.isFinite(lng) && lat !== 0 && lng !== 0;
    $('coordinateInfo').textContent = hasCoordinates
      ? (pending ? '已保存坐标 · ' : '坐标 · ') + coordinateLabel(lat, lng, spot.coordinate_system)
      : '尚未设置坐标';
    const info = $('pendingCoordinateInfo');
    info.textContent = pending ? '新位置待保存 · ' + coordinateLabel(pending.latitude, pending.longitude, pending.coordinate_system) : '';
    info.hidden = !pending;
  }

  function updateMapMarker(lat,lng){if(!state.mapMarker){state.mapMarker=new window.AMap.Marker({position:[lng,lat],draggable:false});state.map.add(state.mapMarker);}else{state.mapMarker.setPosition([lng,lat]);}}
  async function loadRegions(){if(state.regions)return state.regions;const items=await api('/cities');state.regions=items||[];return state.regions;}
  function populateCityOptions(provinceCode,selectedCode){const cities=(state.regions||[]).filter(item=>item.level==='city'&&item.province_code===provinceCode);const select=$('newCitySelect');select.replaceChildren(new Option('选择城市',''));cities.forEach(item=>select.add(new Option(item.name,item.code)));select.disabled=!provinceCode;if(selectedCode&&cities.some(item=>item.code===selectedCode))select.value=selectedCode;}
  function populateRegionSelectors(cityCode){loadRegions().then(items=>{const provinces=items.filter(item=>item.level==='province');const city=items.find(item=>item.code===cityCode&&item.level==='city');const provinceCode=city?city.province_code:(provinces.some(item=>item.code===cityCode)?cityCode:'');const provinceSelect=$('newProvinceSelect');provinceSelect.replaceChildren(new Option('选择省份',''));provinces.forEach(item=>provinceSelect.add(new Option(item.name,item.code)));provinceSelect.value=provinceCode;populateCityOptions(provinceCode,city?city.code:'');AdminRegionPicker.enhance(provinceSelect,$('newCitySelect'),items,{label:'景点所在地',allowAll:false});const region=items.find(item=>item.code===(cityCode||provinceCode));if(region){updateCurrentCity(region);focusRegion(region.code);}}).catch(error=>toast('城市选项加载失败：'+error.message,'danger'));}
  function selectedRegion(){const province=$('newProvinceSelect').value,city=$('newCitySelect').value,items=state.regions||[];return items.find(item=>item.code===(city||province))||null;}
  function updateCurrentCity(region){if(!state.current)return;state.current.city_code=region?region.code:'';state.current.city_name=region?region.name:'';$('cityInfo').textContent=region?region.name:'暂无';updateSaveButton();}
  function focusRegion(code) {
    const map = state.map;
    if (!map || !code) return;
    const isCurrent = () => state.map === map && selectedRegion()?.code === code;
    loadAMapPlugin('DistrictSearch').then(DistrictSearch => {
      if (!isCurrent()) return;
      const search = state.districtSearch ||= new DistrictSearch({subdistrict: 0, extensions: 'base'});
      search.search(code, (status, result) => {
        if (!isCurrent() || status !== 'complete') return;
        const center = result.districtList?.[0]?.center;
        if (center) {
          map.setZoom(code.endsWith('0000') ? 7 : 11);
          map.setCenter([center.lng, center.lat]);
        }
      });
    }).catch(error => {
      if (isCurrent()) toast('无法定位行政区：' + error.message, 'warning');
    });
  }

  async function chooseRegionFromAddress(component) {
    const spot = state.current, position = state.pendingCoordinates;
    const previousRegion = selectedRegion()?.code;
    const items = await loadRegions();
    if (state.current !== spot || !$('detailModal').open || !state.newSpot ||
        state.pendingCoordinates !== position || selectedRegion()?.code !== previousRegion) return;
    const clean = value => (value || '').replace(/(省|市|自治区|壮族自治区|回族自治区|维吾尔自治区|特别行政区)$/, '');
    const provinceName = clean(component.province || '');
    const cityName = clean(typeof component.city === 'string' ? component.city : '') || clean(component.district || '');
    const province = items.find(item => item.level === 'province' && clean(item.name) === provinceName);
    if (!province) return;
    $('newProvinceSelect').value = province.code;
    populateCityOptions(province.code);
    const city = items.find(item => item.level === 'city' && item.province_code === province.code && clean(item.name) === cityName);
    if (city) $('newCitySelect').value = city.code;
    updateCurrentCity(city || province);
  }
  function providerAddress(value){if(Array.isArray(value))return value.filter(Boolean).map(providerAddress).join('');if(typeof value==='string')return value;if(value&&typeof value==='object')return providerAddress(value.text||value.content||value.name||'');return '';}
  function poiLocation(poi){const location=poi&&poi.location;if(!location)return null;if(Array.isArray(location))return{lng:Number(location[0]),lat:Number(location[1])};if(typeof location.getLng==='function')return{lng:Number(location.getLng()),lat:Number(location.getLat())};if(typeof location.lng==='number'&&typeof location.lat==='number')return{lng:location.lng,lat:location.lat};if(typeof location==='string'){const parts=location.split(',').map(Number);if(parts.length===2)return{lng:parts[0],lat:parts[1]};}return null;}
  function distanceLabel(poi){if(Number.isFinite(Number(poi.distance)))return Number(poi.distance)<1000?Math.round(Number(poi.distance))+' 米':(Number(poi.distance)/1000).toFixed(1)+' 公里';const location=poiLocation(poi),point=state.poiSearchPoint;if(!location||!point)return'';const rad=value=>value*Math.PI/180,dLat=rad(location.lat-point.lat),dLng=rad(location.lng-point.lng),a=Math.sin(dLat/2)**2+Math.cos(rad(point.lat))*Math.cos(rad(location.lat))*Math.sin(dLng/2)**2;const meters=6371000*2*Math.atan2(Math.sqrt(a),Math.sqrt(1-a));return meters<1000?Math.round(meters)+' 米':(meters/1000).toFixed(1)+' 公里';}
  function poiPhotoList(poi){return(poi&&Array.isArray(poi.photos)?poi.photos:[]).map(photo=>{let url=providerAddress(photo.url||photo.photo_url||'');if(/^http:\/\//i.test(url))url=url.replace(/^http:/i,'https:');return{url,title:providerAddress(photo.title||photo.name||'')};}).filter(photo=>/^https:\/\//i.test(photo.url)).slice(0,12);}
  function makePOIDraft(poi,base){const location=poiLocation(poi)||(base&&base.location)||state.poiSearchPoint;const sourceID=String(poi.id||poi.uid||poi.pguid||(base&&base.sourceID)||'').trim();const photos=poiPhotoList(poi);return{sourceID,name:providerAddress(poi.name)||base&&base.name||'',category:providerAddress(poi.type)||base&&base.category||'',description:providerAddress(poi.description||poi.introduction||poi.intro||poi.summary)||base&&base.description||'',address:providerAddress(poi.address)||base&&base.address||'',location,province:providerAddress(poi.pname||poi.province)||base&&base.province||'',city:providerAddress(poi.cityname||poi.city)||base&&base.city||'',district:providerAddress(poi.adname||poi.district)||base&&base.district||'',photos:photos.length?photos:base&&base.photos||[]};}
  function renderPOIDraft(){const draft=state.poiDraft;if(!draft){$('poiDraftPanel').hidden=true;return;}$('poiDraftPanel').hidden=false;$('poiDraftName').textContent=draft.name||'供应商未提供';$('poiDraftCategory').textContent=draft.category||'供应商未提供';$('poiDraftDescription').textContent=draft.description||'高德未提供简介';$('poiDraftAddress').textContent=draft.address||'未提供';$('poiDraftLocation').textContent=(draft.location?Number(draft.location.lat).toFixed(6)+'，'+Number(draft.location.lng).toFixed(6):'无坐标')+(draft.sourceID?' · '+draft.sourceID:' · 无 POI ID');const panel=$('providerPhotoPanel'),host=$('providerPhotoCandidates');host.replaceChildren();panel.hidden=!draft.photos.length;draft.photos.forEach(photo=>{const card=document.createElement('div');card.className='scenic-provider-photo-card';const image=document.createElement('img');image.loading='lazy';image.src=photo.url;image.alt=photo.title||draft.name||'高德景点图片';const caption=document.createElement('small');caption.textContent=photo.title||'高德景点图片';card.append(image,caption);host.appendChild(card);});$('applyPoiDraftBtn').textContent=draft.photos.length?'一键代入资料及 '+draft.photos.length+' 张图片':'一键代入资料';}
  function selectNearbyPOI(poi){if(!AdminAccess.can('scenic_spots',true))return;if(!poi||!state.poiSearchPoint)return;const id=String(poi.id||poi.uid||poi.pguid||'').trim(),existing=id&&state.list.find(spot=>(spot.sources||[]).some(source=>source.provider==='amap'&&source.provider_id===id&&source.status!=='disabled'));if(existing){toast('这个高德 POI 已在景点目录中：'+(existing.name||existing.id),'warning');return;}state.poiDraft=makePOIDraft(poi);renderPOIDraft();if(!id||!state.placeSearch)return;const selectedID=id;state.placeSearch.getDetails(id,(status,result)=>{if(!state.poiDraft||state.poiDraft.sourceID!==selectedID||status!=='complete')return;const details=result&&result.poiList&&result.poiList.pois&&result.poiList.pois[0];if(!details)return;state.poiDraft=makePOIDraft(details,state.poiDraft);renderPOIDraft();});}
  function selectBaseMapPOI(event){if(!state.newSpot||!event||!event.lnglat)return;const point={lat:Number(event.lnglat.getLat()),lng:Number(event.lnglat.getLng())};if(!Number.isFinite(point.lat)||!Number.isFinite(point.lng))return;const id=String(event.id||'').trim();state.poiSearchPoint=point;state.selectingMapLocation=false;$('coordinateMapCanvas').classList.remove('selecting-location');$('poiCandidatePanel').hidden=false;$('poiCandidateTitle').textContent=id?'正在读取所点击景点资料…':'正在查找附近景点…';$('poiCandidateList').replaceChildren();$('coordinateMapActionHint').textContent='已选中地图景点，资料加载后可在备选区一键代入。';if(!id){searchNearbyPOIs(point.lat,point.lng);return;}loadAMapPlugin('PlaceSearch').then(PlaceSearch=>{if(state.poiSearchPoint!==point)return;if(!state.placeSearch)state.placeSearch=new PlaceSearch({pageSize:10,pageIndex:1,extensions:'all'});state.placeSearch.getDetails(id,(status,result)=>{if(state.poiSearchPoint!==point)return;const poi=status==='complete'&&result&&result.poiList&&result.poiList.pois&&result.poiList.pois[0];if(poi){state.poiDraft=makePOIDraft(poi,{sourceID:id,name:event.name||'',location:point});renderPOIDraft();$('poiCandidateTitle').textContent='地图景点资料已就绪';return;}searchNearbyPOIs(point.lat,point.lng);});}).catch(()=>searchNearbyPOIs(point.lat,point.lng));}
  function applyPOIDraft(){const draft=state.poiDraft;if(!draft)return;if(draft.sourceID){const existing=state.list.find(spot=>(spot.sources||[]).some(source=>source.provider==='amap'&&source.provider_id===draft.sourceID&&source.status!=='disabled'));if(existing){toast('这个高德 POI 已在景点目录中：'+(existing.name||existing.id),'warning');return;}}$('nameInput').value=draft.name||'';$('categoryInput').value=draft.category||'';$('descriptionInput').value=draft.description||'';$('addressInput').value=draft.address||'';if(draft.location){updateMapMarker(draft.location.lat,draft.location.lng);setPendingCoordinates(draft.location.lat,draft.location.lng);}state.current.sources=draft.sourceID?[{provider:'amap',provider_id:draft.sourceID,status:'active'}]:[];chooseRegionFromAddress({province:draft.province,city:draft.city,district:draft.district}).catch(error=>toast('省市识别失败：'+error.message,'warning'));const existingURLs=new Set(Array.from($('photosBox').querySelectorAll('.scenic-photo-item')).map(card=>card.dataset.url));draft.photos.forEach((photo,index)=>{if(existingURLs.has(photo.url))return;const id='amap-photo-'+Date.now().toString(36)+'-'+index+'-'+Math.random().toString(36).slice(2,7);addPhotoCard({id,url:photo.url,caption:photo.title||'',provider:'amap',source_url:'https://www.amap.com/'});existingURLs.add(photo.url);});if(state.placeSearch)state.placeSearch.clear();state.poiSearchPoint=null;state.poiDraft=null;$('poiCandidatePanel').hidden=true;$('coordinateMapActionHint').textContent=draft.sourceID?'已代入高德景点资料并关联 POI ID。':'已代入景点资料。';updateSaveButton();}
  function useClickedMapLocation(){const point=state.poiSearchPoint;if(!point)return;updateMapMarker(point.lat,point.lng);setPendingCoordinates(point.lat,point.lng);state.current.sources=[];state.poiDraft=null;if(state.placeSearch)state.placeSearch.clear();state.poiSearchPoint=null;$('poiCandidatePanel').hidden=true;$('coordinateMapActionHint').textContent='已使用地图坐标；可手动填写景点名称。';reverseGeocode(point.lat,point.lng);}
  function searchNearbyPOIs(lat,lng){if(!AdminAccess.can('scenic_spots',true))return;const point={lat:Number(lat),lng:Number(lng)};state.poiSearchPoint=point;$('poiCandidatePanel').hidden=false;$('poiCandidateTitle').textContent='正在查找附近高德景点…';$('poiCandidateList').replaceChildren();loadAMapPlugin('PlaceSearch').then(PlaceSearch=>{if(!state.map||state.poiSearchPoint!==point)return;if(state.placeSearch)state.placeSearch.clear();state.placeSearch=new PlaceSearch({map:state.map,pageSize:10,pageIndex:1,extensions:'all',type:'110000',autoFitView:false,showCover:false});state.placeSearch.on('markerClick',event=>selectNearbyPOI(event.data));state.placeSearch.searchNearBy('风景名胜',[lng,lat],2000,(status,result)=>{if(state.poiSearchPoint!==point)return;const pois=status==='complete'&&result&&result.poiList&&result.poiList.pois||[];const host=$('poiCandidateList');host.replaceChildren();if(!pois.length){$('poiCandidateTitle').textContent='附近没有匹配的高德景点';return;}$('poiCandidateTitle').textContent='附近高德景点 · '+pois.length+' 个';pois.forEach(poi=>{const button=document.createElement('button');button.type='button';button.className='scenic-poi-item';const info=document.createElement('span'),name=document.createElement('strong'),detail=document.createElement('small');name.textContent=poi.name||'未命名景点';detail.textContent=[poi.type,providerAddress(poi.address)].filter(Boolean).join(' · ');info.append(name,detail);const distance=document.createElement('span');distance.className='scenic-poi-distance';distance.textContent=distanceLabel(poi);button.append(info,distance);button.addEventListener('click',()=>selectNearbyPOI(poi));host.appendChild(button);});});}).catch(error=>{if(state.poiSearchPoint!==point)return;$('poiCandidateTitle').textContent='附近景点查询失败';toast('高德景点查询失败：'+error.message,'warning');});}
  function reverseGeocode(lat, lng) {
    if (!state.map) return;
    const spot = state.current, map = state.map, position = state.pendingCoordinates;
    const address = $('addressInput');
    const previous = address.value;
    const isCurrent = () => state.current === spot && state.map === map && state.pendingCoordinates === position;
    loadAMapPlugin('Geocoder').then(Geocoder => {
      if (!isCurrent()) return;
      new Geocoder({}).getAddress([lng, lat], (status, result) => {
        if (!isCurrent() || status !== 'complete' || !result.regeocode) return;
        if (address.value === previous && result.regeocode.formattedAddress) {
          if (!state.newSpot) {
            const original = suggestedMapAddress?.value === previous ? suggestedMapAddress.original : previous;
            suggestedMapAddress = { original, value: result.regeocode.formattedAddress };
          }
          address.value = result.regeocode.formattedAddress;
          updateSaveButton();
        }
        if (state.newSpot) chooseRegionFromAddress(result.regeocode.addressComponent || {}).catch(error => {
          if (isCurrent()) toast('省市识别失败：' + error.message, 'warning');
        });
      });
    }).catch(error => {
      if (isCurrent()) toast('地址解析暂不可用：' + error.message, 'warning');
    });
  }

  let mapController = null, selectWhenReady = false, suggestedMapAddress = null;
  function setMapExpanded(expanded) {
    $('scenicMapContent').hidden = !expanded;
    const toggle = $('toggleScenicMapBtn');
    toggle.setAttribute('aria-expanded', String(expanded));
    toggle.textContent = expanded ? '收起地图' : '查看地图';
  }

  function releaseScenicMap() {
    mapController?.abort();
    mapController = null;
    selectWhenReady = false;
    state.placeSearch?.clear();
    state.map?.destroy();
    state.map = state.mapMarker = state.placeSearch = state.districtSearch = null;
    state.mapOriginalPosition = state.poiSearchPoint = state.poiDraft = null;
    state.selectingMapLocation = false;
    $('coordinateMapCanvas').classList.remove('selecting-location');
    $('scenicMapContent').setAttribute('aria-busy', 'false');
    $('coordinateMapActions').hidden = true;
    $('poiCandidatePanel').hidden = true;
    setMapExpanded(false);
  }

  async function openScenicMap(selectLocation = false) {
    const spot = state.current;
    if (!spot || !$('detailModal').open) return;
    const wasOpen = !$('scenicMapContent').hidden;
    setMapExpanded(true);
    if (state.map) {
      state.map.resize();
      if (selectLocation) setMapSelectionMode(!wasOpen || !state.selectingMapLocation);
      return;
    }
    selectWhenReady ||= selectLocation;
    if (mapController) return;
    const controller = mapController = new AbortController();
    const isCurrent = () => !controller.signal.aborted && state.current === spot && $('detailModal').open;
    $('scenicMapContent').setAttribute('aria-busy', 'true');
    $('coordinateMap').hidden = false;
    $('coordinateMapError').hidden = true;
    $('coordinateMapHelp').hidden = !state.newSpot;
    if (!$('coordinateMapImage').hidden && spot.id) {
      $('coordinateMapImage').src = '/admin/api/scenic-spots/' + encodeURIComponent(spot.id) + '/map?v=' + encodeURIComponent(spot.version || '');
    }
    try {
      const config = await api('/scenic-spots/map-config', {signal: controller.signal});
      if (!isCurrent()) return;
      if (!config.configured) throw new Error('地图服务未配置');
      const AMap = await loadAMapSDK(config);
      if (!isCurrent()) return;
      const lat = Number(spot.latitude), lng = Number(spot.longitude);
      const hasCoordinates = Number.isFinite(lat) && Number.isFinite(lng) && lat !== 0 && lng !== 0;
      const center = hasCoordinates ? toGCJ02(lat, lng, spot.coordinate_system) : {lat: 35.8617, lng: 104.1954};
      const zoom = hasCoordinates ? 15 : 4;
      state.mapOriginalPosition = {hasCoordinates, mapLat: center.lat, mapLng: center.lng, zoom};
      state.map = new AMap.Map('coordinateMapCanvas', {zoom, center: [center.lng, center.lat], resizeEnable: true, scrollWheel: true});
      state.map.addControl(new AMap.Scale());
      state.map.addControl(new AMap.ToolBar({position: {right: '10px', top: '10px'}}));
      if (hasCoordinates) updateMapMarker(center.lat, center.lng);
      state.map.on('hotspotclick', selectBaseMapPOI);
      state.map.on('click', event => {
        if (!state.selectingMapLocation) return;
        const lat = event.lnglat.getLat(), lng = event.lnglat.getLng();
        updateMapMarker(lat, lng);
        $('resetMapLocationBtn').hidden = false;
        setMapSelectionMode(false);
        if (state.newSpot) searchNearbyPOIs(lat, lng);
        else {
          setPendingCoordinates(lat, lng);
          reverseGeocode(lat, lng);
        }
      });
      setMapSelectionMode(selectWhenReady);
      $('coordinateMapActions').hidden = false;
      if (state.newSpot && selectedRegion()) focusRegion(selectedRegion().code);
    } catch (error) {
      if (isCurrent()) {
        $('coordinateMapError').textContent = error.message || '地图暂时无法加载';
        $('coordinateMapError').hidden = false;
      }
    } finally {
      if (mapController === controller) {
        mapController = null;
        selectWhenReady = false;
        $('scenicMapContent').setAttribute('aria-busy', 'false');
      }
    }
  }

  function toggleScenicMap() {
    if ($('scenicMapContent').hidden) {
      openScenicMap();
      return;
    }
    if (mapController) releaseScenicMap();
    else {
      if (state.map) setMapSelectionMode(false);
      setMapExpanded(false);
    }
  }

  function setPendingCoordinates(lat, lng) {
    state.pendingCoordinates = {latitude: lat, longitude: lng, coordinate_system: 'GCJ02'};
    $('resetMapLocationBtn').hidden = false;
    renderCoordinateInfo();
    updateSaveButton();
  }

  function resetMapLocation() {
    if (!state.map || !state.mapOriginalPosition) return;
    const original = state.mapOriginalPosition;
    state.pendingCoordinates = null;
    const address = $('addressInput');
    if (suggestedMapAddress?.value === address.value) address.value = suggestedMapAddress.original;
    suggestedMapAddress = null;
    state.poiDraft = state.poiSearchPoint = null;
    setMapSelectionMode(false);
    state.placeSearch?.clear();
    $('poiDraftPanel').hidden = $('poiCandidatePanel').hidden = true;
    if (original.hasCoordinates) updateMapMarker(original.mapLat, original.mapLng);
    else if (state.mapMarker) {
      state.map.remove(state.mapMarker);
      state.mapMarker = null;
    }
    state.map.setZoom(original.zoom);
    state.map.setCenter([original.mapLng, original.mapLat]);
    renderCoordinateInfo();
    $('resetMapLocationBtn').hidden = true;
    $('chooseMapLocationBtn').focus();
    updateSaveButton();
  }

  function loadSpot(id, button) {
    return AdminUI.runOnce('scenic-spot-detail', async function () {
      if (state.saving || $('detailModal').open) return;
      const owner = state.current, version = ++detailLoadVersion;
      if (detailController) detailController.abort();
      const controller = detailController = new AbortController();
      const label = button && button.textContent;
      if (button) { button.disabled = true; button.textContent = '加载中…'; }
      try {
        const spot = await api('/scenic-spots/' + encodeURIComponent(id), { signal: controller.signal });
        if (controller.signal.aborted || state.saving || photoEditor.busy || !state.newSpot && photoEditor.pending || version !== detailLoadVersion || state.current !== owner) return;
        state.newSpot = false;
        fillForm(spot);
      } catch (error) { if (!controller.signal.aborted && version === detailLoadVersion) toast(error.message, 'danger'); }
      finally {
        if (detailController === controller) detailController = null;
        if (button) { button.disabled = false; button.textContent = label; }
      }
    });
  }

  let detailLoadVersion = 0, detailController = null;

  const photoEditor = new AdminPhotoEditor($('photosBox'), {
    module: 'scenic_spots', label: '景点图片', max: 30, captionMax: 255,
    saveStatusHost: $('scenicPhotoSaveStatus'),
    editable: () => AdminAccess.can('scenic_spots', true),
    ready: () => !!state.current?.id && !state.newSpot,
    uploadURL: () => state.current?.id ? '/admin/api/scenic-spots/' + encodeURIComponent(state.current.id) + '/photos?draft=1' : null,
    photoURL,
    savePhotos: (photos, base, signal) => api('/scenic-spots/' + encodeURIComponent(state.current.id) + '/photos', {
      method: 'PUT', headers: { 'Content-Type': 'application/json' }, signal,
      body: JSON.stringify({ expected_version: state.current.version, photos })
    }),
    photosFromResult: spot => spot.photos || [],
    photosSaved: spot => {
      if (state.current?.id !== spot.id) return;
      Object.assign(state.current, { photos: spot.photos || [], version: spot.version, manual_edited: spot.manual_edited, updated_at: spot.updated_at, updated_by: spot.updated_by });
      ScenicGallery.setCatalog(state.current.photos);
      showEditMode(state.current);
      const listed = state.list.find(item => item.id === spot.id);
      if (listed) {
        listed.photo_count = (spot.photos || []).length;
        listed.edit_mode = isManual(state.current) ? 'manual' : 'automatic';
      }
      loadList();
    },
    changed: updateSaveButton,
    stateChanged: updateSaveButton
  });
  function clearPhotoPreview() {
    photoEditor.dispose();
    $('photosBox').replaceChildren();
    $('scenicPhotoSaveStatus').replaceChildren();
  }
  function addPhotoCard(photo) {
    photoEditor.addPhoto(photo);
    ScenicGallery.setCatalog(photoEditor.photos);
  }
  function focusPhotoEditor(target) {
    if (!$('photosBox').hasChildNodes()) photoEditor.load(state.current.photos || []);
    if (target === 'upload') {
      $('photosBox').querySelector('input[type=file]')?.click();
      return;
    }
    if (!target) return;
    const card = Array.from($('photosBox').querySelectorAll('.scenic-photo-item')).find(item =>
      item.dataset.url === target.url && (!target.id || item.dataset.photoId === target.id));
    if (!card) return;
    card.scrollIntoView({block:'nearest'});
    const field = card.querySelector('input:not(:disabled), .admin-photo-download:not([hidden])');
    field?.focus({preventScroll:true});
  }
  function currentPayload() {
    return Object.assign({}, state.current || {}, state.pendingCoordinates || {}, {
      name: $('nameInput').value.trim(), category: $('categoryInput').value.trim(),
      scenic_grade: $('scenicGradeInput').value, address: $('addressInput').value.trim(),
      description: $('descriptionInput').value.trim(), photos: state.newSpot ? photoEditor.photos : state.current?.photos || []
    });
  }
  function formSnapshot() {
    const payload = currentPayload();
    return {
      fields: [payload.name, payload.category, payload.scenic_grade, payload.address, payload.description,
        payload.city_code || '', payload.latitude ?? null, payload.longitude ?? null, payload.coordinate_system || ''],
      sources: (payload.sources || []).map(source => [source.provider || '', source.provider_id || '', source.status || ''])
    };
  }
  function updateSaveButton() {
    const button = $('saveBtn');
    button.disabled = state.saving || photoEditor.busy || !hasUnsavedForm();
    button.textContent = state.newSpot ? '保存并继续添加图片' : '保存景点资料';
    const remove = $('deleteSpotBtn');
    remove.hidden = state.newSpot || !state.current?.id || state.current.status !== 'active';
    remove.disabled = state.saving || photoEditor.busy;
  }
  function captureFormBaseline() { baselineFormSnapshot = JSON.stringify(formSnapshot()); updateSaveButton(); }
  function hasUnsavedForm() {
    return baselineFormSnapshot !== null && JSON.stringify(formSnapshot()) !== baselineFormSnapshot;
  }

  function canLeavePhotos() {
    if (document.activeElement?.closest('#photosBox')) document.activeElement.blur();
    if (photoEditor.busy || !state.newSpot && photoEditor.pending) {
      toast('图片尚未保存完成，请等待、重试或放弃本地图片修改。', 'warning'); return false;
    }
    return true;
  }

  function closeDetail() {
    const modal = $('detailModal'), discard = $('discardScenicDialog');
    if (!modal.open || discard.open || state.saving || !canLeavePhotos()) return;
    if (hasUnsavedForm() || (state.newSpot && photoEditor.pending)) {
      discard.returnValue = '';
      discard.showModal();
      return;
    }
    modal.close();
  }
  $('discardScenicDialog').addEventListener('close', event => {
    if (event.target.returnValue === 'discard') $('detailModal').close();
  });

  async function save() {
    if (state.saving || $('saveBtn').disabled) return;
    if (state.newSpot && state.poiDraft) { toast('先点击“一键代入资料”，或按此坐标新建。', 'warning'); return; }
    const owner = state.current;
    state.saving = true; $('detailPanel').inert = true; updateSaveButton();
    try {
      let spot;
      if (state.newSpot) {
        spot = await api('/scenic-spots', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(Object.assign({},currentPayload(),{ai_description_task_id:$('descriptionInput').dataset.aiTaskId||undefined})) });
        if (state.current !== owner) return;
        state.newSpot = false; fillForm(spot);
        await Promise.all([loadList(), loadStats()]);
        toast('基本信息已保存，现在可以添加图片。', 'success');
        return;
      }
      spot = await api('/scenic-spots/' + encodeURIComponent(state.current.id), {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ expected_version: state.current.version, spot: currentPayload(), ai_description_task_id:$('descriptionInput').dataset.aiTaskId||undefined })
      });
      state.current = spot; state.newSpot = false;
      const hasPendingPhotos = photoEditor.pending;
      if (hasPendingPhotos) {
        releaseScenicMap();
        resetLocationDraft(spot);
        captureFormBaseline();
      }
      else { clearPhotoPreview(); releaseScenicMap(); $('detailModal').close(); }
      await Promise.all([loadList(), loadStats()]);
      toast(hasPendingPhotos ? '基本资料已保存，图片修改仍需处理。' : '保存成功', 'success');
    } catch (error) { toast(error.message, 'danger'); }
    finally { state.saving = false; $('detailPanel').inert = false; updateSaveButton(); }
  }

  async function deleteSpot() {
    const spot = state.current;
    if (state.saving || photoEditor.busy || state.newSpot || !spot?.id || spot.status !== 'active' || !AdminAccess.can('scenic_spots', true)) return;
    const modal = $('detailModal'), scrollTop = $('detailPanel').scrollTop;
    state.saving = true;
    updateSaveButton();
    $('deleteSpotError').hidden = true;
    try {
      // 关闭当前详情，再打开共享确认框，取消后恢复原编辑器。
      modal.close();
      const confirmed = await window.AdminUI.confirm({
        title: '归档景点',
        message: '确认归档景点“' + (spot.name || spot.id) + '”（' + spot.id + '）？归档会从目的地目录和客户端隐藏该景点，并保留关联轨迹、图片及历史记录。当前未保存的修改将丢弃。',
        confirmText: '归档景点',
        danger: true
      });
      await new Promise(resolve => window.setTimeout(resolve, 350));
      if (state.current !== spot) return;
      if (!modal.open) modal.showModal();
      $('detailPanel').scrollTop = scrollTop;
      if (!confirmed) return;
      await api('/scenic-spots/' + encodeURIComponent(spot.id) + '/status', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ status: 'archived', expected_version: spot.version })
      });
      if (state.current === spot) {
        modal.close();
        state.current = null;
        baselineFormSnapshot = null;
        clearPhotoPreview();
        releaseScenicMap();
      }
      const loadedCount = state.list.length;
      state.list = state.list.filter(item => item.id !== spot.id);
      state.listTotal = Math.max(0, state.listTotal - (loadedCount - state.list.length));
      renderList();
      const url = new URL(window.location.href);
      if (url.searchParams.get('spot_id') === spot.id) {
        url.searchParams.delete('spot_id');
        window.history.replaceState(null, '', url);
      }
      toast('景点已归档', 'success');
      loadList();
      loadStats();
    } catch (error) {
      const message = error.status === 409
        ? '景点资料已变化，请关闭详情后重新打开，再确认归档。'
        : '归档失败：' + error.message;
      if (state.current === spot) {
        if (!modal.open) modal.showModal();
        $('deleteSpotError').textContent = message;
        $('deleteSpotError').hidden = false;
      } else toast(message, 'danger');
    } finally {
      state.saving = false;
      updateSaveButton();
    }
  }
  async function generateScenicDescription() {
    if(aiDescriptionController||!AdminAccess.can('scenic_spots',true))return;
    const spot=currentPayload();if(!spot.name){toast('请先填写景点名称','warning');return;}
    const owner=state.current, original=JSON.stringify(formSnapshot()),controller=aiDescriptionController=new AbortController();
    const button=$('generateDescriptionBtn'),hint=$('providerDescriptionHint');
    $('aiDescriptionCandidate').hidden=true;$('aiDescriptionCandidateText').textContent='';delete $('aiDescriptionCandidateText').dataset.aiTaskId;
    button.disabled=true;button.setAttribute('aria-disabled','true');hint.textContent = '正在查询景点简介…';
    try{
      const result=await api('/scenic-spots/description/generate',{method:'POST',headers:{'Content-Type':'application/json'},signal:controller.signal,body:JSON.stringify(spot)});
      if(controller.signal.aborted||state.current!==owner||!$('detailModal').open||state.saving)return;
      if(JSON.stringify(formSnapshot())!==original){hint.textContent='生成期间资料有修改，本次结果未覆盖草稿，可在 AI 使用中查看记录。';return;}
      if(!result.description){hint.textContent='没有查到足够可靠的介绍信息';toast('没有查到足够可靠的景点介绍','warning');return;}
      $('aiDescriptionCandidateText').textContent=result.description;$('aiDescriptionCandidateText').dataset.aiTaskId=result.task_id||'';$('aiDescriptionCandidate').hidden=false;hint.textContent='简介已生成，请确认后代入';
    }catch(error){if(!controller.signal.aborted&&state.current===owner){hint.textContent='查询失败：'+error.message;toast(error.message,'danger');}}
    finally{if(aiDescriptionController===controller){aiDescriptionController=null;button.disabled=false;button.removeAttribute('aria-disabled');}}
  }
  $('applyAiDescriptionBtn').addEventListener('click',()=>{const candidate=$('aiDescriptionCandidateText').textContent.trim();if(!candidate)return;$('descriptionInput').value=candidate;$('descriptionInput').dataset.aiTaskId=$('aiDescriptionCandidateText').dataset.aiTaskId||'';$('aiDescriptionCandidate').hidden=true;$('providerDescriptionHint').textContent='已代入简介，保存后写入景点资料';updateSaveButton();});
  async function copySpotId() {
    const id=state.current&&state.current.id;if(!id)return;
    try{if(navigator.clipboard&&navigator.clipboard.writeText){await navigator.clipboard.writeText(id);}else{const input=document.createElement('textarea');input.value=id;input.style.position='fixed';input.style.opacity='0';document.body.appendChild(input);input.select();const copied=document.execCommand('copy');input.remove();if(!copied)throw new Error('浏览器不支持复制');}toast('ID 复制成功','success');}
    catch(error){toast('复制失败，请手动复制：'+id,'danger');}
  }

  const liveSearch = AdminSearch.bind([$('searchInput')], loadList, () => {
    listController?.abort();
    $('loadMoreSpotsBtn').disabled = true;
  });
  $('searchInput').addEventListener('keydown', event => {
    if (event.key === 'Enter' && !event.isComposing) loadList();
  });
  $('searchBtn').addEventListener('click', () => loadList());
  ['missingFilter', 'statusFilter', 'cityFilter'].forEach(id => $(id).addEventListener('change', () => loadList()));
  $('provinceFilter').addEventListener('change', () => {
    $('cityFilter').value = '';
    updateCityOptions();
    loadList();
  });
  $('showIncompleteBtn').addEventListener('click', () => filterMissing('any'));
  $('loadMoreSpotsBtn').addEventListener('click', () => loadList(true));
  $('refreshStatsBtn').addEventListener('click', loadStats);
  $('syncProviderBtn').addEventListener('click', () => AdminUI.runOnce('scenic-provider-sync', syncProviderContent));
  $('newProvinceSelect').addEventListener('change',()=>{const code=$('newProvinceSelect').value;populateCityOptions(code);const province=(state.regions||[]).find(item=>item.code===code);updateCurrentCity(province);focusRegion(code);});$('newCitySelect').addEventListener('change',()=>{const region=selectedRegion();updateCurrentCity(region);focusRegion(region&&region.code);});$('useClickedLocationBtn').addEventListener('click',useClickedMapLocation);$('applyPoiDraftBtn').addEventListener('click',applyPOIDraft);
  $('newBtn').addEventListener('click',()=>{if(state.saving||!canLeavePhotos())return;detailLoadVersion++;if(detailController)detailController.abort();state.newSpot=true;fillForm({status:'active',manual_edited:true});});$('closeDetailBtn').addEventListener('click',closeDetail);$('detailModal').addEventListener('click',event=>{if(event.target===$('detailModal'))closeDetail();});
  $('deleteSpotBtn').addEventListener('click',deleteSpot);
  $('detailModal').addEventListener('cancel', event => { event.preventDefault(); closeDetail(); });
  $('detailModal').addEventListener('close', () => {
    if (state.saving || $('detailModal').open) return;
    // A native close event can arrive after a click has started loading the next row.
    ScenicGallery.close();
    abortDescriptionGeneration();
    releaseScenicMap();
    clearPhotoPreview();
    baselineFormSnapshot = null;
  });
  window.addEventListener('pagehide', () => {
    ScenicGallery.close();
    detailController?.abort();
    listController?.abort();
    providerSyncController?.abort();
    abortDescriptionGeneration();
    releaseScenicMap();
    clearPhotoPreview();
  });
  window.addEventListener('beforeunload', event => {
    if (state.saving || ($('detailModal').open && (hasUnsavedForm() || photoEditor.pending || photoEditor.busy))) {
      event.preventDefault();
      event.returnValue = '';
    }
  });
  $('saveBtn').addEventListener('click',save);$('generateDescriptionBtn').addEventListener('click',event=>{event.preventDefault();if(event.currentTarget.getAttribute('aria-disabled')!=='true')generateScenicDescription();});$('copySpotIdBtn').addEventListener('click',copySpotId);$('resetMapLocationBtn').addEventListener('click',resetMapLocation);
  $('toggleScenicMapBtn').addEventListener('click', toggleScenicMap);
  $('chooseMapLocationBtn').addEventListener('click', () => {
    if (AdminAccess.can('scenic_spots', true)) openScenicMap(true);
  });
  ['nameInput','categoryInput','scenicGradeInput','addressInput','descriptionInput'].forEach(id=>$(id).addEventListener('input',updateSaveButton));
  $('relatedTracksModal').addEventListener('close', () => {
    if ($('relatedTracksModal').open) return;
    relatedRequest++;
    relatedController?.abort();
    relatedPanelController?.abort();
  });
  $('closeRelatedTracksBtn').addEventListener('click',()=>$('relatedTracksModal').close());$('relatedTracksModal').addEventListener('click',event=>{if(event.target===$('relatedTracksModal'))$('relatedTracksModal').close();});$('loadMoreRelatedTracksBtn').addEventListener('click',()=>loadRelatedTracks(true));
  loadFilterRegions();
  loadList();
  loadStats();
  const deepLinkSpotID=(new URLSearchParams(window.location.search).get('spot_id')||'').trim();
  if(deepLinkSpotID)loadSpot(deepLinkSpotID);
})();
