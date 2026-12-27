import {useEffect, useMemo, useRef, useState} from 'react';
import Odontogram from './Odontogram';
import {
    chartApi, ChartEntry, ChartEntryInput, statusLabels, statusColors, ToothStatus,
    bracketStatusLabels, bracketStatusColors, BracketStatus,
    surfaceLabels, Surface, WHOLE_TOOTH, toothKey, hideSupersededPlanned,
    groupHistoryIntoEpisodes, episodeTitle, episodeFinalLabel, episodeEventLabel,
} from './lib/chart';
import {treatmentsApi, TreatmentPlan, TreatmentItem} from './lib/treatments';
import {proceduresApi, Procedure} from './lib/procedures';
import {procedureProductsApi, ProcedureProductLink} from './lib/inventory';
import {orthoApi, OrthoTreatment} from './lib/ortho';
import {generalNotesApi, GeneralNote} from './lib/generalNotes';
import {quickActionsApi, QuickAction} from './lib/quickActions';
import {
    implantsApi, ImplantEntry, ImplantPointId, ImplantStatus,
    implantStatusLabels, implantPointLabels,
} from './lib/implants';
import {formatCents} from './lib/billing';
import './Prontuario.css';

const FACE_STATUSES: ToothStatus[] = ['higido', 'tratado', 'cariado', 'planejado'];

function formatDateTime(iso: string): string {
    const d = new Date(iso);
    return d.toLocaleString('pt-BR');
}

// Numeração FDI: quadrantes 1 e 2 (dentes 11-28) são a arcada superior;
// quadrantes 3 e 4 (31-48) são a inferior.
function archForTooth(tooth: number): 'superior' | 'inferior' {
    const quadrant = Math.floor(tooth / 10);
    return quadrant === 1 || quadrant === 2 ? 'superior' : 'inferior';
}

// --- Intervenções pendentes -------------------------------------------
//
// Nada do que é marcado no odontograma é salvo na hora — cada clique só
// atualiza esta lista local (staging). A persistência de verdade só
// acontece quando o dentista aperta "Salvar intervenções", que grava tudo
// de uma vez como uma única evolução (mesmo groupId no backend, ver
// handleSaveInterventions). Cada entrada tem um localId só pra poder ser
// removida individualmente da lista antes de salvar.
interface PendingBase {
    localId: string;
}
interface PendingFace extends PendingBase {
    kind: 'face';
    tooth: number;
    surface: Surface;
    status: ToothStatus;
    note: string;
}
interface PendingWhole extends PendingBase {
    kind: 'whole';
    tooth: number;
    status: ToothStatus; // só 'higido' | 'ausente' fazem sentido aqui
    bracketStatus: BracketStatus;
    note: string;
}
interface PendingProcedure extends PendingBase {
    kind: 'procedure';
    tooth: number | null;
    surface: Surface;
    // Preenchido quando o item foi orçado a partir de um ponto de
    // mini-implante (ver stageImplantBudget) — mutuamente exclusivo com tooth.
    implantPointId: ImplantPointId | null;
    procedureId: string;
    description: string;
    cost: number;
}
interface PendingNote extends PendingBase {
    kind: 'note';
    description: string;
}
interface PendingImplant extends PendingBase {
    kind: 'implant';
    pointId: ImplantPointId;
    status: ImplantStatus;
    note: string;
}
type PendingIntervention = PendingFace | PendingWhole | PendingProcedure | PendingNote | PendingImplant;

function describePending(p: PendingIntervention): string {
    switch (p.kind) {
        case 'face':
            return `Dente ${p.tooth} — ${surfaceLabels[p.surface as Exclude<Surface, ''>]}: ${statusLabels[p.status]}`;
        case 'whole': {
            const parts = [statusLabels[p.status]];
            if (p.bracketStatus) parts.push(bracketStatusLabels[p.bracketStatus]);
            return `Dente ${p.tooth} (inteiro) — ${parts.join(', ')}`;
        }
        case 'procedure': {
            if (p.implantPointId) return `${implantPointLabels[p.implantPointId]} — Orçar: ${p.description}`;
            const face = p.tooth !== null && p.surface ? ` (${surfaceLabels[p.surface as Exclude<Surface, ''>]})` : '';
            return `${p.tooth !== null ? `Dente ${p.tooth}${face}` : 'Sem dente'} — Orçar: ${p.description}`;
        }
        case 'note':
            return `Procedimento sem dente: ${p.description}`;
        case 'implant':
            return `${implantPointLabels[p.pointId]}: ${implantStatusLabels[p.status]}`;
    }
}

interface EvolutionGroup {
    key: string;
    recordedAt: string;
    createdByName?: string;
    chartLines: ChartEntry[];
    noteLines: GeneralNote[];
    implantLines: ImplantEntry[];
}

interface ProntuarioOdontogramaProps {
    patient: {id: string; name: string};
}

