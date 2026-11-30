function bindScenicPhotoZoom(surface, image) {
  const plus = document.getElementById('scenicZoomIn');
  const minus = document.getElementById('scenicZoomOut');
  const resetButton = document.getElementById('scenicZoomReset');
  const pointers = new Map();
  const clamp = (n, min, max) => Math.max(min, Math.min(n, max));
  let scale = 1, x = 0, y = 0;

  function paint() {
    const w = surface.clientWidth, h = surface.clientHeight;
    const ready = image.complete && image.naturalWidth > 0;
    if (ready && w && h) {
      const fit = Math.min(w / image.naturalWidth, h / image.naturalHeight);
      const maxX = Math.max(0, (image.naturalWidth * fit * scale - w) / 2);
      const maxY = Math.max(0, (image.naturalHeight * fit * scale - h) / 2);
      x = clamp(x, -maxX, maxX);
      y = clamp(y, -maxY, maxY);
    }
    image.style.transform = 'translate(' + x + 'px,' + y + 'px) scale(' + scale + ')';
    surface.toggleAttribute('data-enlarged', scale > 1);
    plus.disabled = !ready || scale >= 4;
    minus.disabled = !ready || scale <= 0.5;
    resetButton.disabled = !ready || scale === 1;
    resetButton.textContent = Math.round(scale * 100) + '%';
  }
  function reset() {
    pointers.clear();
    scale = 1;
    x = y = 0;
    paint();
  }
  function zoom(next, anchorX = 0, anchorY = 0, shiftX = 0, shiftY = 0) {
    if (!image.complete || !image.naturalWidth) return;
    const previous = scale;
    scale = clamp(next, 0.5, 4);
    x = anchorX + (x - anchorX) * scale / previous + shiftX;
    y = anchorY + (y - anchorY) * scale / previous + shiftY;
    paint();
  }
  function point(event) {
    const rect = surface.getBoundingClientRect();
    return { x: event.clientX - rect.left - rect.width / 2, y: event.clientY - rect.top - rect.height / 2 };
  }
  function gesture() {
    const [a, b] = pointers.values();
    if (!b) return { ...a, distance: 0 };
    return { x: (a.x + b.x) / 2, y: (a.y + b.y) / 2, distance: Math.hypot(a.x - b.x, a.y - b.y) };
  }
  surface.addEventListener('pointerdown', event => {
    if (event.button !== 0 || pointers.size >= 2) return;
    pointers.set(event.pointerId, point(event));
    surface.setPointerCapture(event.pointerId);
  });
  surface.addEventListener('pointermove', event => {
    if (!pointers.has(event.pointerId)) return;
    const before = gesture();
    pointers.set(event.pointerId, point(event));
    const after = gesture();
    zoom(before.distance ? scale * after.distance / before.distance : scale,
      before.x, before.y, after.x - before.x, after.y - before.y);
  });
  for (const type of ['pointerup', 'pointercancel', 'lostpointercapture']) {
    surface.addEventListener(type, event => pointers.delete(event.pointerId));
  }
  surface.addEventListener('wheel', event => {
    if (!image.naturalWidth || event.deltaY === 0) return;
    event.preventDefault();
    const { x, y } = point(event);
    const delta = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? surface.clientHeight : 1);
    zoom(scale * Math.exp(-clamp(delta, -300, 300) * 0.0025), x, y);
  }, { passive: false });
  surface.ondblclick = event => {
    const { x, y } = point(event);
    if (scale === 1) zoom(2, x, y);
    else reset();
  };
  plus.onclick = () => zoom(scale * Math.SQRT2);
  minus.onclick = () => zoom(scale / Math.SQRT2);
  resetButton.onclick = reset;
  image.addEventListener('load', paint);
  image.addEventListener('error', paint);
  new ResizeObserver(paint).observe(surface);
  return reset;
}
