# grimoire — roadmap

Roadmap vivo para a evolução do grimoire. Resultado da sessão de escrutínio-com-docs em 2026-06-26.

**Postura:** o grimoire é OSS pessoal, do tipo coçar-a-própria-coceira. Funcionalidades são priorizadas primeiro para o uso do próprio mantenedor, não por métricas de adoção. O fluxo downstream é *os arquivos apenas ficam em disco* — sem Calibre, sem sync com e-reader, sem servidor OPDS.

**Legenda de status:** ✅ decidido · 🛠 implementar a seguir · 🔍 medir antes · ⏸ adiado · ❌ rejeitado

---

## Buscar

### 1. `grimoire doctor` ✅

Checagem de saúde read-only. O modo padrão roda checagens só-HTTP (login CAS da Manning, ping da Humble Bundle na primeira chave de pedido) em menos de um segundo; `--deep` também sobe o browser Rod para Pragprog e Casa do Código. Checagens de ambiente: Chromium no `$PATH` (avisa se ausente e uma plataforma baseada em browser estiver configurada), modo 0600 do `credentials.toml` (avisa se mais frouxo; pulado no Windows). A saída é estilo `nginx -t` com tags `[OK]/[FAIL]/[WARN]/[SKIP]`; sai com 0 quando não há `[FAIL]`, 1 caso contrário. Scriptável como `grimoire doctor && grimoire sync`. *Implementado em 2026-06-26.*

### 2. `grimoire status` ✅

Inventário read-only. Imprime os caminhos de config/biblioteca, as contagens de livros por plataforma e o mtime do arquivo local mais novo (aproximação de "último sync"). Para a Humble Bundle, também mostra a contagem de chaves de pedido e a presença do cookie de sessão. Complementa o `doctor`: o doctor responde "está saudável?", o status responde "o que eu tenho?". *Implementado em 2026-06-26.*

### 3. Sync agendado ✅

Só documentação. Nova seção no README ("Rodando em uma agenda") depois do setup inicial, antes de Comandos. Recomenda **cadência semanal** via timer `systemd --user`; templates de copiar-e-colar para macOS (`launchd`) e Windows (Task Scheduler) incluídos por completude. Sem um helper `grimoire install-schedule` — gerenciadores de pacote (brew, AUR) são o lugar certo para automatizar isso downstream. *Documentado em 2026-06-27.*

### 4. Notificação pós-Sync ✅

Quando o Sync termina, faz POST de um resumo de uma linha para um canal de notificação. Canal padrão: **ntfy.sh** (zero setup, basta escolher um tópico). O canal é configurado por URL (`[notifications] channel = "<url>"`) para que futuros backends Pushover/Telegram/email encaixem sem quebrar o config. Execuções silenciosas (nada baixado, nada falhou) enviam na prioridade *low* para que o usuário possa silenciar os tiques semanais sem perder os altos que reportam novos livros ou falhas. Falhas do lado do canal nunca falham o Sync — um aviso local é impresso e a execução prossegue. *Implementado em 2026-06-27.*

### 5. Leanpub como 5ª Plataforma ✅

Cliente HTTP + scrape de HTML contra `leanpub.com/library`. A autenticação é por **colar-cookie** (o padrão da Humble Bundle) porque o formulário de login é protegido por reCAPTCHA e a API da Leanpub é apenas do autor. As credenciais são uma única string `cookie` copiada da sessão autenticada do navegador do usuário, armazenada no keychain do SO. Sem rastreamento de Edition na v1. Veja CONTEXT.md `Cookie da Leanpub`.

**Pivô da sessão de escrutínio (2026-06-26):** a recomendação original era o padrão HTTP+HTML da Manning com login por formulário + email/senha. O reconhecimento contra o site ao vivo revelou que a Leanpub migrou para uma SPA Remix cujo formulário de login carrega um campo `g-recaptcha-response`, descartando o login scriptado. O padrão de colar-cookie é o mesmo que adotamos para a Humble Bundle pela mesma razão.

