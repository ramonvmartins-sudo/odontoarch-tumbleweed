# Servidor de upload remoto do OdontoArch

Página web onde a clínica de radiologia envia exames de pacientes, e API que
o OdontoArch usa para baixá-los. Go + Postgres, em Docker.

## Como funciona

- A clínica entra com um **login único** (usuário + senha definidos no
  `.env`), informa **nome completo** e **data de nascimento** do paciente e
  envia um ou mais arquivos (PDF, JPEG, PNG ou GIF, os mesmos tipos que o
  prontuário aceita). A página lista o que ainda não foi baixado pelo
  consultório e deixa a clínica excluir um envio feito por engano.
- Cada arquivo fica em `dados/arquivos/<uuid>`; nome do paciente, data de
  nascimento, nome do arquivo, tamanho e SHA-256 ficam no Postgres.
- O OdontoArch usa uma **chave de acesso** própria (só o SHA-256 dela fica
  no servidor) para:
  - `GET /api/v1/documentos`: listar os pendentes;
  - `GET /api/v1/documentos/{id}/arquivo`: baixar um arquivo;
  - `DELETE /api/v1/documentos/{id}?sha256=...`: apagar depois da
    confirmação do usuário. O servidor só apaga se o hash informado for
    igual ao do arquivo guardado.
- Depois de apagado, não sobra nada do envio no servidor (nem o arquivo,
  nem o nome do paciente).

Segurança: senha da clínica com bcrypt, sessão em cookie `HttpOnly`,
`Secure` e `SameSite=Strict`, proteção CSRF nos formulários, bloqueio de 15
minutos depois de 5 tentativas erradas de login (por IP), tipo de arquivo
conferido pelo conteúdo e não pela extensão, e cabeçalhos de segurança
(CSP, `X-Frame-Options`, `no-store`). O log registra só método, caminho e
status: nenhum dado de paciente.

O app não faz HTTPS sozinho: ele foi feito para ficar atrás de um proxy
reverso com certificado (nginx, Caddy, Traefik). Não exponha a porta dele
direto na internet.

## Subir

```bash
cd servidor-upload
cp .env.exemplo .env && chmod 600 .env
# 1. preencha POSTGRES_PASSWORD (openssl rand -hex 24)
# 2. gere o hash da senha da clínica e cole em CLINICA_SENHA_HASH
#    (no .env, troque cada $ do hash por $$):
echo -n 'senha-da-clinica' | docker compose run --rm -T app gerar-senha
# 3. gere a chave do OdontoArch: a primeira linha vai no OdontoArch, a
#    segunda em ODONTOARCH_CHAVE_SHA256
docker compose run --rm app gerar-chave
# 4. pasta dos arquivos, com o dono definido em APP_UID_GID
mkdir -p dados/arquivos && sudo chown 65534:65534 dados/arquivos
docker compose up -d --build
```

## Proxy reverso (exemplo com nginx)

O contêiner `odontoarch-upload` escuta na porta 8080 da rede do Docker
`odontoarch-upload_default`. Ligue o nginx a essa rede e crie um `server`:

```nginx
server {
    listen 8093 ssl;
    server_name seu.dominio;

    ssl_certificate     /etc/nginx/certs/seu.dominio.crt;
    ssl_certificate_key /etc/nginx/certs/seu.dominio.key;

    client_max_body_size 210m;   # um pouco acima de LIMITE_ENVIO_MB
    proxy_request_buffering off;  # o upload vai direto para o app

    location / {
        proxy_pass http://odontoarch-upload:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-Proto https;
        proxy_read_timeout 600s;
        proxy_send_timeout 600s;
    }
}
```

No OdontoArch, em Configurações → Upload remoto de documentos, use
`https://seu.dominio:8093` e a chave gerada no passo 3.

## Backup

Para não perder envios ainda não baixados, guarde `dados/postgres` e
`dados/arquivos` juntos (de preferência com os contêineres parados), ou use
`docker compose exec db pg_dump -U odontoarch_upload odontoarch_upload` mais
uma cópia de `dados/arquivos`.
