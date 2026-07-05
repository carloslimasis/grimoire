# Trabalhando no grimoire

Ponto de entrada para contribuidores (humanos e IA). Este arquivo é um **índice
enxuto**: mantém a referência rápida do dia a dia e aponta para a documentação
detalhada. Comece por aqui e aprofunde conforme a necessidade.

## Documentação (progressive disclosure)

Leia na ordem conforme precisar de mais detalhe:

| Documento | Para quê |
|---|---|
| [`CONTEXT.md`](CONTEXT.md) | **Glossário de domínio** — comece aqui para entender o que as palavras significam. |
| [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) | **Arquitetura completa** com diagramas Mermaid — *como as peças se encaixam*. |
| [`docs/CONVENTIONS.md`](docs/CONVENTIONS.md) | **Convenções de código** — HTTP, erros, modos octais, segredos, browser. |
| [`docs/TESTING.md`](docs/TESTING.md) | **Convenções de teste** — httptest, store em memória, fakes, sem rede. |
| [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md) | **Fluxos práticos** — adicionar plataforma, campo secreto ou comando. |
| [`docs/adr/`](docs/adr/) | **ADRs** — leia para o *porquê* de algo ser do jeito que é. |
| [`docs/ROADMAP.md`](docs/ROADMAP.md) | Funcionalidades decididas e entregues. |

## Layout

| Caminho | Propósito |
|---|---|
| `cmd/` | Comandos Cobra (`sync`, `list`, `config`, `status`, `doctor`) |
| `internal/config/` | Arquivo TOML de credenciais + divisão com o keychain do SO |
| `internal/download/` | Baixador HTTP genérico com retry e UI de progresso |
| `internal/platform/<nome>/` | Um pacote por loja de ebooks |
| `internal/platform/platform.go` | A interface `Platform` que toda loja implementa |
| `internal/secret/` | Abstração do keychain do SO (com implementação em memória para testes) |
| `internal/notify/` | Resumo pós-sync enviado a um canal externo |
| `internal/ui/` | Helpers de saída com Lipgloss |

## Comandos comuns

| Tarefa | Comando |
|---|---|
| Compilar | `make build` |
| Testes | `make test` (rápido) ou `make cover` (com cobertura) |
| Lint | `make lint` (golangci-lint v2 via Docker, configurado em `.golangci.yml`; requer Docker) |
| Scan de vulnerabilidades | `make vuln` (govulncheck) |
| Código morto | `make deadcode` |
| Tudo em um | `make audit` (test + lint + vuln + deadcode) |
| Instalar ferramentas de dev | `make tools` (govulncheck, deadcode, goreleaser; golangci-lint roda via Docker) |
| Formatar | `make fmt` |

O CI roda `make audit` em todo PR — não faça merge com o CI vermelho.

## Referência rápida das convenções

O detalhamento está em [`docs/CONVENTIONS.md`](docs/CONVENTIONS.md). Em resumo:

- **Versão do Go** fixada em `mise.toml`. Use `mise install` para casar.
- **URLs que raspamos** são `var` de pacote (não `const`), para os testes
  apontarem para `httptest.NewServer`.
- **Requisições HTTP** usam `http.NewRequestWithContext` e `http.NoBody` — o lint
  exige ambos (`noctx`, `gocritic/httpNoBody`).
- **Modos octais** usam a sintaxe Go 1.13+: `0o600`, `0o755`
  (`gocritic/octalLiteral`).
- **Erros**: use `errors.Is` / `errors.As`, nunca `err == X` (`errorlint`).
- **Sem browser, sem keychain, sem rede em testes.** Use `httptest`, um
  `secret.Store` em memória e fakes para a interface `Platform`. Detalhes em
  [`docs/TESTING.md`](docs/TESTING.md).
- **Plataformas com browser** (`pragprog`, `casadocodigo`) seguem o padrão
  *launch-work-close* no `New()` para nunca manter dois browsers Rod
  concorrentes — eles invalidam a sessão um do outro. Veja
  [ADR-0001](docs/adr/0001-hybrid-scraping-strategy.md).

## Tarefas frequentes

Procedimentos completos em [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md):

- **Adicionar uma nova plataforma** — implemente `platform.Platform`, ligue em
  `cmd/sync.go` `buildPlatforms`, adicione testes via `httptest`, documente.
- **Adicionar um novo campo secreto** — adicione ao struct em
  `internal/config/config.go`, acrescente a `secretFields`, atualize o wizard em
  `cmd/config.go` e a documentação.
