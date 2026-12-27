import {useEffect, useState} from 'react';
import PatientPicker from './PatientPicker';
import {recallsApi, RecallType, Recall as RecallEntry} from './lib/recalls';
import {formatDateOnlyBR, toDateOnly} from './lib/dateUtils';
import './Recall.css';

function Recall() {
    const [types, setTypes] = useState<RecallType[]>([]);
    const [due, setDue] = useState<RecallEntry[]>([]);
    const [days, setDays] = useState(30);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');

    const [newTypeName, setNewTypeName] = useState('');
    const [newTypeInterval, setNewTypeInterval] = useState(6);

    const [newRecallPatient, setNewRecallPatient] = useState<{id: string; name: string} | null>(null);
    const [newRecallTypeId, setNewRecallTypeId] = useState('');
    const [newRecallDueDate, setNewRecallDueDate] = useState(toDateOnly(new Date()));

    function loadTypes() {
        recallsApi.listTypes().then((list) => {
            setTypes(list);
            if (!newRecallTypeId && list.length > 0) setNewRecallTypeId(list[0].id);
        }).catch((err) => setError(String(err.message ?? err)));
    }

    function loadDue() {
        setLoading(true);
        recallsApi.listDue(days)
            .then(setDue)
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(loadTypes, []);
    useEffect(loadDue, [days]);

    function handleCreateType(e: React.FormEvent) {
        e.preventDefault();
        if (!newTypeName.trim()) return;
        recallsApi.createType(newTypeName, newTypeInterval)
            .then(() => {
                setNewTypeName('');
                setNewTypeInterval(6);
                loadTypes();
            })
            .catch((err) => setError(String(err.message ?? err)));
    }

    function handleDeleteType(id: string) {
        if (!confirm('Excluir este tipo de recall?')) return;
        recallsApi.deleteType(id).then(loadTypes).catch((err) => setError(String(err.message ?? err)));
    }

    function handleCreateRecall(e: React.FormEvent) {
        e.preventDefault();
        if (!newRecallPatient || !newRecallTypeId) return;
        recallsApi.create(newRecallPatient.id, newRecallTypeId, newRecallDueDate)
            .then(() => {
                setNewRecallPatient(null);
                loadDue();
            })
            .catch((err) => setError(String(err.message ?? err)));
    }

    function handleMarkDone(id: string) {
        recallsApi.markDone(id).then(loadDue).catch((err) => setError(String(err.message ?? err)));
    }

    function handleDeleteRecall(id: string) {
        if (!confirm('Excluir este recall?')) return;
        recallsApi.remove(id).then(loadDue).catch((err) => setError(String(err.message ?? err)));
    }

    const todayStr = toDateOnly(new Date());

    return (
        <div className="recall-page">
            <div className="recall-columns">
                <div className="recall-types-box">
                    <h3>Tipos de recall</h3>
                    <ul className="recall-types-list">
                        {types.map((t) => (
                            <li key={t.id}>
                                <span>{t.name} — a cada {t.intervalMonths} {t.intervalMonths === 1 ? 'mês' : 'meses'}</span>
                                <button className="btn-danger" onClick={() => handleDeleteType(t.id)}>Excluir</button>
                            </li>
                        ))}
                        {types.length === 0 && <p>Nenhum tipo cadastrado.</p>}
                    </ul>
                    <form onSubmit={handleCreateType} className="recall-type-form">
                        <input
                            type="text" placeholder="Nome (ex: revisão semestral)"
                            value={newTypeName} onChange={(e) => setNewTypeName(e.target.value)}
                        />
                        <input
                            type="number" min={1} placeholder="Meses"
                            value={newTypeInterval} onChange={(e) => setNewTypeInterval(Number(e.target.value))}
                        />
                        <button type="submit" className="btn-primary">+ Adicionar</button>
                    </form>
                </div>

                <div className="recall-new-box">
                    <h3>Novo recall para paciente</h3>
                    <form onSubmit={handleCreateRecall} className="recall-new-form">
                        <PatientPicker value={newRecallPatient} onChange={setNewRecallPatient} />
                        <select value={newRecallTypeId} onChange={(e) => setNewRecallTypeId(e.target.value)}>
                            {types.map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
                        </select>
                        <input
                            type="date" value={newRecallDueDate}
                            onChange={(e) => setNewRecallDueDate(e.target.value)}
                        />
                        <button type="submit" className="btn-primary" disabled={!newRecallPatient || types.length === 0}>
                            Agendar
                        </button>
                    </form>
                </div>
            </div>

            {error && <p className="patients-error">{error}</p>}

            <div className="section-header">
                <h3>Recalls vencidos / próximos</h3>
                <label className="recall-days-filter">
                    Nos próximos
                    <input type="number" min={1} value={days} onChange={(e) => setDays(Number(e.target.value))} />
                    dias
                </label>
            </div>

            {loading ? <p>Carregando...</p> : due.length === 0 ? (
                <p>Nenhum recall vencido ou próximo nesse período.</p>
            ) : (
                <table className="patients-table">
                    <thead>
                        <tr>
                            <th>Paciente</th>
                            <th>Tipo</th>
                            <th>Vencimento</th>
                            <th>Criado por</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        {due.map((r) => (
                            <tr key={r.id}>
                                <td>{r.patientName}</td>
                                <td>{r.recallTypeName}</td>
                                <td className={r.dueDate < todayStr ? 'recall-overdue' : ''}>
                                    {formatDateOnlyBR(r.dueDate)} {r.dueDate < todayStr && '(vencido)'}
                                </td>
                                <td>{r.createdByName || '—'}</td>
                                <td className="patients-actions">
                                    <button onClick={() => handleMarkDone(r.id)}>Concluir</button>
                                    <button className="btn-danger" onClick={() => handleDeleteRecall(r.id)}>Excluir</button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}
        </div>
    );
}

export default Recall;
