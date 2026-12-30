import {useEffect, useRef, useState} from 'react';
import {settingsApi, ClinicHours, logoApi, logoFileUrl} from './lib/settings';
import {proceduresApi, Procedure, ProcedureInput} from './lib/procedures';
import {formatCents} from './lib/billing';
import {caldavApi, CalDAVSettings, CalDAVSettingsInput} from './lib/caldav';
import {inventoryApi, procedureProductsApi, Product, ProcedureProductLinkInput} from './lib/inventory';
import {documentTemplatesApi, DocumentTemplate, DocumentTemplateInput} from './lib/contracts';
import {whatsappApi, ConnectionStatus, ReminderSettings, RepeatMode, BirthdaySettings, WhatsAppLibStatus} from './lib/whatsapp';
import {restoreBackup, quitApp} from './lib/backup';
import AtualizacaoConfig from './AtualizacaoConfig';
import UploadRemotoConfig from './UploadRemotoConfig';
import './Configuracoes.css';

const DURATION_OPTIONS = [15, 20, 30, 40, 45, 60, 90];
const emptyProcedureForm: ProcedureInput = {name: '', defaultCost: 0, autoTrigger: '', triggerArch: '', marksToothAusente: false};
const autoTriggerLabels: Record<string, string> = {
    '': '—',
    colado: 'Bracket colado',
    removido: 'Bracket removido',
    manutencao: 'Manutenção',
    mi_colocado: 'Mini-implante colocado',
    mi_removido: 'Mini-implante removido',
};
const triggerArchLabels: Record<string, string> = {
    '': 'Qualquer arcada',
    superior: 'Arcada superior',
    inferior: 'Arcada inferior',
};
const emptyCalDAVForm: CalDAVSettingsInput = {enabled: false, baseUrl: '', username: '', password: ''};
const emptyTemplateForm: DocumentTemplateInput = {title: '', body: ''};

// Numeração FDI completa (11-48), pro seletor de "vincular a um dente
// específico" no cadastro de produto/procedimento (ver estoque por dente).
const FDI_TEETH: number[] = [1, 2, 3, 4].flatMap((quadrant) => (
    [1, 2, 3, 4, 5, 6, 7, 8].map((position) => quadrant * 10 + position)
));

