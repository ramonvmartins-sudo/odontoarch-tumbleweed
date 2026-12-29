import {useEffect, useState} from 'react';
import {
    orthoApi, OrthoTreatment, OrthoTreatmentInput, OrthoVisit, OrthoVisitInput,
    archLabels, orthoStatusLabels, OrthoArch, OrthoTreatmentStatus,
} from './lib/ortho';
import {formatDateOnlyBR} from './lib/dateUtils';
import './Ortodontia.css';

const PROCEDURE_LABELS: Record<string, string> = {
    ativacao: 'Ativação',
    troca_elastico: 'Troca de elástico',
    colagem: 'Colagem',
    manutencao: 'Manutenção',
    remocao: 'Remoção',
    outro: 'Outro',
};

// Rótulo do campo "próxima X em quantas semanas" — varia com o tipo de
// procedimento da visita atual pra não chamar de "ativação" um retorno que
// na verdade é de manutenção (ou de outro tipo qualquer).
function nextVisitLabel(procedureType: string): string {
    if (procedureType === 'ativacao') return 'Próxima ativação em quantas semanas (opcional)';
    if (procedureType === 'manutencao') return 'Próxima manutenção em quantas semanas (opcional)';
    return 'Próxima visita em quantas semanas (opcional)';
}

// Rótulo do campo de conduta — mesmo critério de nextVisitLabel.
function nextConductLabel(procedureType: string): string {
    if (procedureType === 'ativacao') return 'Conduta a realizar na próxima ativação (opcional)';
    if (procedureType === 'manutencao') return 'Conduta a realizar na próxima manutenção (opcional)';
    return 'Conduta a realizar na próxima visita (opcional)';
}

// Próxima ativação vem por padrão em um mês (4 semanas).
const DEFAULT_NEXT_VISIT_WEEKS = 4;

function today(): string {
    return new Date().toISOString().slice(0, 10);
}

function emptyTreatmentForm(): OrthoTreatmentInput {
    return {applianceType: '', arch: 'ambos', status: 'ativo', startDate: today(), notes: '', expectedEndDate: ''};
}

function emptyVisitForm(): OrthoVisitInput {
    return {
        visitDate: today(), upperWire: '', lowerWire: '', procedureType: 'ativacao', notes: '',
        nextVisitWeeks: DEFAULT_NEXT_VISIT_WEEKS, nextConduct: '',
    };
}

function visitToForm(v: OrthoVisit): OrthoVisitInput {
    return {
        visitDate: v.visitDate, upperWire: v.upperWire, lowerWire: v.lowerWire,
        procedureType: v.procedureType, notes: v.notes, nextVisitWeeks: v.nextVisitWeeks,
        nextConduct: v.nextConduct ?? '',
    };
}

interface ProntuarioOrtodontiaProps {
    patient: {id: string; name: string};
}

