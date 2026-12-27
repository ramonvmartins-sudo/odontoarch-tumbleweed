import {apiRequest} from './api';

export type ToothStatus = 'higido' | 'tratado' | 'cariado' | 'ausente' | 'planejado';
export type BracketStatus = 'colado' | 'quebrado' | 'removido' | '';
export type Surface = 'oclusal' | 'mesial' | 'distal' | 'vestibular' | 'lingual' | '';

// Superfície vazia ('') representa o dente inteiro — usada só para o status
// "ausente" e para o bracket, que não fazem sentido por face isolada.
export const WHOLE_TOOTH: Surface = '';

export interface ChartEntry {
    id: string;
    patientId: string;
    toothNumber: number;
    surface: Surface;
    status: ToothStatus;
    bracketStatus?: BracketStatus;
    // Quando true, o campo `status` desta entrada não é um fato clínico pra
    // aparecer no histórico (ex: face virando "higido" só porque um bracket
    // foi colado nela) — ver StatusSilent em internal/chart/chart.go. Ainda
    // vale pro estado atual do odontograma; só a exibição do histórico deve
    // ignorar o status quando essa flag é true. Não afeta bracketStatus na
    // mesma entrada.
    statusSilent?: boolean;
    appointmentId?: string;
    note: string;
    // Entradas salvas juntas por "Salvar intervenções" compartilham o mesmo
    // groupId — usado para agrupar a exibição no histórico como uma única
    // evolução em vez de uma linha por face alterada.
    groupId?: string;
    createdByName?: string;
    recordedAt: string;
}

export interface ChartData {
    current: ChartEntry[];
    history: ChartEntry[];
}

export type ChartEntryInput = Pick<ChartEntry, 'toothNumber' | 'surface' | 'status' | 'note'> & {bracketStatus?: BracketStatus};

export const chartApi = {
    get: (patientId: string) => apiRequest<ChartData>(`/api/patients/${patientId}/chart`),
    create: (patientId: string, entry: ChartEntryInput) =>
        apiRequest<ChartEntry>(`/api/patients/${patientId}/chart`, {method: 'POST', body: JSON.stringify(entry)}),
    createBatch: (patientId: string, entries: ChartEntryInput[], groupId?: string) =>
        apiRequest<ChartEntry[]>(`/api/patients/${patientId}/chart/batch`, {method: 'POST', body: JSON.stringify({entries, groupId})}),
    remove: (entryId: string) => apiRequest<void>(`/api/chart/${entryId}`, {method: 'DELETE'}),
};

// Chave usada para indexar o mapa de status atual por dente+face.
export function toothKey(toothNumber: number, surface: Surface): string {
    return `${toothNumber}:${surface}`;
}

// Remove do histórico exibido as entradas "planejado" que já foram
// substituídas por uma entrada mais recente da mesma face/dente (ex: virou
// "tratado" ou ganhou bracketStatus ao ser concluída) — sem isso, o
// Histórico/Resumo continuava mostrando como pendente algo que já tinha sido
// realizado, já que o histórico é append-only (o registro "planejado"
// original nunca é apagado do banco, só deixa de ser o mais recente).
// Preserva entradas "planejado" que ainda são o registro mais atual daquela
// face (ainda genuinamente pendentes).
//
// Depende de `entries` já vir ordenado do mais recente pro mais antigo (o
// backend devolve `history` com `ORDER BY recorded_at DESC, id DESC` —
// ver chart.Service.History) — usar a ordem do array em vez de comparar
// `recordedAt` diretamente, porque esse timestamp só tem precisão de
// segundo (RFC3339 sem milissegundos): duas entradas criadas na mesma
// chamada de "Salvar intervenções" podem cair no mesmo segundo e empatar
// numa comparação de string, então o `id DESC` do backend é o único
// desempate confiável.
export function hideSupersededPlanned(entries: ChartEntry[]): ChartEntry[] {
    const seenFaces = new Set<string>();
    return entries.filter((e) => {
        const key = toothKey(e.toothNumber, e.surface);
        const isCurrent = !seenFaces.has(key);
        seenFaces.add(key);
        return e.status !== 'planejado' || isCurrent;
    });
}

