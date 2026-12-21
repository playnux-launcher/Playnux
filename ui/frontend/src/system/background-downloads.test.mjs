import assert from "node:assert/strict";
import test from "node:test";
import { createBackgroundDownloads } from "./background-downloads.ts";

test("publishes queue progress and retains completion for the theme to display", async () => {
  const snapshots = [];
  let applyFinished;
  const applied = new Promise((resolve) => { applyFinished = resolve; });
  const downloads = createBackgroundDownloads(String, (progress) => snapshots.push(progress));
  downloads.enqueue("Artwork", ["a", "b"], async (item) => item.toUpperCase(), () => applyFinished(), (item) => item);
  assert.equal(snapshots[0].active, true);
  assert.equal(snapshots[0].label, "Artwork");
  await applied;
  await new Promise((resolve) => setImmediate(resolve));
  const complete = snapshots.at(-1);
  assert.equal(complete.active, false);
  assert.equal(complete.label, "Artwork");
  assert.equal(complete.total, 2);
  assert.equal(complete.finished, 2);
});

test("publishes the latest error with the failed count", async () => {
  const snapshots = [];
  const downloads = createBackgroundDownloads(() => "network failed", (progress) => snapshots.push(progress));
  downloads.enqueue("Artwork", ["a"], async () => { throw new Error("private details"); }, () => undefined);
  await new Promise((resolve) => setTimeout(resolve, 0));
  await new Promise((resolve) => setImmediate(resolve));
  const complete = snapshots.at(-1);
  assert.equal(complete.active, false);
  assert.equal(complete.failures, 1);
  assert.equal(complete.error, "network failed");
});
