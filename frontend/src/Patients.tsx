import {useEffect, useState} from 'react';
import {patientsApi, Patient, PatientInput} from './lib/patients';
import './Patients.css';

const emptyForm: PatientInput = {
    name: '',
    birthDate: '',
    phone: '',
    email: '',
    cpf: '',
    insuranceType: 'particular',
    insuranceName: '',
    medicalHistory: '',
    allergies: '',
    alerts: '',
    notes: '',
    addressStreet: '',
    addressNumber: '',
    addressComplement: '',
    addressDistrict: '',
    addressCity: '',
    addressState: '',
    addressZip: '',
};

interface PatientsProps {
    onViewPatient?: (patient: {id: string; name: string}) => void;
}

function Patients({onViewPatient}: PatientsProps) {
    const [patients, setPatients] = useState<Patient[]>([]);
    const [search, setSearch] = useState('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');

    const [editingId, setEditingId] = useState<string | null>(null);
    const [showForm, setShowForm] = useState(false);
    const [form, setForm] = useState<PatientInput>(emptyForm);
    const [saving, setSaving] = useState(false);

    function loadPatients(searchTerm?: string) {
        setLoading(true);
        patientsApi.list(searchTerm)
            .then(setPatients)
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(() => {
        loadPatients();
    }, []);

    function handleSearchSubmit(e: React.FormEvent) {
        e.preventDefault();
        loadPatients(search);
    }

    function openNewForm() {
        setEditingId(null);
        setForm(emptyForm);
        setShowForm(true);
    }

    function openEditForm(patient: Patient) {
        setEditingId(patient.id);
        setForm({
            name: patient.name,
            birthDate: patient.birthDate,
            phone: patient.phone,
            email: patient.email,
            cpf: patient.cpf,
            insuranceType: patient.insuranceType,
            insuranceName: patient.insuranceName,
            medicalHistory: patient.medicalHistory,
            allergies: patient.allergies,
            alerts: patient.alerts,
            notes: patient.notes,
            addressStreet: patient.addressStreet,
            addressNumber: patient.addressNumber,
            addressComplement: patient.addressComplement,
            addressDistrict: patient.addressDistrict,
            addressCity: patient.addressCity,
            addressState: patient.addressState,
            addressZip: patient.addressZip,
        });
        setShowForm(true);
    }

    function closeForm() {
        setShowForm(false);
        setError('');
    }

    function handleSave(e: React.FormEvent) {
        e.preventDefault();
        setError('');
        setSaving(true);
        const op = editingId ? patientsApi.update(editingId, form) : patientsApi.create(form);
        op.then(() => {
            closeForm();
            loadPatients(search);
        })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    function handleDelete(patient: Patient) {
        if (!confirm(`Excluir o paciente "${patient.name}"? Essa ação não pode ser desfeita.`)) return;
        patientsApi.remove(patient.id)
            .then(() => loadPatients(search))
            .catch((err) => setError(String(err.message ?? err)));
    }

    return (
        <div className="patients-page">
            <div className="patients-header">
                <form onSubmit={handleSearchSubmit} className="patients-search">
                    <input
                        type="text"
                        placeholder="Buscar por nome, telefone, CPF ou e-mail"
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                    />
                    <button type="submit">Buscar</button>
                </form>
                <button className="btn-primary" onClick={openNewForm}>+ Novo paciente</button>
            </div>

            {error && !showForm && <p className="patients-error">{error}</p>}

            {loading ? (
                <p>Carregando...</p>
            ) : patients.length === 0 ? (
                <p>Nenhum paciente encontrado.</p>
            ) : (
                <table className="patients-table">
                    <thead>
                        <tr>
                            <th>Nome</th>
                            <th>Telefone</th>
                            <th>Convênio</th>
                            <th>Alertas</th>
                            <th>Criado por</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        {patients.map((p) => (
                            <tr key={p.id}>
                                <td>{p.name}</td>
                                <td>{p.phone}</td>
                                <td>{p.insuranceType === 'convenio' ? p.insuranceName || 'Convênio' : 'Particular'}</td>
                                <td className="patients-alerts">{p.alerts}</td>
                                <td>{p.createdByName || '—'}</td>
                                <td className="patients-actions">
                                    {onViewPatient && (
                                        <button onClick={() => onViewPatient({id: p.id, name: p.name})}>Ver</button>
                                    )}
                                    <button onClick={() => openEditForm(p)}>Editar</button>
                                    <button onClick={() => handleDelete(p)} className="btn-danger">Excluir</button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}

            {showForm && (
                <div className="patient-modal-backdrop" onClick={closeForm}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>{editingId ? 'Editar paciente' : 'Novo paciente'}</h2>
                        <form onSubmit={handleSave} className="patient-form">
                            <label>
                                Nome *
                                <input
                                    type="text"
                                    required
                                    value={form.name}
                                    onChange={(e) => setForm({...form, name: e.target.value})}
                                />
                            </label>
                            <div className="patient-form-row">
                                <label>
                                    Data de nascimento
                                    <input
                                        type="date"
                                        value={form.birthDate}
                                        onChange={(e) => setForm({...form, birthDate: e.target.value})}
                                    />
                                </label>
                                <label>
                                    Telefone
                                    <input
                                        type="text"
                                        value={form.phone}
                                        onChange={(e) => setForm({...form, phone: e.target.value})}
                                    />
                                </label>
                            </div>
                            <div className="patient-form-row">
                                <label>
                                    E-mail
                                    <input
                                        type="email"
                                        value={form.email}
                                        onChange={(e) => setForm({...form, email: e.target.value})}
                                    />
                                </label>
                                <label>
                                    CPF
                                    <input
                                        type="text"
                                        value={form.cpf}
                                        onChange={(e) => setForm({...form, cpf: e.target.value})}
                                    />
                                </label>
                            </div>
                            <div className="patient-form-row">
                                <label>
                                    Tipo
                                    <select
                                        value={form.insuranceType}
                                        onChange={(e) => setForm({...form, insuranceType: e.target.value as 'particular' | 'convenio'})}
                                    >
                                        <option value="particular">Particular</option>
                                        <option value="convenio">Convênio</option>
                                    </select>
                                </label>
                                {form.insuranceType === 'convenio' && (
                                    <label>
                                        Nome do convênio
                                        <input
                                            type="text"
                                            value={form.insuranceName}
                                            onChange={(e) => setForm({...form, insuranceName: e.target.value})}
                                        />
                                    </label>
                                )}
                            </div>
                            <label>
                                Histórico médico relevante
                                <textarea
                                    value={form.medicalHistory}
                                    onChange={(e) => setForm({...form, medicalHistory: e.target.value})}
                                />
                            </label>
                            <label>
                                Alergias
                                <input
                                    type="text"
                                    value={form.allergies}
                                    onChange={(e) => setForm({...form, allergies: e.target.value})}
                                />
                            </label>
                            <label>
                                Alertas (ex: cardiopata, gestante)
                                <input
                                    type="text"
                                    value={form.alerts}
                                    onChange={(e) => setForm({...form, alerts: e.target.value})}
                                />
                            </label>
                            <label>
                                Notas gerais
                                <textarea
                                    value={form.notes}
                                    onChange={(e) => setForm({...form, notes: e.target.value})}
                                />
                            </label>

                            <h3>Endereço (opcional)</h3>
                            <div className="patient-form-row">
                                <label>
                                    Rua/Logradouro
                                    <input
                                        type="text"
                                        value={form.addressStreet}
                                        onChange={(e) => setForm({...form, addressStreet: e.target.value})}
                                    />
                                </label>
                                <label>
                                    Número
                                    <input
                                        type="text"
                                        value={form.addressNumber}
                                        onChange={(e) => setForm({...form, addressNumber: e.target.value})}
                                    />
                                </label>
                            </div>
                            <div className="patient-form-row">
                                <label>
                                    Complemento
                                    <input
                                        type="text"
                                        value={form.addressComplement}
                                        onChange={(e) => setForm({...form, addressComplement: e.target.value})}
                                    />
                                </label>
                                <label>
                                    Bairro
                                    <input
                                        type="text"
                                        value={form.addressDistrict}
                                        onChange={(e) => setForm({...form, addressDistrict: e.target.value})}
                                    />
                                </label>
                            </div>
                            <div className="patient-form-row">
                                <label>
                                    Cidade
                                    <input
                                        type="text"
                                        value={form.addressCity}
                                        onChange={(e) => setForm({...form, addressCity: e.target.value})}
                                    />
                                </label>
                                <label>
                                    Estado (UF)
                                    <input
                                        type="text" maxLength={2}
                                        value={form.addressState}
                                        onChange={(e) => setForm({...form, addressState: e.target.value.toUpperCase()})}
                                    />
                                </label>
                                <label>
                                    CEP
                                    <input
                                        type="text"
                                        value={form.addressZip}
                                        onChange={(e) => setForm({...form, addressZip: e.target.value})}
                                    />
                                </label>
                            </div>

                            {error && <p className="patients-error">{error}</p>}

                            <div className="patient-form-actions">
                                <button type="button" onClick={closeForm}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={saving}>
                                    {saving ? 'Salvando...' : 'Salvar'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}

export default Patients;
