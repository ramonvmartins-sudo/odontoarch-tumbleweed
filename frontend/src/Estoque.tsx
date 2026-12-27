import {useEffect, useState} from 'react';
import {inventoryApi, Product, ProductInput, ProductUsageType, usageTypeLabels, weekdayLabels} from './lib/inventory';
import {apiRequest, openInBrowser} from './lib/api';
import './Estoque.css';

const emptyProductForm: ProductInput = {name: '', usageType: 'unico', unit: 'unidade', currentQuantity: 0, minThreshold: 0};

function isCritical(p: Product): boolean {
    return p.currentQuantity <= p.minThreshold;
}

function Estoque() {
    const [products, setProducts] = useState<Product[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');

    const [productForm, setProductForm] = useState<{id: string | null} | null>(null);
    const [productValues, setProductValues] = useState<ProductInput>(emptyProductForm);
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState('');

    const [stockEntryFor, setStockEntryFor] = useState<Product | null>(null);
    const [stockEntryQty, setStockEntryQty] = useState(0);
    const [stockEntrySaving, setStockEntrySaving] = useState(false);
    const [stockEntryError, setStockEntryError] = useState('');

    const [reportWeekday, setReportWeekday] = useState<number | null>(null);
    const [reportSaving, setReportSaving] = useState(false);
    const [reportError, setReportError] = useState('');
    const [reportSuccess, setReportSuccess] = useState(false);

    const [pdfError, setPdfError] = useState('');

    function load() {
        setLoading(true);
        inventoryApi.listProducts()
            .then(setProducts)
            .catch((err) => setError(String(err.message ?? err)))
            .finally(() => setLoading(false));
    }

    useEffect(() => {
        load();
        inventoryApi.getReportSettings()
            .then((s) => setReportWeekday(s.weekday))
            .catch((err) => setReportError(String(err.message ?? err)));
    }, []);

    function openNewProductForm() {
        setProductForm({id: null});
        setProductValues(emptyProductForm);
        setFormError('');
    }

    function openEditProductForm(p: Product) {
        setProductForm({id: p.id});
        setProductValues({name: p.name, usageType: p.usageType, unit: p.unit, currentQuantity: p.currentQuantity, minThreshold: p.minThreshold});
        setFormError('');
    }

    function handleSaveProduct(e: React.FormEvent) {
        e.preventDefault();
        if (!productForm) return;
        setSaving(true);
        setFormError('');
        const op = productForm.id
            ? inventoryApi.updateProduct(productForm.id, productValues)
            : inventoryApi.createProduct(productValues);
        op.then(() => {
            setProductForm(null);
            load();
        })
            .catch((err) => setFormError(String(err.message ?? err)))
            .finally(() => setSaving(false));
    }

    function handleDeleteProduct(p: Product) {
        if (!confirm(`Excluir o produto "${p.name}" do estoque?`)) return;
        inventoryApi.deleteProduct(p.id).then(load).catch((err) => setError(String(err.message ?? err)));
    }

    function openStockEntryForm(p: Product) {
        setStockEntryFor(p);
        setStockEntryQty(0);
        setStockEntryError('');
    }

    function handleSaveStockEntry(e: React.FormEvent) {
        e.preventDefault();
        if (!stockEntryFor || !stockEntryQty) return;
        setStockEntrySaving(true);
        setStockEntryError('');
        inventoryApi.stockEntry(stockEntryFor.id, stockEntryQty)
            .then(() => {
                setStockEntryFor(null);
                load();
            })
            .catch((err) => setStockEntryError(String(err.message ?? err)))
            .finally(() => setStockEntrySaving(false));
    }

    function handleSaveReportSettings(e: React.FormEvent) {
        e.preventDefault();
        if (reportWeekday === null) return;
        setReportSaving(true);
        setReportError('');
        setReportSuccess(false);
        inventoryApi.updateReportSettings({weekday: reportWeekday})
            .then(() => setReportSuccess(true))
            .catch((err) => setReportError(String(err.message ?? err)))
            .finally(() => setReportSaving(false));
    }

    async function handleOpenPdf(kind: 'consumption' | 'shopping-list') {
        setPdfError('');
        const path = kind === 'consumption' ? '/api/inventory/consumption-pdf/open' : '/api/inventory/shopping-list-pdf/open';
        try {
            const result = await apiRequest<{url?: string; opened?: boolean}>(path, {method: 'POST'});
            if (result.url) openInBrowser(result.url);
        } catch (err) {
            setPdfError(String((err as Error).message ?? err));
        }
    }

    return (
        <div className="estoque-page">
            <div className="section-header">
                <h2>Estoque</h2>
                <button className="btn-primary" onClick={openNewProductForm}>+ Novo produto</button>
            </div>
            <p className="configuracoes-hint">
                Produtos de uso único (ex: bracket) são deduzidos automaticamente ao concluir o procedimento.
                Produtos de múltiplos usos (ex: resina, fio) só são deduzidos quando o profissional confirma, ao
                concluir o procedimento, que estão próximos do fim.
            </p>

            {error && <p className="patients-error">{error}</p>}
            {loading ? <p>Carregando...</p> : products.length === 0 ? <p>Nenhum produto cadastrado ainda.</p> : (
                <table className="patients-table">
                    <thead>
                        <tr>
                            <th>Produto</th>
                            <th>Tipo de uso</th>
                            <th>Estoque atual</th>
                            <th>Mínimo</th>
                            <th>Unidade</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>
                        {products.map((p) => (
                            <tr key={p.id}>
                                <td>
                                    {p.name}
                                    {isCritical(p) && <span className="estoque-badge-critical">crítico</span>}
                                </td>
                                <td>{usageTypeLabels[p.usageType as ProductUsageType]}</td>
                                <td>{p.currentQuantity}</td>
                                <td>{p.minThreshold}</td>
                                <td>{p.unit}</td>
                                <td className="patients-actions">
                                    <button onClick={() => openStockEntryForm(p)}>Dar entrada</button>
                                    <button onClick={() => openEditProductForm(p)}>Editar</button>
                                    <button className="btn-danger" onClick={() => handleDeleteProduct(p)}>Excluir</button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
            )}

            <h2>Relatórios</h2>
            <div className="patient-form-row">
                {reportWeekday !== null && (
                    <form onSubmit={handleSaveReportSettings} className="patient-form configuracoes-form">
                        <label>
                            Dia da semana para gerar o relatório de consumo
                            <select value={reportWeekday} onChange={(e) => setReportWeekday(Number(e.target.value))}>
                                {weekdayLabels.map((label, idx) => (
                                    <option key={idx} value={idx}>{label}</option>
                                ))}
                            </select>
                        </label>
                        {reportError && <p className="patients-error">{reportError}</p>}
                        {reportSuccess && <p className="configuracoes-success">Configuração salva com sucesso.</p>}
                        <div className="patient-form-actions">
                            <button type="submit" className="btn-primary" disabled={reportSaving}>
                                {reportSaving ? 'Salvando...' : 'Salvar'}
                            </button>
                        </div>
                    </form>
                )}
            </div>

            <div className="estoque-pdf-actions">
                <button onClick={() => handleOpenPdf('consumption')}>Gerar relatório de consumo (PDF)</button>
                <button onClick={() => handleOpenPdf('shopping-list')}>Gerar lista de compras (PDF)</button>
            </div>
            {pdfError && <p className="patients-error">{pdfError}</p>}

            {productForm && (
                <div className="patient-modal-backdrop" onClick={() => setProductForm(null)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>{productForm.id ? 'Editar produto' : 'Novo produto'}</h2>
                        <form onSubmit={handleSaveProduct} className="patient-form">
                            <label>
                                Nome *
                                <input
                                    type="text" required autoFocus
                                    value={productValues.name}
                                    onChange={(e) => setProductValues({...productValues, name: e.target.value})}
                                />
                            </label>
                            <label>
                                Tipo de uso
                                <select
                                    value={productValues.usageType}
                                    onChange={(e) => setProductValues({...productValues, usageType: e.target.value as ProductUsageType})}
                                >
                                    <option value="unico">Uso único (deduzido na hora)</option>
                                    <option value="multiplo">Múltiplos usos (pergunta se está acabando)</option>
                                </select>
                            </label>
                            <div className="patient-form-row">
                                <label>
                                    Unidade
                                    <input
                                        type="text" placeholder="unidade, rolo, tubo, caixa..."
                                        value={productValues.unit}
                                        onChange={(e) => setProductValues({...productValues, unit: e.target.value})}
                                    />
                                </label>
                                <label>
                                    Estoque inicial
                                    <input
                                        type="number" min="0"
                                        value={productValues.currentQuantity}
                                        onChange={(e) => setProductValues({...productValues, currentQuantity: Number(e.target.value)})}
                                    />
                                </label>
                            </div>
                            <label>
                                Estoque mínimo (dispara alerta)
                                <input
                                    type="number" min="0"
                                    value={productValues.minThreshold}
                                    onChange={(e) => setProductValues({...productValues, minThreshold: Number(e.target.value)})}
                                />
                            </label>
                            {formError && <p className="patients-error">{formError}</p>}
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setProductForm(null)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={saving}>Salvar</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {stockEntryFor && (
                <div className="patient-modal-backdrop" onClick={() => setStockEntryFor(null)}>
                    <div className="patient-modal" onClick={(e) => e.stopPropagation()}>
                        <h2>Dar entrada em estoque — {stockEntryFor.name}</h2>
                        <form onSubmit={handleSaveStockEntry} className="patient-form">
                            <label>
                                Quantidade a adicionar
                                <input
                                    type="number" min="1" autoFocus
                                    value={stockEntryQty}
                                    onChange={(e) => setStockEntryQty(Number(e.target.value))}
                                />
                            </label>
                            {stockEntryError && <p className="patients-error">{stockEntryError}</p>}
                            <div className="patient-form-actions">
                                <button type="button" onClick={() => setStockEntryFor(null)}>Cancelar</button>
                                <button type="submit" className="btn-primary" disabled={stockEntrySaving || !stockEntryQty}>
                                    Confirmar
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}

export default Estoque;
