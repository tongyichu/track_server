const ScenicGallery = (() => {
  const $ = (id) => document.getElementById(id);
  const { node, button, tile } = WorkoutPhotos;
  const grid = $('scenicGalleryItems'),
    message = $('scenicGalleryMessage'),
    more = $('scenicGalleryMore');
  const choose = $('chooseScenicPhotos'),
    files = $('scenicGalleryFiles');
  const drawer = $('scenicCandidateDrawer'),
    drawerLayer = $('scenicCandidateLayer'),
    candidateGrid = $('scenicCandidateGrid'),
    selectPage = $('selectCandidatePage'),
    publish = $('publishScenicPhotos'),
    chosen = new Set();
  const dialog = $('scenicPhotoDetail'),
    image = $('scenicPhotoImage'),
    field = $('scenicPhotoCaption'),
    detailDownload = $('downloadScenicPhoto');
  const resetZoom = bindScenicPhotoZoom($('scenicZoomSurface'), image);
  const canWrite = () => AdminAccess.can('scenic_spots', true);
  const newPage = (visible = 24) => ({ items: [], cursor: '', loaded: false, error: '', visible });
  const isUser = (p) => !!p.track_id;
  const key = (p) => (isUser(p) ? 'user:' : 'catalog:') + p.id;
  const caption = (p) => (isUser(p) ? p.description : p.caption || p.title) || '';
  const size = (n) =>
    !n ? '' : n < 1024 ? n + ' B' : n < 1048576 ? +(n / 1024).toFixed(1) + ' KB' : +(n / 1048576).toFixed(1) + ' MB';
  const icon = (paths) =>
    '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">' +
    paths +
    '</svg>';
  const downIcon = icon('<path d="M12 3v12m-4-4 4 4 4-4M4 16v4h16v-4"/>');
  const gripIcon = icon('<path d="M9 5h.1M15 5h.1M9 12h.1M15 12h.1M9 19h.1M15 19h.1" stroke-width="3"/>');
  let session,
    catalog = [],
    order = [],
    pages,
    mode,
    count,
    includedCount,
    reading,
    writing,
    selected,
    dragKey,
    uploads = [];
  let facts = new Map(),
    infoQueue = [],
    infoActive = 0,
    downloading = new Set(),
    notice = '';
  const path = () => '/scenic-spots/' + encodeURIComponent(session.spot.id);
  const photoPath = (p) => path() + '/user-photos/' + encodeURIComponent(p.id);
  const src = (p) => (isUser(p) ? '/admin/api' + photoPath(p) + '/image' : session.photoURL(p.url));
  const knownSize = (p) => p.size_bytes || facts.get(src(p))?.size_bytes;
  const selectionLocked = () => !!writing || !!reading && !!pages.candidates.needsRefresh;

  function photos() {
    if (mode === 'candidates') return pages.candidates.items;
    const all = [...catalog, ...pages.included.items];
    const rank = new Map(order.map((id, i) => [id, i]));
    const position = (p) => rank.get(key(p)) ?? Number.MAX_SAFE_INTEGER;
    const sorted = all.sort((a, b) => position(a) - position(b));
    // Later catalog entries may come after a ranked user photo on the next page.
    const frontier = rank.get('user:' + pages.included.cursor);
    if (pages.included.cursor && frontier !== undefined) return sorted.filter((p) => position(p) <= frontier);
    return sorted;
  }
  function detailsFacts() {
    if (!selected) return;
    const p = selected;
    const dims = image.complete && image.naturalWidth ? image.naturalWidth + ' × ' + image.naturalHeight + ' px' : '';
    $('scenicPhotoFacts').textContent = [dims, size(knownSize(p))].filter(Boolean).join(' · ');
    detailDownload.disabled = downloading.has(src(p));
  }
  function downloadLabel(p) {
    return size(knownSize(p)) || (facts.get(src(p))?.unavailable ? '大小未知' : '…');
  }
  function updateSize(p) {
    const host = mode === 'candidates' ? candidateGrid : grid;
    const cell = Array.from(host.children).find((c) => c.dataset.key === key(p));
    const dl = cell?.querySelector('.gallery-download');
    if (dl) {
      dl.querySelector('span').textContent = downloadLabel(p);
      dl.disabled = downloading.has(src(p));
    }
    if (selected && key(selected) === key(p)) detailsFacts();
  }
  function pumpInfo() {
    while (infoActive < 3 && infoQueue.length) {
      const p = infoQueue.shift(),
        url = src(p),
        owner = session;
      infoActive++;
      let target;
      try {
        target = new URL(url, location.href);
      } catch {
        facts.set(url, { unavailable: true });
        infoActive--;
        updateSize(p);
        continue;
      }
      const local = target.origin === location.origin && target.pathname.startsWith('/admin/api/static/scenic_spots/');
      if (local) target.searchParams.set('photo_info', '1');
      fetch(target, {
        method: local ? 'GET' : 'HEAD',
        signal: AbortSignal.any([owner.life.signal, AbortSignal.timeout(10000)])
      })
        .then(async (res) => {
          if (!res.ok) return;
          const info = local ? (await res.json()).data : { size_bytes: Number(res.headers.get('Content-Length')) };
          if (session === owner && info?.size_bytes > 0) {
            facts.set(url, info);
            updateSize(p);
          }
        })
        .catch(() => {})
        .finally(() => {
          if (session === owner) {
            if (!knownSize(p)) {
              facts.set(url, { unavailable: true });
              updateSize(p);
            }
            infoActive--;
            pumpInfo();
          }
        });
    }
  }
  function queueInfo(p) {
    if (knownSize(p) || isUser(p) || facts.has(src(p))) return;
    facts.set(src(p), {});
    infoQueue.push(p);
    pumpInfo();
  }
  async function download(p) {
    const url = src(p),
      owner = session;
    if (downloading.has(url)) return;
    downloading.add(url);
    updateSize(p);
    try {
      const res = await fetch(url, { signal: AbortSignal.any([owner.life.signal, AbortSignal.timeout(30000)]) });
      if (!res.ok || !/^image\//i.test(res.headers.get('Content-Type') || '')) throw Error();
      const blob = await res.blob();
      if (!blob.size || session !== owner) return;
      facts.set(url, { ...facts.get(url), size_bytes: blob.size });
      updateSize(p);
      const link = document.createElement('a');
      link.href = URL.createObjectURL(blob);
      link.download = isUser(p) ? p.id + '.jpg' : new URL(url, location.href).pathname.split('/').pop() || p.id;
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 60000);
    } catch {
      if (session === owner) {
        const status = dialog.open && selected === p ? $('scenicPhotoError') : mode === 'candidates' ? $('scenicCandidateMessage') : message;
        status.textContent = '下载失败，请重试';
      }
    } finally {
      if (session === owner) {
        downloading.delete(url);
        updateSize(p);
      }
    }
  }
  function move(from, to) {
    if (writing || !canWrite() || mode !== 'included' || from === to) return;
    const items = photos(),
      a = items.findIndex((p) => key(p) === from),
      b = items.findIndex((p) => key(p) === to);
    if (a < 0 || b < 0) return;
    items.splice(b, 0, items.splice(a, 1)[0]);
    const prefix = items.slice(0, Math.max(a, b) + 1).map(key);
    run(async (signal) => {
      await persistCatalog(session.spot.id ? catalog : items.filter((p) => !isUser(p)), prefix, signal);
      notice = '顺序已保存';
    }).then(() =>
      Array.from(grid.children)
        .find((c) => c.dataset.key === from)
        ?.querySelector('.gallery-grip')
        ?.focus({ preventScroll: true })
    );
  }
  function sortable(cell, p) {
    const id = key(p);
    cell.draggable = true;
    cell.ondragstart = (e) => {
      if (e.target.closest('.gallery-download')) {
        e.preventDefault();
        return;
      }
      dragKey = id;
      cell.classList.add('dragging');
      e.dataTransfer.setData('text/plain', id);
    };
    cell.ondragover = (e) => {
      if (dragKey) {
        e.preventDefault();
        cell.classList.add('over');
      }
    };
    cell.ondragleave = () => cell.classList.remove('over');
    cell.ondrop = (e) => {
      e.preventDefault();
      cell.classList.remove('over');
      move(dragKey, id);
      dragKey = null;
    };
    cell.ondragend = () => {
      dragKey = null;
      grid.querySelectorAll('.dragging,.over').forEach((c) => c.classList.remove('dragging', 'over'));
    };
    const grip = node('button', 'gallery-grip');
    grip.type = 'button';
    grip.innerHTML = gripIcon;
    grip.title = '拖动排序，或使用左右方向键';
    grip.setAttribute('aria-label', '调整图片顺序');
    grip.onkeydown = (e) => {
      if (!['ArrowLeft', 'ArrowRight'].includes(e.key)) return;
      e.preventDefault();
      const items = photos(),
        other = items[items.findIndex((x) => key(x) === id) + (e.key === 'ArrowLeft' ? -1 : 1)];
      if (other) move(id, key(other));
    };
    grip.onpointerdown = (e) => {
      if (e.pointerType === 'mouse') return;
      grip.setPointerCapture(e.pointerId);
      cell.classList.add('dragging');
    };
    grip.onpointercancel = () => cell.classList.remove('dragging');
    grip.onpointerup = (e) => {
      if (e.pointerType === 'mouse') return;
      const dest = document.elementFromPoint(e.clientX, e.clientY)?.closest('.gallery-cell');
      cell.classList.remove('dragging');
      if (dest) move(id, dest.dataset.key);
    };
    cell.append(grip);
  }
  function card(p, i) {
    const cell = node('div', 'gallery-cell');
    cell.dataset.key = key(p);
    const label = caption(p) || '第' + (i + 1) + '张';
    const selectable = mode === 'candidates' && canWrite();
    const thumb = tile(src(p), '查看' + (isUser(p) ? '用户实拍' : '景点图片') + '，' + label, () => preview(p));
    cell.append(thumb);
    if (selectable) {
      // The visible checkbox and the full thumbnail share one native selection control.
      const hit = node('label', 'candidate-check');
      const check = node('input');
      check.type = 'checkbox';
      check.checked = chosen.has(p.id);
      check.disabled = selectionLocked();
      check.setAttribute('aria-label', '选择实拍，' + label);
      check.onchange = () => {
        if (check.checked) chosen.add(p.id);
        else chosen.delete(p.id);
        cell.toggleAttribute('data-checked', check.checked);
        renderSelection();
      };
      hit.append(check);
      cell.toggleAttribute('data-checked', check.checked);
      thumb.tabIndex = -1;
      thumb.setAttribute('aria-hidden', 'true');
      thumb.disabled = check.disabled;
      thumb.onclick = () => check.click();
      const expand = button('', 'candidate-preview', () => preview(p));
      expand.innerHTML = icon('<path d="M9 4H4v5m11-5h5v5M4 15v5h5m11-5v5h-5"/>');
      expand.setAttribute('aria-label', '预览实拍，' + label);
      expand.title = '预览';
      expand.disabled = check.disabled;
      cell.append(hit, expand);
    }
    if (isUser(p) && mode === 'included') cell.append(node('span', 'scenic-gallery-source', '用户实拍'));
    const dl = button('', 'gallery-download', () => download(p));
    dl.innerHTML = downIcon;
    dl.title = '下载原图';
    dl.setAttribute('aria-label', '下载原图，' + (caption(p) || '第' + (i + 1) + '张'));
    dl.append(node('span', '', downloadLabel(p)));
    dl.disabled = downloading.has(src(p));
    cell.append(dl);
    queueInfo(p);
    if (mode === 'included' && canWrite() && !writing && !uploads.length) sortable(cell, p);
    return cell;
  }
  function renderSelection() {
    const displayed = pages.candidates.items.slice(0, pages.candidates.visible);
    const checked = displayed.filter(p => chosen.has(p.id)).length;
    selectPage.checked = displayed.length > 0 && checked === displayed.length;
    selectPage.indeterminate = checked > 0 && checked < displayed.length;
    selectPage.disabled = selectionLocked() || !displayed.length;
    publish.disabled = !!writing || !!reading || !chosen.size;
    publish.textContent = pages.candidates.needsRefresh ? '核对所选' : '批量上架';
    $('scenicSelectionCount').textContent = '已选 ' + chosen.size + ' 张';
    $('closeScenicDrawer').disabled = !!writing;
  }
  function render() {
    if (!session) return;
    const picking = mode === 'candidates',
      page = pages[mode],
      all = photos();
    choose.hidden = !session.spot.id;
    choose.textContent = (canWrite() ? '选用实拍' : '查看待选实拍') + '(' + (count ?? '…') + ')';
    choose.disabled = !!writing || !!uploads.length;
    const host = picking ? candidateGrid : grid;
    const pager = picking ? $('scenicCandidateMore') : more;
    const status = picking ? $('scenicCandidateMessage') : message;
    host.replaceChildren(...all.slice(0, page.visible).map(card));
    if (picking) {
      $('scenicCandidateTotal').textContent = count === null ? '' : String(count);
      renderSelection();
    }
    if (!picking && canWrite()) {
      const add = button('', 'gallery-add', () => files.click());
      add.innerHTML = icon('<path d="M12 4v16M4 12h16"/>');
      add.append('添加图片');
      add.disabled = !session.spot.id || !!writing || !!uploads.length || catalog.length >= 30;
      add.title = !session.spot.id
        ? '先保存景点资料'
        : catalog.length >= 30
          ? '目录图片已达30张'
          : '选择 JPG、PNG 或 WebP，单张不超过 8 MiB';
      grid.append(add);
    }
    pager.hidden = !(page.error || all.length > page.visible || page.cursor);
    pager.disabled = !!reading || !!writing;
    pager.textContent = page.error ? '重试加载' : '加载更多';
    status.textContent =
      notice ||
      page.error ||
      (!all.length
        ? reading
          ? '加载中…'
          : picking
            ? '暂无待选实拍'
            : !session.spot.id
              ? '保存景点资料后可添加图片'
              : canWrite()
                ? ''
                : '图库暂无图片'
        : '');
    $('scenicGalleryRecovery').hidden = !uploads.length || !!writing;
  }
  async function readPhotoPage(cursor, signal) {
    const params = new URLSearchParams({ selection: mode, cursor });
    const data = await session.api(path() + '/user-photos?' + params, { signal });
    signal.throwIfAborted();
    return { ...data, items: data.items.map(p => ({ ...p, source: data.sources?.[p.track_id] })) };
  }
  async function load() {
    const page = pages[mode];
    if (!session.spot.id || reading || (page.loaded && !page.cursor)) return;
    const controller = (reading = new AbortController());
    page.error = '';
    render();
    try {
      const data = await readPhotoPage(page.cursor, controller.signal);
      if (controller.signal.aborted) return;
      const ids = new Set(page.items.map((p) => p.id));
      for (const p of data.items) {
        if (!ids.has(p.id)) page.items.push(p);
      }
      page.cursor = data.next_cursor || '';
      page.loaded = true;
      if (Number.isSafeInteger(data.candidate_count)) count = data.candidate_count;
      if (Number.isSafeInteger(data.included_count)) includedCount = data.included_count;
      if (mode === 'included' && !page.cursor) includedCount = page.items.length;
    } catch (e) {
      if (!controller.signal.aborted) page.error = '实拍加载失败';
    } finally {
      if (reading === controller) {
        reading = null;
        render();
        if (dialog.open && selected) renderNavigation();
      }
    }
  }
  function change(next, feedback = '') {
    if (writing || uploads.length) return;
    reading?.abort();
    reading = null;
    mode = next;
    notice = feedback;
    render();
    if (session.spot.id && !pages[mode].loaded) load();
  }
  function canDismiss() {
    if (writing) return false;
    return !selected || isUser(selected) || !canWrite() || field.value === caption(selected) || window.confirm('放弃未保存的图片说明？');
  }
  function renderSource(p) {
    const user = isUser(p);
    $('scenicPhotoSourceTag').hidden = $('scenicPhotoByline').hidden = !user;
    $('scenicPhotoTrack').hidden = !user || !AdminAccess.can('tracks', false);
    const avatar = $('scenicPhotoAvatar');
    avatar.replaceChildren();
    if (!user) return;
    const source = p.source || {};
    const name = source.user_name?.trim() || '未知用户';
    $('scenicPhotoAuthor').textContent = $('scenicPhotoAuthor').title = name;
    avatar.textContent = Array.from(name)[0];
    if (source.avatar_url) {
      const portrait = new Image();
      portrait.alt = '';
      portrait.onerror = () => portrait.remove();
      portrait.src = source.avatar_url;
      avatar.append(portrait);
    }
    const time = $('scenicPhotoDate');
    time.textContent = AdminTime.date(source.start_time, '');
    time.dateTime = source.start_time || '';
    time.hidden = !time.textContent;
  }
  function renderNavigation() {
    const all = photos(), page = pages[mode];
    const index = all.findIndex((p) => key(p) === key(selected));
    const total = mode === 'candidates' ? count : includedCount === null ? null : catalog.length + includedCount;
    const hasMore = !!page.cursor || (!page.loaded && !!session.spot.id);
    $('scenicPhotoIndex').textContent = (index >= 0 ? index + 1 : '…') + ' / ' + (hasMore ? (total ?? '…') : all.length);
    $('prevScenicPhoto').disabled = index <= 0;
    $('nextScenicPhoto').disabled = index >= all.length - 1 && (!hasMore || !!reading);
    $('prevScenicPhoto').hidden = $('nextScenicPhoto').hidden = !hasMore && all.length === 1;
  }
  function preview(p) {
    if (writing || !p || (dialog.open && !canDismiss())) return;
    selected = p;
    const picking = mode === 'candidates';
    $('scenicPhotoError').textContent = $('scenicPhotoImageError').textContent = '';
    const user = isUser(p);
    field.hidden = user;
    field.value = user ? '' : caption(p);
    field.readOnly = user || !canWrite();
    const userCaption = $('scenicUserCaption');
    userCaption.hidden = !user;
    userCaption.textContent = user ? caption(p).trim() || '用户未填写说明' : '';
    userCaption.toggleAttribute('data-empty', user && !caption(p).trim());
    $('removeScenicPhoto').hidden = picking;
    $('removeScenicPhoto').textContent = isUser(p) ? '下架' : '删除';
    $('saveScenicPhoto').hidden = user && !picking;
    $('saveScenicPhoto').textContent = picking ? (chosen.has(p.id) ? '取消选择' : '选择此图') : '保存';
    $('saveScenicPhoto').disabled = !picking;
    renderSource(p);
    renderNavigation();
    image.src = src(p);
    resetZoom();
    image.alt = caption(p) || '景点照片';
    detailsFacts();
    if (!dialog.open) dialog.showModal();
  }
  async function navigate(delta) {
    if (!selected || writing) return;
    let all = photos();
    const current = selected, page = pages[mode];
    const index = all.findIndex((p) => key(p) === key(current));
    if (delta > 0 && (index < 0 || index === all.length - 1) && (page.cursor || (!page.loaded && session.spot.id))) {
      if (reading) return;
      $('nextScenicPhoto').disabled = true;
      await load();
      if (!dialog.open || selected !== current || pages[mode] !== page) return;
      if (page.error) {
        $('scenicPhotoError').textContent = '下一张加载失败，请重试';
        return;
      }
      all = photos();
    }
    const position = all.findIndex((p) => key(p) === key(current));
    if (position >= 0) preview(all[position + delta]);
  }
  detailDownload.innerHTML = downIcon;
  detailDownload.onclick = () => { if (selected) download(selected); };
  image.onload = detailsFacts;
  image.onerror = () => {
    if (dialog.open) $('scenicPhotoImageError').textContent = '图片加载失败';
  };
  $('prevScenicPhoto').onclick = () => navigate(-1);
  $('nextScenicPhoto').onclick = () => navigate(1);
  $('closeScenicPhoto').onclick = () => {
    if (canDismiss()) dialog.close();
  };
  dialog.addEventListener('cancel', (e) => {
    if (!canDismiss()) e.preventDefault();
  });
  dialog.addEventListener('close', () => {
    if (!dialog.open) {
      selected = null;
      image.removeAttribute('src');
      resetZoom();
    }
  });
  dialog.onkeydown = (e) => {
    if (e.target === field || !['ArrowLeft', 'ArrowRight'].includes(e.key)) return;
    e.preventDefault();
    navigate(e.key === 'ArrowLeft' ? -1 : 1);
  };
  field.oninput = () => {
    $('saveScenicPhoto').disabled = mode !== 'candidates' && field.value === caption(selected);
  };
  $('scenicPhotoTrack').onclick = async () => {
    if (!canDismiss()) return;
    const p = selected,
      owner = session;
    dialog.close();
    try {
      await AdminTrackEditor.open(p.track_id, { waitForHidden: true });
    } catch {
      if (session === owner) message.textContent = '来源轨迹加载失败';
    }
    if (session === owner) preview(p);
  };
  async function run(action) {
    if (!session || writing || !canWrite() || session.formBusy()) return;
    reading?.abort();
    reading = null;
    const controller = (writing = new AbortController()),
      owner = session;
    const timer = setTimeout(() => controller.abort(), 120000);
    notice = '';
    $('scenicPhotoError').textContent = '';
    if (dialog.open) {
      dialog.querySelector('footer').inert = true;
      field.readOnly = true;
    }
    render();
    owner.changed();
    try {
      await action(controller.signal);
    } catch (e) {
      if (session !== owner) return;
      notice =
        e.status === 409
          ? '资料已变化，请重新打开景点详情后重试'
          : e.name === 'AbortError'
            ? '操作超时，请重新打开详情核对结果'
            : e.message || '保存失败，请重试';
      if (dialog.open) $('scenicPhotoError').textContent = notice;
    } finally {
      clearTimeout(timer);
      if (writing === controller) {
        writing = null;
        dialog.querySelector('footer').inert = false;
        field.readOnly = !canWrite() || !!selected && isUser(selected);
        render();
        owner.changed();
        if (owner.spot.id && !pages[mode].loaded) load();
      }
    }
  }
  async function persistCatalog(next, prefix, signal) {
    const owner = session;
    if (!owner.spot.id) {
      catalog = next;
      order = prefix || order;
      owner.changed();
      return;
    }
    const updated = await owner.api(path() + '/photos', {
      method: 'PUT',
      signal,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ expected_version: owner.spot.version, photos: next, gallery_prefix: prefix })
    });
    if (session !== owner || signal.aborted) return;
    catalog = updated.photos || [];
    order = updated.gallery_order || [];
    owner.saved(updated);
  }
  async function setInclusion(p, include, signal) {
    await session.api(photoPath(p), {
      method: 'POST',
      signal,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ revision: p.revision, scenic_choice: include ? session.spot.id : '-' })
    });
    signal.throwIfAborted();
    const from = pages[include ? 'candidates' : 'included'];
    from.items = from.items.filter(item => item.id !== p.id);
    if (count !== null) count = Math.max(0, count + (include ? -1 : 1));
    if (includedCount !== null) includedCount = Math.max(0, includedCount + (include ? 1 : -1));
  }
  async function saveDetail(remove) {
    const p = selected;
    if (!p || !canWrite() || writing || uploads.length) return;
    if (isUser(p) && !remove) {
      if (mode !== 'candidates') return;
      if (chosen.has(p.id)) chosen.delete(p.id);
      else chosen.add(p.id);
      dialog.close();
      render();
      return;
    }
    if (remove && (mode === 'candidates' || !window.confirm(isUser(p) ? '将这张用户实拍从当前景点下架？' : '从景点图库删除这张图片？'))) return;
    const text = field.value.trim();
    await run(async (signal) => {
      if (isUser(p)) {
        await setInclusion(p, false, signal);
      } else {
        const next = remove
          ? catalog.filter((v) => v.id !== p.id)
          : catalog.map((v) => (v.id === p.id ? { ...v, caption: text } : v));
        await persistCatalog(next, undefined, signal);
      }
      if (signal.aborted) return;
      dialog.close();
      notice = remove ? (isUser(p) ? '已下架' : '已删除') : '说明已保存';
    });
  }
  $('saveScenicPhoto').onclick = () => saveDetail(false);
  $('removeScenicPhoto').onclick = () => saveDetail(true);
  async function upload() {
    if (!uploads.length || !session?.spot.id) return;
    await run(async (signal) => {
      while (uploads.length) {
        const item = uploads[0];
        notice = '正在添加 ' + item.file.name;
        message.textContent = notice;
        if (!item.photo) {
          const body = new FormData();
          body.append('file', item.file);
          const data = await session.api(path() + '/photos?draft=1', { method: 'POST', body, signal });
          if (signal.aborted) return;
          item.photo = data.photo;
          facts.set(session.photoURL(item.photo.url), data.image_info || { size_bytes: data.size });
        }
        const next = catalog.some((p) => p.id === item.photo.id) ? catalog : [...catalog, item.photo];
        await persistCatalog(next, undefined, signal);
        if (signal.aborted) return;
        uploads.shift();
      }
      notice = '图片已添加';
    });
  }
  files.onchange = () => {
    const picked = Array.from(files.files);
    files.value = '';
    if (!picked.length || !canWrite() || writing || !session?.spot.id || uploads.length) return;
    if (picked.length + catalog.length > 30) {
      message.textContent = '目录图片最多30张，还可添加 ' + (30 - catalog.length) + ' 张';
      return;
    }
    const invalid = picked.find(
      (f) =>
        !f.size ||
        f.size > 8 * 1024 * 1024 ||
        !(/^(image\/(jpeg|webp|png))$/i.test(f.type) || (!f.type && /\.(jpe?g|webp|png)$/i.test(f.name)))
    );
    if (invalid) {
      message.textContent = invalid.name + ' 无法添加，请选择 8 MiB 以内的 JPG、PNG 或 WebP';
      return;
    }
    uploads = picked.map((file) => ({ file }));
    upload();
  };
  $('retryGalleryUpload').onclick = upload;
  $('discardGalleryUpload').onclick = () => {
    if (writing) return;
    uploads = [];
    notice = '';
    render();
    session.changed();
  };
  function setDrawerOpen(open) {
    $('detailPanel').inert = open;
    $('detailModal').querySelector('.scenic-detail-footer').inert = open;
    choose.setAttribute('aria-expanded', String(open));
    if (open) {
      drawerLayer.hidden = false;
      drawer.show();
    } else {
      drawer.close();
      drawerLayer.hidden = true;
    }
  }
  choose.onclick = () => {
    if (!session?.spot.id || session.formBusy() || writing || uploads.length || drawer.open) return;
    pages.candidates = newPage();
    chosen.clear();
    setDrawerOpen(true);
    drawer.querySelector('.candidate-scroll').scrollTop = 0;
    change('candidates');
  };
  function leaveDrawer(feedback = '') {
    if (!drawer.open) return false;
    if (writing) return true;
    setDrawerOpen(false);
    chosen.clear();
    candidateGrid.replaceChildren();
    change('included', feedback);
    choose.focus({ preventScroll: true });
    return true;
  }
  $('closeScenicDrawer').onclick = () => leaveDrawer();
  drawerLayer.onclick = event => {
    if (event.target === drawerLayer) leaveDrawer();
  };
  drawer.addEventListener('cancel', event => {
    event.preventDefault();
    leaveDrawer();
  });
  drawer.addEventListener('keydown', event => {
    if (event.key === 'Escape' && !event.defaultPrevented) {
      event.preventDefault();
      leaveDrawer();
    }
  });
  selectPage.onchange = () => {
    if (!canWrite() || selectionLocked()) return;
    for (const p of pages.candidates.items.slice(0, pages.candidates.visible)) {
      if (selectPage.checked) chosen.add(p.id);
      else chosen.delete(p.id);
    }
    render();
  };
  async function refreshSelection() {
    const controller = (reading = new AbortController());
    const page = newPage(pages.candidates.visible), pending = new Set(chosen);
    const lastID = [...pending].sort().at(-1);
    notice = '正在核对所选图片…';
    render();
    try {
      let total;
      do {
        const data = await readPhotoPage(page.cursor, controller.signal);
        if (controller.signal.aborted) return;
        if (Number.isSafeInteger(data.candidate_count)) total = data.candidate_count;
        for (const p of data.items) {
          page.items.push(p);
          pending.delete(p.id);
        }
        page.cursor = data.next_cursor || '';
      } while (pending.size && page.cursor && page.cursor < lastID);
      for (const id of pending) chosen.delete(id);
      if (total !== undefined) count = total;
      page.loaded = true;
      page.visible = Math.max(page.visible, page.items.length);
      pages.candidates = page;
      notice = chosen.size ? '仍有 ' + chosen.size + ' 张可上架' : '所选图片已不在候选中';
    } catch {
      if (!controller.signal.aborted) notice = '核对失败，请重试';
    } finally {
      if (reading === controller) {
        reading = null;
        render();
      }
    }
  }
  publish.onclick = async () => {
    if (!canWrite() || writing || reading || !chosen.size || !drawer.open) return;
    if (pages.candidates.needsRefresh) return refreshSelection();
    const owner = session;
    const items = pages.candidates.items.filter(p => chosen.has(p.id));
    let saved = 0, attempted = 0;
    await run(async signal => {
      // Each photo retains its own moderation checks, revision and audit record.
      const queue = items.values();
      async function worker() {
        for (const p of queue) {
          if (signal.aborted) break;
          try {
            await setInclusion(p, true, AbortSignal.any([signal, AbortSignal.timeout(20000)]));
            chosen.delete(p.id);
            saved++;
          } catch {
            // Keep this ID checked until a fresh candidate page confirms its state.
          }
          if (session !== owner) return;
          $('scenicCandidateMessage').textContent = '正在上架 ' + (++attempted) + ' / ' + items.length;
        }
      }
      await Promise.all(Array.from({ length: Math.min(3, items.length) }, worker));
      if (session !== owner) return;
      // Re-read the included page and its cursor after writes, including uncertain network outcomes.
      pages.included = newPage(pages.included.visible);
      notice = '已上架 ' + saved + ' 张';
      pages.candidates.needsRefresh = chosen.size > 0;
      if (chosen.size) notice += '，' + chosen.size + ' 张未确认';
    });
    if (session === owner && saved && !chosen.size) leaveDrawer('已上架 ' + saved + ' 张');
  };
  more.onclick = $('scenicCandidateMore').onclick = () => {
    if (writing) return;
    const page = pages[mode];
    notice = '';
    if (!page.error) page.visible += 24;
    if (page.error || (page.visible > photos().length && page.cursor)) load();
    else render();
  };
  function close() {
    reading?.abort();
    writing?.abort();
    session?.life.abort();
    reading = writing = null;
    if (dialog.open) dialog.close();
    if (drawer.open) setDrawerOpen(false);
    chosen.clear();
    candidateGrid.replaceChildren();
    dialog.querySelector('footer').inert = false;
    selected = session = null;
    catalog = [];
    uploads = [];
    order = [];
    facts = new Map();
    infoQueue = [];
    infoActive = 0;
    downloading = new Set();
    dragKey = null;
    files.value = '';
    grid.replaceChildren();
  }
  return {
    close,
    dismissDrawer: leaveDrawer,
    open(spot, controls) {
      close();
      session = { ...controls, spot, life: new AbortController() };
      catalog = spot.photos || [];
      order = spot.gallery_order || [];
      pages = { included: newPage(12), candidates: newPage() };
      count = includedCount = null;
      change('included');
    },
    get busy() {
      return !!writing;
    },
    get pending() {
      return !!uploads.length || (!!session && !session.spot.id && catalog.length > 0);
    },
    get photos() {
      return catalog;
    },
    addDraft(p) {
      if (!session || session.spot.id || !canWrite() || catalog.length >= 30 || catalog.some((v) => v.url === p.url))
        return;
      catalog = [...catalog, p];
      render();
      session.changed();
    }
  };
})();
