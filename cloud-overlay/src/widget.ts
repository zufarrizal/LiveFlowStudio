import type {WidgetEntry, WidgetKind, WidgetState} from './types';

type WidgetOptions = {
  font: string;
  fontSize: number;
  textColor: string;
  backgroundColor: string;
  accentColor: string;
  maxItems: number;
};

function safeColor(value: string | null, fallback: string): string {
  const candidate = String(value ?? '').trim();
  return /^(?:#[0-9a-f]{6}|rgba?\([\d\s.,%]+\))$/i.test(candidate) ? candidate : fallback;
}

export function widgetOptions(parameters = new URLSearchParams(location.search)): WidgetOptions {
  return {
    font: String(parameters.get('font') ?? 'Arial').trim().slice(0, 80) || 'Arial',
    fontSize: Math.min(64, Math.max(12, Number(parameters.get('fontSize')) || 22)),
    textColor: safeColor(parameters.get('textColor'), '#ffffff'),
    backgroundColor: safeColor(parameters.get('background'), 'rgba(15, 18, 24, 0.82)'),
    accentColor: safeColor(parameters.get('accent'), '#e33b6b'),
    maxItems: Math.min(20, Math.max(1, Math.trunc(Number(parameters.get('maxItems')) || 8))),
  };
}

function initials(entry: WidgetEntry): string {
  return (entry.nickname || entry.username || '?').split(/\s+/).slice(0, 2).map((part) => part[0] ?? '').join('').toUpperCase();
}

function avatar(entry: WidgetEntry): HTMLElement {
  const element = document.createElement('span');
  element.className = 'widget-avatar';
  if (/^https:\/\//i.test(entry.avatarUrl ?? '')) {
    const image = document.createElement('img');
    image.src = entry.avatarUrl ?? '';
    image.alt = '';
    element.append(image);
  } else element.textContent = initials(entry);
  return element;
}

function identity(entry: WidgetEntry): HTMLElement {
  const element = document.createElement('span');
  element.className = 'widget-identity';
  const nickname = document.createElement('strong');
  nickname.textContent = entry.nickname || entry.username;
  const username = document.createElement('small');
  username.textContent = `@${entry.username}`;
  element.append(nickname, username);
  return element;
}

function emptyMessage(kind: WidgetKind): string {
  if (kind === 'chat') return 'Waiting for chat messages...';
  if (kind === 'gift-feed') return 'Waiting for gifts...';
  if (kind === 'top-gifter') return 'Waiting for gifters...';
  return 'Waiting for likes...';
}

export function renderWidget(stage: HTMLElement, state: WidgetState, options = widgetOptions()): void {
  stage.replaceChildren();
  stage.dataset.mode = 'widget';
  if (state.active === false) return;
  const widget = document.createElement('section');
  widget.className = `stream-widget stream-widget-${state.kind}`;
  widget.style.setProperty('--widget-font', options.font);
  widget.style.setProperty('--widget-font-size', `${options.fontSize}px`);
  widget.style.setProperty('--widget-text', options.textColor);
  widget.style.setProperty('--widget-background', options.backgroundColor);
  widget.style.setProperty('--widget-accent', options.accentColor);

  const entries = state.entries.slice(0, options.maxItems);
  if (entries.length === 0) {
    const empty = document.createElement('div');
    empty.className = 'widget-empty';
    empty.textContent = emptyMessage(state.kind);
    widget.append(empty);
    stage.append(widget);
    return;
  }

  const list = document.createElement('ol');
  list.className = 'widget-list';
  entries.forEach((entry, index) => {
    const item = document.createElement('li');
    item.className = 'widget-item';
    if (state.kind === 'top-gifter' || state.kind === 'top-liker') {
      const rank = document.createElement('b');
      rank.className = 'widget-rank';
      rank.textContent = String(index + 1);
      const value = document.createElement('strong');
      value.className = 'widget-value';
      value.textContent = (entry.value ?? 0).toLocaleString();
      const suffix = document.createElement('small');
      suffix.textContent = state.kind === 'top-gifter' ? 'coins' : 'likes';
      value.append(suffix);
      item.append(rank, avatar(entry), identity(entry), value);
    } else if (state.kind === 'gift-feed') {
      const gift = document.createElement('span');
      gift.className = 'widget-gift';
      if (/^https:\/\//i.test(entry.giftImageUrl ?? '')) {
        const image = document.createElement('img');
        image.src = entry.giftImageUrl ?? '';
        image.alt = '';
        gift.append(image);
      } else gift.textContent = '🎁';
      const detail = document.createElement('span');
      detail.className = 'widget-message';
      const name = document.createElement('strong');
      name.textContent = entry.giftName || 'Gift';
      const count = document.createElement('small');
      count.textContent = `×${entry.giftCount ?? 1} · ${(entry.giftCoins ?? 0).toLocaleString()} coins`;
      detail.append(name, count);
      item.append(avatar(entry), identity(entry), detail, gift);
    } else {
      const message = document.createElement('p');
      message.className = 'widget-chat-message';
      message.textContent = entry.text ?? '';
      item.append(avatar(entry), identity(entry), message);
    }
    list.append(item);
  });
  widget.append(list);
  stage.append(widget);
}

export function demoWidgetState(kind: WidgetKind): WidgetState {
  const people = [
    {id: '1', username: 'naya_live', nickname: 'Naya'},
    {id: '2', username: 'bintang88', nickname: 'Bintang'},
    {id: '3', username: 'raka_play', nickname: 'Raka'},
  ];
  if (kind === 'chat') return {kind, entries: people.map((person, index) => ({...person, text: ['Stream-nya keren!', 'Halo semuanya 👋', 'Semangat live!'][index]}))};
  if (kind === 'gift-feed') return {kind, entries: people.map((person, index) => ({...person, giftName: ['Rose', 'Finger Heart', 'Galaxy'][index], giftCount: index + 1, giftCoins: [1, 5, 1000][index]}))};
  return {kind, entries: people.map((person, index) => ({...person, value: kind === 'top-gifter' ? [1200, 850, 430][index] : [4200, 3100, 1800][index]}))};
}
