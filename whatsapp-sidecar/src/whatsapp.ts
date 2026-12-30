import path from 'node:path';
import fs from 'node:fs';
import {randomUUID} from 'node:crypto';
import makeWASocket, {
    Browsers,
    DisconnectReason,
    downloadMediaMessage,
    fetchLatestWaWebVersion,
    useMultiFileAuthState,
    WAVersion,
    WAMessage,
    WASocket,
    proto,
} from '@whiskeysockets/baileys';
import {Boom} from '@hapi/boom';
import pino from 'pino';
import QRCode from 'qrcode';

import {Config} from './config';
import {jidToPhone, phoneToJid} from './phone';
import {postWebhook} from './webhook';
import {baileysVersion} from './version';

export type ConnectionStatus = 'connecting' | 'qr' | 'connected' | 'disconnected';

// mapeamento tipo de mensagem de mídia recebida -> chave usada ao reenviar
// (Baileys usa chaves diferentes por categoria: image/video/audio/document)
type OutgoingMediaKind = 'image' | 'video' | 'audio' | 'document';

function mediaKindForMime(mime: string): OutgoingMediaKind {
    if (mime.startsWith('image/')) return 'image';
    if (mime.startsWith('video/')) return 'video';
    if (mime.startsWith('audio/')) return 'audio';
    return 'document';
}

// SendError é um erro de envio com o código HTTP que o servidor local
// devolve ao app e uma mensagem para mostrar na tela.
export class SendError extends Error {
    constructor(
        readonly httpStatus: number,
        message: string,
    ) {
        super(message);
    }
}

// asSendError traduz erros do Baileys/WhatsApp no envio para uma mensagem
// clara; o detalhe técnico continua no log.
export function asSendError(err: unknown): SendError {
    if (err instanceof SendError) return err;
    const boom = err as {isBoom?: boolean; message?: string; data?: unknown; output?: {statusCode?: number}};
    if (boom?.isBoom) {
        const code = typeof boom.data === 'number' ? boom.data : boom.output?.statusCode;
        return new SendError(502, `O WhatsApp recusou o envio (${boom.message ?? 'erro'}${code ? `, código ${code}` : ''}).`);
    }
    return new SendError(500, err instanceof Error ? err.message : 'erro interno');
}

export interface SendResult {
    waMessageId: string;
}

// WhatsAppManager encapsula todo o ciclo de vida da conexão Baileys: conectar,
// reconectar automaticamente (exceto quando deslogado manualmente), expor
// status/QR para o Go consultar via HTTP, mandar texto/mídia e notificar o Go
// (via webhook) de tudo que chega. É deliberadamente uma classe com estado
// mutável simples — só existe uma conexão WhatsApp por processo, não precisa
// de nada mais sofisticado.
export class WhatsAppManager {
    private readonly config: Config;
    private readonly logger = pino({level: 'silent'});
    private sock: WASocket | null = null;
    private status: ConnectionStatus = 'connecting';
    private qrDataUrl: string | null = null;
    private connectedPhone: string | null = null;
    private loggedOut = false;
    // Versão do WhatsApp Web anunciada na conexão. A que vem embutida no
    // Baileys envelhece e o WhatsApp passa a recusar a conexão com 405 (sem
    // QR); por isso a atual é lida em web.whatsapp.com ao conectar.
    private waVersion: WAVersion | null = null;
    private lastCloseCode: number | undefined | null = null;
    // Motivo da última queda, em português, para a tela de Configurações
    // mostrar em vez de "Aguardando QR code..." sem explicação.
    private reason: string | null = null;
    // Sessões recusadas seguidas: evita apagar e recriar sem pausa se o
    // WhatsApp recusar também a sessão nova.
    private sessionResets = 0;
    // Conteúdo das últimas mensagens enviadas, para o getMessage (reenvio).
    private readonly sentMessages = new Map<string, proto.IMessage>();

    constructor(config: Config) {
        this.config = config;
        fs.mkdirSync(this.config.sessionDir, {recursive: true});
        fs.mkdirSync(path.join(this.config.mediaDir, 'incoming'), {recursive: true});
    }

    getStatus() {
        return {status: this.status, phone: this.connectedPhone, reason: this.reason ?? undefined, baileysVersion};
    }

