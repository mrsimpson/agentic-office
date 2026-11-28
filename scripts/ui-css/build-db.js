#!/usr/bin/env node
// Builds the base style sheet with the theme of the Deutsche Bahn for local use (make ui-db-theme).
//
// This is optional and never part of the repository or of a release. The DB theme and its fonts are
// design assets of the Deutsche Bahn under the DB Designs License: they may be used by DB and its
// contractors and must not be redistributed. So the output goes only to bin/ui-db-theme/, which git
// ignores, and nothing in this script or in its output is committed.
//
// Input:
//   the theme style sheet  @db-ux/db-theme (pinned in db/package.json, version 7.3.1; the style
//                          sheets of this package are not encrypted), installed by make ui-db-theme
//                          into db/node_modules. If it is missing, the same file of a DB theme
//                          package in DB_THEME_SRC is used.
//   the fonts              DB_THEME_SRC, the environment variable: a node_modules folder that holds
//                          the decrypted font package (@db-ux-inner-source/db-theme-fonts or
//                          @db-ux/db-theme-fonts, with *.woff2 files; *.enc files do not work).
//                          See README.md, section "DB theme (local, optional)".
//
// Output (the folder that "office-hub preview -theme" reads):
//   bin/ui-db-theme/base.css           our base (the same components as make ui-css) with the DB theme
//   bin/ui-db-theme/fonts/*.woff2      the fonts that base.css links, copied byte for byte
//   bin/ui-db-theme/LICENSE-NOTICE.txt
//
// What changes in the theme style sheet: the @font-face rules of the fonts that we do not copy and
// the declarations that point to images (logos, scrollbar buttons; the images are not copied) are
// left out, white space is removed, and the address of each font is rewritten to fonts/<file>.
// The font files and the values of the theme stay as they are.
"use strict";
const fs = require("node:fs");
const path = require("node:path");
const { root, read, minify, packageInfo, baseBody, checkDefined } = require("./base.js");

const outDir = path.join(root, "bin", "ui-db-theme");

// The only place that this script writes to. It refuses every other path.
function inside(p) {
  const abs = path.resolve(p);
  if (abs !== outDir && !abs.startsWith(outDir + path.sep)) {
    throw new Error(`refusing to write outside ${outDir}: ${abs}`);
  }
  return abs;
}
function write(rel, data) {
  const file = inside(path.join(outDir, rel));
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, data);
}

const src = process.env.DB_THEME_SRC;
if (!src) {
  console.error(
    "DB_THEME_SRC is not set.\n" +
      "Set it to a node_modules folder that holds the decrypted fonts of the DB theme, for example\n" +
      "  DB_THEME_SRC=/path/to/a-db-project/node_modules make ui-db-theme\n" +
      "It needs @db-ux-inner-source/db-theme-fonts (or @db-ux/db-theme-fonts) with *.woff2 files.\n" +
      'See scripts/ui-css/README.md, section "DB theme (local, optional)".',
  );
  process.exit(2);
}
if (!fs.statSync(src, { throwIfNoEntry: false })?.isDirectory()) {
  throw new Error(`DB_THEME_SRC is not a folder: ${src}`);
}

// The fonts that the pages use. The text font in regular and bold, the head font in regular and in
// the heaviest weight that it has (the base asks for "bolder" in headings). No italics: no page
// asks for them. Every other @font-face rule of the theme is left out.
const fontWeights = {
  "DB Neo Screen Sans": [400, 700],
  "DB Neo Screen Head": [400, 900],
};

// Where a package is looked for, first match wins.
const themeRoots = [path.join(__dirname, "db", "node_modules"), src];
const fontRoots = [src];
const themePackages = ["@db-ux/db-theme", "@db-ux-inner-source/db-theme"];
const fontPackages = ["@db-ux-inner-source/db-theme-fonts", "@db-ux/db-theme-fonts"];

function findFile(roots, packages, rel, accept) {
  for (const r of roots) {
    for (const p of packages) {
      const file = path.join(r, p, rel);
      if (fs.existsSync(file) && (!accept || accept(file))) return { pkgDir: path.join(r, p), file };
    }
  }
  return null;
}

// A real font: the first four bytes of a woff2 file are "wOF2". An encrypted file is not.
function isWoff2(file) {
  const fd = fs.openSync(file, "r");
  try {
    const b = Buffer.alloc(4);
    fs.readSync(fd, b, 0, 4, 0);
    return b.toString("latin1") === "wOF2";
  } finally {
    fs.closeSync(fd);
  }
}

// skipComment returns the index after the comment that starts at i.
function skipComment(css, i) {
  const e = css.indexOf("*/", i + 2);
  if (e < 0) throw new Error("unterminated comment in the theme");
  return e + 2;
}

