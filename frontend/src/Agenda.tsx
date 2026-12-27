import {useEffect, useState} from 'react';
import {appointmentsApi, Appointment, AppointmentStatus, statusLabels} from './lib/appointments';
import {settingsApi, ClinicHours} from './lib/settings';
import {caldavApi, PendingEvent} from './lib/caldav';
import {usersApi, User} from './lib/users';
import {inventoryApi, Product} from './lib/inventory';
import {generateSlots, bucketAppointments, nextFreeSlot, Slot} from './lib/slots';
import PatientPicker from './PatientPicker';
import {
    addDays, addMonths, formatDateLong, formatMonthYear, formatTime, formatWeekday,
    isSameDay, startOfDay, startOfMonth, startOfWeek, toDateOnly, toLocalISO,
} from './lib/dateUtils';
import './Agenda.css';

type View = 'dia' | 'semana' | 'mes';

interface FormState {
    id: string | null;
    patient: {id: string; name: string} | null;
    startAt: string;
    endAt: string;
    status: AppointmentStatus;
    procedureNote: string;
    professionalId?: string;
    createdByName?: string;
}

function emptyForm(startAt: string, endAt: string): FormState {
    return {id: null, patient: null, startAt, endAt, status: 'agendada', procedureNote: ''};
}

function toInputValue(iso: string): string {
    return iso.slice(0, 16);
}

function fromInputValue(value: string): string {
    return value.length === 16 ? `${value}:00` : value;
}

// Usado só como último recurso, enquanto o horário da clínica ainda não
// carregou (ex: primeiro instante depois de entrar na tela).
function fallbackSlot(day: Date, durationMinutes: number): {startAt: string; endAt: string} {
    const start = new Date(day);
    start.setHours(9, 0, 0, 0);
    const end = new Date(start);
    end.setMinutes(end.getMinutes() + durationMinutes);
    return {startAt: toLocalISO(start), endAt: toLocalISO(end)};
}

// Mesma lógica de bucketAppointments (lib/slots), mas para eventos
// pendentes do CalDAV — que também bloqueiam o horário, mesmo sem estarem
// vinculados a um paciente ainda.
function bucketPending(slots: Slot[], pending: PendingEvent[]): {buckets: PendingEvent[][]; outside: PendingEvent[]} {
    const buckets: PendingEvent[][] = slots.map(() => []);
    const outside: PendingEvent[] = [];
    for (const p of pending) {
        const idx = slots.findIndex((s, i) => {
            const nextStart = i + 1 < slots.length ? slots[i + 1].startAt : s.endAt;
            return p.startAt >= s.startAt && p.startAt < nextStart;
        });
        if (idx === -1) outside.push(p);
        else buckets[idx].push(p);
    }
    return {buckets, outside};
}

// Próximo slot livre considerando tanto consultas já marcadas quanto
// eventos pendentes do CalDAV (um evento pendente também bloqueia o
// horário para novos agendamentos).
function freeSlot(day: Date, hours: ClinicHours, dayAppointments: Appointment[], dayPending: PendingEvent[]): Slot | null {
    const slots = generateSlots(day, hours);
    const {buckets} = bucketAppointments(slots, dayAppointments);
    const {buckets: pendingBuckets} = bucketPending(slots, dayPending);
    const idx = buckets.findIndex((b, i) => b.appointments.length === 0 && pendingBuckets[i].length === 0);
    return idx === -1 ? (slots[0] ?? null) : slots[idx];
}

