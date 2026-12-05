// Behaviour tests for the B easter egg. The placement rule is the part that
// can break navigation if it is wrong: the letter must never sit on a control
// the user is about to click, so it is tested as a pure function.
import test from "node:test";
import assert from "node:assert/strict";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const here = dirname(fileURLToPath(import.meta.url));

const desktopEgg = require(join(here, "..", "frontend", "dist", "easteregg.js"));
const siteEgg = require(join(here, "..", "site", "easteregg.js"));

const VIEWPORT = { width: 1280, height: 800 };
const SIZE = { width: 40, height: 44 };

function sequence(values) {
  let index = 0;
  return () => values[index++ % values.length];
}

test("the letter is never placed on a control", () => {
  for (const egg of [desktopEgg, siteEgg]) {
    const obstacles = [{ x: 400, y: 300, width: 200, height: 60 }];
    // The first candidate lands inside the button; the second is clear.
    const random = sequence([0.35, 0.42, 0.8, 0.1]);
    const spot = egg.pickSpot(random, VIEWPORT, obstacles, SIZE, 12, 32, 12);
    assert.ok(spot, "a free spot exists");
    const inflated = { x: 388, y: 288, width: 224, height: 84 };
    const overlap = spot.x < inflated.x + inflated.width
      && spot.x + spot.width > inflated.x
      && spot.y < inflated.y + inflated.height
      && spot.y + spot.height > inflated.y;
    assert.equal(overlap, false, `spot ${JSON.stringify(spot)} overlaps the control`);
  }
});

test("no free spot means no letter this round", () => {
  for (const egg of [desktopEgg, siteEgg]) {
    const wall = { x: 0, y: 0, width: VIEWPORT.width, height: VIEWPORT.height };
    assert.equal(egg.pickSpot(sequence([0.5]), VIEWPORT, [wall], SIZE, 12, 32, 12), null);
  }
});

test("the pause between appearances stays inside its range", () => {
  for (const egg of [desktopEgg, siteEgg]) {
    assert.equal(egg.nextDelay(() => 0, 90000, 180000), 90000);
    assert.equal(egg.nextDelay(() => 0.9999999, 90000, 180000), 180000);
    const mid = egg.nextDelay(() => 0.5, 30000, 60000);
    assert.ok(mid >= 30000 && mid <= 60000, `mid delay ${mid} out of range`);
  }
});