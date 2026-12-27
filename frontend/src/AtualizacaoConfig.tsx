import {useEffect, useState} from 'react';
import {updateApi, UpdateStatus, updateStateLabels} from './lib/update';

// Seção de Configurações: versão em uso, atualização automática pelo GitHub
// (ver internal/updater) e onde fica a pasta de logs para troubleshooting.
function AtualizacaoConfig() {
    const [status, setStatus] = useState<UpdateStatus | null>(null);
    const [error, setError] = useState('');

    function load() {
        updateApi.status().then(setStatus).catch((err) => setError(String(err.message ?? err)));
    }

    useEffect(() => {
        load();
        const interval = setInterval(load, 5000);
        return () => clearInterval(interval);
    }, []);

    function handleCheck() {
        setError('');
        updateApi.check().then(setStatus).catch((err) => setError(String(err.message ?? err)));
    }

    function handleToggle(enabled: boolean) {
        setError('');
        updateApi.setAuto(enabled).then(setStatus).catch((err) => setError(String(err.message ?? err)));
    }

    if (!status) {
        return error ? <p className="patients-error">{error}</p> : null;
    }

    const busy = status.state === 'verificando' || status.state === 'compilando';
    const canCheck = status.state !== 'dev' && status.state !== 'indisponivel' && status.state !== 'pronta_reiniciar';

    return (
        <>
            <h2>Atualizações</h2>
            <p className="configuracoes-hint">
                Ao abrir, o OdontoArch procura uma versão nova no GitHub. Se houver, baixa o código, compila neste
                computador e troca a versão antiga. A versão nova passa a valer quando você fechar e abrir o app.
            </p>
            <div className="patient-form configuracoes-form">
                <p><strong>Versão em uso:</strong> {status.currentVersion}
                    {status.latestVersion && status.latestVersion !== status.currentVersion && (
                        <> · <strong>Última publicada:</strong> {status.latestVersion}</>
                    )}
                </p>
                <p><strong>Situação:</strong> {updateStateLabels[status.state] ?? status.state}</p>
                {status.message && <p className={status.state === 'erro' ? 'patients-error' : 'configuracoes-hint'}>{status.message}</p>}
                {status.lastCheck && (
                    <p className="configuracoes-hint">Última verificação: {new Date(status.lastCheck).toLocaleString('pt-BR')}</p>
                )}
                {status.state !== 'dev' && status.state !== 'indisponivel' && (
                    <label className="configuracoes-checkbox">
                        <input
                            type="checkbox"
                            checked={status.autoEnabled}
                            onChange={(e) => handleToggle(e.target.checked)}
                        />
                        Verificar e instalar atualizações automaticamente ao abrir
                    </label>
                )}
                {status.logDir && (
                    <p className="configuracoes-hint">
                        Pasta de logs (para troubleshooting): <code>{status.logDir}</code>
                    </p>
                )}
                {error && <p className="patients-error">{error}</p>}
                {canCheck && (
                    <div className="patient-form-actions">
                        <button type="button" onClick={handleCheck} disabled={busy}>
                            {busy ? 'Aguarde...' : 'Verificar agora'}
                        </button>
                    </div>
                )}
            </div>
        </>
    );
}

export default AtualizacaoConfig;