function Agenda() {
    const [view, setView] = useState<View>('dia');
    const [refDate, setRefDate] = useState(() => new Date());
    const [appointments, setAppointments] = useState<Appointment[]>([]);
    const [pending, setPending] = useState<PendingEvent[]>([]);
    const [hours, setHours] = useState<ClinicHours | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');

    const [caldavEnabled, setCaldavEnabled] = useState(false);
    const [users, setUsers] = useState<User[]>([]);
    const showProfessionalField = caldavEnabled && users.length > 1;

    const [form, setForm] = useState<FormState | null>(null);
    const [originalStatus, setOriginalStatus] = useState<AppointmentStatus | null>(null);
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState('');

    // Alerta de estoque crítico: só é checado e exibido depois de encerrar
    // um atendimento (status salvo como concluída), nunca durante — ver
    // handleSave.
    const [criticalAlerts, setCriticalAlerts] = useState<Product[]>([]);

    const [linkTarget, setLinkTarget] = useState<PendingEvent | null>(null);
    const [linkPatient, setLinkPatient] = useState<{id: string; name: string} | null>(null);
    const [linkSaving, setLinkSaving] = useState(false);
    const [linkError, setLinkError] = useState('');

    function rangeFor(view: View, refDate: Date): [Date, Date] {
        if (view === 'dia') {
            const start = startOfDay(refDate);
            return [start, addDays(start, 1)];
        }
        if (view === 'semana') {
            const start = startOfWeek(refDate);
            return [start, addDays(start, 7)];
        }
        const start = startOfMonth(refDate);
        return [start, addMonths(start, 1)];
    }

    function load() {
        setLoading(true);
        setError('');
        const [from, to] = rangeFor(view, refDate);
        Promise.all([
            appointmentsApi.list(toLocalISO(from), toLocalISO(to)),
            caldavApi.listPending(toLocalISO(from), toLocalISO(to)).catch(() => []),
        ])
            .then(([appts, pend]) => {
                setAppointments(appts);
                setPending(pend);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(load, [view, refDate]);

    useEffect(() => {
        settingsApi.get().then(setHours).catch(() => {});
        caldavApi.getSettings().then((s) => setCaldavEnabled(s.enabled)).catch(() => {});
        usersApi.list().then(setUsers).catch(() => {});
    }, []);

    function shift(amount: number) {
        if (view === 'dia') setRefDate((d) => addDays(d, amount));
        else if (view === 'semana') setRefDate((d) => addDays(d, amount * 7));
        else setRefDate((d) => addMonths(d, amount));
    }

    function openNewForm(startAt: string, endAt: string) {
        setForm(emptyForm(startAt, endAt));
        setOriginalStatus(null);
        setFormError('');
    }

    function openNewFormForDay(day: Date) {
        if (!hours) {
            const {startAt, endAt} = fallbackSlot(day, 30);
            openNewForm(startAt, endAt);
            return;
        }
        const dayAppointments = appointments.filter((a) => isSameDay(new Date(a.startAt), day));
        const dayPending = pending.filter((p) => isSameDay(new Date(p.startAt), day));
        const free = freeSlot(day, hours, dayAppointments, dayPending) ?? fallbackSlot(day, hours.slotDurationMinutes);
        openNewForm(free.startAt, free.endAt);
    }

    function openEditForm(appt: Appointment) {
        setForm({
            id: appt.id,
            patient: {id: appt.patientId, name: appt.patientName},
            startAt: appt.startAt,
            endAt: appt.endAt,
            status: appt.status,
            procedureNote: appt.procedureNote,
            professionalId: appt.professionalId,
            createdByName: appt.createdByName,
        });
        setOriginalStatus(appt.status);
        setFormError('');
    }

    function closeForm() {
        setForm(null);
    }

    function handleSave(e: React.FormEvent) {
        e.preventDefault();
        if (!form) return;
        if (!form.patient) {
            setFormError('Selecione um paciente.');
            return;
        }
        setFormError('');
        setSaving(true);
        const input = {
            patientId: form.patient.id,
            startAt: form.startAt,
            endAt: form.endAt,
            status: form.status,
            procedureNote: form.procedureNote,
            professionalId: form.professionalId,
        };
        const justClosed = form.status === 'concluida' && originalStatus !== 'concluida';
        const op = form.id ? appointmentsApi.update(form.id, input) : appointmentsApi.create(input);
        op.then(() => {
            closeForm();
            load();
            // Só checa e mostra o alerta de estoque crítico depois de
            // encerrar o atendimento (transição para concluída) — nunca
            // durante, para não interromper o profissional em atendimento.
            if (justClosed) {
                inventoryApi.alerts().then(setCriticalAlerts).catch(() => {});
            }
        })
            .catch((err) => setFormError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    function handleDelete() {
        if (!form?.id) return;
        if (!confirm('Excluir esta consulta?')) return;
        appointmentsApi.remove(form.id).then(() => {
            closeForm();
            load();
        }).catch((err) => setFormError(String(err.message ?? err)));
    }

    function openLinkModal(p: PendingEvent) {
        setLinkTarget(p);
        setLinkPatient(null);
        setLinkError('');
    }

    function closeLinkModal() {
        setLinkTarget(null);
    }

    function handleLinkPending() {
        if (!linkTarget || !linkPatient) {
            setLinkError('Selecione o paciente correspondente.');
            return;
        }
        setLinkSaving(true);
        setLinkError('');
        caldavApi.linkPending(linkTarget.id, linkPatient.id)
            .then(() => {
                closeLinkModal();
                load();
            })
            .catch((err) => setLinkError(String(err.message ?? err)))
            .finally(() => setLinkSaving(false));
    }

    function handleDiscardPending() {
        if (!linkTarget) return;
        if (!confirm('Descartar este evento? Ele também será removido do calendário externo.')) return;
        setLinkSaving(true);
        setLinkError('');
        caldavApi.discardPending(linkTarget.id)
            .then(() => {
                closeLinkModal();
                load();
            })
            .catch((err) => setLinkError(String(err.message ?? err)))
            .finally(() => setLinkSaving(false));
    }

    return (
        <div className="agenda-page">
            <div className="agenda-toolbar">
                <div className="agenda-view-switch">
                    {(['dia', 'semana', 'mes'] as View[]).map((v) => (
                        <button key={v} className={view === v ? 'active' : ''} onClick={() => setView(v)}>
                            {v === 'dia' ? 'Dia' : v === 'semana' ? 'Semana' : 'Mês'}
                        </button>
                    ))}
                </div>
                <div className="agenda-nav">
                    <button onClick={() => shift(-1)}>‹</button>
                    <button onClick={() => setRefDate(new Date())}>Hoje</button>
                    <button onClick={() => shift(1)}>›</button>
                    <span className="agenda-ref-label">
                        {view === 'mes' ? formatMonthYear(refDate) : formatDateLong(refDate)}
                    </span>
                </div>
                <button className="btn-primary" onClick={() => openNewFormForDay(refDate)}>+ Novo horário</button>
            </div>

            {error && <p className="patients-error">{error}</p>}
            {loading ? <p>Carregando...</p> : (
                <>
                    {view === 'dia' && (
                        <DayView
                            date={refDate}
                            appointments={appointments}
                            pending={pending}
                            hours={hours}
                            onEdit={openEditForm}
                            onSlotClick={openNewForm}
                            onPendingClick={openLinkModal}
                        />
                    )}
                    {view === 'semana' && (
                        <WeekView
                            refDate={refDate}
                            appointments={appointments}
                            pending={pending}
                            hours={hours}
                            onEdit={openEditForm}
                            onSelectDay={(d) => {setRefDate(d); setView('dia');}}
                            onNewAt={openNewForm}
                            onPendingClick={openLinkModal}
                        />
                    )}
                    {view === 'mes' && (
                        <MonthView
                            refDate={refDate}
                            appointments={appointments}
                            pending={pending}
                            onSelectDay={(d) => {setRefDate(d); setView('dia');}}
                        />
                    )}
                </>
            )}

            {form && (
                <div className="patient-modal-backdrop" onClick={closeForm}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>{form.id ? 'Editar consulta' : 'Novo horário'}</h2>
                        {form.createdByName && <p className="agenda-form-meta">Criado por {form.createdByName}</p>}
                        <form onSubmit={handleSave} className="patient-form">
                            <label>
                                Paciente *
                                <PatientPicker value={form.patient} onChange={(p) => setForm({...form, patient: p})} />
                            </label>
                            {showProfessionalField && (
                                <label>
                                    Profissional
                                    <select
                                        value={form.professionalId ?? ''}
                                        onChange={(e) => setForm({...form, professionalId: e.target.value || undefined})}
                                    >
                                        <option value="">(quem cadastrar)</option>
                                        {users.map((u) => <option key={u.id} value={u.id}>{u.username}</option>)}
                                    </select>
                                </label>
                            )}
                            <div className="patient-form-row">
                                <label>
                                    Início
                                    <input
                                        type="datetime-local"
                                        value={toInputValue(form.startAt)}
                                        onChange={(e) => setForm({...form, startAt: fromInputValue(e.target.value)})}
                                    />
                                </label>
                                <label>
                                    Término
                                    <input
                                        type="datetime-local"
                                        value={toInputValue(form.endAt)}
                                        onChange={(e) => setForm({...form, endAt: fromInputValue(e.target.value)})}
                                    />
                                </label>
                            </div>
                            <label>
                                Status
                                <select
                                    value={form.status}
                                    onChange={(e) => setForm({...form, status: e.target.value as AppointmentStatus})}
                                >
                                    {Object.entries(statusLabels).map(([value, label]) => (
                                        <option key={value} value={value}>{label}</option>
                                    ))}
                                </select>
                            </label>
                            <label>
                                Observações do procedimento
                                <textarea
                                    value={form.procedureNote}
                                    onChange={(e) => setForm({...form, procedureNote: e.target.value})}
                                />
                            </label>

                            {formError && <p className="patients-error">{formError}</p>}

                            <div className="patient-form-actions">
                                {form.id && (
                                    <button type="button" className="btn-danger" onClick={handleDelete}>Excluir</button>
                                )}
                                <button type="button" onClick={closeForm}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={saving}>
                                    {saving ? 'Salvando...' : 'Salvar'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {linkTarget && (
                <div className="patient-modal-backdrop" onClick={closeLinkModal}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Evento pendente do CalDAV</h2>
                        <p className="agenda-form-meta">
                            "{linkTarget.summary}" — {formatTime(linkTarget.startAt)}–{formatTime(linkTarget.endAt)}
                        </p>
                        <p className="configuracoes-hint">
                            Esse evento foi criado direto no calendário (ex: pelo celular) e ainda não está vinculado
                            a nenhum paciente cadastrado. Escolha o paciente correspondente para virar uma consulta.
                        </p>
                        <label>
                            Paciente
                            <PatientPicker value={linkPatient} onChange={setLinkPatient} />
                        </label>
                        {linkError && <p className="patients-error">{linkError}</p>}
                        <div className="patient-form-actions">
                            <button type="button" className="btn-danger" onClick={handleDiscardPending} disabled={linkSaving}>
                                Descartar
                            </button>
                            <button type="button" onClick={closeLinkModal}>Cancelar</button>
                            <button type="button" className="btn-primary" onClick={handleLinkPending} disabled={linkSaving}>
                                {linkSaving ? 'Vinculando...' : 'Vincular'}
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {criticalAlerts.length > 0 && (
                <div className="patient-modal-backdrop" onClick={() => setCriticalAlerts([])}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Estoque em nível crítico</h2>
                        <p className="configuracoes-hint">
                            Estes produtos já atingiram ou passaram do estoque mínimo configurado:
                        </p>
                        <ul className="tooth-procedure-list">
                            {criticalAlerts.map((p) => (
                                <li key={p.id}>
                                    {p.name} — {p.currentQuantity} {p.unit} (mínimo: {p.minThreshold})
                                </li>
                            ))}
                        </ul>
                        <div className="patient-form-actions">
                            <button type="button" className="btn-primary" onClick={() => setCriticalAlerts([])}>
                                Entendi
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}

function StatusBadge({status}: {status: AppointmentStatus}) {
    return <span className={`status-badge status-${status}`}>{statusLabels[status]}</span>;
}

function PendingBadge() {
    return <span className="status-badge status-pending">Pendente</span>;
}

function DayView({date, appointments, pending, hours, onEdit, onSlotClick, onPendingClick}: {
    date: Date; appointments: Appointment[]; pending: PendingEvent[]; hours: ClinicHours | null;
    onEdit: (a: Appointment) => void; onSlotClick: (startAt: string, endAt: string) => void;
    onPendingClick: (p: PendingEvent) => void;
}) {
    const dayAppointments = appointments.filter((a) => isSameDay(new Date(a.startAt), date));
    const dayPending = pending.filter((p) => isSameDay(new Date(p.startAt), date));

    if (!hours) {
        return <p>Carregando horário da clínica...</p>;
    }

    const slots = generateSlots(date, hours);
    const {buckets, outside} = bucketAppointments(slots, dayAppointments);
    const {buckets: pendingBuckets, outside: pendingOutside} = bucketPending(slots, dayPending);

    if (slots.length === 0) {
        return <p>Nenhum horário configurado para este dia — ajuste o expediente em Configurações.</p>;
    }

    return (
        <div>
            {(outside.length > 0 || pendingOutside.length > 0) && (
                <div className="day-outside">
                    <h4>Fora do expediente configurado</h4>
                    <ul className="day-list">
                        {outside.map((a) => (
                            <li key={a.id} onClick={() => onEdit(a)}>
                                <span className="day-list-time">{formatTime(a.startAt)}–{formatTime(a.endAt)}</span>
                                <span className="day-list-patient">{a.patientName}</span>
                                <StatusBadge status={a.status} />
                            </li>
                        ))}
                        {pendingOutside.map((p) => (
                            <li key={p.id} className="day-list-pending" onClick={() => onPendingClick(p)}>
                                <span className="day-list-time">{formatTime(p.startAt)}–{formatTime(p.endAt)}</span>
                                <span className="day-list-patient">{p.summary}</span>
                                <PendingBadge />
                            </li>
                        ))}
                    </ul>
                </div>
            )}
            <ul className="day-grid">
                {buckets.map((slot, i) => {
                    const slotPending = pendingBuckets[i];
                    const occupied = slot.appointments.length > 0 || slotPending.length > 0;
                    return (
                        <li key={slot.startAt} className="day-slot">
                            <span className="day-slot-time">{formatTime(slot.startAt)}</span>
                            <div className="day-slot-body">
                                {slot.appointments.map((a) => (
                                    <div key={a.id} className="day-slot-appt" onClick={() => onEdit(a)}>
                                        <span className="day-list-patient">{a.patientName}</span>
                                        <StatusBadge status={a.status} />
                                    </div>
                                ))}
                                {slotPending.map((p) => (
                                    <div key={p.id} className="day-slot-appt day-slot-pending" onClick={() => onPendingClick(p)}>
                                        <span className="day-list-patient">{p.summary}</span>
                                        <PendingBadge />
                                    </div>
                                ))}
                                <button
                                    className={occupied ? 'day-slot-add-more' : 'day-slot-add'}
                                    onClick={() => onSlotClick(slot.startAt, slot.endAt)}
                                >
                                    {occupied ? '+' : '+ Agendar'}
                                </button>
                            </div>
                        </li>
                    );
                })}
            </ul>
        </div>
    );
}

function WeekView({refDate, appointments, pending, hours, onEdit, onSelectDay, onNewAt, onPendingClick}: {
    refDate: Date; appointments: Appointment[]; pending: PendingEvent[]; hours: ClinicHours | null;
    onEdit: (a: Appointment) => void; onSelectDay: (d: Date) => void;
    onNewAt: (startAt: string, endAt: string) => void; onPendingClick: (p: PendingEvent) => void;
}) {
    const start = startOfWeek(refDate);
    const days = Array.from({length: 7}, (_, i) => addDays(start, i));

    function handleAdd(day: Date) {
        if (!hours) {
            const {startAt, endAt} = fallbackSlot(day, 30);
            onNewAt(startAt, endAt);
            return;
        }
        const dayAppointments = appointments.filter((a) => isSameDay(new Date(a.startAt), day));
        const dayPending = pending.filter((p) => isSameDay(new Date(p.startAt), day));
        const free = freeSlot(day, hours, dayAppointments, dayPending);
        if (free) onNewAt(free.startAt, free.endAt);
    }

    return (
        <div className="week-grid">
            {days.map((day) => {
                const dayAppointments = appointments.filter((a) => isSameDay(new Date(a.startAt), day));
                const dayPending = pending.filter((p) => isSameDay(new Date(p.startAt), day));
                return (
                    <div key={toDateOnly(day)} className="week-day-col">
                        <div className="week-day-header" onClick={() => onSelectDay(day)}>
                            <span className="week-day-name">{formatWeekday(day)}</span>
                            <span className="week-day-number">{day.getDate()}</span>
                        </div>
                        {dayAppointments.map((a) => (
                            <div key={a.id} className="week-appt" onClick={() => onEdit(a)}>
                                <span>{formatTime(a.startAt)}</span> {a.patientName}
                            </div>
                        ))}
                        {dayPending.map((p) => (
                            <div key={p.id} className="week-appt week-appt-pending" onClick={() => onPendingClick(p)}>
                                <span>{formatTime(p.startAt)}</span> {p.summary}
                            </div>
                        ))}
                        <button className="week-day-add" onClick={() => handleAdd(day)}>+</button>
                    </div>
                );
            })}
        </div>
    );
}

function MonthView({refDate, appointments, pending, onSelectDay}: {
    refDate: Date; appointments: Appointment[]; pending: PendingEvent[]; onSelectDay: (d: Date) => void;
}) {
    const monthStart = startOfMonth(refDate);
    const gridStart = startOfWeek(monthStart);
    const weeks = Array.from({length: 6}, (_, w) =>
        Array.from({length: 7}, (_, d) => addDays(gridStart, w * 7 + d)));

    return (
        <div className="month-grid">
            {['dom', 'seg', 'ter', 'qua', 'qui', 'sex', 'sáb'].map((label) => (
                <div key={label} className="month-weekday-label">{label}</div>
            ))}
            {weeks.flat().map((day) => {
                const inMonth = day.getMonth() === monthStart.getMonth();
                const dayAppointments = appointments.filter((a) => isSameDay(new Date(a.startAt), day));
                const dayPending = pending.filter((p) => isSameDay(new Date(p.startAt), day));
                const items = [
                    ...dayAppointments.map((a) => ({key: a.id, time: a.startAt, label: a.patientName, pending: false})),
                    ...dayPending.map((p) => ({key: p.id, time: p.startAt, label: p.summary, pending: true})),
                ].sort((a, b) => a.time.localeCompare(b.time));
                return (
                    <div
                        key={toDateOnly(day)}
                        className={inMonth ? 'month-cell' : 'month-cell month-cell-outside'}
                        onClick={() => onSelectDay(day)}
                    >
                        <span className="month-cell-number">{day.getDate()}</span>
                        {items.slice(0, 3).map((it) => (
                            <div key={it.key} className={it.pending ? 'month-appt month-appt-pending' : 'month-appt'}>
                                {formatTime(it.time)} {it.label}
                            </div>
                        ))}
                        {items.length > 3 && (
                            <div className="month-appt-more">+{items.length - 3} mais</div>
                        )}
                    </div>
                );
            })}
        </div>
    );
}

export default Agenda;
