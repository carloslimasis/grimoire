# ADR 0002 — JSON sidecar para metadados de Edition

**Status:** Aceito

## Contexto

O Sync precisa saber se um livro já em disco representa a Edition atual na sua Plataforma. Sem esse sinal, o grimoire pode ou re-baixar todo livro em todo Sync (desperdício, lento e um caminho para banimentos de IP) ou, como faz hoje, pular qualquer livro cujo arquivo exista (perde silenciosamente atualizações da Manning).

O sinal de Edition fornecido pela Manning é um timestamp `lastUpdated` na resposta da API de licenças. O grimoire precisa persistir o timestamp que observou por último para cada livro, para que o próximo Sync possa comparar e re-baixar quando houver um mais novo.

## Decisão

Guardar um arquivo JSON **Sidecar** por livro, dentro de um subdiretório oculto `.grimoire/` no diretório da Biblioteca Local de cada Plataforma:

```
~/Books/grimoire/manning/
  .grimoire/
    Designing_Data-Intensive_Applications.epub.json
    100_Go_Mistakes_and_How_to_Avoid_Them.epub.json
  Designing_Data-Intensive_Applications.epub
  100_Go_Mistakes_and_How_to_Avoid_Them.epub
```

Cada Sidecar contém:

```json
{
  "platform": "manning",
  "book_id": "999",
  "format": "epub",
  "edition_signal": "2025-04-12T14:23:01Z",
  "downloaded_at": "2026-06-26T03:00:00Z"
}
```

Apenas Plataformas que de fato expõem um sinal de Edition escrevem Sidecars. A Manning escreve hoje; Pragprog/Casa do Código/Humble Bundle não, então seus diretórios de Biblioteca nunca ganham um subdiretório `.grimoire/`.

## Alternativas consideradas

- **Sidecar visível ao lado do livro** (`Titulo.epub.grimoire.json` junto de `Titulo.epub`) — sobrevive a renomeações do arquivo do livro, mas polui a listagem de diretório vista pelo usuário. O usuário lê livros abrindo a pasta da Biblioteca; bagunça ali tem um custo ergonômico real.

- **Arquivo de índice central** (`~/Books/grimoire/.grimoire/index.json` mapeando platform+book_id → sinal) — descobrível num único arquivo, mas um ponto único de corrupção: uma escrita ruim mata os metadados de todos os livros de uma vez. Também força travamento quando um Sync interativo e um Sync agendado rodam ao mesmo tempo. Sidecars isolam o dano a um livro (que o próximo Sync auto-cura re-baixando) e não precisam de coordenação entre processos.

- **mtime do sistema de arquivos como sinal** — zero arquivos extras, mas qualquer ferramenta que toque o arquivo (cp, rsync, syncthing, software de backup, até alguns leitores de EPUB) pode redefinir o mtime. Não é robusto fora do controle exclusivo do grimoire sobre a Biblioteca.

- **Atributos estendidos (xattr)** — invisíveis ao ls, sem arquivo separado, mas não portáveis: as APIs diferem entre Linux/macOS/Windows e vários sistemas de arquivos (FAT, exFAT em drives removíveis) não os suportam. Conflita com o compromisso do grimoire com suporte multiplataforma.

## Consequências

- Um Sync pode escrever até um Sidecar por livro baixado. A contagem de arquivos na Biblioteca Local aproximadamente dobra para Plataformas com rastreamento de Edition; a pegada em disco é desprezível (~200 bytes por Sidecar).
- A perda de um Sidecar (deleção manual, ausência numa instalação limpa, corrupção) é tratada como "Edition desconhecida" → o próximo Sync re-baixa o livro e reescreve o Sidecar. A funcionalidade é auto-curável.
- Se o usuário mover apenas alguns arquivos de livro para fora de um diretório de Plataforma (ex.: escolhe 3 livros para copiar num tablet), os Sidecars não os seguem. A Biblioteca na máquina de origem permanece consistente; num destino sem grimoire, o livro órfão é apenas um arquivo como qualquer outro.
- Adicionar rastreamento de Edition a outra Plataforma depois não exige migração de schema: o pacote daquela Plataforma simplesmente passa a escrever Sidecars, e o Sync passa a respeitá-los. Plataformas existentes sem Sidecars mantêm sua semântica atual de "pular se existe".
