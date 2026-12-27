import {useEffect, useState} from 'react';
import {appointmentsApi, Appointment, statusLabels} from './lib/appointments';
import {recallsApi, Recall} from './lib/recalls';
import {reportsApi, AttendedAppointment, RevenuePayment} from './lib/reports';
import {formatCents} from './lib/billing';
import {addDays, formatDateOnlyBR, formatTime, startOfDay, startOfMonth, toDateOnly, toLocalISO} from './lib/dateUtils';
import './Relatorios.css';

function todayDateOnly(): string {
    return toDateOnly(new Date());
}

function firstOfMonthDateOnly(): string {
    return toDateOnly(startOfMonth(new Date()));
}

function Relatorios() {
    const [todayAppointments, setTodayAppointments] = useState<Appointment[]>([]);
    const [upcomingRecalls, setUpcomingRecalls] = useState<Recall[]>([]);
    const [loadingTop, setLoadingTop] = useState(true);

    const [seenFrom, setSeenFrom] = useState(firstOfMonthDateOnly());
    const [seenTo, setSeenTo] = useState(todayDateOnly());
    const [seenList, setSeenList] = useState<AttendedAppointment[] | null>(null);
    const [seenLoading, setSeenLoading] = useState(false);

    const [revFrom, setRevFrom] = useState(firstOfMonthDateOnly());
    const [revTo, setRevTo] = useState(todayDateOnly());
    const [revenue, setRevenue] = useState<{total: number; payments: RevenuePayment[]} | null>(null);
    const [revLoading, setRevLoading] = useState(false);

    const [error, setError] = useState('');

    useEffect(() => {
        const start = startOfDay(new Date());
        const end = addDays(start, 1);
        Promise.all([
            appointmentsApi.list(toLocalISO(start), toLocalISO(end)),
            recallsApi.listDue(30),
        ])
            .then(([appts, recalls]) => {
                setTodayAppointments(appts);
                setUpcomingRecalls(recalls);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoadingTop(false));
    }, []);

    function handleSearchSeen(e: React.FormEvent) {
        e.preventDefault();
        setSeenLoading(true);
        setError('');
        reportsApi.patientsSeen(`${seenFrom}T00:00:00`, `${toDateOnly(addDays(new Date(seenTo + 'T00:00:00'), 1))}T00:00:00`)
            .then(setSeenList)
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSeenLoading(false));
    }

    function handleSearchRevenue(e: React.FormEvent) {
        e.preventDefault();
        setRevLoading(true);
        setError('');
        reportsApi.revenue(revFrom, revTo)
            .then(setRevenue)
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setRevLoading(false));
    }

    return (
        <div className="relatorios-page">
            {error && <p className="patients-error">{error}</p>}

            <div className="relatorios-columns">
                <div className="relatorio-box">
                    <h3>Agenda de hoje</h3>
                    {loadingTop ? <p>Carregando...</p> : todayAppointments.length === 0 ? (
                        <p>Nenhuma consulta hoje.</p>
                    ) : (
                        <ul className="relatorio-list">
                            {todayAppointments.map((a) => (
                                <li key={a.id}>
                                    <span className="relatorio-time">{formatTime(a.startAt)}</span>
                                    {a.patientName} — {statusLabels[a.status]}
                                </li>
                            ))}
                        </ul>
                    )}
                </div>

                <div className="relatorio-box">
                    <h3>Próximos recalls (30 dias)</h3>
                    {loadingTop ? <p>Carregando...</p> : upcomingRecalls.length === 0 ? (
                        <p>Nenhum recall vencido ou próximo.</p>
                    ) : (
                        <ul className="relatorio-list">
                            {upcomingRecalls.map((r) => (
                                <li key={r.id}>
                                    <span className="relatorio-time">{formatDateOnlyBR(r.dueDate)}</span>
                                    {r.patientName} — {r.recallTypeName}
                                </li>
                            ))}
                        </ul>
                    )}
                </div>
            </div>

            <div className="relatorio-section">
                <h3>Pacientes atendidos por período</h3>
                <form onSubmit={handleSearchSeen} className="relatorio-filter-form">
                    <label>De <input type="date" value={seenFrom} onChange={(e) => setSeenFrom(e.target.value)} /></label>
                    <label>Até <input type="date" value={seenTo} onChange={(e) => setSeenTo(e.target.value)} /></label>
                    <button type="submit" className="btn-primary" disabled={seenLoading}>Buscar</button>
                </form>
                {seenList !== null && (
                    seenList.length === 0 ? <p>Nenhum atendimento concluído nesse período.</p> : (
                        <>
                            <p className="relatorio-count">{seenList.length} atendimento(s)</p>
                            <table className="patients-table">
                                <thead><tr><th>Data</th><th>Paciente</th></tr></thead>
                                <tbody>
                                    {seenList.map((a) => (
                                        <tr key={a.id}>
                                            <td>{new Date(a.startAt).toLocaleString('pt-BR')}</td>
                                            <td>{a.patientName}</td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </>
                    )
                )}
            </div>

            <div className="relatorio-section">
                <h3>Faturamento por período</h3>
                <form onSubmit={handleSearchRevenue} className="relatorio-filter-form">
                    <label>De <input type="date" value={revFrom} onChange={(e) => setRevFrom(e.target.value)} /></label>
                    <label>Até <input type="date" value={revTo} onChange={(e) => setRevTo(e.target.value)} /></label>
                    <button type="submit" className="btn-primary" disabled={revLoading}>Buscar</button>
                </form>
                {revenue !== null && (
                    <>
                        <p className="relatorio-count">Total: {formatCents(revenue.total)}</p>
                        {revenue.payments.length > 0 && (
                            <table className="patients-table">
                                <thead><tr><th>Data</th><th>Paciente</th><th>Valor</th><th>Método</th></tr></thead>
                                <tbody>
                                    {revenue.payments.map((p) => (
                                        <tr key={p.id}>
                                            <td>{formatDateOnlyBR(p.paidAt)}</td>
                                            <td>{p.patientName}</td>
                                            <td>{formatCents(p.amount)}</td>
                                            <td>{p.method}</td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        )}
                    </>
                )}
            </div>
        </div>
    );
}

export default Relatorios;
