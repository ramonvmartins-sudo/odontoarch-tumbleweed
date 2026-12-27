import {apiRequest} from './api';

export interface Certificate {
    id: string;
    patientId: string;
    issuedByName?: string;
    date: string;    // "YYYY-MM-DD"
    startAt: string; // "HH:MM"
    endAt: string;   // "HH:MM"
    createdAt: string;
}

export type CertificateInput = Pick<Certificate, 'date' | 'startAt' | 'endAt'>;

export const certificatesApi = {
    list: (patientId: string) => apiRequest<Certificate[]>(`/api/patients/${patientId}/atestados`),
    create: (patientId: string, input: CertificateInput) =>
        apiRequest<Certificate>(`/api/patients/${patientId}/atestados`, {method: 'POST', body: JSON.stringify(input)}),
    openPdf: (certId: string) =>
        apiRequest<{url?: string; opened?: boolean}>(`/api/atestados/${certId}/pdf/open`, {method: 'POST'}),
};