// Estados considerados "de repouso" de uma face/dente — ao alcançar um
// deles, um episódio clínico se encerra (ver groupHistoryIntoEpisodes).
// "higido" entra aqui mesmo podendo representar uma correção manual em vez
// de uma resolução clínica de verdade (ex: dentista reverte um lançamento
// errado) — o software não tem como distinguir os dois casos, então só
// mostra o status literal no card, sem essa opinião.
const TERMINAL_STATUSES: ReadonlySet<ToothStatus> = new Set(['tratado', 'ausente', 'higido']);

export interface HistoryEpisode {
    key: string;
    kind: 'status' | 'bracket';
    toothNumber: number;
    // Superfície do episódio — sempre WHOLE_TOOTH para episódios de bracket.
    surface: Surface;
    // Eventos brutos do episódio, em ordem cronológica (mais antigo primeiro)
    // — nenhum evento é descartado, só reorganizado visualmente.
    events: ChartEntry[];
}

// Reagrupa o histórico achatado (um registro por mudança) em episódios
// clínicos, sem perder nenhum evento — pensado pra reduzir o clutter visual
// do "Histórico do odontograma" (tela e PDF), mantendo rastreabilidade
// completa (ver conversa sobre poluição do histórico).
//
// Duas trilhas independentes por dente, porque status de face e bracket são
// atributos diferentes que às vezes vêm na mesma linha de chart_entries
// (dente inteiro): um dente hígido pode ganhar um bracket sem que o status
// da face mude, então bracket nunca deve interferir nos episódios de status.
//
// Trilha de status (por dente+face): um novo episódio começa quando o status
// anterior daquela face era "de repouso" (ver TERMINAL_STATUSES) e o novo
// status é diferente — ou quando é o primeiro registro da face. Uma entrada
// de dente inteiro com bracketStatus preenchido nunca entra na trilha de
// status, nem sendo o primeiro registro da face: ela já aparece inteira na
// trilha de bracket, e o status que veio junto (preservado ou default de uma
// face nova) não é um fato clínico à parte digno de virar episódio. Uma
// entrada sem bracket mas marcada statusSilent (ver ChartEntry) também é
// excluída pelo mesmo motivo, noutro caso: mudança de status que o sistema
// fez sozinho e que não é decisão do dentista (ex: face virando "higido" só
// porque um bracket foi colado nela).
//
// Trilha de bracket (por dente, sem distinção de face): todos os eventos com
// bracketStatus preenchido viram uma única sequência cronológica por dente —
// mais simples que a trilha de status porque não há o mesmo padrão de
// "ciclo que se repete" (cárie → tratamento → nova cárie) que justifica
// dividir em episódios ali.
export function groupHistoryIntoEpisodes(history: ChartEntry[]): HistoryEpisode[] {
    // `history` chega mais recente primeiro (ver chart.Service.History no
    // backend); precisamos da ordem cronológica pra construir os episódios
    // na ordem em que aconteceram, então só invertemos — sem re-ordenar por
    // recordedAt, pra herdar o mesmo desempate estável que o backend já
    // aplica (ver hideSupersededPlanned acima).
    const chronological = [...history].reverse();

    const statusEpisodesByFace = new Map<string, HistoryEpisode[]>();
    const lastStatusByFace = new Map<string, ToothStatus>();
    const bracketEpisodeByTooth = new Map<number, HistoryEpisode>();

    for (const entry of chronological) {
        const faceKey = toothKey(entry.toothNumber, entry.surface);
        const previousStatus = lastStatusByFace.get(faceKey);
        lastStatusByFace.set(faceKey, entry.status);

        // Uma entrada com bracketStatus preenchido nunca entra na trilha de
        // status — nem na primeira vez que a face é tocada (a exceção de
        // "âncora do primeiro registro" não vale aqui): só o fato do
        // bracket é digno de virar episódio, o status que veio junto (seja
        // preservado, seja o default de uma face nova) não é. statusSilent
        // (ver ChartEntry) cobre o caso sem bracket: mudança de status que
        // também não é fato clínico (ex: face virando "higido" só porque um
        // bracket foi colado nela). A trilha de bracket abaixo não é afetada
        // por nenhuma das duas condições: ela só olha entry.bracketStatus.
        if (!entry.statusSilent && !entry.bracketStatus) {
            const episodesForFace = statusEpisodesByFace.get(faceKey) ?? [];
            const openEpisode = episodesForFace[episodesForFace.length - 1];
            const startsNewEpisode = !openEpisode
                || (previousStatus !== undefined && TERMINAL_STATUSES.has(previousStatus) && previousStatus !== entry.status);

            if (startsNewEpisode) {
                episodesForFace.push({
                    key: `status:${faceKey}:${entry.id}`,
                    kind: 'status',
                    toothNumber: entry.toothNumber,
                    surface: entry.surface,
                    events: [entry],
                });
                statusEpisodesByFace.set(faceKey, episodesForFace);
            } else {
                openEpisode.events.push(entry);
            }
        }

        if (entry.bracketStatus) {
            let bracketEpisode = bracketEpisodeByTooth.get(entry.toothNumber);
            if (!bracketEpisode) {
                bracketEpisode = {
                    key: `bracket:${entry.toothNumber}`,
                    kind: 'bracket',
                    toothNumber: entry.toothNumber,
                    surface: WHOLE_TOOTH,
                    events: [],
                };
                bracketEpisodeByTooth.set(entry.toothNumber, bracketEpisode);
            }
            bracketEpisode.events.push(entry);
        }
    }

    const episodes = [...Array.from(statusEpisodesByFace.values()).flat(), ...Array.from(bracketEpisodeByTooth.values())];
    return episodes.sort((a, b) => {
        const aLast = a.events[a.events.length - 1].recordedAt;
        const bLast = b.events[b.events.length - 1].recordedAt;
        return aLast < bLast ? 1 : aLast > bLast ? -1 : 0;
    });
}

