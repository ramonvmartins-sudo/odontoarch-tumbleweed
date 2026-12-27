import {apiRequest} from './api';

// Quando preenchido, esse procedimento é lançado e marcado como realizado
// automaticamente (com dedução de estoque), sem precisar orçar nada antes:
// "colado"/"removido" via marcação de bracket no odontograma, "manutencao"
// via botão "Manutenção realizada", "mi_colocado"/"mi_removido" via marcação
// de um ponto de mini-implante — ver ProntuarioOdontograma.tsx.
export type AutoTrigger = '' | 'colado' | 'removido' | 'manutencao' | 'mi_colocado' | 'mi_removido';

// Restringe um gatilho de bracket a uma arcada específica — permite ter dois
// procedimentos de "Bracket colado", um por arcada, cada um com seu custo.
// Vazio = vale pra qualquer arcada (não se aplica a "manutencao" nem a
// "mi_colocado"/"mi_removido", que não têm noção de arcada).
export type TriggerArch = '' | 'superior' | 'inferior';

export interface Procedure {
    id: string;
    name: string;
    defaultCost: number; // centavos
    autoTrigger: AutoTrigger;
    triggerArch: TriggerArch;
    // Quando true, concluir um item de tratamento com este procedimento
    // marca automaticamente o dente correspondente como ausente no
    // odontograma (ex: Extração) — ver handleTreatmentItemComplete no backend.
    marksToothAusente: boolean;
    createdAt: string;
    updatedAt: string;
}

export type ProcedureInput = Pick<Procedure, 'name' | 'defaultCost' | 'autoTrigger' | 'triggerArch' | 'marksToothAusente'>;

export const proceduresApi = {
    list: () => apiRequest<Procedure[]>('/api/procedures'),
    create: (p: ProcedureInput) => apiRequest<Procedure>('/api/procedures', {method: 'POST', body: JSON.stringify(p)}),
    update: (id: string, p: ProcedureInput) =>
        apiRequest<Procedure>(`/api/procedures/${id}`, {method: 'PUT', body: JSON.stringify(p)}),
    remove: (id: string) => apiRequest<void>(`/api/procedures/${id}`, {method: 'DELETE'}),
};
