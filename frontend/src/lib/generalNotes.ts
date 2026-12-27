import {apiRequest} from './api';

// Procedimentos que não são feitos num dente específico (ex: cirurgia de
// frênulo lingual) — o odontograma só cobre dentes, então essas anotações
// ficam num log à parte.
export interface GeneralNote {
    id: string;
    patientId: string;
    description: string;
    groupId?: string;
    createdByName?: string;
    recordedAt: string;
}

export type GeneralNoteInput = Pick<GeneralNote, 'description'>;

export const generalNotesApi = {
    list: (patientId: string) => apiRequest<GeneralNote[]>(`/api/patients/${patientId}/general-notes`),
    createBatch: (patientId: string, notes: GeneralNoteInput[], groupId?: string) =>
        apiRequest<GeneralNote[]>(`/api/patients/${patientId}/general-notes/batch`, {method: 'POST', body: JSON.stringify({notes, groupId})}),
    remove: (noteId: string) => apiRequest<void>(`/api/general-notes/${noteId}`, {method: 'DELETE'}),
};
