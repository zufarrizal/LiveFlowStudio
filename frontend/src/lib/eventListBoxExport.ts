import type {IconDefinition} from '@fortawesome/fontawesome-svg-core';

export type EventListBoxExportItem = {
  id: string;
  title: string;
  imageUrl?: string;
  icon: IconDefinition;
};

type ExportOptions = {
  items: EventListBoxExportItem[];
  columns: number;
  darkBackground: boolean;
};

const rows = 4;

const roundedRect = (context: CanvasRenderingContext2D, x: number, y: number, width: number, height: number, radius: number) => {
  const safeRadius = Math.min(radius, width / 2, height / 2);
  context.beginPath();
  context.moveTo(x + safeRadius, y);
  context.arcTo(x + width, y, x + width, y + height, safeRadius);
  context.arcTo(x + width, y + height, x, y + height, safeRadius);
  context.arcTo(x, y + height, x, y, safeRadius);
  context.arcTo(x, y, x + width, y, safeRadius);
  context.closePath();
};

const loadImage = (source: string) => new Promise<HTMLImageElement>((resolve, reject) => {
  const image = new Image();
  image.crossOrigin = 'anonymous';
  image.onload = () => resolve(image);
  image.onerror = reject;
  image.src = source;
});

const iconDataURL = (icon: IconDefinition) => {
  const [width, height, , , paths] = icon.icon;
  const pathElements = (Array.isArray(paths) ? paths : [paths])
    .map((path) => `<path fill="#38bce5" d="${path}"/>`)
    .join('');
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}">${pathElements}</svg>`)}`;
};

const balancedLines = (context: CanvasRenderingContext2D, value: string, maximumWidth: number) => {
  const words = value.trim().split(/\s+/).filter(Boolean);
  if (!words.length) return ['Untitled Event'];
  const complete = words.join(' ');
  if (context.measureText(complete).width <= maximumWidth) return [complete];
  let best: {lines: [string, string]; score: number} | undefined;
  for (let split = 1; split < words.length; split += 1) {
    const first = words.slice(0, split).join(' ');
    const second = words.slice(split).join(' ');
    const firstWidth = context.measureText(first).width;
    const secondWidth = context.measureText(second).width;
    if (firstWidth <= maximumWidth && secondWidth <= maximumWidth) {
      const score = Math.abs(firstWidth - secondWidth);
      if (!best || score < best.score) best = {lines: [first, second], score};
    }
  }
  if (best) return best.lines;
  const truncate = (text: string) => {
    let shortened = text;
    while (shortened.length > 1 && context.measureText(`${shortened}...`).width > maximumWidth) shortened = shortened.slice(0, -1);
    return `${shortened.trimEnd()}...`;
  };
  return [truncate(complete)];
};

export async function createEventListBoxPNG({items, columns, darkBackground}: ExportOptions) {
  const canvas = document.createElement('canvas');
  canvas.width = 1920;
  canvas.height = 1080;
  const context = canvas.getContext('2d');
  if (!context) throw new Error('PNG canvas is not available');
  await document.fonts.load('34px "Luckiest Guy"');
  if (darkBackground) {
    context.fillStyle = '#171b1f';
    context.fillRect(0, 0, canvas.width, canvas.height);
  }
  const padX = 70;
  const padY = 55;
  const gapX = 24;
  const gapY = 22;
  const cellWidth = (canvas.width - padX * 2 - gapX * (columns - 1)) / columns;
  const cellHeight = (canvas.height - padY * 2 - gapY * (rows - 1)) / rows;
  const fontSize = ({4: 36, 5: 34, 6: 28, 7: 26, 8: 23} as Record<number, number>)[columns] || 32;
  const imageLimit = ({4: 150, 5: 138, 6: 126, 7: 114, 8: 104} as Record<number, number>)[columns] || 130;
  context.textAlign = 'center';
  context.textBaseline = 'middle';

  for (let index = 0; index < items.length; index += 1) {
    const item = items[index];
    const column = index % columns;
    const row = Math.floor(index / columns);
    const cellX = padX + column * (cellWidth + gapX);
    const cellY = padY + row * (cellHeight + gapY);
    const imageSize = Math.min(cellWidth * .48, cellHeight * .57, imageLimit);
    const imageX = cellX + (cellWidth - imageSize) / 2;
    const imageY = cellY + 2;
    roundedRect(context, imageX, imageY, imageSize, imageSize, 20);
    context.fillStyle = 'rgba(15,23,30,.94)';
    context.fill();
    context.lineWidth = 4;
    context.strokeStyle = 'rgba(8,15,21,.98)';
    context.stroke();

    let visual: HTMLImageElement;
    try {
      visual = await loadImage(item.imageUrl || iconDataURL(item.icon));
    } catch {
      visual = await loadImage(iconDataURL(item.icon));
    }
    const inset = 14;
    const ratio = Math.min((imageSize - inset * 2) / visual.width, (imageSize - inset * 2) / visual.height);
    const drawWidth = visual.width * ratio;
    const drawHeight = visual.height * ratio;
    context.drawImage(visual, imageX + (imageSize - drawWidth) / 2, imageY + (imageSize - drawHeight) / 2, drawWidth, drawHeight);

    const captionHeight = 90;
    const captionWidth = cellWidth * .9;
    const captionX = cellX + (cellWidth - captionWidth) / 2;
    const captionY = imageY + imageSize + 14;
    roundedRect(context, captionX, captionY, captionWidth, captionHeight, 20);
    context.fillStyle = 'rgba(15,23,30,.94)';
    context.fill();
    context.lineWidth = 4;
    context.strokeStyle = 'rgba(8,15,21,.98)';
    context.stroke();
    context.fillStyle = '#fff';
    context.font = `400 ${fontSize}px "Luckiest Guy", "Arial Black", sans-serif`;
    const lines = balancedLines(context, item.title, captionWidth - 34);
    const lineHeight = fontSize;
    const firstY = captionY + captionHeight / 2 - ((lines.length - 1) * lineHeight) / 2 + 2;
    lines.forEach((line, lineIndex) => context.fillText(line, cellX + cellWidth / 2, firstY + lineIndex * lineHeight, captionWidth - 34));
  }
  return canvas.toDataURL('image/png');
}
