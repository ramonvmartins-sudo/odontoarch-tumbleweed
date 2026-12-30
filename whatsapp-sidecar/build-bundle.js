#!/usr/bin/env node
// Gera dist/bundle.js com o esbuild e prepara o que o binário precisa:
// - usa a versão CommonJS do baileys-core (a ESM acha os .wasm por
//   import.meta.url, que não existe num bundle CommonJS) e copia os .wasm
//   para dist/wasm, ao lado do bundle (no binário do pkg eles entram como
//   assets, ver pkg.json);
// - grava no bundle a versão do Baileys usada, que o sidecar informa em
//   /status e em --version (o app usa isso no botão de atualizar o Baileys).
const fs = require("fs");
const path = require("path");
const esbuild = require("esbuild");

const baileysVersion = require("./node_modules/@whiskeysockets/baileys/package.json").version;

esbuild
  .build({
    entryPoints: ["src/index.ts"],
    bundle: true,
    platform: "node",
    target: "node20",
    outfile: "dist/bundle.js",
    alias: { "baileys-core": "./node_modules/baileys-core/dist/index.cjs" },
    define: { __BAILEYS_VERSION__: JSON.stringify(baileysVersion) },
    logLevel: "warning",
  })
  .then(() => {
    const src = path.join(__dirname, "node_modules", "baileys-core", "dist", "wasm");
    const dst = path.join(__dirname, "dist", "wasm");
    fs.mkdirSync(dst, { recursive: true });
    for (const name of fs.readdirSync(src)) {
      if (name.endsWith(".wasm")) fs.copyFileSync(path.join(src, name), path.join(dst, name));
    }
    console.log(`whatsapp-sidecar: bundle pronto com Baileys ${baileysVersion}`);
  })
  .catch((err) => {
    console.error(err);
    process.exit(1);
  });
