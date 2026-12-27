import {apiRequest} from './api';

export interface RemoteDocsSettings {
    url: string;
    hasToken: boolean;
}

export interface RemoteDocsSettingsInput {
    url: string;
    token: string; // vazio = manter a chave atual
}

export interface RemoteDocPending {
    remoteId: string;
    documentId: string;
    patientId: string;
    patientName: string;
    originalName: string;
    sha256: string;
    importedAt: string;
}

export interface RemoteDocUnmatched {
    remoteId: string;
    patientName: string;
    birthDate: string;
    originalName: string;
    reason: string;
}

export interface RemoteDocsState {
    configured: boolean;
    syncing: boolean;
    lastSync?: string;
    lastError?: string;
    pending: RemoteDocPending[];
    unmatched: RemoteDocUnmatched[];
}

export interface ConfirmResult {
    remoteId: string;
    deleted: boolean;
    error?: string;
}

export const remoteDocsApi = {
    getSettings: () => apiRequest<RemoteDocsSettings>('/api/settings/remote-docs'),
    updateSettings: (input: RemoteDocsSettingsInput) =>
        apiRequest<RemoteDocsSettings>('/api/settings/remote-docs', {method: 'PUT', body: JSON.stringify(input)}),
    state: () => apiRequest<RemoteDocsState>('/api/remote-docs/state'),
    sync: () => apiRequest<RemoteDocsState>('/api/remote-docs/sync', {method: 'POST'}),
    confirm: (remoteIds: string[]) =>
        apiRequest<ConfirmResult[]>('/api/remote-docs/confirm', {method: 'POST', body: JSON.stringify({remoteIds})}),
};
