# grimoire

Uma CLI para baixar os ebooks que você comprou na Manning, Pragprog, Casa do Código e Humble Bundle para uma biblioteca local.

Construída com Go e as ferramentas da [Charmbracelet](https://github.com/charmbracelet).

## Requisitos

- Go 1.25+
- Chromium ou Google Chrome (usado pelos scrapers da Pragprog e da Casa do Código via [Rod](https://github.com/go-rod/rod))

## Instalação

**Binários pré-compilados** (recomendado — Linux, macOS, Windows; amd64 e arm64) são anexados a cada [release do GitHub](https://github.com/carloslimasis/grimoire/releases). Baixe o arquivo para seu SO/arquitetura, extraia e mova o `grimoire` para algum lugar no seu `$PATH`.

**A partir do código-fonte:**

```sh
go install github.com/carloslimasis/grimoire@latest
```

ou:

```sh
git clone https://github.com/carloslimasis/grimoire
cd grimoire
make build
```

## Setup inicial

Depois de instalar (veja acima), o resto é uma execução do wizard mais uma verificação rápida.

### 1. Reúna o que você vai precisar

O wizard pergunta plataforma por plataforma; você pode deixar qualquer pergunta em branco para pular uma plataforma que não usa.

| Plataforma | O que ter em mãos |
|---|---|
| **Manning** | O email + senha que você usa para logar em manning.com. |
| **Pragprog** | O email + senha que você usa para logar em pragprog.com. |
| **Casa do Código** | Seu email + o **número de pedido da sua primeira compra** (ele funciona como a senha, e pode ser mudado depois no portal da biblioteca em `biblioteca.casadocodigo.com.br/painel`). |
| **Humble Bundle** | Uma **chave de pedido** por bundle, mais o **cookie de sessão** `_simpleauth_sess`. Veja abaixo. |
| **Leanpub** | A string completa de cookie da sua sessão autenticada no navegador (parecido com a Humble Bundle). Veja abaixo. |

**Chaves de pedido da Humble Bundle** — abra `humblebundle.com/home/orders` logado. Clique em cada bundle que quer sincronizar; a URL vira `…/downloads?key=AbCdEfGhIjKlMnOp`. Esse `AbCdEfGhIjKlMnOp` é uma chave de pedido. Repita para cada bundle.

**Cookie de sessão da Humble Bundle** — logue em `humblebundle.com` no navegador, abra o DevTools (F12), vá em **Application → Cookies → `https://www.humblebundle.com`** e copie o valor de `_simpleauth_sess`. O cookie normalmente dura meses, então isso é um passo raro. Quando ele expira você verá um erro 401 claro do grimoire e basta refazer esse único passo.

**Cookie da Leanpub** — o formulário de login da Leanpub é protegido por reCAPTCHA e sua API é apenas do autor, então o grimoire usa o mesmo modelo de colar-cookie da Humble Bundle. Logue em `leanpub.com` no navegador, abra o DevTools (F12) e ou copie cada cookie em **Application → Cookies → `leanpub.com`** para uma string `name=value; name=value; …`, ou clique com o botão direito na requisição `/library` na aba Network e escolha **Copy → Copy as cURL** para pegar o cabeçalho `cookie:` inteiro. Cole o resultado como `cookie` sob `[leanpub]` em `credentials.toml`. O cookie normalmente dura meses; quando expira o `grimoire doctor` reporta e o próximo sync falha de forma clara.

### 2. Rode o wizard

```sh
grimoire config set-credentials
```

Numa sessão de desktop este é o único comando de que você precisa — o wizard percorre cada plataforma. Valores sensíveis (senhas, o número de pedido da Casa do Código, o cookie de sessão da Humble Bundle) vão para o seu **keychain do SO** sob o nome de serviço `grimoire`:

- **Linux**: Secret Service (GNOME Keyring / KWallet). Sua sessão de desktop normalmente o desbloqueia no login; se não, você verá um prompt de desbloqueio único.
- **macOS**: Keychain.
- **Windows**: Credential Manager.

Identificadores não sensíveis (emails, chaves de pedido da Humble Bundle) vão para `~/.config/grimoire/credentials.toml` (modo 0600). Se o keychain não estiver disponível — ex.: uma sessão SSH headless — o wizard imprime um aviso e cai para gravar esses segredos em `credentials.toml` como texto puro.

> Já tinha credenciais em `credentials.toml` em texto puro de uma versão anterior? Rode `grimoire config migrate-to-keychain` uma vez para movê-las.

### 3. Verifique

```sh
grimoire config show          # o que está configurado
grimoire list manning         # confirma um login real sem baixar
```

### 4. Baixe

```sh
grimoire sync                          # tudo de toda plataforma configurada
grimoire sync manning                  # só uma plataforma
grimoire sync humble-bundle --force    # re-baixa mesmo que os arquivos existam
```

Os livros caem em `~/Books/grimoire/{platform}/{title}.{ext}` por padrão. Livros já baixados são pulados a menos que você passe `--force`. Downloads que falham são repetidos até 3× com backoff exponencial e reportados num resumo ao final — o sync não aborta.

## Rodando em uma agenda

O jeito mais fácil de nunca perder uma nova compra é deixar o seu SO rodar `grimoire sync` para você. Semanal é a cadência recomendada — pega novos bundles e atualizações da Manning com no máximo 7 dias de atraso, e fica bem abaixo de qualquer território de rate-limit nas plataformas.

Encontre primeiro o caminho absoluto do seu binário instalado:

```sh
which grimoire
```

Use esse caminho nos templates abaixo.

> Syncs agendados rodam em silêncio — falhas (um cookie de sessão da Humble Bundle expirado, uma mudança de credencial da Manning) não chegam até você a menos que verifique os logs. Combine isso com `grimoire doctor` (encadeado como `grimoire doctor && grimoire sync` para que uma auth quebrada aborte a execução com um log claro) e `grimoire status` para visibilidade. Notificações pós-sync já foram implementadas — veja `docs/ROADMAP.md`.

### Linux — timer `systemd --user`

Crie `~/.config/systemd/user/grimoire-sync.service`:

```ini
[Unit]
Description=grimoire sync (download new ebook purchases)
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
ExecStart=/home/you/go/bin/grimoire sync
```

Crie `~/.config/systemd/user/grimoire-sync.timer`:

```ini
[Unit]
Description=Weekly grimoire sync

[Timer]
OnCalendar=Sun 03:00
Persistent=true

[Install]
WantedBy=timers.target
```

Habilite:

```sh
systemctl --user daemon-reload
systemctl --user enable --now grimoire-sync.timer
systemctl --user list-timers grimoire-sync.timer   # confirma que está agendado
```

Os logs caem em `journalctl --user -u grimoire-sync.service`. Para disparar uma execução sob demanda: `systemctl --user start grimoire-sync.service`.

Num **servidor headless**, rode também `sudo loginctl enable-linger $USER` para que o timer dispare quando você não estiver logado. Num desktop normal isso é desnecessário.

### macOS — agente `launchd`

Crie `~/Library/LaunchAgents/com.grimoire.sync.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.grimoire.sync</string>
  <key>ProgramArguments</key>
  <array>
    <string>/Users/you/go/bin/grimoire</string>
    <string>sync</string>
  </array>
  <key>StartCalendarInterval</key>
  <dict>
    <key>Weekday</key><integer>0</integer>
    <key>Hour</key><integer>3</integer>
    <key>Minute</key><integer>0</integer>
  </dict>
  <key>StandardOutPath</key>
  <string>/Users/you/Library/Logs/grimoire-sync.log</string>
  <key>StandardErrorPath</key>
  <string>/Users/you/Library/Logs/grimoire-sync.log</string>
</dict>
</plist>
```

Carregue:

```sh
launchctl load ~/Library/LaunchAgents/com.grimoire.sync.plist
launchctl list | grep grimoire                  # confirma que está registrado
```

Para disparar uma execução sob demanda: `launchctl start com.grimoire.sync`.

### Windows — Task Scheduler

No PowerShell, rode como seu usuário (sem necessidade de admin para uma tarefa com escopo de usuário):

```powershell
$action  = New-ScheduledTaskAction -Execute "$env:USERPROFILE\go\bin\grimoire.exe" -Argument "sync"
$trigger = New-ScheduledTaskTrigger -Weekly -DaysOfWeek Sunday -At 3am
Register-ScheduledTask -TaskName "grimoire-sync" -Action $action -Trigger $trigger -Description "Weekly grimoire sync"
```

Para disparar uma execução sob demanda: `Start-ScheduledTask -TaskName "grimoire-sync"`.

### Ressalvas para execuções agendadas

- **Não passe `--force`** no comando agendado — ele re-baixa tudo a cada execução, martela as plataformas e desperdiça banda.
- **O cookie de sessão da Humble Bundle expira a cada poucos meses.** Quando isso acontece, o sync agendado falha para essa plataforma e as outras continuam funcionando. Rode `grimoire doctor` periodicamente (ou encadeie-o antes do sync, veja acima) para pegar um cookie expirado antes da próxima execução agendada; as notificações pós-sync já foram implementadas (`docs/ROADMAP.md` item 4).
- **Não conte com o timer rodando enquanto o laptop está suspenso.** O `Persistent=true` do `systemd` e o `StartCalendarInterval` do launchd ambos recuperam execuções perdidas após o wake; o Windows Task Scheduler também, com as configurações padrão. Mas a execução ainda precisa que a máquina esteja acordada tempo suficiente para terminar.

## Comandos

### `grimoire sync [platform]`

Baixa todos os ebooks comprados que ainda não estão em disco. Plataformas: `manning`, `pragprog`, `casa-do-codigo`, `humble-bundle`.

```sh
grimoire sync                   # todas as plataformas configuradas
grimoire sync manning           # só uma plataforma
grimoire sync humble-bundle --force  # re-baixa mesmo que os arquivos existam
```

**Flags**

| Flag | Descrição |
|------|-------------|
| `--force` | Re-baixa livros que já existem em disco |

### `grimoire list [platform]`

Lista seus ebooks comprados e seus formatos disponíveis sem baixar.

```sh
grimoire list
grimoire list pragprog
grimoire list --verbose          # mostra progresso passo a passo (debug)
```

### `grimoire status`

Snapshot read-only do setup atual. Imprime os diretórios de config e biblioteca resolvidos, os formatos configurados e as contagens de livros por plataforma mais o horário de download mais recente inferido dos mtimes dos arquivos. Não toca a rede — use `grimoire doctor` para uma checagem de auth ao vivo. Para a Humble Bundle, também reporta o número de chaves de pedido e se o cookie de sessão está setado.

```sh
grimoire status
```

### `grimoire doctor`

Verifica se o grimoire está saudável. Imprime uma linha por checagem (estilo `nginx -t`) e sai com código 0 quando nenhuma checagem falha, 1 caso contrário. Projetado para ser encadeado como `grimoire doctor && grimoire sync` em execuções agendadas.

```sh
grimoire doctor          # rápido: checagens só-HTTP (~1s)
grimoire doctor --deep   # também roda o login por browser da Pragprog e da Casa do Código (~10-20s)
```

| Checagem | Padrão | `--deep` |
|---|---|---|
| Manning | login CAS completo (auth real) | igual |
| Pragprog | credenciais presentes | login por browser completo |
| Casa do Código | credenciais presentes | login por browser completo |
| Humble Bundle | pinga a primeira chave de pedido (auth real) | igual |
| Chromium no `$PATH` | sempre | sempre |
| `credentials.toml` modo 0600 | sempre (pulado no Windows) | sempre |

Uma linha `[WARN]` (ex.: Chromium ausente, modo de arquivo mais frouxo que 0600) *não* dispara uma saída não-zero — só `[FAIL]` dispara.

### `grimoire config set-credentials`

Prompt interativo para setar as credenciais de login de cada plataforma. Valores sensíveis (senhas, o número de pedido da Casa do Código, o cookie de sessão da Humble Bundle) são armazenados no seu **keychain do SO** sob o nome de serviço `grimoire` — Secret Service no Linux (GNOME Keyring / KWallet), Keychain no macOS, Credential Manager no Windows. Identificadores não sensíveis (emails, chaves de pedido da Humble Bundle) são gravados em `~/.config/grimoire/credentials.toml` (modo 0600).

Se o keychain não estiver disponível (sessão SSH headless sem um Secret Service rodando, etc.), os segredos são gravados em `credentials.toml` como fallback e o wizard imprime um aviso nomeando as plataformas que caíram para o arquivo. Credenciais existentes em texto puro em `credentials.toml` continuam funcionando como fallback na leitura — você pode optar pelo keychain a qualquer momento rodando `set-credentials` de novo.

### `grimoire config show`

Imprime a configuração atual e quais plataformas estão configuradas (as credenciais não são mostradas por inteiro).

### `grimoire --version`

Imprime a versão de build. Preenchida no momento do build a partir de `git describe`; `dev` quando compilado sem `make`.

### `grimoire config migrate-to-keychain`

Helper único para usuários migrando de um grimoire mais antigo que armazenava segredos em texto puro. Lê o `credentials.toml` existente, grava os campos sensíveis no keychain do SO e reescreve o arquivo com esses campos em branco. Seguro de re-rodar; identificadores não secretos (emails, chaves de pedido) não são tocados.

## Configuração

O grimoire lê dois arquivos do seu diretório de config, resolvido por SO via `os.UserConfigDir()`:

| SO | Diretório de config |
|---|---|
| Linux | `~/.config/grimoire/` |
| macOS | `~/Library/Application Support/grimoire/` |
| Windows | `%APPDATA%\grimoire\` |

Os caminhos neste README estão escritos em forma Unix por brevidade; substitua pela localização correspondente no seu SO. No Windows o binário é `grimoire.exe`.

Dentro desse diretório:

### `config.toml`

```toml
# Formatos a baixar para cada livro. O grimoire busca todo formato listado que o
# livro oferece, então isto pega tanto EPUB quanto PDF quando disponíveis. Liste
# um único formato (ex.: ["epub"]) para manter um arquivo por livro.
formats = ["epub", "pdf"]

# Onde os livros são salvos: {library_dir}/{platform}/{title}.{ext}
library_dir = "/home/you/Books/grimoire"

# Segundos a esperar entre requisições a cada plataforma.
delay_between_requests_seconds = 2

# Re-baixa um livro quando a plataforma tem uma Edition mais nova que a cópia em
# disco (só Manning por enquanto; outras plataformas mantêm "pular se o arquivo
# existe"). Desligado por padrão. Veja "Detecção de Edition" abaixo.
edition_detection = false

# O que fazer quando uma Edition mais nova é encontrada e edition_detection está ligado:
#   "overwrite"   (padrão) substitui o arquivo local
#   "report-only" deixa o arquivo, só reporta no resumo
#   "keep-both"   arquiva o antigo como Title.YYYY-MM-DD.ext, busca o novo
update_policy = "overwrite"

# Opcional. Faz POST de um resumo de uma linha para um canal quando o sync termina.
# Vazio (o padrão) desabilita notificações. A v1 só conhece o ntfy.sh —
# crie um tópico em https://ntfy.sh e cole a URL dele abaixo.
[notifications]
channel = "https://ntfy.sh/your-private-topic"
```

Todos os campos são opcionais — os valores acima são os padrões.

Quando `notifications.channel` está setado, todo `grimoire sync` faz POST de um resumo de uma linha para essa URL. Execuções com downloads ou falhas enviam na prioridade padrão do canal; execuções silenciosas (nada baixado, nada falhou) enviam na prioridade **low** para que você possa mutar os tiques semanais chatos sem perder os altos. O formato da mensagem é um segmento `<platform> +<count>` por plataforma que teve atividade, ex.: `leanpub +11 (1 fail), manning +2`. Atualizações de Edition adicionam segmentos `~<count>` (substituídos) e `?<count>` (atualização disponível) — ex.: `manning +2 ~1 ?3`. Uma plataforma cuja busca da biblioteca falha aparece como `<platform> !fetch`. Se o POST para o canal der erro, o sync ainda completa — um aviso local é impresso, e a falha não se propaga.

### Detecção de Edition

Por padrão o `grimoire sync` pula qualquer livro cujo arquivo já existe. Com `edition_detection = true`, ele também consegue notar quando um livro em disco é uma **Edition** mais antiga que a que a plataforma agora oferece e reagir conforme `update_policy`.

Isso é **só Manning** hoje: a Manning expõe uma data de "última atualização" para livros MEAP, que o grimoire registra. Outras plataformas (e os livros finalizados da Manning) não têm tal sinal, então mantêm o comportamento simples de "pular se o arquivo existe" sem mudança.

A Edition registrada vive num pequeno **sidecar** JSON ao lado de cada livro, num subdiretório oculto `.grimoire/`:

```
{library_dir}/manning/
  .grimoire/
    Designing_Data-Intensive_Applications.epub.json   # registra a Edition
  Designing_Data-Intensive_Applications.epub
```

Os sidecars são seguros de deletar — um ausente apenas significa "Edition desconhecida", então o próximo sync re-baixa o livro e o reescreve. `--force` ainda re-baixa tudo independentemente da Edition.

### `credentials.toml` (modo 0600)

Você pode editar este arquivo diretamente em vez de usar o `set-credentials`. Quando o wizard é usado, valores secretos (senhas, o número de pedido da Casa do Código, o cookie de sessão da Humble Bundle) são armazenados no keychain do SO e os campos correspondentes abaixo ficam em branco. Valores em texto puro neste arquivo ainda funcionam — eles são lidos como fallback quando o keychain não tem uma entrada correspondente.

```toml
[manning]
email    = "you@example.com"
password = "yourpassword"

[pragprog]
email    = "you@example.com"
password = "yourpassword"

[casa_do_codigo]
email        = "you@example.com"
order_number = "12345"   # o número de pedido da sua primeira compra (funciona como senha)

[humble_bundle]
# Adicione uma chave por bundle. Encontre-as nos emails de compra da Humble Bundle
# ou em humblebundle.com/home/orders — cada pedido tem uma chave única na URL.
order_keys = [
  "AbCdEfGhIjKlMnOp",
  "QrStUvWxYz123456",
]
# Logue em humblebundle.com no navegador, então no DevTools → Application
# → Cookies copie o valor de `_simpleauth_sess`. O cookie normalmente dura
# meses, então este é um passo manual raro. O grimoire falha com uma mensagem
# 401 clara quando ele expira.
session_cookie = "eyJ1c2VyX2lkIj..."

[leanpub]
# O cabeçalho de cookie bruto da sua sessão autenticada em leanpub.com.
# Caminho mais fácil: DevTools → Network → /library → Copy as cURL → extraia o
# valor do cabeçalho `cookie:`. O cookie normalmente dura meses; o `grimoire doctor`
# diz quando renovar.
cookie = "_session=abc123; csrf=xyz"
```

## Layout da biblioteca local

```
~/Books/grimoire/
├── manning/
│   ├── The_Go_Programming_Language.epub
│   └── Designing_Data-Intensive_Applications.pdf
├── pragprog/
│   └── Programming_Elixir.epub
├── casa-do-codigo/
│   └── Desbravando_Solo.epub
└── humble-bundle/
    ├── Learning_Go.epub
    └── Cloud_Native_Go.pdf
```

## Notas sobre as plataformas

### Manning

Autentica via o SSO CAS da Manning em `login.manning.com`. Raspa o HTML do dashboard para encontrar seus livros comprados e seus product IDs. Os downloads são GETs diretos com seu cookie de sessão — nenhum bearer token necessário.

### Pragprog

A Pragprog migrou para o [SendOwl](https://www.sendowl.com/) em 2020. O portal de clientes em `transactions.sendowl.com/customer_accounts/164668` é renderizado por JavaScript, então o grimoire usa um navegador Chromium headless (Rod) para logar e raspar os links de download.

### Casa do Código

A biblioteca vive em `biblioteca.casadocodigo.com.br` (separada da vitrine Shopify). O login usa seu **email** e seu **número de pedido** da primeira compra como senha (você pode mudá-lo no portal). O grimoire usa o Rod para automação de navegador aqui também.

### Humble Bundle

Usa a API de pedidos da Humble Bundle (`humblebundle.com/api/v1/order/{key}`). A API exige o cookie de sessão `_simpleauth_sess`, que você copia uma vez do seu navegador para `credentials.toml` — sem automação de navegador, já que a pilha anti-bot da Humble torna o login scriptado não confiável. O grimoire filtra apenas os itens com `platform == "ebook"` e baixa das URLs assinadas de CDN em `download_struct[].url.web`. Quando o cookie expira, a API retorna 401 e o grimoire imprime uma mensagem clara para renová-lo.

### Leanpub

Cliente HTTP simples contra `leanpub.com/library`, autenticado com cookies copiados literalmente da sessão autenticada do navegador do usuário (o mesmo modelo da Humble Bundle). O login scriptado não é viável: o formulário de login da Leanpub carrega um campo `g-recaptcha-response`, e a superfície da API da Leanpub é apenas do autor — não expõe endpoints para um leitor listar ou baixar sua biblioteca. Quando o cookie expira, o endpoint da biblioteca redireciona para `/sign_in` e o grimoire mostra uma mensagem clara de renovação. *Nota (v1):* o parser do HTML de `/library` é um placeholder pendente de verificação contra uma resposta autenticada real — o primeiro usuário a conectar um cookie real deve rodar `grimoire sync leanpub --verbose` e compartilhar o `leanpub-library.html` despejado para que o parser possa ser preenchido.

## Comportamento do sync

- **Pular por padrão**: se um arquivo já existe no caminho de destino, ele é pulado.
- **`--force`**: re-baixa tudo independentemente.
- **Retry**: cada download que falha é repetido até 3 vezes com backoff exponencial (2s, 4s, 8s). Se todas as tentativas falharem, o livro é pulado e reportado num resumo de falhas ao final — o resto do sync continua.
- **Rate limiting**: um delay configurável (padrão 2s) é aplicado entre requisições a cada plataforma para evitar disparar detecção de bot.

## Ressalvas

- **Uso pessoal apenas.** O grimoire autentica como você e baixa arquivos ligados à sua própria conta de compra. Ele não burla DRM, não contorna medidas anti-fraude, e não acessa conteúdo que você não comprou. Use-o do jeito que você usaria o botão "Download" no site de cada loja — só que scriptado.

## Licença

[MIT](LICENSE) — © 2026 Carlos Lima.
- **Fragilidade de seletores.** Os scrapers da Pragprog (SendOwl) e da Casa do Código dependem de estrutura de DOM que não é publicamente documentada. Se qualquer uma das plataformas redesenhar seu portal, os seletores podem precisar de atualização. Os seletores da Manning são validados contra uma ferramenta que sabidamente funciona; a Humble Bundle usa uma API JSON estável.
- **Dependência do Chromium.** O Rod baixa o Chromium automaticamente na primeira execução se ele não for encontrado. Isso adiciona ~150MB ao seu disco no primeiro uso.
