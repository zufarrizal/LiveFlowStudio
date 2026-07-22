const gifts = [
  {id: 'demo-5655', name: 'Rose', coins: 1, image: 'assets/gifts/1_Rose.webp'},
  {id: 'demo-6247', name: 'Blow a kiss', coins: 1, image: 'assets/gifts/1_Blow a kiss.webp'},
  {id: 'demo-7002', name: 'GOOOL', coins: 2, image: 'assets/gifts/2_GOOOL.webp'},
  {id: 'demo-5487', name: 'Finger Heart', coins: 5, image: 'assets/gifts/5_Finger Heart.webp'},
  {id: 'demo-6120', name: 'Divine Fingers', coins: 6, image: 'assets/gifts/6_Divine Fingers.webp'},
  {id: 'demo-7781', name: 'Cheer You Up', coins: 9, image: 'assets/gifts/9_Cheer You Up.webp'},
  {id: 'demo-7800', name: 'Banana Peel', coins: 10, image: 'assets/gifts/10_Banana Peel.webp'},
  {id: 'demo-8913', name: 'Rosa', coins: 10, image: 'assets/gifts/10_Rosa.webp'},
  {id: 'demo-9050', name: 'Bravo!', coins: 15, image: 'assets/gifts/15_Bravo!.webp'},
  {id: 'demo-9104', name: 'Perfume', coins: 20, image: 'assets/gifts/20_Perfume.webp'},
  {id: 'demo-9201', name: 'Doughnut', coins: 30, image: 'assets/gifts/30_Doughnut.webp'},
  {id: 'demo-9360', name: 'Single Strike', coins: 70, image: 'assets/gifts/70_Single Strike.webp'},
  {id: 'demo-9411', name: 'Batik Bucket Hat', coins: 99, image: 'assets/gifts/99_Batik Bucket Hat.webp'},
  {id: 'demo-9500', name: 'Bouquet', coins: 100, image: 'assets/gifts/100_Bouquet.webp'},
  {id: 'demo-9602', name: 'Balloon Crown', coins: 149, image: 'assets/gifts/149_Balloon Crown.webp'},
  {id: 'demo-9708', name: 'Song of Harvest', coins: 150, image: 'assets/gifts/150_Song of Harvest.webp'},
  {id: 'demo-9801', name: 'Bloom Brass', coins: 199, image: 'assets/gifts/199_Bloom Brass.webp'},
  {id: 'demo-9810', name: 'Balloons', coins: 200, image: 'assets/gifts/200_Balloons.webp'},
  {id: 'demo-9842', name: 'Rose Bear', coins: 214, image: 'assets/gifts/214_Rose Bear.webp'},
  {id: 'demo-9860', name: 'Cat', coins: 222, image: 'assets/gifts/222_Cat.webp'},
  {id: 'demo-9881', name: 'Amped Up', coins: 249, image: 'assets/gifts/249_Amped Up.webp'},
  {id: 'demo-9890', name: 'Tiny Diny Float', coins: 250, image: 'assets/gifts/250_Tiny Diny Float.webp'},
  {id: 'demo-9903', name: 'Triple Thunder', coins: 289, image: 'assets/gifts/289_Triple Thunder.webp'},
  {id: 'demo-9912', name: 'Diamond ring of love', coins: 300, image: 'assets/gifts/300_Diamond ring of love.webp'},
];

const examples = [
  ['demo-5655', 'Give 1 Diamond'], ['demo-6247', '-1 Heart'], ['demo-7002', 'Spawn Goal'],
  ['demo-5487', 'Lucky Block'], ['demo-6120', 'Freeze Player'], ['demo-7781', 'Cheer Mode'],
  ['demo-7800', 'Drop Banana'], ['demo-8913', 'Spawn TNT'], ['demo-9050', 'Give Iron'],
  ['demo-9104', 'Speed Boost'], ['demo-9201', 'Random Item'], ['demo-9360', 'Lightning'],
  ['demo-9411', 'Wear Helmet'], ['demo-9500', 'Give Diamonds'], ['demo-9602', 'Fly 10 Seconds'],
  ['demo-9708', 'Music Party'], ['demo-9801', 'Spawn Creeper'], ['demo-9810', 'Jump Boost'],
  ['demo-9842', 'Summon Friend'], ['demo-9860', 'Spawn Cat'],
];

const rowsPerPage = 4;
const maxEvents = 40;
let selectedGiftId = gifts[0].id;
let events = [];
let currentPage = 0;
let toastTimer;

