import {apiRequest} from './api';

// Atalhos persistentes do odontograma que lançam e concluem um procedimento
// direto, sem passar pela etapa manual de orçamento — aparecem em todos os
// prontuários (não são por paciente). O nome do botão é sempre o nome do
// procedimento vinculado.
export interface QuickAction {
    id: string;
    procedureId: string;
    procedureName: string;
    procedureCost: number;
    requiresTooth: boolean;
    createdAt: string;
}

export const quickActionsApi = {
    list: () => apiRequest<QuickAction[]>('/api/quick-actions'),
    create: (procedureId: string, requiresTooth: boolean) =>
        apiRequest<QuickAction>('/api/quick-actions', {method: 'POST', body: JSON.stringify({procedureId, requiresTooth})}),
    remove: (id: string) => apiRequest<void>(`/api/quick-actions/${id}`, {method: 'DELETE'}),
};
