import {useEffect, useRef, useState} from 'react';
import {documentsApi, Document, DocumentPhase, phaseLabels, phaseOrder} from './lib/documents';
import {apiRequest, openInBrowser} from './lib/api';
import './Documentos.css';

function formatDateTime(iso: string): string {
    return new Date(iso).toLocaleString('pt-BR');
}

interface ProntuarioDocumentosProps {
    patient: {id: string; name: string};
}

function ProntuarioDocumentos({patient}: ProntuarioDocumentosProps) {
    const [docs, setDocs] = useState<Document[]>([]);
    const [loading, setLoading] = useState(false);
    const [uploading, setUploading] = useState(false);
    const [uploadProgress, setUploadProgress] = useState<{done: number; total: number} | null>(null);
    const [uploadPhase, setUploadPhase] = useState<DocumentPhase>('');
    const [error, setError] = useState('');
    const fileInputRef = useRef<HTMLInputElement>(null);

    function load(patientId: string) {
        setLoading(true);
        documentsApi.list(patientId)
            .then(setDocs)
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(() => {
        load(patient.id);
    }, [patient.id]);

    async function handleFileChange(e: React.ChangeEvent<HTMLInputElement>) {
        const files = Array.from(e.target.files ?? []);
        if (files.length === 0) return;
        setUploading(true);
        setUploadProgress({done: 0, total: files.length});
        setError('');
        const errors: string[] = [];
        for (const file of files) {
            try {
                await documentsApi.upload(patient.id, file, uploadPhase);
            } catch (err) {
                errors.push(`${file.name}: ${String((err as Error).message ?? err)}`);
            }
            setUploadProgress((prev) => (prev ? {...prev, done: prev.done + 1} : prev));
        }
        load(patient.id);
        setUploading(false);
        setUploadProgress(null);
        if (fileInputRef.current) fileInputRef.current.value = '';
        if (errors.length > 0) setError(errors.join('; '));
    }

    function isImage(mimeType: string) {
        return mimeType?.startsWith('image/');
    }

    async function handleGeneratePdf() {
        setError('');
        try {
            const result = await apiRequest<{url?: string; opened?: boolean}>(
                `/api/patients/${patient.id}/documents-pdf/open`, {method: 'POST'},
            );
            // Quando o backend já abriu o navegador nativo (janela desktop),
            // não há mais nada a fazer aqui — ver respondPDFLink no backend.
            if (result.url) {
                openInBrowser(result.url);
            }
        } catch (err) {
            setError(String((err as Error).message ?? err));
        }
    }

    function handleDelete(doc: Document) {
        if (!confirm(`Excluir o documento "${doc.originalName}"?`)) return;
        documentsApi.remove(doc.id).then(() => load(patient.id)).catch((err) => setError(String(err.message ?? err)));
    }

    function renderTable(docsInPhase: Document[]) {
        return (
            <table className="patients-table">
                <thead>
                    <tr>
                        <th></th>
                        <th>Nome</th>
                        <th>Tipo</th>
                        <th>Enviado em</th>
                        <th>Por</th>
                        <th></th>
                    </tr>
                </thead>
                <tbody>
                    {docsInPhase.map((doc) => (
                        <tr key={doc.id}>
                            <td className="documentos-preview-cell">
                                {isImage(doc.mimeType) ? (
                                    <img
                                        src={documentsApi.downloadUrl(doc.id)}
                                        alt={doc.originalName}
                                        className="documentos-thumb"
                                        loading="lazy"
                                    />
                                ) : (
                                    <span className="documentos-icon" aria-hidden="true">📄</span>
                                )}
                            </td>
                            <td>{doc.originalName}</td>
                            <td>{doc.mimeType || '—'}</td>
                            <td>{formatDateTime(doc.uploadedAt)}</td>
                            <td>{doc.createdByName || '—'}</td>
                            <td className="patients-actions">
                                <a href={documentsApi.downloadUrl(doc.id)} target="_blank" rel="noreferrer">
                                    <button type="button">Abrir</button>
                                </a>
                                <button className="btn-danger" onClick={() => handleDelete(doc)}>Excluir</button>
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
        );
    }

    return (
        <div className="documentos-page">
            <div className="documentos-upload">
                <select value={uploadPhase} onChange={(e) => setUploadPhase(e.target.value as DocumentPhase)}>
                    {phaseOrder.map((phase) => (
                        <option key={phase} value={phase}>{phaseLabels[phase]}</option>
                    ))}
                </select>
                <input
                    type="file"
                    multiple
                    accept="image/jpeg,image/png,image/gif,application/pdf"
                    ref={fileInputRef}
                    onChange={handleFileChange}
                    disabled={uploading}
                />
                {uploading && (
                    <span>Enviando{uploadProgress ? ` ${uploadProgress.done}/${uploadProgress.total}` : '...'}</span>
                )}
                <button
                    type="button"
                    className="btn-primary"
                    onClick={handleGeneratePdf}
                    disabled={docs.length === 0}
                    title={docs.length === 0 ? 'Nenhum documento anexado ainda' : undefined}
                >
                    Gerar PDF
                </button>
            </div>

            {error && <p className="patients-error">{error}</p>}
            {loading ? <p>Carregando...</p> : docs.length === 0 ? (
                <p>Nenhum documento anexado.</p>
            ) : (
                phaseOrder.map((phase) => {
                    const docsInPhase = docs.filter((d) => d.phase === phase);
                    if (docsInPhase.length === 0) return null;
                    return (
                        <div key={phase} className="documentos-phase-group">
                            <h3>{phaseLabels[phase]}</h3>
                            {renderTable(docsInPhase)}
                        </div>
                    );
                })
            )}
        </div>
    );
}

export default ProntuarioDocumentos;
