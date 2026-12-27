// Configuração do sidecar, toda via argumentos de linha de comando (nunca
// variáveis de ambiente/arquivo — o processo pai Go decide tudo isso e passa
// explicitamente no spawn, para não depender de estado externo ao processo).
//
// Uso: odontoarch-whatsapp-sidecar --port 8421 --session-dir <dir>
//        --media-dir <dir> --webhook-url http://127.0.0.1:8420/api/whatsapp/webhook
//        --webhook-token <token>

export interface Config {
    port: number;
    sessionDir: string;
    mediaDir: string;
    webhookUrl: string;
    webhookToken: string;
}

function requireArg(args: Record<string, string>, name: string): string {
    const value = args[name];
    if (!value) {
        throw new Error(`argumento obrigatório ausente: --${name}`);
    }
    return value;
}

export function parseConfig(argv: string[]): Config {
    const args: Record<string, string> = {};
    for (let i = 0; i < argv.length; i++) {
        const token = argv[i];
        if (!token.startsWith('--')) continue;
        const name = token.slice(2);
        const value = argv[i + 1];
        args[name] = value;
        i++;
    }

    return {
        port: parseInt(requireArg(args, 'port'), 10),
        sessionDir: requireArg(args, 'session-dir'),
        mediaDir: requireArg(args, 'media-dir'),
        webhookUrl: requireArg(args, 'webhook-url'),
        webhookToken: requireArg(args, 'webhook-token'),
    };
}
