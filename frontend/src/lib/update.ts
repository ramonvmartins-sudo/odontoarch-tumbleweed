import {apiRequest} from './api';

export type UpdateState =
    | 'dev' | 'desativada' | 'aguardando' | 'verificando' | 'atualizada'
    | 'compilando' | 'pronta_reiniciar' | 'erro' | 'indisponivel';

export interface UpdateStatus {
    currentVersion: string;
    latestVersion?: string;
    state: UpdateState;
    message?: string;
    lastCheck?: string;
    buildLog?: string;
    autoEnabled: boolean;
    logDir?: string;
}

export const updateApi = {
    status: () => apiRequest<UpdateStatus>('/api/update/status'),
    check: () => apiRequest<UpdateStatus>('/api/update/check', {method: 'POST'}),
    setAuto: (autoEnabled: boolean) =>
        apiRequest<UpdateStatus>('/api/update/settings', {method: 'PUT', body: JSON.stringify({autoEnabled})}),
};

export const updateStateLabels: Record<UpdateState, string> = {
    dev: 'Versão de desenvolvimento',
    desativada: 'Atualização automática desligada',
    aguardando: 'Aguardando a primeira verificação',
    verificando: 'Verificando no GitHub...',
    atualizada: 'Em dia',
    compilando: 'Compilando a versão nova...',
    pronta_reiniciar: 'Versão nova instalada: reabra o app',
    erro: 'Erro na atualização',
    indisponivel: 'Atualização automática indisponível nesta instalação',
};
