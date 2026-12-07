// Makes public/app-icon-192.png from the brand kit's 512px app icon (design/brand/scholartie,
// "2 Web icons"), which has no 192px size. Run it once after the kit changes and commit the
// result: node scripts/make-icon-192.mjs. sharp comes with Next.js; it is not a dependency of
// this project, and nothing runs this at build or request time.
import path from "node:path";
import { fileURLToPath } from "node:url";

import sharp from "sharp";

const frontend = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const source = path.join(frontend, "public", "app-icon-512.png");
const target = path.join(frontend, "public", "app-icon-192.png");

await sharp(source).resize(192, 192, { kernel: "lanczos3" }).png({ compressionLevel: 9 }).toFile(target);
console.log(`wrote ${path.relative(frontend, target)}`);