const byId = (id) => document.getElementById(id);
const elements = {
  form: byId('eventForm'), title: byId('eventTitle'), total: byId('eventTotal'), picker: byId('giftPicker'),
  trigger: byId('giftTrigger'), menu: byId('giftMenu'), search: byId('giftSearch'), clearSearch: byId('clearSearch'),
  options: byId('giftOptions'), selectedImage: byId('selectedGiftImage'), selectedName: byId('selectedGiftName'),
  selectedMeta: byId('selectedGiftMeta'), queue: byId('eventQueue'), grid: byId('eventGrid'), empty: byId('emptyPreview'),
  perRow: byId('itemsPerRow'), previous: byId('previousPage'), next: byId('nextPage'), pageLabel: byId('pageLabel'),
  pageRange: byId('pageRange'), reset: byId('resetDemo'), export: byId('exportPng'), darkExport: byId('darkExport'), toast: byId('toast'),
};

function giftById(id) { return gifts.find((gift) => gift.id === id); }
function normalized(value) { return String(value || '').normalize('NFKD').replace(/[\u0300-\u036f]/g, '').toLowerCase().trim(); }

function showToast(message) {
  clearTimeout(toastTimer);
  elements.toast.textContent = message;
  elements.toast.classList.add('show');
  toastTimer = setTimeout(() => elements.toast.classList.remove('show'), 3000);
}

function setPickerOpen(open) {
  elements.picker.classList.toggle('open', open);
  elements.menu.hidden = !open;
  elements.trigger.setAttribute('aria-expanded', String(open));
  if (open) {
    renderGiftOptions();
    requestAnimationFrame(() => elements.search.focus());
  } else {
    elements.search.value = '';
  }
}

function renderSelectedGift() {
  const gift = giftById(selectedGiftId) || gifts[0];
  elements.selectedImage.src = gift.image;
  elements.selectedImage.alt = gift.name;
  elements.selectedName.textContent = gift.name;
  elements.selectedMeta.textContent = `${gift.coins} diamond · ID ${gift.id.replace('demo-', '')}`;
}

function renderGiftOptions() {
  const query = normalized(elements.search.value);
  const matches = gifts.filter((gift) => !query
    || normalized(gift.name).includes(query)
    || String(gift.coins) === query.replace(/\D/g, '')
    || normalized(gift.id).includes(query.replace(/^id\s*/, '')));
  elements.options.replaceChildren();
  if (!matches.length) {
    const empty = document.createElement('div');
    empty.className = 'gift-empty';
    empty.textContent = `Tidak ada gift yang cocok dengan “${elements.search.value.trim()}”`;
    elements.options.appendChild(empty);
    return;
  }
  matches.forEach((gift) => {
    const button = document.createElement('button');
    button.className = 'gift-option';
    button.type = 'button';
    button.setAttribute('role', 'option');
    button.setAttribute('aria-selected', String(gift.id === selectedGiftId));
    const image = document.createElement('img');
    image.src = gift.image;
    image.alt = '';
    const copy = document.createElement('span');
    copy.className = 'gift-option-copy';
    const name = document.createElement('strong');
    name.textContent = gift.name;
    const id = document.createElement('small');
    id.textContent = `ID ${gift.id.replace('demo-', '')}`;
    const coins = document.createElement('span');
    coins.textContent = `${gift.coins} ◆`;
    copy.append(name, id);
    button.append(image, copy, coins);
    button.addEventListener('click', () => {
      selectedGiftId = gift.id;
      renderSelectedGift();
      setPickerOpen(false);
    });
    elements.options.appendChild(button);
  });
}

function createEvent(giftId, title) {
  return {id: crypto.randomUUID(), giftId, title: title.trim()};
}

function loadExamples() {
  events = examples.map(([giftId, title]) => createEvent(giftId, title));
  currentPage = 0;
  renderAll();
}

function removeEvent(id) {
  events = events.filter((event) => event.id !== id);
  const lastPage = Math.max(0, getPageCount() - 1);
  currentPage = Math.min(currentPage, lastPage);
  renderAll();
}

