const ScenicGallery = (() => {
  const el = id => document.getElementById(id);
  const {node, button, tile, time} = WorkoutPhotos;
  const viewer = WorkoutPhotos.viewer();
  const grid = el('scenicGalleryItems'), message = el('scenicGalleryMessage'), more = el('scenicGalleryMore');
  const choose = el('chooseScenicPhotos'), manage = el('manageScenicPhotos'), back = el('backToScenicGallery');
  const canWrite = () => AdminAccess.can('scenic_spots', true);
  const base = () => '/admin/api/scenic-spots/' + encodeURIComponent(spotID) + '/user-photos';
  const endpoint = p => base() + '/' + encodeURIComponent(p.id);
  const newPage = () => ({items: [], cursor: '', loaded: false, error: ''});
  let spotID, controls, catalog = [], mode, pages, reading, writing, notice = '', visible;
  const batch = 12;
  const photos = () => mode === 'included' ? [...catalog, ...pages.included.items] : pages.candidates.items;
  const src = p => catalog.includes(p) ? controls.photoURL(p.url) : endpoint(p) + '/image';

  function render() {
    const editing = mode === 'editor', picking = mode === 'candidates';
    el('scenicGalleryTitle').textContent = editing ? (canWrite() ? '管理景点图片' : '图片信息') : picking ? '待选实拍' : '景点图库';
    choose.hidden = manage.hidden = editing || picking || !spotID;
    choose.textContent = canWrite() ? '选用实拍' : '查看待选实拍';
    manage.textContent = catalog.length ? '管理图片' : '上传图片';
    back.hidden = !editing && !picking;
    back.disabled = !!writing;
    el('scenicGalleryEditor').hidden = !editing;
    el('scenicGalleryBrowse').hidden = editing;
    if (editing) return;

    const page = pages[mode], all = photos();
    grid.replaceChildren(...all.slice(0, visible).map((p, i) => {
      const userPhoto = !catalog.includes(p);
      const label = userPhoto ? '用户实拍' : '景点图片';
      const thumb = tile(src(p), [label, p.caption || p.description || '第' + (i + 1) + '张'].join('，'), () => preview(p));
      if (userPhoto && !picking) thumb.append(node('span', 'scenic-gallery-source', '用户实拍'));
      return thumb;
    }));
    more.textContent = page.error ? '重试加载' : '加载更多';
    more.hidden = !(visible < all.length || page.cursor || page.error);
    more.disabled = !!reading || !!writing;
    let empty = '';
    if (!all.length && !page.error) {
      empty = reading ? '加载中…' : picking ? '暂无待选实拍' : spotID ? '图库暂无图片' : '保存景点资料后可添加图片';
    }
    message.textContent = notice || page.error || empty;
  }

  async function load() {
    const page = pages[mode];
    if (!spotID || reading || page.loaded && !page.cursor) return;
    const controller = reading = new AbortController();
    page.error = ''; render();
    try {
      const params = new URLSearchParams({selection: mode, cursor: page.cursor});
      const res = await fetch(base() + '?' + params, {signal: controller.signal});
      if (!res.ok) throw Error('实拍加载失败');
      const {data} = await res.json();
      if (controller.signal.aborted) return;
      const ids = new Set(page.items.map(p => p.id));
      page.items.push(...data.items.filter(p => !ids.has(p.id)));
      page.cursor = data.next_cursor || '';
      page.loaded = true;
    } catch (e) {
      if (!controller.signal.aborted) page.error = '实拍加载失败';
    } finally {
      if (reading === controller) { reading = null; render(); }
    }
  }

  function change(next, target, focus = true) {
    if (writing || mode === 'editor' && !controls.canLeave()) return;
    reading?.abort(); reading = null;
    viewer.close();
    mode = next; visible = next === 'included' ? 6 : batch; notice = '';
    render();
    if (focus) (next === 'included' ? choose : back).focus({preventScroll:true});
    if (mode === 'editor') {
      controls.focusEditor(target);
    } else if (spotID && !pages[mode].loaded) {
      load();
    }
  }

  async function source(p) {
    const owner = controls, current = mode;
    viewer.close();
    try { await AdminTrackEditor.open(p.track_id, {waitForHidden:true}); }
    catch { if (controls === owner) { notice = '来源轨迹加载失败'; render(); } }
    if (controls === owner && mode === current && photos().includes(p)) preview(p);
  }

  function preview(p) {
    const all = photos(), index = all.indexOf(p);
    if (index < 0) return;
    const directory = catalog.includes(p), actions = [];
    if (directory) {
      actions.push(button(canWrite() ? '编辑图片' : '图片信息', 'btn btn-outline-secondary', () => change('editor', p)));
    } else {
      if (AdminAccess.can('tracks', false)) actions.push(button('来源轨迹', 'btn btn-outline-secondary', () => source(p)));
      if (canWrite()) actions.push(button(p.included ? '移出图库' : '选入图库', p.included ? 'btn btn-outline-secondary' : 'btn btn-primary', () => decide(p)));
    }
    viewer.render({
      url: src(p), title: directory ? (p.caption || p.title || '景点图片') : '用户实拍',
      detail: directory ? '' : [p.description, p.track_id && '轨迹 ' + p.track_id, p.taken_at_ms && time(p)].filter(Boolean).join(' · '),
      index, count: all.length, move: i => preview(all[i]), actions, busy: !!writing
    });
  }

  async function decide(p) {
    if (writing || !canWrite() || !pages[mode].items.includes(p)) return;
    reading?.abort(); reading = null;
    const controller = writing = new AbortController();
    const include = !p.included, index = photos().indexOf(p);
    notice = ''; preview(p); back.disabled = true;
    try {
      const res = await fetch(endpoint(p), {method: 'POST', signal: controller.signal,
        headers: {'Content-Type':'application/json'}, body: JSON.stringify({revision: p.revision, scenic_choice: include ? spotID : '-'})});
      if (controller.signal.aborted) return;
      if (!res.ok) {
        if (res.status === 409 || res.status === 404) {
          pages = {included: newPage(), candidates: newPage()};
          notice = '照片状态已变化，请重新选择';
          load();
        } else notice = '更新失败，请重试';
        return;
      }
      const previous = pages[mode], destination = pages[include ? 'included' : 'candidates'];
      previous.items = previous.items.filter(item => item.id !== p.id);
      destination.items = [{...p, revision: p.revision + 1, included: include}, ...destination.items.filter(item => item.id !== p.id)];
      notice = include ? '已选入图库' : '已移出图库';
    } catch {
      if (!controller.signal.aborted) notice = '更新失败，请重试';
    } finally {
      if (writing === controller) {
        writing = null; viewer.close(); render();
        (grid.children[Math.min(index, grid.children.length - 1)] || (back.hidden ? choose : back)).focus({preventScroll:true});
      }
    }
  }

  choose.onclick = () => change('candidates');
  manage.onclick = () => change('editor', catalog.length ? null : 'upload');
  back.onclick = () => change('included');
  more.onclick = () => {
    const page = pages[mode]; notice = '';
    if (!page.error) visible += batch;
    if (page.error || visible > photos().length && page.cursor) load(); else render();
  };

  function close() {
    reading?.abort(); writing?.abort(); reading = writing = null;
    viewer.close(); controls = null; spotID = null; mode = null; catalog = [];
    grid.replaceChildren();
  }

  return {close, open(id, directory, options) {
    close();
    spotID = id; controls = options; catalog = directory || [];
    pages = {included: newPage(), candidates: newPage()};
    change('included', null, false);
  }, setCatalog(directory) {
    catalog = directory;
    if (controls) render();
  }};
})();
