import {useEffect, useState} from 'react';
import {remoteDocsApi, RemoteDocsSettings, RemoteDocsState} from './lib/remoteDocs';

// Seção de Configurações: endereço e chave da página de upload remoto onde a
// clínica de radiologia envia documentos (ver internal/remotedocs e
// servidor-upload/).
function UploadRemotoConfig() {
    const [settings, setSettings] = useState<RemoteDocsSettings | null>(null);
    const [url, setUrl] = useState('');
    const [token, setToken] = useState('');
    const [saving, setSaving] = useState(false);
    const [syncing, setSyncing] = useState(false);
    const [error, setError] = useState('');
    const [message, setMessage] = useState('');
    const [state, setState] = useState<RemoteDocsState | null>(null);

    useEffect(() => {
        remoteDocsApi.getSettings()
            .then((s) => {
                setSettings(s);
                setUrl(s.url);
            })
            .catch((err) => setError(String(err.message ?? err)));
        remoteDocsApi.state().then(setState).catch(() => {});
    }, []);

    function handleSave(e: React.FormEvent) {
        e.preventDefault();
        setSaving(true);
        setError('');
        setMessage('');
        remoteDocsApi.updateSettings({url, token})
            .then((s) => {
                setSettings(s);
                setToken('');
                setMessage('Salvo.');
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    function handleSync() {
        setSyncing(true);
        setError('');
        setMessage('');
        remoteDocsApi.sync()
            .then((st) => {
                setState(st);
                if (st.lastError) {
                    setError(st.lastError);
                } else {
                    setMessage(`Sincronizado: ${st.pending.length} aguardando confirmação, ${st.unmatched.length} sem paciente correspondente.`);
                    window.dispatchEvent(new Event('odontoarch:remote-docs-updated'));
                }
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSyncing(false));
    }

    if (!settings) {
        return error ? <p className="patients-error">{error}</p> : null;
    }

    return (
        <>
            <h2>Upload remoto de documentos</h2>
            <p className="configuracoes-hint">
                Endereço da página onde a clínica de radiologia envia exames. Ao abrir, o OdontoArch baixa o que chegou
                e coloca no prontuário do paciente com o mesmo nome e data de nascimento. A cópia do servidor só é
                apagada depois que você confirma.
            </p>
            <form onSubmit={handleSave} className="patient-form configuracoes-form">
                <label>
                    Endereço da página
                    <input
                        type="text" placeholder="https://exemplo.com:8443"
                        value={url}
                        onChange={(e) => setUrl(e.target.value)}
                    />
                </label>
                <label>
                    Chave de acesso do OdontoArch {settings.hasToken && '(deixe em branco para manter a atual)'}
                    <input
                        type="password" autoComplete="off"
                        value={token}
                        onChange={(e) => setToken(e.target.value)}
                    />
                </label>
                {state?.lastSync && (
                    <p className="configuracoes-hint">Última sincronização: {new Date(state.lastSync).toLocaleString('pt-BR')}</p>
                )}
                {error && <p className="patients-error">{error}</p>}
                {message && <p className="configuracoes-success">{message}</p>}
                <div className="patient-form-actions">
                    {settings.url && settings.hasToken && (
                        <button type="button" onClick={handleSync} disabled={syncing}>
                            {syncing ? 'Sincronizando...' : 'Sincronizar agora'}
                        </button>
                    )}
                    <button type="submit" className="btn-primary" disabled={saving}>
                        {saving ? 'Salvando...' : 'Salvar'}
                    </button>
                </div>
            </form>
        </>
    );
}

export default UploadRemotoConfig;
