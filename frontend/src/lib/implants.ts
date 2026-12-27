import {apiRequest} from './api';

// 7 pontos fixos de mini-implante ortodôntico — não são dentes, são regiões
// anatômicas fixas. Compartilha os mesmos IDs do backend (ver
// internal/implants/implants.go validPoints).
export type ImplantPointId =
    | 'mi_sup_interrad_d' | 'mi_sup_interrad_e'
    | 'mi_inf_interrad_d' | 'mi_inf_interrad_e'
    | 'mi_palatina'
    | 'mi_retromolar_d' | 'mi_retromolar_e';

export const implantPointLabels: Record<ImplantPointId, string> = {
    mi_sup_interrad_d: 'Interradicular vestibular sup. direito (entre 2º PM e 1º molar)',
    mi_sup_interrad_e: 'Interradicular vestibular sup. esquerdo (entre 2º PM e 1º molar)',
    mi_inf_interrad_d: 'Interradicular vestibular inf. direito (entre 2º PM e 1º molar)',
    mi_inf_interrad_e: 'Interradicular vestibular inf. esquerdo (entre 2º PM e 1º molar)',
    mi_palatina: 'Região palatina mediana/paramediana',
    mi_retromolar_d: 'Retromolar / rebordo bucal direito',
    mi_retromolar_e: 'Retromolar / rebordo bucal esquerdo',
};

export const implantPointOrder: ImplantPointId[] = [
    'mi_sup_interrad_d', 'mi_sup_interrad_e',
    'mi_inf_interrad_d', 'mi_inf_interrad_e',
    'mi_palatina',
    'mi_retromolar_d', 'mi_retromolar_e',
];

// '' representa "sem marcação" — só aparece em entradas criadas
// automaticamente pelo backend ao desfazer um "planejado" cujo item de
// orçamento foi excluído (ver revertPlannedMarking no backend); nunca é
// escolhido diretamente pelo profissional (os botões da UI só usam os
// outros três valores).
export type ImplantStatus = '' | 'planejado' | 'colocado' | 'removido';

export const implantStatusLabels: Record<ImplantStatus, string> = {
    '': 'Nenhum',
    planejado: 'Planejado',
    colocado: 'Colocado',
    removido: 'Removido',
};

export interface ImplantEntry {
    id: string;
    patientId: string;
    pointId: ImplantPointId;
    status: ImplantStatus;
    note: string;
    groupId?: string;
    createdByName?: string;
    recordedAt: string;
}

export interface ImplantData {
    current: ImplantEntry[];
    history: ImplantEntry[];
}

export type ImplantEntryInput = Pick<ImplantEntry, 'pointId' | 'status' | 'note'>;

export const implantsApi = {
    get: (patientId: string) => apiRequest<ImplantData>(`/api/patients/${patientId}/implant-points`),
    createBatch: (patientId: string, entries: ImplantEntryInput[], groupId?: string) =>
        apiRequest<ImplantEntry[]>(`/api/patients/${patientId}/implant-points/batch`, {method: 'POST', body: JSON.stringify({entries, groupId})}),
    remove: (entryId: string) => apiRequest<void>(`/api/implant-points/${entryId}`, {method: 'DELETE'}),
};
