import {apiRequest} from './api';

export type AppointmentStatus = 'agendada' | 'confirmada' | 'faltou' | 'concluida' | 'cancelada';

export interface Appointment {
    id: string;
    patientId: string;
    patientName: string;
    startAt: string; // "YYYY-MM-DDTHH:MM:SS" local, sem fuso
    endAt: string;
    status: AppointmentStatus;
    procedureNote: string;
    professionalId?: string;
    professionalName?: string;
    createdByName?: string;
    updatedByName?: string;
    createdAt: string;
    updatedAt: string;
}

export type AppointmentInput =
    Pick<Appointment, 'patientId' | 'startAt' | 'endAt' | 'status' | 'procedureNote'>
    & {professionalId?: string};

export const appointmentsApi = {
    list: (from: string, to: string) =>
        apiRequest<Appointment[]>(`/api/appointments?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}`),
    get: (id: string) => apiRequest<Appointment>(`/api/appointments/${id}`),
    create: (appt: AppointmentInput) =>
        apiRequest<Appointment>('/api/appointments', {method: 'POST', body: JSON.stringify(appt)}),
    update: (id: string, appt: AppointmentInput) =>
        apiRequest<Appointment>(`/api/appointments/${id}`, {method: 'PUT', body: JSON.stringify(appt)}),
    remove: (id: string) => apiRequest<void>(`/api/appointments/${id}`, {method: 'DELETE'}),
};

export const statusLabels: Record<AppointmentStatus, string> = {
    agendada: 'Agendada',
    confirmada: 'Confirmada',
    faltou: 'Faltou',
    concluida: 'Concluída',
    cancelada: 'Cancelada',
};