**Status (2026-06-27):** completo. A descoberta percorre o stream SSR do React Router embutido em `/library` (`window.__reactRouterContext.streamController.enqueue("…")` — um payload turbo-stream-ish deduplicado, decoder em `internal/platform/leanpub/leanpub.go`). O download é um fluxo de dois passos porque os dados do loader de `/library` não carregam URLs assinadas: `/library/books/<gid>` por livro é buscado preguiçosamente, e o link `/s/<TOKEN>.<format>` é extraído por regex (a regex aceita tanto o token legado de 32 caracteres hex-maiúsculo quanto o novo token estilo base64url). Verificado de ponta a ponta contra uma biblioteca real de 14 livros. `--verbose` despeja `/library` e as páginas de detalhe por livro em `os.TempDir()` para perícia quando a Leanpub mudar de formato de novo.

**Fora de escopo:** o modelo de assinatura Leanpub Pro (domínio diferente — trataria livros como acesso transitório, quebrando a definição existente de `Biblioteca`).

### 6. Detecção de Edition (só Manning) ✅

A funcionalidade conceitualmente nova. O Sync ganha a capacidade de detectar quando um livro em disco é uma Edition mais antiga que a atual da Plataforma e reagir conforme a Política de Atualização configurada.

- **Escopo v1:** só Manning. Pragprog/Casa do Código/Humble Bundle continuam "pular se o arquivo existe" (sem regressão).
- **Sinal de Edition:** timestamp `lastUpdated` da API de licenças da Manning por livro.
- **Armazenamento:** JSON Sidecar em `.grimoire/{Titulo.ext}.json` sob cada diretório de Plataforma. Veja ADR-0002 para os trade-offs vs índice central / mtime / xattr.
- **Política de Atualização:** `overwrite` (padrão), `report-only`, `keep-both`. Veja CONTEXT.md `Política de Atualização`.
- **Termos do CONTEXT.md:** `Edition`, `Política de Atualização`, `Sidecar`. `Sync` foi refinado para refletir a nova semântica.

