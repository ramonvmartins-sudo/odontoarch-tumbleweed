import {useEffect, useState} from 'react';
import PatientPicker from './PatientPicker';
import {
    treatmentsApi, TreatmentPlan, TreatmentItem, TreatmentStatus, TreatmentItemInput, treatmentStatusLabels,
    billableItems,
} from './lib/treatments';
import {billingApi, BillingSummary, PaymentInput, formatCents} from './lib/billing';
import {toDateOnly, formatDateOnlyBR} from './lib/dateUtils';
import './Financeiro.css';

function todayDateOnly(): string {
    return toDateOnly(new Date());
}

const emptyItemForm: TreatmentItemInput = {toothNumber: null, surface: '', implantPointId: null, description: '', estimatedCost: 0, procedureId: null, status: 'planejado'};
const emptyPaymentForm: PaymentInput = {amount: 0, paidAt: todayDateOnly(), method: '', note: ''};

function Financeiro() {
    const [patient, setPatient] = useState<{id: string; name: string} | null>(null);
    const [plans, setPlans] = useState<TreatmentPlan[]>([]);
    const [billing, setBilling] = useState<BillingSummary | null>(null);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState('');

    const [itemForm, setItemForm] = useState<{planId: string; itemId: string | null} | null>(null);
    const [itemValues, setItemValues] = useState<TreatmentItemInput>(emptyItemForm);
    const [showPaymentForm, setShowPaymentForm] = useState(false);
    const [paymentValues, setPaymentValues] = useState<PaymentInput>(emptyPaymentForm);
    const [saving, setSaving] = useState(false);


    function load(patientId: string) {
        setLoading(true);
        setError('');
        Promise.all([treatmentsApi.listPlans(patientId), billingApi.get(patientId)])
            .then(([plansData, billingData]) => {
                setPlans(plansData);
                setBilling(billingData);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(() => {
        if (patient) load(patient.id);
    }, [patient?.id]);

    function handleNewPlan() {
        if (!patient) return;
        treatmentsApi.createPlan(patient.id).then(() => load(patient.id)).catch((err) => setError(String(err.message ?? err)));
    }

    function handlePlanStatusChange(plan: TreatmentPlan, status: TreatmentStatus) {
        if (!patient) return;
        treatmentsApi.updatePlanStatus(plan.id, status).then(() => load(patient.id)).catch((err) => setError(String(err.message ?? err)));
    }

    function handleDeletePlan(plan: TreatmentPlan) {
        if (!patient) return;
        if (!confirm('Excluir este plano de tratamento e todos os seus itens?')) return;
        treatmentsApi.deletePlan(plan.id).then(() => load(patient.id)).catch((err) => setError(String(err.message ?? err)));
    }

    function openNewItemForm(planId: string) {
        setItemForm({planId, itemId: null});
        setItemValues(emptyItemForm);
    }

    function openEditItemForm(item: TreatmentItem) {
        setItemForm({planId: item.treatmentPlanId, itemId: item.id});
        setItemValues({
            toothNumber: item.toothNumber,
            surface: item.surface,
            implantPointId: item.implantPointId,
            description: item.description,
            estimatedCost: item.estimatedCost,
            procedureId: item.procedureId,
            status: item.status,
        });
    }

    function handleSaveItem(e: React.FormEvent) {
        e.preventDefault();
        if (!itemForm || !patient) return;
        setSaving(true);
        const op = itemForm.itemId
            ? treatmentsApi.updateItem(itemForm.itemId, itemValues)
            : treatmentsApi.createItem(itemForm.planId, itemValues);
        op.then(() => {
            setItemForm(null);
            load(patient.id);
        })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    function handleDeleteItem(item: TreatmentItem) {
        if (!patient) return;
        if (!confirm('Excluir este procedimento?')) return;
        treatmentsApi.deleteItem(item.id).then(() => load(patient.id)).catch((err) => setError(String(err.message ?? err)));
    }

    function handleSavePayment(e: React.FormEvent) {
        e.preventDefault();
        if (!patient) return;
        setSaving(true);
        billingApi.createPayment(patient.id, paymentValues)
            .then(() => {
                setShowPaymentForm(false);
                setPaymentValues(emptyPaymentForm);
                load(patient.id);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    function handleDeletePayment(paymentId: string) {
        if (!patient) return;
        if (!confirm('Excluir este pagamento?')) return;
        billingApi.deletePayment(paymentId).then(() => load(patient.id)).catch((err) => setError(String(err.message ?? err)));
    }

    if (!patient) {
        return (
            <div className="financeiro-page">
                <h2>Selecione um paciente</h2>
                <div className="prontuario-picker">
                    <PatientPicker value={null} onChange={(p) => p && setPatient(p)} />
                </div>
            </div>
        );
    }

    return (
        <div className="financeiro-page">
            <div className="prontuario-header">
                <h2>{patient.name}</h2>
                <button onClick={() => setPatient(null)}>Trocar paciente</button>
            </div>

            {error && <p className="patients-error">{error}</p>}
            {loading ? <p>Carregando...</p> : (
                <>
                    {billing && (
                        <div className="balance-summary">
                            <div>
                                <span className="balance-label">Total do tratamento</span>
                                <span>{formatCents(billing.totalTreatmentCost)}</span>
                            </div>
                            <div>
                                <span className="balance-label">Total pago</span>
                                <span>{formatCents(billing.totalPaid)}</span>
                            </div>
                            <div>
                                <span className="balance-label">Saldo</span>
                                <span className={billing.balance > 0 ? 'balance-owed' : 'balance-ok'}>
                                    {formatCents(billing.balance)}
                                </span>
                            </div>
                        </div>
                    )}

                    <div className="section-header">
                        <h3>Plano de tratamento</h3>
                        <button className="btn-primary" onClick={handleNewPlan}>+ Novo plano</button>
                    </div>

                    {plans.length === 0 ? <p>Nenhum plano de tratamento ainda.</p> : plans.map((plan) => (
                        <div key={plan.id} className="plan-card">
                            <div className="plan-card-header">
                                <select value={plan.status} onChange={(e) => handlePlanStatusChange(plan, e.target.value as TreatmentStatus)}>
                                    {Object.entries(treatmentStatusLabels).map(([value, label]) => (
                                        <option key={value} value={value}>{label}</option>
                                    ))}
                                </select>
                                <span className="plan-card-date">criado em {new Date(plan.createdAt).toLocaleDateString('pt-BR')}</span>
                                <button onClick={() => openNewItemForm(plan.id)}>+ Procedimento</button>
                                <button className="btn-danger" onClick={() => handleDeletePlan(plan)}>Excluir plano</button>
                            </div>
                            {billableItems(plan.items).length === 0 ? (
                                <p className="plan-empty">Nenhum procedimento neste plano.</p>
                            ) : (
                                <table className="patients-table">
                                    <thead>
                                        <tr>
                                            <th>Dente</th>
                                            <th>Descrição</th>
                                            <th>Custo estimado</th>
                                            <th>Status</th>
                                            <th></th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {billableItems(plan.items).map((item) => (
                                            <tr key={item.id}>
                                                <td>{item.toothNumber ?? '—'}</td>
                                                <td>{item.description}</td>
                                                <td>{formatCents(item.estimatedCost)}</td>
                                                <td>{treatmentStatusLabels[item.status]}</td>
                                                <td className="patients-actions">
                                                    <button onClick={() => openEditItemForm(item)}>Editar</button>
                                                    <button className="btn-danger" onClick={() => handleDeleteItem(item)}>Excluir</button>
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            )}
                        </div>
                    ))}

                    <div className="section-header">
                        <h3>Pagamentos</h3>
                        <button className="btn-primary" onClick={() => setShowPaymentForm(true)}>+ Novo pagamento</button>
                    </div>

                    {billing && billing.payments.length === 0 ? <p>Nenhum pagamento registrado.</p> : billing && (
                        <table className="patients-table">
                            <thead>
                                <tr>
                                    <th>Data</th>
                                    <th>Valor</th>
                                    <th>Método</th>
                                    <th>Nota</th>
                                    <th>Por</th>
                                    <th></th>
                                </tr>
                            </thead>
                            <tbody>
                                {billing.payments.map((p) => (
                                    <tr key={p.id}>
                                        <td>{formatDateOnlyBR(p.paidAt)}</td>
                                        <td>{formatCents(p.amount)}</td>
                                        <td>{p.method}</td>
                                        <td>{p.note}</td>
                                        <td>{p.createdByName || '—'}</td>
                                        <td>
                                            <button className="btn-danger" onClick={() => handleDeletePayment(p.id)}>Excluir</button>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    )}
                </>
            )}

            {itemForm && (
                <div className="patient-modal-backdrop" onClick={() => setItemForm(null)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>{itemForm.itemId ? 'Editar procedimento' : 'Novo procedimento'}</h2>
                        <form onSubmit={handleSaveItem} className="patient-form">
                            <div className="patient-form-row">
                                <label>
                                    Dente (opcional)
                                    <input
                                        type="number"
                                        value={itemValues.toothNumber ?? ''}
                                        onChange={(e) => setItemValues({...itemValues, toothNumber: e.target.value ? Number(e.target.value) : null})}
                                    />
                                </label>
                                <label>
                                    Custo estimado (R$)
                                    <input
                                        type="number" step="0.01" min="0"
                                        value={itemValues.estimatedCost / 100}
                                        onChange={(e) => setItemValues({...itemValues, estimatedCost: Math.round(Number(e.target.value) * 100)})}
                                    />
                                </label>
                            </div>
                            <label>
                                Descrição *
                                <input
                                    type="text" required
                                    value={itemValues.description}
                                    onChange={(e) => setItemValues({...itemValues, description: e.target.value})}
                                />
                            </label>
                            <label>
                                Status
                                <select
                                    value={itemValues.status}
                                    onChange={(e) => setItemValues({...itemValues, status: e.target.value as TreatmentStatus})}
                                >
                                    {Object.entries(treatmentStatusLabels).map(([value, label]) => (
                                        <option key={value} value={value}>{label}</option>
                                    ))}
                                </select>
                            </label>
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setItemForm(null)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={saving}>Salvar</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {showPaymentForm && (
                <div className="patient-modal-backdrop" onClick={() => setShowPaymentForm(false)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Novo pagamento</h2>
                        <form onSubmit={handleSavePayment} className="patient-form">
                            <div className="patient-form-row">
                                <label>
                                    Valor (R$) *
                                    <input
                                        type="number" step="0.01" min="0.01" required
                                        value={paymentValues.amount / 100}
                                        onChange={(e) => setPaymentValues({...paymentValues, amount: Math.round(Number(e.target.value) * 100)})}
                                    />
                                </label>
                                <label>
                                    Data *
                                    <input
                                        type="date" required
                                        value={paymentValues.paidAt}
                                        onChange={(e) => setPaymentValues({...paymentValues, paidAt: e.target.value})}
                                    />
                                </label>
                            </div>
                            <label>
                                Método (ex: PIX, cartão, dinheiro)
                                <input
                                    type="text"
                                    value={paymentValues.method}
                                    onChange={(e) => setPaymentValues({...paymentValues, method: e.target.value})}
                                />
                            </label>
                            <label>
                                Nota
                                <input
                                    type="text"
                                    value={paymentValues.note}
                                    onChange={(e) => setPaymentValues({...paymentValues, note: e.target.value})}
                                />
                            </label>
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setShowPaymentForm(false)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={saving}>Salvar</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}

export default Financeiro;
