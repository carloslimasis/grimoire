# ADR 0001 — Estratégia de scraping híbrida por plataforma

**Status:** Aceito

## Contexto

O grimoire precisa descobrir e baixar ebooks de quatro plataformas. Cada plataforma difere em como renderiza sua biblioteca e expõe os links de download: algumas têm APIs JSON internas descobríveis, outras renderizam com JavaScript, outras servem HTML estático. Uma única abordagem de scraping não consegue ser ao mesmo tempo simples e confiável nas quatro.

## Decisão

Usar uma Estratégia de Scraping diferente por Plataforma, escolhendo a opção confiável mais barata para cada uma:

- **Manning** — cliente HTTP + parsing de fragmento HTML. Login por formulário CAS em `login.manning.com/cas/login`; o dashboard expõe os livros comprados via `getLicensesAjax`, que retorna linhas `<tr>` cruas que envolvemos numa `<table>` e parseamos com `golang.org/x/net/html`.
- **Pragprog** — navegador headless Rod. Após a migração da Pragprog para o SendOwl em 2020, o portal de clientes é renderizado por JS e não há API JSON pública; a lista de pedidos vem embutida em `#ordersjson[data-orders]` e os links de download de cada pedido vivem numa página separada por pedido.
- **Casa do Código** — navegador headless Rod. Site renderizado por JS sem API pública; o login usa email + número de pedido, e a página da biblioteca só é alcançada depois que o servidor Java EE reescreve as URLs com um parâmetro de caminho `;jsessionid=`.
- **Humble Bundle** — cliente HTTP contra a API JSON em `humblebundle.com/api/v1/order/{key}`. Exige um Cookie de Sessão (`_simpleauth_sess`) fornecido pelo usuário via `credentials.toml`; o login scriptado é não confiável por causa da pilha anti-bot da Humble.

## Alternativas consideradas

- **Automação de navegador para todas as plataformas** — uniforme, mas lenta, torna o Chromium uma dependência de runtime mesmo para Plataformas que não precisam, e é mais difícil de depurar do que uma chamada HTTP simples.
- **HTTP + parser de HTML para todas as plataformas** — quebra em sites renderizados por JS (Casa do Código e Pragprog pós-2020). Mesmo na Manning, a marcação é mais volátil do que o formato do endpoint de licenças.
- **Login scriptado para a Humble Bundle** — buscado brevemente, abandonado. O fluxo de login da Humble, fronteado por Cloudflare, detecta automação de forma confiável; a cópia manual do cookie via DevTools é o compromisso prático (veja CONTEXT.md `Cookie de Sessão`).

## Consequências

- Três padrões de integração distintos a manter (HTTP+HTML, Rod, HTTP+JSON). Quebras específicas de plataforma ficam isoladas — uma mudança de marcação da Manning não afeta a Pragprog.
- Rod (e portanto Chromium) é uma dependência de runtime obrigatória, usada por duas das quatro Plataformas atuais.
- Duas Plataformas baseadas em Rod devem seguir o padrão launch-work-close no `New()` para nunca mantermos dois browsers concorrentes — ter ambos vivos ao mesmo tempo faz as sessões upstream invalidarem uma à outra. A restrição é imposta no código, não neste ADR; veja `internal/platform/pragprog/pragprog.go` e `internal/platform/casadocodigo/casadocodigo.go`.
- Novas Plataformas (ex.: a adição planejada da Leanpub) devem ser avaliadas individualmente para escolher a estratégia certa.
