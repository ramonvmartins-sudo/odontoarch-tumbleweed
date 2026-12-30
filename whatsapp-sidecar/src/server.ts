import http from 'node:http';
import {Config} from './config';
import {WhatsAppManager, asSendError} from './whatsapp';

function readJsonBody<T>(req: http.IncomingMessage): Promise<T> {
    return new Promise((resolve, reject) => {
        let raw = '';
        req.on('data', (chunk) => (raw += chunk));
        req.on('end', () => {
            if (!raw) {
                resolve({} as T);
                return;
            }
            try {
                resolve(JSON.parse(raw) as T);
            } catch (err) {
                reject(err);
            }
        });
        req.on('error', reject);
    });
}

function sendJson(res: http.ServerResponse, statusCode: number, body: unknown): void {
    const payload = JSON.stringify(body);
    res.writeHead(statusCode, {'Content-Type': 'application/json'});
    res.end(payload);
}

interface SendMessageBody {
    to: string;
    text?: string;
    mediaPath?: string;
    mediaMimeType?: string;
    mediaFileName?: string;
    caption?: string;
}

// startServer sobe o servidor HTTP local (só 127.0.0.1) que o backend Go usa
// para pilotar a conexão WhatsApp. Roteamento manual — não há biblioteca de
// router aqui, mesmo espírito do backend Go que usa net/http puro.
export function startServer(config: Config, manager: WhatsAppManager): void {
    const server = http.createServer(async (req, res) => {
        try {
            if (req.method === 'GET' && req.url === '/status') {
                sendJson(res, 200, manager.getStatus());
                return;
            }

            if (req.method === 'GET' && req.url === '/qr') {
                sendJson(res, 200, {qr: manager.getQr()});
                return;
            }

            if (req.method === 'POST' && req.url === '/logout') {
                await manager.logout();
                sendJson(res, 200, {ok: true});
                return;
            }

            if (req.method === 'POST' && req.url === '/messages/send') {
                const body = await readJsonBody<SendMessageBody>(req);
                if (!body.to) {
                    sendJson(res, 400, {error: 'campo "to" obrigatório'});
                    return;
                }
                try {
                    const result =
                        body.mediaPath && body.mediaMimeType
                            ? await manager.sendMedia(
                                  body.to,
                                  body.mediaPath,
                                  body.mediaMimeType,
                                  body.mediaFileName ?? 'arquivo',
                                  body.caption,
                              )
                            : await manager.sendText(body.to, body.text ?? '');
                    sendJson(res, 200, result);
                } catch (err) {
                    console.error('erro ao enviar mensagem:', err);
                    const sendErr = asSendError(err);
                    sendJson(res, sendErr.httpStatus, {error: sendErr.message});
                }
                return;
            }

            sendJson(res, 404, {error: 'rota não encontrada'});
        } catch (err) {
            console.error('erro ao processar requisição:', err);
            sendJson(res, 500, {error: err instanceof Error ? err.message : 'erro interno'});
        }
    });

    // Só loopback — nunca exposto na LAN, nem sequer sabe fazer isso.
    server.listen(config.port, '127.0.0.1', () => {
        console.log(`sidecar whatsapp ouvindo em 127.0.0.1:${config.port}`);
    });
}
