# OdontoArch (tumbleweed)

Aplicativo de gestão de consultório odontológico que roda localmente na sua
máquina: os dados ficam num banco SQLite no próprio computador, sem
telemetria.

Esta é a linha **tumbleweed**: a mesma base do OdontoArch, sem o módulo
fiscal (NFS-e), com três acréscimos:

- **Atualização automática:** ao abrir, o app procura uma versão nova no
  GitHub, compila no próprio computador e troca a versão antiga (Windows e
  Linux).
- **Upload remoto de documentos:** uma página web (em `servidor-upload/`)
  onde a clínica de radiologia envia exames; o app baixa e põe no
  prontuário do paciente.
- **Log local** para troubleshooting, numa pasta fixa.

As únicas conexões que o app abre para fora são essas duas: a consulta ao
GitHub (`api.github.com`, desligável em Configurações → Atualizações) e a
página de upload remoto, se você configurar uma. Fora isso, ele só aceita
conexões de outros computadores da sua rede local (LAN), se você optar por
acessar o app de mais de um dispositivo.

## Instalação (recomendado)

O instalador baixa a última versão publicada, instala as ferramentas de
compilação que a atualização automática usa (Go, Node.js, Wails CLI e, no
Linux, gcc, pkg-config, GTK3 e WebKitGTK 4.1) e compila o app no próprio
computador.

- **Windows:** baixe a pasta `instalador/windows/` e dê dois cliques em
  `instalar.bat` (pede permissão de administrador). Usa o `winget` para
  instalar Go e Node.js; sem `winget`, baixa os instaladores oficiais. O
  app fica em `C:\OdontoArch\app`, com atalhos na Área de Trabalho e no
  Menu Iniciar.
- **Linux:** `bash instalador/linux/instalar.sh` (com seu usuário, não
  root; o `sudo` é pedido para os pacotes do sistema). Funciona com
  pacman, apt, dnf e zypper. O app fica em `~/.local/share/odontoarch/app`,
  com atalho no menu e o comando `odontoarch`.

O log da instalação fica na pasta de logs (abaixo).

## Atualização automática

Alguns segundos depois de abrir, o app consulta a última **Release** do
repositório no GitHub. Se a tag dela for mais nova que a versão em uso,
baixa o código daquela tag, roda `wails build` neste computador (que
compila também o frontend e o sidecar do WhatsApp), testa o binário novo e
troca os executáveis em `C:\OdontoArch\app` ou
`~/.local/share/odontoarch/app`. A versão nova passa a valer quando o app
for fechado e aberto de novo: ele não reinicia sozinho no meio do
atendimento, só mostra um aviso no topo da tela.

O andamento, a versão em uso e um botão "Verificar agora" ficam em
**Configurações → Atualizações**. O registro de cada compilação fica na
pasta de logs, em `atualizacao-<versão>-<data>.log`.

**Para publicar uma versão:** crie uma Release no GitHub com uma tag no
formato `vX.Y.Z` (por exemplo `v1.3.0`), maior que a anterior. Commits sem
Release não chegam às clínicas. Builds feitos à mão (`wails dev`, `wails
build` sem a versão no `-ldflags`) aparecem como versão `dev` e não se
atualizam sozinhos.

## Upload remoto de documentos

A pasta `servidor-upload/` tem a página web e a API que a clínica de
radiologia usa (Go + Postgres, em Docker). Veja `servidor-upload/README.md`
para subir o servidor.

No OdontoArch, em **Configurações → Upload remoto de documentos**, informe o
endereço da página (precisa ser `https://`) e a chave de acesso gerada no
servidor. A partir daí, a cada vez que o app abre:

1. lista os documentos que a radiologia enviou;
2. para cada um, procura o paciente com o mesmo nome (sem diferenciar
   acentos e maiúsculas) e a mesma data de nascimento; se houver exatamente
   um, baixa o arquivo, confere o SHA-256 e anexa aos documentos do
   paciente;
3. abre um diálogo com o que chegou. Ao confirmar, o app confere de novo o
   arquivo gravado no disco e só então pede ao servidor para apagar a cópia
   de lá. "Agora não" mantém tudo no servidor e pergunta de novo na próxima
   vez.

Documentos sem paciente correspondente ficam no servidor e aparecem no
diálogo, para você corrigir o cadastro. O envio manual de documentos no
prontuário continua igual.

