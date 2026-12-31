import pixelmatch from "pixelmatch";
import { PNG } from "pngjs";

/**
 * Puts the design, the built page and their differences side by side in one PNG.
 * Returns that picture and the share of the page that clearly differs, in percent.
 */
export function comparePictures(designPng, builtPng) {
  const design = PNG.sync.read(designPng);
  const built = PNG.sync.read(builtPng);
  const width = Math.max(design.width, built.width);
  const height = Math.max(design.height, built.height);
  const [a, b] = [grow(design, width, height), grow(built, width, height)];
  const marks = new PNG({ width, height });
  const wrong = pixelmatch(a.data, b.data, marks.data, width, height, { threshold: 0.2 });
  const gap = 24;
  const sheet = new PNG({ width: width * 3 + gap * 2, height });
  sheet.data.fill(255);
  [a, b, marks].forEach((png, i) => PNG.bitblt(png, sheet, 0, 0, width, height, i * (width + gap), 0));
  return { sheet: PNG.sync.write(sheet), percent: (100 * wrong) / (width * height), taller: built.height - design.height };
}

function grow(png, width, height) {
  if (png.width === width && png.height === height) return png;
  const out = new PNG({ width, height });
  out.data.fill(255);
  PNG.bitblt(png, out, 0, 0, png.width, png.height, 0, 0);
  return out;
}
