import test from "node:test";
import assert from "node:assert/strict";

import { buildHomepageModel } from "../lib/homepage-mode.mjs";

test("homepage model for anonymous user only keeps public cards", () => {
  const model = buildHomepageModel(
    [
      { id: 1, title: "Public", visibility: "public", section: "Apps", sortOrder: 1 },
      { id: 2, title: "Admin", visibility: "admin-only", section: "Ops", sortOrder: 1 }
    ],
    null
  );

  assert.equal(model.isAdmin, false);
  assert.equal(model.shortcuts.length, 0);
  assert.deepEqual(model.groupedItems.flatMap((section) => section.items.map((x) => x.id)), [1]);
});

test("homepage model for admin keeps public and admin-only cards and shortcuts", () => {
  const model = buildHomepageModel(
    [
      { id: 1, title: "Public", visibility: "public", section: "Apps", sortOrder: 1 },
      { id: 2, title: "Admin", visibility: "admin-only", section: "Ops", sortOrder: 1 }
    ],
    { username: "admin" }
  );

  assert.equal(model.isAdmin, true);
  assert.equal(model.shortcuts.length, 2);
  assert.deepEqual(
    model.groupedItems.flatMap((section) => section.items.map((x) => x.id)),
    [1, 2]
  );
});
