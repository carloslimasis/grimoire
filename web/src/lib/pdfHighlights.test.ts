import { describe, expect, it } from "vitest";
import { selectionRects } from "./pdfHighlights";

const page = { left: 100, top: 50, width: 400, height: 500 };

describe("selectionRects", () => {
  it("expresses boxes as fractions of the page", () => {
    expect(selectionRects([{ left: 140, top: 100, width: 200, height: 20 }], page)).toEqual([
      { x: 0.1, y: 0.1, w: 0.5, h: 0.04 },
    ]);
  });

  it("clips to the page, drops slivers and duplicates", () => {
    const rects = selectionRects(
      [
        { left: 80, top: 100, width: 100, height: 20 },
        { left: 80, top: 100, width: 100, height: 20 },
        { left: 200, top: 300, width: 0.2, height: 20 },
      ],
      page,
    );
    expect(rects).toEqual([{ x: 0, y: 0.1, w: 0.2, h: 0.04 }]);
  });

  it("is empty for a selection outside the page", () => {
    expect(selectionRects([{ left: 0, top: 0, width: 50, height: 10 }], page)).toEqual([]);
  });
});
