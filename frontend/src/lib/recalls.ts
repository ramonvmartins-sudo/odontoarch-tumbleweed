import {apiRequest} from './api';

export interface RecallType {
    id: string;
    name: string;
    intervalMonths: number;
}

export interface Recall {
    id: string;
    patientId: string;
    patientName: string;
    recallTypeId: string;
    recallTypeName: string;
    dueDate: string;
    doneAt?: string;
    createdByName?: string;
    createdAt: string;
}

export const recallsApi = {
    listTypes: () => apiRequest<RecallType[]>('/api/recall-types'),
    createType: (name: string, intervalMonths: number) =>
        apiRequest<RecallType>('/api/recall-types', {method: 'POST', body: JSON.stringify({name, intervalMonths})}),
    deleteType: (id: string) => apiRequest<void>(`/api/recall-types/${id}`, {method: 'DELETE'}),

    listByPatient: (patientId: string) => apiRequest<Recall[]>(`/api/patients/${patientId}/recalls`),
    create: (patientId: string, recallTypeId: string, dueDate: string) =>
        apiRequest<Recall>(`/api/patients/${patientId}/recalls`, {
            method: 'POST', body: JSON.stringify({recallTypeId, dueDate}),
        }),

    listDue: (days: number) => apiRequest<Recall[]>(`/api/recalls/due?days=${days}`),
    markDone: (id: string) => apiRequest<Recall>(`/api/recalls/${id}/done`, {method: 'POST'}),
    remove: (id: string) => apiRequest<void>(`/api/recalls/${id}`, {method: 'DELETE'}),
};
