import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { connectorPath, isVisible } from "./connectors.ts";

describe("connectorPath", () => {
  it("joins the side chunk on the left to the result chunk on the right", () => {
    const d = connectorPath(50, { top: 10, bottom: 30 }, { top: 100, bottom: 140 }, true);
    assert.equal(d, "M0,10 C25,10 25,100 50,100 L50,140 C25,140 25,30 0,30 Z");
  });

  it("mirrors for the remote strip (side pane on the right)", () => {
    const d = connectorPath(50, { top: 10, bottom: 30 }, { top: 100, bottom: 140 }, false);
    assert.equal(d, "M0,100 C25,100 25,10 50,10 L50,30 C25,30 25,140 0,140 Z");
  });

  it("draws the remote strip as the local one with the panes swapped", () => {
    const side = { top: 10, bottom: 30 };
    const result = { top: 100, bottom: 140 };
    // ConnectorLayer always draws left → right: the remote strip passes (result, side).
    assert.equal(connectorPath(50, side, result, false), connectorPath(50, result, side, true));
  });

  it("draws a point on the left (an added chunk) as a fan", () => {
    const d = connectorPath(44, { top: 80, bottom: 80 }, { top: 80, bottom: 140 }, true);
    assert.equal(d, "M0,80 C22,80 22,80 44,80 L44,140 C22,140 22,80 0,80 Z");
  });

  it("draws a point on the right (a deleted chunk) as a wedge", () => {
    const d = connectorPath(44, { top: 80, bottom: 120 }, { top: 100, bottom: 100 }, true);
    assert.equal(d, "M0,80 C22,80 22,100 44,100 L44,100 C22,100 22,120 0,120 Z");
  });

  it("draws empty ranges as a line (zero height on one side)", () => {
    const d = connectorPath(40, { top: 20, bottom: 20 }, { top: 20, bottom: 60 }, true);
    assert.equal(d, "M0,20 C20,20 20,20 40,20 L40,60 C20,60 20,20 0,20 Z");
  });

  it("rounds coordinates to one decimal", () => {
    const d = connectorPath(10, { top: 1.234, bottom: 2.25 }, { top: 3.333, bottom: 4 }, true);
    assert.ok(d.startsWith("M0,1.2 C5,1.2 5,3.3 10,3.3"), d);
  });
});

describe("isVisible", () => {
  it("culls connectors entirely above or below the strip", () => {
    assert.equal(isVisible({ top: -50, bottom: -10 }, { top: -40, bottom: -20 }, 500), false);
    assert.equal(isVisible({ top: 600, bottom: 700 }, { top: 510, bottom: 520 }, 500), false);
    assert.equal(isVisible({ top: -50, bottom: -10 }, { top: 490, bottom: 520 }, 500), true);
  });

  it("culls against a visible part that does not start at the layer's top", () => {
    // A scrolled gutter: only y from 1000 to 1500 is on screen.
    assert.equal(isVisible({ top: 100, bottom: 200 }, { top: 120, bottom: 160 }, 1500, 1000), false);
    assert.equal(isVisible({ top: 1600, bottom: 1700 }, { top: 1620, bottom: 1660 }, 1500, 1000), false);
    assert.equal(isVisible({ top: 900, bottom: 950 }, { top: 1100, bottom: 1130 }, 1500, 1000), true);
    assert.equal(isVisible({ top: 1200, bottom: 1250 }, { top: 1210, bottom: 1240 }, 1500, 1000), true);
  });
});
