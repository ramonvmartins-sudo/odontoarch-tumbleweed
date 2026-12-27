import {apiRequest} from './api';

export interface Payment {
    id: string;
    patientId: string;
    treatmentItemId?: string;
    amount: number; // centavos
    paidAt: string;
    method: string;
    note: string;
    createdByName?: string;
    createdAt: string;
}

export interface BillingSummary {
    totalTreatmentCost: number;
    totalPaid: number;
    balance: number;
    payments: Payment[];
}

export type PaymentInput = Pick<Payment, 'amount' | 'paidAt' | 'method' | 'note'>;

export const billingApi = {
    get: (patientId: string) => apiRequest<BillingSummary>(`/api/patients/${patientId}/billing`),
    createPayment: (patientId: string, payment: PaymentInput) =>
        apiRequest<Payment>(`/api/patients/${patientId}/payments`, {method: 'POST', body: JSON.stringify(payment)}),
    deletePayment: (paymentId: string) => apiRequest<void>(`/api/payments/${paymentId}`, {method: 'DELETE'}),
};

export function formatCents(cents: number): string {
    return (cents / 100).toLocaleString('pt-BR', {style: 'currency', currency: 'BRL'});
}