function ProntuarioOdontograma({patient}: ProntuarioOdontogramaProps) {
    const [current, setCurrent] = useState<Record<string, ChartEntry>>({});
    const [history, setHistory] = useState<ChartEntry[]>([]);
    const [generalNotes, setGeneralNotes] = useState<GeneralNote[]>([]);
    const [implantCurrentMap, setImplantCurrentMap] = useState<Partial<Record<ImplantPointId, ImplantEntry>>>({});
    const [implantHistory, setImplantHistory] = useState<ImplantEntry[]>([]);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState('');

    const [selectedTooth, setSelectedTooth] = useState<number | null>(null);
    const [selectedSurface, setSelectedSurface] = useState<Surface | null>(null);
    const [selectedImplantPoint, setSelectedImplantPoint] = useState<ImplantPointId | null>(null);
    // Ponto central "sem dente" selecionado — pra orçar procedimento do
    // paciente (ex: manutenção, consulta) direto do odontograma, sem
    // precisar de um dente/face. Ver handleSelectGeneralPoint.
    const [generalPointSelected, setGeneralPointSelected] = useState(false);
    const [note, setNote] = useState('');
    const [implantNote, setImplantNote] = useState('');
    const [generalNoteText, setGeneralNoteText] = useState('');
    const [saving, setSaving] = useState(false);

    const nextLocalId = useRef(0);
    function newLocalId(): string {
        nextLocalId.current += 1;
        return `p${nextLocalId.current}`;
    }
    const [pending, setPending] = useState<PendingIntervention[]>([]);

    // Seleção múltipla (ex: marcar vários dentes de uma vez para colocar
    // brackets de um aparelho fixo) — independente da seleção single acima,
    // ativada pelo toggle "Selecionar vários dentes/faces".
    const [multiSelectMode, setMultiSelectMode] = useState(false);
    const [selectedItems, setSelectedItems] = useState<{tooth: number; surface: Surface}[]>([]);
    const selectedKeys = useMemo(
        () => new Set(selectedItems.map((i) => toothKey(i.tooth, i.surface))),
        [selectedItems],
    );

    const [plans, setPlans] = useState<TreatmentPlan[]>([]);
    const [orthoTreatments, setOrthoTreatments] = useState<OrthoTreatment[]>([]);
    const [procedures, setProcedures] = useState<Procedure[]>([]);
    const [procedureId, setProcedureId] = useState('');
    const [procedureDescription, setProcedureDescription] = useState('');
    const [procedureCost, setProcedureCost] = useState(0);

    // Ações rápidas: atalhos persistentes (globais, não por paciente) que
    // lançam e concluem um procedimento direto, sem passar pela etapa
    // manual de orçamento — ver handleTriggerQuickAction.
    const [quickActions, setQuickActions] = useState<QuickAction[]>([]);
    const [newQuickActionForm, setNewQuickActionForm] = useState(false);
    const [newQuickActionProcedureId, setNewQuickActionProcedureId] = useState('');
    const [newQuickActionRequiresTooth, setNewQuickActionRequiresTooth] = useState(true);
    const [savingQuickAction, setSavingQuickAction] = useState(false);

    // Diálogo "está próximo do fim?" ao marcar um item de tratamento como
    // realizado, mostrado só quando o procedimento tem produtos de
    // múltiplos usos vinculados (ver handleMarkItemDone). Isso continua
    // imediato (não passa pelo staging) — é uma ação de conclusão de
    // orçamento já existente, não uma marcação nova no odontograma.
    const [completingItem, setCompletingItem] = useState<TreatmentItem | null>(null);
    const [completeChecklist, setCompleteChecklist] = useState<ProcedureProductLink[]>([]);
    const [completeChecked, setCompleteChecked] = useState<Set<string>>(new Set());
    const [completingSaving, setCompletingSaving] = useState(false);
    const completingOnDoneRef = useRef<(() => void) | null>(null);

    // Fila de diálogos mostrados por triggerLinkedProcedure quando mais de um
    // item planejado bate com o procedimento/local do gatilho automático
    // (bracket, mini-implante ou atalho de ação rápida) — pede pro dentista
    // escolher qual item foi de fato realizado, em vez de adivinhar. É uma
    // fila (não um slot único) porque handleSaveInterventions processa vários
    // dentes pendentes no mesmo lote (ex: bracket colado em 4 dentes de uma
    // vez, modo "selecionar vários"): se cada um empurrasse pro mesmo slot de
    // estado, só o diálogo do último dente sobreviveria e os anteriores
    // seriam descartados sem o dentista nunca ver a pergunta — os itens
    // ambíguos ficavam "planejado" pra sempre, sem erro nenhum. Cada resposta
    // (escolher um item ou "manter todos") tira o diálogo atual da fila e
    // revela o próximo, se houver.
    const [pickPlannedQueue, setPickPlannedQueue] = useState<Array<{
        candidates: TreatmentItem[];
        tooth: number | null;
        surface: Surface;
        implantPointId: ImplantPointId | null;
        procedure: Procedure;
        onDone?: () => void;
    }>>([]);
    const pickPlannedDialog = pickPlannedQueue[0] ?? null;

    function load(patientId: string) {
        setLoading(true);
        chartApi.get(patientId)
            .then((data) => {
                const currentMap: Record<string, ChartEntry> = {};
                for (const entry of data.current) currentMap[toothKey(entry.toothNumber, entry.surface)] = entry;
                setCurrent(currentMap);
                setHistory(data.history);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
        treatmentsApi.listPlans(patientId).then(setPlans).catch((err) => setError(String(err.message ?? err)));
        orthoApi.list(patientId).then(setOrthoTreatments).catch(() => {});
        generalNotesApi.list(patientId).then(setGeneralNotes).catch(() => {});
        implantsApi.get(patientId)
            .then((data) => {
                const map: Partial<Record<ImplantPointId, ImplantEntry>> = {};
                for (const e of data.current) map[e.pointId] = e;
                setImplantCurrentMap(map);
                setImplantHistory(data.history);
            })
            .catch(() => {});
    }

    useEffect(() => {
        load(patient.id);
    }, [patient.id]);

    useEffect(() => {
        proceduresApi.list().then(setProcedures).catch(() => {});
        loadQuickActions();
    }, []);

    function loadQuickActions() {
        quickActionsApi.list().then(setQuickActions).catch(() => {});
    }

    function handleCreateQuickAction(e: React.FormEvent) {
        e.preventDefault();
        if (!newQuickActionProcedureId) return;
        setSavingQuickAction(true);
        setError('');
        quickActionsApi.create(newQuickActionProcedureId, newQuickActionRequiresTooth)
            .then(() => {
                setNewQuickActionForm(false);
                setNewQuickActionProcedureId('');
                setNewQuickActionRequiresTooth(true);
                loadQuickActions();
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSavingQuickAction(false));
    }

    function handleRemoveQuickAction(action: QuickAction) {
        if (!confirm(`Remover o atalho "${action.procedureName}"?`)) return;
        quickActionsApi.remove(action.id).then(loadQuickActions).catch((err) => setError(String(err.message ?? err)));
    }

    // Dispara o procedimento vinculado ao atalho direto na fatura — reaproveita
    // triggerLinkedProcedure (lança já como planejado e conclui na sequência),
    // então o item nunca fica parado como orçamento em aberto. Ação rápida
    // não é um conceito de dente inteiro — é um lançador genérico pra
    // qualquer procedimento do catálogo (ver lib/quickActions.ts), então usa
    // a face selecionada no odontograma quando houver uma, igual ao fluxo
    // manual de "Orçar procedimento" (ver handleAddProcedure), em vez de
    // sempre assumir o dente inteiro.
    function handleTriggerQuickAction(action: QuickAction) {
        setError('');
        if (action.requiresTooth && selectedTooth === null) {
            setError(`Selecione um dente antes de usar o atalho "${action.procedureName}".`);
            return;
        }
        const procedure = procedures.find((p) => p.id === action.procedureId);
        if (!procedure) {
            setError('Procedimento do atalho não encontrado — pode ter sido excluído do catálogo.');
            return;
        }
        const surface = selectedSurface && selectedSurface !== WHOLE_TOOTH ? selectedSurface : WHOLE_TOOTH;
        triggerLinkedProcedure(action.requiresTooth ? selectedTooth : null, procedure, surface);
    }

    function handleSelectProcedure(id: string) {
        setProcedureId(id);
        const proc = procedures.find((p) => p.id === id);
        if (proc) {
            setProcedureDescription(proc.name);
            setProcedureCost(proc.defaultCost);
        }
    }

    function removePending(localId: string) {
        setPending((prev) => prev.filter((p) => p.localId !== localId));
    }

    function discardPending() {
        setPending([]);
    }

    // Cria ou atualiza a intervenção pendente de uma face específica —
    // chamado por toda ação que muda o status de uma face (nunca o dente
    // inteiro). Preserva o localId se já havia uma pendência pra essa
    // mesma face, pra não duplicar linhas na lista de pendências.
    function upsertPendingFace(tooth: number, surface: Surface, patch: Partial<Pick<PendingFace, 'status' | 'note'>>) {
        setPending((prev) => {
            const idx = prev.findIndex((p) => p.kind === 'face' && p.tooth === tooth && p.surface === surface);
            const base: PendingFace = idx >= 0 ? (prev[idx] as PendingFace) : {
                localId: newLocalId(), kind: 'face', tooth, surface,
                status: current[toothKey(tooth, surface)]?.status ?? 'higido',
                note: '',
            };
            const updated: PendingFace = {...base, ...patch};
            if (idx >= 0) {
                const next = [...prev];
                next[idx] = updated;
                return next;
            }
            return [...prev, updated];
        });
    }

    // Igual a upsertPendingFace, mas para atributos do dente inteiro
    // (ausente e bracket) — as duas ações mexem na mesma pendência por
    // dente, preservando o campo que a outra não tocou (mesma lógica que
    // já existia ao salvar imediatamente, ver bracketStatus/status abaixo).
    function upsertPendingWhole(tooth: number, patch: Partial<Pick<PendingWhole, 'status' | 'bracketStatus' | 'note'>>) {
        setPending((prev) => {
            const idx = prev.findIndex((p) => p.kind === 'whole' && p.tooth === tooth);
            const existing = current[toothKey(tooth, WHOLE_TOOTH)];
            const base: PendingWhole = idx >= 0 ? (prev[idx] as PendingWhole) : {
                localId: newLocalId(), kind: 'whole', tooth,
                status: existing?.status ?? 'higido',
                bracketStatus: (existing?.bracketStatus ?? '') as BracketStatus,
                note: '',
            };
            const updated: PendingWhole = {...base, ...patch};
            if (idx >= 0) {
                const next = [...prev];
                next[idx] = updated;
                return next;
            }
            return [...prev, updated];
        });
    }

    // Estado "atual" exibido no odontograma e no painel: o que já está
    // salvo, sobreposto pelo que está pendente — pra dar feedback visual
    // imediato ao clicar, mesmo sem nada ter sido persistido ainda.
    const displayCurrent = useMemo(() => {
        const map: Record<string, ChartEntry> = {...current};
        for (const p of pending) {
            if (p.kind === 'face') {
                const key = toothKey(p.tooth, p.surface);
                map[key] = {
                    ...(map[key] ?? {id: '', patientId: patient.id, toothNumber: p.tooth, surface: p.surface, status: 'higido', note: '', recordedAt: ''}),
                    status: p.status, note: p.note,
                };
            } else if (p.kind === 'whole') {
                const key = toothKey(p.tooth, WHOLE_TOOTH);
                map[key] = {
                    ...(map[key] ?? {id: '', patientId: patient.id, toothNumber: p.tooth, surface: WHOLE_TOOTH, status: 'higido', note: '', recordedAt: ''}),
                    status: p.status, bracketStatus: p.bracketStatus || undefined, note: p.note,
                };
            }
        }
        return map;
    }, [current, pending, patient.id]);

    const pendingChartKeys = useMemo(() => {
        const s = new Set<string>();
        for (const p of pending) {
            if (p.kind === 'face') s.add(toothKey(p.tooth, p.surface));
            else if (p.kind === 'whole') s.add(toothKey(p.tooth, WHOLE_TOOTH));
        }
        return s;
    }, [pending]);

    const displayImplantCurrent = useMemo(() => {
        const map: Partial<Record<ImplantPointId, ImplantEntry>> = {...implantCurrentMap};
        for (const p of pending) {
            if (p.kind === 'implant') {
                map[p.pointId] = {
                    ...(map[p.pointId] ?? {id: '', patientId: patient.id, pointId: p.pointId, status: p.status, note: '', recordedAt: ''}),
                    status: p.status, note: p.note,
                };
            }
        }
        return map;
    }, [implantCurrentMap, pending, patient.id]);

    const pendingImplantPoints = useMemo(
        () => new Set(pending.filter((p): p is PendingImplant => p.kind === 'implant').map((p) => p.pointId)),
        [pending],
    );

    // Orçar um procedimento pra um dente/face marca automaticamente aquela
    // face (ou o dente inteiro, se nenhuma face específica estiver
    // selecionada) como Planejado, com o nome do procedimento na nota — pra
    // não exigir duas ações separadas (orçar + marcar status) pra registrar
    // a mesma intenção. Fica pendente como as demais ações; só cria mesmo
    // o item de orçamento (e a marcação no odontograma) ao "Salvar
    // intervenções".
    function stageProcedureFor(tooth: number, surface: Surface) {
        setPending((prev) => [...prev, {
            localId: newLocalId(), kind: 'procedure', tooth, surface, implantPointId: null,
            description: procedureDescription, cost: procedureCost, procedureId,
        }]);
        if (surface === WHOLE_TOOTH) {
            upsertPendingWhole(tooth, {status: 'planejado', note: procedureDescription});
        } else {
            upsertPendingFace(tooth, surface, {status: 'planejado', note: procedureDescription});
        }
    }

    // Orça automaticamente o procedimento vinculado ao gatilho "Mini-implante
    // colocado" do catálogo quando um ponto é marcado como planejado (ver
    // stageImplant) — pra que a intenção de colocar o mini-implante já entre
    // no orçamento e apareça na lista de planejados, em vez de só mudar a cor
    // do ponto no odontograma sem nenhum rastro financeiro.
    function stageImplantBudget(pointId: ImplantPointId, procedure: Procedure) {
        setPending((prev) => [...prev, {
            localId: newLocalId(), kind: 'procedure', tooth: null, surface: WHOLE_TOOTH, implantPointId: pointId,
            description: procedure.name, cost: procedure.defaultCost, procedureId: procedure.id,
        }]);
    }

    function handleAddProcedure(e: React.FormEvent) {
        e.preventDefault();
        if (selectedTooth === null || !procedureDescription) return;
        const surface = selectedSurface && selectedSurface !== WHOLE_TOOTH ? selectedSurface : WHOLE_TOOTH;
        stageProcedureFor(selectedTooth, surface);
        setProcedureId('');
        setProcedureDescription('');
        setProcedureCost(0);
    }

    // Orça um procedimento do paciente sem dente/face nenhum (ex: manutenção,
    // consulta) a partir do ponto central do odontograma — mesmo formulário
    // usado pra dente, mas tooth/surface/implantPointId ficam todos vazios,
    // então não marca nada no odontograma, só entra no orçamento.
    function handleAddGeneralProcedure(e: React.FormEvent) {
        e.preventDefault();
        if (!procedureDescription) return;
        setPending((prev) => [...prev, {
            localId: newLocalId(), kind: 'procedure', tooth: null, surface: WHOLE_TOOTH, implantPointId: null,
            description: procedureDescription, cost: procedureCost, procedureId,
        }]);
        setProcedureId('');
        setProcedureDescription('');
        setProcedureCost(0);
    }

    // Aplica o mesmo procedimento a todos os dentes/faces selecionados no
    // modo de seleção múltipla — cada um vira sua própria intervenção
    // pendente (procedimento + marcação Planejado na face/dente).
    function handleApplyProcedureToSelection(e: React.FormEvent) {
        e.preventDefault();
        if (selectedItems.length === 0 || !procedureDescription) return;
        for (const item of selectedItems) {
            stageProcedureFor(item.tooth, item.surface);
        }
        setSelectedItems([]);
        setProcedureId('');
        setProcedureDescription('');
        setProcedureCost(0);
    }

    function performComplete(item: TreatmentItem, nearEmptyProductIds: string[], onDone?: () => void) {
        setSaving(true);
        setError('');
        treatmentsApi.completeItem(item.id, nearEmptyProductIds)
            .then(() => {
                load(patient.id);
                onDone?.();
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    // Marca o item como realizado. Se o procedimento do catálogo que o
    // originou tiver produtos de múltiplos usos vinculados, abre o diálogo
    // perguntando quais estão próximos do fim antes de deduzir — produtos de
    // uso único são sempre deduzidos direto, sem perguntar (ver
    // internal/inventory.ConsumeForTreatmentItem no backend). Continua uma
    // ação imediata (não staged): concluir um orçamento já lançado é uma
    // operação diferente de marcar uma nova intervenção no odontograma.
    function handleMarkItemDone(item: TreatmentItem, onDone?: () => void) {
        setError('');
        if (!item.procedureId) {
            performComplete(item, [], onDone);
            return;
        }
        procedureProductsApi.list(item.procedureId)
            .then((links) => {
                const multiUse = links.filter((l) => l.usageType === 'multiplo');
                if (multiUse.length === 0) {
                    performComplete(item, [], onDone);
                    return;
                }
                completingOnDoneRef.current = onDone ?? null;
                setCompletingItem(item);
                setCompleteChecklist(multiUse);
                setCompleteChecked(new Set());
            })
            .catch((err) => setError(String(err.message ?? err)));
    }

    // Cria um item de orçamento novo, já concluído em seguida — comportamento
    // "de sempre" do gatilho automático, usado quando não há nenhum item
    // planejado pra reaproveitar (ou o dentista escolhe "manter todos" no
    // diálogo de múltiplos candidatos).
    function createAndCompleteLinkedProcedure(tooth: number | null, procedure: Procedure, surface: Surface, implantPointId: ImplantPointId | null, onDone?: () => void) {
        treatmentsApi.quickAddItem(patient.id, {
            toothNumber: tooth, surface, implantPointId, description: procedure.name, estimatedCost: procedure.defaultCost,
            procedureId: procedure.id, status: 'planejado',
        })
            .then((item) => handleMarkItemDone(item, onDone))
            .catch((err) => setError(String(err.message ?? err)));
    }

    // Lança e conclui automaticamente o procedimento vinculado a um status de
    // bracket, mini-implante, atalho de ação rápida ou à manutenção (ver
    // Procedure.autoTrigger e Configuracoes.tsx) — reaproveita
    // handleMarkItemDone pra passar pelo mesmo checklist de produtos de
    // múltiplos usos que a conclusão manual usa, então o estoque é descontado
    // do mesmo jeito. tooth é null pra procedimentos que não são de um dente
    // específico (ex: manutenção, mini-implante).
    //
    // Antes de criar um item novo, procura um item já orçado (status
    // "planejado") pro mesmo procedimento no mesmo local — evita duplicar
    // orçamento quando o dentista já tinha lançado o procedimento manualmente
    // e usa o gatilho automático só pra registrar que foi realizado (ver
    // conversa sobre colagem de bracket órfã no orçamento). Achando mais de
    // um candidato, pergunta qual foi realizado (ver pickPlannedDialog).
    function triggerLinkedProcedure(tooth: number | null, procedure: Procedure, surface: Surface = WHOLE_TOOTH, implantPointId: ImplantPointId | null = null, onDone?: () => void) {
        // Casamento em duas etapas pro caso sem implante (mini-implante casa
        // só por ponto, sem ambiguidade de face):
        //   1. Tenta achar item(ns) orçado(s) pro mesmo procedimento, no mesmo
        //      dente E na mesma face — o caso comum de ação rápida usada com
        //      uma face selecionada, pra procedimentos que fazem sentido por
        //      face (ex: restauração orçada na oclusal e na mesial como itens
        //      separados; só quer concluir a da face selecionada agora).
        //   2. Se não achar nenhum na face exata, cai pra "mesmo dente,
        //      qualquer face" — cobre bracket (que força seleção de uma face
        //      concreta ao orçar manualmente, ver Odontogram.tsx, mesmo sendo
        //      conceitualmente do dente inteiro) e qualquer atalho de ação
        //      rápida disparado sem face selecionada.
        // Achando mais de um candidato em qualquer uma das etapas, pergunta
        // qual foi realizado (ver pickPlannedDialog) em vez de adivinhar.
        const plannedForProcedure = plans.flatMap((p) => p.items).filter((item) => {
            if (item.status !== 'planejado' || item.procedureId !== procedure.id) return false;
            return implantPointId !== null
                ? item.implantPointId === implantPointId
                : item.implantPointId === null && item.toothNumber === tooth;
        });
        const exactFaceMatch = implantPointId === null ? plannedForProcedure.filter((item) => item.surface === surface) : plannedForProcedure;
        const candidates = exactFaceMatch.length > 0 ? exactFaceMatch : plannedForProcedure;
        if (candidates.length === 1) {
            handleMarkItemDone(candidates[0], onDone);
            return;
        }
        if (candidates.length > 1) {
            setPickPlannedQueue((prev) => [...prev, {candidates, tooth, surface, implantPointId, procedure, onDone}]);
            return;
        }
        createAndCompleteLinkedProcedure(tooth, procedure, surface, implantPointId, onDone);
    }

    function handlePickPlannedItem(item: TreatmentItem) {
        const onDone = pickPlannedDialog?.onDone;
        setPickPlannedQueue((prev) => prev.slice(1));
        handleMarkItemDone(item, onDone);
    }

    function handleKeepAllPlanned() {
        if (!pickPlannedDialog) return;
        const {tooth, procedure, surface, implantPointId, onDone} = pickPlannedDialog;
        setPickPlannedQueue((prev) => prev.slice(1));
        createAndCompleteLinkedProcedure(tooth, procedure, surface, implantPointId, onDone);
    }

    function handleConfirmChecklist(e: React.FormEvent) {
        e.preventDefault();
        if (!completingItem) return;
        setCompletingSaving(true);
        setError('');
        const onDone = completingOnDoneRef.current;
        treatmentsApi.completeItem(completingItem.id, Array.from(completeChecked))
            .then(() => {
                setCompletingItem(null);
                completingOnDoneRef.current = null;
                load(patient.id);
                onDone?.();
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setCompletingSaving(false));
    }

    // Exclui um item de orçamento ainda não realizado — ex: o paciente
    // decidiu não fazer aquele procedimento. Itens já concluídos não têm
    // esse botão exposto na UI (ver plannedItems abaixo), pra não apagar
    // registro de algo que já foi feito/cobrado sem querer.
    function handleDeleteTreatmentItem(item: TreatmentItem) {
        if (!confirm(`Remover "${item.description}" do orçamento?`)) return;
        setError('');
        treatmentsApi.deleteItem(item.id)
            .then(() => load(patient.id))
            .catch((err) => setError(String(err.message ?? err)));
    }

    // Cria o próximo item de manutenção planejado — não há campo de data
    // num item de orçamento, então o mês/ano previsto vai na própria
    // descrição, pra aparecer no Financeiro como próxima cobrança esperada.
    function createNextPlannedMaintenance(procedure: Procedure) {
        const next = new Date();
        next.setMonth(next.getMonth() + 1);
        const monthLabel = next.toLocaleDateString('pt-BR', {month: 'long', year: 'numeric'});
        treatmentsApi.quickAddItem(patient.id, {
            toothNumber: null, surface: WHOLE_TOOTH, implantPointId: null, description: `${procedure.name} — previsão ${monthLabel}`, estimatedCost: procedure.defaultCost,
            procedureId: procedure.id, status: 'planejado',
        })
            .then(() => load(patient.id))
            .catch((err) => setError(String(err.message ?? err)));
    }

    // Botão "Manutenção realizada": continua imediato, fora do staging —
    // não é uma marcação de face/dente, é um atalho de recorrência do
    // orçamento que já cria e conclui o item sozinho.
    function handleManutencaoRealizada() {
        setError('');
        const maintenanceProcedure = procedures.find((p) => p.autoTrigger === 'manutencao');
        if (!maintenanceProcedure) {
            setError('Nenhum procedimento está configurado como gatilho de Manutenção em Configurações.');
            return;
        }
        // A busca por um item planejado já existente agora é feita dentro de
        // triggerLinkedProcedure (mesma lógica usada por bracket/mini-implante/
        // atalhos), então não precisa mais duplicar aqui.
        triggerLinkedProcedure(null, maintenanceProcedure, WHOLE_TOOTH, null, () => createNextPlannedMaintenance(maintenanceProcedure));
    }

    function toggleMultiSelectMode() {
        setSelectedItems([]);
        setMultiSelectMode((prev) => {
            const next = !prev;
            if (next) {
                setSelectedTooth(null);
                setSelectedSurface(null);
                setSelectedImplantPoint(null);
                setGeneralPointSelected(false);
            }
            return next;
        });
    }

    function handleSelectFace(tooth: number, surface: Surface) {
        if (multiSelectMode) {
            const key = toothKey(tooth, surface);
            setSelectedItems((prev) => (
                prev.some((i) => toothKey(i.tooth, i.surface) === key)
                    ? prev.filter((i) => toothKey(i.tooth, i.surface) !== key)
                    : [...prev, {tooth, surface}]
            ));
            return;
        }
        setSelectedTooth(tooth);
        setSelectedSurface(surface);
        setSelectedImplantPoint(null);
        setGeneralPointSelected(false);
        setNote('');
    }

    function handleSelectImplantPoint(pointId: ImplantPointId) {
        setSelectedImplantPoint(pointId);
        setSelectedTooth(null);
        setSelectedSurface(null);
        setGeneralPointSelected(false);
        setImplantNote('');
    }

    function handleSelectGeneralPoint() {
        setGeneralPointSelected(true);
        setSelectedTooth(null);
        setSelectedSurface(null);
        setSelectedImplantPoint(null);
    }

    function handleSetFaceStatus(status: ToothStatus) {
        if (selectedTooth === null || !selectedSurface) return;
        upsertPendingFace(selectedTooth, selectedSurface, {status, note});
        setNote('');
    }

    function handleToggleAusente() {
        if (selectedTooth === null) return;
        const wholeEntry = displayCurrent[toothKey(selectedTooth, WHOLE_TOOTH)];
        const nextStatus: ToothStatus = wholeEntry?.status === 'ausente' ? 'higido' : 'ausente';
        upsertPendingWhole(selectedTooth, {status: nextStatus, note});
        setNote('');
        setSelectedSurface(WHOLE_TOOTH);
    }

    // Se o bracket estiver mudando pra "colado" ou "removido" e houver um
    // procedimento do catálogo com esse gatilho automático configurado
    // (ver Configuracoes.tsx), lança e conclui esse procedimento junto —
    // só quando o valor realmente muda. Prioriza um procedimento vinculado
    // especificamente à arcada do dente marcado (ex: duas colagens de
    // bracket com custos diferentes, uma por arcada); se não houver um
    // específico, usa o vinculado a "qualquer arcada" (triggerArch vazio).
    // Chamado ao salvar o lote, comparando contra o bracket já persistido
    // antes da ação (não contra outros valores pendentes no meio do caminho).
    function maybeTriggerBracketProcedure(tooth: number, previousBracketStatus: BracketStatus | undefined, bracketStatus: BracketStatus) {
        if (bracketStatus === previousBracketStatus) return;
        if (bracketStatus !== 'colado' && bracketStatus !== 'removido') return;
        const arch = archForTooth(tooth);
        const linked = procedures.find((p) => p.autoTrigger === bracketStatus && p.triggerArch === arch)
            ?? procedures.find((p) => p.autoTrigger === bracketStatus && p.triggerArch === '');
        if (linked) triggerLinkedProcedure(tooth, linked);
    }

    // Igual a maybeTriggerBracketProcedure, mas para mini-implantes: se o
    // status de um ponto estiver mudando pra "colocado" ou "removido" e
    // houver um procedimento com o gatilho mi_colocado/mi_removido
    // configurado, lança e conclui esse procedimento — vale pra qualquer um
    // dos 7 pontos, sem distinção de arcada (ao contrário do bracket).
    function maybeTriggerImplantProcedure(pointId: ImplantPointId, previousStatus: ImplantStatus | undefined, status: ImplantStatus) {
        if (status === previousStatus) return;
        if (status !== 'colocado' && status !== 'removido') return;
        const trigger = status === 'colocado' ? 'mi_colocado' : 'mi_removido';
        const linked = procedures.find((p) => p.autoTrigger === trigger);
        if (linked) triggerLinkedProcedure(null, linked, WHOLE_TOOTH, pointId);
    }

    function handleSetBracketStatus(bracketStatus: BracketStatus) {
        if (selectedTooth === null) return;
        upsertPendingWhole(selectedTooth, {bracketStatus, note});
        setNote('');
    }

    // Versões em lote das três ações do modo single (status de face, ausente,
    // bracket) para o modo de seleção múltipla — mesma ideia de
    // handleApplyProcedureToSelection: cada dente/face vira sua própria
    // intervenção pendente. Ausente e bracket são atributos do dente
    // inteiro, então aplicam uma vez por dente (não por face).
    function handleSetFaceStatusForSelection(status: ToothStatus) {
        if (selectedItems.length === 0) return;
        for (const item of selectedItems) {
            upsertPendingFace(item.tooth, item.surface, {status, note});
        }
        setNote('');
    }

    function handleMarkSelectionAusente() {
        if (selectedItems.length === 0) return;
        const teeth = Array.from(new Set(selectedItems.map((i) => i.tooth)));
        for (const tooth of teeth) {
            upsertPendingWhole(tooth, {status: 'ausente', note: ''});
        }
    }

    function handleSetBracketStatusForSelection(bracketStatus: BracketStatus) {
        if (selectedItems.length === 0) return;
        const teeth = Array.from(new Set(selectedItems.map((i) => i.tooth)));
        for (const tooth of teeth) {
            upsertPendingWhole(tooth, {bracketStatus, note: ''});
        }
    }

    function stageGeneralNote() {
        const description = generalNoteText.trim();
        if (!description) return;
        setPending((prev) => [...prev, {localId: newLocalId(), kind: 'note', description}]);
        setGeneralNoteText('');
    }

    function stageImplant(status: ImplantStatus) {
        if (!selectedImplantPoint) return;
        const pointId = selectedImplantPoint;
        setPending((prev) => {
            const idx = prev.findIndex((p) => p.kind === 'implant' && p.pointId === pointId);
            const updated: PendingImplant = {localId: idx >= 0 ? prev[idx].localId : newLocalId(), kind: 'implant', pointId, status, note: implantNote};
            if (idx >= 0) {
                const next = [...prev];
                next[idx] = updated;
                return next;
            }
            return [...prev, updated];
        });
        setImplantNote('');
        if (status === 'planejado') {
            const linked = procedures.find((p) => p.autoTrigger === 'mi_colocado');
            if (linked) {
                stageImplantBudget(pointId, linked);
            } else {
                setError('Nenhum procedimento está configurado com o gatilho "Mini-implante colocado" em Configurações — o ponto foi marcado como planejado, mas não entrou no orçamento.');
            }
        }
    }

    // Grava tudo que está pendente de uma vez: entradas do odontograma num
    // único lote (mesmo groupId no backend, vira uma evolução só no
    // histórico), notas gerais e mini-implantes em lotes próprios, e só
    // depois os procedimentos orçados (cada um ainda passa pelo fluxo
    // normal de criação de item de tratamento). O gatilho automático de
    // bracket roda por último, comparando contra o status salvo antes
    // deste lote.
    async function handleSaveInterventions() {
        if (pending.length === 0) return;
        setSaving(true);
        setError('');
        try {
            const faceEntries = pending.filter((p): p is PendingFace => p.kind === 'face');
            const wholeEntries = pending.filter((p): p is PendingWhole => p.kind === 'whole');
            const noteEntries = pending.filter((p): p is PendingNote => p.kind === 'note');
            const implantEntries = pending.filter((p): p is PendingImplant => p.kind === 'implant');
            const procedureEntries = pending.filter((p): p is PendingProcedure => p.kind === 'procedure');

            // groupId compartilhado pelas três chamadas de lote abaixo —
            // gerado aqui (não no backend) pra que odontograma, notas gerais
            // e mini-implantes salvos juntos virem uma única evolução no
            // histórico, mesmo sendo tabelas/endpoints diferentes.
            const groupId = `g${Date.now().toString(36)}${Math.random().toString(36).slice(2, 10)}`;

            const chartBatch: ChartEntryInput[] = [
                ...faceEntries.map((p) => ({toothNumber: p.tooth, surface: p.surface, status: p.status, note: p.note})),
                ...wholeEntries.map((p) => ({
                    toothNumber: p.tooth, surface: WHOLE_TOOTH, status: p.status,
                    bracketStatus: p.bracketStatus || undefined, note: p.note,
                })),
            ];
            if (chartBatch.length > 0) {
                await chartApi.createBatch(patient.id, chartBatch, groupId);
            }
            if (noteEntries.length > 0) {
                await generalNotesApi.createBatch(patient.id, noteEntries.map((n) => ({description: n.description})), groupId);
            }
            if (implantEntries.length > 0) {
                await implantsApi.createBatch(patient.id, implantEntries.map((i) => ({pointId: i.pointId, status: i.status, note: i.note})), groupId);
            }
            for (const p of procedureEntries) {
                await treatmentsApi.quickAddItem(patient.id, {
                    toothNumber: p.tooth, surface: p.surface, implantPointId: p.implantPointId, description: p.description, estimatedCost: p.cost,
                    procedureId: p.procedureId || null, status: 'planejado',
                });
            }

            for (const w of wholeEntries) {
                const previous = current[toothKey(w.tooth, WHOLE_TOOTH)]?.bracketStatus;
                if (w.bracketStatus && w.bracketStatus !== previous) {
                    maybeTriggerBracketProcedure(w.tooth, previous, w.bracketStatus);
                }
            }
            for (const i of implantEntries) {
                maybeTriggerImplantProcedure(i.pointId, implantCurrentMap[i.pointId]?.status, i.status);
            }

            setPending([]);
            setSelectedTooth(null);
            setSelectedSurface(null);
            setSelectedImplantPoint(null);
            setSelectedItems([]);
            setNote('');
            load(patient.id);
        } catch (err) {
            setError(String((err as Error).message ?? err));
        } finally {
            setSaving(false);
        }
    }

    function handleDeleteEntry(entryId: string) {
        if (!confirm('Excluir este registro do histórico?')) return;
        chartApi.remove(entryId)
            .then(() => load(patient.id))
            .catch((err) => setError(String(err.message ?? err)));
    }

    // Exclui diretamente uma marcação de mini-implante do histórico — cobre o
    // caso em que não há nenhum item de orçamento vinculado a ela (ex:
    // marcou "Planejado" mas nenhum procedimento com o gatilho correspondente
    // está configurado em Configurações, então nunca chegou a existir um
    // item pra excluir via o painel "Procedimentos planejados/orçados").
    function handleDeleteImplantEntry(entryId: string) {
        if (!confirm('Excluir este registro do histórico?')) return;
        implantsApi.remove(entryId)
            .then(() => load(patient.id))
            .catch((err) => setError(String(err.message ?? err)));
    }

    // Fio em uso em cada arco, vindo da visita mais recente do tratamento
    // ortodôntico ativo que tenha o fio daquele arco preenchido (não é um
    // dado cadastrado aqui — só exibido, para não duplicar onde o fio é
    // registrado de fato, em Ortodontia). Não basta olhar só a última
    // visita: uma visita de manutenção pode não reinformar o fio, e nesse
    // caso o valor continua sendo o da visita anterior que o registrou —
    // `visits` já vem ordenado do mais recente para o mais antigo. Mostrado
    // como legenda ao lado do odontograma, nunca sobre a representação dos
    // dentes, para não poluir o desenho.
    const archWires = useMemo(() => {
        let upper = '';
        let lower = '';
        for (const t of orthoTreatments) {
            if (t.status !== 'ativo') continue;
            if (!upper && (t.arch === 'superior' || t.arch === 'ambos')) {
                upper = t.visits.find((v) => v.upperWire)?.upperWire ?? '';
            }
            if (!lower && (t.arch === 'inferior' || t.arch === 'ambos')) {
                lower = t.visits.find((v) => v.lowerWire)?.lowerWire ?? '';
            }
        }
        return {upper, lower};
    }, [orthoTreatments]);

    // Agrupa histórico do odontograma, notas gerais e mini-implantes por
    // groupId — entradas salvas juntas por "Salvar intervenções" viram uma
    // única evolução na lista; entradas avulsas (sem groupId, incluindo
    // registros anteriores a esta funcionalidade) cada uma vira seu próprio
    // grupo de um item só.
    const evolutions = useMemo(() => {
        const map = new Map<string, EvolutionGroup>();
        function groupFor(groupId: string | undefined, id: string, recordedAt: string, createdByName: string | undefined): EvolutionGroup {
            const key = groupId || `single:${id}`;
            let g = map.get(key);
            if (!g) {
                g = {key, recordedAt, createdByName, chartLines: [], noteLines: [], implantLines: []};
                map.set(key, g);
            }
            if (recordedAt > g.recordedAt) g.recordedAt = recordedAt;
            return g;
        }
        // statusSilent sem bracketStatus (ver ChartEntry) não tem nada de
        // fato clínico pra mostrar (ex: face virando "higido" só porque um
        // bracket foi colado nela) — nem entra num grupo, senão sobra um
        // card de evolução vazio (só a data, sem nenhuma linha).
        for (const e of hideSupersededPlanned(history)) {
            if (e.statusSilent && !e.bracketStatus) continue;
            groupFor(e.groupId, e.id, e.recordedAt, e.createdByName).chartLines.push(e);
        }
        for (const n of generalNotes) groupFor(n.groupId, n.id, n.recordedAt, n.createdByName).noteLines.push(n);
        for (const i of implantHistory) groupFor(i.groupId, i.id, i.recordedAt, i.createdByName).implantLines.push(i);
        return Array.from(map.values())
            .filter((g) => g.chartLines.length + g.noteLines.length + g.implantLines.length > 0)
            .sort((a, b) => b.recordedAt.localeCompare(a.recordedAt));
    }, [history, generalNotes, implantHistory]);

    // Visão alternativa do mesmo histórico, por episódio clínico em vez de
    // por visita (ver groupHistoryIntoEpisodes) — o dentista escolhe qual
    // ver (historyView), nenhuma substitui a outra. Notas gerais e
    // mini-implantes não têm dente/face, então continuam como listas à
    // parte (ordenadas por data) em vez de entrar nos episódios.
    const [historyView, setHistoryView] = useState<'visita' | 'episodio'>('visita');
    const historyEpisodes = useMemo(() => groupHistoryIntoEpisodes(history), [history]);
    const sortedGeneralNotes = useMemo(
        () => [...generalNotes].sort((a, b) => b.recordedAt.localeCompare(a.recordedAt)),
        [generalNotes],
    );
    const sortedImplantHistory = useMemo(
        () => [...implantHistory].sort((a, b) => b.recordedAt.localeCompare(a.recordedAt)),
        [implantHistory],
    );

    const wholeEntry = selectedTooth !== null ? displayCurrent[toothKey(selectedTooth, WHOLE_TOOTH)] : undefined;
    const isAusente = wholeEntry?.status === 'ausente';
    const showFaceSection = selectedTooth !== null && selectedSurface && selectedSurface !== WHOLE_TOOTH;

    // Procedimentos planejados/orçados são do paciente, não do dente/face —
    // por isso ficam num painel sempre visível (ver abaixo), não preso à
    // seleção atual do odontograma. Inclui tanto os já salvos no orçamento
    // (status "planejado") quanto os ainda staged (ver handleSaveInterventions).
    // Deliberadamente NÃO usa billableItems() aqui: itens de custo 0 (ex:
    // colagem de bracket usada só pra descontar estoque, sem cobrança à
    // parte) continuam precisando aparecer pra poderem ser marcados como
    // realizados — billableItems só faz sentido pra evitar poluir listas
    // financeiras (orçamento/fatura), não pra esconder ações pendentes.
    const plannedItems = plans.flatMap((p) => p.items).filter((item) => item.status !== 'concluido');
    const pendingProcedures = pending.filter((p): p is PendingProcedure => p.kind === 'procedure');

    function describeItemLocation(toothNumber: number | null, surface: Surface, implantPointId?: string | null): string {
        if (implantPointId) return implantPointLabels[implantPointId as ImplantPointId];
        if (toothNumber === null) return 'Sem dente';
        const face = surface && surface !== WHOLE_TOOTH ? ` — ${surfaceLabels[surface as Exclude<Surface, ''>]}` : '';
        return `Dente ${toothNumber}${face}`;
    }

    return (
        <div>
            {error && <p className="patients-error">{error}</p>}

            {pending.length > 0 && (
                <div className="pending-panel">
                    <h4>Intervenções pendentes ({pending.length})</h4>
                    <ul className="pending-list">
                        {pending.map((p) => (
                            <li key={p.localId}>
                                <span>{describePending(p)}</span>
                                <button type="button" onClick={() => removePending(p.localId)}>Remover</button>
                            </li>
                        ))}
                    </ul>
                    <div className="pending-actions">
                        <button type="button" onClick={discardPending} disabled={saving}>Descartar tudo</button>
                        <button type="button" className="btn-primary" onClick={handleSaveInterventions} disabled={saving}>
                            {saving ? 'Salvando...' : 'Salvar intervenções'}
                        </button>
                    </div>
                </div>
            )}

            {(plannedItems.length > 0 || pendingProcedures.length > 0) && (
                <div className="pending-panel planned-panel">
                    <h4>Procedimentos planejados/orçados ({plannedItems.length + pendingProcedures.length})</h4>
                    <p className="configuracoes-hint">
                        Procedimentos orçados e ainda não realizados — ficam visíveis aqui independente do
                        dente/face selecionado no odontograma. Ao marcar como realizado, a face (ou dente) em
                        que foi orçado é marcada automaticamente como tratada.
                    </p>
                    <ul className="tooth-procedure-list">
                        {plannedItems.map((item) => (
                            <li key={item.id}>
                                <span>
                                    {describeItemLocation(item.toothNumber, item.surface as Surface, item.implantPointId)} — {item.description} — {formatCents(item.estimatedCost)}
                                </span>
                                <button disabled={saving} onClick={() => handleMarkItemDone(item)}>
                                    Marcar como realizado
                                </button>
                                <button className="btn-danger" disabled={saving} onClick={() => handleDeleteTreatmentItem(item)}>
                                    Excluir
                                </button>
                            </li>
                        ))}
                        {pendingProcedures.map((p) => (
                            <li key={p.localId}>
                                <span>
                                    {describeItemLocation(p.tooth, p.surface, p.implantPointId)} — {p.description} — {formatCents(p.cost)} (pendente — salve as intervenções para orçar)
                                </span>
                                <button className="btn-danger" onClick={() => removePending(p.localId)}>Remover</button>
                            </li>
                        ))}
                    </ul>
                </div>
            )}

            {loading ? <p>Carregando...</p> : (
                <div className="prontuario-body">
                    <div className="prontuario-odontogram">
                        <div className="prontuario-odontogram-toolbar">
                            <label className="configuracoes-checkbox prontuario-multiselect-toggle">
                                <input type="checkbox" checked={multiSelectMode} onChange={toggleMultiSelectMode} />
                                Selecionar vários dentes/faces
                            </label>
                            <button type="button" onClick={handleManutencaoRealizada} disabled={saving}>
                                Manutenção realizada
                            </button>
                        </div>
                        <div className="prontuario-quick-actions">
                            {quickActions.map((action) => (
                                <span key={action.id} className="quick-action-btn">
                                    <button type="button" onClick={() => handleTriggerQuickAction(action)} disabled={saving}>
                                        {action.procedureName}
                                    </button>
                                    <button
                                        type="button" className="quick-action-remove"
                                        title="Remover atalho" onClick={() => handleRemoveQuickAction(action)}
                                    >
                                        ×
                                    </button>
                                </span>
                            ))}
                            <button type="button" className="quick-action-add" onClick={() => setNewQuickActionForm(true)}>
                                + Ação rápida
                            </button>
                        </div>
                        {newQuickActionForm && (
                            <form onSubmit={handleCreateQuickAction} className="prontuario-quick-action-form">
                                <select
                                    value={newQuickActionProcedureId}
                                    onChange={(e) => setNewQuickActionProcedureId(e.target.value)}
                                    required
                                >
                                    <option value="">Selecione um procedimento do catálogo...</option>
                                    {procedures.map((p) => (
                                        <option key={p.id} value={p.id}>{p.name} — {formatCents(p.defaultCost)}</option>
                                    ))}
                                </select>
                                <label className="configuracoes-checkbox">
                                    <input
                                        type="checkbox"
                                        checked={newQuickActionRequiresTooth}
                                        onChange={(e) => setNewQuickActionRequiresTooth(e.target.checked)}
                                    />
                                    Requer dente selecionado
                                </label>
                                <button type="button" onClick={() => setNewQuickActionForm(false)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={savingQuickAction || !newQuickActionProcedureId}>
                                    Criar atalho
                                </button>
                            </form>
                        )}
                        <div className="prontuario-general-note">
                            <input
                                type="text"
                                placeholder="Procedimento sem dente (ex: frenectomia lingual)"
                                value={generalNoteText}
                                onChange={(e) => setGeneralNoteText(e.target.value)}
                            />
                            <button type="button" onClick={stageGeneralNote} disabled={!generalNoteText.trim()}>
                                Adicionar à lista
                            </button>
                        </div>
                        {archWires.upper && <p className="prontuario-arch-wire">Fio superior: {archWires.upper}</p>}
                        <Odontogram
                            current={displayCurrent}
                            selectedTooth={selectedTooth}
                            selectedSurface={selectedSurface}
                            multiSelectMode={multiSelectMode}
                            selectedKeys={selectedKeys}
                            pendingKeys={pendingChartKeys}
                            onSelectFace={handleSelectFace}
                            implantCurrent={displayImplantCurrent}
                            selectedImplantPoint={selectedImplantPoint}
                            pendingImplantPoints={pendingImplantPoints}
                            onSelectImplantPoint={handleSelectImplantPoint}
                            isGeneralPointSelected={generalPointSelected}
                            isGeneralPointPending={pending.some((p) => p.kind === 'procedure' && p.tooth === null && !p.implantPointId)}
                            onSelectGeneralPoint={handleSelectGeneralPoint}
                        />
                        {archWires.lower && <p className="prontuario-arch-wire">Fio inferior: {archWires.lower}</p>}
                        <div className="prontuario-legend">
                            {Object.entries(statusLabels).map(([status, label]) => (
                                <span key={status} className="legend-item">
                                    <span className="legend-swatch" style={{background: statusColors[status as ToothStatus]}} />
                                    {label}
                                </span>
                            ))}
                            {Object.entries(bracketStatusLabels).map(([status, label]) => (
                                <span key={status} className="legend-item">
                                    <span
                                        className="legend-swatch legend-swatch-dot"
                                        style={{background: bracketStatusColors[status as Exclude<BracketStatus, ''>]}}
                                    />
                                    {label}
                                </span>
                            ))}
                            <span className="legend-item">
                                <span className="legend-swatch legend-swatch-pending" />
                                Pendente (não salvo)
                            </span>
                        </div>
                    </div>

                    <div className="prontuario-side">
                        {generalPointSelected ? (
                            <div className="tooth-panel">
                                <h3>Procedimento sem dente</h3>
                                <p className="tooth-panel-hint">
                                    Orça um procedimento do paciente que não é feito num dente específico (ex:
                                    manutenção, consulta) — não marca nada no odontograma, só entra no orçamento e
                                    aparece no painel "Procedimentos planejados/orçados", acima.
                                </p>
                                <form onSubmit={handleAddGeneralProcedure} className="tooth-procedure-form">
                                    <select value={procedureId} onChange={(e) => handleSelectProcedure(e.target.value)}>
                                        <option value="">Selecione um procedimento do catálogo...</option>
                                        {procedures.map((p) => (
                                            <option key={p.id} value={p.id}>{p.name} — {formatCents(p.defaultCost)}</option>
                                        ))}
                                    </select>
                                    <input
                                        type="text" placeholder="Descrição"
                                        value={procedureDescription}
                                        onChange={(e) => setProcedureDescription(e.target.value)}
                                    />
                                    <input
                                        type="number" step="0.01" min="0" placeholder="Valor (R$)"
                                        value={procedureCost / 100}
                                        onChange={(e) => setProcedureCost(Math.round(Number(e.target.value) * 100))}
                                    />
                                    <button type="submit" className="btn-primary" disabled={!procedureDescription}>
                                        Adicionar à lista
                                    </button>
                                </form>
                            </div>
                        ) : selectedImplantPoint ? (
                            <div className="tooth-panel">
                                <h3>{implantPointLabels[selectedImplantPoint]}</h3>
                                <p className="tooth-current-status">
                                    Status atual: {displayImplantCurrent[selectedImplantPoint]?.status
                                        ? implantStatusLabels[displayImplantCurrent[selectedImplantPoint]!.status]
                                        : 'Nenhum'}
                                </p>
                                <textarea
                                    placeholder="Nota (opcional)"
                                    value={implantNote}
                                    onChange={(e) => setImplantNote(e.target.value)}
                                />
                                <div className="tooth-status-buttons">
                                    <button type="button" onClick={() => stageImplant('planejado')}>Planejado</button>
                                    <button type="button" onClick={() => stageImplant('colocado')}>Colocado</button>
                                    <button type="button" onClick={() => stageImplant('removido')}>Removido</button>
                                </div>
                            </div>
                        ) : multiSelectMode ? (
                            <div className="tooth-panel">
                                <h3>{selectedItems.length} selecionado(s)</h3>
                                {selectedItems.length === 0 ? (
                                    <p className="tooth-panel-hint">
                                        Clique em dentes/faces no odontograma para selecionar vários de uma vez —
                                        útil para aplicar o mesmo procedimento (ex: brackets) em todos de uma vez.
                                    </p>
                                ) : (
                                    <>
                                        <ul className="tooth-procedure-list">
                                            {selectedItems.map((item) => (
                                                <li key={toothKey(item.tooth, item.surface)}>
                                                    Dente {item.tooth} — {item.surface === WHOLE_TOOTH
                                                        ? 'Inteiro'
                                                        : surfaceLabels[item.surface as Exclude<Surface, ''>]}
                                                </li>
                                            ))}
                                        </ul>

                                        <h4 className="tooth-whole-heading">Status da face</h4>
                                        <textarea
                                            placeholder="Nota (opcional)"
                                            value={note}
                                            onChange={(e) => setNote(e.target.value)}
                                        />
                                        <div className="tooth-status-buttons">
                                            {FACE_STATUSES.map((status) => (
                                                <button
                                                    key={status}
                                                    disabled={saving}
                                                    style={{borderColor: statusColors[status]}}
                                                    onClick={() => handleSetFaceStatusForSelection(status)}
                                                >
                                                    {statusLabels[status]}
                                                </button>
                                            ))}
                                        </div>

                                        <h4 className="tooth-whole-heading">Dente inteiro</h4>
                                        <button
                                            type="button"
                                            className="tooth-ausente-btn"
                                            disabled={saving}
                                            onClick={handleMarkSelectionAusente}
                                        >
                                            Marcar selecionado(s) como ausente
                                        </button>

                                        <p className="tooth-current-status">Bracket</p>
                                        <div className="tooth-status-buttons">
                                            <button disabled={saving} onClick={() => handleSetBracketStatusForSelection('')}>
                                                Nenhum
                                            </button>
                                            {(Object.keys(bracketStatusLabels) as Exclude<BracketStatus, ''>[]).map((status) => (
                                                <button
                                                    key={status}
                                                    disabled={saving}
                                                    style={{borderColor: bracketStatusColors[status]}}
                                                    onClick={() => handleSetBracketStatusForSelection(status)}
                                                >
                                                    {bracketStatusLabels[status]}
                                                </button>
                                            ))}
                                        </div>

                                        <h4 className="tooth-whole-heading">Procedimento</h4>
                                        <form onSubmit={handleApplyProcedureToSelection} className="tooth-procedure-form">
                                            <select value={procedureId} onChange={(e) => handleSelectProcedure(e.target.value)}>
                                                <option value="">Selecione um procedimento do catálogo...</option>
                                                {procedures.map((p) => (
                                                    <option key={p.id} value={p.id}>{p.name} — {formatCents(p.defaultCost)}</option>
                                                ))}
                                            </select>
                                            <input
                                                type="text" placeholder="Descrição"
                                                value={procedureDescription}
                                                onChange={(e) => setProcedureDescription(e.target.value)}
                                            />
                                            <input
                                                type="number" step="0.01" min="0" placeholder="Valor (R$)"
                                                value={procedureCost / 100}
                                                onChange={(e) => setProcedureCost(Math.round(Number(e.target.value) * 100))}
                                            />
                                            <button type="submit" className="btn-primary" disabled={!procedureDescription}>
                                                Adicionar {selectedItems.length} dente(s)/face(s) à lista
                                            </button>
                                        </form>
                                    </>
                                )}
                            </div>
                        ) : selectedTooth !== null ? (
                            <div className="tooth-panel">
                                <h3>Dente {selectedTooth}</h3>

                                {showFaceSection ? (
                                    <>
                                        <p className="tooth-current-status">
                                            Face {surfaceLabels[selectedSurface as Exclude<Surface, ''>]}:{' '}
                                            {statusLabels[displayCurrent[toothKey(selectedTooth, selectedSurface!)]?.status ?? 'higido']}
                                        </p>
                                        <textarea
                                            placeholder="Nota (opcional)"
                                            value={note}
                                            onChange={(e) => setNote(e.target.value)}
                                        />
                                        <div className="tooth-status-buttons">
                                            {FACE_STATUSES.map((status) => (
                                                <button
                                                    key={status}
                                                    disabled={saving}
                                                    style={{borderColor: statusColors[status]}}
                                                    onClick={() => handleSetFaceStatus(status)}
                                                >
                                                    {statusLabels[status]}
                                                </button>
                                            ))}
                                        </div>
                                    </>
                                ) : (
                                    <p className="tooth-panel-hint">Dente marcado como ausente.</p>
                                )}

                                <h4 className="tooth-whole-heading">Dente inteiro</h4>
                                <button
                                    type="button"
                                    className="tooth-ausente-btn"
                                    disabled={saving}
                                    onClick={handleToggleAusente}
                                >
                                    {isAusente ? 'Desmarcar ausente' : 'Marcar dente como ausente'}
                                </button>

                                {!isAusente && (
                                    <>
                                        <p className="tooth-current-status">
                                            Bracket: {wholeEntry?.bracketStatus
                                                ? bracketStatusLabels[wholeEntry.bracketStatus as Exclude<BracketStatus, ''>]
                                                : 'Nenhum'}
                                        </p>
                                        <div className="tooth-status-buttons">
                                            <button disabled={saving} onClick={() => handleSetBracketStatus('')}>
                                                Nenhum
                                            </button>
                                            {(Object.keys(bracketStatusLabels) as Exclude<BracketStatus, ''>[]).map((status) => (
                                                <button
                                                    key={status}
                                                    disabled={saving}
                                                    style={{borderColor: bracketStatusColors[status]}}
                                                    onClick={() => handleSetBracketStatus(status)}
                                                >
                                                    {bracketStatusLabels[status]}
                                                </button>
                                            ))}
                                        </div>
                                    </>
                                )}

                                <h4 className="tooth-whole-heading">Orçar procedimento</h4>
                                <p className="tooth-panel-hint">
                                    Os procedimentos já orçados para este paciente aparecem sempre no painel
                                    "Procedimentos planejados/orçados", acima.
                                </p>
                                <form onSubmit={handleAddProcedure} className="tooth-procedure-form">
                                    <select value={procedureId} onChange={(e) => handleSelectProcedure(e.target.value)}>
                                        <option value="">Selecione um procedimento do catálogo...</option>
                                        {procedures.map((p) => (
                                            <option key={p.id} value={p.id}>{p.name} — {formatCents(p.defaultCost)}</option>
                                        ))}
                                    </select>
                                    <input
                                        type="text" placeholder="Descrição"
                                        value={procedureDescription}
                                        onChange={(e) => setProcedureDescription(e.target.value)}
                                    />
                                    <input
                                        type="number" step="0.01" min="0" placeholder="Valor (R$)"
                                        value={procedureCost / 100}
                                        onChange={(e) => setProcedureCost(Math.round(Number(e.target.value) * 100))}
                                    />
                                    <button type="submit" className="btn-primary" disabled={!procedureDescription}>
                                        Adicionar à lista
                                    </button>
                                </form>
                            </div>
                        ) : (
                            <p className="tooth-panel-hint">Clique em uma face do dente no odontograma para marcar o status.</p>
                        )}
                    </div>
                </div>
            )}

            <div className="history-header-row">
                <h3 className="history-title">Histórico</h3>
                <div className="history-view-toggle">
                    <button
                        type="button"
                        className={`prontuario-subnav-btn${historyView === 'visita' ? ' active' : ''}`}
                        onClick={() => setHistoryView('visita')}
                    >
                        Por visita
                    </button>
                    <button
                        type="button"
                        className={`prontuario-subnav-btn${historyView === 'episodio' ? ' active' : ''}`}
                        onClick={() => setHistoryView('episodio')}
                    >
                        Por episódio
                    </button>
                </div>
            </div>

            {historyView === 'visita' ? (
                evolutions.length === 0 ? (
                    <p>Nenhum registro ainda.</p>
                ) : (
                    <div className="evolution-list">
                        {evolutions.map((g) => (
                            <div key={g.key} className="evolution-group">
                                <div className="evolution-header">
                                    {formatDateTime(g.recordedAt)} — {g.createdByName || '—'}
                                </div>
                                <ul className="evolution-lines">
                                    {g.chartLines.map((e) => (
                                        <li key={e.id}>
                                            Dente {e.toothNumber} ({e.surface ? surfaceLabels[e.surface as Exclude<Surface, ''>] : 'Inteiro'}):{' '}
                                            {!e.statusSilent && !e.bracketStatus && statusLabels[e.status]}
                                            {e.bracketStatus && ` · Bracket: ${bracketStatusLabels[e.bracketStatus]}`}
                                            {e.note && ` · ${e.note}`}
                                            <button className="btn-danger" onClick={() => handleDeleteEntry(e.id)}>Excluir</button>
                                        </li>
                                    ))}
                                    {g.noteLines.map((n) => (
                                        <li key={n.id}>Procedimento sem dente: {n.description}</li>
                                    ))}
                                    {g.implantLines.map((i) => (
                                        <li key={i.id}>
                                            {implantPointLabels[i.pointId]}: {implantStatusLabels[i.status]}
                                            {i.note && ` · ${i.note}`}
                                            <button className="btn-danger" onClick={() => handleDeleteImplantEntry(i.id)}>Excluir</button>
                                        </li>
                                    ))}
                                </ul>
                            </div>
                        ))}
                    </div>
                )
            ) : (
                <div className="history-episodes">
                    {historyEpisodes.length === 0 && sortedGeneralNotes.length === 0 && sortedImplantHistory.length === 0 ? (
                        <p>Nenhum registro ainda.</p>
                    ) : (
                        <>
                            {historyEpisodes.map((episode) => (
                                <div key={episode.key} className="history-episode-card">
                                    <div className="history-episode-header">
                                        <span>{episodeTitle(episode)}</span>
                                        <span className="history-episode-final">{episodeFinalLabel(episode)}</span>
                                    </div>
                                    <ul className="evolution-lines">
                                        {episode.events.map((e) => (
                                            <li key={e.id}>
                                                {formatDateTime(e.recordedAt)} — {episodeEventLabel(episode, e)}
                                                {e.note && ` · ${e.note}`}
                                                {' · '}{e.createdByName || '—'}
                                                <button className="btn-danger" onClick={() => handleDeleteEntry(e.id)}>Excluir</button>
                                            </li>
                                        ))}
                                    </ul>
                                </div>
                            ))}
                            {sortedGeneralNotes.length > 0 && (
                                <div className="history-episode-card">
                                    <div className="history-episode-header"><span>Notas gerais</span></div>
                                    <ul className="evolution-lines">
                                        {sortedGeneralNotes.map((n) => (
                                            <li key={n.id}>
                                                {formatDateTime(n.recordedAt)} — {n.description}
                                                {' · '}{n.createdByName || '—'}
                                            </li>
                                        ))}
                                    </ul>
                                </div>
                            )}
                            {sortedImplantHistory.length > 0 && (
                                <div className="history-episode-card">
                                    <div className="history-episode-header"><span>Mini-implantes</span></div>
                                    <ul className="evolution-lines">
                                        {sortedImplantHistory.map((i) => (
                                            <li key={i.id}>
                                                {formatDateTime(i.recordedAt)} — {implantPointLabels[i.pointId]}: {implantStatusLabels[i.status]}
                                                {i.note && ` · ${i.note}`}
                                                {' · '}{i.createdByName || '—'}
                                                <button className="btn-danger" onClick={() => handleDeleteImplantEntry(i.id)}>Excluir</button>
                                            </li>
                                        ))}
                                    </ul>
                                </div>
                            )}
                        </>
                    )}
                </div>
            )}

            {completingItem && (
                <div className="patient-modal-backdrop" onClick={() => setCompletingItem(null)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Produtos próximos do fim?</h2>
                        <p className="configuracoes-hint">
                            Marque os produtos de múltiplos usos que estão próximos de acabar — só os marcados
                            serão deduzidos do estoque agora.
                        </p>
                        <form onSubmit={handleConfirmChecklist} className="patient-form">
                            {completeChecklist.map((link) => (
                                <label key={link.productId} className="configuracoes-checkbox">
                                    <input
                                        type="checkbox"
                                        checked={completeChecked.has(link.productId)}
                                        onChange={(e) => {
                                            const next = new Set(completeChecked);
                                            if (e.target.checked) next.add(link.productId);
                                            else next.delete(link.productId);
                                            setCompleteChecked(next);
                                        }}
                                    />
                                    {link.productName}
                                </label>
                            ))}
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setCompletingItem(null)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={completingSaving}>Confirmar</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {pickPlannedDialog && (
                <div className="patient-modal-backdrop" onClick={() => setPickPlannedQueue((prev) => prev.slice(1))}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Qual item foi realizado?</h2>
                        <p className="configuracoes-hint">
                            Já existe mais de um item orçado como "{pickPlannedDialog.procedure.name}" para
                            {' '}{describeItemLocation(pickPlannedDialog.tooth, pickPlannedDialog.surface, pickPlannedDialog.implantPointId)}.
                            Escolha qual foi realizado agora.
                            {pickPlannedQueue.length > 1 && ` (${pickPlannedQueue.length} pendentes nesta gravação)`}
                        </p>
                        <ul className="resumo-list">
                            {pickPlannedDialog.candidates.map((item) => (
                                <li key={item.id}>
                                    <button type="button" className="btn-primary" onClick={() => handlePickPlannedItem(item)}>
                                        {formatCents(item.estimatedCost)} — orçado em {formatDateTime(item.createdAt)}
                                    </button>
                                </li>
                            ))}
                        </ul>
                        <div className="patient-form-actions">
                            <button type="button" onClick={() => setPickPlannedQueue((prev) => prev.slice(1))}>Cancelar</button>
                            <button type="button" onClick={handleKeepAllPlanned}>Manter todos (lançar um novo)</button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

export default ProntuarioOdontograma;