// splitRules splits a style sheet into its top-level rules: { prelude, body }, where body is the text
// between the braces (null for a statement without a block). It knows strings and comments.
function splitRules(css) {
  const rules = [];
  const n = css.length;
  let i = 0;
  const skipString = () => {
    const q = css[i++];
    while (i < n && css[i] !== q) i += css[i] === "\\" ? 2 : 1;
    i++;
  };
  while (i < n) {
    const start = i;
    while (i < n && css[i] !== "{" && css[i] !== ";") {
      if (css.startsWith("/*", i)) i = skipComment(css, i);
      else if (css[i] === '"' || css[i] === "'") skipString();
      else i++;
    }
    const prelude = css.slice(start, i).replace(/\/\*[\s\S]*?\*\//g, "").trim();
    if (i >= n) {
      if (prelude) throw new Error(`the theme ends inside a rule: ${prelude.slice(0, 60)}`);
      break;
    }
    if (css[i] === ";") {
      i++;
      if (prelude) rules.push({ prelude, body: null });
      continue;
    }
    i++; // {
    const bodyStart = i;
    let depth = 1;
    while (i < n && depth > 0) {
      if (css.startsWith("/*", i)) i = skipComment(css, i);
      else if (css[i] === '"' || css[i] === "'") skipString();
      else {
        if (css[i] === "{") depth++;
        else if (css[i] === "}") depth--;
        i++;
      }
    }
    if (depth !== 0) throw new Error(`unbalanced braces in the theme near: ${prelude.slice(0, 60)}`);
    rules.push({ prelude, body: css.slice(bodyStart, i - 1) });
  }
  return rules;
}

// splitDeclarations splits the body of a rule at the semicolons that are not inside () or a string.
function splitDeclarations(body) {
  const out = [];
  let depth = 0;
  let cur = "";
  for (let i = 0; i < body.length; i++) {
    const c = body[i];
    if (c === '"' || c === "'") {
      cur += c;
      i++;
      while (i < body.length && body[i] !== c) {
        if (body[i] === "\\") cur += body[i++];
        cur += body[i] ?? "";
        i++;
      }
      cur += c;
      continue;
    }
    if (c === "(") depth++;
    if (c === ")") depth--;
    if (c === ";" && depth === 0) {
      out.push(cur);
      cur = "";
    } else cur += c;
  }
  if (cur.trim()) out.push(cur);
  return out.map((d) => d.trim()).filter(Boolean);
}

const themeCss = findFile(themeRoots, themePackages, path.join("build", "styles", "rollup.css"));
if (!themeCss) {
  throw new Error(
    "no build/styles/rollup.css of a DB theme found: run make ui-db-theme (it installs @db-ux/db-theme " +
      "into scripts/ui-css/db/node_modules), or put a DB theme package into DB_THEME_SRC.",
  );
}
const themeInfo = JSON.parse(fs.readFileSync(path.join(themeCss.pkgDir, "package.json"), "utf8"));

const fontsUsed = new Map(); // file name -> source file
const keptRules = [];
const propertyNames = new Set();
let droppedFontFaces = 0;
let droppedImages = 0;

for (const rule of splitRules(fs.readFileSync(themeCss.file, "utf8"))) {
  if (rule.body === null) throw new Error(`the theme has a statement that this build does not handle: ${rule.prelude}`);
  if (rule.prelude.startsWith("@property")) {
    propertyNames.add(rule.prelude.replace("@property", "").trim());
    keptRules.push(`${rule.prelude}{${splitDeclarations(rule.body).map((d) => minify(d)).join(";")}}`);
    continue;
  }
  if (rule.prelude === "@font-face") {
    const decls = splitDeclarations(rule.body);
    const get = (name) => {
      const d = decls.find((x) => x.startsWith(name + ":"));
      return d ? d.slice(name.length + 1).trim() : "";
    };
    const family = get("font-family").replace(/^["']|["']$/g, "");
    const weight = Number(get("font-weight"));
    const wanted = fontWeights[family] && get("font-style") === "normal" && fontWeights[family].includes(weight);
    const m = /url\(\s*["']?[^"')]*?([A-Za-z0-9._-]+\.woff2)["']?\s*\)/.exec(get("src"));
    if (!wanted || !m) {
      droppedFontFaces++;
      continue;
    }
    const found = findFile(fontRoots, fontPackages, path.join("build", "assets", m[1]), isWoff2);
    if (!found) {
      throw new Error(
        `the font ${m[1]} is not available as a woff2 file in ${fontPackages.map((p) => path.join(src, p)).join(" or ")}. ` +
          "Encrypted files (*.enc) do not work: use the decrypted packages.",
      );
    }
    fontsUsed.set(m[1], found.file);
    const kept = decls.map((d) => (d.startsWith("src:") ? `src:url("fonts/${m[1]}") format("woff2")` : minify(d)));
    keptRules.push(`@font-face{${kept.join(";")}}`);
    continue;
  }
  if (rule.prelude.startsWith("@")) throw new Error(`the theme has a rule that this build does not handle: ${rule.prelude}`);
  // A normal rule: leave out the declarations that point to images; the images are not copied.
  const decls = splitDeclarations(rule.body).filter((d) => {
    if (/url\(/.test(d)) {
      droppedImages++;
      return false;
    }
    return true;
  });
  if (decls.length > 0) keptRules.push(`${minify(rule.prelude)}{${decls.map((d) => minify(d)).join(";")}}`);
}

if (fontsUsed.size === 0) throw new Error("the theme has none of the fonts that the pages use");

// The theme registers every token with @property and an initial value (the brand colour, the fonts,
// the sizes). The foundations declare default values of the same tokens on :root, and a declared
// value beats an initial value, so that file is left out here and the theme gives the values.
// check: every token that it declares must be registered by the theme, else it would be undefined.
const skipped = "defaults/default-variables.css";
const declared = [...minify(read(path.join(__dirname, "node_modules", "@db-ux", "core-foundations", "build", "styles"), skipped)).matchAll(/(--[a-z0-9-]+):/g)].map((m) => m[1]);
const unregistered = declared.filter((t) => !propertyNames.has(t));
if (unregistered.length > 0) {
  throw new Error(`the theme does not define ${unregistered.length} tokens that the base needs, for example ${unregistered.slice(0, 5).join(", ")}`);
}
const body = baseBody([skipped]) + "\n" + keptRules.join("\n");

// The pages allow no external files: the only url() in the result are the fonts below fonts/.
for (const m of body.matchAll(/url\(([^)]*)\)/g)) {
  if (!/^"fonts\/[A-Za-z0-9._-]+\.woff2"$/.test(m[1])) throw new Error(`unexpected url(${m[1]}) in the style sheet`);
}
for (const [what, re] of [["@import", /@import/], ["base64", /base64/]]) {
  if (re.test(body)) throw new Error(`the style sheet contains ${what}`);
}
checkDefined(body, propertyNames);

const fnd = packageInfo("core-foundations");
const cmp = packageInfo("core-components");
const banner =
  "/* DB THEME BUILD FOR LOCAL USE. Generated by scripts/ui-css/build-db.js; do not edit, do not commit,\n" +
  " do not redistribute. Contains DB Designs (the theme and the fonts of the Deutsche Bahn) under the\n" +
  " DB Designs License: for DB and its contractors only. See LICENSE-NOTICE.txt in this folder.\n" +
  ` Contains parts of ${fnd.name} ${fnd.version} and ${cmp.name} ${cmp.version} (Apache License 2.0)\n` +
  ` and the style sheet of ${themeInfo.name} ${themeInfo.version}. */\n`;
const css = banner + body + "\n";

const notice = `DB design assets: not part of the open source repository

This folder contains DB Designs of the Deutsche Bahn: the theme style sheet
(${themeInfo.name} ${themeInfo.version}) and the fonts (DB Neo Screen Sans and DB Neo Screen
Head). They are licensed under the DB Designs License.

- Use them only for DB and for contractors who work for DB.
- Do not redistribute them: do not publish this folder, do not attach it to an issue or a pull
  request, do not put it into a release, an image or a package.
- Do not commit it. It is not part of the open source repository of this project. The folder
  bin/ is ignored by git for this reason.

The components of the DB UX Design System version 3 in base.css are licensed under the Apache
License 2.0 (${fnd.name} ${fnd.version}, ${cmp.name} ${cmp.version}).
`;

fs.rmSync(inside(outDir), { recursive: true, force: true });
write("base.css", css);
write("LICENSE-NOTICE.txt", notice);
for (const [name, file] of fontsUsed) write(path.join("fonts", name), fs.readFileSync(file));

const { gzipSync } = require("node:zlib");
console.log(
  `theme: ${themeInfo.name} ${themeInfo.version}\n` +
    `fonts: ${[...fontsUsed.keys()].join(", ")}\n` +
    `left out of the theme: ${droppedFontFaces} @font-face rules, ${droppedImages} image declarations\n` +
    `base.css: ${Buffer.byteLength(css)} bytes, ${gzipSync(css).length} bytes gzip; written to ${path.relative(root, outDir)}/`,
);
