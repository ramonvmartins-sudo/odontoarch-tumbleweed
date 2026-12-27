import {apiRequest} from './api';

export type TreatmentStatus = 'planejado' | 'em_andamento' | 'concluido';

export interface TreatmentItem {
    id: string;
    treatmentPlanId: string;
    toothNumber: number | null;
    // Face em que o item foi orçado — mesma convenção de ChartEntry.surface
    // ('' = dente inteiro). Só tem sentido quando toothNumber não é null.
    // Usada para marcar a face certa como "tratado" ao concluir o item.
    surface: string;
    // Ponto de mini-implante em que o item foi orçado (ver ImplantPointId em
    // ./implants) — mutuamente exclusivo com toothNumber na prática. Ao
    // concluir o item, esse ponto é marcado automaticamente como "colocado".
    implantPointId: string | null;
    description: string;
    estimatedCost: number; // centavos
    procedureId: string | null; // procedimento do catálogo que originou o item, se houver
    status: TreatmentStatus;
    createdByName?: string;
    updatedByName?: string;
    createdAt: string;
    updatedAt: string;
}

export interface TreatmentPlan {
    id: string;
    patientId: string;
    status: TreatmentStatus;
    items: TreatmentItem[];
    createdByName?: string;
    updatedByName?: string;
    createdAt: string;
    updatedAt: string;
    retroactiveDate?: string; // YYYY-MM-DD; presente só em orçamentos migrados da solução antiga
}

export interface RetroactiveItemUpdate {
    id: string;
    done: boolean;
    cost: number;
}

export type TreatmentItemInput = Pick<TreatmentItem, 'toothNumber' | 'surface' | 'implantPointId' | 'description' | 'estimatedCost' | 'procedureId' | 'status'>;

// Itens de custo 0 continuam existindo e sendo processados normalmente (ex:
// dedução de estoque ao concluir), só não aparecem nas listas de
// orçamento/procedimentos — evita linhas de R$ 0,00 poluindo a tela quando o
// procedimento é usado só pra rastrear/descontar estoque, sem cobrar nada.
export function billableItems(items: TreatmentItem[]): TreatmentItem[] {
    return items.filter((item) => item.estimatedCost !== 0);
}

export const treatmentStatusLabels: Record<TreatmentStatus, string> = {
    planejado: 'Planejado',
    em_andamento: 'Em andamento',
    concluido: 'Concluído',
};

export const treatmentsApi = {
    listPlans: (patientId: string) => apiRequest<TreatmentPlan[]>(`/api/patients/${patientId}/treatment-plans`),
    createPlan: (patientId: string) =>
        apiRequest<TreatmentPlan>(`/api/patients/${patientId}/treatment-plans`, {method: 'POST'}),
    updatePlanStatus: (planId: string, status: TreatmentStatus) =>
        apiRequest<void>(`/api/treatment-plans/${planId}`, {method: 'PUT', body: JSON.stringify({status})}),
    deletePlan: (planId: string) => apiRequest<void>(`/api/treatment-plans/${planId}`, {method: 'DELETE'}),
    // Marca o plano como orçamento retroativo (migrado da solução antiga):
    // grava a data original e, para os itens informados, se já foram
    // realizados e o preço cobrado na época. Ver Prontuario.handleGenerateOrcamento.
    applyRetroactive: (planId: string, date: string, items: RetroactiveItemUpdate[]) =>
        apiRequest<TreatmentPlan>(`/api/treatment-plans/${planId}/retroactive`, {
            method: 'POST',
            body: JSON.stringify({date, items}),
        }),
    createItem: (planId: string, item: TreatmentItemInput) =>
        apiRequest<TreatmentItem>(`/api/treatment-plans/${planId}/items`, {method: 'POST', body: JSON.stringify(item)}),
    // Cria o item no plano de tratamento em aberto do paciente (ou cria um
    // plano novo se não houver nenhum) — usado pelo atalho de orçar
    // procedimentos direto do odontograma, sem precisar de um planId.
    quickAddItem: (patientId: string, item: TreatmentItemInput) =>
        apiRequest<TreatmentItem>(`/api/patients/${patientId}/treatment-items`, {method: 'POST', body: JSON.stringify(item)}),
    updateItem: (itemId: string, item: TreatmentItemInput) =>
        apiRequest<TreatmentItem>(`/api/treatment-items/${itemId}`, {method: 'PUT', body: JSON.stringify(item)}),
    deleteItem: (itemId: string) => apiRequest<void>(`/api/treatment-items/${itemId}`, {method: 'DELETE'}),
    // Marca o item como realizado e, no mesmo passo, deduz do estoque os
    // produtos vinculados ao procedimento que o originou (produtos de uso
    // único sempre; de múltiplos usos só os informados em
    // nearEmptyProductIds, quando o profissional confirma que estão
    // próximos do fim). Ver ProntuarioOdontograma.handleMarkItemDone.
    completeItem: (itemId: string, nearEmptyProductIds: string[]) =>
        apiRequest<TreatmentItem>(`/api/treatment-items/${itemId}/complete`, {
            method: 'POST',
            body: JSON.stringify({nearEmptyProductIds}),
        }),
};
