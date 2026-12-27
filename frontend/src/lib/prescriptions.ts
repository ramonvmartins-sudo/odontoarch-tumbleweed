import {apiRequest} from './api';

export type PrescriptionKind = 'antibiotico' | 'orientacao';

export interface Prescription {
    id: string;
    patientId: string;
    issuedByName?: string;
    kind: PrescriptionKind;
    modelKey?: string;
    content: string;
    createdAt: string;
}

export interface PrescriptionInput {
    kind: PrescriptionKind;
    modelKey?: string;
    freeContent?: string;
}

// Só os rótulos de exibição — o texto clínico de cada modelo é resolvido
// no backend (ver internal/prescriptions.antibioticText), nunca aceito
// daqui, pra não haver risco de divergência/adulteração do que é impresso.
export const antibioticModels: {key: string; label: string}[] = [
    {key: 'amoxi_clav_500', label: 'Amoxicilina + clavulanato 500/125mg — 8/8h por 7 dias'},
    {key: 'amoxi_clav_875', label: 'Amoxicilina + clavulanato 875/125mg — 12/12h por 7 dias'},
    {key: 'azitromicina_500', label: 'Azitromicina 500mg — 1x ao dia por 5 dias'},
    {key: 'clinda_metro', label: 'Clindamicina 300mg + Metronidazol 500mg — 8/8h por 7 dias'},
];

export const prescriptionsApi = {
    list: (patientId: string) => apiRequest<Prescription[]>(`/api/patients/${patientId}/receituarios`),
    create: (patientId: string, input: PrescriptionInput) =>
        apiRequest<Prescription>(`/api/patients/${patientId}/receituarios`, {method: 'POST', body: JSON.stringify(input)}),
    openPdf: (prescId: string) =>
        apiRequest<{url?: string; opened?: boolean}>(`/api/receituarios/${prescId}/pdf/open`, {method: 'POST'}),
};
