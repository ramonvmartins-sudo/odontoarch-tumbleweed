import {apiRequest} from './api';

export type ProductUsageType = 'unico' | 'multiplo';

export interface Product {
    id: string;
    name: string;
    usageType: ProductUsageType;
    unit: string;
    currentQuantity: number;
    minThreshold: number;
    createdAt: string;
    updatedAt: string;
}

export type ProductInput = Pick<Product, 'name' | 'usageType' | 'unit' | 'currentQuantity' | 'minThreshold'>;

export const usageTypeLabels: Record<ProductUsageType, string> = {
    unico: 'Uso único',
    multiplo: 'Múltiplos usos',
};

export interface ProcedureProductLink {
    procedureId: string;
    productId: string;
    productName: string;
    usageType: ProductUsageType;
    unit: string;
    // Quando preenchido, restringe este vínculo a um dente específico (ex:
    // "Bracket dente 14" só é deduzido do estoque quando o procedimento é
    // concluído no dente 14) — null vale para qualquer dente.
    toothNumber: number | null;
    quantityPerUse: number;
}

export type ProcedureProductLinkInput = Pick<ProcedureProductLink, 'productId' | 'toothNumber' | 'quantityPerUse'>;

export interface InventoryReportSettings {
    weekday: number; // 0 = domingo .. 6 = sábado
}

export const weekdayLabels = ['Domingo', 'Segunda-feira', 'Terça-feira', 'Quarta-feira', 'Quinta-feira', 'Sexta-feira', 'Sábado'];

interface OpenPdfResult {
    url?: string;
    opened?: boolean;
}

export const inventoryApi = {
    listProducts: () => apiRequest<Product[]>('/api/inventory/products'),
    createProduct: (p: ProductInput) => apiRequest<Product>('/api/inventory/products', {method: 'POST', body: JSON.stringify(p)}),
    updateProduct: (id: string, p: ProductInput) =>
        apiRequest<Product>(`/api/inventory/products/${id}`, {method: 'PUT', body: JSON.stringify(p)}),
    deleteProduct: (id: string) => apiRequest<void>(`/api/inventory/products/${id}`, {method: 'DELETE'}),
    stockEntry: (id: string, quantity: number) =>
        apiRequest<void>(`/api/inventory/products/${id}/stock-entry`, {method: 'POST', body: JSON.stringify({quantity})}),
    // Produtos em nível crítico — só deve ser chamado depois de encerrar um
    // atendimento (agendamento marcado como concluída), nunca durante.
    alerts: () => apiRequest<Product[]>('/api/inventory/alerts'),
    getReportSettings: () => apiRequest<InventoryReportSettings>('/api/inventory/report-settings'),
    updateReportSettings: (s: InventoryReportSettings) =>
        apiRequest<InventoryReportSettings>('/api/inventory/report-settings', {method: 'PUT', body: JSON.stringify(s)}),
    openConsumptionPdf: () => apiRequest<OpenPdfResult>('/api/inventory/consumption-pdf/open', {method: 'POST'}),
    openShoppingListPdf: () => apiRequest<OpenPdfResult>('/api/inventory/shopping-list-pdf/open', {method: 'POST'}),
};

export const procedureProductsApi = {
    list: (procedureId: string) => apiRequest<ProcedureProductLink[]>(`/api/procedures/${procedureId}/products`),
    update: (procedureId: string, links: ProcedureProductLinkInput[]) =>
        apiRequest<ProcedureProductLink[]>(`/api/procedures/${procedureId}/products`, {method: 'PUT', body: JSON.stringify(links)}),
};
