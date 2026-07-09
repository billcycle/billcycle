// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { drawnSize, isSVG, rasterize } from "@/utils/rasterize";

// The browser's drawing, which jsdom has none of: an image that loads (or fails to) as soon as it is given its source,
// and a canvas that hands back a PNG of what was drawn.
let drawn: { src: string; width: number; height: number }[] = [];
let failing = false;
class FakeImage {
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  set src(value: string) {
    drawn.push({ src: value, width: 0, height: 0 });
    queueMicrotask(() => (failing ? this.onerror?.() : this.onload?.()));
  }
}
const drawImage = vi.fn((_img: unknown, _x: number, _y: number, width: number, height: number) => {
  const last = drawn.at(-1);
  if (last) Object.assign(last, { width, height });
});
let context: { drawImage: typeof drawImage } | null = { drawImage };
let png: Blob | null = new Blob(["\x89PNG"], { type: "image/png" });

beforeEach(() => {
  drawn = [];
  failing = false;
  context = { drawImage };
  png = new Blob(["\x89PNG"], { type: "image/png" });
  vi.stubGlobal("Image", FakeImage);
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockImplementation(
    () => context as unknown as CanvasRenderingContext2D,
  );
  vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation((done: BlobCallback) => done(png));
  vi.spyOn(HTMLCanvasElement.prototype, "toDataURL").mockReturnValue("data:image/png;base64,iVBORw0K");
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const svg = (body: string, name = "logo.svg"): File => new File([body], name, { type: "image/svg+xml" });
// drawnSVG is the SVG the image was given, read back from its data: URL.
const drawnSVG = (): Document =>
  new DOMParser().parseFromString(
    decodeURIComponent((drawn.at(-1)?.src ?? "").replace(/^data:image\/svg\+xml;charset=utf-8,/, "")),
    "image/svg+xml",
  );

describe("rasterize", () => {
  it("leaves a PNG as it is, and shows it from a data: URL", async () => {
    const file = new File(["\x89PNG"], "fjord-works.png", { type: "image/png" });
    const picture = await rasterize(file, "logo");
    expect(picture.blob).toBe(file);
    expect(picture.name).toBe("fjord-works.png");
    expect(picture.url).toMatch(/^data:image\/png;base64,/);
    expect(drawn).toHaveLength(0);
  });

  it.each([
    ["a logo, by its viewBox", '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 60"/>', "logo", 1200, 240],
    [
      "a logo, by its own size",
      '<svg xmlns="http://www.w3.org/2000/svg" width="186px" height="36"/>',
      "logo_dark",
      1200,
      232,
    ],
    ["a logo saying no size", '<svg xmlns="http://www.w3.org/2000/svg"/>', "logo", 1200, 1200],
    [
      "a logo taller than the most",
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0,0,100,1000"/>',
      "logo",
      410,
      4096,
    ],
    ["an icon", '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 186 36"/>', "icon", 512, 512],
  ] as const)("draws %s as a PNG", async (_, body, purpose, width, height) => {
    const picture = await rasterize(svg(body), purpose);
    expect(picture).toMatchObject({
      blob: png,
      name: "logo.png",
      url: "data:image/png;base64,iVBORw0K",
      width,
      height,
    });
    expect(drawn.at(-1)).toMatchObject({ width, height });
    const root = drawnSVG().documentElement;
    expect(root.getAttribute("width")).toBe(String(width));
    expect(root.getAttribute("height")).toBe(String(height));
  });

  it("keeps the shape of an SVG that says only its own size, by a viewBox made from it", async () => {
    await rasterize(svg('<svg xmlns="http://www.w3.org/2000/svg" width="186" height="36"/>'), "logo");
    expect(drawnSVG().documentElement.getAttribute("viewBox")).toBe("0 0 186 36");
  });

  it("takes an SVG the browser gave no type, by its name", async () => {
    const file = new File(['<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2 1"/>'], "Logo.SVG");
    expect(isSVG(file)).toBe(true);
    expect((await rasterize(file, "logo")).name).toBe("Logo.png");
  });

  it("refuses an SVG that cannot be read", async () => {
    await expect(rasterize(svg("<html><body>not a picture"), "logo")).rejects.toThrow("not an SVG");
    await expect(rasterize(svg("<html/>"), "logo")).rejects.toThrow("not an SVG");
  });

  it("says an SVG the browser could not draw could not be", async () => {
    const body = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2 1"/>';
    failing = true;
    await expect(rasterize(svg(body), "logo")).rejects.toThrow("could not be drawn");
    failing = false;
    context = null;
    await expect(rasterize(svg(body), "logo")).rejects.toThrow("could not be drawn");
    context = { drawImage };
    png = null;
    await expect(rasterize(svg(body), "logo")).rejects.toThrow("could not be drawn");
  });

  it("says a file that could not be read could not be", async () => {
    vi.spyOn(FileReader.prototype, "readAsDataURL").mockImplementation(function (this: FileReader) {
      queueMicrotask(() => this.onerror?.(new ProgressEvent("error") as ProgressEvent<FileReader>));
    });
    await expect(rasterize(new File(["x"], "a.png", { type: "image/png" }), "icon")).rejects.toThrow(
      "could not be read",
    );
  });
});

describe("drawnSize", () => {
  it.each([
    ["icon", 3, 512, 512],
    ["logo", 5, 1200, 240],
    ["logo", 0.25, 1024, 4096],
    ["logo", 10000, 1200, 1],
  ] as const)("draws a %s %s wide to tall at %s by %s", (purpose, ratio, width, height) => {
    expect(drawnSize(purpose, ratio)).toEqual({ width, height });
  });
});
