import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const source = await readFile(new URL('./media.ts', import.meta.url), 'utf8');

test('trailer preference is read after the configured bridge is installed', () => {
  assert.match(source, /let preferSound = true;/);
  assert.match(source, /export function backgroundTrailer[\s\S]*?preferSound = bridge\(\)\.preferences\.get\("trailer_sound", true\);/);
  assert.doesNotMatch(source, /let preferSound = bridge\(\)/);
});
