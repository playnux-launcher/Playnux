import test from 'node:test';
import assert from 'node:assert/strict';
import { loadArtworkImage } from './artwork-images.ts';

class FakeImage extends EventTarget {
  dataset = {};
  attrs = new Map();
  isConnected = true;
  box = { width: 0, height: 48 };
  getBoundingClientRect() { return this.box; }
  set src(value) { this.attrs.set('src', value); }
  get src() { return this.attrs.get('src') ?? ''; }
  removeAttribute(name) { this.attrs.delete(name); }
  setAttribute(name, value) { this.attrs.set(name, value); }
  hasAttribute(name) { return this.attrs.has(name); }
}

let observerCallback;

function setupObserver() {
  globalThis.window = { devicePixelRatio: 1 };
  globalThis.document = {
    baseURI: 'http://localhost/',
    documentElement: { hasAttribute: () => false },
  };
  globalThis.HTMLImageElement = FakeImage;
  globalThis.ResizeObserver = class {
    constructor(callback) { observerCallback = callback; }
    observe() {}
    unobserve() {}
  };
  return (entries) => {
    if (!observerCallback) throw new Error('ResizeObserver was not created');
    observerCallback(entries);
  };
}

test('auto-width logo keeps its height thumbnail to avoid swapping when width resolves', () => {
  const notify = setupObserver();
  const image = new FakeImage();
  const source = '/artwork/logo.png';
  loadArtworkImage(image, source, 'logo');
  assert.equal(image.src, `/artwork/optimized/height/48?src=${encodeURIComponent(source)}`);
  image.box = { width: 160, height: 48 };
  notify([{ target: image }]);
  assert.equal(image.src, `/artwork/optimized/height/48?src=${encodeURIComponent(source)}`);
});

test('artwork resizing ignores tiny changes and updates only after a real size change', () => {
  const notify = setupObserver();
  const image = new FakeImage();
  image.box = { width: 320, height: 480 };
  const source = '/artwork/cover.png';
  loadArtworkImage(image, source, 'cover');
  assert.equal(image.src, `/artwork/optimized/height/480?src=${encodeURIComponent(source)}`);
  image.box = { width: 320, height: 486 };
  notify([{ target: image }]);
  assert.equal(image.src, `/artwork/optimized/height/480?src=${encodeURIComponent(source)}`);
  image.box = { width: 420, height: 630 };
  notify([{ target: image }]);
  assert.equal(image.src, `/artwork/optimized/height/630?src=${encodeURIComponent(source)}`);
});