function ProntuarioOrtodontia({patient}: ProntuarioOrtodontiaProps) {
    const [treatments, setTreatments] = useState<OrthoTreatment[]>([]);
    const [selectedId, setSelectedId] = useState<string | null>(null);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState('');

    const [treatmentForm, setTreatmentForm] = useState<OrthoTreatmentInput | null>(null);
    const [savingTreatment, setSavingTreatment] = useState(false);

    const [visitForm, setVisitForm] = useState<OrthoVisitInput | null>(null);
    // id da visita em correção (errata); null quando o formulário é de visita nova.
    const [editingVisitId, setEditingVisitId] = useState<string | null>(null);
    const [savingVisit, setSavingVisit] = useState(false);
    const [visitConfirmation, setVisitConfirmation] = useState('');

    function load(patientId: string) {
        setLoading(true);
        orthoApi.list(patientId)
            .then((list) => {
                setTreatments(list);
                setSelectedId((current) => (current && list.some((t) => t.id === current)) ? current : (list[0]?.id ?? null));
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(() => {
        load(patient.id);
    }, [patient.id]);

    function handleSaveTreatment(e: React.FormEvent) {
        e.preventDefault();
        if (!treatmentForm) return;
        setSavingTreatment(true);
        setError('');
        orthoApi.create(patient.id, treatmentForm)
            .then((created) => {
                setTreatmentForm(null);
                load(patient.id);
                setSelectedId(created.id);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSavingTreatment(false));
    }

    function handleStatusChange(treatment: OrthoTreatment, status: OrthoTreatmentStatus) {
        orthoApi.update(treatment.id, {
            applianceType: treatment.applianceType, arch: treatment.arch, status,
            startDate: treatment.startDate, notes: treatment.notes, expectedEndDate: treatment.expectedEndDate,
        })
            .then(() => load(patient.id))
            .catch((err) => setError(String(err.message ?? err)));
    }

    function handleSaveVisit(e: React.FormEvent) {
        e.preventDefault();
        if (!visitForm || !selectedId) return;
        setSavingVisit(true);
        setError('');
        setVisitConfirmation('');
        const editing = editingVisitId;
        const request = editing
            ? orthoApi.updateVisit(editing, visitForm)
            : orthoApi.createVisit(selectedId, visitForm);
        request
            .then(({recall}) => {
                closeVisitForm();
                load(patient.id);
                if (recall) {
                    setVisitConfirmation(`Retorno agendado para ${formatDateOnlyBR(recall.dueDate)} (veja em Recall).`);
                } else if (editing) {
                    setVisitConfirmation('Visita corrigida.');
                }
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSavingVisit(false));
    }

    function openNewVisit() {
        setEditingVisitId(null);
        setVisitForm(emptyVisitForm());
    }

    function openEditVisit(v: OrthoVisit) {
        setEditingVisitId(v.id);
        setVisitForm(visitToForm(v));
    }

    function closeVisitForm() {
        setVisitForm(null);
        setEditingVisitId(null);
    }

    const selectedTreatment = treatments.find((t) => t.id === selectedId) ?? null;
    // Visitas vêm da mais recente para a mais antiga: a primeira é a última feita.
    const plannedConduct = !editingVisitId ? (selectedTreatment?.visits[0]?.nextConduct ?? '') : '';

    return (
        <div className="ortodontia-page">
            {error && <p className="patients-error">{error}</p>}

            <div className="ortodontia-treatments">
                <div className="ortodontia-section-header">
                    <h3>Tratamentos</h3>
                    <button className="btn-primary" onClick={() => setTreatmentForm(emptyTreatmentForm())}>+ Novo tratamento</button>
                </div>
                {loading ? <p>Carregando...</p> : treatments.length === 0 ? (
                    <p>Nenhum tratamento ortodôntico registrado.</p>
                ) : (
                    <ul className="ortodontia-treatment-list">
                        {treatments.map((t) => (
                            <li
                                key={t.id}
                                className={t.id === selectedId ? 'ortodontia-treatment active' : 'ortodontia-treatment'}
                                onClick={() => setSelectedId(t.id)}
                            >
                                <div>
                                    <strong>{t.applianceType}</strong> — {archLabels[t.arch]}
                                    <div className="ortodontia-treatment-meta">
                                        Início: {formatDateOnlyBR(t.startDate)}
                                        {t.expectedEndDate && ` · Previsão: ${formatDateOnlyBR(t.expectedEndDate)}`}
                                        {t.createdByName && ` · Criado por ${t.createdByName}`}
                                    </div>
                                </div>
                                <select
                                    value={t.status}
                                    onClick={(e) => e.stopPropagation()}
                                    onChange={(e) => handleStatusChange(t, e.target.value as OrthoTreatmentStatus)}
                                >
                                    {Object.entries(orthoStatusLabels).map(([value, label]) => (
                                        <option key={value} value={value}>{label}</option>
                                    ))}
                                </select>
                            </li>
                        ))}
                    </ul>
                )}
            </div>

            {selectedTreatment && (
                <div className="ortodontia-visits">
                    <div className="ortodontia-section-header">
                        <h3>Visitas — {selectedTreatment.applianceType}</h3>
                        <button className="btn-primary" onClick={openNewVisit}>+ Nova visita</button>
                    </div>
                    {visitConfirmation && <p className="ortodontia-confirmation">{visitConfirmation}</p>}
                    {selectedTreatment.visits.length === 0 ? (
                        <p>Nenhuma visita registrada ainda.</p>
                    ) : (
                        <table className="patients-table">
                            <thead>
                                <tr>
                                    <th>Data</th>
                                    <th>Fio superior</th>
                                    <th>Fio inferior</th>
                                    <th>Procedimento</th>
                                    <th>Notas</th>
                                    <th>Próxima ativação</th>
                                    <th>Por</th>
                                    <th></th>
                                </tr>
                            </thead>
                            <tbody>
                                {selectedTreatment.visits.map((v) => (
                                    <tr key={v.id}>
                                        <td>{formatDateOnlyBR(v.visitDate)}</td>
                                        <td>{v.upperWire || '—'}</td>
                                        <td>{v.lowerWire || '—'}</td>
                                        <td>{PROCEDURE_LABELS[v.procedureType] ?? (v.procedureType || '—')}</td>
                                        <td>{v.notes || '—'}</td>
                                        <td>{v.nextConduct || '—'}</td>
                                        <td>
                                            {v.createdByName || '—'}
                                            {v.updatedAt && (
                                                <div className="ortodontia-treatment-meta">
                                                    Corrigido{v.updatedByName ? ` por ${v.updatedByName}` : ''}
                                                </div>
                                            )}
                                        </td>
                                        <td>
                                            <button onClick={() => openEditVisit(v)}>Editar</button>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    )}
                </div>
            )}

            <div className="ortodontia-hints">
                <p>Status do bracket por dente: marque na aba Odontograma, no painel do dente selecionado.</p>
                <p>Fotos por fase do tratamento: organize na aba Documentos, selecionando a fase no envio.</p>
            </div>

            {treatmentForm && (
                <div className="patient-modal-backdrop" onClick={() => setTreatmentForm(null)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Novo tratamento ortodôntico</h2>
                        <form onSubmit={handleSaveTreatment} className="patient-form">
                            <label>
                                Tipo de aparelho *
                                <input
                                    type="text"
                                    value={treatmentForm.applianceType}
                                    onChange={(e) => setTreatmentForm({...treatmentForm, applianceType: e.target.value})}
                                    placeholder="Ex: Fixo metálico, alinhador..."
                                    required
                                />
                            </label>
                            <div className="patient-form-row">
                                <label>
                                    Arco
                                    <select
                                        value={treatmentForm.arch}
                                        onChange={(e) => setTreatmentForm({...treatmentForm, arch: e.target.value as OrthoArch})}
                                    >
                                        {Object.entries(archLabels).map(([value, label]) => (
                                            <option key={value} value={value}>{label}</option>
                                        ))}
                                    </select>
                                </label>
                                <label>
                                    Data de início
                                    <input
                                        type="date"
                                        value={treatmentForm.startDate}
                                        onChange={(e) => setTreatmentForm({...treatmentForm, startDate: e.target.value})}
                                    />
                                </label>
                            </div>
                            <label>
                                Previsão de término (opcional)
                                <input
                                    type="date"
                                    value={treatmentForm.expectedEndDate ?? ''}
                                    onChange={(e) => setTreatmentForm({...treatmentForm, expectedEndDate: e.target.value})}
                                />
                            </label>
                            <label>
                                Notas
                                <textarea
                                    value={treatmentForm.notes}
                                    onChange={(e) => setTreatmentForm({...treatmentForm, notes: e.target.value})}
                                />
                            </label>

                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setTreatmentForm(null)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={savingTreatment}>
                                    {savingTreatment ? 'Salvando...' : 'Salvar'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {visitForm && (
                <div className="patient-modal-backdrop" onClick={closeVisitForm}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>{editingVisitId ? 'Editar visita' : 'Nova visita'}</h2>
                        {plannedConduct && (
                            <p className="ortodontia-planned-conduct">
                                Conduta planejada na última visita: {plannedConduct}
                            </p>
                        )}
                        <form onSubmit={handleSaveVisit} className="patient-form">
                            <label>
                                Data da visita
                                <input
                                    type="date"
                                    value={visitForm.visitDate}
                                    onChange={(e) => setVisitForm({...visitForm, visitDate: e.target.value})}
                                />
                            </label>
                            <div className="patient-form-row">
                                <label>
                                    Fio superior
                                    <input
                                        type="text"
                                        value={visitForm.upperWire}
                                        onChange={(e) => setVisitForm({...visitForm, upperWire: e.target.value})}
                                    />
                                </label>
                                <label>
                                    Fio inferior
                                    <input
                                        type="text"
                                        value={visitForm.lowerWire}
                                        onChange={(e) => setVisitForm({...visitForm, lowerWire: e.target.value})}
                                    />
                                </label>
                            </div>
                            <label>
                                Procedimento
                                <select
                                    value={visitForm.procedureType}
                                    onChange={(e) => setVisitForm({...visitForm, procedureType: e.target.value})}
                                >
                                    {Object.entries(PROCEDURE_LABELS).map(([value, label]) => (
                                        <option key={value} value={value}>{label}</option>
                                    ))}
                                </select>
                            </label>
                            <label>
                                Notas
                                <textarea
                                    value={visitForm.notes}
                                    onChange={(e) => setVisitForm({...visitForm, notes: e.target.value})}
                                />
                            </label>
                            <label>
                                {nextVisitLabel(visitForm.procedureType)}
                                <input
                                    type="number"
                                    min={1}
                                    max={52}
                                    value={visitForm.nextVisitWeeks ?? ''}
                                    onChange={(e) => setVisitForm({
                                        ...visitForm,
                                        nextVisitWeeks: e.target.value ? Number(e.target.value) : null,
                                    })}
                                    placeholder="Ex: 5 — cria um retorno automático em Recall"
                                />
                            </label>
                            <label>
                                {nextConductLabel(visitForm.procedureType)}
                                <textarea
                                    value={visitForm.nextConduct}
                                    onChange={(e) => setVisitForm({...visitForm, nextConduct: e.target.value})}
                                    placeholder="Ex: trocar o fio superior"
                                />
                            </label>

                            <div className="patient-form-actions">
                                <button type="button" onClick={closeVisitForm}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={savingVisit}>
                                    {savingVisit ? 'Salvando...' : 'Salvar'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}

export default ProntuarioOrtodontia;
