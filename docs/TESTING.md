# Testes

Como o grimoire é testado e quais regras todo teste novo deve respeitar.
Detalhamento da regra "sem browser, sem keychain, sem rede em testes" do
[`CLAUDE.md`](../CLAUDE.md).

---

## Filosofia

**Nenhum teste toca a rede, o browser ou o keychain do SO.** Testes precisam ser
rápidos, determinísticos e rodáveis em qualquer máquina (inclusive o CI headless,
onde não há Secret Service nem Chromium garantidos). Em vez disso usamos:

| Recurso real | Substituto no teste |
|---|---|
| Loja de ebooks (HTTP) | `httptest.NewServer` + URLs `var` repontadas |
| Keychain do SO | `secret.Store` em memória |
| A interface `Platform` | fakes escritos à mão |
| Backoff de retry (segundos) | `retryDelay` zerado via ponteiro |

## Como rodar

```sh
make test     # rápido
make cover    # com relatório de cobertura
make test-v   # verboso
make audit    # test + lint + vuln + deadcode (o que o CI roda)
```

Os testes ficam junto do código que exercitam, um arquivo `<pacote>_test.go` por
pacote (ex.: `internal/platform/manning/manning_test.go`).

## Padrão 1 — `httptest` + URLs repontadas

Como as URLs de scraping são `var` de pacote (veja
[CONVENTIONS.md §3](CONVENTIONS.md#3-urls-de-scraping)), um teste sobe um servidor
falso e aponta a URL para ele:

```go
func TestBooks(t *testing.T) {
    srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // devolve o fragmento HTML/JSON que a loja real devolveria
        fmt.Fprint(w, fixtureHTML)
    }))
    defer srv.Close()

    // repontar a URL de produção para o servidor falso
    old := licensesURL
    licensesURL = srv.URL
    defer func() { licensesURL = old }()

    // ...exercita Books() e verifica o resultado...
}
```

Isso vale para Manning (HTML), Humble Bundle (JSON) e Leanpub (SSR), e também
para o `doctor` (que tem suas próprias URLs `var` como `leanpubLibraryURL` e
`hbHostDoctor`).

## Padrão 2 — `secret.Store` em memória

`internal/config` fala com o keychain por meio da interface `secret.Store`,
guardada num `var` de pacote (`secretStore`). Os testes trocam a implementação de
produção (`secret.OSStore`) por uma versão em memória, exercitando a lógica de
`Save/LoadCredentials` sem tocar no keychain real.

```go
// substitui o store real por um fake em memória
oldStore := secretStore
secretStore = newFakeStore()
defer func() { secretStore = oldStore }()
```

## Padrão 3 — fakes para `Platform`

O contrato `Platform` tem só três métodos (`Name`, `Books`, `Download`), então um
fake que devolve livros fixos e conta chamadas de download é trivial de escrever.
Use isso para testar a orquestração em `cmd/sync.go` (política de Edition,
resumo, notificações) sem nenhuma loja real.

## Padrão 4 — zerar o backoff de retry

`download.WithRetry` espera com backoff exponencial (2s, 4s...). Para não deixar
os testes lentos, `retryDelay` é um `var` exposto via o ponteiro
`download.RetryDelay`, que os testes sobrescrevem para retornar `0`:

```go
old := *download.RetryDelay
*download.RetryDelay = func(int) time.Duration { return 0 }
defer func() { *download.RetryDelay = old }()
```

> O ponteiro existe porque uma função setter apareceria como export só-de-teste
> e não-alcançável para o analisador `deadcode`; um `var` ponteiro não.

## Cobertura no CI

O CI roda `make audit` em todo PR — isso inclui os testes, o `golangci-lint`, o
`govulncheck` e o `deadcode`. **Não faça merge com o CI vermelho.**

---

**Veja também:** [`docs/CONVENTIONS.md`](CONVENTIONS.md) ·
[`docs/CONTRIBUTING.md`](CONTRIBUTING.md) ·
[`docs/ARCHITECTURE.md`](ARCHITECTURE.md).
