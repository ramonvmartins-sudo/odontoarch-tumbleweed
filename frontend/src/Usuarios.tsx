import {useEffect, useState} from 'react';
import {usersApi, User, UserProfileInput} from './lib/users';
import './Usuarios.css';

interface UsuariosProps {
    currentUsername: string;
}

const emptyProfile: UserProfileInput = {
    fullName: '', specialty: '', title: '', cro: '', address: '', phone: '', email: '',
};

function Usuarios({currentUsername}: UsuariosProps) {
    const [users, setUsers] = useState<User[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [showForm, setShowForm] = useState(false);
    const [username, setUsername] = useState('');
    const [password, setPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState('');

    const [editingUser, setEditingUser] = useState<User | null>(null);
    const [profile, setProfile] = useState<UserProfileInput>(emptyProfile);
    const [profileSaving, setProfileSaving] = useState(false);
    const [profileError, setProfileError] = useState('');

    function load() {
        setLoading(true);
        usersApi.list()
            .then(setUsers)
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(load, []);

    function handleCreate(e: React.FormEvent) {
        e.preventDefault();
        setFormError('');
        if (password !== confirmPassword) {
            setFormError('As senhas não conferem.');
            return;
        }
        setSaving(true);
        usersApi.create(username, password)
            .then(() => {
                setShowForm(false);
                setUsername('');
                setPassword('');
                setConfirmPassword('');
                load();
            })
            .catch((err) => setFormError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    function handleDelete(user: User) {
        if (!confirm(`Excluir o usuário "${user.username}"?`)) return;
        usersApi.remove(user.id).then(load).catch((err) => setError(String(err.message ?? err)));
    }

    function handleStartEdit(user: User) {
        setProfileError('');
        setEditingUser(user);
        setProfile({
            fullName: user.fullName ?? '',
            specialty: user.specialty ?? '',
            title: user.title ?? '',
            cro: user.cro ?? '',
            address: user.address ?? '',
            phone: user.phone ?? '',
            email: user.email ?? '',
        });
    }

    function handleSaveProfile(e: React.FormEvent) {
        e.preventDefault();
        if (!editingUser) return;
        setProfileSaving(true);
        setProfileError('');
        usersApi.updateProfile(editingUser.id, profile)
            .then(() => {
                setEditingUser(null);
                load();
            })
            .catch((err) => setProfileError(String(err.message ?? err)))
            .finally(() => setProfileSaving(false));
    }

    return (
        <div className="usuarios-page">
            <div className="prontuario-header">
                <h2>Usuários</h2>
                <button className="btn-primary" onClick={() => setShowForm(true)}>+ Novo usuário</button>
            </div>

            {error && <p className="patients-error">{error}</p>}
            {loading ? <p>Carregando...</p> : (
                <table className="patients-table">
                    <thead>
                        <tr>
                            <th>Usuário</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        {users.map((u) => (
                            <tr key={u.id}>
                                <td>{u.username}{u.username === currentUsername && ' (você)'}</td>
                                <td className="patients-actions">
                                    <button onClick={() => handleStartEdit(u)}>Editar</button>
                                    <button
                                        className="btn-danger"
                                        disabled={u.username === currentUsername || users.length <= 1}
                                        onClick={() => handleDelete(u)}
                                    >
                                        Excluir
                                    </button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}

            {showForm && (
                <div className="patient-modal-backdrop" onClick={() => setShowForm(false)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Novo usuário</h2>
                        <form onSubmit={handleCreate} className="patient-form">
                            <label>
                                Usuário
                                <input type="text" autoFocus value={username} onChange={(e) => setUsername(e.target.value)} />
                            </label>
                            <label>
                                Senha
                                <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} />
                            </label>
                            <label>
                                Confirmar senha
                                <input
                                    type="password"
                                    value={confirmPassword}
                                    onChange={(e) => setConfirmPassword(e.target.value)}
                                />
                            </label>
                            {formError && <p className="patients-error">{formError}</p>}
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setShowForm(false)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={saving}>
                                    {saving ? 'Salvando...' : 'Criar'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {editingUser && (
                <div className="patient-modal-backdrop" onClick={() => setEditingUser(null)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Editar dados de {editingUser.username}</h2>
                        <p className="configuracoes-hint">
                            Esses dados compõem o cabeçalho do receituário e do atestado do profissional.
                        </p>
                        <form onSubmit={handleSaveProfile} className="patient-form">
                            <label>
                                Nome completo
                                <input
                                    type="text" autoFocus
                                    value={profile.fullName}
                                    onChange={(e) => setProfile({...profile, fullName: e.target.value})}
                                />
                            </label>
                            <label>
                                Especialidade
                                <input
                                    type="text"
                                    value={profile.specialty}
                                    onChange={(e) => setProfile({...profile, specialty: e.target.value})}
                                />
                            </label>
                            <label>
                                Título
                                <input
                                    type="text" placeholder="Ex: Especialista em Ortodontia"
                                    value={profile.title}
                                    onChange={(e) => setProfile({...profile, title: e.target.value})}
                                />
                            </label>
                            <label>
                                CRO
                                <input
                                    type="text" placeholder="Ex: CRO-SP 12345"
                                    value={profile.cro}
                                    onChange={(e) => setProfile({...profile, cro: e.target.value})}
                                />
                            </label>
                            <label>
                                Endereço
                                <input
                                    type="text"
                                    value={profile.address}
                                    onChange={(e) => setProfile({...profile, address: e.target.value})}
                                />
                            </label>
                            <label>
                                Telefone de contato
                                <input
                                    type="text"
                                    value={profile.phone}
                                    onChange={(e) => setProfile({...profile, phone: e.target.value})}
                                />
                            </label>
                            <label>
                                Email
                                <input
                                    type="email"
                                    value={profile.email}
                                    onChange={(e) => setProfile({...profile, email: e.target.value})}
                                />
                            </label>
                            {profileError && <p className="patients-error">{profileError}</p>}
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setEditingUser(null)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={profileSaving}>
                                    {profileSaving ? 'Salvando...' : 'Salvar'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}

export default Usuarios;
