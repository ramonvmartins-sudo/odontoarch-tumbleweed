#!/usr/bin/env node
// Copia os .wasm do baileys-core para dist/wasm. O bundle usa a versão
// CommonJS do baileys-core (alias no build:bundle), que procura os .wasm em
// __dirname/wasm, ou seja, ao lado do dist/bundle.js; no binário do pkg eles
// entram como assets (campo "pkg" do package.json).
const fs = require("fs");
const path = require("path");

const src = path.join(__dirname, "node_modules", "baileys-core", "dist", "wasm");
const dst = path.join(__dirname, "dist", "wasm");
fs.mkdirSync(dst, { recursive: true });
for (const name of fs.readdirSync(src)) {
  if (name.endsWith(".wasm")) {
    fs.copyFileSync(path.join(src, name), path.join(dst, name));
  }
}
console.log(`whatsapp-sidecar: wasm do baileys-core copiado para ${dst}`);
