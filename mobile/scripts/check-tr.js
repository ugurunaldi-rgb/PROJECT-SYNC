// Fails when a text shown through tx() is missing from one of the languages.
const fs = require("fs"), path = require("path");
const ts = require(path.resolve(__dirname, "../node_modules/typescript"));
const root = path.resolve(__dirname, "..");
const load = (f) => { const m = { exports: {} }; new Function("module", "exports", ts.transpileModule(fs.readFileSync(f, "utf8"), { compilerOptions: { module: 1 } }).outputText)(m, m.exports); return m.exports.default; };
const langs = ["tr", "es", "it", "de"];
const dicts = langs.map((l) => load(path.join(root, `src/${l}.ts`)));
const files = ["App.tsx", ...["src", "src/screens"].flatMap((d) => fs.readdirSync(path.join(root, d)).filter((f) => /\.tsx?$/.test(f) && !/^(tr|es|it|de)\.ts$/.test(f)).map((f) => `${d}/${f}`))];
const missing = new Set();
for (const f of files) {
  const walk = (n) => {
    if (ts.isCallExpression(n) && n.expression.getText() === "tx" && n.arguments[0] && ts.isStringLiteralLike(n.arguments[0])) {
      const k = n.arguments[0].text;
      const lack = langs.filter((_, i) => dicts[i][k] === undefined);
      if (lack.length && /[a-z]{2}/i.test(k.replace(/\{\d\}/g, ""))) missing.add(`${f}: ${lack} ${JSON.stringify(k)}`);
    }
    ts.forEachChild(n, walk);
  };
  walk(ts.createSourceFile(f, fs.readFileSync(path.join(root, f), "utf8"), ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX));
}
// Texts shown through a variable are not seen above: whatever Turkish has, the others must too.
for (const k of Object.keys(dicts[0])) {
  const lack = langs.filter((_, i) => dicts[i][k] === undefined);
  if (lack.length) missing.add(`${lack} ${JSON.stringify(k)}`);
}
if (missing.size) { console.error([...missing].join("\n")); process.exit(1); }
console.log("all texts have all languages");
