import test from "node:test";
import assert from "node:assert/strict";

import { filterVisibleItems, groupBySection } from "../lib/launchpad-visibility.mjs";

test("anonymous user only sees public launchpad items", () => {
  const items = [
    { id: 1, visibility: "public" },
    { id: 2, visibility: "admin-only" }
  ];

  const visible = filterVisibleItems(items, false);
  assert.deepEqual(visible.map((x) => x.id), [1]);
});

test("admin sees public and admin-only launchpad items", () => {
  const items = [
    { id: 1, visibility: "public" },
    { id: 2, visibility: "admin-only" },
    { id: 3, visibility: "unknown" },
    { id: 4, visibility: "public", enabled: false }
  ];

  const visible = filterVisibleItems(items, true);
  assert.deepEqual(visible.map((x) => x.id), [1, 2]);
});

test("groupBySection sorts by section and sortOrder", () => {
  const grouped = groupBySection([
    { id: 2, section: "Ops", sortOrder: 20, enabled: true },
    { id: 1, section: "Ops", sortOrder: 10, enabled: true },
    { id: 3, section: "", sortOrder: 5, enabled: true }
  ]);

  assert.deepEqual(grouped.map((x) => x.section), ["Ops", "General"]);
  assert.deepEqual(grouped[0].items.map((x) => x.id), [1, 2]);
});
