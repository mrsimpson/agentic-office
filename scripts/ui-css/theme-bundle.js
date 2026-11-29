#!/usr/bin/env node
// Turns the theme of the Deutsche Bahn into a theme bundle folder for local use (make ui-theme-db).
//
// The folder is the input of "office tenant-theme set <folder>" (format office.theme.v1, see
// hub/tenant/bundle/doc.go). This is optional and never part of the repository or of a release. The
// DB theme and its fonts are design assets of the Deutsche Bahn under the DB Designs License: they
// may be used by DB and its contractors and must not be redistributed. So the output goes only to
// bin/ui-theme-db/, which git ignores, and nothing in this script or in its output is committed.
//
// Input:
//   the tokens  @db-ux/db-theme (pinned in db/package.json, version 7.3.1; its style sheets are not
//               encrypted), installed into db/node_modules by make ui-theme-db. Every token that the
//               theme registers with @property and an initial-value becomes a token of the bundle.
//   the fonts   DB_THEME_SRC, the environment variable: a node_modules folder that holds the
//               decrypted font package (@db-ux-inner-source/db-theme-fonts or @db-ux/db-theme-fonts,
//               with *.woff2 files in build/assets; *.enc files do not work). It is the node_modules
//               folder itself, not a package folder inside it.
//
// Output:
//   bin/ui-theme-db/theme.json         the description of the theme
//   bin/ui-theme-db/fonts/<name>.woff2 the font files, copied byte for byte
//   bin/ui-theme-db.LICENSE-NOTICE.txt next to the folder: the folder holds only what the CLI accepts
"use strict";
const fs = require("node:fs");
const path = require("node:path");

const root = path.resolve(__dirname, "..", "..");
const outDir = path.join(root, "bin", "ui-theme-db");
const noticeFile = path.join(root, "bin", "ui-theme-db.LICENSE-NOTICE.txt");

// The only places that this script writes to. It refuses every other path.
function inside(p) {
  const abs = path.resolve(p);
  if (abs !== outDir && !abs.startsWith(outDir + path.sep) && abs !== noticeFile) {
    throw new Error(`refusing to write outside ${outDir}: ${abs}`);
  }
  return abs;
}
function write(file, data) {
  const abs = inside(file);
  fs.mkdirSync(path.dirname(abs), { recursive: true });
  fs.writeFileSync(abs, data);
}

const fontPackages = ["@db-ux-inner-source/db-theme-fonts", "@db-ux/db-theme-fonts"];

const src = process.env.DB_THEME_SRC;
if (!src) {
  console.error(
    "DB_THEME_SRC is not set.\n" +
      "Set it to a node_modules folder that holds the decrypted fonts of the DB theme, for example\n" +
      "  DB_THEME_SRC=/path/to/a-db-project/node_modules make ui-theme-db\n" +
      "It needs @db-ux-inner-source/db-theme-fonts (or @db-ux/db-theme-fonts) with *.woff2 files.\n" +
      'See scripts/ui-css/README.md, section "DB theme bundle".',
  );
  process.exit(2);
}
if (!fs.statSync(src, { throwIfNoEntry: false })?.isDirectory()) {
  throw new Error(`DB_THEME_SRC is not a folder: ${src}`);
}
// A common mistake: DB_THEME_SRC points at a package (for example node_modules/@db-ux/db-theme)
// instead of the node_modules folder that holds the font package.
{
  const pkgFile = path.join(src, "package.json");
  let pkgName = "";
  if (fs.existsSync(pkgFile)) {
    try {
      pkgName = String(JSON.parse(fs.readFileSync(pkgFile, "utf8")).name ?? "");
    } catch {
      // not a readable package.json: ignore it, the checks below report the real problem
    }
  }
  if (pkgName.startsWith("@db-ux") || fs.existsSync(path.join(src, "build"))) {
    const expected = path.resolve(src, pkgName.includes("/") ? "../.." : "..");
    throw new Error(
      `DB_THEME_SRC is a package folder${pkgName ? ` (${pkgName})` : ""}, not a node_modules folder: ${src}\n` +
        `Set it to the node_modules folder that holds ${fontPackages[0]}, probably:\n  DB_THEME_SRC=${expected}`,
    );
  }
}

// The font faces that the pages use: the text font in regular and bold, the head font in regular
// and in the heaviest weight (the base asks for "bolder" in headings). No italics.
const faces = [
  { family: "DB Neo Screen Sans", weight: 400, source: "dbneoscreensans-regular" },
  { family: "DB Neo Screen Sans", weight: 700, source: "dbneoscreensans-bold" },
  { family: "DB Neo Screen Head", weight: 400, source: "dbneoscreenhead-regular" },
  { family: "DB Neo Screen Head", weight: 900, source: "dbneoscreenhead-black" },
];
const themePackage = path.join(__dirname, "db", "node_modules", "@db-ux", "db-theme");

const limits = { tokens: 2000, value: 200, name: 80, fontFile: 2 * 1024 * 1024, archive: 4 * 1024 * 1024 };

