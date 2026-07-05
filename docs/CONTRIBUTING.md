# Guia de contribuição

Fluxos de trabalho práticos para estender o grimoire. Comece pela
[arquitetura](ARCHITECTURE.md) e pelas [convenções](CONVENTIONS.md); este
documento cobre os *procedimentos* mais comuns.

---

## Fluxo de desenvolvimento

```sh
mise install        # casa a versão do Go (mise.toml)
make build          # compila o binário ./grimoire
make test           # testes rápidos
make lint           # golangci-lint via Docker (precisa de Docker)
make audit          # test + lint + vuln + deadcode — o que o CI roda
```

**Não faça merge com o CI vermelho.** O CI roda `make audit` em todo PR.

---

## Adicionar uma nova plataforma

Uma plataforma é um pacote que implementa a interface de três métodos
[`platform.Platform`](../internal/platform/platform.go). Passos:

```mermaid
flowchart LR
    A["1. Implementar Name, Books, Download<br/>em internal/platform/&lt;nome&gt;/"] --> B["2. Ligar em cmd/sync.go<br/>buildPlatforms"] --> C["3. Testes via<br/>httptest.NewServer"] --> D["4. Documentar em<br/>CONTEXT.md + ADR"]
```

1. **Crie `internal/platform/<nome>/<nome>.go`** implementando `Name()`,
   `Books()` e `Download()`. Escolha a estratégia de scraping mais barata e
   confiável para a loja (HTTP puro vs. browser Rod — veja
   [ADR-0001](adr/0001-hybrid-scraping-strategy.md)) e siga o padrão
   apropriado (cliente vivo ou snapshot no `New()`).
2. **Ligue em [`cmd/sync.go`](../cmd/sync.go)** na função `buildPlatforms`,
   respeitando o filtro `want(name)` e a checagem de credenciais presentes.
3. **Adicione `<nome>_test.go`** exercitando `Books()` e `Download()` via
   `httptest.NewServer` (veja [TESTING.md](TESTING.md)).
4. **Documente** a estratégia de scraping em [`CONTEXT.md`](../CONTEXT.md) e
   escreva um ADR se a abordagem não for óbvia.

Se a loja tiver browser (Rod), lembre do padrão **launch-work-close** para nunca
manter dois browsers vivos ao mesmo tempo
([CONVENTIONS.md §7](CONVENTIONS.md#7-plataformas-com-browser)).

Se a loja expuser um sinal de Edition, faça-a preencher `Book.EditionSignal` e o
sidecar passa a funcionar automaticamente
([ADR-0002](adr/0002-sidecar-edition-metadata.md)) — sem migração de schema.

---

## Adicionar um novo campo secreto

Segredos são roteados automaticamente para o keychain do SO pela lista
`secretFields` em [`internal/config/config.go`](../internal/config/config.go).
Para adicionar um:

1. **Adicione o campo** ao struct relevante em `internal/config/config.go`.
2. **Acrescente uma entrada em `secretFields`** com o nome de conta do keychain e
   os closures `get`/`set` — assim ele é roteado ao keychain sozinho.
3. **Atualize o wizard** em [`cmd/config.go`](../cmd/config.go) para perguntá-lo.
4. **Atualize** o exemplo do `README.md` e o `CONTEXT.md`.

Campos **não** sensíveis (emails, chaves de pedido) ficam de fora de
`secretFields` e são gravados no `credentials.toml`.

---

## Adicionar um novo comando

Comandos são [Cobra](https://github.com/spf13/cobra) commands em `cmd/`. Crie o
`*cobra.Command`, registre-o com `rootCmd.AddCommand(...)` num `init()`, e use os
helpers de [`internal/ui`](../internal/ui/ui.go) para a saída. Comandos read-only
(como `status`) não devem tocar a rede; comandos de verificação (como `doctor`)
devem falhar de forma clara e com código de saída apropriado.

---

## Quando escrever um ADR

Registre uma decisão em [`docs/adr/`](adr/) quando a abordagem for não-óbvia,
tiver alternativas plausíveis que você descartou, ou impuser uma restrição que o
código sozinho não explica (ex.: por que só um browser Rod por vez). Siga o
formato dos ADRs existentes: **Contexto → Decisão → Alternativas consideradas →
Consequências.**

---

**Veja também:** [`docs/CONVENTIONS.md`](CONVENTIONS.md) ·
[`docs/TESTING.md`](TESTING.md) · [`docs/ARCHITECTURE.md`](ARCHITECTURE.md) ·
[`CONTEXT.md`](../CONTEXT.md) · [`docs/ROADMAP.md`](ROADMAP.md).
