import {apiRequest} from './api';

export interface ClinicHours {
    startTime: string; // "08:00"
    endTime: string;
    lunchStart: string;
    lunchEnd: string;
    slotDurationMinutes: number;
}

export const settingsApi = {
    get: () => apiRequest<ClinicHours>('/api/settings/clinic-hours'),
    update: (hours: ClinicHours) =>
        apiRequest<ClinicHours>('/api/settings/clinic-hours', {method: 'PUT', body: JSON.stringify(hours)}),
};

// URL da logomarca atual da clínica (papel timbrado) — usada tanto como
// preview em Configurações quanto, indiretamente, na geração dos PDFs (o
// backend lê o arquivo direto do disco pra isso, não por essa rota).
export const logoFileUrl = '/api/settings/logo/file';

export const logoApi = {
    upload: async (file: File): Promise<void> => {
        const formData = new FormData();
        formData.append('file', file);
        const res = await fetch('/api/settings/logo', {method: 'POST', credentials: 'include', body: formData});
        if (!res.ok) {
            const body = await res.json().catch(() => null);
            throw new Error(body?.error ?? `Erro ${res.status}`);
        }
    },
    remove: async (): Promise<void> => {
        const res = await fetch('/api/settings/logo', {method: 'DELETE', credentials: 'include'});
        if (!res.ok) throw new Error(`Erro ${res.status}`);
    },
};
