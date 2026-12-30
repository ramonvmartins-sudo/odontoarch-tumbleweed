// Versão do Baileys embutida no bundle pelo build-bundle.js (define do
// esbuild). Fora do bundle (tsx em desenvolvimento) não existe.
declare const __BAILEYS_VERSION__: string | undefined;

export const baileysVersion: string = typeof __BAILEYS_VERSION__ === 'string' ? __BAILEYS_VERSION__ : 'desenvolvimento';
