// SPDX-License-Identifier: Apache-2.0
// A picture chosen for the brand, as it is uploaded. The server takes PNGs alone, so an SVG is drawn as one here, in
// the browser, onto a canvas: an SVG drawn as an image runs no script and loads nothing, and the server never has to
// read one. "SVG, or PNG at least 400 pixels wide" stays true.
import { t } from "@/i18n";

// What a picture is chosen for, as the server names it.
export type PictureFor = "logo" | "logo_dark" | "icon";

// The size an SVG is drawn at: a logo 1200 pixels wide, sharp wherever a document prints it, and an icon 512 square.
// Neither is ever more than the server takes, 4096 pixels each way.
export const LOGO_WIDTH = 1200;
export const ICON_SIDE = 512;
const MAX_SIDE = 4096;

// A picture as it is uploaded: the PNG, the name it is sent under, a data: URL the page shows it from until it is saved
// (the server serves no picture before then, and the page's policy shows data: pictures), and the size it was drawn
// at, 0 by 0 for a PNG the server measures itself.
export interface Picture {
  blob: Blob;
  name: string;
  url: string;
  width: number;
  height: number;
}

// isSVG says whether a file chosen is an SVG, by its type or, for a browser that gives it none, its name.
export function isSVG(file: File): boolean {
  return file.type === "image/svg+xml" || /\.svg$/i.test(file.name);
}

// dataURL is a file as a data: URL.
export function dataURL(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result));
    reader.onerror = () => reject(new Error(t("files.unreadable")));
    reader.readAsDataURL(blob);
  });
}

// length is an SVG's length as a number of pixels, from "120" or "120px"; 0 for one in other units, or none.
function length(value: string | null): number {
  const m = /^\s*([0-9.]+)\s*(px)?\s*$/.exec(value ?? "");
  const n = m ? Number(m[1]) : 0;
  return Number.isFinite(n) && n > 0 ? n : 0;
}

// ratio is an SVG's width over its height, from its viewBox, or its own width and height, or 1 when it says neither.
function ratio(svg: Element): number {
  const box = (svg.getAttribute("viewBox") ?? "")
    .trim()
    .split(/[\s,]+/)
    .map(Number);
  if (box.length === 4 && (box[2] ?? 0) > 0 && (box[3] ?? 0) > 0) {
    return (box[2] as number) / (box[3] as number);
  }
  const width = length(svg.getAttribute("width"));
  const height = length(svg.getAttribute("height"));
  return width > 0 && height > 0 ? width / height : 1;
}

// drawnSize is the size a picture of that ratio is drawn at, for its purpose: an icon square, which a picture that is
// not is centred in, and a logo 1200 wide, or 4096 tall when it is taller than that would make it.
export function drawnSize(purpose: PictureFor, widthOverHeight: number): { width: number; height: number } {
  if (purpose === "icon") {
    return { width: ICON_SIDE, height: ICON_SIDE };
  }
  const height = Math.max(1, Math.round(LOGO_WIDTH / widthOverHeight));
  return height > MAX_SIDE
    ? { width: Math.max(1, Math.round(MAX_SIDE * widthOverHeight)), height: MAX_SIDE }
    : { width: LOGO_WIDTH, height };
}

// load is an image of src, once the browser has drawn it.
function load(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error(t("files.undrawn")));
    img.src = src;
  });
}

// rasterize is a file chosen for purpose as it is uploaded: a PNG as it is, and an SVG drawn as a PNG at drawnSize. The
// SVG is given that size, keeping the viewBox it has, or one made from its own width and height, so that every browser
// draws it at that size: Firefox draws nothing of an SVG that says no size of its own.
export async function rasterize(file: File, purpose: PictureFor): Promise<Picture> {
  if (!isSVG(file)) {
    return { blob: file, name: file.name, url: await dataURL(file), width: 0, height: 0 };
  }
  const doc = new DOMParser().parseFromString(await file.text(), "image/svg+xml");
  const svg = doc.documentElement;
  if (svg.nodeName !== "svg" || doc.getElementsByTagName("parsererror").length > 0) {
    throw new Error(t("files.notSVG"));
  }
  const { width, height } = drawnSize(purpose, ratio(svg));
  const ownWidth = length(svg.getAttribute("width"));
  const ownHeight = length(svg.getAttribute("height"));
  if (!svg.hasAttribute("viewBox") && ownWidth > 0 && ownHeight > 0) {
    svg.setAttribute("viewBox", `0 0 ${ownWidth} ${ownHeight}`);
  }
  svg.setAttribute("width", String(width));
  svg.setAttribute("height", String(height));
  const img = await load(
    `data:image/svg+xml;charset=utf-8,${encodeURIComponent(new XMLSerializer().serializeToString(svg))}`,
  );
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const context = canvas.getContext("2d");
  if (!context) {
    throw new Error(t("files.undrawn"));
  }
  context.drawImage(img, 0, 0, width, height);
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
  if (!blob) {
    throw new Error(t("files.undrawn"));
  }
  return { blob, name: `${file.name.replace(/\.svg$/i, "")}.png`, url: canvas.toDataURL("image/png"), width, height };
}