function renderQueue() {
  elements.queue.replaceChildren();
  elements.total.textContent = `${events.length} / ${maxEvents}`;
  if (!events.length) {
    const empty = document.createElement('div');
    empty.className = 'gift-empty';
    empty.textContent = 'Belum ada Event dalam demo.';
    elements.queue.appendChild(empty);
    return;
  }
  events.forEach((event, index) => {
    const gift = giftById(event.giftId);
    const row = document.createElement('div');
    row.className = 'queue-item';
    const giftWrap = document.createElement('span');
    giftWrap.className = 'queue-gift';
    const image = document.createElement('img');
    image.src = gift.image;
    image.alt = '';
    giftWrap.appendChild(image);
    const copy = document.createElement('span');
    copy.className = 'queue-copy';
    const title = document.createElement('strong');
    title.textContent = `${index + 1}. ${event.title}`;
    const meta = document.createElement('small');
    meta.textContent = `${gift.name} · ${gift.coins} diamond`;
    copy.append(title, meta);
    const remove = document.createElement('button');
    remove.type = 'button';
    remove.title = `Hapus ${event.title}`;
    remove.setAttribute('aria-label', `Hapus ${event.title}`);
    remove.textContent = '×';
    remove.addEventListener('click', () => removeEvent(event.id));
    row.append(giftWrap, copy, remove);
    elements.queue.appendChild(row);
  });
}

function getColumns() { return Number(elements.perRow.value) || 5; }
function getPageSize() { return getColumns() * rowsPerPage; }
function getPageCount() { return Math.max(1, Math.ceil(events.length / getPageSize())); }
function getPageEvents() { const start = currentPage * getPageSize(); return events.slice(start, start + getPageSize()); }

function renderPreview() {
  const pageCount = getPageCount();
  currentPage = Math.min(currentPage, pageCount - 1);
  const pageEvents = getPageEvents();
  const start = currentPage * getPageSize();
  elements.grid.style.setProperty('--columns', String(getColumns()));
  elements.grid.replaceChildren();
  pageEvents.forEach((event, index) => {
    const gift = giftById(event.giftId);
    const card = document.createElement('article');
    card.className = 'event-card';
    card.style.animationDelay = `${index * 12}ms`;
    card.title = `${event.title} · ${gift.name} · ${gift.coins} diamond`;
    const frame = document.createElement('div');
    frame.className = 'gift-frame';
    const image = document.createElement('img');
    image.src = gift.image;
    image.alt = gift.name;
    frame.appendChild(image);
    const caption = document.createElement('div');
    caption.className = 'event-caption';
    caption.textContent = event.title;
    card.append(frame, caption);
    elements.grid.appendChild(card);
  });
  elements.empty.hidden = events.length > 0;
  elements.previous.disabled = currentPage === 0;
  elements.next.disabled = currentPage >= pageCount - 1;
  elements.pageLabel.textContent = `Halaman ${currentPage + 1} / ${pageCount}`;
  elements.pageRange.textContent = pageEvents.length ? `Event ${start + 1}–${start + pageEvents.length} dari ${events.length}` : '0 Event';
}

function renderAll() { renderQueue(); renderPreview(); }

function roundedRect(ctx, x, y, width, height, radius) {
  const r = Math.min(radius, width / 2, height / 2);
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + width, y, x + width, y + height, r);
  ctx.arcTo(x + width, y + height, x, y + height, r);
  ctx.arcTo(x, y + height, x, y, r);
  ctx.arcTo(x, y, x + width, y, r);
  ctx.closePath();
}

function loadImage(source) {
  return new Promise((resolve, reject) => {
    const image = new Image();
    image.onload = () => resolve(image);
    image.onerror = reject;
    image.src = source;
  });
}

function wrapText(ctx, text, maxWidth) {
  const words = String(text).split(/\s+/).filter(Boolean);
  if (!words.length) return [''];
  const lines = [];
  let line = '';
  words.forEach((word) => {
    const candidate = line ? `${line} ${word}` : word;
    if (line && ctx.measureText(candidate).width > maxWidth && lines.length === 0) {
      lines.push(line);
      line = word;
    } else {
      line = candidate;
    }
  });
  if (line) lines.push(line);
  if (lines.length > 2) return [lines[0], `${lines.slice(1).join(' ').slice(0, 22)}…`];
  return lines;
}

