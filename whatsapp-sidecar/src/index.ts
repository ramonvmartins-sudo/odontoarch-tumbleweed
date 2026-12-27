import {parseConfig} from './config';
import {startServer} from './server';
import {WhatsAppManager} from './whatsapp';

async function main() {
    const config = parseConfig(process.argv.slice(2));
    const manager = new WhatsAppManager(config);
    startServer(config, manager);
    await manager.start();
}

main().catch((err) => {
    console.error('erro fatal no sidecar whatsapp:', err);
    process.exit(1);
});
