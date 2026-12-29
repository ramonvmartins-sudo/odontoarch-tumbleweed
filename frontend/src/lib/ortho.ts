import {apiRequest} from './api';

export type OrthoArch = 'superior' | 'inferior' | 'ambos';
export type OrthoTreatmentStatus = 'ativo' | 'concluido' | 'interrompido';

export interface OrthoVisit {
    id: string;
    orthoTreatmentId: string;
    appointmentId?: string;
    recallId?: string;
    visitDate: string;
    upperWire: string;
    lowerWire: string;
    procedureType: string;
    notes: string;
    nextVisitWeeks: number | null;
    nextConduct: string;
    createdByName?: string;
    createdAt: string;
    updatedByName?: string;
    updatedAt?: string;
}

export interface OrthoTreatment {
    id: string;
    patientId: string;
    applianceType: string;
    arch: OrthoArch;
    status: OrthoTreatmentStatus;
    startDate: string;
    expectedEndDate?: string;
    notes: string;
    visits: OrthoVisit[];
    createdByName?: string;
    updatedByName?: string;
    createdAt: string;
    updatedAt: string;
}

export type OrthoTreatmentInput = Pick<OrthoTreatment, 'applianceType' | 'arch' | 'status' | 'startDate' | 'notes'> & {
    expectedEndDate?: string;
};

export type OrthoVisitInput = Pick<OrthoVisit, 'visitDate' | 'upperWire' | 'lowerWire' | 'procedureType' | 'notes' | 'nextVisitWeeks' | 'nextConduct'>;

export interface OrthoVisitCreateResponse {
    visit: OrthoVisit;
    recall: {id: string; dueDate: string} | null;
}

export const orthoApi = {
    list: (patientId: string) => apiRequest<OrthoTreatment[]>(`/api/patients/${patientId}/ortho-treatments`),
    create: (patientId: string, input: OrthoTreatmentInput) =>
        apiRequest<OrthoTreatment>(`/api/patients/${patientId}/ortho-treatments`, {
            method: 'POST', body: JSON.stringify(input),
        }),
    update: (treatmentId: string, input: OrthoTreatmentInput) =>
        apiRequest<OrthoTreatment>(`/api/ortho-treatments/${treatmentId}`, {
            method: 'PUT', body: JSON.stringify(input),
        }),
    remove: (treatmentId: string) =>
        apiRequest<void>(`/api/ortho-treatments/${treatmentId}`, {method: 'DELETE'}),
    createVisit: (treatmentId: string, input: OrthoVisitInput) =>
        apiRequest<OrthoVisitCreateResponse>(`/api/ortho-treatments/${treatmentId}/visits`, {
            method: 'POST', body: JSON.stringify(input),
        }),
    updateVisit: (visitId: string, input: OrthoVisitInput) =>
        apiRequest<OrthoVisitCreateResponse>(`/api/ortho-visits/${visitId}`, {
            method: 'PUT', body: JSON.stringify(input),
        }),
    removeVisit: (visitId: string) =>
        apiRequest<void>(`/api/ortho-visits/${visitId}`, {method: 'DELETE'}),
};

export const archLabels: Record<OrthoArch, string> = {
    superior: 'Superior',
    inferior: 'Inferior',
    ambos: 'Ambos os arcos',
};

export const orthoStatusLabels: Record<OrthoTreatmentStatus, string> = {
    ativo: 'Ativo',
    concluido: 'Concluído',
    interrompido: 'Interrompido',
};
