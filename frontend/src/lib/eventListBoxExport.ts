import type {IconDefinition} from '@fortawesome/fontawesome-svg-core';

export type EventListBoxExportItem = {
  id: string;
  title: string;
  imageUrl?: string;
  icon: IconDefinition;
  iconColor?: string;
  iconText?: string;
  visualText?: {
    prefix: string;
    value: string;
  };
};

type ExportOptions = {
  items: EventListBoxExportItem[];
  columns: number;
  darkBackground: boolean;
  hideBoxes: boolean;
  hideText: boolean;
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

const loadImageElement = (source: string) => new Promise<HTMLImageElement>((resolve, reject) => {
  const image = new Image();
  image.onload = () => resolve(image);
  image.onerror = reject;
  image.src = source;
});

const loadCanvasImage = async (source: string) => {
  const response = await fetch(source, {cache: 'force-cache'});
  if (!response.ok) throw new Error(`Image request returned HTTP ${response.status}`);
  const objectURL = URL.createObjectURL(await response.blob());
  try {
    const image = await loadImageElement(objectURL);
    return {image, release: () => URL.revokeObjectURL(objectURL)};
  } catch (error) {
    URL.revokeObjectURL(objectURL);
    throw error;
  }
};

const drawIcon = (
  context: CanvasRenderingContext2D,
  icon: IconDefinition,
  x: number,
  y: number,
  size: number,
  inset = 18,
  color = '#38bce5',
  outlined = false,
) => {
  const [width, height, , , pathData] = icon.icon;
  const scale = Math.min((size - inset * 2) / width, (size - inset * 2) / height);
  context.save();
  context.translate(x + (size - width * scale) / 2, y + (size - height * scale) / 2);
  context.scale(scale, scale);
  context.fillStyle = color;
  if (outlined) {
    context.shadowColor = 'rgba(8,15,21,.98)';
    context.shadowBlur = 8;
  }
  (Array.isArray(pathData) ? pathData : [pathData]).forEach((path) => context.fill(new Path2D(path)));
  context.restore();
};

const drawIconText = (context: CanvasRenderingContext2D, value: string, x: number, y: number, size: number, outlined: boolean) => {
  let fontSize = Math.round(size * .27);
  const maximumWidth = size * .53;
  context.save();
  context.textAlign = 'center';
  context.textBaseline = 'middle';
  while (fontSize > Math.round(size * .13)) {
    context.font = `900 ${fontSize}px Arial, sans-serif`;
    if (context.measureText(value).width <= maximumWidth) break;
    fontSize -= 1;
  }
  context.fillStyle = '#fff';
  context.font = `900 ${fontSize}px Arial, sans-serif`;
  if (outlined) {
    context.strokeStyle = 'rgba(8,15,21,.98)';
    context.lineWidth = Math.max(4, Math.round(size * .04));
    context.lineJoin = 'round';
    context.strokeText(value, x + size / 2, y + size * .52, maximumWidth);
  }
  context.fillText(value, x + size / 2, y + size * .52, maximumWidth);
  context.restore();
};

const fittedFontSize = (context: CanvasRenderingContext2D, text: string, maximumWidth: number, preferredSize: number, minimumSize: number) => {
  let size = preferredSize;
  while (size > minimumSize) {
    context.font = `400 ${size}px "Luckiest Guy", "Arial Black", sans-serif`;
    if (context.measureText(text).width <= maximumWidth) break;
    size -= 1;
  }
  return size;
};

const drawVisualText = (
  context: CanvasRenderingContext2D,
  visualText: NonNullable<EventListBoxExportItem['visualText']>,
  x: number,
  y: number,
  size: number,
  outlined: boolean,
) => {
  const centerX = x + size / 2;
  const prefixSize = Math.max(18, Math.round(size * .2));
  context.save();
  const valueSize = fittedFontSize(context, visualText.value, size * .82, Math.round(size * .32), Math.round(size * .2));
  context.fillStyle = '#fff';
  context.textAlign = 'center';
  context.textBaseline = 'middle';
  context.font = `800 ${prefixSize}px Arial, sans-serif`;
  if (outlined) {
    context.strokeStyle = 'rgba(8,15,21,.98)';
    context.lineWidth = Math.max(4, Math.round(size * .045));
    context.lineJoin = 'round';
    context.strokeText(visualText.prefix, centerX, y + size * .34, size * .82);
  }
  context.fillText(visualText.prefix, centerX, y + size * .34, size * .82);
  context.font = `400 ${valueSize}px "Luckiest Guy", "Arial Black", sans-serif`;
  if (outlined) context.strokeText(visualText.value, centerX, y + size * .63, size * .86);
  context.fillText(visualText.value, centerX, y + size * .63, size * .86);
  context.restore();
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

export async function createEventListBoxPNG({items, columns, darkBackground, hideBoxes, hideText}: ExportOptions) {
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
  const expandedLayout = columns <= 7;
  const layoutScale = ({4: 1.2, 5: 1.14, 6: 1.08, 7: 1} as Record<number, number>)[columns] || 1;
  const sevenColumnWidth = (canvas.width - 24 * 6) / 7;
  const scaledCellWidth = sevenColumnWidth * layoutScale;
  const scaledGapX = expandedLayout && columns < 7
    ? (canvas.width - scaledCellWidth * columns) / (columns + 1)
    : 24;
  const padX = expandedLayout ? (columns < 7 ? scaledGapX : 0) : 70;
  const padY = expandedLayout ? 0 : 55;
  const gapX = scaledGapX;
  const gapY = expandedLayout ? 0 : 22;
  const cellWidth = expandedLayout
    ? scaledCellWidth
    : (canvas.width - padX * 2 - gapX * (columns - 1)) / columns;
  const cellHeight = (canvas.height - padY * 2 - gapY * (rows - 1)) / rows;
  const fontSize = (expandedLayout ? Math.round(32 * layoutScale) : 23) + 8;
  const imageLimit = expandedLayout ? Math.round(156 * layoutScale) : 104;
  const rowPitch = expandedLayout ? canvas.height / rows : cellHeight + gapY;
  const verticalInset = expandedLayout ? Math.round(8 * layoutScale) : 0;
  const visualGap = expandedLayout ? Math.round(8 * layoutScale) : 14;
  context.textAlign = 'center';
  context.textBaseline = 'middle';

  for (let index = 0; index < items.length; index += 1) {
    const item = items[index];
    const column = index % columns;
    const row = Math.floor(index / columns);
    const cellX = padX + column * (cellWidth + gapX);
    const cellY = expandedLayout ? row * rowPitch : padY + row * rowPitch;
    const captionWidth = cellWidth * (expandedLayout ? 1 : .9);
    context.font = `400 ${fontSize}px "Luckiest Guy", "Arial Black", sans-serif`;
    const lines = hideText ? [] : balancedLines(context, item.title, captionWidth - 34);
    const singleLineHeight = 60;
    const doubleLineHeight = Math.round(94 * layoutScale);
    const captionHeight = hideText ? 0 : expandedLayout ? (lines.length > 1 ? doubleLineHeight : singleLineHeight) : 90;
    const availableImageHeight = expandedLayout
      ? rowPitch - verticalInset * 2 - (hideText ? 0 : visualGap) - captionHeight
      : cellHeight * .57;
    const imageSize = Math.min(cellWidth * (expandedLayout ? .62 : .48), expandedLayout ? availableImageHeight : cellHeight * .57, imageLimit);
    const imageX = cellX + (cellWidth - imageSize) / 2;
    const imageY = hideText
      ? cellY + ((expandedLayout ? rowPitch : cellHeight) - imageSize) / 2
      : cellY + (expandedLayout ? verticalInset : 2);
    if (!hideBoxes) {
      roundedRect(context, imageX, imageY, imageSize, imageSize, 20);
      context.fillStyle = 'rgba(15,23,30,.94)';
      context.fill();
      context.lineWidth = 4;
      context.strokeStyle = 'rgba(8,15,21,.98)';
      context.stroke();
    }

    let imageDrawn = false;
    if (item.imageUrl) {
      try {
        const resource = await loadCanvasImage(item.imageUrl);
        try {
          const sourceWidth = resource.image.naturalWidth || resource.image.width;
          const sourceHeight = resource.image.naturalHeight || resource.image.height;
          const inset = 14;
          const ratio = Math.min((imageSize - inset * 2) / sourceWidth, (imageSize - inset * 2) / sourceHeight);
          const drawWidth = sourceWidth * ratio;
          const drawHeight = sourceHeight * ratio;
          context.drawImage(resource.image, imageX + (imageSize - drawWidth) / 2, imageY + (imageSize - drawHeight) / 2, drawWidth, drawHeight);
          imageDrawn = true;
        } finally {
          resource.release();
        }
      } catch {
        imageDrawn = false;
      }
    }
    if (!imageDrawn) {
      if (item.visualText) drawVisualText(context, item.visualText, imageX, imageY, imageSize, hideBoxes);
      else {
        drawIcon(
          context,
          item.icon,
          imageX,
          imageY,
          imageSize,
          expandedLayout ? Math.max(10, Math.round(imageSize * .075)) : 18,
          item.iconColor,
          hideBoxes,
        );
        if (item.iconText) drawIconText(context, item.iconText, imageX, imageY, imageSize, hideBoxes);
      }
    }

    if (!hideText) {
      const captionX = cellX + (cellWidth - captionWidth) / 2;
      const captionY = imageY + imageSize + visualGap;
      if (!hideBoxes) {
        roundedRect(context, captionX, captionY, captionWidth, captionHeight, 20);
        context.fillStyle = 'rgba(15,23,30,.94)';
        context.fill();
        context.lineWidth = 4;
        context.strokeStyle = 'rgba(8,15,21,.98)';
        context.stroke();
      }
      context.fillStyle = '#fff';
      context.font = `400 ${fontSize}px "Luckiest Guy", "Arial Black", sans-serif`;
      context.textAlign = 'center';
      context.textBaseline = 'middle';
      const lineHeight = fontSize;
      const firstY = captionY + captionHeight / 2 - ((lines.length - 1) * lineHeight) / 2 + 5;
      lines.forEach((line, lineIndex) => {
        const lineY = firstY + lineIndex * lineHeight;
        if (hideBoxes) {
          context.strokeStyle = 'rgba(8,15,21,.98)';
          context.lineWidth = Math.max(5, Math.round(fontSize * .16));
          context.lineJoin = 'round';
          context.strokeText(line, cellX + cellWidth / 2, lineY);
        }
        context.fillText(line, cellX + cellWidth / 2, lineY);
      });
    }
  }
  return canvas.toDataURL('image/png');
}