**Status (2026-06-30):** completo (#4). Gated atrás de `edition_detection` (padrão desligado). O sinal de Edition acabou sendo a linha `<div class="meap-last-updated">` nas linhas do dashboard (presente só em livros MEAP), não o campo da API de licenças originalmente assumido — livros finalizados/não-MEAP não têm sinal e mantêm "pular se o arquivo existe". Entregue junto de uma mudança relacionada: `formats` agora baixa **todos** os formatos listados que um livro oferece (era o-primeiro-disponível-vence), cada um com seu próprio Sidecar. Veja CONTEXT.md `Preferência de Formato`.

### 7. Buscas paralelas de páginas na Pragprog ✅

A Pragprog abria uma página Rod por pedido sequencialmente em `scrapeLibrary` (`internal/platform/pragprog/pragprog.go`). Para usuários com muitos pedidos na Pragprog, esse era o custo dominante de `grimoire sync pragprog`.

**Medição (2026-07-02, biblioteca real de 3 livros, `--verbose`):** lançamento do browser 2.3s (fixo, uma vez) · login 5.5s (fixo, uma vez) · laço de busca das páginas de download 5.1s para 3 pedidos (~1.7s/página). A espera de carregamento de página, não o boot do Chromium, é o custo por pedido, e ele escala linearmente com a contagem de pedidos — para uma biblioteca com dezenas de pedidos o laço sequencial dominaria o custo fixo de launch+login.

**Status:** completo. O `scrapeLibrary` agora busca até `maxConcurrentDownloadPages = 3` páginas de download do SendOwl concorrentemente via um pool de workers limitado, preservando a ordem original na lista de livros resultante. `--verbose` reporta o tempo de parede do laço, a média por página e o nível de concorrência para que regressões futuras sejam mensuráveis do mesmo jeito.

### 8. Saída padrão mais silenciosa ✅

Dor relatada como "o sync é barulhento". A hipótese original era a saída do boot do Chromium (`DevTools listening on …` ocasional, `[ERROR:bus.cc] Failed to connect to the bus`) vazando para stdout/stderr.

**Investigação (2026-07-02):** refutada. O `launcher.New()` do `go-rod` define seu logger de processo para `io.Discard` por padrão (`lib/launcher/launcher.go`), e o `setupCmd` liga o stdout/stderr do subprocesso Chromium através desse logger — pragprog e casadocodigo nunca chamam `.Logger(...)` para sobrescrevê-lo, então o barulho de console do Chromium já é descartado antes de poder chegar ao terminal. Verificado empiricamente: uma execução real de `grimoire sync pragprog` capturada com stdout/stderr redirecionados para arquivos separados produziu 0 bytes no stderr.

**Fonte real:** a própria UI do grimoire. O `ui.Skip` imprimia uma linha `– Título` por livro já baixado incondicionalmente (não gated atrás de `--verbose`, ao contrário do `ui.Step`). Num sync semanal desassistido (item 3) de uma biblioteca madura, isso é uma linha por livro, toda execução, para sempre — o "barulho" real. O `ui.SyncSummary` já condensa a contagem numa única linha `downloaded N skipped M`, tornando a listagem item a item redundante fora da depuração ativa.

**Status:** completo. O `ui.Skip` (`internal/ui/ui.go`) agora checa `Verbose` do mesmo jeito que o `ui.Step`. A saída padrão de `sync` para uma execução sem-efeito agora é só o cabeçalho e a linha de resumo; `--verbose` ainda imprime o detalhe por livro. Verificado de ponta a ponta contra a biblioteca real da Pragprog (todos os 6 arquivos já em disco): a saída padrão caiu de 5 linhas `–` para 0, a saída de `--verbose` inalterada.

---

## Rejeitado (não buscar sem novo sinal)

- **API de plugins** — exagero para o escopo OSS-pessoal. Novas Plataformas são adicionadas diretamente em `internal/platform/`.
- **Integração com Calibre / sync com e-reader / servidor OPDS / enriquecimento de metadados** — fora de escopo; os arquivos ficam em disco, abertos diretamente pelo leitor.
- **Retomar downloads interrompidos via HTTP Range** — nenhuma dor relatada.
- **Busca / list / grep sobre a biblioteca local** — `find` e `ls` resolvem.
- **Helper `grimoire install-schedule` (multi-SO)** — o setup de usuário único roda uma vez; a documentação basta. Gerenciadores de pacote são o escopo certo para instalação em um passo.
- **Detecção de Edition para Pragprog/CdC/HB na v1** — a estrutura foi projetada para estender (veja ADR-0002), mas sem dor atual. A adicionar quando o padrão de atualização da segunda plataforma virar um incômodo real.
- **Plataformas com DRM pesado (Kindle, Apple Books, Google Play Books)** — incompatíveis com a postura do grimoire de "automatizar o botão de Download que você já tem".
- **Internacionalização, telemetria, UI de dashboard** — irrelevantes para OSS-pessoal.

---

## Ordem de execução sugerida

Menor raio de impacto primeiro; cada item entregável de forma independente:

1. **Sync agendado** (item 3) — *feito 2026-06-27.* Documentação pura. Sem código. Destrava a dor de "esqueço de rodar" imediatamente.
2. **`grimoire status`** (item 2) — comando read-only, sem risco de integração.
3. **`grimoire doctor`** (item 1) — comando read-only; reusa os clientes de plataforma existentes.
4. **Notificação pós-Sync** (item 4) — *feito 2026-06-27.* Pequena funcionalidade aditiva; combina naturalmente com o sync agendado do passo 1.
5. **Leanpub** (item 5) — *feito 2026-06-27.* Nova plataforma sob o modelo existente; sem mudança conceitual.
6. **Detecção de Edition** (item 6) — *feito 2026-06-30.* Entregue atrás de `edition_detection = false`; validar o modelo de sidecar por um ou dois releases antes de virar o padrão. O ADR-0002 registra o design.
7. **Buscas paralelas de páginas na Pragprog** (item 7) — *feito 2026-07-02.* Medido antes conforme a própria orientação deste doc; a espera de carregamento de página dominou, então o paralelismo valeu a codificação.
8. **Saída padrão mais silenciosa** (item 8) — *feito 2026-07-02.* Medido antes conforme a própria orientação deste doc; a hipótese do barulho-do-Chromium foi refutada (o Rod já o descarta), a fonte real era uma linha de skip por livro não-gated.

Todos os itens do roadmap agora estão decididos ou entregues; nada restou em "medir ou investigar antes".
