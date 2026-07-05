# Convenções de código

Regras e padrões que todo código do grimoire (escrito por humano ou IA) deve
seguir. Este é o detalhamento da seção "Convenções" do [`CLAUDE.md`](../CLAUDE.md).

> **Regra de ouro:** escreva código que se pareça com o código ao redor — mesma
> densidade de comentários, mesma nomenclatura, mesmos idiomas. A consistência
> vale mais do que a preferência pessoal.

---

## Índice

1. [Linguagem e ferramentas](#1-linguagem-e-ferramentas)
2. [Requisições HTTP](#2-requisições-http)
3. [URLs de scraping](#3-urls-de-scraping)
4. [Tratamento de erros](#4-tratamento-de-erros)
5. [Escrita de arquivos](#5-escrita-de-arquivos)
6. [Segredos e privacidade](#6-segredos-e-privacidade)
7. [Plataformas com browser](#7-plataformas-com-browser)
8. [Saída no terminal](#8-saída-no-terminal)
9. [Lint e formatação](#9-lint-e-formatação)

---

## 1. Linguagem e ferramentas

- **Versão do Go** é fixada em [`mise.toml`](../mise.toml) (hoje `1.26.4`). Rode
  `mise install` para casar sua versão local com a do projeto.
- **Formatação** é feita por `gofumpt` + `goimports` (rodados pelo
  `golangci-lint` v2) e por `gofmt -s` (`make fmt`). Não formate à mão.
- O binário é compilado com `make build`; a versão é carimbada via `-ldflags`
  a partir de `git describe`.

## 2. Requisições HTTP

- **Sempre** use `http.NewRequestWithContext` — nunca `http.NewRequest`. O
  linter `noctx` reprova requisições sem `context.Context`.
- **Sempre** passe `http.NoBody` (não `nil`) como corpo de requisições sem
  payload — o `gocritic/httpNoBody` exige isso.
- Feche todo `*http.Response.Body` (normalmente com `defer resp.Body.Close()`);
  o linter `bodyclose` verifica.
- Use as constantes da stdlib (`http.MethodGet`, `http.StatusOK`) em vez de
  strings/números mágicos — exigido por `usestdlibvars`.

```go
req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
if err != nil {
    return err
}
resp, err := client.Do(req)
if err != nil {
    return err
}
defer resp.Body.Close()
if resp.StatusCode != http.StatusOK {
    return fmt.Errorf("unexpected status %d", resp.StatusCode)
}
```

## 3. URLs de scraping

As URLs que raspamos devem ser **`var` de pacote** (não `const`), para que os
testes possam apontá-las para um `httptest.NewServer`. O código de produção
**nunca** as modifica.

```go
// Certo — testável.
var (
    licensesURL = "https://www.manning.com/dashboard/getLicensesAjax?..."
    downloadURL = "https://www.manning.com/dashboard/download"
)

// Errado — teste não consegue redirecionar para httptest.
const licensesURL = "https://www.manning.com/dashboard/getLicensesAjax?..."
```

Veja como isso é explorado nos testes em [`docs/TESTING.md`](TESTING.md).

## 4. Tratamento de erros

- **Compare erros com `errors.Is` / `errors.As`**, nunca com `err == X`. O
  linter `errorlint` reprova a comparação direta.
- Enriqueça o contexto com `fmt.Errorf("...: %w", err)` (o `%w` preserva a
  cadeia de erros).
- Erros sentinela são `var` de pacote nomeados `errXxx` (não exportados) ou
  `ErrXxx` (exportados) — ex.: `errSessionExpired`, `secret.ErrUnavailable`.

```go
if errors.Is(err, secret.ErrUnavailable) {
    // cai para o arquivo TOML
}
```

## 5. Escrita de arquivos

- **Modos octais** usam a sintaxe Go 1.13+: `0o600`, `0o755` (exigido por
  `gocritic/octalLiteral`).
- **Escritas importantes são atômicas**: escreva num arquivo temporário e
  faça `os.Rename` para o nome final. Um processo interrompido nunca deve deixar
  um arquivo pela metade com o nome canônico. Isso vale para downloads de livros
  (`internal/download`) e para sidecars (`internal/sidecar`).

```go
tmp := destPath + ".tmp"
// ...escreve tmp...
return os.Rename(tmp, destPath) // troca atômica
```

## 6. Segredos e privacidade

- **Nunca ecoe segredos em mensagens de erro** — cookies, senhas, tokens. Ao
  falhar por causa de um cookie malformado, descreva o *formato esperado*, não
  o valor recebido (veja `leanpub.New`).
- **Dumps de depuração vão com modo `0o600`.** Conteúdo autenticado (HTML da
  biblioteca) despejado em `--verbose` cai num diretório temporário compartilhado;
  mantenha-o legível só pelo usuário atual.
- Valores sensíveis vão para o keychain do SO; veja a divisão keychain/TOML na
  [arquitetura](ARCHITECTURE.md#8-credenciais-keychain--toml).

## 7. Plataformas com browser

As plataformas baseadas em Rod (`pragprog`, `casadocodigo`) seguem o padrão
**launch-work-close** dentro de `New()`: sobem o browser, fazem login, raspam a
biblioteca e **fecham o browser antes de `New()` retornar**. Nunca mantemos dois
browsers Rod vivos ao mesmo tempo — eles invalidam a sessão um do outro. Veja
[ADR-0001](adr/0001-hybrid-scraping-strategy.md).

## 8. Saída no terminal

- Toda saída passa pelos helpers de [`internal/ui`](../internal/ui/ui.go)
  (Lipgloss), não por `fmt.Println` cru espalhado pelo código.
- Saída passo a passo (`ui.Step`) e itens pulados (`ui.Skip`) são **gated** por
  `--verbose` (`ui.Verbose`). Um sync semanal desassistido de uma biblioteca
  madura não deve imprimir uma linha por livro já baixado — o resumo
  (`ui.SyncSummary`) já condensa a contagem numa linha.

## 9. Lint e formatação

- O conjunto de linters está em [`.golangci.yml`](../.golangci.yml) (v2). O CI
  roda `make audit` (test + lint + vuln + deadcode) em todo PR — **não faça
  merge com o CI vermelho**.
- `make lint` roda o `golangci-lint` via Docker (versão fixada); `make fmt`
  formata; `make vuln` roda o `govulncheck`; `make deadcode` acha código morto.
- Diretivas `//nolint` precisam nomear o linter e a razão (`nolintlint`).

---

**Veja também:** [`docs/TESTING.md`](TESTING.md) para as convenções de teste ·
[`docs/CONTRIBUTING.md`](CONTRIBUTING.md) para o fluxo de contribuição ·
[`docs/ARCHITECTURE.md`](ARCHITECTURE.md) para o desenho geral.