    getQr() {
        return this.qrDataUrl;
    }

    async start(): Promise<void> {
        const {state, saveCreds} = await useMultiFileAuthState(this.config.sessionDir);

        if (!this.waVersion) {
            const latest = await fetchLatestWaWebVersion({signal: AbortSignal.timeout(10_000)});
            if (latest.isLatest) {
                this.waVersion = latest.version;
                console.log(`versão do WhatsApp Web: ${latest.version.join('.')}`);
            } else {
                console.error(`não consegui obter a versão do WhatsApp Web, usando a do Baileys (${latest.version.join('.')})`);
            }
        }

        const sock = makeWASocket({
            auth: state,
            ...(this.waVersion ? {version: this.waVersion} : {}),
            logger: this.logger,
            browser: Browsers.appropriate('OdontoArch'),
            printQRInTerminal: false,
            // Quando o celular do paciente pede reenvio (não conseguiu
            // decifrar), o Baileys precisa do conteúdo da mensagem enviada.
            getMessage: async (key) => (key.id ? this.sentMessages.get(key.id) : undefined),
        });
        this.sock = sock;

        sock.ev.on('creds.update', saveCreds);

        sock.ev.on('connection.update', (update) => {
            void this.handleConnectionUpdate(update);
        });

        sock.ev.on('messages.upsert', ({messages, type}) => {
            if (type !== 'notify') return;
            for (const msg of messages) {
                void this.handleIncomingMessage(msg);
            }
        });

        sock.ev.on('messages.update', (updates) => {
            for (const {key, update} of updates) {
                if (update.status == null || !key.id) continue;
                void postWebhook(this.config, {
                    type: 'message.status',
                    waMessageId: key.id,
                    status: mapAckStatus(Number(update.status)),
                });
            }
        });
    }

    private async handleConnectionUpdate(update: Partial<{connection: string; lastDisconnect: {error: unknown}; qr: string}>) {
        const {connection, lastDisconnect, qr} = update;

        if (qr) {
            this.status = 'qr';
            this.reason = null;
            this.qrDataUrl = await QRCode.toDataURL(qr);
            await postWebhook(this.config, {type: 'connection', status: 'qr', qr: this.qrDataUrl});
        }

        if (connection === 'open') {
            this.status = 'connected';
            this.qrDataUrl = null;
            this.lastCloseCode = null;
            this.reason = null;
            this.sessionResets = 0;
            const jid = this.sock?.user?.id ?? '';
            this.connectedPhone = jid ? jidToPhone(jid) : null;
            await postWebhook(this.config, {type: 'connection', status: 'connected', phone: this.connectedPhone ?? undefined});
        }

        if (connection === 'close') {
            const boom = lastDisconnect?.error as Boom | undefined;
            const statusCode = boom?.output?.statusCode;
            // Sessão salva recusada pelo WhatsApp: 401 (aparelho desconectado
            // no celular ou credenciais inválidas), 403 e 500 (sessão
            // corrompida). Reconectar com ela não adianta e não gera QR; o
            // caminho é apagar a sessão e começar de novo com um QR.
            const sessionRejected =
                !this.loggedOut &&
                (statusCode === DisconnectReason.loggedOut ||
                    statusCode === DisconnectReason.forbidden ||
                    statusCode === DisconnectReason.badSession);
            const shouldReconnect = !this.loggedOut && !sessionRejected;

            this.status = 'disconnected';
            this.connectedPhone = null;
            await postWebhook(this.config, {type: 'connection', status: 'disconnected'});

            // O motivo vai para o log do app (stdout do sidecar), uma vez por
            // código seguido, para a próxima falha não ficar invisível.
            if (statusCode !== this.lastCloseCode) {
                console.error(`conexão com o WhatsApp fechou: ${statusCode ?? 'sem código'} ${boom?.message ?? ''}`.trim());
                this.lastCloseCode = statusCode;
            }
            // 405: versão recusada. Busca a atual de novo na próxima tentativa.
            if (statusCode === 405) {
                this.waVersion = null;
            }
            this.reason = describeClose(statusCode, boom?.message);

            if (sessionRejected) {
                this.sessionResets++;
                console.error(`sessão do WhatsApp recusada (${statusCode}); apagando a sessão salva e gerando QR novo`);
                this.reason = 'O WhatsApp recusou a sessão salva. Gerando um QR code novo...';
                this.qrDataUrl = null;
                try {
                    this.sock?.end(undefined);
                } catch {
                    // a conexão já está fechada
                }
                fs.rmSync(this.config.sessionDir, {recursive: true, force: true});
                fs.mkdirSync(this.config.sessionDir, {recursive: true});
                this.status = 'connecting';
                const pause = this.sessionResets > 1 ? Math.min(60_000, 5_000 * this.sessionResets) : 1_000;
                await new Promise((resolve) => setTimeout(resolve, pause));
                await this.start();
                return;
            }

            if (shouldReconnect) {
                this.status = 'connecting';
                // Pausa curta: sem ela, uma recusa vira um laço de reconexão
                // a cada poucos segundos.
                await new Promise((resolve) => setTimeout(resolve, statusCode === DisconnectReason.restartRequired ? 0 : 3_000));
                await this.start();
            }
        }
    }

