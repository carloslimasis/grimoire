# Arquitetura do Grimoire

Documentação detalhada da arquitetura do **grimoire**, uma CLI em Go que baixa
os ebooks que você comprou (Manning, Pragprog, Casa do Código, Humble Bundle e,
em breve, Leanpub) para uma biblioteca local no disco.

Este documento descreve **como o projeto é organizado** e **por que ele é assim**.
Para o *o quê* (glossário de domínio) veja [`CONTEXT.md`](../CONTEXT.md); para
decisões de projeto específicas veja os ADRs em [`docs/adr/`](adr/).

> **Convenção dos diagramas:** todos os desenhos usam [Mermaid](https://mermaid.js.org/),
> renderizado nativamente pelo GitHub. Cada seção começa com o diagrama e é
> seguida pela explicação em prosa.

---

## Índice

1. [Visão geral em uma frase](#1-visão-geral-em-uma-frase)
2. [Contexto do sistema](#2-contexto-do-sistema)
3. [Camadas e dependências entre pacotes](#3-camadas-e-dependências-entre-pacotes)
4. [O contrato `Platform`](#4-o-contrato-platform)
5. [O comando `sync` de ponta a ponta](#5-o-comando-sync-de-ponta-a-ponta)
6. [Detecção de Edition e sidecars](#6-detecção-de-edition-e-sidecars)
7. [Estratégias de scraping por plataforma](#7-estratégias-de-scraping-por-plataforma)
8. [Credenciais: keychain + TOML](#8-credenciais-keychain--toml)
9. [Download: retry e escrita atômica](#9-download-retry-e-escrita-atômica)
10. [Notificações](#10-notificações)
11. [Superfície de comandos (Cobra)](#11-superfície-de-comandos-cobra)
12. [Layout no sistema de arquivos](#12-layout-no-sistema-de-arquivos)
13. [Modelo de dados](#13-modelo-de-dados)
14. [Decisões arquiteturais transversais](#14-decisões-arquiteturais-transversais)

---

## 1. Visão geral em uma frase

O grimoire é uma CLI **stateless entre execuções** (o único estado persistente
são os arquivos de livro e seus *sidecars* no disco) que, para cada plataforma
configurada, **autentica → lista a biblioteca → baixa o que falta ou está
desatualizado**, respeitando um *delay* entre requisições e uma *política de
atualização* configuráveis.

```mermaid
flowchart LR
    U([Usuário]) -->|grimoire sync| CLI[grimoire CLI]
    CLI -->|autentica + lista| Stores[(Lojas de ebooks<br/>Manning · Pragprog · CdC<br/>Humble · Leanpub)]
    Stores -->|livros + URLs| CLI
    CLI -->|baixa arquivos| Lib[(Biblioteca local<br/>~/Books/grimoire)]
    CLI -.->|resumo opcional| Ntfy[(Canal de notificação<br/>ntfy.sh)]
```

---

## 2. Contexto do sistema

Quem interage com o grimoire e quais recursos externos ele toca.

```mermaid
flowchart TB
    subgraph Externo["Sistemas externos"]
        M["Manning<br/>(HTTP + CAS login)"]
        P["Pragprog / SendOwl<br/>(browser Rod)"]
        C["Casa do Código<br/>(browser Rod)"]
        H["Humble Bundle<br/>(API JSON)"]
        L["Leanpub<br/>(HTTP + scrape SSR)"]
        N["ntfy.sh<br/>(notificação)"]
    end

    subgraph Local["Máquina do usuário"]
        G["grimoire (binário Go)"]
        KC[["OS Keychain<br/>(Secret Service /<br/>Keychain / Cred Manager)"]]
        FS[("~/.config/grimoire<br/>config.toml + credentials.toml")]
        BOOKS[("~/Books/grimoire/{platform}<br/>arquivos + .grimoire/ sidecars")]
        CHR["Chromium / Chrome<br/>(dependência de runtime)"]
    end

    User([Usuário]) --> G
    G <--> KC
    G <--> FS
    G --> BOOKS
    G --> CHR
    CHR -.-> P
    CHR -.-> C
    G <--> M
    G <--> H
    G <--> L
    G --> N
```

**Pontos-chave:**

- O grimoire nunca guarda estado de sessão em disco: cada execução refaz o login.
- **Chromium** é dependência de runtime apenas para as duas plataformas baseadas
  em browser (Pragprog e Casa do Código). As demais usam apenas cliente HTTP.
- Segredos vão para o **keychain do SO**; identificadores não-sensíveis ficam em
  `credentials.toml` (modo `0600`). Veja a [seção 8](#8-credenciais-keychain--toml).

---

## 3. Camadas e dependências entre pacotes

O código segue o layout idiomático de Go: `main` → `cmd/` (Cobra) → `internal/`.
As setas apontam na direção da dependência (*"depende de"*).

```mermaid
flowchart TD
    main["main.go<br/>cmd.Execute()"] --> cmd

    subgraph cmd["cmd/ — comandos Cobra"]
        root["root.go"]
        sync["sync.go"]
        list["list.go"]
        cfg["config.go"]
        status["status.go"]
        doctor["doctor.go"]
    end

    subgraph internal["internal/ — lógica de domínio"]
        platform["platform<br/>(interface Platform + Book)"]
        config["config<br/>(TOML + roteamento p/ keychain)"]
        secret["secret<br/>(abstração de keychain)"]
        download["download<br/>(HTTP + retry + progresso)"]
        sidecar["sidecar<br/>(metadados de Edition)"]
        notify["notify<br/>(resumo pós-sync)"]
        ui["ui<br/>(helpers Lipgloss)"]
    end

    subgraph plats["internal/platform/&lt;nome&gt; — um por loja"]
        manning["manning"]
        pragprog["pragprog"]
        casa["casadocodigo"]
        humble["humblebundle"]
        leanpub["leanpub"]
    end

    cmd --> platform
    cmd --> config
    cmd --> ui
    sync --> download
    sync --> sidecar
    sync --> notify
    sync --> plats
    list --> plats
    doctor --> plats

    config --> secret

    manning --> platform
    pragprog --> platform
    casa --> platform
    humble --> platform
    leanpub --> platform

    manning --> download
    pragprog --> download
    casa --> download
    humble --> download
    leanpub --> download

    plats --> ui
```

**Regras da arquitetura:**

- **`internal/platform/platform.go`** define o contrato. Nenhum pacote de
  plataforma conhece os outros — o acoplamento é só com a interface.
- **`cmd/` é a camada de orquestração.** É onde a `sync.go` monta a lista de
  plataformas (`buildPlatforms`), aplica a política de Edition e escreve os
  sidecars. As plataformas apenas *descobrem* e *baixam*; a política de sync mora
  na camada `cmd`.
- **`internal/config` depende de `internal/secret`**, mas o inverso não ocorre —
  `secret` é uma abstração pura de keychain, testável com uma implementação
  em memória.
- **`download`, `ui`, `sidecar`, `notify`, `secret`** são utilitários folha, sem
  dependências para dentro do domínio.

---

## 4. O contrato `Platform`

Toda loja implementa a mesma interface de três métodos. É o ponto de extensão
central do projeto.

```mermaid
classDiagram
    class Platform {
        <<interface>>
        +Name() string
        +Books(ctx) []Book
        +Download(ctx, book, format, destPath) error
    }

    class Book {
        +Title string
        +Authors []string
        +Formats []string
        +Platform string
        +ID string
        +URLs map[string]string
        +EditionSignal string
    }

    class Manning {
        -client *http.Client
    }
    class Pragprog {
        -books []Book
    }
    class CasaDoCodigo {
        -books []Book
    }
    class HumbleBundle {
        -client *http.Client
        -orderKeys []string
    }
    class Leanpub {
        -client *http.Client
    }

    Platform <|.. Manning
    Platform <|.. Pragprog
    Platform <|.. CasaDoCodigo
    Platform <|.. HumbleBundle
    Platform <|.. Leanpub
    Platform ..> Book : produz e consome
```

**Anatomia do `Book`:**

| Campo | Papel |
|---|---|
| `Title` | Nome do livro; vira o nome do arquivo após `sanitize()`. |
| `Formats` | Formatos disponíveis (`epub`, `pdf`, `mobi`) descobertos na listagem. |
| `ID` | Identificador específico da plataforma (ex.: `productId` da Manning; `orderKey:machineName` da Humble). |
| `URLs` | `formato → URL direta`, preenchido na descoberta quando já é conhecido (Pragprog, Casa do Código). |
| `EditionSignal` | Marcador opaco de Edition, comparado só por igualdade. Vazio quando a plataforma não expõe sinal. Veja [ADR-0002](adr/0002-sidecar-edition-metadata.md). |

**Dois padrões de implementação convivem:**

- **Snapshot antecipado** (`Pragprog`, `CasaDoCodigo`): todo o scraping acontece
  no `New()`, o browser é fechado antes de `New()` retornar, e `Books()` só
  devolve a fatia já resolvida. Isso evita manter dois browsers Rod vivos ao
  mesmo tempo (veja [ADR-0001](adr/0001-hybrid-scraping-strategy.md)).
- **Cliente vivo** (`Manning`, `HumbleBundle`, `Leanpub`): guardam um
  `*http.Client` autenticado e fazem requisições sob demanda em `Books()` e
  `Download()`.

---

## 5. O comando `sync` de ponta a ponta

O fluxo mais importante do sistema. Este diagrama de sequência mostra uma
execução de `grimoire sync` do início ao resumo final.

```mermaid
sequenceDiagram
    autonumber
    actor U as Usuário
    participant Sync as cmd/sync.go
    participant Cfg as config
    participant P as Platform (loja)
    participant DL as download
    participant SC as sidecar
    participant N as notify

    U->>Sync: grimoire sync [plataforma] [--force]
    Sync->>Cfg: Load() + LoadCredentials()
    Cfg-->>Sync: Config + Credentials
    Sync->>Sync: buildPlatforms(ctx, creds, filtro)
    Note over Sync,P: New() faz o login<br/>(e o snapshot, p/ plataformas de browser)

    loop para cada plataforma
        Sync->>P: Books(ctx)
        P-->>Sync: []Book
        loop para cada livro × cada formato preferido
            Sync->>Sync: pickFormats() + destPath
            alt arquivo já existe e não é --force
                Sync->>SC: Load(destPath)
                SC-->>Sync: Meta ou nil
                Note over Sync: editionAction() decide:<br/>skip / overwrite / archive / report
            end
            alt precisa baixar
                Sync->>DL: WithRetry(Download)
                DL->>P: Download(ctx, book, format, destPath)
                P-->>DL: arquivo .tmp → rename atômico
                DL-->>Sync: ok (ou erro após 3 tentativas)
                Sync->>SC: Save(EditionSignal) se aplicável
            end
            Sync->>Sync: sleep(delay entre requisições)
        end
        Sync->>Sync: SyncSummary + FailureSummary
    end
    Sync->>N: sendNotification(resumo, prioridade)
    N-->>U: (opcional) push via ntfy.sh
```

**Detalhes importantes do laço:**

- Todo o `sync` roda sob um `context.WithTimeout(30 * time.Minute)`.
- Se `Books()` de uma plataforma falhar, a plataforma é marcada como
  `FetchError` e o `sync` **continua** com as demais — uma loja fora do ar não
  aborta a execução inteira.
- `pickFormats()` devolve **todos** os formatos preferidos que o livro oferece,
  então `formats = ["epub","pdf"]` baixa os dois arquivos quando ambos existem.
- Cada download passa por `download.WithRetry` (até 3 tentativas com backoff
  exponencial). Falhas são coletadas e impressas no resumo — nunca abortam.
- O `delay` entre requisições (padrão 2s) é aplicado após cada download para
  evitar banimento por scraping agressivo.

---

## 6. Detecção de Edition e sidecars

Quando um arquivo já existe no disco, o grimoire precisa decidir se ele ainda é a
Edition atual. Essa é a lógica de `editionAction()` em `cmd/sync.go`, guiada pela
*Update Policy* configurada. Veja [ADR-0002](adr/0002-sidecar-edition-metadata.md).

```mermaid
flowchart TD
    Start([Arquivo destino já existe?]) -->|Não| DL[Baixar]
    Start -->|Sim| Force{--force?}
    Force -->|Sim| DL
    Force -->|Não| Det{edition_detection ligado<br/>E a plataforma expõe<br/>EditionSignal?}

    Det -->|Não| Skip[SKIP<br/>mantém arquivo]
    Det -->|Sim| Load[sidecar.Load destPath]

    Load --> Corrupt{Sidecar<br/>corrompido/ilegível?}
    Corrupt -->|Sim| Policy[Auto-cura:<br/>tratar como Edition desconhecida]
    Corrupt -->|Não| Match{signal do sidecar<br/>== signal atual?}

    Match -->|Sim| Skip
    Match -->|Não| Policy

    Policy --> Pol{Update Policy}
    Pol -->|overwrite| Over[OVERWRITE<br/>substitui no lugar]
    Pol -->|report-only| Rep[REPORT<br/>só avisa 'update disponível']
    Pol -->|keep-both| Arch[ARCHIVE<br/>renomeia p/ Title.AAAA-MM-DD.ext<br/>e baixa a nova como canônica]

    Over --> DL
    Arch --> DL
    DL --> Save[sidecar.Save<br/>grava nova Edition]
```

**Onde o sidecar vive** (subdiretório oculto por diretório de plataforma):

```mermaid
flowchart TD
    Root["~/Books/grimoire/manning/"]
    Root --> B1["Designing_Data-Intensive_Applications.epub"]
    Root --> B2["100_Go_Mistakes.epub"]
    Root --> H[".grimoire/  (oculto)"]
    H --> S1["Designing_Data-Intensive_Applications.epub.json"]
    H --> S2["100_Go_Mistakes.epub.json"]
```

**Propriedades do design:**

- **Um sidecar JSON por livro**, escrito atomicamente (temp + rename), guardando
  `platform`, `book_id`, `format`, `edition_signal` e `downloaded_at`.
- Somente plataformas com sinal de Edition escrevem sidecars. Hoje **só a
  Manning** (usa o timestamp `lastUpdated` da API de licenças). As demais nunca
  criam o diretório `.grimoire/`.
- **Auto-cura:** sidecar ausente ou corrompido é tratado como "Edition
  desconhecida" → re-download e reescrita. Nenhuma migração de schema é
  necessária para uma futura plataforma passar a rastrear Edition.
- Falha ao escrever o sidecar é apenas um *warning* local, nunca uma falha de
  sync.

---

## 7. Estratégias de scraping por plataforma

O grimoire usa **uma estratégia diferente por plataforma** — a opção confiável
mais barata para cada loja. Veja [ADR-0001](adr/0001-hybrid-scraping-strategy.md).

```mermaid
flowchart LR
    subgraph HTTP["Cliente HTTP puro"]
        direction TB
        Man["Manning<br/>CAS login + parse de fragmento HTML"]
        Hum["Humble Bundle<br/>API JSON + cookie de sessão"]
        Lean["Leanpub<br/>cookie do browser + scrape SSR (Remix)"]
    end
    subgraph Browser["Browser headless (Rod + Chromium)"]
        direction TB
        Prag["Pragprog<br/>portal SendOwl, JSON embutido no DOM"]
        Casa["Casa do Código<br/>painel Java EE, jsessionid na URL"]
    end
```

### 7.1 Manning — HTTP + parse de fragmento HTML

```mermaid
sequenceDiagram
    participant M as manning
    participant CAS as login.manning.com/cas
    participant DASH as manning.com/dashboard

    M->>CAS: GET /cas/login (extrai token 'execution')
    M->>CAS: POST username + password + execution
    CAS-->>M: 302 para fora do host de login (sucesso)
    M->>DASH: GET getLicensesAjax (X-Requested-With)
    DASH-->>M: fragmento com &lt;tr class="license-row"&gt;
    Note over M: envolve em &lt;table&gt;&lt;tbody&gt; e faz parse<br/>com golang.org/x/net/html
    M->>DASH: GET download?productId=&downloadFormat=
```

- Login via formulário CAS: pega o token `execution` da página, faz POST, e
  detecta sucesso quando o redirect **sai** do host de login.
- `getLicensesAjax` devolve `<tr>` cru; como o HTML5 descarta `<tr>` fora de
  contexto de tabela, o código envolve em `<table><tbody>` antes de parsear.
- **É a única plataforma com `EditionSignal`**: o `div.meap-last-updated` de
  livros MEAP carrega um "last update: AAAA-MM-DD" que muda a cada Edition.

### 7.2 Pragprog — Rod (SendOwl)

- Desde a migração para o SendOwl (2020) não há API JSON pública; o portal é
  renderizado por JS.
- Login preenchendo `customer_session[email]` / `[password]`; a lista de pedidos
  vem embutida em `#ordersjson[data-orders]` (server-rendered, sem esperar AJAX).
- Cada pedido tem uma página própria de download; o grimoire busca **até 3 em
  paralelo** (`maxConcurrentDownloadPages`) porque o gargalo é a espera de
  carregamento de página, não o boot do Chromium.
- Os links de formato (`epub: Título`, `pdf: Título`) apontam para `/file?...`
  que redireciona para URLs CloudFront assinadas — o download em si não precisa
  de auth.

### 7.3 Casa do Código — Rod (Java EE)

- Site JS-renderizado sem API pública; login com email + número do pedido.
- O servidor Java EE reescreve as URLs com `;jsessionid=XXX`. Abrir a `/painel`
  "pura" inicia uma sessão não autenticada, então o código **captura a URL de
  sessão** da página de login e a reutiliza.
- A lista de livros chega via AJAX após o `WaitLoad`; usa-se `WaitRequestIdle`.
- O link de download retorna uma página HTML "Parabéns" com um
  `<input id="linkDeDownload" value="URL-S3-assinada">` — `resolveS3URL()`
  extrai essa URL antes de baixar.

### 7.4 Humble Bundle — API JSON

- Sem browser: usa `GET api/v1/order/{key}` com o cookie `_simpleauth_sess`
  copiado do browser (o login scriptado é barrado pelo anti-bot da Humble).
- Filtra `subproducts[].downloads[]` onde `platform == "ebook"`, depois
  `download_struct[].url.web`.
- `401` na API → mensagem clara instruindo a renovar o cookie.
- O `book.ID` codifica `orderKey:machineName` para reencontrar o pedido certo no
  `Download()`.

### 7.5 Leanpub — HTTP + scrape de SSR (planejada)

- Cookie copiado do browser injetado num `cookiejar.Jar` (a API é author-only e o
  sign-in tem reCAPTCHA).
- A página `/library` é um SSR do React Router (Remix v7): os dados do loader
  estão serializados numa única chamada `streamController.enqueue("…")` como um
  payload turbo-stream (array plano, valores referenciados por índice, chaves
  `_N`, e `-5` = undefined). O `resolveNode`/`resolveValue` reconstroem a árvore.
- A URL de download assinada (`/s/<token>.<fmt>`) não está na `/library`; é
  buscada preguiçosamente na página de detalhe do livro dentro do `Download()`.
- Um redirect para `/sign_in` é convertido no erro tipado `errSessionExpired`
  (cookie expirado).

---

## 8. Credenciais: keychain + TOML

As credenciais são **divididas em dois armazenamentos**: segredos vão para o
keychain do SO; identificadores não-sensíveis ficam no `credentials.toml`.

```mermaid
flowchart TD
    subgraph Save["SaveCredentials(creds)"]
        direction TB
        In[Credentials completo] --> Loop{para cada secretField}
        Loop -->|valor vazio| Del["secretStore.Delete<br/>(limpa entrada obsoleta)"]
        Loop -->|valor presente| Set["secretStore.Set(account, val)"]
        Set -->|ok| Strip["remove do struct que vai p/ o arquivo"]
        Set -->|ErrUnavailable| Fallback["mantém no TOML +<br/>reporta plataforma afetada"]
        Strip --> Write["writeCredentialsFile (0600)"]
        Fallback --> Write
    end

    subgraph Load["LoadCredentials()"]
        direction TB
        RT["lê credentials.toml"] --> Overlay{para cada secretField}
        Overlay -->|"Get ok"| Apply["sobrescreve com valor do keychain"]
        Overlay -->|"ErrNotFound / ErrUnavailable"| Keep["mantém valor do TOML (fallback legado)"]
    end
```

**Roteamento de campos** (`secretFields` em `internal/config/config.go`):

```mermaid
flowchart LR
    subgraph Sensível["→ OS Keychain (serviço 'grimoire')"]
        S1["manning.password"]
        S2["pragprog.password"]
        S3["casa_do_codigo.order_number"]
        S4["humble_bundle.session_cookie"]
        S5["leanpub.cookie"]
    end
    subgraph NaoSensivel["→ credentials.toml (0600)"]
        N1["emails"]
        N2["humble_bundle.order_keys"]
    end
```

**Design:**

- `secretStore` é um `var` de pacote do tipo `secret.Store`, trocável por uma
  implementação em memória nos testes (produção usa `secret.OSStore`).
- **Leitura tolerante:** qualquer segredo ausente do keychain cai para o valor do
  TOML — setups legados em texto puro continuam funcionando.
- **Escrita com fallback:** se o keychain estiver indisponível (ex.: SSH headless
  sem Secret Service), o segredo fica no TOML e o wizard nomeia as plataformas
  afetadas.
- O comando `config migrate-to-keychain` reescreve as credenciais existentes,
  movendo os segredos do TOML para o keychain.

---

## 9. Download: retry e escrita atômica

`internal/download` é um baixador HTTP genérico com backoff, escrita atômica e
uma barra de progresso Bubble Tea.

```mermaid
flowchart TD
    Start([WithRetry fn]) --> Try["tentativa = 1"]
    Try --> Run["fn() → download.File"]
    Run --> Ok{sucesso?}
    Ok -->|Sim| Done([retorna nº de tentativas, nil])
    Ok -->|Não| Last{tentativa == 3?}
    Last -->|Sim| Fail([retorna 3, erro])
    Last -->|Não| Wait["espera 2^tentativa s<br/>(ou aborta se ctx cancelado)"]
    Wait --> Inc["tentativa++"]
    Inc --> Run

    subgraph File["download.File(url, destPath)"]
        direction TB
        Mk["MkdirAll do diretório (0755)"] --> Req["GET com contexto"]
        Req --> St{status 200?}
        St -->|Não| Err["erro 'unexpected status'"]
        St -->|Sim| Tmp["cria destPath.tmp"]
        Tmp --> Copy["io.Copy → MultiWriter(arquivo, progresso)"]
        Copy --> Rename["os.Rename(.tmp → destPath)<br/>escrita atômica"]
    end
```

**Garantias:**

- **Escrita atômica:** baixa para `destPath.tmp` e só então renomeia. Um sync
  interrompido nunca deixa um arquivo de livro pela metade com o nome canônico.
- **Backoff exponencial:** 2s, 4s entre as 3 tentativas; respeita o cancelamento
  do `context`.
- `retryDelay` é um `var` (exposto via ponteiro `RetryDelay`) para os testes
  zerarem o backoff sem tocar no código de produção.
- O progresso roda num programa Bubble Tea em goroutine separada, alimentado por
  um `progressWriter` que conta bytes escritos.

---

## 10. Notificações

Ao fim de cada `sync`, um resumo de uma linha é postado num canal opcional.

```mermaid
flowchart TD
    Stats["[]platformStats<br/>(downloaded, updated, available, failed, fetchError)"] --> Sum["summariseRun()"]
    Sum --> Empty{tudo zero?}
    Empty -->|Sim| Low["'no changes' + prioridade LOW"]
    Empty -->|Não| Def["ex.: 'manning +2 ~1 ?3 (1 fail)' + prioridade DEFAULT"]
    Low --> Send
    Def --> Send["notify.Sender.Send(ctx, msg, prio)"]
    Send --> Ch{canal configurado?}
    Ch -->|Não| Noop["no-op silencioso"]
    Ch -->|Sim| Post["POST texto p/ URL (ntfy.sh)"]
    Post --> Fail{falhou?}
    Fail -->|Sim| Warn["warning local — nunca falha o sync"]
    Fail -->|Não| Ok([entregue])
```

**Design:**

- O canal é endereçado **por URL**, não por enum, para que futuros backends
  (Pushover, Telegram, email) sejam adicionados sem quebrar o config.
- Syncs "silenciosos" (nada baixado, nada falhou) vão em prioridade **low** —
  o usuário pode silenciar o tique semanal sem perder os alertas altos.
- Uma notificação que falha **nunca** derruba o sync: vira warning local.

---

## 11. Superfície de comandos (Cobra)

```mermaid
flowchart TD
    root["grimoire (root.go)"]
    root --> sync["sync [plataforma] --force --verbose"]
    root --> list["list [plataforma] --verbose"]
    root --> status["status"]
    root --> doctor["doctor --deep"]
    root --> config["config"]
    config --> setc["set-credentials (wizard)"]
    config --> show["show"]
    config --> setk["set &lt;chave&gt; &lt;valor&gt;"]
    config --> mig["migrate-to-keychain"]
```

| Comando | Toca a rede? | Papel |
|---|---|---|
| `sync` | Sim | Baixa tudo que falta ou está desatualizado. |
| `list` | Sim | Lista os livros da biblioteca de cada plataforma. |
| `status` | **Não** | Inventário read-only: config + livros no disco por plataforma. |
| `doctor` | Sim | Verifica credenciais/auth/ambiente (`nginx -t` style). `--deep` sobe o browser. |
| `config` | Não* | Wizard de credenciais, `show`, `set` e migração p/ keychain. |

\* `config` grava no keychain e no TOML, mas não faz requisições de rede.

**Sobre o `doctor`:** roda uma checagem por linha com status `OK`/`WARN`/`FAIL`/
`SKIP`. Sai com código 1 se houver qualquer `FAIL` (mas não em `WARN`), então
pode ser encadeado: `grimoire doctor && grimoire sync`.

---

## 12. Layout no sistema de arquivos

```mermaid
flowchart TD
    subgraph Config["~/.config/grimoire/  (ou equivalente do SO)"]
        cfg["config.toml<br/>(formats, library_dir, delay,<br/>edition_detection, update_policy, notifications)"]
        cred["credentials.toml (0600)<br/>(emails, order_keys)"]
    end

    subgraph Keychain["OS Keychain — serviço 'grimoire'"]
        kc["passwords, order_number,<br/>session_cookie, leanpub cookie"]
    end

    subgraph Library["~/Books/grimoire/"]
        subgraph man["manning/"]
            mbooks["*.epub / *.pdf"]
            mside[".grimoire/*.json"]
        end
        subgraph others["pragprog/ · casa-do-codigo/ · humble-bundle/ · leanpub/"]
            obooks["*.epub / *.pdf<br/>(sem .grimoire/ — não têm Edition)"]
        end
    end
```

Os diretórios de config e biblioteca resolvem para o local apropriado do SO:

| | Linux | macOS | Windows |
|---|---|---|---|
| **Config** | `~/.config/grimoire` | `~/Library/Application Support/grimoire` | `%APPDATA%\grimoire` |
| **Biblioteca** | `~/Books/grimoire` | `~/Books/grimoire` | `C:\Users\<user>\Books\grimoire` |

Dentro de cada plataforma a biblioteca é **plana** (`{title}.{ext}`), com o
`.grimoire/` oculto só para plataformas que rastreiam Edition.

---

## 13. Modelo de dados

As principais estruturas e como se relacionam.

```mermaid
erDiagram
    CONFIG ||--|| NOTIFICATION_CONFIG : contem
    CREDENTIALS ||--o{ PLATFORM_CREDENTIALS : "manning e pragprog"
    CREDENTIALS ||--|| CASADOCODIGO_CREDS : casa_do_codigo
    CREDENTIALS ||--|| HUMBLE_CREDS : humble_bundle
    CREDENTIALS ||--|| LEANPUB_CREDS : leanpub

    PLATFORM ||--o{ BOOK : "Books produz"
    BOOK ||--o| SIDECAR : "gera se tem EditionSignal"

    BOOK {
        string Title
        string ID
        string_list Formats
        string_map URLs
        string EditionSignal
    }
    SIDECAR {
        string platform
        string book_id
        string format
        string edition_signal
        string downloaded_at
    }
    CONFIG {
        string_list Formats
        string LibraryDir
        int DelayBetweenRequests
        bool EditionDetection
        string UpdatePolicy
    }
```

---

## 14. Decisões arquiteturais transversais

Padrões que aparecem em todo o código e que vale conhecer antes de contribuir.

```mermaid
mindmap
  root((Convencoes grimoire))
    Testabilidade
      URLs de scraping sao var nao const
        testes apontam para httptest
      secretStore e var trocavel
        secret.Store em memoria nos testes
      retryDelay via ponteiro
        testes zeram o backoff
      Sem rede browser ou keychain em teste
    Robustez
      Escrita atomica tmp mais rename
        livros e sidecars
      Retry com backoff exponencial
      Falha isolada por plataforma
        uma loja fora do ar nao aborta o sync
      Sidecar auto-curavel
    Seguranca
      Segredos no keychain do SO
      credentials.toml em 0600
      Dumps verbose em 0600
      Nunca ecoar cookies ou segredos em erros
    Portabilidade
      Rod e Chromium so para 2 plataformas
      Caminhos resolvidos por SO
      Modos octais estilo 0o600
    Extensibilidade
      Interface Platform de 3 metodos
      Canal de notificacao por URL
      EditionSignal opaco sem schema
```

**Referências cruzadas:**

- Por que estratégias de scraping diferentes por plataforma →
  [ADR-0001](adr/0001-hybrid-scraping-strategy.md).
- Por que sidecars JSON em vez de índice central / mtime / xattr →
  [ADR-0002](adr/0002-sidecar-edition-metadata.md).
- Glossário de todos os termos de domínio → [`CONTEXT.md`](../CONTEXT.md).
- Convenções de código, comandos de build/lint/test → [`CLAUDE.md`](../CLAUDE.md).
- Funcionalidades planejadas → [`docs/ROADMAP.md`](ROADMAP.md).

### Como adicionar uma nova plataforma (resumo)

```mermaid
flowchart LR
    A["1. Criar internal/platform/&lt;nome&gt;<br/>implementando Platform"] --> B["2. Ligar em<br/>cmd/sync.go buildPlatforms"]
    B --> C["3. Adicionar &lt;nome&gt;_test.go<br/>via httptest.NewServer"]
    C --> D["4. Documentar em CONTEXT.md<br/>+ ADR se não-óbvio"]
```