## Logs

O app grava um log por dia (guardado por 30 dias), só no computador:

| SO | Pasta |
|---|---|
| Windows | `C:\OdontoArch\logs` |
| Linux | `~/.local/share/odontoarch/logs` |
| macOS | `~/Library/Logs/OdontoArch` |

O log registra início e fim do app, erros, requisições da API que falharam
ou demoraram, sincronizações e atualizações. Ele não registra dado de
paciente (nomes, CPF, telefone, conteúdo clínico, buscas). O caminho também
aparece em Configurações → Atualizações.

## Stack

- **Backend:** Go + [Wails v2](https://wails.io) (janela nativa desktop) +
  servidor HTTP embutido (`net/http`) que serve a mesma interface para a
  janela desktop e para outros computadores da rede local
- **Frontend:** React + TypeScript (Vite)
- **Banco de dados:** SQLite embutido (driver puro-Go
  [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite), sem
  dependência de CGO), com migrations versionadas via
  [goose](https://github.com/pressly/goose)

## Como o acesso pela rede funciona

O app escuta na porta **8420** em todas as interfaces de rede
(`0.0.0.0:8420`). A janela desktop e qualquer navegador em outro computador
da mesma rede local acessam exatamente o mesmo servidor — os dados
(pacientes, agenda, financeiro etc.) são sempre os mesmos, não importa por
onde você está acessando.

Para acessar de outro computador, abra um navegador e digite o endereço IP
da máquina que está rodando o OdontoArch, seguido de `:8420` — por exemplo
`http://192.168.0.10:8420`. Esse endereço aparece no rodapé do próprio app
quando você está logado.

**Login:** no primeiro acesso, qualquer dispositivo (desktop ou navegador)
pode criar a primeira conta (usuário = seu primeiro nome + senha). Depois
disso, todo acesso — local ou pela rede — exige login.

**Segurança:** o tráfego entre os dispositivos na rede local **não é
criptografado** (HTTP simples, sem TLS). Isso é aceitável numa rede
doméstica/clínica confiável, mas não deve ser exposto a redes públicas ou
à internet — o app não foi projetado para isso e não faz (nem deve fazer)
nenhum tipo de port forwarding ou exposição externa. (A página de upload
remoto é um serviço separado, com HTTPS e login próprio; ela não expõe o
app.)

## Build manual (desenvolvimento)

Pré-requisitos: Go 1.24+, Node 18+, [Wails CLI](https://wails.io/docs/gettingstarted/installation) v2.13+.

```bash
wails dev
```

Isso sobe um servidor com hot-reload do frontend e abre a janela do app.

O chat de WhatsApp (`internal/whatsapp`) roda num processo sidecar Node.js
separado (`whatsapp-sidecar/`, usando a biblioteca Baileys). `wails build`
(build de produção) compila o sidecar automaticamente, mas `wails dev` não
— em `wails dev`, o sidecar só é usado se você já tiver rodado `npm install
&& npm run build` dentro de `whatsapp-sidecar/` ao menos uma vez; sem isso,
a feature de Mensagens fica desabilitada com um aviso no log, sem quebrar o
resto do app. Pré-requisito adicional só pra compilar o sidecar: Node.js
20+ (usado apenas na build; o binário final não depende de Node instalado
na máquina do usuário).

## Build de produção (Linux)

O Arch Linux (e distros recentes) não têm mais o pacote `webkit2gtk-4.0`
que o Wails usa por padrão — só o `webkit2gtk-4.1`. Por isso, **todo build
precisa da tag `webkit2_41`**:

```bash
wails build -tags webkit2_41
```

O binário fica em `build/bin/odontoarch`.

## Gerar o AppImage (Linux)

Depois de rodar o `wails build` acima (já inclui o build do sidecar de
WhatsApp):

```bash
build/linux/build-appimage.sh
```

O script baixa o `appimagetool` automaticamente (na primeira vez) e gera
`build/appimage/OdontoArch-x86_64.AppImage`, já com o sidecar de WhatsApp
embutido — continua sendo um único arquivo para o usuário final rodar, sem
precisar instalar Node.js.

**Requisito no sistema onde o AppImage for rodar:** `webkit2gtk-4.1` (ou
`webkit2gtk-4.0` em distros mais antigas) e `libfuse2` precisam estar
instalados — são bibliotecas do sistema, não vêm embutidas no AppImage
(embutir o WebKit inteiro deixaria o pacote gigante e frágil entre
distros). Na grande maioria dos ambientes desktop Linux atuais essas libs
já estão presentes.

## Build para Windows

Cross-compilar de Linux para Windows não é suportado de forma confiável
pelo Wails por causa de dependências específicas do WebView2 — a build
precisa rodar numa máquina Windows real. A tag `-tags webkit2_41` é
específica do WebKitGTK do Linux e **não** entra no build Windows.

Na máquina Windows, a partir do zip do código-fonte (sem
`node_modules`/artefatos de build), dê dois cliques em
`build\windows\build.bat` — ele confere se Go, Node e o Wails CLI estão
instalados (oferecendo instalar o Wails CLI sozinho se faltar), roda o
build completo e no final avisa claramente se deu tudo certo ou não, sem
precisar interpretar o log manualmente.

Isso é só um wrapper em volta do comando de sempre — o `wails build` já
cuida de instalar/compilar o frontend **e** o sidecar de WhatsApp
sozinho, não precisa rodar `npm install`/`npm run build` manual em nenhum
dos dois. Pra rodar direto, sem o script:

```bash
wails build -nsis
```

O `-nsis` gera o instalador usando a configuração já presente em
`build/windows/installer/` (requer o NSIS instalado e no PATH — ver
[nsis.sourceforge.io](https://nsis.sourceforge.io/)). O binário/instalador
ficam em `build/bin/`.

## Onde os dados ficam salvos

| SO | Banco de dados + documentos |
|---|---|
| Linux | `~/.local/share/odontoarch/` |
| Windows | `%APPDATA%\odontoarch\` |
| macOS | `~/Library/Application Support/odontoarch/` |

Dentro dessa pasta:
- `odontoarch.db` — banco SQLite com todos os dados
- `documents/<paciente>/<data>/` — anexos de documentos por paciente
- `whatsapp/session/` — credenciais de autenticação do WhatsApp conectado
  (equivale a estar logado no WhatsApp Web; apagar essa pasta desconecta)
- `whatsapp/media/` — fotos, PDFs e áudios trocados no chat de Mensagens

## Backup manual

Com o app aberto e logado, clique em **Backup** no canto superior direito.
Isso abre o navegador padrão do sistema, que baixa um `.zip` contendo uma
cópia consistente do banco de dados inteiro (`odontoarch.db`) mais todos os
documentos anexados, com a mesma estrutura de pastas — cai na pasta de
downloads configurada nesse navegador (geralmente `~/Downloads`). Guarde
esse `.zip` numa pasta sincronizada (Google Drive, Dropbox etc.) ou onde
preferir — o app não faz backup automático nem envia dados pra lugar
nenhum.

## Restaurar um backup

Em **Configurações → Restaurar backup** (com uma conta já cadastrada), ou
direto na tela de login em **"Já tenho um backup"** (numa instalação nova,
sem nenhuma conta ainda) — selecione o `.zip` gerado pelo Backup acima.
Depois de validado, feche o app e abra de novo: a restauração só é aplicada
no próximo start (nunca com o app já rodando), e o estado anterior é
preservado numa pasta `pre-restore-<data>` dentro da pasta de dados, não é
apagado.

**Não incluído no backup:** a sessão do WhatsApp (`whatsapp/session/`) e as
mídias trocadas no chat (`whatsapp/media/`) ficam de fora do `.zip` — só o
banco de dados (que já guarda o texto das mensagens) e os documentos de
paciente são copiados. Se precisar migrar de máquina, copie essas pastas
manualmente também.

## Dados de teste (seed)

Pra testar o app rapidamente sem cadastrar tudo manualmente:

```bash
./build/bin/odontoarch --seed
```

Cria um usuário de teste (`dentista` / `dentista123`), 3 pacientes, 4
consultas, registros de odontograma, um plano de tratamento com
procedimentos, um pagamento e um recall — só executa se o banco ainda
estiver vazio (não duplica dados em execuções seguintes).

## Timezone e idioma

O app usa o fuso horário do sistema operacional (configurado para
`America/Sao_Paulo` no Brasil) e a interface é inteiramente em português.
