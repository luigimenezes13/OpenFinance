# Financial Manager, `src/`

API do gestor de gastos pessoais. Tem as mesmas rotas, o mesmo banco e as mesmas regras de negócio do [`deprecated/`](../deprecated/), com menos camadas: o handler lê o pedido, e o `ledger` tem a regra e o SQL.

## Rodando

Precisa de Docker e Go 1.27. Os comandos rodam de dentro de `src/`.

```sh
make migrate       # sobe o Postgres na porta 55432 e aplica as migrations que faltam
make run-devauth   # sobe a API com autenticação falsa, em que o token é um e-mail
curl localhost:8080/v1/me -H "Authorization: Bearer voce@example.com"
```

`make run` sobe a API com autenticação de verdade, e exige `GOOGLE_CLIENT_ID` e um ID token do Google. A autenticação falsa só existe na build com a tag `devauth`. O binário de produção não tem esse código, e nenhuma variável consegue ligá-lo.

Sem Go instalado:

```sh
docker compose run --rm --build --entrypoint /migrate api
GOOGLE_CLIENT_ID=... docker compose --profile api up --build
```

### O banco é o mesmo do `deprecated/`

O container, o volume e o `financial_manager` são os mesmos. `make migrate` nunca apaga nada, e num banco que o `deprecated/` criou só acrescenta a tabela `schema_migrations`. Os dois binários funcionam sobre ele, e dá para voltar ao antigo a qualquer momento.

**Cuidado:** `make migrate-apply` e `make db-reset`, do `deprecated/`, apagam esse banco. Nenhum alvo do Makefile daqui apaga dado.

### Variáveis de ambiente

| Variável | Obrigatória | Descrição |
|---|---|---|
| `DATABASE_URL` | sim | Postgres. Os alvos do `make` apontam para o banco local |
| `GOOGLE_CLIENT_ID` | sim | Audience esperada nos ID tokens |
| `OPENFINANCE_PROVIDER` | sim | `mock` ou `pluggy`. Não tem valor padrão, para o mock nunca passar por dinheiro de verdade. Os alvos do `make` passam `mock` |
| `PLUGGY_CLIENT_ID`, `PLUGGY_CLIENT_SECRET` | com `pluggy` | Exporte no shell, nunca em arquivo |
| `PLUGGY_BASE_URL` | não | Padrão `https://api.pluggy.ai` |
| `CORS_ALLOWED_ORIGINS` | não | Lista separada por vírgula. Vazia, nenhum cabeçalho CORS |
| `HTTP_ADDR` | não | Padrão `:8080` |

## Pacotes

| Pacote | O que guarda |
|---|---|
| `cmd/api` | Lê a configuração, cria cada peça e sobe o servidor |
| `cmd/migrate` | Aplica as migrations e termina. A API não aplica migration ao subir |
| `internal/api` | Rotas, handlers, JSON, autenticação, CORS e a tabela de erros |
| `internal/ledger` | Conta, categoria, transação e importação: a regra e o SQL |
| `internal/user` | Usuário, entrada e verificação do token |
| `internal/pluggy` | Cliente da Pluggy. Implementa `ledger.Provider` |
| `internal/mockbank` | Provedor falso. Implementa `ledger.Provider` |
| `internal/postgres` | Pool, migrations e o banco descartável dos testes |

## Regras que valem em todo o código

- **Dinheiro é `int64` em centavos.** Nenhum `float`.
- **O saldo só muda pela importação.** Lançar à mão não mexe nele, porque a autoridade sobre o saldo é o banco.
- **Cada usuário só vê o que é dele.** Todo método que busca por id recebe o `userID` e confere o dono.
- **A importação é tudo ou nada.** O provedor é consultado antes de abrir a transação, e lançamentos e saldo entram juntos.
- **O erro vira HTTP num lugar só**, a tabela de `internal/api/errors.go`. O texto do erro é o `message` da API, e por isso ele sobe sem embrulho. Erro de banco e de rede vira 500 com "erro interno" e vai para o log.

## Rotas

Todas as rotas `/v1` exigem `Authorization: Bearer <token>`.

| Método | Rota | Ação |
|---|---|---|
| GET | `/healthz` | Saúde do processo, com ping no banco |
| GET | `/v1/me` | Usuário autenticado |
| POST, GET | `/v1/accounts` | Criar, listar contas |
| GET, PATCH | `/v1/accounts/{id}` | Detalhe, renomear |
| POST, GET | `/v1/categories` | Criar, listar categorias |
| PATCH | `/v1/categories/{id}` | Renomear |
| PUT | `/v1/categories/{id}/parent` | Mover. `parent_id: null` leva para a raiz |
| POST | `/v1/categories/{id}/rules` | Criar regra de categorização |
| DELETE | `/v1/categories/{id}/rules/{rule}` | Remover regra |
| POST, GET | `/v1/transactions` | Lançar, extrato (`account_id`, `category_id`, `from`, `to`, `limit`, `offset`) |
| GET | `/v1/transactions/{id}` | Detalhe |
| PUT | `/v1/transactions/{id}/category` | Categorizar |
| POST | `/v1/transactions/import` | Importar do provedor |

## Testes

```sh
make test    # com -race, com e sem devauth
make fuzz    # 30 segundos de fuzzing na conversão para centavos
make check   # testes, gofmt, vet e govulncheck
```

Os testes com banco criam e apagam os próprios bancos no servidor de `TEST_DATABASE_URL`, e não tocam no `financial_manager`. Sem a variável, o `go test` os pula. No CI, a falta dela é falha.

### Contrato com o `deprecated/`

`TestContract` percorre as rotas e compara cada resposta com a que foi gravada do `deprecated/`, em `internal/api/testdata/contract/`. Onde a resposta mudou de propósito, há dois arquivos: `*.changed.deprecated.txt` e `*.changed.src.txt`.

O job `contract` do CI roda os mesmos roteiros contra o binário antigo, e assim prova que as gravações são dele. Ele também faz os dois binários escreverem, em turnos, no mesmo banco, e confere que leem a mesma coisa.

Para gravar de novo, suba o binário antigo como o job faz, num banco descartável, e rode o teste com as três variáveis `CONTRACT_*` e `-update`. Sem as variáveis, `-update` grava só os `*.changed.src.txt`.

## Migrations

São arquivos SQL numerados em `internal/postgres/migrations/`, dentro do binário. Cada um roda uma vez, numa transação. Para criar a próxima, acrescente `0002_<nome>.sql`. A `0001` usa `IF NOT EXISTS` só porque também roda em banco que o `deprecated/` criou. As seguintes não precisam.
