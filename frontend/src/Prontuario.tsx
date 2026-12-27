import {useEffect, useState} from 'react';
import PatientPicker from './PatientPicker';
import ProntuarioOdontograma from './ProntuarioOdontograma';
import ProntuarioOrtodontia from './ProntuarioOrtodontia';
import ProntuarioDocumentos from './ProntuarioDocumentos';
import ProntuarioResumo from './ProntuarioResumo';
import ProntuarioContratos from './ProntuarioContratos';
import {apiRequest, openInBrowser} from './lib/api';
import {treatmentsApi, TreatmentPlan} from './lib/treatments';
import {certificatesApi} from './lib/certificates';
import {prescriptionsApi, PrescriptionKind, antibioticModels} from './lib/prescriptions';
import {appointmentsApi} from './lib/appointments';
import {toDateOnly, formatTime, formatDateOnlyBR} from './lib/dateUtils';
import './Prontuario.css';

type SubView = 'resumo' | 'odontograma' | 'ortodontia' | 'documentos' | 'contratos';

const subviews: {id: SubView; label: string}[] = [
    {id: 'resumo', label: 'Resumo'},
    {id: 'odontograma', label: 'Odontograma'},
    {id: 'ortodontia', label: 'Ortodontia'},
    {id: 'documentos', label: 'Documentos'},
    {id: 'contratos', label: 'Contratos e Termos'},
];

interface RetroactiveFormItem {
    id: string;
    description: string;
    done: boolean;
    cost: number;
}

interface ProntuarioProps {
    initialPatient?: {id: string; name: string} | null;
}

