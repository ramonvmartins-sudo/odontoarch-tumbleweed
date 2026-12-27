import {Config} from './config';

// Eventos enviados para o backend Go. Best-effort: se o Go estiver
// momentaneamente fora do ar (ex: reiniciando), só loga e segue — o sidecar
// nunca trava por causa disso. O Go não tem como "puxar" esses eventos, então
// perda de um webhook pontual é aceitável (mensagens continuam disponíveis
// via histórico do WhatsApp/reconexão; status de conexão é reemitido no
// próximo `connection.update`).
export type WebhookEvent =
    | {type: 'connection'; status: 'connecting' | 'qr' | 'connected' | 'disconnected'; qr?: string; phone?: string}
    | {
          type: 'message.in';
          conversationPhone: string;
          displayName?: string;
          waMessageId: string;
          body?: string;
          mediaPath?: string;
          mediaMime?: string;
          mediaOriginalName?: string;
          timestamp: number;
      }
    | {type: 'message.status'; waMessageId: string; status: 'sent' | 'delivered' | 'read' | 'failed'};

export async function postWebhook(config: Config, event: WebhookEvent): Promise<void> {
    try {
        const res = await fetch(config.webhookUrl, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
                'X-Sidecar-Token': config.webhookToken,
            },
            body: JSON.stringify(event),
        });
        if (!res.ok) {
            console.error(`webhook: resposta ${res.status} do backend`);
        }
    } catch (err) {
        console.error('webhook: falha ao notificar backend:', err);
    }
}
