// Upload de restauração usa XMLHttpRequest (não fetch) para poder reportar
// progresso real de envio via upload.onprogress — o arquivo de backup pode
// ficar grande com muitos documentos anexados ao longo dos anos.
//
// endpoint é parametrizável porque existem duas rotas equivalentes no
// backend: a normal (autenticada, /api/backup/restore, usada em
// Configurações) e a de bootstrap (/api/setup/restore, sem sessão, usada na
// tela de primeiro acesso quando ainda não existe nenhuma conta — ver
// handleBackupRestoreSetup no backend).
function restoreBackupTo(endpoint: string, file: File, onProgress?: (pct: number) => void): Promise<void> {
    return new Promise((resolve, reject) => {
        const formData = new FormData();
        formData.append('file', file);

        const xhr = new XMLHttpRequest();
        xhr.open('POST', endpoint);
        xhr.withCredentials = true;

        xhr.upload.onprogress = (event) => {
            if (event.lengthComputable && onProgress) {
                onProgress(Math.round((event.loaded / event.total) * 100));
            }
        };

        xhr.onload = () => {
            if (xhr.status >= 200 && xhr.status < 300) {
                resolve();
            } else {
                let message = `Erro ${xhr.status}`;
                try {
                    const body = JSON.parse(xhr.responseText);
                    if (body?.error) message = body.error;
                } catch {
                    // resposta sem corpo JSON
                }
                reject(new Error(message));
            }
        };
        xhr.onerror = () => reject(new Error('Falha de rede ao enviar o backup'));

        xhr.send(formData);
    });
}

export function restoreBackup(file: File, onProgress?: (pct: number) => void): Promise<void> {
    return restoreBackupTo('/api/backup/restore', file, onProgress);
}

export function restoreBackupBeforeLogin(file: File, onProgress?: (pct: number) => void): Promise<void> {
    return restoreBackupTo('/api/setup/restore', file, onProgress);
}

export function quitApp(): Promise<void> {
    return fetch('/api/system/quit', {method: 'POST', credentials: 'include'}).then(() => undefined);
}

export function quitAppBeforeLogin(): Promise<void> {
    return fetch('/api/setup/quit', {method: 'POST', credentials: 'include'}).then(() => undefined);
}
