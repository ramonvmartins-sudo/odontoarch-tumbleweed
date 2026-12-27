import {useEffect, useRef, useState} from 'react';
import {whatsappApi, Conversation, Message, ConnectionStatus} from './lib/whatsapp';
import PatientPicker from './PatientPicker';
import FloatingAgenda from './FloatingAgenda';
import './Mensagens.css';

function Mensagens() {
    const [conversations, setConversations] = useState<Conversation[]>([]);
    const [selectedId, setSelectedId] = useState<string | null>(null);
    const [messages, setMessages] = useState<Message[]>([]);
    const [status, setStatus] = useState<ConnectionStatus | null>(null);
    const [search, setSearch] = useState('');
    const [showAgenda, setShowAgenda] = useState(false);
    const [showNewConversation, setShowNewConversation] = useState(false);
    const [newConversationPatient, setNewConversationPatient] = useState<{id: string; name: string} | null>(null);
    const [text, setText] = useState('');
    const [file, setFile] = useState<File | null>(null);
    const [caption, setCaption] = useState('');
    const [uploadProgress, setUploadProgress] = useState<number | null>(null);
    const [sending, setSending] = useState(false);
    const [error, setError] = useState('');
    const [linkPickerOpen, setLinkPickerOpen] = useState(false);
    const [linkPatient, setLinkPatient] = useState<{id: string; name: string} | null>(null);
    const fileInputRef = useRef<HTMLInputElement>(null);
    const messagesEndRef = useRef<HTMLDivElement>(null);

    function loadConversations() {
        whatsappApi.listConversations().then(setConversations).catch(() => {});
    }

    useEffect(() => {
        loadConversations();
        whatsappApi.status().then(setStatus).catch(() => {});
        const interval = setInterval(() => {
            loadConversations();
            whatsappApi.status().then(setStatus).catch(() => {});
        }, 8000);
        return () => clearInterval(interval);
    }, []);

    function loadMessages(id: string) {
        whatsappApi.listMessages(id).then(setMessages).catch(() => {});
    }

    useEffect(() => {
        if (!selectedId) {
            setMessages([]);
            return;
        }
        loadMessages(selectedId);
        whatsappApi.markRead(selectedId).then(loadConversations).catch(() => {});
        const interval = setInterval(() => loadMessages(selectedId), 3000);
        return () => clearInterval(interval);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [selectedId]);

    useEffect(() => {
        messagesEndRef.current?.scrollIntoView({block: 'end'});
    }, [messages]);

    const selected = conversations.find((c) => c.id === selectedId) ?? null;

    const filtered = conversations.filter((c) => {
        const q = search.trim().toLowerCase();
        if (!q) return true;
        return (c.patientName ?? c.displayName ?? c.phone).toLowerCase().includes(q) || c.phone.includes(q);
    });

    async function handleStartConversation(patient: {id: string; name: string} | null) {
        setNewConversationPatient(patient);
        if (!patient) return;
        try {
            const conv = await whatsappApi.startConversation(patient.id);
            setShowNewConversation(false);
            setNewConversationPatient(null);
            loadConversations();
            setSelectedId(conv.id);
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Erro ao iniciar conversa');
        }
    }

    async function handleSend(e: React.FormEvent) {
        e.preventDefault();
        if (!selectedId) return;
        setError('');
        setSending(true);
        try {
            if (file) {
                setUploadProgress(0);
                await whatsappApi.sendMedia(selectedId, file, caption, setUploadProgress);
                setFile(null);
                setCaption('');
                if (fileInputRef.current) fileInputRef.current.value = '';
            } else if (text.trim()) {
                await whatsappApi.sendText(selectedId, text.trim());
                setText('');
            }
            loadMessages(selectedId);
            loadConversations();
        } catch (err) {
            setError(err instanceof Error ? err.message : 'Erro ao enviar mensagem');
        } finally {
            setSending(false);
            setUploadProgress(null);
        }
    }

    async function handleLinkPatient(patient: {id: string; name: string} | null) {
        setLinkPatient(patient);
        if (!patient || !selectedId) return;
        try {
            await whatsappApi.linkPatient(selectedId, patient.id);
            setLinkPickerOpen(false);
            setLinkPatient(null);
            loadConversations();
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Erro ao vincular paciente');
        }
    }

    function formatTime(iso: string) {
        try {
            return new Date(iso).toLocaleString('pt-BR', {day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit'});
        } catch {
            return iso;
        }
    }

    return (
        <div className="mensagens-page">
            <div className="mensagens-toolbar">
                <h2>Mensagens</h2>
                <div className="mensagens-toolbar-actions">
                    {status && status.status !== 'connected' && (
                        <span className="mensagens-status-warning">
                            {status.status === 'unavailable'
                                ? 'WhatsApp indisponível nesta instalação'
                                : 'WhatsApp não conectado — configure em Configurações'}
                        </span>
                    )}
                    <button className="btn-primary" onClick={() => setShowAgenda((v) => !v)}>
                        {showAgenda ? 'Fechar agenda' : 'Abrir agenda'}
                    </button>
                </div>
            </div>

            {error && <p className="patients-error">{error}</p>}

            <div className="mensagens-layout">
                <aside className="mensagens-conversations">
                    <div className="mensagens-conversations-header">
                        <input
                            type="text"
                            placeholder="Buscar conversa..."
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                        <button className="btn-primary" onClick={() => setShowNewConversation(true)}>
                            Nova
                        </button>
                    </div>
                    {showNewConversation && (
                        <div className="mensagens-new-conversation">
                            <PatientPicker value={newConversationPatient} onChange={handleStartConversation} />
                            <button className="mensagens-cancel-link" onClick={() => setShowNewConversation(false)}>
                                Cancelar
                            </button>
                        </div>
                    )}
                    <ul className="mensagens-conversation-list">
                        {filtered.map((c) => (
                            <li key={c.id} className={c.id === selectedId ? 'active' : ''} onClick={() => setSelectedId(c.id)}>
                                <div className="mensagens-conversation-name">
                                    <span>{c.patientName || c.displayName || c.phone}</span>
                                    {c.unreadCount > 0 && <span className="mensagens-unread-badge">{c.unreadCount}</span>}
                                </div>
                                <div className="mensagens-conversation-preview">{c.lastMessage || c.phone}</div>
                            </li>
                        ))}
                        {filtered.length === 0 && <li className="mensagens-empty">Nenhuma conversa ainda.</li>}
                    </ul>
                </aside>

                <section className="mensagens-thread">
                    {!selected && <div className="mensagens-empty-thread">Selecione uma conversa.</div>}
                    {selected && (
                        <>
                            <div className="mensagens-thread-header">
                                <div>
                                    <strong>{selected.patientName || selected.displayName || selected.phone}</strong>
                                    <span className="mensagens-thread-phone">{selected.phone}</span>
                                </div>
                                {!selected.patientId && (
                                    <button className="mensagens-link-btn" onClick={() => setLinkPickerOpen((v) => !v)}>
                                        Vincular paciente
                                    </button>
                                )}
                            </div>
                            {linkPickerOpen && (
                                <div className="mensagens-link-picker">
                                    <PatientPicker value={linkPatient} onChange={handleLinkPatient} />
                                </div>
                            )}

                            <div className="mensagens-messages">
                                {messages.map((m) => (
                                    <div key={m.id} className={`mensagens-bubble ${m.direction === 'out' ? 'out' : 'in'}`}>
                                        {m.hasMedia && (m.mediaMime ?? '').startsWith('image/') && (
                                            <img
                                                src={whatsappApi.mediaUrl(m.id)}
                                                alt={m.mediaOriginalName ?? 'imagem'}
                                                className="mensagens-media-image"
                                            />
                                        )}
                                        {m.hasMedia && !(m.mediaMime ?? '').startsWith('image/') && (
                                            <a
                                                href={whatsappApi.mediaUrl(m.id)}
                                                target="_blank"
                                                rel="noopener noreferrer"
                                                className="mensagens-media-file"
                                            >
                                                📎 {m.mediaOriginalName || 'arquivo'}
                                            </a>
                                        )}
                                        {m.body && <div className="mensagens-bubble-text">{m.body}</div>}
                                        <div className="mensagens-bubble-meta">
                                            {formatTime(m.createdAt)}
                                            {m.direction === 'out' && <span> · {statusLabel(m.status)}</span>}
                                        </div>
                                    </div>
                                ))}
                                <div ref={messagesEndRef} />
                            </div>

                            <form className="mensagens-composer" onSubmit={handleSend}>
                                {file && (
                                    <div className="mensagens-file-preview">
                                        <span>{file.name}</span>
                                        <input
                                            type="text"
                                            placeholder="Legenda (opcional)"
                                            value={caption}
                                            onChange={(e) => setCaption(e.target.value)}
                                        />
                                        <button
                                            type="button"
                                            onClick={() => {
                                                setFile(null);
                                                if (fileInputRef.current) fileInputRef.current.value = '';
                                            }}
                                        >
                                            Remover
                                        </button>
                                        {uploadProgress !== null && <span>{uploadProgress}%</span>}
                                    </div>
                                )}
                                <div className="mensagens-composer-row">
                                    <input
                                        type="file"
                                        ref={fileInputRef}
                                        style={{display: 'none'}}
                                        onChange={(e) => setFile(e.target.files?.[0] ?? null)}
                                    />
                                    <button
                                        type="button"
                                        className="mensagens-attach-btn"
                                        onClick={() => fileInputRef.current?.click()}
                                        title="Anexar arquivo"
                                    >
                                        📎
                                    </button>
                                    <input
                                        type="text"
                                        placeholder="Digite uma mensagem..."
                                        value={text}
                                        onChange={(e) => setText(e.target.value)}
                                        disabled={!!file}
                                    />
                                    <button className="btn-primary" type="submit" disabled={sending || (!text.trim() && !file)}>
                                        Enviar
                                    </button>
                                </div>
                            </form>
                        </>
                    )}
                </section>
            </div>

            {showAgenda && <FloatingAgenda onClose={() => setShowAgenda(false)} />}
        </div>
    );
}

function statusLabel(status: Message['status']): string {
    switch (status) {
        case 'sent':
            return 'enviada';
        case 'delivered':
            return 'entregue';
        case 'read':
            return 'lida';
        case 'failed':
            return 'falhou';
        default:
            return 'enviando';
    }
}

export default Mensagens;