function Configuracoes() {
    const [hours, setHours] = useState<ClinicHours | null>(null);
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const [success, setSuccess] = useState(false);

    const [procedures, setProcedures] = useState<Procedure[]>([]);
    const [proceduresError, setProceduresError] = useState('');
    const [procedureForm, setProcedureForm] = useState<{id: string | null} | null>(null);
    const [procedureValues, setProcedureValues] = useState<ProcedureInput>(emptyProcedureForm);
    const [savingProcedure, setSavingProcedure] = useState(false);

    const [allProducts, setAllProducts] = useState<Product[]>([]);
    const [procedureLinks, setProcedureLinks] = useState<ProcedureProductLinkInput[]>([]);
    const [linksSaving, setLinksSaving] = useState(false);
    const [linksError, setLinksError] = useState('');
    const [linksSuccess, setLinksSuccess] = useState(false);

    const [hasLogo, setHasLogo] = useState(true);
    const [logoVersion, setLogoVersion] = useState(0);
    const [logoUploading, setLogoUploading] = useState(false);
    const [logoError, setLogoError] = useState('');
    const logoInputRef = useRef<HTMLInputElement>(null);

    const [caldav, setCaldav] = useState<CalDAVSettings | null>(null);
    const [caldavForm, setCaldavForm] = useState<CalDAVSettingsInput>(emptyCalDAVForm);
    const [caldavSaving, setCaldavSaving] = useState(false);
    const [caldavError, setCaldavError] = useState('');
    const [caldavMessage, setCaldavMessage] = useState('');
    const [caldavSyncing, setCaldavSyncing] = useState(false);

    const [templates, setTemplates] = useState<DocumentTemplate[]>([]);
    const [templatesError, setTemplatesError] = useState('');
    const [templateForm, setTemplateForm] = useState<{id: string | null} | null>(null);
    const [templateValues, setTemplateValues] = useState<DocumentTemplateInput>(emptyTemplateForm);
    const [savingTemplate, setSavingTemplate] = useState(false);

    const [waStatus, setWaStatus] = useState<ConnectionStatus | null>(null);
    const [waQr, setWaQr] = useState<string | null>(null);
    const [waError, setWaError] = useState('');
    const [waLoggingOut, setWaLoggingOut] = useState(false);
    const [waRestarting, setWaRestarting] = useState(false);
    const [waLib, setWaLib] = useState<WhatsAppLibStatus | null>(null);
    const [waLibError, setWaLibError] = useState('');

    const [reminderSettings, setReminderSettings] = useState<ReminderSettings | null>(null);
    const [reminderSaving, setReminderSaving] = useState(false);
    const [reminderError, setReminderError] = useState('');
    const [reminderSuccess, setReminderSuccess] = useState(false);

    const [birthdaySettings, setBirthdaySettings] = useState<BirthdaySettings | null>(null);
    const [birthdaySaving, setBirthdaySaving] = useState(false);
    const [birthdayError, setBirthdayError] = useState('');
    const [birthdaySuccess, setBirthdaySuccess] = useState(false);

    const [restoreFile, setRestoreFile] = useState<File | null>(null);
    const [restoreConfirmText, setRestoreConfirmText] = useState('');
    const [restoreProgress, setRestoreProgress] = useState<number | null>(null);
    const [restoring, setRestoring] = useState(false);
    const [restoreError, setRestoreError] = useState('');
    const [restoreStaged, setRestoreStaged] = useState(false);
    const [quitting, setQuitting] = useState(false);
    const restoreFileInputRef = useRef<HTMLInputElement>(null);

    useEffect(() => {
        loadWhatsAppStatus();
        whatsappApi.getReminderSettings()
            .then(setReminderSettings)
            .catch((err) => setReminderError(String(err.message ?? err)));
        whatsappApi.getBirthdaySettings()
            .then(setBirthdaySettings)
            .catch((err) => setBirthdayError(String(err.message ?? err)));
        const interval = setInterval(loadWhatsAppStatus, 3000);
        return () => clearInterval(interval);
    }, []);

    function loadWhatsAppStatus() {
        whatsappApi.status()
            .then(setWaStatus)
            .catch((err) => setWaStatus({status: 'offline', reason: String(err.message ?? err)}));
        whatsappApi.qr().then((r) => setWaQr(r.qr)).catch(() => setWaQr(null));
        whatsappApi.libStatus().then(setWaLib).catch(() => {});
    }

    function handleWhatsAppLibUpdate() {
        if (!confirm('Procurar e instalar a versão mais nova da biblioteca do WhatsApp (Baileys)? O WhatsApp fica fora do ar por alguns minutos enquanto ela é compilada e trocada. Se a versão nova não funcionar, o app volta para a atual sozinho.')) return;
        setWaLibError('');
        whatsappApi.libUpdate()
            .then(setWaLib)
            .catch((err) => setWaLibError(String(err.message ?? err)));
    }

    function handleWhatsAppLibRollback() {
        if (!confirm(`Voltar a biblioteca do WhatsApp para a versão anterior (${waLib?.backupVersion ?? ''})?`)) return;
        setWaLibError('');
        whatsappApi.libRollback()
            .then(setWaLib)
            .catch((err) => setWaLibError(String(err.message ?? err)));
    }

    function handleWhatsAppReset() {
        if (!confirm('Desconectar o WhatsApp e gerar um QR code novo? Será preciso escanear o QR code no celular para reconectar.')) return;
        setWaLoggingOut(true);
        setWaError('');
        whatsappApi.resetSession()
            .then(loadWhatsAppStatus)
            .catch((err) => setWaError(String(err.message ?? err)))
            .finally(() => setWaLoggingOut(false));
    }

    function handleWhatsAppRestart() {
        setWaRestarting(true);
        setWaError('');
        whatsappApi.restart()
            .then(loadWhatsAppStatus)
            .catch((err) => setWaError(String(err.message ?? err)))
            .finally(() => setWaRestarting(false));
    }

    function handleSaveReminder(e: React.FormEvent) {
        e.preventDefault();
        if (!reminderSettings) return;
        setReminderSaving(true);
        setReminderError('');
        setReminderSuccess(false);
        whatsappApi.updateReminderSettings(reminderSettings)
            .then((updated) => {
                setReminderSettings(updated);
                setReminderSuccess(true);
            })
            .catch((err) => setReminderError(String(err.message ?? err)))
            .finally(() => setReminderSaving(false));
    }

    function handleSaveBirthday(e: React.FormEvent) {
        e.preventDefault();
        if (!birthdaySettings) return;
        setBirthdaySaving(true);
        setBirthdayError('');
        setBirthdaySuccess(false);
        whatsappApi.updateBirthdaySettings(birthdaySettings)
            .then((updated) => {
                setBirthdaySettings(updated);
                setBirthdaySuccess(true);
            })
            .catch((err) => setBirthdayError(String(err.message ?? err)))
            .finally(() => setBirthdaySaving(false));
    }

    async function handleRestore(e: React.FormEvent) {
        e.preventDefault();
        if (!restoreFile || restoreConfirmText !== 'RESTAURAR') return;
        if (!confirm(
            'Isso vai substituir TODOS os dados atuais (pacientes, agenda, financeiro, prontuários e documentos) ' +
            'pelo conteúdo deste backup. O estado atual fica preservado numa pasta local, mas não acessível pelo ' +
            'app depois disso. Confirma a restauração?',
        )) return;

        setRestoring(true);
        setRestoreError('');
        setRestoreProgress(0);
        try {
            await restoreBackup(restoreFile, setRestoreProgress);
            setRestoreStaged(true);
        } catch (err) {
            setRestoreError(String((err as Error).message ?? err));
        } finally {
            setRestoring(false);
            setRestoreProgress(null);
        }
    }

    function handleQuitNow() {
        setQuitting(true);
        quitApp().catch(() => {
            // o app pode encerrar antes da resposta chegar — não é erro de verdade
        });
    }

    useEffect(() => {
        settingsApi.get()
            .then(setHours)
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
        loadProcedures();
        inventoryApi.listProducts().then(setAllProducts).catch(() => {});
        caldavApi.getSettings()
            .then((s) => {
                setCaldav(s);
                setCaldavForm({enabled: s.enabled, baseUrl: s.baseUrl, username: s.username, password: ''});
            })
            .catch((err) => setCaldavError(String(err.message ?? err)));
        loadTemplates();
    }, []);

    function loadTemplates() {
        documentTemplatesApi.list().then(setTemplates).catch((err) => setTemplatesError(String(err.message ?? err)));
    }

    function openNewTemplateForm() {
        setTemplateForm({id: null});
        setTemplateValues(emptyTemplateForm);
    }

    function openEditTemplateForm(t: DocumentTemplate) {
        setTemplateForm({id: t.id});
        setTemplateValues({title: t.title, body: t.body});
    }

    function handleSaveTemplate(e: React.FormEvent) {
        e.preventDefault();
        if (!templateForm) return;
        setSavingTemplate(true);
        setTemplatesError('');
        const op = templateForm.id
            ? documentTemplatesApi.update(templateForm.id, templateValues)
            : documentTemplatesApi.create(templateValues);
        op.then(() => {
            setTemplateForm(null);
            loadTemplates();
        })
            .catch((err) => setTemplatesError(String(err.message ?? err)))
            .finally(() => setSavingTemplate(false));
    }

    function handleDeleteTemplate(t: DocumentTemplate) {
        if (!confirm(`Excluir o modelo "${t.title}"? Contratos já gerados a partir dele não são afetados.`)) return;
        documentTemplatesApi.remove(t.id).then(loadTemplates).catch((err) => setTemplatesError(String(err.message ?? err)));
    }

    function loadProcedures() {
        proceduresApi.list()
            .then(setProcedures)
            .catch((err) => setProceduresError(String(err.message ?? err)));
    }

    function openNewProcedureForm() {
        setProcedureForm({id: null});
        setProcedureValues(emptyProcedureForm);
        setProcedureLinks([]);
        setLinksError('');
        setLinksSuccess(false);
    }

    function openEditProcedureForm(p: Procedure) {
        setProcedureForm({id: p.id});
        setProcedureValues({
            name: p.name, defaultCost: p.defaultCost, autoTrigger: p.autoTrigger, triggerArch: p.triggerArch,
            marksToothAusente: p.marksToothAusente,
        });
        setLinksError('');
        setLinksSuccess(false);
        procedureProductsApi.list(p.id)
            .then((links) => setProcedureLinks(links.map((l) => ({productId: l.productId, toothNumber: l.toothNumber, quantityPerUse: l.quantityPerUse}))))
            .catch((err) => setLinksError(String(err.message ?? err)));
    }

    function addLinkRow() {
        if (allProducts.length === 0) return;
        const used = new Set(procedureLinks.map((l) => l.productId));
        const next = allProducts.find((p) => !used.has(p.id)) ?? allProducts[0];
        setProcedureLinks([...procedureLinks, {productId: next.id, toothNumber: null, quantityPerUse: 1}]);
    }

    function updateLinkRow(index: number, patch: Partial<ProcedureProductLinkInput>) {
        setProcedureLinks(procedureLinks.map((l, i) => (i === index ? {...l, ...patch} : l)));
    }

    function removeLinkRow(index: number) {
        setProcedureLinks(procedureLinks.filter((_, i) => i !== index));
    }

    function handleSaveLinks(e: React.FormEvent) {
        e.preventDefault();
        if (!procedureForm?.id) return;
        setLinksSaving(true);
        setLinksError('');
        setLinksSuccess(false);
        procedureProductsApi.update(procedureForm.id, procedureLinks)
            .then(() => setLinksSuccess(true))
            .catch((err) => setLinksError(String(err.message ?? err)))
            .finally(() => setLinksSaving(false));
    }

    function handleSaveProcedure(e: React.FormEvent) {
        e.preventDefault();
        if (!procedureForm) return;
        setSavingProcedure(true);
        setProceduresError('');
        const op = procedureForm.id
            ? proceduresApi.update(procedureForm.id, procedureValues)
            : proceduresApi.create(procedureValues);
        op.then(() => {
            setProcedureForm(null);
            loadProcedures();
        })
            .catch((err) => setProceduresError(String(err.message ?? err)))
            .finally(() => setSavingProcedure(false));
    }

    function handleDeleteProcedure(p: Procedure) {
        if (!confirm(`Excluir o procedimento "${p.name}" do catálogo?`)) return;
        proceduresApi.remove(p.id).then(loadProcedures).catch((err) => setProceduresError(String(err.message ?? err)));
    }

    function handleSaveCalDAV(e: React.FormEvent) {
        e.preventDefault();
        setCaldavSaving(true);
        setCaldavError('');
        setCaldavMessage('');
        caldavApi.updateSettings(caldavForm)
            .then((updated) => {
                setCaldav(updated);
                setCaldavForm({enabled: updated.enabled, baseUrl: updated.baseUrl, username: updated.username, password: ''});
                setCaldavMessage(updated.enabled ? 'CalDAV conectado e sincronizado com sucesso.' : 'CalDAV desativado.');
            })
            .catch((err) => setCaldavError(String(err.message ?? err)))
            .finally(() => setCaldavSaving(false));
    }

    function handleSyncNow() {
        setCaldavSyncing(true);
        setCaldavError('');
        setCaldavMessage('');
        caldavApi.syncNow()
            .then((result) => setCaldavMessage(`Sincronizado: ${result.pushed} enviada(s), ${result.imported} recebida(s)/atualizada(s).`))
            .catch((err) => setCaldavError(String(err.message ?? err)))
            .finally(() => setCaldavSyncing(false));
    }

    function handleLogoUpload(e: React.ChangeEvent<HTMLInputElement>) {
        const file = e.target.files?.[0];
        if (!file) return;
        setLogoUploading(true);
        setLogoError('');
        logoApi.upload(file)
            .then(() => {
                setHasLogo(true);
                setLogoVersion((v) => v + 1);
            })
            .catch((err) => setLogoError(String(err.message ?? err)))
            .finally(() => {
                setLogoUploading(false);
                if (logoInputRef.current) logoInputRef.current.value = '';
            });
    }

    function handleLogoRemove() {
        if (!confirm('Remover a logomarca da clínica? Os PDFs voltam a ser gerados sem papel timbrado.')) return;
        setLogoError('');
        logoApi.remove()
            .then(() => {
                setHasLogo(false);
                setLogoVersion((v) => v + 1);
            })
            .catch((err) => setLogoError(String(err.message ?? err)));
    }

    function handleSave(e: React.FormEvent) {
        e.preventDefault();
        if (!hours) return;
        setSaving(true);
        setError('');
        setSuccess(false);
        settingsApi.update(hours)
            .then((updated) => {
                setHours(updated);
                setSuccess(true);
            })
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    if (loading) return <div className="configuracoes-page"><p>Carregando...</p></div>;
    if (!hours) return <div className="configuracoes-page"><p className="patients-error">{error}</p></div>;

    return (
        <div className="configuracoes-page">
            <h2>Papel timbrado</h2>
            <p className="configuracoes-hint">
                A logomarca é aplicada em todo PDF gerado pelo sistema: nítida no canto superior esquerdo e, de
                forma bem clara, esticada como marca d'água de fundo pela folha toda. Use uma imagem PNG com fundo
                transparente para que só a marca apareça no fundo — com fundo sólido, a página toda fica com um
                leve tom da cor de fundo.
            </p>
            <div className="configuracoes-logo">
                {hasLogo && (
                    <img
                        src={`${logoFileUrl}?v=${logoVersion}`}
                        alt="Logomarca da clínica"
                        className="configuracoes-logo-preview"
                        onError={() => setHasLogo(false)}
                    />
                )}
                {!hasLogo && <p className="configuracoes-hint">Nenhuma logomarca configurada ainda.</p>}
                <div className="patient-form-actions">
                    <input
                        type="file" accept=".png,.jpg,.jpeg" ref={logoInputRef}
                        onChange={handleLogoUpload} disabled={logoUploading}
                    />
                    {hasLogo && (
                        <button type="button" className="btn-danger" onClick={handleLogoRemove}>Remover</button>
                    )}
                </div>
                {logoError && <p className="patients-error">{logoError}</p>}
            </div>

            <h2>Horário da clínica</h2>
            <p className="configuracoes-hint">
                Define a grade de horários da Agenda: início, fim, almoço e duração padrão de cada consulta.
            </p>
            <form onSubmit={handleSave} className="patient-form configuracoes-form">
                <div className="patient-form-row">
                    <label>
                        Início do expediente
                        <input
                            type="time"
                            value={hours.startTime}
                            onChange={(e) => setHours({...hours, startTime: e.target.value})}
                        />
                    </label>
                    <label>
                        Fim do expediente
                        <input
                            type="time"
                            value={hours.endTime}
                            onChange={(e) => setHours({...hours, endTime: e.target.value})}
                        />
                    </label>
                </div>
                <div className="patient-form-row">
                    <label>
                        Início do almoço
                        <input
                            type="time"
                            value={hours.lunchStart}
                            onChange={(e) => setHours({...hours, lunchStart: e.target.value})}
                        />
                    </label>
                    <label>
                        Fim do almoço
                        <input
                            type="time"
                            value={hours.lunchEnd}
                            onChange={(e) => setHours({...hours, lunchEnd: e.target.value})}
                        />
                    </label>
                </div>
                <label>
                    Duração da consulta
                    <select
                        value={hours.slotDurationMinutes}
                        onChange={(e) => setHours({...hours, slotDurationMinutes: Number(e.target.value)})}
                    >
                        {DURATION_OPTIONS.map((min) => (
                            <option key={min} value={min}>{min} minutos</option>
                        ))}
                    </select>
                </label>

                {error && <p className="patients-error">{error}</p>}
                {success && <p className="configuracoes-success">Horário salvo com sucesso.</p>}

                <div className="patient-form-actions">
                    <button type="submit" className="btn-primary" disabled={saving}>
                        {saving ? 'Salvando...' : 'Salvar'}
                    </button>
                </div>
            </form>

            <div className="section-header">
                <h2>Tabela de preços</h2>
                <button className="btn-primary" onClick={openNewProcedureForm}>+ Novo procedimento</button>
            </div>
            <p className="configuracoes-hint">
                Procedimentos padrão com valor sugerido, usados para orçar rapidamente direto do odontograma.
            </p>

            {proceduresError && <p className="patients-error">{proceduresError}</p>}
            {procedures.length === 0 ? <p>Nenhum procedimento cadastrado ainda.</p> : (
                <table className="patients-table">
                    <thead>
                        <tr>
                            <th>Nome</th>
                            <th>Valor padrão</th>
                            <th>Gatilho automático</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        {procedures.map((p) => (
                            <tr key={p.id}>
                                <td>{p.name}</td>
                                <td>{formatCents(p.defaultCost)}</td>
                                <td>
                                    {autoTriggerLabels[p.autoTrigger]}
                                    {p.autoTrigger && p.triggerArch && ` (${triggerArchLabels[p.triggerArch]})`}
                                    {p.marksToothAusente && ' · Marca ausente'}
                                </td>
                                <td className="patients-actions">
                                    <button onClick={() => openEditProcedureForm(p)}>Editar</button>
                                    <button className="btn-danger" onClick={() => handleDeleteProcedure(p)}>Excluir</button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}

            {procedureForm && (
                <div className="patient-modal-backdrop" onClick={() => setProcedureForm(null)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>{procedureForm.id ? 'Editar procedimento' : 'Novo procedimento'}</h2>
                        <form onSubmit={handleSaveProcedure} className="patient-form">
                            <label>
                                Nome *
                                <input
                                    type="text" required autoFocus
                                    value={procedureValues.name}
                                    onChange={(e) => setProcedureValues({...procedureValues, name: e.target.value})}
                                />
                            </label>
                            <label>
                                Valor padrão (R$)
                                <input
                                    type="number" step="0.01" min="0"
                                    value={procedureValues.defaultCost / 100}
                                    onChange={(e) => setProcedureValues({...procedureValues, defaultCost: Math.round(Number(e.target.value) * 100)})}
                                />
                            </label>
                            <label>
                                Gatilho automático
                                <select
                                    value={procedureValues.autoTrigger}
                                    onChange={(e) => {
                                        const autoTrigger = e.target.value as ProcedureInput['autoTrigger'];
                                        const canHaveArch = autoTrigger === 'colado' || autoTrigger === 'removido';
                                        setProcedureValues({...procedureValues, autoTrigger, triggerArch: canHaveArch ? procedureValues.triggerArch : ''});
                                    }}
                                >
                                    <option value="">Nenhum</option>
                                    <option value="colado">Bracket colado</option>
                                    <option value="removido">Bracket removido</option>
                                    <option value="manutencao">Manutenção</option>
                                    <option value="mi_colocado">Mini-implante colocado</option>
                                    <option value="mi_removido">Mini-implante removido</option>
                                </select>
                            </label>
                            {(procedureValues.autoTrigger === 'colado' || procedureValues.autoTrigger === 'removido') && (
                                <label>
                                    Arcada
                                    <select
                                        value={procedureValues.triggerArch}
                                        onChange={(e) => setProcedureValues({...procedureValues, triggerArch: e.target.value as ProcedureInput['triggerArch']})}
                                    >
                                        <option value="">Qualquer arcada</option>
                                        <option value="superior">Só arcada superior</option>
                                        <option value="inferior">Só arcada inferior</option>
                                    </select>
                                </label>
                            )}
                            <p className="configuracoes-hint">
                                Se definido, o evento correspondente (marcar bracket colado/removido ou um ponto de
                                mini-implante como colocado/removido no odontograma, ou clicar em "Manutenção
                                realizada") lança e conclui este procedimento automaticamente (com dedução de
                                estoque), mesmo sem orçamento prévio. Pra ter custos diferentes por arcada, cadastre
                                dois procedimentos com o mesmo gatilho de bracket, um pra cada arcada (mini-implante
                                não distingue arcada).
                            </p>
                            <label className="configuracoes-checkbox">
                                <input
                                    type="checkbox"
                                    checked={procedureValues.marksToothAusente}
                                    onChange={(e) => setProcedureValues({...procedureValues, marksToothAusente: e.target.checked})}
                                />
                                Marca o dente como ausente ao concluir (ex: Extração)
                            </label>
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setProcedureForm(null)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={savingProcedure}>Salvar</button>
                            </div>
                        </form>

                        {procedureForm.id && (
                            <div className="configuracoes-procedure-products">
                                <h3>Produtos/materiais usados</h3>
                                <p className="configuracoes-hint">
                                    Deduzidos automaticamente do estoque quando um item de tratamento baseado
                                    neste procedimento é marcado como realizado. Se o produto varia por dente
                                    (ex: cada dente tem seu próprio bracket), cadastre um produto separado por
                                    dente em Estoque e vincule cada um a um dente específico aqui — só o produto
                                    do dente certo será deduzido.
                                </p>
                                {allProducts.length === 0 ? (
                                    <p className="configuracoes-hint">Nenhum produto cadastrado em Estoque ainda.</p>
                                ) : (
                                    <form onSubmit={handleSaveLinks} className="patient-form">
                                        {procedureLinks.map((link, idx) => (
                                            <div className="patient-form-row" key={idx}>
                                                <label>
                                                    Produto
                                                    <select
                                                        value={link.productId}
                                                        onChange={(e) => updateLinkRow(idx, {productId: e.target.value})}
                                                    >
                                                        {allProducts.map((p) => (
                                                            <option key={p.id} value={p.id}>{p.name}</option>
                                                        ))}
                                                    </select>
                                                </label>
                                                <label>
                                                    Dente
                                                    <select
                                                        value={link.toothNumber ?? ''}
                                                        onChange={(e) => updateLinkRow(idx, {toothNumber: e.target.value ? Number(e.target.value) : null})}
                                                    >
                                                        <option value="">Qualquer dente</option>
                                                        {FDI_TEETH.map((tooth) => (
                                                            <option key={tooth} value={tooth}>{tooth}</option>
                                                        ))}
                                                    </select>
                                                </label>
                                                <label>
                                                    Quantidade por uso
                                                    <input
                                                        type="number" min="1"
                                                        value={link.quantityPerUse}
                                                        onChange={(e) => updateLinkRow(idx, {quantityPerUse: Number(e.target.value)})}
                                                    />
                                                </label>
                                                <button type="button" onClick={() => removeLinkRow(idx)}>Remover</button>
                                            </div>
                                        ))}
                                        <button type="button" onClick={addLinkRow}>+ Adicionar produto</button>
                                        {linksError && <p className="patients-error">{linksError}</p>}
                                        {linksSuccess && <p className="configuracoes-success">Produtos vinculados salvos.</p>}
                                        <div className="patient-form-actions">
                                            <button type="submit" className="btn-primary" disabled={linksSaving}>
                                                {linksSaving ? 'Salvando...' : 'Salvar produtos'}
                                            </button>
                                        </div>
                                    </form>
                                )}
                            </div>
                        )}
                    </div>
                </div>
            )}

            <h2>CalDAV</h2>
            <p className="configuracoes-hint">
                Opcional: conecta a Agenda a um servidor CalDAV (ex: Nextcloud) — cada usuário do app ganha seu
                próprio calendário lá, sincronizado nos dois sentidos. Ao ativar pela primeira vez, as consultas já
                cadastradas são atribuídas ao profissional que as criou e enviadas para o calendário dele.
            </p>
            {caldav && (
                <form onSubmit={handleSaveCalDAV} className="patient-form configuracoes-form">
                    <label className="configuracoes-checkbox">
                        <input
                            type="checkbox"
                            checked={caldavForm.enabled}
                            onChange={(e) => setCaldavForm({...caldavForm, enabled: e.target.checked})}
                        />
                        Habilitar sincronização com CalDAV
                    </label>
                    <label>
                        URL base do servidor
                        <input
                            type="text" placeholder="https://nuvem.exemplo.com/remote.php/dav/"
                            value={caldavForm.baseUrl}
                            onChange={(e) => setCaldavForm({...caldavForm, baseUrl: e.target.value})}
                        />
                    </label>
                    <div className="patient-form-row">
                        <label>
                            Usuário
                            <input
                                type="text"
                                value={caldavForm.username}
                                onChange={(e) => setCaldavForm({...caldavForm, username: e.target.value})}
                            />
                        </label>
                        <label>
                            Senha {caldav.hasPassword && '(deixe em branco para manter a atual)'}
                            <input
                                type="password"
                                value={caldavForm.password}
                                onChange={(e) => setCaldavForm({...caldavForm, password: e.target.value})}
                            />
                        </label>
                    </div>

                    {caldavError && <p className="patients-error">{caldavError}</p>}
                    {caldavMessage && <p className="configuracoes-success">{caldavMessage}</p>}

                    <div className="patient-form-actions">
                        {caldav.enabled && (
                            <button type="button" onClick={handleSyncNow} disabled={caldavSyncing}>
                                {caldavSyncing ? 'Sincronizando...' : 'Sincronizar agora'}
                            </button>
                        )}
                        <button type="submit" className="btn-primary" disabled={caldavSaving}>
                            {caldavSaving ? 'Salvando...' : 'Salvar'}
                        </button>
                    </div>
                </form>
            )}

            <h2>WhatsApp</h2>
            <p className="configuracoes-hint">
                Conecta o número de WhatsApp do consultório, usado pelo chat da tela de Mensagens e pelos lembretes
                automáticos de consulta configurados abaixo.
            </p>
            <div className="configuracoes-whatsapp">
                {waStatus?.status === 'connected' && (
                    <p className="configuracoes-success">Conectado como {waStatus.phone}.</p>
                )}
                {waStatus?.status === 'qr' && waQr && (
                    <>
                        <p className="configuracoes-hint">
                            Escaneie o QR code no WhatsApp do celular: Aparelhos conectados → Conectar um aparelho.
                        </p>
                        <img src={waQr} alt="QR code do WhatsApp" className="configuracoes-whatsapp-qr" />
                    </>
                )}
                {waStatus?.status === 'qr' && !waQr && <p className="configuracoes-hint">Gerando QR code...</p>}
                {waStatus?.status === 'connecting' && (
                    <p className="configuracoes-hint">{waStatus.reason ?? 'Conectando...'}</p>
                )}
                {waStatus?.status === 'disconnected' && (
                    <p className="patients-error">
                        Desconectado. {waStatus.reason ?? 'Use Desconectar e gerar novo QR para conectar de novo.'}
                    </p>
                )}
                {waStatus?.status === 'offline' && (
                    <p className="patients-error">{waStatus.reason ?? 'O serviço do WhatsApp não respondeu.'}</p>
                )}
                {waStatus === null && <p className="configuracoes-hint">Verificando o WhatsApp...</p>}
                {waStatus?.status === 'unavailable' && (
                    <p className="patients-error">
                        WhatsApp indisponível nesta instalação — o componente de conexão não foi encontrado.
                    </p>
                )}
                {waStatus && waStatus.status !== 'unavailable' && (
                    <div className="configuracoes-whatsapp-acoes">
                        <button onClick={handleWhatsAppRestart} disabled={waRestarting || waLoggingOut}>
                            {waRestarting ? 'Reiniciando...' : 'Reiniciar serviço'}
                        </button>
                        <button className="btn-danger" onClick={handleWhatsAppReset} disabled={waLoggingOut || waRestarting}>
                            {waLoggingOut ? 'Desconectando...' : 'Desconectar e gerar novo QR'}
                        </button>
                    </div>
                )}
                {waError && <p className="patients-error">{waError}</p>}
                {waStatus && waStatus.status !== 'unavailable' && (
                    <div className="configuracoes-whatsapp-lib">
                        <p className="configuracoes-hint">
                            Biblioteca do WhatsApp (Baileys): {waLib?.currentVersion ?? waStatus.baileysVersion ?? 'versão desconhecida'}.
                            Use o botão abaixo se o WhatsApp parar de funcionar por mudança do próprio WhatsApp.
                        </p>
                        <div className="configuracoes-whatsapp-acoes">
                            <button onClick={handleWhatsAppLibUpdate} disabled={waLib?.state === 'atualizando'}>
                                {waLib?.state === 'atualizando' ? 'Atualizando...' : 'Atualizar biblioteca do WhatsApp'}
                            </button>
                            {waLib?.backupVersion && (
                                <button onClick={handleWhatsAppLibRollback} disabled={waLib?.state === 'atualizando'}>
                                    Voltar à versão anterior ({waLib.backupVersion})
                                </button>
                            )}
                        </div>
                        {waLib?.message && (
                            <p className={waLib.state === 'erro' ? 'patients-error' : 'configuracoes-hint'}>{waLib.message}</p>
                        )}
                        {waLibError && <p className="patients-error">{waLibError}</p>}
                    </div>
                )}
            </div>

            <h2>Lembrete de consulta</h2>
            <p className="configuracoes-hint">
                Mensagem automática enviada por WhatsApp para lembrar o paciente da consulta. Use os placeholders{' '}
                <code>{'{{paciente}}'}</code>, <code>{'{{data}}'}</code>, <code>{'{{hora}}'}</code> e{' '}
                <code>{'{{profissional}}'}</code> no texto — se o app estiver fechado no horário programado, os
                lembretes pendentes são enviados assim que ele for reaberto.
            </p>
            {reminderSettings && (
                <form onSubmit={handleSaveReminder} className="patient-form configuracoes-form">
                    <label className="configuracoes-checkbox">
                        <input
                            type="checkbox"
                            checked={reminderSettings.enabled}
                            onChange={(e) => setReminderSettings({...reminderSettings, enabled: e.target.checked})}
                        />
                        Habilitar lembrete automático
                    </label>
                    <label>
                        Mensagem
                        <textarea
                            rows={4}
                            value={reminderSettings.messageTemplate}
                            onChange={(e) => setReminderSettings({...reminderSettings, messageTemplate: e.target.value})}
                        />
                    </label>
                    <div className="patient-form-row">
                        <label>
                            Horário de envio
                            <input
                                type="time"
                                value={reminderSettings.sendTime}
                                onChange={(e) => setReminderSettings({...reminderSettings, sendTime: e.target.value})}
                            />
                        </label>
                        <label>
                            Dias de antecedência
                            <input
                                type="number" min="0"
                                value={reminderSettings.daysBefore}
                                onChange={(e) => setReminderSettings({...reminderSettings, daysBefore: Number(e.target.value)})}
                            />
                        </label>
                    </div>
                    <label>
                        Envio
                        <select
                            value={reminderSettings.repeatMode}
                            onChange={(e) => setReminderSettings({...reminderSettings, repeatMode: e.target.value as RepeatMode})}
                        >
                            <option value="once">Único</option>
                            <option value="repeat">Repetido</option>
                        </select>
                    </label>
                    {reminderSettings.repeatMode === 'repeat' && (
                        <label>
                            Repetir a cada (dias)
                            <input
                                type="number" min="1"
                                value={reminderSettings.repeatFrequencyDays}
                                onChange={(e) => setReminderSettings({...reminderSettings, repeatFrequencyDays: Number(e.target.value)})}
                            />
                        </label>
                    )}
                    {reminderError && <p className="patients-error">{reminderError}</p>}
                    {reminderSuccess && <p className="configuracoes-success">Configuração de lembrete salva.</p>}
                    <div className="patient-form-actions">
                        <button type="submit" className="btn-primary" disabled={reminderSaving}>
                            {reminderSaving ? 'Salvando...' : 'Salvar'}
                        </button>
                    </div>
                </form>
            )}

            <h2>Mensagem de aniversário</h2>
            <p className="configuracoes-hint">
                Mensagem automática enviada por WhatsApp no aniversário do paciente. Se o app estiver fechado no dia
                certo, a mensagem de atraso é enviada assim que ele for reaberto (até 7 dias depois). Use os
                placeholders <code>{'{{paciente}}'}</code> e <code>{'{{idade}}'}</code> no texto.
            </p>
            {birthdaySettings && (
                <form onSubmit={handleSaveBirthday} className="patient-form configuracoes-form">
                    <label className="configuracoes-checkbox">
                        <input
                            type="checkbox"
                            checked={birthdaySettings.enabled}
                            onChange={(e) => setBirthdaySettings({...birthdaySettings, enabled: e.target.checked})}
                        />
                        Habilitar mensagem automática de aniversário
                    </label>
                    <label>
                        Mensagem (dia certo)
                        <textarea
                            rows={3}
                            value={birthdaySettings.messageTemplate}
                            onChange={(e) => setBirthdaySettings({...birthdaySettings, messageTemplate: e.target.value})}
                        />
                    </label>
                    <label>
                        Mensagem (envio atrasado)
                        <textarea
                            rows={3}
                            value={birthdaySettings.lateMessageTemplate}
                            onChange={(e) => setBirthdaySettings({...birthdaySettings, lateMessageTemplate: e.target.value})}
                        />
                    </label>
                    <label>
                        Horário de envio
                        <input
                            type="time"
                            value={birthdaySettings.sendTime}
                            onChange={(e) => setBirthdaySettings({...birthdaySettings, sendTime: e.target.value})}
                        />
                    </label>
                    {birthdayError && <p className="patients-error">{birthdayError}</p>}
                    {birthdaySuccess && <p className="configuracoes-success">Configuração de aniversário salva.</p>}
                    <div className="patient-form-actions">
                        <button type="submit" className="btn-primary" disabled={birthdaySaving}>
                            {birthdaySaving ? 'Salvando...' : 'Salvar'}
                        </button>
                    </div>
                </form>
            )}

            <div className="section-header">
                <h2>Modelos de Contrato/Termo</h2>
                <button className="btn-primary" onClick={openNewTemplateForm}>+ Novo modelo</button>
            </div>
            <p className="configuracoes-hint">
                Cadastre aqui os textos de contratos e termos de consentimento. Use os placeholders{' '}
                <code>{'{{paciente_nome}}'}</code>, <code>{'{{paciente_cpf}}'}</code>,{' '}
                <code>{'{{paciente_data_nascimento}}'}</code> e <code>{'{{data_atual}}'}</code> no texto — eles são
                substituídos automaticamente pelos dados do paciente ao gerar o documento na aba "Contratos e
                Termos" do prontuário.
            </p>
            {templatesError && <p className="patients-error">{templatesError}</p>}
            {templates.length === 0 ? <p>Nenhum modelo cadastrado ainda.</p> : (
                <table className="patients-table">
                    <thead>
                        <tr>
                            <th>Título</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        {templates.map((t) => (
                            <tr key={t.id}>
                                <td>{t.title}</td>
                                <td className="patients-actions">
                                    <button onClick={() => openEditTemplateForm(t)}>Editar</button>
                                    <button onClick={() => handleDeleteTemplate(t)} className="btn-danger">Excluir</button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}

            {templateForm && (
                <div className="patient-modal-backdrop" onClick={() => setTemplateForm(null)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>{templateForm.id ? 'Editar modelo' : 'Novo modelo'}</h2>
                        <form onSubmit={handleSaveTemplate} className="patient-form">
                            <label>
                                Título *
                                <input
                                    type="text" required autoFocus
                                    value={templateValues.title}
                                    onChange={(e) => setTemplateValues({...templateValues, title: e.target.value})}
                                />
                            </label>
                            <label>
                                Texto *
                                <textarea
                                    required rows={12}
                                    value={templateValues.body}
                                    onChange={(e) => setTemplateValues({...templateValues, body: e.target.value})}
                                />
                            </label>
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setTemplateForm(null)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={savingTemplate}>Salvar</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            <UploadRemotoConfig />

            <AtualizacaoConfig />

            <h2>Restaurar backup</h2>
            <div className="configuracoes-danger-zone">
                <p className="configuracoes-hint">
                    <strong>Atenção:</strong> restaurar um backup substitui <strong>todos</strong> os dados atuais
                    do sistema — pacientes, agenda, financeiro, prontuários e documentos — pelo conteúdo do
                    arquivo <code>.zip</code> selecionado (gerado pelo botão "Backup" no topo da tela). O estado
                    atual é preservado numa pasta local antes de ser substituído, mas não fica acessível pelo app
                    depois disso. Use com cuidado.
                </p>
                {!restoreStaged ? (
                    <form onSubmit={handleRestore} className="patient-form">
                        <label>
                            Arquivo de backup (.zip)
                            <input
                                type="file" accept=".zip" ref={restoreFileInputRef}
                                onChange={(e) => setRestoreFile(e.target.files?.[0] ?? null)}
                                disabled={restoring}
                            />
                        </label>
                        {restoreFile && (
                            <label>
                                Digite RESTAURAR para confirmar
                                <input
                                    type="text"
                                    value={restoreConfirmText}
                                    onChange={(e) => setRestoreConfirmText(e.target.value)}
                                    disabled={restoring}
                                />
                            </label>
                        )}
                        {restoreProgress !== null && <p className="configuracoes-hint">Enviando... {restoreProgress}%</p>}
                        {restoreError && <p className="patients-error">{restoreError}</p>}
                        <div className="patient-form-actions">
                            <button
                                type="submit"
                                className="btn-danger"
                                disabled={!restoreFile || restoreConfirmText !== 'RESTAURAR' || restoring}
                            >
                                {restoring ? 'Restaurando...' : 'Restaurar backup'}
                            </button>
                        </div>
                    </form>
                ) : (
                    <div className="configuracoes-restore-done">
                        <p className="configuracoes-success">
                            Backup validado e pronto. Feche o aplicativo e abra novamente para concluir a
                            restauração.
                        </p>
                        <button type="button" className="btn-danger" onClick={handleQuitNow} disabled={quitting}>
                            {quitting ? 'Fechando...' : 'Fechar o aplicativo agora'}
                        </button>
                    </div>
                )}
            </div>
        </div>
    );
}

export default Configuracoes;
