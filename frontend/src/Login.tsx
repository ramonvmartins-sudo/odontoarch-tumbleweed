import {useEffect, useRef, useState} from 'react';
import {api} from './lib/api';
import {restoreBackupBeforeLogin, quitAppBeforeLogin} from './lib/backup';
import logo from './assets/images/logo.png';
import './Login.css';

interface LoginProps {
    onAuthenticated: (username: string) => void;
}

function Login({onAuthenticated}: LoginProps) {
    const [loading, setLoading] = useState(true);
    const [hasUser, setHasUser] = useState(false);
    const [username, setUsername] = useState('');
    const [password, setPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [error, setError] = useState('');
    const [submitting, setSubmitting] = useState(false);

    const [showRestore, setShowRestore] = useState(false);
    const [restoreFile, setRestoreFile] = useState<File | null>(null);
    const [restoreConfirmText, setRestoreConfirmText] = useState('');
    const [restoreProgress, setRestoreProgress] = useState<number | null>(null);
    const [restoring, setRestoring] = useState(false);
    const [restoreError, setRestoreError] = useState('');
    const [restoreStaged, setRestoreStaged] = useState(false);
    const [quitting, setQuitting] = useState(false);
    const restoreFileInputRef = useRef<HTMLInputElement>(null);

    useEffect(() => {
        api.authStatus()
            .then((status) => setHasUser(status.hasUser))
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }, []);

    function handleSetup(e: React.FormEvent) {
        e.preventDefault();
        setError('');
        if (password !== confirmPassword) {
            setError('As senhas não conferem.');
            return;
        }
        setSubmitting(true);
        api.setup(username, password)
            .then((user) => onAuthenticated(user.username))
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSubmitting(false));
    }

    function handleLogin(e: React.FormEvent) {
        e.preventDefault();
        setError('');
        setSubmitting(true);
        api.login(username, password)
            .then((user) => onAuthenticated(user.username))
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSubmitting(false));
    }

    async function handleRestore(e: React.FormEvent) {
        e.preventDefault();
        if (!restoreFile || restoreConfirmText !== 'RESTAURAR') return;
        if (!confirm(
            'Isso vai carregar todos os dados (pacientes, agenda, financeiro, prontuários e documentos) do ' +
            'backup selecionado. Confirma a restauração?',
        )) return;

        setRestoring(true);
        setRestoreError('');
        setRestoreProgress(0);
        try {
            await restoreBackupBeforeLogin(restoreFile, setRestoreProgress);
            setRestoreStaged(true);
        } catch (err) {
            setRestoreError(String((err as Error).message ?? err));
        } finally {
            setRestoring(false);
            setRestoreProgress(null);
        }
    }

    function handleQuitNow() {
        setQuitting(true);
        quitAppBeforeLogin().catch(() => {
            // o app pode encerrar antes da resposta chegar — não é erro de verdade
        });
    }

    if (loading) {
        return <div className="login-screen" />;
    }

    return (
        <div className="login-screen">
            <div className="login-box">
                <img src={logo} alt="OdontoArch" className="login-logo" />
                <h1>OdontoArch</h1>
                {hasUser ? (
                    <form onSubmit={handleLogin}>
                        <p>Entrar</p>
                        <input
                            type="text"
                            autoFocus
                            placeholder="Usuário"
                            autoComplete="username"
                            value={username}
                            onChange={(e) => setUsername(e.target.value)}
                            className="login-input"
                        />
                        <input
                            type="password"
                            placeholder="Senha"
                            autoComplete="current-password"
                            value={password}
                            onChange={(e) => setPassword(e.target.value)}
                            className="login-input"
                        />
                        {error && <p className="login-error">{error}</p>}
                        <button type="submit" className="login-btn" disabled={submitting}>Entrar</button>
                    </form>
                ) : showRestore ? (
                    <div className="login-restore">
                        <p>Restaurar de um backup</p>
                        {!restoreStaged ? (
                            <form onSubmit={handleRestore}>
                                <p className="login-restore-hint">
                                    Carrega os dados (pacientes, agenda, financeiro, prontuários e documentos) de um
                                    arquivo de backup (.zip) em vez de começar do zero — útil ao reinstalar o app
                                    numa máquina nova.
                                </p>
                                <input
                                    type="file" accept=".zip" ref={restoreFileInputRef}
                                    onChange={(e) => setRestoreFile(e.target.files?.[0] ?? null)}
                                    disabled={restoring}
                                    className="login-input"
                                />
                                {restoreFile && (
                                    <input
                                        type="text"
                                        placeholder="Digite RESTAURAR para confirmar"
                                        value={restoreConfirmText}
                                        onChange={(e) => setRestoreConfirmText(e.target.value)}
                                        disabled={restoring}
                                        className="login-input"
                                    />
                                )}
                                {restoreProgress !== null && <p>Enviando... {restoreProgress}%</p>}
                                {restoreError && <p className="login-error">{restoreError}</p>}
                                <button
                                    type="submit" className="login-btn"
                                    disabled={!restoreFile || restoreConfirmText !== 'RESTAURAR' || restoring}
                                >
                                    {restoring ? 'Restaurando...' : 'Restaurar backup'}
                                </button>
                                <button type="button" className="login-link" onClick={() => setShowRestore(false)}>
                                    Voltar
                                </button>
                            </form>
                        ) : (
                            <div>
                                <p className="login-restore-hint">
                                    Backup validado e pronto. Feche o aplicativo e abra novamente para concluir a
                                    restauração — na volta, entre com o usuário e senha que já existiam nesse
                                    backup.
                                </p>
                                <button type="button" className="login-btn" onClick={handleQuitNow} disabled={quitting}>
                                    {quitting ? 'Fechando...' : 'Fechar o aplicativo agora'}
                                </button>
                            </div>
                        )}
                    </div>
                ) : (
                    <form onSubmit={handleSetup}>
                        <p>Primeiro acesso — crie sua conta</p>
                        <input
                            type="text"
                            autoFocus
                            placeholder="Usuário (seu primeiro nome)"
                            autoComplete="username"
                            value={username}
                            onChange={(e) => setUsername(e.target.value)}
                            className="login-input"
                        />
                        <input
                            type="password"
                            placeholder="Senha"
                            autoComplete="new-password"
                            value={password}
                            onChange={(e) => setPassword(e.target.value)}
                            className="login-input"
                        />
                        <input
                            type="password"
                            placeholder="Confirmar senha"
                            autoComplete="new-password"
                            value={confirmPassword}
                            onChange={(e) => setConfirmPassword(e.target.value)}
                            className="login-input"
                        />
                        {error && <p className="login-error">{error}</p>}
                        <button type="submit" className="login-btn" disabled={submitting}>Criar conta</button>
                        <button type="button" className="login-link" onClick={() => setShowRestore(true)}>
                            Já tenho um backup — restaurar em vez de criar conta
                        </button>
                    </form>
                )}
            </div>
        </div>
    );
}

export default Login;
