import test from "node:test";
import assert from "node:assert/strict";
import { storeInfosFromPlugins } from "./store-list.ts";

test("store settings list is derived from Core plugin store status", () => {
  const emulation = { id: "emulation", name: "Emulation", connected: true };
  const infos = [
    { id: "emulation", kind: "store", store: emulation },
    { id: "steamgriddb", kind: "metadata", store: { id: "wrong" } },
    { id: "offline", kind: "store", store: null },
  ];
  assert.deepEqual(storeInfosFromPlugins(infos), [emulation]);
});
