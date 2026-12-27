import {useEffect, useState} from 'react';
import {remoteDocsApi, RemoteDocsState, ConfirmResult} from './lib/remoteDocs';
import './DocumentosRemotosDialog.css';

// Diálogo que aparece depois do login quando chegaram documentos da página
// de upload remoto. Mostra o que foi baixado (já conferido pelo hash) e
// pede confirmação para apagar a cópia do servidor. "Agora não" mantém tudo
// no servidor e pergunta de novo na próxima vez que o app abrir.
function DocumentosRemotosDialog() {
    const [state, setState] = useState<RemoteDocsState | null>(null);
    const [dismissed, setDismissed] = useState(false);
    const [selected, setSelected] = useState<Set<string>>(new Set());
    const [working, setWorking] = useState(false);
    const [results, setResults] = useState<ConfirmResult[] | null>(null);
    const [error, setError] = useState('');

    function load() {
        remoteDocsApi.state()
            .then((st) => {
                setState(st);
                setSelected(new Set(st.pending.map((p) => p.remoteId)));
            })
            .catch(() => {});
    }

    useEffect(() => {
        // A sincronização do boot roda em segundo plano no backend; confere
        // algumas vezes no primeiro minuto até ela terminar.
        load();
        const timers = [5000, 15000, 30000, 60000].map((ms) => setTimeout(load, ms));
        function onUpdated() {
            setDismissed(false);
            setResults(null);
            load();
        }
        window.addEventListener('odontoarch:remote-docs-updated', onUpdated);
        return () => {
            timers.forEach(clearTimeout);
            window.removeEventListener('odontoarch:remote-docs-updated', onUpdated);
        };
    }, []);

    if (dismissed || !state) return null;
    if (state.pending.length === 0 && state.unmatched.length === 0 && !results) return null;

    function toggle(id: string) {
        const next = new Set(selected);
        if (next.has(id)) next.delete(id); else next.add(id);
        setSelected(next);
    }

    function handleConfirm() {
        setWorking(true);
        setError('');
        remoteDocsApi.confirm([...selected])
            .then((r) => {
                setResults(r);
                load();
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setWorking(false));
    }

    return (
        <div className="patient-modal-backdrop">
            <div className="patient-modal remote-docs-modal" onClick={(e) => e.stopPropagation()}>
                <h2>Documentos recebidos da radiologia</h2>

                {results && (
                    <div className="remote-docs-results">
                        <p className="configuracoes-success">
                            {results.filter((r) => r.deleted).length} documento(s) apagado(s) do servidor.
                        </p>
                        {results.filter((r) => !r.deleted).map((r) => (
                            <p key={r.remoteId} className="patients-error">Não apagado: {r.error}</p>
                        ))}
                    </div>
                )}

                {state.pending.length > 0 && (
                    <>
                        <p>
                            Estes arquivos já estão no prontuário e a cópia local foi conferida (o hash é igual ao do
                            servidor). Marque os que podem ser apagados do servidor:
                        </p>
                        <ul className="remote-docs-list">
                            {state.pending.map((p) => (
                                <li key={p.remoteId}>
                                    <label>
                                        <input
                                            type="checkbox"
                                            checked={selected.has(p.remoteId)}
                                            onChange={() => toggle(p.remoteId)}
                                        />
                                        <span className="remote-docs-patient">{p.patientName}</span>
                                        <span className="remote-docs-file">{p.originalName}</span>
                                        <span className="remote-docs-ok">íntegro</span>
                                    </label>
                                </li>
                            ))}
                        </ul>
                    </>
                )}

                {state.unmatched.length > 0 && (
                    <>
                        <p>Estes ficaram no servidor porque não encontrei o paciente:</p>
                        <ul className="remote-docs-list">
                            {state.unmatched.map((u) => (
                                <li key={u.remoteId}>
                                    <span className="remote-docs-patient">{u.patientName} ({u.birthDate.split('-').reverse().join('/')})</span>
                                    <span className="remote-docs-file">{u.originalName}</span>
                                    <span className="remote-docs-reason">{u.reason}</span>
                                </li>
                            ))}
                        </ul>
                        <p className="configuracoes-hint">
                            Confira o nome e a data de nascimento no cadastro. Depois de corrigir, use "Sincronizar agora"
                            em Configurações.
                        </p>
                    </>
                )}

                {error && <p className="patients-error">{error}</p>}

                <div className="patient-form-actions">
                    <button type="button" onClick={() => setDismissed(true)} disabled={working}>
                        {state.pending.length > 0 ? 'Agora não' : 'Fechar'}
                    </button>
                    {state.pending.length > 0 && (
                        <button type="button" className="btn-primary" onClick={handleConfirm} disabled={working || selected.size === 0}>
                            {working ? 'Apagando...' : `Apagar ${selected.size} do servidor`}
                        </button>
                    )}
                </div>
            </div>
        </div>
    );
}

export default DocumentosRemotosDialog;
