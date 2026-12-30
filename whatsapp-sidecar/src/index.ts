import {parseConfig} from './config';
import {startServer} from './server';
import {WhatsAppManager} from './whatsapp';
import {baileysVersion} from './version';

async function main() {
    // --version: o app pergunta qual Baileys este binário usa (botão de
    // atualizar o Baileys em Configurações), sem subir a conexão.
    if (process.argv.includes('--version')) {
        console.log(baileysVersion);
        process.exit(0);
    }
    const config = parseConfig(process.argv.slice(2));
    const manager = new WhatsAppManager(config);
    startServer(config, manager);
    await manager.start();
}

main().catch((err) => {
    console.error('erro fatal no sidecar whatsapp:', err);
    process.exit(1);
});
