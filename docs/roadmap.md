# Roadmap

O escopo de cada versão está no [PRD](prd.md). Decisões tomadas depois dele estão no [glossário](../GLOSSARY.md) e nos [ADRs](adr/); quando divergem do PRD, valem elas.

## v1.0 — MVP completo

A v1.0 é construída em sete etapas. As etapas definem a ordem de construção, não um recorte de escopo: a v1.0 só está pronta com todas concluídas e com os critérios da seção 19 do PRD atendidos. Cada etapa vira uma spec própria, que por sua vez é dividida em tickets.

### Antes da etapa 2 — verificações pendentes do ambiente

O Docker do ambiente de desenvolvimento falhou durante o ticket #2, que foi concluído sem estas verificações. Elas precisam ser feitas antes de começar a etapa 2:

- [x] Docker Desktop estável na máquina de desenvolvimento.
- [x] Imagem do backend construída com sucesso.
- [x] Testes de integração passando contra o Postgres de teste do Compose.
- [x] Bot subindo pelo Compose com um `.env` real e respondendo a `/start` no Telegram.
- [ ] Outra conta ignorada no Telegram real (por enquanto coberto só pelo teste de integração, por falta de uma segunda conta). Não bloqueia a etapa 2.
- [ ] Ambiente WSL2 com uma distribuição Linux instalada (hoje só existe a distribuição interna do Docker Desktop), conforme a decisão de desenvolver em WSL2. O `Makefile` usa sintaxe de shell POSIX e não funciona pelo `make` nativo do Windows, que executa as receitas no `cmd.exe`.
- [ ] `golangci-lint` numa versão compilada com Go 1.27 ou superior (a instalada não analisa o módulo, que usa Go 1.27); necessário para o ticket #9.

### Antes da etapa 2 — cobertura da IGDB

Script descartável que mede, sobre uma lista real de 30 a 50 jogos, quantos têm estimativa de duração, capa e gêneros na IGDB, e quantos títulos geram ambiguidade. O resultado orienta o modelo de recomendação por duração (etapa 4).

### Etapa 1 — Esqueleto

- Docker Compose com backend Go, PostgreSQL e rede interna.
- Migrações versionadas e acesso ao banco.
- Bot Go recebendo mensagens por long polling e recusando contas não autorizadas.
- Pontos de troca para o transporte do Telegram e o relógio, usados pelos testes. Os de IGDB e provedor de IA nascem nas etapas 2 e 3, junto com o primeiro código que os usa.
- Assistente de configuração mínimo: gera o `.env` e valida o token do Telegram e a conta autorizada.
- Makefile com os alvos básicos de desenvolvimento (WSL2) e CI rodando as mesmas verificações.

### Etapa 2 — Biblioteca e jogatinas por comandos

A partir desta etapa o bot já é usado no dia a dia, sem IA.

- Integração IGDB: busca, ambiguidade, cache e atualização de metadados, atrás de um ponto de troca usado pelos testes.
- Registro manual de jogo e fusão posterior com a IGDB.
- Biblioteca: acessos (próprio, assinatura, empréstimo), desejos de compra, intenções de jogar e a coleção derivada dos acessos próprios.
- Jogatinas: estados, marcos, sessões, totais declarados, anotações e notas.
- `/registrar`, `/jogos`, `/estatisticas` e `/ajuda`.
- Ações pendentes e aprovação para exclusões e fusões, reversão, expiração de 24h.
- Fila de trabalhos e outbox no PostgreSQL.

### Etapa 3 — Serviço de IA

- Serviço Python com o harness, provedores OpenAI e Anthropic atrás de um ponto de troca usado pelos testes, e o token de execução.
- Interpretação de mensagens livres usando as mesmas operações de domínio dos comandos.
- Resumo de operações montado pelo Go em cada resposta.
- `/config` e preferências (spoilers, plataformas, fuso).
- Mensagens de contexto, política de memória e retenção.
- OpenTelemetry básico correlacionando Go e Python.
- Primeiras evals, a partir dos casos mínimos do PRD.

### Etapa 4 — Recomendações e sorteios

- Filtros determinísticos e sorteios no Go.
- Recomendações explicadas pela IA, com estimativas de duração e fonte.
- `/recomendar`.

### Etapa 5 — Reviews

- Review por jogatina com versões, entrevista guiada, complemento, organização e correção.
- Aprovação antes de tornar atual uma versão proposta pela IA.
- Comparações entre versões e entre jogatinas.
- `/review`.

### Etapa 6 — Instruções, dados e instalação

- Instruções personalizadas e `/regras`.
- Exportação (JSON versionado e reviews em Markdown), backup e restauração testada.
- Assistente de configuração completo, validando IGDB e provedor de IA.

### Etapa 7 — Observabilidade e release

- Langfuse opcional e configuração de observabilidade separada.
- Evals completas para os modelos suportados e métricas medidas publicadas.
- Documentação final, imagens publicadas e release `v1.0.0`.

## v1.1 — Preços

Comparação de preços, acompanhamento de promoções e alertas de queda de preço. Fontes, lojas, regiões, frequência e regras dos alertas serão definidas depois.

## v1.2 — Voz

Mensagens de voz transcritas e interpretadas pelo mesmo fluxo das mensagens de texto, como recurso opcional. A direção já discutida está na seção 2.3 do PRD.
