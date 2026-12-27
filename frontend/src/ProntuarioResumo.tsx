import {useEffect, useState} from 'react';
import {patientsApi, Patient} from './lib/patients';
import {
    chartApi, ChartEntry, toothKey,
    groupHistoryIntoEpisodes, episodeTitle, episodeFinalLabel, episodeEventLabel,
} from './lib/chart';
import {orthoApi, OrthoTreatment, archLabels, orthoStatusLabels} from './lib/ortho';
import {documentsApi, Document, phaseLabels} from './lib/documents';
import {formatDateOnlyBR} from './lib/dateUtils';
import Odontogram from './Odontogram';

function formatDateTimeBR(iso: string): string {
    return new Date(iso).toLocaleString('pt-BR');
}

// Espelha o conteúdo do PDF do prontuário (internal/pdf/prontuario.go), só
// que renderizado direto na tela, sem precisar gerar o arquivo.

interface ProntuarioResumoProps {
    patient: {id: string; name: string};
}

function noop() {}

function insuranceLabel(p: Patient): string {
    if (p.insuranceType === 'convenio') return p.insuranceName || 'Convênio';
    return 'Particular';
}

function ProntuarioResumo({patient}: ProntuarioResumoProps) {
    const [details, setDetails] = useState<Patient | null>(null);
    const [current, setCurrent] = useState<ChartEntry[]>([]);
    const [history, setHistory] = useState<ChartEntry[]>([]);
    const [treatments, setTreatments] = useState<OrthoTreatment[]>([]);
    const [docs, setDocs] = useState<Document[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');

    useEffect(() => {
        setLoading(true);
        setError('');
        Promise.all([
            patientsApi.get(patient.id),
            chartApi.get(patient.id),
            orthoApi.list(patient.id),
            documentsApi.list(patient.id),
        ])
            .then(([p, chartData, ortho, documentsList]) => {
                setDetails(p);
                setCurrent(chartData.current);
                setHistory(chartData.history);
                setTreatments(ortho);
                setDocs(documentsList);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }, [patient.id]);

    if (loading) return <p>Carregando...</p>;
    if (error) return <p className="patients-error">{error}</p>;
    if (!details) return null;

    const currentMap: Record<string, ChartEntry> = {};
    for (const entry of current) {
        currentMap[toothKey(entry.toothNumber, entry.surface)] = entry;
    }

    return (
        <div className="resumo-page">
            <section className="resumo-section">
                <h3>Dados do paciente</h3>
                <dl className="resumo-fields">
                    <dt>Nascimento</dt><dd>{details.birthDate ? formatDateOnlyBR(details.birthDate) : '—'}</dd>
                    <dt>Telefone</dt><dd>{details.phone || '—'}</dd>
                    <dt>CPF</dt><dd>{details.cpf || '—'}</dd>
                    <dt>Convênio</dt><dd>{insuranceLabel(details)}</dd>
                    <dt>Alergias</dt><dd>{details.allergies || '—'}</dd>
                    <dt>Alertas</dt><dd>{details.alerts || '—'}</dd>
                    <dt>Histórico médico</dt><dd>{details.medicalHistory || '—'}</dd>
                    <dt>Observações</dt><dd>{details.notes || '—'}</dd>
                </dl>
            </section>

            <section className="resumo-section">
                <h3>Odontograma atual</h3>
                <Odontogram
                    current={currentMap}
                    selectedTooth={null}
                    selectedSurface={null}
                    onSelectFace={noop}
                />
            </section>

            <section className="resumo-section">
                <h3>Histórico do odontograma</h3>
                {history.length === 0 ? <p>Nenhum registro ainda.</p> : (
                    <div className="history-episodes">
                        {groupHistoryIntoEpisodes(history).map((episode) => (
                            <div key={episode.key} className="history-episode-card">
                                <div className="history-episode-header">
                                    <span>{episodeTitle(episode)}</span>
                                    <span className="history-episode-final">{episodeFinalLabel(episode)}</span>
                                </div>
                                <ul className="history-episode-events">
                                    {episode.events.map((e) => (
                                        <li key={e.id}>
                                            <span className="history-episode-date">{formatDateTimeBR(e.recordedAt)}</span>
                                            {' — '}{episodeEventLabel(episode, e)}
                                            {e.note && ` · ${e.note}`}
                                            <span className="history-episode-author"> · {e.createdByName || '—'}</span>
                                        </li>
                                    ))}
                                </ul>
                            </div>
                        ))}
                    </div>
                )}
            </section>

            <section className="resumo-section">
                <h3>Ortodontia</h3>
                {treatments.length === 0 ? <p>Nenhum tratamento ortodôntico registrado.</p> : (
                    <ul className="resumo-list">
                        {treatments.map((t) => (
                            <li key={t.id}>
                                <strong>{t.applianceType}</strong> — {archLabels[t.arch]} · {orthoStatusLabels[t.status]}
                                {' '}(início {formatDateOnlyBR(t.startDate)}, {t.visits.length} visita(s))
                            </li>
                        ))}
                    </ul>
                )}
            </section>

            <section className="resumo-section">
                <h3>Documentos</h3>
                {docs.length === 0 ? <p>Nenhum documento anexado.</p> : (
                    <ul className="resumo-list">
                        {docs.map((d) => (
                            <li key={d.id}>
                                {d.originalName} — {phaseLabels[d.phase]}
                            </li>
                        ))}
                    </ul>
                )}
            </section>
        </div>
    );
}

export default ProntuarioResumo;
