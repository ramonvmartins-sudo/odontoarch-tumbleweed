import {apiRequest} from './api';
import {Appointment} from './appointments';

export interface CalDAVSettings {
    enabled: boolean;
    baseUrl: string;
    username: string;
    hasPassword: boolean;
}

export type CalDAVSettingsInput = {enabled: boolean; baseUrl: string; username: string; password: string};

export interface CalDAVSyncResult {
    pushed: number;
    imported: number;
}

export interface PendingEvent {
    id: string;
    userId: string;
    summary: string;
    startAt: string;
    endAt: string;
}

export const caldavApi = {
    getSettings: () => apiRequest<CalDAVSettings>('/api/settings/caldav'),
    updateSettings: (settings: CalDAVSettingsInput) =>
        apiRequest<CalDAVSettings>('/api/settings/caldav', {method: 'PUT', body: JSON.stringify(settings)}),
    syncNow: () => apiRequest<CalDAVSyncResult>('/api/caldav/sync', {method: 'POST'}),
    listPending: (from: string, to: string) =>
        apiRequest<PendingEvent[]>(`/api/caldav/pending?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`),
    linkPending: (pendingId: string, patientId: string) =>
        apiRequest<Appointment>(`/api/caldav/pending/${pendingId}/link`, {method: 'POST', body: JSON.stringify({patientId})}),
    discardPending: (pendingId: string) =>
        apiRequest<void>(`/api/caldav/pending/${pendingId}`, {method: 'DELETE'}),
};