// The tokens: every @property with an initial-value in relative.css.
const themeCssFile = path.join(themePackage, "build", "styles", "relative.css");
if (!fs.existsSync(themeCssFile)) {
  throw new Error(`${themeCssFile} not found: run make ui-theme-db (it installs @db-ux/db-theme into scripts/ui-css/db/node_modules)`);
}
const themeInfo = JSON.parse(fs.readFileSync(path.join(themePackage, "package.json"), "utf8"));
const css = fs.readFileSync(themeCssFile, "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
const tokens = {};
for (const m of css.matchAll(/@property\s+(--[A-Za-z0-9-]+)\s*\{([^}]*)\}/g)) {
  const iv = /initial-value\s*:\s*([^;]*?)\s*(?:;|$)/.exec(m[2]);
  if (!iv) continue;
  if (m[1] in tokens) {
    // The theme registers --db-font-family-sans and -head twice, with "helvetica, arial" and
    // "Helvetica, Arial". The first one wins; a difference other than letter case is an error.
    if (tokens[m[1]].toLowerCase() !== iv[1].toLowerCase()) throw new Error(`token ${m[1]} has two different initial values`);
    continue;
  }
  tokens[m[1]] = iv[1];
}

// A light self-check of the rules of the hub (hub/tenant/bundle/doc.go). The hub does the real check
// at the upload and tells what it rejects; this catches the plain mistakes early.
const problems = [];
const names = Object.keys(tokens);
if (names.length < 1 || names.length > limits.tokens) problems.push(`${names.length} tokens (allowed: 1 to ${limits.tokens})`);
for (const [name, value] of Object.entries(tokens)) {
  if (!/^--db-[a-z0-9]+(-[a-z0-9]+)*$/.test(name) || name.length > limits.name) problems.push(`token name: ${name}`);
  if (value.length < 1 || value.length > limits.value) problems.push(`${name}: value length ${value.length}`);
  if (/url\(|var\(|calc\(|[;{}\\@<]|\/\*/.test(value)) problems.push(`${name}: forbidden text in the value`);
}

// The fonts: found in the decrypted package, real woff2 files, named for the bundle.
const fonts = [];
const files = [];
let total = 0;
for (const f of faces) {
  const file = fontPackages
    .map((p) => path.join(src, p, "build", "assets", `${f.source}.woff2`))
    .find((p) => fs.existsSync(p));
  if (!file) {
    throw new Error(
      `the font ${f.source}.woff2 was not found. Expected one of:\n` +
        fontPackages.map((p) => `  ${path.join(src, p, "build", "assets", `${f.source}.woff2`)}`).join("\n") +
        "\nDB_THEME_SRC must be the node_modules folder that holds the font package. " +
        "Encrypted files (*.enc) do not work: use the decrypted packages.",
    );
  }
  const data = fs.readFileSync(file);
  if (data.subarray(0, 4).toString("latin1") !== "wOF2") {
    throw new Error(`${file} is not a woff2 file (an encrypted file?): use the decrypted packages`);
  }
  if (data.length > limits.fontFile) problems.push(`${f.source}: font file larger than 2 MiB`);
  if (!/^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(f.source)) problems.push(`font file name: ${f.source}`);
  total += data.length;
  fonts.push({ family: f.family, weight: f.weight, style: "normal", file: `fonts/${f.source}.woff2` });
  files.push({ name: `${f.source}.woff2`, data });
}

// The font family tokens must name the families that are in fonts.
for (const t of ["--db-font-family-sans", "--db-font-family-head"]) {
  const first = /^"([^"]+)"/.exec(tokens[t] ?? "");
  if (!first || !fonts.some((f) => f.family === first[1])) problems.push(`${t} does not name a family of fonts`);
}

const json = JSON.stringify({ schema: "office.theme.v1", name: "DB", tokens, fonts }, null, 2) + "\n";
total += Buffer.byteLength(json);
if (total > limits.archive) problems.push(`bundle of ${total} bytes (allowed: ${limits.archive})`);
if (problems.length > 0) {
  throw new Error(`the theme does not fit the bundle format:\n  ${problems.slice(0, 20).join("\n  ")}${problems.length > 20 ? `\n  ... and ${problems.length - 20} more` : ""}`);
}

const notice = `DB design assets: not part of the open source repository

The folder ui-theme-db next to this file contains DB Designs of the Deutsche Bahn: the tokens of the
theme (${themeInfo.name} ${themeInfo.version}) and the fonts (DB Neo Screen Sans and DB Neo Screen
Head). They are licensed under the DB Designs License.

- Use them only for DB and for contractors who work for DB.
- Do not redistribute them: do not publish the folder, do not attach it to an issue or a pull
  request, do not put it into a release, an image or a package.
- Do not commit it. It is not part of the open source repository of this project. The folder
  bin/ is ignored by git for this reason.
`;

fs.rmSync(inside(outDir), { recursive: true, force: true });
write(path.join(outDir, "theme.json"), json);
for (const f of files) write(path.join(outDir, "fonts", f.name), f.data);
write(noticeFile, notice);

console.log(
  `theme: ${themeInfo.name} ${themeInfo.version}\n` +
    `tokens: ${names.length}\n` +
    `fonts: ${fonts.map((f) => `${f.family} ${f.weight}`).join(", ")}\n` +
    `written to ${path.relative(root, outDir)}/ (${total} bytes; DB assets, never commit or publish)\n` +
    `upload:   office tenant-theme set ${path.relative(root, outDir)}`,
);
