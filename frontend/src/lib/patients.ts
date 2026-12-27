import {apiRequest} from './api';

export interface Patient {
    id: string;
    name: string;
    birthDate: string;
    phone: string;
    email: string;
    cpf: string;
    insuranceType: 'particular' | 'convenio';
    insuranceName: string;
    medicalHistory: string;
    allergies: string;
    alerts: string;
    notes: string;
    addressStreet: string;
    addressNumber: string;
    addressComplement: string;
    addressDistrict: string;
    addressCity: string;
    addressState: string;
    addressZip: string;
    createdByName?: string;
    updatedByName?: string;
    createdAt: string;
    updatedAt: string;
}

export type PatientInput = Omit<Patient, 'id' | 'createdByName' | 'updatedByName' | 'createdAt' | 'updatedAt'>;

export const patientsApi = {
    list: (search?: string) =>
        apiRequest<Patient[]>(`/api/patients${search ? `?search=${encodeURIComponent(search)}` : ''}`),
    get: (id: string) => apiRequest<Patient>(`/api/patients/${id}`),
    create: (patient: PatientInput) =>
        apiRequest<Patient>('/api/patients', {method: 'POST', body: JSON.stringify(patient)}),
    update: (id: string, patient: PatientInput) =>
        apiRequest<Patient>(`/api/patients/${id}`, {method: 'PUT', body: JSON.stringify(patient)}),
    remove: (id: string) => apiRequest<void>(`/api/patients/${id}`, {method: 'DELETE'}),
};