export const statusLabels: Record<ToothStatus, string> = {
    higido: 'Hígido',
    tratado: 'Tratado',
    cariado: 'Cariado',
    ausente: 'Ausente',
    planejado: 'Planejado',
};

export const statusColors: Record<ToothStatus, string> = {
    higido: '#334155',
    tratado: '#3b82f6',
    cariado: '#ef4444',
    ausente: '#4b5563',
    planejado: '#f59e0b',
};

export const surfaceLabels: Record<Exclude<Surface, ''>, string> = {
    oclusal: 'Oclusal',
    mesial: 'Mesial',
    distal: 'Distal',
    vestibular: 'Vestibular',
    lingual: 'Lingual/Palatina',
};

export const bracketStatusLabels: Record<Exclude<BracketStatus, ''>, string> = {
    colado: 'Bracket colado',
    quebrado: 'Bracket quebrado',
    removido: 'Bracket removido',
};

export const bracketStatusColors: Record<Exclude<BracketStatus, ''>, string> = {
    colado: '#22c55e',
    quebrado: '#f97316',
    removido: '#94a3b8',
};

// Rótulos de exibição de um HistoryEpisode — usados tanto no painel de
// histórico da tela do Odontograma quanto no Resumo, pra não duplicar essa
// lógica nos dois componentes.
export function episodeTitle(episode: HistoryEpisode): string {
    if (episode.kind === 'bracket') return `Dente ${episode.toothNumber} — Bracket`;
    const face = episode.surface ? surfaceLabels[episode.surface] : 'Dente inteiro';
    return `Dente ${episode.toothNumber} — ${face}`;
}

export function episodeEventLabel(episode: HistoryEpisode, event: ChartEntry): string {
    return episode.kind === 'bracket'
        ? bracketStatusLabels[event.bracketStatus as Exclude<BracketStatus, ''>]
        : statusLabels[event.status];
}

export function episodeFinalLabel(episode: HistoryEpisode): string {
    return episodeEventLabel(episode, episode.events[episode.events.length - 1]);
}
