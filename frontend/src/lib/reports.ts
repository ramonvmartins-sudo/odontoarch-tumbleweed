import {apiRequest} from './api';

export interface AttendedAppointment {
    id: string;
    patientId: string;
    patientName: string;
    startAt: string;
}

export interface RevenuePayment {
    id: string;
    patientId: string;
    patientName: string;
    amount: number;
    paidAt: string;
    method: string;
}

export interface RevenueSummary {
    total: number;
    payments: RevenuePayment[];
}

export const reportsApi = {
    patientsSeen: (from: string, to: string) =>
        apiRequest<AttendedAppointment[]>(`/api/reports/patients-seen?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`),
    revenue: (from: string, to: string) =>
        apiRequest<RevenueSummary>(`/api/reports/revenue?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`),
};
