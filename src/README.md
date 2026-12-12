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

O container, o volume e o `financial_manager` são os mesmos. `make migrate` nunca apaga nada. Num banco que o `deprecated/` criou, além das tabelas da carteira, acrescenta `schema_migrations`, `outbox_events` e a `river_migration`, que registra as versões da fila River que o `deprecated/` já tinha criado sem anotar. Os dois binários funcionam sobre ele, e dá para voltar ao antigo a qualquer momento.

**Cuidado:** `make migrate-apply` e `make db-reset`, do `deprecated/`, apagam esse banco. Nenhum alvo do Makefile daqui apaga dado.

### Variáveis de ambiente

| Variável | Obrigatória | Descrição |
|---|---|---|
| `DATABASE_URL` | sim | Postgres. Os alvos do `make` apontam para o banco local |
| `GOOGLE_CLIENT_ID` | sim | Audience esperada nos ID tokens |
| `OPENFINANCE_PROVIDER` | sim | `mock` ou `pluggy`. Não tem valor padrão, para o mock nunca passar por dinheiro de verdade. Os alvos do `make` passam `mock`. O mesmo provedor lê as contas e os investimentos |
| `PLUGGY_CLIENT_ID`, `PLUGGY_CLIENT_SECRET` | com `pluggy` | Exporte no shell, nunca em arquivo |
| `PLUGGY_BASE_URL` | não | Padrão `https://api.pluggy.ai` |
| `BENCHMARK_BASE_URL` | não | API do Banco Central de onde vem o CDI com `pluggy`. Padrão `https://api.bcb.gov.br` |
| `PERFORMANCE_FEE_CHARGING` | não | Só aceita `off`, que é o padrão. `on` faz a API recusar a subida: a cobrança da taxa sobre o ganho não existe, e não se liga por variável |
| `ALLOCATION_SUGGESTION` | não | `off` (o padrão, também quando vazia) ou `on`. Liga o perfil de investidor, a comparação da carteira com a alocação de referência e o agente `allocation-reviewer`, de recomendação. Qualquer outro valor faz a API recusar a subida. Veja o aviso em [Perfil de investidor e desvio da alocação](#perfil-de-investidor-e-desvio-da-alocação-desligado-por-padrão) |
| `AGENT_REASONING` | não | `rules` (o padrão, também quando vazia) ou `llm`, que deixa um modelo redigir o texto das sugestões de organização. Qualquer outro valor faz a API recusar a subida. Veja [O modelo de linguagem](#o-modelo-de-linguagem-desligado-por-padrão) |
| `OPENROUTER_API_KEY` | com `llm` | Exporte no shell, nunca em arquivo. Nunca aparece em log nem em erro |
| `OPENROUTER_MODEL`, `OPENROUTER_FALLBACK_MODEL`, `OPENROUTER_CALL_LIMIT`, `OPENROUTER_BASE_URL` | não | Só lidas com `llm`. Padrões em [O modelo de linguagem](#o-modelo-de-linguagem-desligado-por-padrão) |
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
| `internal/pluggy` | Cliente da Pluggy. Implementa `ledger.Provider` e, com `Investments`, `institution.Provider` |
| `internal/mockbank` | Provedor falso. Implementa `ledger.Provider` e, com `Investments`, `institution.Provider`. O `CDI` dele é fixo e não sai da máquina |
| `internal/portfolio/domain` | A carteira de investimentos: `Connection`, `Holding`, o retorno ponderado pelo tempo (`performance`), o índice de referência e o port dele (`benchmark`), a apuração da taxa sobre o ganho (`fee`), o perfil de investidor (`profile`), o desvio da alocação por classe de ativo (`allocation`), o port `institution.Provider` e os valores comuns (`Money`, `Rate`, `TypedID`). Não importa nada de fora dele |
| `internal/portfolio/application` | Um pacote por caso de uso: conectar, listar, sincronizar, consolidar, medir o desempenho (`measureperformance`), apurar a taxa (`assessperformancefee`), listar as apurações (`listfeeassessments`), responder e ler o perfil (`assessinvestorprofile`, `readinvestorprofile`) e medir o desvio da alocação (`measureallocationdrift`). Só orquestra |
| `internal/portfolio/adapter` | Repositórios em Postgres (`persistence`, que também guarda as taxas do índice), o CDI do Banco Central (`centralbank`), um mapper com payload versionado por evento (`eventmapper`) e a versão em memória dos testes (`memory`) |
| `internal/agents/domain` | Os agentes: a `Suggestion` (aggregate, com um tipo por situação), o registro de cada agente e o `Roster` (`agent`), o port de leitura do desempenho (`performance`), o port de leitura do desvio da alocação por classe de ativo (`drift`), o id do usuário (`user`) e o port `events.UnitOfWork`. Não importa a carteira |
| `internal/agents/application` | Um pacote por caso de uso: sugerir (`suggestaction`), aceitar (`acceptsuggestion`), recusar (`declinesuggestion`), vencer (`expiresuggestions`) e listar (`listsuggestions`). Só orquestra |
| `internal/agents/reasoning/rules` | Os agentes que raciocinam por regra fixa e o `Catalog` com todos eles |
| `internal/agents/reasoning/worded` | O decorador que pede ao port `agent.Wording` o texto das propostas de organização e volta ao texto da regra em qualquer falha |
| `internal/agents/adapter` | Postgres (`persistence`), memória dos testes (`memory`), o assinante do outbox (`subscriber`), o mapper de cada evento (`eventmapper`), o cliente do OpenRouter que redige o texto (`openrouter`) e a camada que lê o desempenho e o desvio da alocação da carteira (`portfolio`), único pacote dos agentes que importa a carteira |
| `internal/outbox` | O outbox genérico: envelope, mappers, assinantes, o escritor que grava na transação e a fila River que entrega. Não sabe nada da carteira |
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
| POST, GET | `/v1/portfolio/connections` | Conectar uma instituição (`item_id`), listar conexões |
| POST | `/v1/portfolio/connections/{id}/synchronizations` | Sincronizar a conexão agora |
| GET | `/v1/portfolio/holdings` | Carteira consolidada: posições e totais por instituição, por classe e por moeda |
| GET | `/v1/portfolio/performance` | Retorno da carteira em reais contra o CDI (`from`, `to`, no formato `AAAA-MM-DD`) |
| POST, GET | `/v1/portfolio/fee-assessments` | Apurar a taxa sobre o ganho de cada semestre fechado que falta, listar as apurações. Nada é cobrado |
| PUT, GET | `/v1/portfolio/investor-profile` | Responder o questionário de perfil (substitui o anterior), ler o perfil. Só com `ALLOCATION_SUGGESTION=on` |
| GET | `/v1/portfolio/allocation-suggestion` | Comparar a carteira, por classe de ativo, com a alocação de referência do perfil. Só com `ALLOCATION_SUGGESTION=on` |
| GET | `/v1/suggestions` | Sugestões dos agentes para o usuário, da mais nova para a mais antiga (`status`: `suggested`, `accepted`, `declined` ou `expired`) |
| POST | `/v1/suggestions/{id}/acceptance` | Aceitar a sugestão. Não executa nada |
| POST | `/v1/suggestions/{id}/refusal` | Recusar a sugestão |

## Carteira de investimentos

O `internal/portfolio` é o único contexto em camadas, como pede o plano do gestor de investimentos: `domain` tem a regra e os ports, `application` orquestra, `adapter` fala com o banco e o log. O resto do `src/` segue plano.

- **A conexão** é o consentimento do investidor numa instituição, o `item` da Pluggy. Um item pertence a uma conexão só.
- **A sincronização** consulta o provedor antes de abrir a transação, e grava todas as posições juntas. Sincronizar duas vezes no mesmo dia deixa uma foto por posição e nenhum movimento repetido.
- **A foto da posição** guarda bruto, líquido e impostos de um dia. Os totais da carteira somam o líquido, e nunca somam moedas diferentes.
- **Os eventos** (`InstitutionConnected`, `PositionRecorded`, `MovementRegistered`, `PerformanceFeeAssessed`, `InvestorProfileAssessed`) entram no outbox na mesma transação do aggregate e chegam ao log pela fila, sem valores em dinheiro e sem as respostas do questionário. Veja [Eventos: outbox e fila](#eventos-outbox-e-fila).
- Nada aqui compra, vende, move dinheiro, cobra ou promete retorno.

### Retorno contra o CDI

`GET /v1/portfolio/performance` mede o retorno ponderado pelo tempo das posições em reais, e por isso **só existe a partir da primeira sincronização**: antes dela, a resposta é 404 `portfolio_not_tracked`. Sem `to`, o período termina hoje (UTC); sem `from`, começa no primeiro dia acompanhado.

1. Em cada dia com foto, a carteira vale a soma da última foto de cada posição. Aporte e resgate (inclusive a posição que surge, ou zera sem resgate registrado) são fluxos, e não rendimento.
2. Cada trecho entre duas fotos cresce `(valor final − fluxos) / valor inicial`, e o índice da carteira é o produto desses crescimentos, começando em 1. Trecho que começa em zero fica de fora.
3. O CDI recebe o mesmo dinheiro nos mesmos dias, rendendo o produto de `(1 + taxa diária)` entre as fotos. O ganho dele é arredondado para o centavo, metade para o par, uma vez só no fim.
4. O excesso é o ganho da carteira menos o do CDI, e o retorno menos o retorno do CDI. `rates_until` diz o último dia com taxa publicada.
5. Posição em outra moeda fica de fora e é contada em `holdings_left_out`. Nada é projetado: só entram fotos e taxas que já existem.

Com `mock`, o CDI é fixo em 0,050788% por dia útil e nunca vai à internet. Com `pluggy`, o CDI é a série 12 do SGS do Banco Central, guardada na tabela `benchmark_rates`: o banco só é consultado pelos dias que ainda não estão lá. Se ele não responde, a rota devolve 502 `benchmark_unavailable`.

### Taxa sobre o ganho: calculada e desligada

`POST /v1/portfolio/fee-assessments` apura, em ordem, cada semestre fechado (janeiro a junho, julho a dezembro, em UTC) que ainda não foi apurado, desde o semestre do primeiro dia acompanhado. Um semestre só é apurado quando o CDI já tem taxa publicada num dia depois do último dia dele: assim todas as taxas do semestre certamente estão publicadas. Até lá ele fica pendente, junto com os seguintes, e a resposta traz só o que já foi apurado, sem erro; um `POST` mais tarde o apura. Chamar de novo sem semestre pendente não grava nada e devolve a mesma lista. `GET` lista o que já foi apurado. A conta segue o molde da Res. CVM 175, Anexo I, art. 28:

```
linha d'água atualizada = índice da linha d'água × produto de (1 + taxa diária do CDI × percentual) desde o dia dela
excedente = valor no fim do semestre × (1 − linha d'água atualizada / índice no fim do semestre), ou zero
taxa calculada = 20% do excedente, arredondada para baixo no centavo
```

- O valor e o índice são os da última foto até o último dia do semestre, líquidos de impostos. O padrão é 100% do CDI e 20% do que excede. Percentual abaixo de 100% é recusado (§ 1º, II).
- A primeira linha d'água é o índice 1 no primeiro dia acompanhado. Com taxa calculada maior que zero, ela sobe para o índice do fim do semestre; sem taxa, fica onde estava, e o semestre seguinte precisa superá-la corrigida desde o dia dela (§§ 2º e 3º).
- Índices e linhas d'água são guardados como fração exata (`numerador/denominador`) em `portfolio_fee_assessments`, porque cada semestre parte da linha d'água do anterior. A resposta mostra razões com oito casas e dinheiro em centavos.
- **Nada é cobrado.** A única política de cobrança é `ChargingDisabled`: o valor devido (`due_fee`) é zero, sempre, e a tabela recusa outra coisa. A resposta diz `charging: "disabled"` e traz um aviso de que é uma simulação. A linha d'água anda mesmo assim, para a simulação ser a mesma conta que valeria se houvesse cobrança.
- **`PERFORMANCE_FEE_CHARGING=on` é recusado de propósito.** Cobrar a taxa é decisão de produto que depende de parecer jurídico (Res. CVM 19, art. 16), e ligá-la seria uma mudança de código: outra política e um adapter de cobrança, que não existem.

Sem posição em reais acompanhada, a apuração responde 404 `portfolio_not_tracked`; sem o CDI, 502 `benchmark_unavailable`.

### Perfil de investidor e desvio da alocação: desligado por padrão

> **Aviso.** Ligar `ALLOCATION_SUGGESTION=on` para qualquer pessoa além do próprio operador depende de parecer jurídico: comparar a carteira de alguém com uma alocação por perfil, e sugerir que ela reveja a alocação, pode ser consultoria de valores mobiliários (Res. CVM 19). Os percentuais de referência e os limites da pontuação abaixo são **provisórios**, à espera de decisão, e não foram calibrados.

A chave liga duas coisas juntas:

- as três rotas abaixo;
- o agente `allocation-reviewer` (veja [Agentes de hoje](#agentes-de-hoje)).

Com a chave desligada (o padrão), as três rotas existem e respondem 404 `feature_disabled`, nenhum caso de uso é montado, e o `allocation-reviewer` não entra no `Roster`.

`PUT /v1/portfolio/investor-profile` recebe as respostas nas três dimensões da Res. CVM 30, art. 3:

```json
{"objective": "growth", "emergency_reserve": "yes", "horizon": "over_5_years", "knowledge": "basic"}
```

| Pergunta | Respostas e pontos |
|---|---|
| `objective` | `preserve` 0, `income` 2, `growth` 4 |
| `emergency_reserve` | `no` 0, `yes` 1 |
| `horizon` | `under_2_years` 0, `2_to_5_years` 2, `over_5_years` 4 |
| `knowledge` | `none` 0, `basic` 1, `experienced` 2 |

- A soma vai de 0 a 11: até 3 é `conservative`, de 4 a 7 é `moderate`, de 8 em diante é `bold`.
- Sem reserva de emergência (`no`) ou sem conhecimento (`none`), o perfil nunca passa de `moderate`, seja qual for a soma.
- Resposta fora da tabela, ou faltando, é 422 `invalid_investor_profile_answer`. Responder de novo substitui o perfil e registra o evento outra vez. O perfil guardado mantém o resultado da pontuação da época, mesmo que a pontuação mude depois.
- O perfil vale 24 meses: `valid_until` é o último dia. Vencido, a comparação responde 422 `investor_profile_expired` até o investidor responder de novo. Sem perfil, as duas rotas `GET` respondem 404 `investor_profile_not_found`.

`GET /v1/portfolio/allocation-suggestion` soma o líquido das posições ativas em reais por classe de ativo e compara com a alocação de referência do perfil. A rota mantém o nome antigo; no domínio o cálculo se chama `Drift`.

| Classe | Tipos de posição | `conservative` | `moderate` | `bold` |
|---|---|---|---|---|
| `fixed_income` | `fixed_income`, `pension` | 85% | 60% | 35% |
| `funds` | `mutual_fund`, `structured_note` | 10% | 20% | 25% |
| `variable_income` | `equity`, `etf` | 5% | 20% | 40% |
| `other` | `other` | 0% | 0% | 0% |

- Para cada classe a resposta traz o valor (`value`, em centavos), a fatia atual e a de referência (`current_share`, `target_share`, razões com oito casas: `0.25000000` é 25%), a diferença em pontos percentuais (`share_difference`: atual menos referência, `0.05` são 5 p.p. acima) e em dinheiro (`value_difference`: valor menos a fatia de referência do total, arredondada no centavo, metade para o par).
- Carteira vazia dá fatia atual zero em todas as classes e diferença em dinheiro zero. Posição em outra moeda fica de fora e é citada em `left_out_currencies`.
- Fala só de classes de ativo: nunca de um ativo específico, nunca de retorno futuro, e não envia ordem nenhuma. A resposta traz um `notice` dizendo que é uma comparação com a alocação de referência do perfil, e não recomendação de compra ou venda nem promessa de retorno.

## Agentes e sugestões

O `internal/agents` é o segundo contexto em camadas. Um agente lê um evento da carteira e, se tiver o que dizer, deixa uma **sugestão** para o usuário. A sugestão é só um aviso: nenhum agente envia ordem, movimenta dinheiro, promete retorno ou cobra nada, e aceitar uma sugestão só registra a resposta.

O caminho:

1. A carteira grava um evento no outbox, como `PositionRecorded`.
2. O assinante `agents` do outbox recebe o envelope, traduz o payload numa `Fact` e pergunta a cada agente do `Roster` que reage àquele evento.
3. O agente que propõe algo vira uma sugestão, gravada com o evento `ActionSuggested` na mesma transação.

O assinante só conhece os payloads da tabela `translations` de `internal/agents/adapter/subscriber`. Uma versão que ele não conhece é erro, e o River tenta de novo.

| Situação | Como chega lá |
|---|---|
| `suggested` | O agente sugeriu. Vale 7 dias, salvo se o registro do agente disser outro prazo |
| `accepted`, `declined` | O destinatário respondeu dentro do prazo. Responder uma segunda vez é 409 `suggestion_already_answered` |
| `expired` | O prazo passou sem resposta. Quem responde depois do prazo recebe 409 `suggestion_expired`, e a sugestão vence nessa hora |

- Só o destinatário responde. Para os outros, a sugestão não existe: 404 `suggestion_not_found`. O destinatário é o usuário autenticado, o mesmo id que a carteira usa como investidor.
- A listagem calcula a situação na hora. Uma sugestão vencida nunca aparece como `suggested`, mesmo antes de a tarefa periódica gravar o vencimento.
- A tarefa `agents.expire_suggestions` roda a cada hora, pela mesma fila do outbox, e grava `SuggestionExpired` para cada sugestão vencida.
- Dois índices únicos impedem repetição:
  - uma sugestão por agente e evento de origem, então o mesmo envelope entregue de novo não cria outra;
  - uma sugestão aberta por agente, destinatário e ação, então posições novas não empilham o mesmo aviso.

  Nos dois casos o caso de uso não faz nada e não dá erro.

### Natureza: organização ou recomendação

Todo agente declara uma natureza:

- `organization`: relata o que já aconteceu;
- `investment_advice`: recomendação, que pode ser consultoria de valores mobiliários (Res. CVM 19).

Uma sugestão `investment_advice` passa por duas travas:

1. **O `Roster`.** Só registra agentes `investment_advice` com `ALLOCATION_SUGGESTION=on`. Desligada, o agente não assina evento nenhum e nunca é chamado, então nenhum job falha por causa dele.
2. **A `AdvicePolicy` do aggregate.** `AdviceDisabled` recusa a sugestão com `ErrAdviceDisabled`. `AdviceToOperator` permite, e existe para o uso do próprio operador.

As duas travas abrem juntas, pela mesma chave: a tabela `agentAllowances`, em `cmd/api/agents.go`, dá para cada valor as naturezas do `Roster` e a política. Desligada, `organization` e `AdviceDisabled`; ligada, as duas naturezas e `AdviceToOperator`.

> **Aviso.** `AdviceToOperator` é para o operador ler as sugestões sobre a própria carteira. Ligar `ALLOCATION_SUGGESTION=on` para qualquer outra pessoa é consultoria de valores mobiliários (Res. CVM 19) e depende de parecer jurídico.

### Agentes de hoje

| Agente | Natureza | Reage a | Sugere |
|---|---|---|---|
| `benchmark-watcher` | `organization` | `PositionRecorded` | `review_performance_report` |
| `allocation-reviewer` | `investment_advice`, só com `ALLOCATION_SUGGESTION=on` | `PositionRecorded`, `InvestorProfileAssessed` | `review_allocation` |

O `benchmark-watcher` compara o retorno da carteira com o do CDI nos 30 dias que terminam no dia da posição. Ele lê os números pelo caso de uso de desempenho da carteira, o mesmo que serve `GET /v1/portfolio/performance`. As contas são exatas, sem `float`. Se a carteira rendeu menos, ele sugere rever o relatório, com um texto como "Nos últimos 30 dias a sua carteira rendeu 0,42% e o CDI rendeu 1,01%." e os pontos conferidos (janela, os dois retornos e até quando o CDI foi publicado).

Ele não propõe nada, e não dá erro, quando a janela não pode ser medida inteira: não há posição, a carteira só começou a ser acompanhada depois do início da janela, ou o CDI não publicou taxa nela. O texto nunca cita um ativo.

O `allocation-reviewer` compara a carteira de hoje, por classe de ativo, com a alocação de referência do perfil. Ele lê os números pelo caso de uso que serve `GET /v1/portfolio/allocation-suggestion`, atrás do port `drift.Reader`, com as fatias exatas, sem `float`. Se alguma classe está a mais de 10 pontos percentuais da referência, para cima ou para baixo, ele sugere rever a alocação, com um texto como "A sua carteira tem 45% em fundos e a referência do seu perfil moderado é 20%." (a classe mais distante) e uma frase que aponta para a comparação da alocação. Os pontos conferidos são o perfil, uma linha por classe além do limite com a fatia atual e a de referência, e o limite. O limite é um parâmetro da regra, fixado em 10 no `Catalog`.

Ele não propõe nada, e não dá erro, quando a carteira não pode ser comparada: sem perfil, com o perfil vencido, ou sem posição em reais. Também não propõe nada se todas as classes estão dentro do limite. O texto fala só de classes de ativo e do perfil: nunca cita um ativo ou produto, nunca fala em comprar ou vender e nunca projeta retorno.

O raciocínio de cada agente é uma regra fixa atrás do port `agent.Reasoning`. Com `AGENT_REASONING=llm`, um modelo de linguagem redige o texto das sugestões de organização, e a regra continua decidindo. Veja a seção seguinte.

### O modelo de linguagem: desligado por padrão

**A regra decide, o modelo redige.** A regra decide se há sugestão, qual a ação e quais os pontos conferidos. Com `AGENT_REASONING=llm`, o decorador de `internal/agents/reasoning/worded` envolve o raciocínio de cada agente: havendo proposta de natureza `organization`, ele pede ao port `agent.Wording` um texto novo para ela. A ação e os pontos conferidos nunca mudam. Proposta de `investment_advice` nunca vai ao modelo: o decorador nem envolve o raciocínio desses agentes.

**O que sai da máquina.** Só os pontos conferidos, rótulo e valor, como "Retorno da carteira: 0,42%". Nenhum id, nome de ativo, instituição ou valor em reais. A chave do agente e a ação também não vão.

**A guarda.** O texto do modelo só substitui o da regra se passar por `Rationale.Reworded`, no domínio (`internal/agents/domain/suggestion`):

- não pode estar vazio;
- tem no máximo 400 caracteres, num só parágrafo, sem quebra de linha;
- não usa vocabulário de recomendação, sem diferença de maiúscula ou acento: comprar, vender, investir, resgatar, aplicar, recomendar, sugerir que você, deveria, você deve e as suas flexões (a tabela `recommendation`);
- todo número que cita, como `0,42%` ou `01/11/2026`, é um dos valores dos pontos conferidos, com o mesmo sinal. Um número inventado, inclusive "30 dias" quando nenhum ponto diz 30, recusa o texto.

**Volta ao texto da regra.** Se o modelo falha, demora, o limite de chamadas acabou ou a guarda recusa o texto, a sugestão nasce com o texto da regra, sem erro: o job não falha nem é tentado de novo por causa disso. O motivo vai para o log em `WARN`, com a chave do agente e a regra da guarda que falhou, sem o texto recusado.

**O cliente.** `internal/agents/adapter/openrouter` chama `POST {OPENROUTER_BASE_URL}/chat/completions`, no formato da OpenAI, com `max_tokens` 300 e `temperature` 0.2, e lê `choices[0].message.content`. Cada chamada tem 15 segundos. O modelo reserva só é chamado, uma vez, quando o padrão, gratuito, recusa por limite de requisições (status 429). Qualquer outra falha do padrão (401, 5xx, erro de rede, tempo esgotado, nenhuma escolha, texto vazio ou resposta ilegível) volta como erro, sem chamar a reserva, e a sugestão fica com o texto da regra. O erro diz o modelo e o status, nunca a chave nem o corpo da resposta. O cliente não segue redirecionamento, para a chave não ir a outro host.

**Custo.**

- O modelo padrão é gratuito. A reserva, que é paga, só entra quando ele esgota o limite de requisições.
- Cada resposta tem no máximo 300 tokens. O valor é uma constante do cliente, e nenhuma variável o muda.
- Cada subida da API faz no máximo 20 chamadas. É um teto do próprio cliente: o `CallBudget` recusa ser criado acima de 20, e `OPENROUTER_CALL_LIMIT` só pode baixá-lo, de 1 a 20. Toda tentativa conta, a do modelo reserva inclusive. Acabado o limite, o cliente não chama mais nada até a API subir de novo, e as sugestões seguem com o texto da regra.
- Depois de cada chamada que deu certo, o log em `INFO` traz o que a API disse que ela custou, na linha `agents: openrouter call cost`: `model` (o modelo que respondeu), `prompt_tokens`, `completion_tokens` e `cost`, como a API escreveu, sem conversão para `float`. O que a API não informou aparece como `absent`. A linha nunca traz a chave, o prompt nem a resposta.

**Só dado de teste com `llm` ligado. Modelo gratuito pode guardar o que recebe, então com `AGENT_REASONING=llm` só pode passar dado de teste ou do provedor `mock`, nunca dado de uma conta real. A chamada de verdade ao OpenRouter é feita à mão, uma ou duas vezes, só para provar a conexão.**

| Variável | Padrão | Efeito |
|---|---|---|
| `AGENT_REASONING` | `rules` | `llm` liga a redação pelo modelo e exige `OPENROUTER_API_KEY`. Outro valor faz a API recusar a subida. Com `rules`, as variáveis abaixo são ignoradas e nenhum cliente é criado |
| `OPENROUTER_API_KEY` | vazio | Só lida do ambiente. Nunca em arquivo versionado nem em log |
| `OPENROUTER_MODEL` | `google/gemma-4-31b-it:free` | O modelo |
| `OPENROUTER_FALLBACK_MODEL` | `mistralai/mistral-nemo` | Chamado uma vez, só quando o padrão responde 429 |
| `OPENROUTER_CALL_LIMIT` | `20` | Chamadas por subida da API, de 1 a 20. Só baixa o teto de 20; acima dele, ou fora de um inteiro, a API recusa a subida |
| `OPENROUTER_BASE_URL` | `https://openrouter.ai/api/v1` | Trocado nos testes, que não chamam a rede |

Para rodar com o modelo, leia a chave no shell sem ecoar, para ela não ficar no histórico nem em arquivo, e suba a API:

```sh
read -rs OPENROUTER_API_KEY && export OPENROUTER_API_KEY
AGENT_REASONING=llm make run-devauth
```

Os testes automatizados nunca chamam a rede: o cliente e o caminho pela fila falam com um `httptest.Server` no lugar do OpenRouter.

### Agente novo

1. Escreva o raciocínio: um tipo com `Consider(ctx, agent.Fact) (agent.Proposal, bool, error)`. Se ele precisa ler outro contexto, declare o port em `internal/agents/domain` e implemente-o em `internal/agents/adapter`.
2. Registre o agente no `Catalog` de `internal/agents/reasoning/rules` com `agent.New(chave, natureza, raciocínio, eventos...)`. Use `ValidFor` para um prazo diferente de 7 dias. Se o `Catalog` passa a precisar de um port novo, ele recebe o port como parâmetro, e quem monta o adapter é `cmd/api/agents.go`.
3. Se ele reage a um evento novo, ou a uma versão nova de payload, acrescente a entrada em `translations`, em `internal/agents/adapter/subscriber`.
4. Se ele sugere uma ação nova, acrescente-a em `internal/agents/domain/suggestion/action.go`.

### Investimentos pela Pluggy

Com `OPENFINANCE_PROVIDER=pluggy`, a carteira lê o item da Pluggy: `GET /items/{id}` dá o nome da instituição, `GET /v2/investments` as posições e `GET /v2/investments/{id}/transactions` os movimentos, sempre até a última página. As contas e os investimentos usam o mesmo cliente, e por isso a mesma chave.

| Pluggy `type` | Classe |
|---|---|
| `FIXED_INCOME` | `fixed_income` |
| `MUTUAL_FUND` | `mutual_fund` |
| `EQUITY` | `equity` |
| `ETF` | `etf` |
| `SECURITY` | `pension` |
| `COE` | `structured_note` |
| `OTHER` | `other` |

Um `type` que não está na tabela faz a sincronização falhar, em vez de cair numa classe por palpite.

- **Valores da posição.** O líquido é o `balance`, o bruto é o `amount` (sem ele, o bruto é o líquido) e os impostos são `taxes` mais `taxes2`, com nulo valendo zero. A data da foto é a `date` da cota. `TOTAL_WITHDRAWAL` encerra a posição; `ACTIVE`, `PENDING` e nulo a mantêm.
- **Nome.** Sem `name`, a posição usa o `code` (CNPJ do fundo ou ticker), depois o `isin` e por último o id da Pluggy.
- **Movimentos.** `BUY` é aporte, `SELL` é resgate, `TAX` é imposto, `INTEREST` e `AMORTIZATION` são rendimento pago, e `TRANSFER` é entrada com `movementType` `CREDIT` e saída com `DEBIT` ou nulo, o padrão da Pluggy. O valor é sempre positivo. Resgate e rendimento usam o `netAmount`, o que de fato saiu da posição, e caem no `amount` sem ele; o resto usa o `amount`. Movimento sem valor, como transferência de cotas sem `amount`, fica de fora.
- **Moeda dos movimentos.** A transação da Pluggy não traz moeda, então a sincronização lê `GET /investments/{id}` para saber a moeda da posição.
- **Centavos.** Valor com mais de duas casas é arredondado no texto, metade para o par, sem passar por `float`. As contas continuam recusando a terceira casa.

Para testar na sandbox da Pluggy, exporte as credenciais no shell (nunca num arquivo) e suba a API:

```sh
export PLUGGY_CLIENT_ID=...
export PLUGGY_CLIENT_SECRET=...
make run-devauth OPENFINANCE_PROVIDER=pluggy
curl -X POST localhost:8080/v1/portfolio/connections -H "Authorization: Bearer voce@example.com" -d '{"item_id":"<item da sandbox>"}'
```

O `item_id` sai do widget da Pluggy ou do painel da sandbox.

## Eventos: outbox e fila

Todo evento da carteira passa pelo outbox. O caso de uso abre a transação pelo port `events.UnitOfWork`, que mora no domínio, e grava o aggregate e os eventos dentro dela. Chamada de rede (Pluggy, Banco Central) acontece antes, fora da transação.

Dentro da mesma transação, o `outbox.Writer`:

1. sela cada evento num envelope: id (uuid v7), nome, versão, `occurred_at` e o payload JSON que o mapper dedicado do evento produz (`internal/portfolio/adapter/eventmapper`);
2. grava os envelopes em `outbox_events`, num único `INSERT`;
3. enfileira, com `InsertManyTx` do River, um job por par (evento, assinante), no queue `outbox` e com o kind `event_delivery`. O job é único por assinante e id do evento.

Se o aggregate falha, nada do outbox fica. Se o outbox falha, o aggregate volta. Não há relay: o job nasce junto com o dado.

O worker roda como goroutine dentro da API, só por polling (sem `LISTEN/NOTIFY`), e para junto com o servidor no desligamento. Ele lê o envelope de `outbox_events` pelo id que está no job e chama o assinante. O queue e o kind são diferentes dos do `deprecated/`, então o cliente River antigo nunca pega esses jobs.

### Pelo menos uma vez

A entrega é **pelo menos uma vez**. Um assinante que falha é tentado de novo pelo River, com espera crescente, sem atrasar os outros assinantes do mesmo evento. O mesmo envelope pode chegar mais de uma vez, por exemplo quando o processo cai depois de o assinante terminar e antes de o job ser marcado. Por isso todo `outbox.Subscriber` tem de aguentar o mesmo envelope repetido: use o `Envelope.ID` para não repetir efeito. Os assinantes de hoje são dois:

- o log estruturado (`log.domain_event`), para o qual repetir é inofensivo;
- os agentes (`agents`), que não criam a mesma sugestão duas vezes.

Os eventos dos agentes passam pelo mesmo outbox, com mappers em `internal/agents/adapter/eventmapper`.

Para um assinante novo, crie um `outbox.Subscriber` com nome, os nomes dos eventos que quer e a função `Receive`. Registre-o em `outbox.NewSubscriptions`, em `cmd/api/outbox.go`. Se ele precisa da própria fila para trabalhar, use `Subscriptions.Subscribe` antes de `Queue.Start`.

### Tarefas periódicas

`Queue.Every(nome, intervalo, tarefa)` roda uma tarefa no mesmo queue `outbox`, com o kind `periodic_task`: uma vez ao subir e depois a cada intervalo. Registre a tarefa antes de `Queue.Start`. Hoje a única é `agents.expire_suggestions`, de hora em hora. Mudar o formato de um payload é criar uma versão nova no mapper.

### Jobs descartados

Depois das tentativas, o River marca o job como `discarded`. Para ver quais foram e de que evento:

```sql
SELECT j.id, j.args->>'subscriber' AS subscriber, e.name, e.version, e.occurred_at, j.attempt, j.errors
FROM river_job j
JOIN outbox_events e ON e.id = (j.args->>'event_id')::uuid
WHERE j.queue = 'outbox' AND j.state = 'discarded'
ORDER BY j.finalized_at DESC;
```

Corrigida a causa, para tentar de novo:

```sql
UPDATE river_job
SET state = 'available', finalized_at = NULL, scheduled_at = now(), max_attempts = attempt + 1
WHERE queue = 'outbox' AND state = 'discarded' AND id = <id do job>;
```

A `outbox_events` não tem limpeza automática.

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

São arquivos SQL numerados em `internal/postgres/migrations/`, dentro do binário. Cada um roda uma vez, numa transação. Para criar a próxima, acrescente o número seguinte, como `0004_<nome>.sql`. A `0001` usa `IF NOT EXISTS` só porque também roda em banco que o `deprecated/` criou. As seguintes não precisam. A `0006` cria a `outbox_events`. A `0007` cria a `agent_suggestions`, com os dois índices únicos das sugestões.

Depois dos arquivos, o mesmo caminho roda o migrador do River (`rivermigrate`), que cria as tabelas da fila. Se o banco já tem as tabelas que o `deprecated/` criou, mas sem a `river_migration`, ela é criada antes com as versões que o `deprecated/` aplicou, e o migrador segue a partir dali. Assim todo banco migrado, inclusive os dos testes, tem a fila.