async function exportPage() {
  const pageEvents = getPageEvents();
  if (!pageEvents.length) { showToast('Tambahkan Event sebelum mengunduh PNG.'); return; }
  elements.export.disabled = true;
  elements.export.textContent = 'Membuat PNG...';
  try {
    const width = 1920;
    const height = 1080;
    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext('2d');
    if (elements.darkExport.checked) {
      ctx.fillStyle = '#171b1f';
      ctx.fillRect(0, 0, width, height);
    }
    const columns = getColumns();
    const rows = rowsPerPage;
    const padX = 70;
    const padY = 55;
    const gapX = 24;
    const gapY = 22;
    const cellWidth = (width - padX * 2 - gapX * (columns - 1)) / columns;
    const cellHeight = (height - padY * 2 - gapY * (rows - 1)) / rows;
    const fontSize = ({4: 34, 5: 30, 6: 26, 7: 23, 8: 20})[columns] || 28;
    const imageLimit = ({4: 150, 5: 138, 6: 126, 7: 114, 8: 104})[columns] || 130;
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    for (let index = 0; index < pageEvents.length; index += 1) {
      const event = pageEvents[index];
      const gift = giftById(event.giftId);
      const column = index % columns;
      const row = Math.floor(index / columns);
      const cellX = padX + column * (cellWidth + gapX);
      const cellY = padY + row * (cellHeight + gapY);
      const imageSize = Math.min(cellWidth * .48, cellHeight * .57, imageLimit);
      const imageX = cellX + (cellWidth - imageSize) / 2;
      const imageY = cellY + 2;
      roundedRect(ctx, imageX, imageY, imageSize, imageSize, 20);
      ctx.fillStyle = 'rgba(15,23,30,.94)';
      ctx.fill();
      ctx.lineWidth = 4;
      ctx.strokeStyle = 'rgba(8,15,21,.98)';
      ctx.stroke();
      const giftImage = await loadImage(gift.image);
      const inset = 14;
      const ratio = Math.min((imageSize - inset * 2) / giftImage.width, (imageSize - inset * 2) / giftImage.height);
      const drawWidth = giftImage.width * ratio;
      const drawHeight = giftImage.height * ratio;
      ctx.drawImage(giftImage, imageX + (imageSize - drawWidth) / 2, imageY + (imageSize - drawHeight) / 2, drawWidth, drawHeight);

      const captionHeight = Math.min(64, cellHeight - imageSize - 24);
      const captionY = imageY + imageSize + 14;
      roundedRect(ctx, cellX + 10, captionY, cellWidth - 20, captionHeight, 16);
      ctx.fillStyle = 'rgba(15,23,30,.94)';
      ctx.fill();
      ctx.lineWidth = 4;
      ctx.strokeStyle = 'rgba(8,15,21,.98)';
      ctx.stroke();
      ctx.fillStyle = '#ffffff';
      ctx.font = `900 ${fontSize}px Arial Black, Segoe UI, sans-serif`;
      const lines = wrapText(ctx, event.title, cellWidth - 48);
      const lineHeight = fontSize * 1.02;
      const firstY = captionY + captionHeight / 2 - ((lines.length - 1) * lineHeight) / 2;
      lines.forEach((line, lineIndex) => ctx.fillText(line, cellX + cellWidth / 2, firstY + lineIndex * lineHeight, cellWidth - 48));
    }
    const blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/png'));
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `liveflow-event-list-box-page-${String(currentPage + 1).padStart(2, '0')}.png`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    showToast(`PNG halaman ${currentPage + 1} berhasil dibuat.`);
  } catch (error) {
    console.error(error);
    showToast('PNG gagal dibuat. Jalankan demo melalui run-demo.bat.');
  } finally {
    elements.export.disabled = false;
    elements.export.textContent = 'Unduh PNG';
  }
}

elements.form.addEventListener('submit', (event) => {
  event.preventDefault();
  if (events.length >= maxEvents) { showToast(`Demo dibatasi maksimal ${maxEvents} Event.`); return; }
  const gift = giftById(selectedGiftId);
  const title = elements.title.value.trim() || gift.name;
  events.push(createEvent(gift.id, title));
  currentPage = Math.max(0, getPageCount() - 1);
  elements.title.value = '';
  renderAll();
  showToast(`${title} ditambahkan ke Event List Box.`);
});
elements.trigger.addEventListener('click', () => setPickerOpen(elements.menu.hidden));
elements.search.addEventListener('input', renderGiftOptions);
elements.search.addEventListener('keydown', (event) => { if (event.key === 'Escape') setPickerOpen(false); });
elements.clearSearch.addEventListener('click', () => { elements.search.value = ''; renderGiftOptions(); elements.search.focus(); });
document.addEventListener('mousedown', (event) => { if (!elements.picker.contains(event.target)) setPickerOpen(false); });
elements.perRow.addEventListener('change', () => { currentPage = 0; renderPreview(); });
elements.previous.addEventListener('click', () => { if (currentPage > 0) { currentPage -= 1; renderPreview(); } });
elements.next.addEventListener('click', () => { if (currentPage < getPageCount() - 1) { currentPage += 1; renderPreview(); } });
elements.reset.addEventListener('click', () => { loadExamples(); showToast('Contoh awal dimuat kembali.'); });
elements.export.addEventListener('click', exportPage);

renderSelectedGift();
loadExamples();