    private async handleIncomingMessage(msg: WAMessage): Promise<void> {
        if (msg.key.fromMe) return;
        // Desde a troca de endereçamento do WhatsApp (LID), conversas 1:1
        // podem chegar como "...@lid"; o número de telefone vem em
        // remoteJidAlt. Sem número, não dá para casar com paciente.
        const remote = msg.key.remoteJid ?? '';
        const jid = remote.endsWith('@s.whatsapp.net')
            ? remote
            : remote.endsWith('@lid') && msg.key.remoteJidAlt?.endsWith('@s.whatsapp.net')
              ? msg.key.remoteJidAlt
              : null;
        if (!jid) return;

        const content = msg.message;
        if (!content) return;

        const body =
            content.conversation ??
            content.extendedTextMessage?.text ??
            content.imageMessage?.caption ??
            content.videoMessage?.caption ??
            content.documentMessage?.caption ??
            undefined;

        let mediaPath: string | undefined;
        let mediaMime: string | undefined;
        let mediaOriginalName: string | undefined;

        const mediaMessage =
            content.imageMessage ?? content.videoMessage ?? content.audioMessage ?? content.documentMessage;

        if (mediaMessage) {
            try {
                const buffer = (await downloadMediaMessage(
                    msg,
                    'buffer',
                    {},
                    {logger: this.logger, reuploadRequest: this.sock!.updateMediaMessage},
                )) as Buffer;

                mediaMime = mediaMessage.mimetype ?? 'application/octet-stream';
                mediaOriginalName = (content.documentMessage?.fileName as string | undefined) ?? undefined;
                const ext = extensionForMime(mediaMime);
                const fileName = `${randomUUID()}${ext}`;
                const fullPath = path.join(this.config.mediaDir, 'incoming', fileName);
                fs.writeFileSync(fullPath, buffer);
                mediaPath = fullPath;
            } catch (err) {
                console.error('falha ao baixar mídia recebida:', err);
            }
        }

        await postWebhook(this.config, {
            type: 'message.in',
            conversationPhone: jidToPhone(jid),
            displayName: msg.pushName ?? undefined,
            waMessageId: msg.key.id ?? randomUUID(),
            body,
            mediaPath,
            mediaMime,
            mediaOriginalName,
            timestamp: Number(msg.messageTimestamp ?? Date.now() / 1000),
        });
    }

    // resolveJid usa a própria consulta do WhatsApp (onWhatsApp) para achar o
    // JID de fato registrado para o número — mais confiável do que montar o
    // JID na mão, porque resolve sozinho a ambiguidade do 9º dígito dos
    // celulares brasileiros (o número pode estar cadastrado com ou sem ele).
    private async resolveJid(phone: string): Promise<string> {
        const digits = phone.replace(/\D/g, '');
        let results: {jid: string; exists: unknown}[] | undefined;
        try {
            results = await this.sock!.onWhatsApp(digits);
        } catch (err) {
            console.error('onWhatsApp falhou, usando conversão direta:', err);
            return phoneToJid(digits);
        }
        const found = results?.find((r) => r.exists);
        if (found) {
            return found.jid;
        }
        // A consulta funcionou e o WhatsApp não achou o número.
        throw new SendError(422, `O número ${digits} não tem WhatsApp.`);
    }

