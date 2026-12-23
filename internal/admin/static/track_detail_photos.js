/* Track photo gallery, moderation and map previews. */
const AdminTrackPhotos = (() => {
  const {node, button, tile, time} = WorkoutPhotos;
  const states = {pending: '待审核', approved: '已通过', rejected: '已驳回'};

  function create(trackID, signal, onPhotos) {
    const base = '/admin/api/tracks/' + encodeURIComponent(trackID) + '/photos';
    const imageURL = p => base + '/' + encodeURIComponent(p.id) + '/image';
    const section = node('section', 'admin-detail-photos');
    const title = node('h3', '', '用户随拍');
    const body = node('div', '', '正在加载照片…');
    const message = node('p');
    message.setAttribute('role', 'status');
    section.append(title, body, message);
    const canReview = () => AdminAccess.can('track_submissions', true);
    let photos = [], viewer, active, busy = false;

    const cards = new Map();
    let highlighted;
    function highlight(p) {
      highlighted?.classList.remove('is-located');
      highlighted = cards.get(p);
      highlighted?.classList.add('is-located');
    }
    function updateTitle() {
      title.textContent = '用户随拍';
      if (!photos.length) return;
      const count = photos.filter(photo => photo.status === 'pending').length;
      title.append(node('small', '', photos.length + ' 张' + (count ? ' · ' + count + ' 张待审核' : '')));
    }

    function actions(p) {
      if (!canReview()) return [];
      const buttons = [];
      if (p.status !== 'approved') buttons.push(button('通过', 'btn btn-sm btn-outline-primary', () => decide(p, 'approved')));
      if (p.status !== 'rejected') buttons.push(button('驳回', 'btn btn-sm btn-outline-danger', () => reject(p)));
      for (const b of buttons) {
        b.dataset.adminWrite = 'track_submissions';
        b.disabled = busy;
      }
      return buttons;
    }

    async function reject(p) {
      if (busy || signal.aborted || !canReview()) return;
      const form = await AdminUI.form({
        title:'驳回照片', confirmText:'确认驳回', waitForHidden:true,
        fields:[{name:'reason', type:'textarea', label:'驳回原因', required:true, maxLength:250}],
        onSubmit(values) { if (!values.reason.trim()) throw new Error('请填写驳回原因'); }
      });
      if (form) await decide(p, 'rejected', form.reason.trim());
    }

    function renderPhotoStatus(card, p) {
      const state = card.querySelector('.admin-photo-state');
      state.textContent = states[p.status] || '未知状态';
      state.dataset.status = p.status;
      const content = card.querySelector('figcaption');
      content.replaceChildren();
      if (p.description) {
        const description = node('span', 'admin-photo-description', p.description);
        description.title = p.description;
        content.append(description);
      }
      if (p.status === 'pending' && canReview()) {
        const row = node('div', 'admin-photo-review-actions');
        row.append(...actions(p)); content.append(row);
      }
    }

    async function decide(p, status, reason = '') {
      if (busy || signal.aborted || !photos.includes(p) || !canReview()) return;
      busy = true;
      message.textContent = '';
      section.querySelectorAll('[data-admin-write]').forEach(b => { b.disabled = true; });
      if (viewer?.open) preview(active.items, active.index);
      try {
        const response = await WorkoutPhotos.review(p, status, reason, signal);
        const result = await response.json().catch(() => ({}));
        if (!response.ok) {
          throw new Error(response.status === 409 ? '照片已被其他人更新，请核对最新状态' : result.error || '审核失败');
        }
        if (result.code !== 0 || result.data !== true) throw new Error('审核结果待核实，请查看最新状态');
        if (signal.aborted) return;
        Object.assign(p, {status, reason, revision:p.revision + 1});
        updateTitle();
        const card = cards.get(p);
        const restoreFocus = card.contains(document.activeElement);
        renderPhotoStatus(card, p);
        if (restoreFocus) card.querySelector('.photo-thumb').focus({preventScroll:true});
        message.textContent = '照片' + states[status];
        panel.onReviewed?.();
      } catch (error) {
        if (signal.aborted) return;
        viewer?.close();
        message.textContent = error instanceof TypeError ? '审核结果待核实，请查看最新状态' : error.message;
        await load();
      } finally {
        busy = false;
        if (!signal.aborted) {
          section.querySelectorAll('[data-admin-write]').forEach(b => { b.disabled = false; });
          if (viewer?.open) preview(active.items, active.index);
        }
      }
    }

    function preview(items, index) {
      if (signal.aborted) return;
      const p = items[index];
      active = {items, index};
      viewer ||= WorkoutPhotos.viewer();
      viewer.render({url:imageURL(p), title:states[p.status] || '用户随拍',
        detail:[time(p), p.description, p.status === 'rejected' && p.reason && '驳回原因：' + p.reason].filter(Boolean).join(' · '),
        index, count:items.length, move:i => preview(items, i), actions:actions(p), busy});
    }

    function popup(items, close, initialIndex = 0) {
      const box = node('div', 'admin-photo-popup');
      const dismiss = button('×', 'admin-photo-dismiss', close);
      dismiss.setAttribute('aria-label', '关闭随拍浮窗');
      const photo = button('', 'admin-photo-popup-image', () => preview(items, index));
      photo.setAttribute('data-no-preview', '');
      photo.setAttribute('aria-label', '查看照片大图');
      const image = new Image();
      image.alt = '运动随拍';
      photo.append(image);
      const caption = node('div', 'admin-photo-caption');
      box.append(photo, dismiss, caption);
      let index = 0;
      const previous = button('‹', 'btn btn-sm btn-link', () => show(index - 1));
      const next = button('›', 'btn btn-sm btn-link', () => show(index + 1));
      previous.setAttribute('aria-label', '上一张随拍'); next.setAttribute('aria-label', '下一张随拍');
      const count = node('span');
      if (items.length > 1) {
        const nav = node('div', 'admin-photo-point-nav');
        nav.append(previous, count, next); box.append(nav);
      }
      function show(i) {
        index = i;
        const p = items[i];
        highlight(p);
        image.src = imageURL(p);
        caption.textContent = p.description || '';
        caption.hidden = !p.description;
        count.textContent = (i + 1) + ' / ' + items.length;
        previous.disabled = i === 0; next.disabled = i === items.length - 1;
      }
      box.addEventListener('click', event => event.stopPropagation());
      show(initialIndex);
      return box;
    }

    async function load() {
      body.textContent = '正在加载照片…';
      try {
        const response = await fetch(base, {signal});
        if (!response.ok) throw new Error('照片加载失败');
        const {data} = await response.json();
        if (signal.aborted) return;
        if (!Array.isArray(data)) throw new Error('照片数据无效');
        photos = data;
      } catch (error) {
        if (!signal.aborted) {
          photos = [];
          onPhotos(photos);
          title.textContent = '用户随拍';
          body.replaceChildren(document.createTextNode('照片加载失败 '), button('重试', 'btn btn-sm btn-link', load));
        }
        return;
      }
      cards.clear();
      photos.sort((a, b) => Number(b.status === 'pending') - Number(a.status === 'pending'));
      updateTitle();
      if (!photos.length) {
        body.textContent = '暂无上传照片';
        onPhotos(photos);
        return;
      }
      const grid = node('div', 'admin-photo-grid');
      photos.forEach((p, i) => {
        const card = node('figure');
        cards.set(p, card);
        const thumb = tile(imageURL(p), '查看第 ' + (i + 1) + ' 张随拍', () => preview(photos, i));
        const state = node('span', 'admin-photo-state');
        state.id = 'track-photo-state-' + p.id;
        thumb.setAttribute('aria-describedby', state.id);
        thumb.append(state);
        card.append(thumb, node('figcaption'));
        if (p.map_position) {
          const locate = button('', 'btn btn-sm btn-ghost-secondary admin-photo-locate', () => {
            if (!panel.onLocate?.(p)) message.textContent = '地图或拍摄位置暂不可用';
            else message.textContent = '';
          });
          locate.title = '在地图上定位';
          locate.setAttribute('aria-label', '定位第 ' + (i + 1) + ' 张随拍');
          locate.innerHTML = '<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="2"/><path d="M12 1v4m0 14v4M1 12h4m14 0h4"/></svg>';
          card.append(locate);
        }
        renderPhotoStatus(card, p);
        grid.append(card);
      });
      body.replaceChildren(grid);
      onPhotos(photos);
    }
    signal.addEventListener('abort', () => viewer?.dispose(), {once:true});
    const panel = {section, load, popup, highlight};
    return panel;
  }
  return {create};
})();
