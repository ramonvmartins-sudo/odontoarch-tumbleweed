import {apiRequest} from './api';

export interface Conversation {
    id: string;
    patientId?: string;
    patientName?: string;
    phone: string;
    displayName?: string;
    unreadCount: number;
    lastMessageAt?: string;
    lastMessage?: string;
    createdAt: string;
}

export interface Message {
    id: string;
    conversationId: string;
    direction: 'in' | 'out';
    body?: string;
    hasMedia: boolean;
    mediaMime?: string;
    mediaOriginalName?: string;
    status: 'pending' | 'sent' | 'delivered' | 'read' | 'failed';
    sentBy?: string;
    sentByName?: string;
    createdAt: string;
}

export interface ConnectionStatus {
    status: 'connecting' | 'qr' | 'connected' | 'disconnected' | 'unavailable' | 'offline';
    phone?: string;
    // Por que não está conectado, quando há um motivo conhecido.
    reason?: string;
    baileysVersion?: string;
}

// Botão de atualizar só a biblioteca do WhatsApp (Baileys).
export interface WhatsAppLibStatus {
    state: 'aguardando' | 'atualizando' | 'ok' | 'erro';
    message?: string;
    currentVersion?: string;
    backupVersion?: string;
    lastRun?: string;
    log?: string;
}

export type RepeatMode = 'once' | 'repeat';

export interface ReminderSettings {
    enabled: boolean;
    messageTemplate: string;
    sendTime: string;
    daysBefore: number;
    repeatMode: RepeatMode;
    repeatFrequencyDays: number;
}

export interface BirthdaySettings {
    enabled: boolean;
    messageTemplate: string;
    lateMessageTemplate: string;
    sendTime: string;
}

export const whatsappApi = {
    status: () => apiRequest<ConnectionStatus>('/api/whatsapp/status'),
    qr: () => apiRequest<{qr: string | null}>('/api/whatsapp/qr'),
    logout: () => apiRequest<void>('/api/whatsapp/logout', {method: 'POST'}),
    restart: () => apiRequest<void>('/api/whatsapp/restart', {method: 'POST'}),
    resetSession: () => apiRequest<void>('/api/whatsapp/reset', {method: 'POST'}),
    libStatus: () => apiRequest<WhatsAppLibStatus>('/api/update/whatsapp-lib'),
    libUpdate: () => apiRequest<WhatsAppLibStatus>('/api/update/whatsapp-lib/update', {method: 'POST'}),
    libRollback: () => apiRequest<WhatsAppLibStatus>('/api/update/whatsapp-lib/rollback', {method: 'POST'}),
    unreadCount: () => apiRequest<{unread: number}>('/api/whatsapp/unread-count'),

    listConversations: () => apiRequest<Conversation[]>('/api/whatsapp/conversations'),
    startConversation: (patientId: string) =>
        apiRequest<Conversation>('/api/whatsapp/conversations', {method: 'POST', body: JSON.stringify({patientId})}),
    markRead: (conversationId: string) =>
        apiRequest<void>(`/api/whatsapp/conversations/${conversationId}/read`, {method: 'POST'}),
    linkPatient: (conversationId: string, patientId: string) =>
        apiRequest<void>(`/api/whatsapp/conversations/${conversationId}/patient`, {
            method: 'PUT',
            body: JSON.stringify({patientId}),
        }),

    listMessages: (conversationId: string, limit = 200) =>
        apiRequest<Message[]>(`/api/whatsapp/conversations/${conversationId}/messages?limit=${limit}`),
    sendText: (conversationId: string, text: string) =>
        apiRequest<Message>(`/api/whatsapp/conversations/${conversationId}/messages`, {
            method: 'POST',
            body: JSON.stringify({text}),
        }),

    // Upload de mídia usa XMLHttpRequest (não fetch) para poder reportar
    // progresso real de envio via upload.onprogress — fetch não expõe isso.
    sendMedia: (conversationId: string, file: File, caption: string, onProgress?: (pct: number) => void): Promise<Message> => {
        return new Promise((resolve, reject) => {
            const formData = new FormData();
            formData.append('file', file);
            if (caption) formData.append('caption', caption);

            const xhr = new XMLHttpRequest();
            xhr.open('POST', `/api/whatsapp/conversations/${conversationId}/messages`);
            xhr.withCredentials = true;

            xhr.upload.onprogress = (event) => {
                if (event.lengthComputable && onProgress) {
                    onProgress(Math.round((event.loaded / event.total) * 100));
                }
            };

            xhr.onload = () => {
                if (xhr.status >= 200 && xhr.status < 300) {
                    resolve(JSON.parse(xhr.responseText));
                } else {
                    let message = `Erro ${xhr.status}`;
                    try {
                        const body = JSON.parse(xhr.responseText);
                        if (body?.error) message = body.error;
                    } catch {
                        // resposta sem corpo JSON
                    }
                    reject(new Error(message));
                }
            };
            xhr.onerror = () => reject(new Error('Falha de rede ao enviar arquivo'));

            xhr.send(formData);
        });
    },

    mediaUrl: (messageId: string) => `/api/whatsapp/media/${messageId}`,

    getReminderSettings: () => apiRequest<ReminderSettings>('/api/whatsapp/reminders/settings'),
    updateReminderSettings: (settings: ReminderSettings) =>
        apiRequest<ReminderSettings>('/api/whatsapp/reminders/settings', {
            method: 'PUT',
            body: JSON.stringify(settings),
        }),

    getBirthdaySettings: () => apiRequest<BirthdaySettings>('/api/whatsapp/birthdays/settings'),
    updateBirthdaySettings: (settings: BirthdaySettings) =>
        apiRequest<BirthdaySettings>('/api/whatsapp/birthdays/settings', {
            method: 'PUT',
            body: JSON.stringify(settings),
        }),
};
