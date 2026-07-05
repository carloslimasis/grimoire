# Grimoire — Glossário de domínio

## Grimoire
A ferramenta CLI. Baixa ebooks das Plataformas suportadas para a Biblioteca Local.

## Plataforma (Platform)
Uma das lojas de ebooks suportadas. Atualmente quatro: Manning, Pragprog, Casa do Código, Humble Bundle. A Leanpub é a quinta planejada, autenticando via um cookie de navegador copiado manualmente (mesmo formato da Humble Bundle) porque a página de login da Leanpub é protegida por reCAPTCHA e a API da Leanpub expõe apenas endpoints do lado do autor — leitores não conseguem listar nem baixar sua biblioteca por ela. Cada Plataforma tem seu próprio mecanismo de autenticação e sua Estratégia de Scraping.

## Biblioteca (Library)
O conjunto de livros que um usuário comprou numa dada Plataforma. O grimoire lê a Biblioteca para determinar o que sincronizar.

## Sync
A operação de baixar todo livro da Biblioteca de uma Plataforma que esteja ausente da Biblioteca Local ou cuja Edition registrada seja mais antiga que a atual da Plataforma. Quando uma Edition mais nova é detectada, a Política de Atualização configurada decide o que acontece. `--force` re-baixa tudo independentemente da Edition.

## Edition
A revisão específica de um livro num ponto no tempo numa Plataforma. O mesmo livro lógico pode ter múltiplas Editions ao longo da vida — livros da Manning especialmente evoluem por incrementos MEAP e atualizações pós-lançamento. Cada Edition é identificada por um sinal fornecido pela Plataforma (hoje: o timestamp `lastUpdated` da API de licenças da Manning; outras Plataformas podem adicionar o próprio sinal mais tarde). O grimoire registra a Edition que baixou para que um Sync posterior detecte se existe uma Edition mais nova upstream.

## Política de Atualização (Update Policy)
O que o Sync faz quando encontra uma Edition mais nova de um livro já presente na Biblioteca Local. Configurada globalmente em `~/.config/grimoire/config.toml`:
- `overwrite` (padrão) — re-baixa o livro, substituindo o arquivo local atomicamente; o resumo da execução o lista em "atualizados".
- `report-only` — deixa o arquivo local intocado; o resumo o lista em "atualização disponível".
- `keep-both` — renomeia o arquivo existente com um sufixo de data (`Titulo.AAAA-MM-DD.epub`) e baixa a nova Edition com o nome canônico. Acumula uso de disco; destinado a quem quer histórico.

## Sidecar
Um pequeno arquivo JSON que registra a Edition de um livro na Biblioteca Local. Vive num subdiretório oculto `.grimoire/` dentro do diretório da Biblioteca de cada Plataforma, nomeado a partir do arquivo do livro (`Titulo.epub.json`). Registra o sinal de Edition observado no momento do download para que um Sync posterior detecte mudanças upstream. Apenas Plataformas que expõem um sinal de Edition escrevem Sidecars; as demais nunca criam o subdiretório `.grimoire/`. Veja ADR-0002.

## Chave de Pedido (Order Key)
Específica da Humble Bundle. Um token de URL estável ligado à compra de um bundle, visível na URL `humblebundle.com/downloads?key=<token>`. Identifica qual bundle buscar via a API de pedidos. As Order Keys têm escopo de conta — uma chave só pode ser acessada pela conta que comprou o bundle.

## Cookie de Sessão (Session Cookie)
Específico da Humble Bundle. O cookie HTTP `_simpleauth_sess` que autentica as chamadas à API de pedidos. O usuário copia seu valor uma vez do DevTools do navegador (Application → Cookies → `_simpleauth_sess` em `humblebundle.com`) e o cola em `credentials.toml` sob `[humble_bundle] session_cookie`. O cookie normalmente dura meses. Quando expira, a API de pedidos retorna 401 e o grimoire imprime uma mensagem clara instruindo o usuário a renová-lo. Deve vir da conta de email+senha (não de uma sessão OAuth do Google/Facebook), que pode ser uma conta separada mesmo com o mesmo endereço de email.

## Cookie da Leanpub (Leanpub Cookie)
Específico da Leanpub. Uma string bruta de cabeçalho de cookie copiada literalmente da sessão autenticada do navegador do usuário, no formato `nome1=valor1; nome2=valor2; ...` — normalmente um único cookie de sessão mais o que o runtime Remix da Leanpub definir. O usuário chega em `leanpub.com/library` logado, abre DevTools → Application → Cookies → `leanpub.com`, e copia os cookies relevantes (ou usa "Copy as cURL" e extrai o cabeçalho `cookie:`) para `credentials.toml` sob `[leanpub] cookie`. Armazenado no keychain do SO. Quando expira, a URL da biblioteca responde com um 302 para `/sign_in` e o grimoire imprime uma mensagem clara de renovação. O modelo de colar-cookie é escolhido em vez do login scriptado porque o formulário de login da Leanpub é protegido por reCAPTCHA, e em vez da API da Leanpub porque essa API é apenas do autor.

