const BASE_URL = '';

export async function apiRequest<T>(path: string, options?: RequestInit): Promise<T> {
    const res = await fetch(`${BASE_URL}${path}`, {
        credentials: 'include',
        headers: {'Content-Type': 'application/json'},
        ...options,
    });

    if (!res.ok) {
        let message = `Erro ${res.status}`;
        try {
            const body = await res.json();
            if (body?.error) message = body.error;
        } catch {
            // resposta sem corpo JSON
        }
        throw new Error(message);
    }

    if (res.status === 204) {
        return undefined as T;
    }
    return res.json() as Promise<T>;
}

export interface AuthStatus {
    hasUser: boolean;
}

export interface AuthUser {
    username: string;
}

export interface NetworkInfo {
    port: number;
    ips: string[];
}

// openInBrowser abre uma URL do próprio servidor no navegador padrão do
// sistema. Usado para PDFs: o WebView desktop do Wails bloqueia a abertura
// de novas janelas (target="_blank" não funciona), então usamos a API nativa
// do runtime (window.runtime.BrowserOpenURL) quando disponível. Quando o app
// é acessado por um navegador comum (ex: pela rede local), essa API não
// existe e cai para um window.open normal.
export function openInBrowser(path: string): void {
    const url = `${window.location.origin}${path}`;
    const wailsRuntime = (window as unknown as {runtime?: {BrowserOpenURL?: (url: string) => void}}).runtime;
    if (wailsRuntime?.BrowserOpenURL) {
        wailsRuntime.BrowserOpenURL(url);
    } else {
        window.open(url, '_blank', 'noopener,noreferrer');
    }
}

export const api = {
    authStatus: () => apiRequest<AuthStatus>('/api/auth/status'),
    setup: (username: string, password: string) =>
        apiRequest<AuthUser>('/api/auth/setup', {method: 'POST', body: JSON.stringify({username, password})}),
    login: (username: string, password: string) =>
        apiRequest<AuthUser>('/api/auth/login', {method: 'POST', body: JSON.stringify({username, password})}),
    logout: () => apiRequest<void>('/api/auth/logout', {method: 'POST'}),
    me: () => apiRequest<AuthUser>('/api/auth/me'),
    networkInfo: () => apiRequest<NetworkInfo>('/api/network/info'),
};
