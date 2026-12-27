import {apiRequest} from './api';

// Modelos de contrato/termo de consentimento, cadastrados em Configurações
// — texto livre com placeholders substituídos ao gerar um contrato pra um
// paciente específico (ver DocumentTemplate.body).
export interface DocumentTemplate {
    id: string;
    title: string;
    body: string;
    createdAt: string;
    updatedAt: string;
}

export type DocumentTemplateInput = Pick<DocumentTemplate, 'title' | 'body'>;

// Contrato/termo já gerado para um paciente — snapshot imutável do texto já
// personalizado, mesmo que o modelo original seja editado depois.
export interface ContractInstance {
    id: string;
    patientId: string;
    templateId?: string;
    title: string;
    renderedBody: string;
    createdByName?: string;
    createdAt: string;
}

interface OpenPdfResult {
    url?: string;
    opened?: boolean;
}

export const documentTemplatesApi = {
    list: () => apiRequest<DocumentTemplate[]>('/api/document-templates'),
    create: (t: DocumentTemplateInput) => apiRequest<DocumentTemplate>('/api/document-templates', {method: 'POST', body: JSON.stringify(t)}),
    update: (id: string, t: DocumentTemplateInput) =>
        apiRequest<DocumentTemplate>(`/api/document-templates/${id}`, {method: 'PUT', body: JSON.stringify(t)}),
    remove: (id: string) => apiRequest<void>(`/api/document-templates/${id}`, {method: 'DELETE'}),
};

export const contractsApi = {
    list: (patientId: string) => apiRequest<ContractInstance[]>(`/api/patients/${patientId}/contracts`),
    create: (patientId: string, templateId: string) =>
        apiRequest<ContractInstance>(`/api/patients/${patientId}/contracts`, {method: 'POST', body: JSON.stringify({templateId})}),
    openPdf: (contractId: string) => apiRequest<OpenPdfResult>(`/api/contracts/${contractId}/pdf/open`, {method: 'POST'}),
};
