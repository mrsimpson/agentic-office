// The parts that every base style sheet is built from: the pinned packages @db-ux/core-foundations and
// @db-ux/core-components (DB UX Design System version 3, plain style sheets), the list of components
// and the checks. build.js (our theme, committed output) and build-db.js (the DB theme, local only)
// both use it, so the two style sheets always hold the same components.
"use strict";
const fs = require("node:fs");
const path = require("node:path");

const root = path.resolve(__dirname, "..", "..");
const modules = path.join(__dirname, "node_modules", "@db-ux");
const foundations = path.join(modules, "core-foundations", "build", "styles");
const components = path.join(modules, "core-components", "build");

// Parts of the foundations: the tokens and the defaults of the elements. Left out on purpose:
//   default-icons.css       holds an icon font as data (no fonts)
//   default-properties.css  registers the tokens with @property (about 110 kB, no effect that we use)
//   default-container-properties.css  the same for the container sizes
//   colors/, density/, fonts/ and helpers/ classes   no page uses them yet
const foundationFiles = [
  "defaults/default-required.css",
  "defaults/default-variables.css",
  "defaults/default-container-variables.css",
  "defaults/default-root.css",
  "defaults/default-elevation.css",
  "defaults/default-fonts.css",
  "defaults/default-code.css",
];

// Components that the pages use or will use. The component folder holds one style sheet per
// component. Add a name here and run make ui-css to ship another component.
const componentNames = [
  "button", "notification", "tag", "badge", "table", "table-row", "table-head", "table-body", "table-header-cell",
  "table-data-cell", "stack", "card", "section", "divider", "link", "infotext",
  "input", "select", "textarea", "checkbox",
  "navigation", "navigation-item", "tabs", "tab-list", "tab-item", "tab-panel",
];
const componentFiles = componentNames.map((n) => `components/${n}/${n}.css`);
// Shared parts of the components.
const sharedFiles = ["styles/component-animations.css", "styles/visually-hidden.css"];

// Custom properties that no style sheet defines. The scripts of the web components set them on an
// element (table columns, drawer width) or they hold an image that we do not ship (scrollbar
// buttons, textarea resize handle). A rule that reads one of them is then ignored by the browser,
// which is what we want. Any other undefined property fails the build.
const allowedUndefined = new Set([
  "--db-color-scheme",
  "--db-table-columns",
  "--db-drawer-max-width-horizontal",
  "--db-textarea-resizer-image",
  "--db-scrollbar-button-vertical-decrement",
  "--db-scrollbar-button-vertical-increment",
  "--db-scrollbar-button-horizontal-decrement",
  "--db-scrollbar-button-horizontal-increment",
]);

function read(base, rel) {
  const file = path.join(base, rel);
  if (!fs.existsSync(file)) throw new Error(`missing in the package: ${file}`);
  return fs.readFileSync(file, "utf8");
}

// minify removes comments and white space that has no meaning. It keeps the spaces that CSS needs
// (between selectors, around + and - in calc()).
function minify(css) {
  return css
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/\s+/g, " ")
    .replace(/ ?([{};,]) ?/g, "$1")
    .replace(/([:(]) /g, "$1")
    .replace(/ \)/g, ")")
    .replace(/;}/g, "}")
    .trim();
}

function packageInfo(name) {
  return JSON.parse(fs.readFileSync(path.join(modules, name, "package.json"), "utf8"));
}

// baseBody returns the minified foundations, components and shared parts, without any theme.
// skipFoundations names foundation files to leave out: the DB theme registers every token with
// @property, and a declared default in default-variables.css would win over it.
function baseBody(skipFoundations = []) {
  const parts = [];
  for (const f of foundationFiles) if (!skipFoundations.includes(f)) parts.push(minify(read(foundations, f)));
  for (const f of componentFiles) parts.push(minify(read(components, f)));
  for (const f of sharedFiles) parts.push(minify(read(path.join(components), f)));
  return parts.join("\n");
}

// checkDefined fails when a rule reads a custom property without a fallback that no style sheet
// defines (except the short list above). extraDefined are names that a theme registers with
// @property instead of declaring them.
function checkDefined(body, extraDefined = []) {
  const defined = new Set([...body.matchAll(/(--[a-z0-9-]+):/g)].map((m) => m[1]).concat([...extraDefined]));
  const missing = new Set();
  for (const m of body.matchAll(/var\((--[a-z0-9-]+)([,)])/g)) {
    if (m[2] === ")" && !defined.has(m[1]) && !allowedUndefined.has(m[1])) missing.add(m[1]);
  }
  if (missing.size > 0) throw new Error(`custom properties without a definition: ${[...missing].join(", ")}`);
}

module.exports = { root, read, minify, packageInfo, baseBody, checkDefined };
