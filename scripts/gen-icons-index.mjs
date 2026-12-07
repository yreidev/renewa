import { mkdirSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { gzipSync } from "node:zlib";

const __dirname = dirname(fileURLToPath(import.meta.url));
const webRequire = createRequire(resolve(__dirname, "../web/package.json"));
const simpleIconsEntry = webRequire.resolve("simple-icons");
const simpleIconsMod = await import(pathToFileURL(simpleIconsEntry).href);
const simpleIcons = simpleIconsMod.default && typeof simpleIconsMod.default === "object"
  ? simpleIconsMod.default
  : simpleIconsMod;

const outPath = resolve(__dirname, "../internal/icons/catalog.json.gz");

const entries = [];
for (const [key, val] of Object.entries(simpleIcons)) {
  if (!key.startsWith("si") || !val || typeof val !== "object") continue;
  if (!val.slug || !val.title || !val.path || !val.hex) continue;
  entries.push({
    s: String(val.slug).toLowerCase(),
    t: String(val.title),
    h: String(val.hex).toUpperCase(),
    p: String(val.path),
  });
}

entries.sort((a, b) => a.s.localeCompare(b.s));
const json = JSON.stringify(entries);
const compressed = gzipSync(Buffer.from(json, "utf8"), { level: 9 });

mkdirSync(dirname(outPath), { recursive: true });
writeFileSync(outPath, compressed);
console.log(
  `Generated ${entries.length} icons -> ${outPath} (${(compressed.byteLength / 1024).toFixed(1)} KB gzipped)`,
);
