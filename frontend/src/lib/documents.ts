export type DocumentPhase = 'inicial' | 'meio' | 'final' | 'contencao' | '';

export interface Document {
    id: string;
    patientId: string;
    originalName: string;
    mimeType: string;
    phase: DocumentPhase;
    createdByName?: string;
    uploadedAt: string;
}

export const documentsApi = {
    list: async (patientId: string): Promise<Document[]> => {
        const res = await fetch(`/api/patients/${patientId}/documents`, {credentials: 'include'});
        if (!res.ok) throw new Error(`Erro ${res.status}`);
        return res.json();
    },
    upload: async (patientId: string, file: File, phase: DocumentPhase): Promise<Document> => {
        const formData = new FormData();
        formData.append('file', file);
        formData.append('phase', phase);
        const res = await fetch(`/api/patients/${patientId}/documents`, {
            method: 'POST', credentials: 'include', body: formData,
        });
        if (!res.ok) {
            const body = await res.json().catch(() => null);
            throw new Error(body?.error ?? `Erro ${res.status}`);
        }
        return res.json();
    },
    remove: async (docId: string): Promise<void> => {
        const res = await fetch(`/api/documents/${docId}`, {method: 'DELETE', credentials: 'include'});
        if (!res.ok) throw new Error(`Erro ${res.status}`);
    },
    downloadUrl: (docId: string) => `/api/documents/${docId}/download`,
};

export const phaseLabels: Record<DocumentPhase, string> = {
    inicial: 'Inicial',
    meio: 'Meio do tratamento',
    final: 'Final',
    contencao: 'Contenção',
    '': 'Geral',
};

export const phaseOrder: DocumentPhase[] = ['inicial', 'meio', 'final', 'contencao', ''];
