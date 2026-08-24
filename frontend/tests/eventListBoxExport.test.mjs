import assert from 'node:assert/strict';
import {createEventListBoxPNG} from '../src/lib/eventListBoxExport.ts';

class TestPath2D {
  constructor(path) {
    this.path = path;
  }
}

globalThis.Path2D = TestPath2D;

const renders = [];
globalThis.document = {
  fonts: {load: async () => []},
  createElement: (tag) => {
    assert.equal(tag, 'canvas');
    const calls = {fills: [], strokes: 0, fillTexts: [], strokeTexts: [], translates: [], shadowColors: []};
    const context = {
      beginPath() {},
      moveTo() {},
      arcTo() {},
      closePath() {},
      save() {},
      restore() {},
      translate: (...args) => calls.translates.push(args),
      scale() {},
      fill: (path) => calls.fills.push(path),
      stroke: () => { calls.strokes += 1; },
      fillText: (...args) => calls.fillTexts.push(args),
      strokeText: (...args) => calls.strokeTexts.push(args),
      measureText: (text) => ({width: String(text).length * 10}),
      set shadowColor(value) { calls.shadowColors.push(value); },
      set shadowBlur(_value) {},
    };
    const canvas = {
      width: 0,
      height: 0,
      getContext: (kind) => kind === '2d' ? context : null,
      toDataURL: () => 'data:image/png;base64,test',
    };
    renders.push(calls);
    return canvas;
  },
};

const item = {
  id: 'event-1',
  title: 'Spawn TNT',
  icon: {prefix: 'fas', iconName: 'square', icon: [10, 10, [], '', 'M0 0h10v10H0z']},
  iconText: '10',
};

const render = async (hideBoxes, hideText) => {
  await createEventListBoxPNG({items: [item], columns: 5, darkBackground: false, hideBoxes, hideText});
  return renders.at(-1);
};

const complete = await render(false, false);
assert.equal(complete.strokes, 2, 'visual and caption boxes should be drawn by default');
assert(complete.fillTexts.some(([text]) => text === 'Spawn TNT'), 'caption text should be drawn by default');
assert(complete.fillTexts.some(([text]) => text === '10'), 'icon text should be drawn by default');

const withoutBoxes = await render(true, false);
assert.equal(withoutBoxes.strokes, 0, 'Hide boxes should remove visual and caption box strokes');
assert(withoutBoxes.strokeTexts.some(([text]) => text === 'Spawn TNT'), 'boxless caption should have a readable outline');
assert(withoutBoxes.strokeTexts.some(([text]) => text === '10'), 'boxless icon text should have a readable outline');
assert(withoutBoxes.shadowColors.includes('rgba(8,15,21,.98)'), 'boxless icon should have a readable shadow');

const withoutText = await render(false, true);
assert.equal(withoutText.strokes, 1, 'Hide text should retain only the visual box');
assert(!withoutText.fillTexts.some(([text]) => text === 'Spawn TNT'), 'Hide text should omit the caption');
assert(withoutText.translates[0][1] > complete.translates[0][1], 'Hide text should center the visual vertically');

const withoutBoxesOrText = await render(true, true);
assert.equal(withoutBoxesOrText.strokes, 0, 'combined options should draw no boxes');
assert(!withoutBoxesOrText.fillTexts.some(([text]) => text === 'Spawn TNT'), 'combined options should omit the caption');

console.log('Event List Box canvas assertions passed for all visibility combinations.');
