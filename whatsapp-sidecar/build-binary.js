#!/usr/bin/env node
// Empacota dist/bundle.js num binário nativo autocontido para a plataforma
// onde este script está rodando (Linux para o AppImage, Windows para o
// build via `wails build -nsis`). O alvo do pkg e o nome do binário de
// saída dependem do SO — sem isso, um `npm run build` no Windows gerava um
// binário ELF Linux chamado sem `.exe`, que o backend Go não achava nem
// conseguia executar.

const path = require("path");
const { exec } = require("@yao-pkg/pkg");

const platformMap = { linux: "linux", win32: "win", darwin: "macos" };
const archMap = { x64: "x64", arm64: "arm64" };

const pkgPlatform = platformMap[process.platform];
const pkgArch = archMap[process.arch];

if (!pkgPlatform || !pkgArch) {
  console.error(
    `plataforma/arquitetura não suportada para empacotar o sidecar: ${process.platform}/${process.arch}`,
  );
  process.exit(1);
}

const target = `node20-${pkgPlatform}-${pkgArch}`;
const outputName =
  "odontoarch-whatsapp-sidecar" + (process.platform === "win32" ? ".exe" : "");
const output = path.join("dist", outputName);

console.log(`whatsapp-sidecar: empacotando para ${target} -> ${output}`);

exec(["dist/bundle.js", "--config", "pkg.json", "--targets", target, "--output", output]).catch((err) => {
  console.error(err);
  process.exit(1);
});
