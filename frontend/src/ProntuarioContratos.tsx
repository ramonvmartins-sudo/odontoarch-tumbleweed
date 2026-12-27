import {useEffect, useState} from 'react';
import {documentTemplatesApi, DocumentTemplate, contractsApi, ContractInstance} from './lib/contracts';
import {openInBrowser} from './lib/api';
import {formatDateOnlyBR} from './lib/dateUtils';

interface ProntuarioContratosProps {
    patient: {id: string; name: string};
}

function ProntuarioContratos({patient}: ProntuarioContratosProps) {
    const [templates, setTemplates] = useState<DocumentTemplate[]>([]);
    const [contracts, setContracts] = useState<ContractInstance[]>([]);
    const [loading, setLoading] = useState(false);
    const [generatingId, setGeneratingId] = useState<string | null>(null);
    const [error, setError] = useState('');

    function load(patientId: string) {
        setLoading(true);
        Promise.all([documentTemplatesApi.list(), contractsApi.list(patientId)])
            .then(([t, c]) => {
                setTemplates(t);
                setContracts(c);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(() => {
        load(patient.id);
    }, [patient.id]);

    function handleGenerate(template: DocumentTemplate) {
        setGeneratingId(template.id);
        setError('');
        contractsApi.create(patient.id, template.id)
            .then(() => load(patient.id))
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setGeneratingId(null));
    }

    function handleOpenPdf(contract: ContractInstance) {
        setError('');
        contractsApi.openPdf(contract.id)
            .then((result) => {
                if (result.url) openInBrowser(result.url);
            })
            .catch((err) => setError(String(err.message ?? err)));
    }

    return (
        <div className="contratos-page">
            {error && <p className="patients-error">{error}</p>}

            <section className="resumo-section">
                <h3>Gerar novo contrato/termo</h3>
                {templates.length === 0 ? (
                    <p className="tooth-panel-hint">
                        Nenhum modelo cadastrado ainda — cadastre modelos de contrato/termo em Configurações.
                    </p>
                ) : (
                    <ul className="resumo-list">
                        {templates.map((t) => (
                            <li key={t.id}>
                                {t.title}
                                <button
                                    className="btn-primary"
                                    disabled={generatingId === t.id}
                                    onClick={() => handleGenerate(t)}
                                    style={{marginLeft: '0.75rem'}}
                                >
                                    {generatingId === t.id ? 'Gerando...' : 'Gerar'}
                                </button>
                            </li>
                        ))}
                    </ul>
                )}
            </section>

            <section className="resumo-section">
                <h3>Contratos e termos gerados</h3>
                {loading ? <p>Carregando...</p> : contracts.length === 0 ? (
                    <p>Nenhum contrato ou termo gerado ainda para este paciente.</p>
                ) : (
                    <table className="patients-table">
                        <thead>
                            <tr>
                                <th>Título</th>
                                <th>Gerado em</th>
                                <th>Por</th>
                                <th></th>
                            </tr>
                        </thead>
                        <tbody>
                            {contracts.map((c) => (
                                <tr key={c.id}>
                                    <td>{c.title}</td>
                                    <td>{formatDateOnlyBR(c.createdAt.slice(0, 10))}</td>
                                    <td>{c.createdByName || '—'}</td>
                                    <td className="patients-actions">
                                        <button onClick={() => handleOpenPdf(c)}>Ver PDF</button>
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                )}
            </section>
        </div>
    );
}

export default ProntuarioContratos;