## Credenciais (Credentials)
Dados de autenticação por plataforma divididos entre dois armazenamentos: valores sensíveis (senhas, número de pedido da Casa do Código, cookie de sessão da Humble Bundle, cookie da Leanpub) ficam no **keychain do SO** sob o nome de serviço `grimoire` (Secret Service no Linux, Keychain no macOS, Credential Manager no Windows); identificadores não sensíveis (emails, chaves de pedido da Humble Bundle) vivem em `~/.config/grimoire/credentials.toml` (modo 0600). Na leitura, o toml é o fallback — qualquer valor ausente do keychain é pego do arquivo, de modo que setups legados em texto puro continuam funcionando. Na escrita, campos sensíveis são enviados ao keychain e só caem para o arquivo quando o backend do keychain está indisponível (ex.: SSH headless sem Secret Service); nesse caso o wizard nomeia as plataformas afetadas. Manning e Pragprog usam email + senha. Casa do Código usa email + número de pedido. Humble Bundle usa Chaves de Pedido + Cookie de Sessão (veja Cookie de Sessão). Leanpub usa uma única string de cookie copiada do navegador (veja Cookie da Leanpub).

## Preferência de Formato (Format Preference)
Uma lista de formatos de ebook desejados (ex.: `["epub", "pdf"]`) configurada globalmente em `~/.config/grimoire/config.toml`. O grimoire baixa todo formato listado que um livro oferece — então `["epub", "pdf"]` busca os dois arquivos quando ambos existem. Liste um único formato (ex.: `["epub"]`) para manter um arquivo por livro. A ordem é cosmética: só define a sequência em que os arquivos são buscados.

## Biblioteca Local (Local Library)
O diretório em disco `~/Books/grimoire/{platform}/{title}.{ext}` onde os livros sincronizados são guardados. Organizado por Plataforma, plano dentro do diretório de cada Plataforma.

## Retry de Download (Download Retry)
Em caso de falha, o grimoire tenta baixar um livro até 3 vezes com backoff exponencial antes de pulá-lo. Livros que falharam são coletados e impressos como um resumo ao fim do Sync. Não aborta o Sync.

## Delay entre Requisições (Request Delay)
Uma pausa configurável entre requisições HTTP a uma Plataforma, com padrão de 2 segundos. Configurada globalmente em `~/.config/grimoire/config.toml`. Previne banimentos de conta por scraping agressivo.

## Canal de Notificação (Notification Channel)
Um canal de saída opcional que recebe um resumo de uma linha ao fim de toda execução de Sync. Configurado sob `[notifications] channel = "<url>"` em `~/.config/grimoire/config.toml`; vazio (o padrão) desabilita as notificações. A v1 só conhece o ntfy.sh — a URL é o endpoint completo do tópico e o corpo da mensagem vira o texto da notificação. O canal é endereçado por URL em vez de um enum tipado para que futuros backends Pushover/Telegram/email encaixem sem quebrar o config. Syncs silenciosos (nada baixado, nada falhou) são enviados na prioridade *low* do canal, de modo que o usuário pode silenciar os tiques semanais sem perder os altos que reportam novos livros ou falhas. Um Canal de Notificação que falha ao aceitar o POST nunca falha o Sync — a execução imprime um aviso local e prossegue.

## Estratégia de Scraping (Scraping Strategy)
O mecanismo, por Plataforma, usado para descobrir e baixar livros:
- **Manning**: login por formulário CAS (`login.manning.com/cas/login`) + scraping de fragmento HTML de `manning.com/dashboard/getLicensesAjax` (retorna linhas `<tr>` cruas, não uma página completa). Download via `manning.com/dashboard/download?productId=&downloadFormat=`.
- **Pragprog**: navegador headless Rod contra o portal de clientes do SendOwl (`transactions.sendowl.com/customer_accounts/164668`). Login via `POST /customer_accounts/164668/create_session` com os campos `customer_session[email]` e `customer_session[password]`; a cadeia de redirecionamento termina em `pragprog.com`. A página da biblioteca embute o JSON dos pedidos em `#ordersjson[data-orders]` (renderizado no servidor, sem esperar AJAX). A página de download por pedido em `download_url` lista links de formato com o texto `"{format}: {title}"` apontando para `/file?product_id={id}`; estes redirecionam para URLs assinadas do CloudFront que não exigem auth. Migrou para o SendOwl em 2020; sem API JSON.
- **Casa do Código**: navegador headless Rod contra `biblioteca.casadocodigo.com.br/painel`. O login usa email + número de pedido. Não existe API pública nem scraper conhecido.
- **Humble Bundle**: API JSON (`humblebundle.com/api/v1/order/{key}`, exige Cookie de Sessão). Filtra `subproducts[].downloads[]` onde `platform == "ebook"`, depois `download_struct[].url.web`. O Cookie de Sessão é fornecido pelo usuário via `credentials.toml` — sem automação de navegador, já que a pilha anti-bot da Humble torna o login scriptado não confiável.
- **Leanpub**: cliente HTTP + scrape de HTML contra `leanpub.com/library`. Autenticado via o Cookie da Leanpub fornecido pelo usuário, injetado num `cookiejar.Jar` para o domínio `leanpub.com`. A API é apenas do autor e o formulário de login é protegido por reCAPTCHA, então nem o login programático nem um token de API estão disponíveis. As URLs de download são extraídas do HTML da página da biblioteca e exigem o mesmo cookie jar para buscar.
