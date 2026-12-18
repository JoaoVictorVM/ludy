# Ludy

Diário pessoal de jogos guiado por um bot do Telegram. Um backend em Go e um PostgreSQL rodam na sua máquina pelo Docker Compose, e o bot atende apenas a sua conta.

Produto em [`docs/prd.md`](docs/prd.md), ordem de construção em [`docs/roadmap.md`](docs/roadmap.md), vocabulário em [`GLOSSARY.md`](GLOSSARY.md) e decisões em [`docs/adr/`](docs/adr/).

## Desenvolvimento

### Pré-requisitos

- **WSL2** com uma distribuição Linux (Ubuntu, por exemplo). Clone e trabalhe dentro do sistema de arquivos do Linux (`~/...`), não em `/mnt/c`, para os arquivos e o Docker ficarem rápidos.
- **Docker** com o Compose v2: Docker Desktop com a integração WSL ativada para a sua distribuição, ou o Docker Engine instalado na própria distribuição.
- **Make** (`sudo apt install make`).
- **Go** na versão de `backend/go.mod`, para formatar, analisar e testar. Com o `GOTOOLCHAIN` padrão, um Go mais antigo baixa a versão certa sozinho.

Nenhuma outra ferramenta precisa ser instalada: o lint e o gerador de migrações rodam pelo `go run`, em versões fixadas no `Makefile`.

### Subir o ambiente

1. Crie um bot no Telegram com o [@BotFather](https://t.me/BotFather) e guarde o token.
2. Rode o assistente de configuração. Ele valida o token, descobre a sua conta a partir de uma mensagem que você envia ao bot, pergunta o fuso e grava o `.env`:

   ```sh
   docker compose -f compose.setup.yaml run --build --rm admin setup
   ```

   Rode de novo para mudar algum valor; nada é substituído sem confirmação. O [`.env.example`](.env.example) explica cada variável, caso prefira preencher à mão.

   Para buscar jogos na IGDB, preencha também `IGDB_CLIENT_ID` e `IGDB_CLIENT_SECRET`, que o assistente ainda não pergunta. Sem elas, só há registro manual.
3. Suba o PostgreSQL e o bot, e acompanhe os logs:

   ```sh
   make dev
   make logs
   ```

4. Mande `/start` ao bot. Para parar, `make down` (os dados continuam no volume).

### Comandos

`make help` lista todos os alvos. Os principais:

| Alvo | O que faz |
| --- | --- |
| `make fmt` | Formata o código Go |
| `make lint` | Verifica a formatação e roda os linters |
| `make test` | Testes de unidade |
| `make test-integration` | Todos os testes, contra um PostgreSQL descartável que nunca toca seus dados |
| `make check` | Tudo o que o CI verifica: formatação, lint e testes |
| `make build` | Constrói a imagem do backend |
| `make migration name=...` | Cria uma migração SQL nova em `backend/migrations` |

Nenhum alvo cotidiano apaga volumes ou dados. O CI roda `make check` em cada push e pull request.

## Licença

[MIT](LICENSE)
