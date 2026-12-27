import {useEffect, useState} from 'react';
import './App.css';
import Login from './Login';
import Patients from './Patients';
import Agenda from './Agenda';
import Prontuario from './Prontuario';
import Financeiro from './Financeiro';
import Recall from './Recall';
import Relatorios from './Relatorios';
import Configuracoes from './Configuracoes';
import Usuarios from './Usuarios';
import Estoque from './Estoque';
import Mensagens from './Mensagens';
import DocumentosRemotosDialog from './DocumentosRemotosDialog';
import {api, apiRequest, openInBrowser, NetworkInfo} from './lib/api';
import {whatsappApi} from './lib/whatsapp';
import {updateApi} from './lib/update';
import logo from './assets/images/logo.png';

type View = 'pacientes' | 'agenda' | 'prontuario' | 'financeiro' | 'recall'
    | 'relatorios' | 'configuracoes' | 'usuarios' | 'estoque' | 'mensagens';

const modules: {id: View; label: string; ready: boolean}[] = [
    {id: 'pacientes', label: 'Pacientes', ready: true},
    {id: 'agenda', label: 'Agenda', ready: true},
    {id: 'prontuario', label: 'Prontuário', ready: true},
    {id: 'mensagens', label: 'Mensagens', ready: true},
    {id: 'financeiro', label: 'Financeiro', ready: true},
    {id: 'recall', label: 'Recall', ready: true},
    {id: 'estoque', label: 'Estoque', ready: true},
    {id: 'relatorios', label: 'Relatórios', ready: true},
    {id: 'configuracoes', label: 'Configurações', ready: true},
    {id: 'usuarios', label: 'Usuários', ready: true},
];

function App() {
    const [username, setUsername] = useState<string | null>(null);
    const [view, setView] = useState<View>('pacientes');
    const [networkInfo, setNetworkInfo] = useState<NetworkInfo | null>(null);
    const [prontuarioPatient, setProntuarioPatient] = useState<{id: string; name: string} | null>(null);
    const [unreadCount, setUnreadCount] = useState(0);
    const [backupError, setBackupError] = useState('');
    const [updateReadyMessage, setUpdateReadyMessage] = useState('');

    function handleViewPatient(patient: {id: string; name: string}) {
        setProntuarioPatient(patient);
        setView('prontuario');
    }

    useEffect(() => {
        if (!username) return;
        api.networkInfo().then(setNetworkInfo).catch(() => {});
    }, [username]);

    useEffect(() => {
        if (!username) return;
        function poll() {
            whatsappApi.unreadCount().then((r) => setUnreadCount(r.unread)).catch(() => {});
        }
        poll();
        const interval = setInterval(poll, 15000);
        return () => clearInterval(interval);
    }, [username]);

    useEffect(() => {
        if (!username) return;
        function pollUpdate() {
            updateApi.status()
                .then((st) => setUpdateReadyMessage(st.state === 'pronta_reiniciar' ? (st.message ?? 'Versão nova instalada. Feche e abra o OdontoArch para usar.') : ''))
                .catch(() => {});
        }
        pollUpdate();
        const interval = setInterval(pollUpdate, 60000);
        return () => clearInterval(interval);
    }, [username]);

    if (!username) {
        return <Login onAuthenticated={setUsername} />;
    }

    function handleLogout() {
        api.logout().finally(() => setUsername(null));
    }

    // A janela desktop (WebKitGTK) não trata downloads disparados por
    // navegação dentro da própria janela — um <a href> comum pra rota
    // autenticada simplesmente não faz nada visível. Por isso o backup usa
    // o mesmo padrão dos botões de PDF: pede um link de uso único e abre no
    // navegador padrão do sistema, que sabe lidar com o download de verdade
    // (cai na pasta de downloads configurada nesse navegador).
    async function handleBackupClick() {
        setBackupError('');
        try {
            const result = await apiRequest<{url?: string; opened?: boolean}>('/api/backup/open', {method: 'POST'});
            if (result.url) {
                openInBrowser(result.url);
            }
        } catch (err) {
            setBackupError(String((err as Error).message ?? err));
        }
    }

    return (
        <div id="App">
            <header className="app-header">
                <h1><img src={logo} alt="" className="app-logo" />OdontoArch</h1>
                <nav className="app-nav">
                    {modules.map((m) => (
                        <button
                            key={m.id}
                            className={view === m.id ? 'nav-btn active' : 'nav-btn'}
                            onClick={() => setView(m.id)}
                            disabled={!m.ready}
                            title={m.ready ? undefined : 'Em construção'}
                        >
                            {m.label}
                            {m.id === 'mensagens' && unreadCount > 0 && (
                                <span className="nav-unread-badge">{unreadCount}</span>
                            )}
                        </button>
                    ))}
                </nav>
                <div className="app-header-user">
                    <span>{username}</span>
                    <button onClick={handleBackupClick} className="backup-btn">Backup</button>
                    <button onClick={handleLogout} className="logout-btn">Sair</button>
                </div>
            </header>
            {backupError && <p className="app-header-error">{backupError}</p>}
            {updateReadyMessage && <p className="update-banner">{updateReadyMessage}</p>}
            <DocumentosRemotosDialog />

            <main>
                {view === 'pacientes' && <Patients onViewPatient={handleViewPatient} />}
                {view === 'agenda' && <Agenda />}
                {view === 'prontuario' && <Prontuario initialPatient={prontuarioPatient} />}
                {view === 'financeiro' && <Financeiro />}
                {view === 'recall' && <Recall />}
                {view === 'estoque' && <Estoque />}
                {view === 'mensagens' && <Mensagens />}
                {view === 'relatorios' && <Relatorios />}
                {view === 'configuracoes' && <Configuracoes />}
                {view === 'usuarios' && <Usuarios currentUsername={username} />}
            </main>

            {networkInfo && networkInfo.ips.length > 0 && (
                <footer className="app-footer">
                    Acesso pela rede local: {networkInfo.ips.map((ip) => `http://${ip}:${networkInfo.port}`).join(' ou ')}
                </footer>
            )}
        </div>
    )
}

export default App