function Prontuario({initialPatient}: ProntuarioProps) {
    const [patient, setPatient] = useState<{id: string; name: string} | null>(initialPatient ?? null);
    const [subview, setSubview] = useState<SubView>('odontograma');
    const [pdfError, setPdfError] = useState('');

    // Diálogo de orçamento retroativo (migração da solução antiga): passo 1
    // pergunta se é retroativo, passo 2 pede a data original e, por item, se
    // já foi realizado e o preço na época — ver handleGenerateOrcamento.
    const [retroactiveStep, setRetroactiveStep] = useState<'ask' | 'form' | null>(null);
    const [retroactivePlan, setRetroactivePlan] = useState<TreatmentPlan | null>(null);
    const [retroactiveDate, setRetroactiveDate] = useState('');
    const [retroactiveItems, setRetroactiveItems] = useState<RetroactiveFormItem[]>([]);
    const [retroactiveSaving, setRetroactiveSaving] = useState(false);
    const [retroactiveError, setRetroactiveError] = useState('');

    // Diálogo de atestado: passo 'confirm' só aparece quando há agendamento
    // do paciente hoje (pergunta se usa o horário dele); passo 'form' pede
    // (ou deixa editar) o horário manualmente — cobre tanto o caso de
    // encaixe (sem agendamento) quanto a edição de um horário existente.
    const [certStep, setCertStep] = useState<'confirm' | 'form' | null>(null);
    const [certDate, setCertDate] = useState('');
    const [certStart, setCertStart] = useState('');
    const [certEnd, setCertEnd] = useState('');
    const [certSaving, setCertSaving] = useState(false);
    const [certError, setCertError] = useState('');

    // Diálogo de receituário: um dos 4 modelos fixos de antibiótico (vira
    // receituário controlado) ou orientações em texto livre (receituário
    // simples) — ver internal/prescriptions no backend.
    const [prescStep, setPrescStep] = useState<'form' | null>(null);
    const [prescKind, setPrescKind] = useState<PrescriptionKind>('antibiotico');
    const [prescModelKey, setPrescModelKey] = useState(antibioticModels[0].key);
    const [prescFreeContent, setPrescFreeContent] = useState('');
    const [prescSaving, setPrescSaving] = useState(false);
    const [prescError, setPrescError] = useState('');

    useEffect(() => {
        setRetroactiveStep(null);
        setRetroactivePlan(null);
        setCertStep(null);
        setPrescStep(null);
    }, [patient?.id]);

    async function handleOpenPdf(kind: 'prontuario' | 'orcamento' | 'fatura') {
        if (!patient) return;
        setPdfError('');
        const path = `/api/patients/${patient.id}/${kind === 'prontuario' ? 'prontuario-pdf' : kind === 'orcamento' ? 'orcamento-pdf' : 'fatura-pdf'}/open`;
        try {
            const result = await apiRequest<{url?: string; opened?: boolean}>(path, {method: 'POST'});
            // Quando o backend já abriu o navegador nativo (janela desktop),
            // não há mais nada a fazer aqui — ver respondPDFLink no backend.
            if (result.url) {
                openInBrowser(result.url);
            }
        } catch (err) {
            setPdfError(String((err as Error).message ?? err));
        }
    }

    // Encontra o plano de tratamento em aberto do paciente (o mesmo que
    // Treatments.EnsureOpenPlan usa no backend: o mais recente que não está
    // concluído) — é nele que a marcação retroativa é aplicada.
    function findOpenPlan(plans: TreatmentPlan[]): TreatmentPlan | null {
        return plans.find((p) => p.status !== 'concluido') ?? null;
    }

    async function handleGenerateOrcamento() {
        if (!patient) return;
        setPdfError('');
        setRetroactiveError('');
        setRetroactiveStep('ask');
    }

    function handleNotRetroactive() {
        setRetroactiveStep(null);
        handleOpenPdf('orcamento');
    }

    async function handleIsRetroactive() {
        if (!patient) return;
        setRetroactiveError('');
        try {
            const plans = await treatmentsApi.listPlans(patient.id);
            const openPlan = findOpenPlan(plans);
            if (!openPlan || openPlan.items.length === 0) {
                setRetroactiveError('Não há procedimentos no plano em aberto deste paciente para marcar como retroativos.');
                return;
            }
            setRetroactivePlan(openPlan);
            setRetroactiveDate(openPlan.retroactiveDate || '');
            setRetroactiveItems(openPlan.items.map((item) => ({
                id: item.id,
                description: item.description,
                done: item.status === 'concluido',
                cost: item.estimatedCost,
            })));
            setRetroactiveStep('form');
        } catch (err) {
            setRetroactiveError(String((err as Error).message ?? err));
        }
    }

    function updateRetroactiveItem(id: string, changes: Partial<RetroactiveFormItem>) {
        setRetroactiveItems((items) => items.map((item) => (item.id === id ? {...item, ...changes} : item)));
    }

    async function handleConfirmRetroactive(e: React.FormEvent) {
        e.preventDefault();
        if (!retroactivePlan || !retroactiveDate) return;
        setRetroactiveSaving(true);
        setRetroactiveError('');
        try {
            await treatmentsApi.applyRetroactive(
                retroactivePlan.id,
                retroactiveDate,
                retroactiveItems.map((item) => ({id: item.id, done: item.done, cost: item.cost})),
            );
            setRetroactiveStep(null);
            setRetroactivePlan(null);
            await handleOpenPdf('orcamento');
        } catch (err) {
            setRetroactiveError(String((err as Error).message ?? err));
        } finally {
            setRetroactiveSaving(false);
        }
    }

    function closeRetroactiveDialog() {
        setRetroactiveStep(null);
        setRetroactivePlan(null);
        setRetroactiveError('');
    }

    // Ao abrir o diálogo de atestado, busca os agendamentos de hoje do
    // paciente — se houver algum, pergunta se usa aquele horário; senão,
    // já cai direto no formulário de horário manual (caso de encaixe).
    async function handleOpenAtestado() {
        if (!patient) return;
        setPdfError('');
        setCertError('');
        const today = toDateOnly(new Date());
        setCertDate(today);
        try {
            const appts = await appointmentsApi.list(`${today}T00:00:00`, `${today}T23:59:59`);
            const todaysAppt = appts.find((a) => a.patientId === patient.id);
            if (todaysAppt) {
                setCertStart(formatTime(todaysAppt.startAt));
                setCertEnd(formatTime(todaysAppt.endAt));
                setCertStep('confirm');
            } else {
                setCertStart('');
                setCertEnd('');
                setCertStep('form');
            }
        } catch (err) {
            setCertError(String((err as Error).message ?? err));
            setCertStart('');
            setCertEnd('');
            setCertStep('form');
        }
    }

    function closeCertDialog() {
        setCertStep(null);
        setCertError('');
    }

    async function handleSubmitCertificate(e?: React.FormEvent) {
        e?.preventDefault();
        if (!patient) return;
        setCertSaving(true);
        setCertError('');
        try {
            const cert = await certificatesApi.create(patient.id, {date: certDate, startAt: certStart, endAt: certEnd});
            setCertStep(null);
            const result = await certificatesApi.openPdf(cert.id);
            if (result.url) openInBrowser(result.url);
        } catch (err) {
            setCertError(String((err as Error).message ?? err));
        } finally {
            setCertSaving(false);
        }
    }

    function handleOpenReceituario() {
        if (!patient) return;
        setPdfError('');
        setPrescError('');
        setPrescKind('antibiotico');
        setPrescModelKey(antibioticModels[0].key);
        setPrescFreeContent('');
        setPrescStep('form');
    }

    function closePrescDialog() {
        setPrescStep(null);
        setPrescError('');
    }

    async function handleSubmitPrescription(e: React.FormEvent) {
        e.preventDefault();
        if (!patient) return;
        setPrescSaving(true);
        setPrescError('');
        try {
            const presc = await prescriptionsApi.create(patient.id, {
                kind: prescKind,
                modelKey: prescKind === 'antibiotico' ? prescModelKey : undefined,
                freeContent: prescKind === 'orientacao' ? prescFreeContent : undefined,
            });
            setPrescStep(null);
            const result = await prescriptionsApi.openPdf(presc.id);
            if (result.url) openInBrowser(result.url);
        } catch (err) {
            setPrescError(String((err as Error).message ?? err));
        } finally {
            setPrescSaving(false);
        }
    }

    if (!patient) {
        return (
            <div className="prontuario-page">
                <h2>Selecione um paciente</h2>
                <div className="prontuario-picker">
                    <PatientPicker value={null} onChange={(p) => p && setPatient(p)} />
                </div>
            </div>
        );
    }

    return (
        <div className="prontuario-page">
            <div className="prontuario-header">
                <h2>{patient.name}</h2>
                <div className="prontuario-header-actions">
                    <button className="prontuario-pdf-btn" onClick={() => handleOpenPdf('prontuario')}>
                        Gerar PDF
                    </button>
                    <button className="prontuario-pdf-btn prontuario-orcamento-btn" onClick={handleGenerateOrcamento}>
                        Gerar Orçamento
                    </button>
                    <button className="prontuario-pdf-btn prontuario-fatura-btn" onClick={() => handleOpenPdf('fatura')}>
                        Gerar Fatura
                    </button>
                    <button className="prontuario-pdf-btn prontuario-atestado-btn" onClick={handleOpenAtestado}>
                        Atestado
                    </button>
                    <button className="prontuario-pdf-btn prontuario-receituario-btn" onClick={handleOpenReceituario}>
                        Receituário
                    </button>
                    <button onClick={() => {setPatient(null); setSubview('odontograma');}}>
                        Trocar paciente
                    </button>
                </div>
            </div>

            {pdfError && <p className="patients-error">{pdfError}</p>}

            <div className="prontuario-subnav">
                {subviews.map((s) => (
                    <button
                        key={s.id}
                        className={subview === s.id ? 'prontuario-subnav-btn active' : 'prontuario-subnav-btn'}
                        onClick={() => setSubview(s.id)}
                    >
                        {s.label}
                    </button>
                ))}
            </div>

            {subview === 'resumo' && <ProntuarioResumo patient={patient} />}
            {subview === 'odontograma' && <ProntuarioOdontograma patient={patient} />}
            {subview === 'ortodontia' && <ProntuarioOrtodontia patient={patient} />}
            {subview === 'documentos' && <ProntuarioDocumentos patient={patient} />}
            {subview === 'contratos' && <ProntuarioContratos patient={patient} />}

            {retroactiveStep === 'ask' && (
                <div className="patient-modal-backdrop" onClick={closeRetroactiveDialog}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Orçamento retroativo?</h2>
                        <p className="configuracoes-hint">
                            Marque como retroativo apenas se este orçamento estiver sendo migrado da solução
                            antiga. Isso permitirá informar a data original, quais procedimentos já foram
                            realizados e o preço de cada um na época.
                        </p>
                        {retroactiveError && <p className="patients-error">{retroactiveError}</p>}
                        <div className="patient-form-actions">
                            <button type="button" onClick={closeRetroactiveDialog}>Cancelar</button>
                            <button type="button" onClick={handleNotRetroactive}>Não, é um orçamento novo</button>
                            <button type="button" className="btn-primary" onClick={handleIsRetroactive}>
                                Sim, é retroativo
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {retroactiveStep === 'form' && retroactivePlan && (
                <div className="patient-modal-backdrop" onClick={closeRetroactiveDialog}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Dados do orçamento retroativo</h2>
                        <p className="configuracoes-hint">
                            Informe a data em que o orçamento foi originalmente feito e, para cada
                            procedimento, se ele já foi realizado e qual era o preço cobrado na época.
                        </p>
                        <form onSubmit={handleConfirmRetroactive} className="patient-form">
                            <label>
                                Data do orçamento original
                                <input
                                    type="date"
                                    required
                                    value={retroactiveDate}
                                    onChange={(e) => setRetroactiveDate(e.target.value)}
                                />
                            </label>

                            {retroactiveItems.map((item) => (
                                <div key={item.id} className="prontuario-retroactive-item">
                                    <label className="configuracoes-checkbox">
                                        <input
                                            type="checkbox"
                                            checked={item.done}
                                            onChange={(e) => updateRetroactiveItem(item.id, {done: e.target.checked})}
                                        />
                                        {item.description} — já realizado
                                    </label>
                                    <input
                                        type="number" step="0.01" min="0" placeholder="Preço na época (R$)"
                                        value={item.cost / 100}
                                        onChange={(e) => updateRetroactiveItem(item.id, {cost: Math.round(Number(e.target.value) * 100)})}
                                    />
                                </div>
                            ))}

                            {retroactiveError && <p className="patients-error">{retroactiveError}</p>}

                            <div className="patient-form-actions">
                                <button type="button" onClick={closeRetroactiveDialog}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={retroactiveSaving}>
                                    Confirmar e gerar orçamento
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {certStep === 'confirm' && (
                <div className="patient-modal-backdrop" onClick={closeCertDialog}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Horário do atestado</h2>
                        <p className="configuracoes-hint">
                            Encontramos um agendamento hoje das {certStart} às {certEnd} para este paciente. Usar
                            esse horário no atestado?
                        </p>
                        {certError && <p className="patients-error">{certError}</p>}
                        <div className="patient-form-actions">
                            <button type="button" onClick={closeCertDialog}>Cancelar</button>
                            <button type="button" onClick={() => setCertStep('form')}>Editar horário</button>
                            <button type="button" className="btn-primary" disabled={certSaving} onClick={() => handleSubmitCertificate()}>
                                Usar esse horário
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {certStep === 'form' && (
                <div className="patient-modal-backdrop" onClick={closeCertDialog}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Horário do atestado</h2>
                        <p className="configuracoes-hint">
                            Informe o horário de início e fim do atendimento de hoje ({formatDateOnlyBR(certDate)}).
                        </p>
                        <form onSubmit={handleSubmitCertificate} className="patient-form">
                            <div className="patient-form-row">
                                <label>
                                    Início
                                    <input
                                        type="time" required autoFocus
                                        value={certStart}
                                        onChange={(e) => setCertStart(e.target.value)}
                                    />
                                </label>
                                <label>
                                    Fim
                                    <input
                                        type="time" required
                                        value={certEnd}
                                        onChange={(e) => setCertEnd(e.target.value)}
                                    />
                                </label>
                            </div>
                            {certError && <p className="patients-error">{certError}</p>}
                            <div className="patient-form-actions">
                                <button type="button" onClick={closeCertDialog}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={certSaving}>
                                    Gerar atestado
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {prescStep === 'form' && (
                <div className="patient-modal-backdrop" onClick={closePrescDialog}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Gerar receituário</h2>
                        <form onSubmit={handleSubmitPrescription} className="patient-form">
                            <label>
                                Modelo
                                <select
                                    value={prescKind === 'orientacao' ? 'orientacao' : prescModelKey}
                                    onChange={(e) => {
                                        if (e.target.value === 'orientacao') {
                                            setPrescKind('orientacao');
                                        } else {
                                            setPrescKind('antibiotico');
                                            setPrescModelKey(e.target.value);
                                        }
                                    }}
                                >
                                    {antibioticModels.map((m) => (
                                        <option key={m.key} value={m.key}>{m.label}</option>
                                    ))}
                                    <option value="orientacao">Orientações (texto livre)</option>
                                </select>
                            </label>

                            {prescKind === 'orientacao' && (
                                <label>
                                    Texto da orientação
                                    <textarea
                                        rows={6} required
                                        value={prescFreeContent}
                                        onChange={(e) => setPrescFreeContent(e.target.value)}
                                    />
                                </label>
                            )}

                            {prescKind === 'antibiotico' && (
                                <p className="configuracoes-hint">
                                    Receituário de controle especial, em duas vias, impresso em paisagem.
                                </p>
                            )}

                            {prescError && <p className="patients-error">{prescError}</p>}
                            <div className="patient-form-actions">
                                <button type="button" onClick={closePrescDialog}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={prescSaving}>
                                    Gerar receituário
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}

export default Prontuario;