    async sendText(phone: string, text: string): Promise<SendResult> {
        if (!this.sock || this.status !== 'connected') {
            throw new SendError(409, 'WhatsApp não está conectado.');
        }
        const jid = await this.resolveJid(phone);
        const result = await this.sock.sendMessage(jid, {text});
        this.rememberSent(result);
        return {waMessageId: result?.key.id ?? ''};
    }

    async sendMedia(
        phone: string,
        filePath: string,
        mimeType: string,
        fileName: string,
        caption?: string,
    ): Promise<SendResult> {
        if (!this.sock || this.status !== 'connected') {
            throw new SendError(409, 'WhatsApp não está conectado.');
        }
        const jid = await this.resolveJid(phone);
        const kind = mediaKindForMime(mimeType);
        const buffer = fs.readFileSync(filePath);

        const payload =
            kind === 'image'
                ? {image: buffer, caption, mimetype: mimeType}
                : kind === 'video'
                  ? {video: buffer, caption, mimetype: mimeType}
                  : kind === 'audio'
                    ? {audio: buffer, mimetype: mimeType, ptt: false}
                    : {document: buffer, mimetype: mimeType, fileName, caption};

        const result = await this.sock.sendMessage(jid, payload);
        this.rememberSent(result);
        return {waMessageId: result?.key.id ?? ''};
    }

    private rememberSent(result: WAMessage | undefined): void {
        if (!result?.key.id || !result.message) return;
        this.sentMessages.set(result.key.id, result.message);
        while (this.sentMessages.size > 500) {
            const oldest = this.sentMessages.keys().next().value;
            if (oldest === undefined) break;
            this.sentMessages.delete(oldest);
        }
    }

    async logout(): Promise<void> {
        this.loggedOut = true;
        this.reason = null;
        this.sessionResets = 0;
        try {
            await this.sock?.logout();
        } catch (err) {
            console.error('erro ao deslogar:', err);
        }
        fs.rmSync(this.config.sessionDir, {recursive: true, force: true});
        this.status = 'disconnected';
        this.connectedPhone = null;
        this.qrDataUrl = null;
        this.loggedOut = false;
        await this.start();
    }
}

// describeClose traduz o código de queda do Baileys para a tela.
function describeClose(statusCode: number | undefined, message: string | undefined): string {
    switch (statusCode) {
        case DisconnectReason.loggedOut:
            return 'O aparelho foi desconectado pelo celular.';
        case DisconnectReason.connectionReplaced:
            return 'A conexão foi aberta em outro lugar com a mesma sessão.';
        case DisconnectReason.connectionLost: // mesmo código de timedOut (408)
            return 'Sem conexão com o WhatsApp (internet?). Tentando de novo...';
        case DisconnectReason.restartRequired:
            return 'Reconectando...';
        case 405:
            return 'O WhatsApp recusou a versão do app. Tentando de novo com a versão atual...';
        default:
            return `A conexão com o WhatsApp caiu (${statusCode ?? 'sem código'}${message ? `: ${message}` : ''}). Tentando de novo...`;
    }
}

function mapAckStatus(status: number): 'sent' | 'delivered' | 'read' | 'failed' {
    // WAMessageStatus do Baileys: ERROR=0 PENDING=1 SERVER_ACK=2 DELIVERY_ACK=3 READ=4 PLAYED=5
    if (status <= 0) return 'failed';
    if (status >= 4) return 'read';
    if (status === 3) return 'delivered';
    return 'sent';
}

const extensionByMime: Record<string, string> = {
    'image/jpeg': '.jpg',
    'image/png': '.png',
    'image/gif': '.gif',
    'image/webp': '.webp',
    'video/mp4': '.mp4',
    'audio/ogg': '.ogg',
    'audio/ogg; codecs=opus': '.ogg',
    'audio/mpeg': '.mp3',
    'application/pdf': '.pdf',
};

function extensionForMime(mime: string): string {
    return extensionByMime[mime] ?? '';
}
