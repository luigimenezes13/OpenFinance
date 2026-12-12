# Gestor de investimentos: plano e modelagem do MVP

Etapa 2 da OS "OpenFinance vira gestor de investimentos", de 11/12/2026. Este documento define o bounded context novo, os aggregates, os eventos e as fatias de código. As decisões de produto vêm da OS e do benchmark do PM, e não são rediscutidas aqui.

## O que o MVP entrega

1. Consolida os investimentos de várias instituições, lidos pelo Open Finance (Pluggy).
2. Mede o retorno da carteira contra o CDI. A Pluggy não entrega rentabilidade nem série histórica: o app guarda uma foto de cada posição a cada sincronização e calcula o retorno sozinho.
3. Calcula a taxa sobre o ganho no molde da Res. CVM 175, Anexo I, art. 28, e nunca cobra. A chave da cobrança nasce desligada.
4. Deixa prontos o perfil do investidor e a sugestão de alocação, atrás de uma chave desligada.
5. Tem um time de agentes: cada agente reage a um evento da fila e sugere uma ação ao usuário, que aceita ou recusa. Sugestão de organização financeira fica ligada. Sugestão sobre comprar, vender ou alocar fica atrás da mesma chave desligada do item 4. O pedido entrou em 11/12/2026, depois das fatias 1 a 4, e está na seção "Time de agentes".

Fica fora, por decisão do Luigi: ordem de compra ou venda, movimentação de dinheiro, promessa de retorno e cobrança real. Nenhuma fatia cria código para isso.

```mermaid
flowchart LR
  P[Pluggy<br/>posição e movimentação] -->|sincronização| H[Holding<br/>foto da posição + movimentos]
  H --> R[Retorno ponderado<br/>pelo tempo]
  C[CDI<br/>Banco Central, série 12] --> R
  R --> F[Taxa calculada<br/>chave desligada]
  H --> S[Desvio de alocação<br/>chave desligada]
  I[Perfil do investidor] --> S
  H -. evento na fila .-> A[Agentes<br/>sugerem uma ação]
  S -. chave desligada .-> A
  A --> U[Usuário<br/>aceita ou recusa]
```

## Onde o código mora

O `src/` é plano de propósito: o `ledger` tem a regra e o SQL no mesmo pacote. O contexto novo tem mais regra do que o `ledger` (retorno, linha d'água, perfil) e dois provedores externos (Pluggy e Banco Central), e a OS pede DDD e Clean Architecture. Por isso ele nasce em camadas, **sem mexer no `ledger`**:

```
src/internal/portfolio/
  domain/
    shared/        Money, Currency, TypedID, InvestorID, Rate, DateRange, eventos (Event, Dispatcher)
    connection/    aggregate Connection + Repository
    holding/       aggregate Holding (foto da posição, movimentos) + Repository + History
    institution/   port Provider (o que a instituição informa)
    benchmark/     port Benchmark (CDI) + fator acumulado
    performance/   cálculo do retorno ponderado pelo tempo
    fee/           aggregate FeeAssessment, linha d'água, política de cobrança
    profile/       aggregate InvestorProfile
    allocation/    desvio de alocação por classe de ativo
  application/     um pacote por caso de uso
  adapter/
    persistence/   repositórios em Postgres
    eventlog/      Dispatcher que registra os eventos, um mapper por evento
    centralbank/   CDI pela API do Banco Central
src/internal/agents/      contexto novo, na seção "Time de agentes"
src/internal/outbox/      o outbox transacional e a entrega pelo River, fatia 6
src/internal/pluggy/     ganha investments.go: implementa institution.Provider com o Client que já existe
src/internal/mockbank/   ganha investments.go: o provedor falso de investimentos
src/internal/api/        ganha portfolio.go: os handlers
```

Regras de dependência, as mesmas da nota `of-project_arch_decisions`:

- `domain/` não importa nada de fora dele. Os ports (repositórios, `Provider`, `Benchmark`, `Dispatcher`) vivem em `domain/`. Não existe `application/ports.go`.
- `application/` só orquestra: carrega o aggregate, chama o método dele e salva. Nenhuma conta de dinheiro em caso de uso.
- Identidade é `shared.TypedID[T]`, construída a partir de um `uuid.UUID` pronto. Quem lê texto é o handler ou o repositório.
- Aggregate não tem construtor de reidratação. O repositório usa o par `Memento()` e `FromMemento()`. O nome é Memento, e não Snapshot, porque "snapshot" neste contexto é a foto da posição.
- Dinheiro é `int64` em centavos. Taxa e retorno são razões exatas (`math/big.Rat`) dentro do domínio, e saem como texto decimal. Nenhum `float`.
- Sem `else`, sem `switch` por tipo ou status (tabela ou polimorfismo), sem comentário no corpo. Comentário de documentação só onde a assinatura não basta, em inglês.
- Teste em Go idiomático, como o repo já faz: `TestXxx` com tabela e `t.Run("should ...")`. Teste primeiro.

## Linguagem do contexto

| Termo | No código | O que é |
|---|---|---|
| Investidor | `InvestorID` | O usuário, visto por este contexto. É só o id que vem da autenticação |
| Conexão | `Connection` | O consentimento do investidor numa instituição. Na Pluggy é o `item` |
| Posição | `Holding` | Um investimento numa instituição: um CDB, um fundo, um ETF |
| Foto da posição | `PositionSnapshot` | O valor da posição numa data: bruto, líquido e impostos |
| Movimento | `Movement` | Aporte, resgate, rendimento pago, imposto ou transferência |
| Sincronização | caso de uso `synchronize` | Ler a instituição e gravar fotos e movimentos |
| Retorno | `performance.Report` | Ganho em reais e retorno ponderado pelo tempo num período |
| Índice de referência | `benchmark.Benchmark` | O CDI |
| Apuração | `fee.Assessment` | O cálculo da taxa de um semestre |
| Linha d'água | `fee.HighWaterMark` | O nível que a carteira precisa superar para haver taxa |
| Perfil | `profile.InvestorProfile` | Conservador, moderado ou arrojado, a partir do questionário |
| Desvio de alocação | `allocation.Drift` | Distância entre a carteira e a alocação alvo do perfil, por classe. Na rota o nome é "sugestão de alocação". No código o nome `Suggestion` fica só para a sugestão de ação do contexto `agents` |

## Aggregates

### Connection

Raiz: `Connection`. Guarda o investidor, o provedor, a referência do item e a instituição.

- `connection.Open(id, investor, provider, itemReference, institutionName, now)` cria e registra `InstitutionConnected`.
- `MarkSynchronized(at)` avança a data da última sincronização e nunca recua.
- `BelongsTo(investor) bool`.
- Invariantes: referência do item não vazia. Um item pertence a uma conexão só (índice único em `provider, item_reference`).

### Holding

Raiz: `Holding`. Guarda a identidade da posição (conexão, referência no provedor), o nome, a classe (`Kind`), a moeda, a situação e a **última** foto. O histórico de fotos e os movimentos ficam fora da memória do aggregate: o repositório grava o que o aggregate registrou, e a leitura do histórico é o port `holding.History`.

- `holding.Open(id, investor, connection, reference, name, kind, currency)`.
- `Record(snapshot PositionSnapshot)`: recusa moeda diferente da posição, ignora foto mais antiga do que a última, substitui a foto do mesmo dia e registra `PositionRecorded`. Uma foto por posição por dia.
- `Register(movement Movement)`: recusa moeda diferente e valor zero. O repositório ignora o movimento que já existe (`holding_id, reference`). Registra `MovementRegistered`.
- `Withdraw()` é chamado pela sincronização quando a instituição informa resgate total. A foto final vale zero.
- `Kind` é vocabulário do domínio: `fixed_income`, `mutual_fund`, `equity`, `etf`, `pension`, `structured_note`, `other`.
- `MovementKind`: `contribution`, `withdrawal`, `income`, `tax`, `transfer_in`, `transfer_out`. Cada tipo sabe o seu efeito no fluxo (`FlowSign()`): aporte e transferência de entrada somam, resgate, rendimento pago e transferência de saída subtraem, imposto é zero. Imposto não é fluxo: ele é custo e reduz o retorno.

`PositionSnapshot` é value object: `asOf` (data), `gross`, `net`, `taxes`. O valor que entra no retorno é o **líquido** (`balance` da Pluggy), porque a régua é o retorno líquido de IR e IOF.

### FeeAssessment

Raiz: `fee.Assessment`, uma por investidor e semestre (`fee.Semester`, de janeiro a junho e de julho a dezembro).

- `fee.Assess(id, investor, semester, input, schedule, policy)` calcula e registra `PerformanceFeeAssessed`.
- `fee.Schedule` é value object: percentual do índice (recusa abaixo de 100%, art. 28, § 1º, II) e alíquota sobre o excedente. O padrão é 100% do CDI e 20% do que excede.
- `fee.HighWaterMark`: o nível do índice da carteira na última apuração com taxa, e a data. Sem excedente, a linha d'água não muda e o próximo semestre parte dela (art. 28, §§ 2º e 3º).
- `fee.ChargingPolicy` decide o valor devido. A única implementação é `ChargingDisabled`: valor devido zero, sempre. A apuração guarda o valor calculado, o devido e a política.
- Invariantes: semestre fechado (não se apura o semestre em curso), uma apuração por semestre.

### InvestorProfile

Raiz: `profile.InvestorProfile`, um por investidor. Nasce das respostas do questionário (objetivo, situação financeira e conhecimento, Res. CVM 30, art. 3º) e tem validade: perfil com mais de 24 meses não serve para sugestão. Registra `InvestorProfileAssessed`.

`allocation.Drift` não é aggregate: é o resultado de um cálculo do domínio sobre o perfil e a carteira. Ele fala de **classe de ativo**, nunca de um ativo, e não traz previsão de retorno.

## Eventos de domínio

Todos são imutáveis, no passado, registrados só pela raiz. O caso de uso os publica pelo port `events.Dispatcher` depois de salvar. Nas fatias 1 a 5 o `Dispatcher` grava os eventos no log estruturado, com um mapper por evento em `adapter/eventlog`. A fatia 6 troca esse adapter pelo outbox transacional, porque os agentes são o primeiro consumidor de verdade.

| Evento | Raiz | Quando |
|---|---|---|
| `InstitutionConnected` | `Connection` | O investidor conectou uma instituição |
| `PositionRecorded` | `Holding` | Uma foto nova entrou |
| `MovementRegistered` | `Holding` | Um movimento novo entrou |
| `PerformanceFeeAssessed` | `fee.Assessment` | A taxa de um semestre foi calculada |
| `InvestorProfileAssessed` | `InvestorProfile` | O questionário foi respondido |

## O cálculo

### Retorno ponderado pelo tempo

A carteira é a soma das posições em reais. Para cada data com foto, o valor da carteira é a soma da última foto de cada posição até aquela data.

```
fluxo do subperíodo  F = aportes - resgates - rendimentos pagos (+/- transferências)
retorno do subperíodo  r = (V_fim - F) / V_início - 1
retorno do período  R = produto de (1 + r) - 1
ganho em reais  G = V_fim - V_início - soma dos F
```

Três regras evitam ganho ou perda falsos:

- **Posição que aparece** depois do início do acompanhamento entra como aporte, pelo valor da primeira foto. Os movimentos anteriores a essa foto não contam.
- **Posição resgatada por inteiro** sem movimento de resgate no intervalo sai como resgate, pelo valor da foto anterior.
- **Subperíodo com valor inicial zero** não tem retorno e é pulado.

### Contra o CDI

O índice é o CDI diário do Banco Central (SGS, série 12), guardado em tabela. O fator entre duas datas é o produto de `1 + taxa/100` dos dias publicados no intervalo.

Para comparar em reais, simula-se a mesma carteira rendendo CDI, com os mesmos fluxos: `B_fim = B_início x fator + F`, subperíodo a subperíodo. O excedente é `V_fim - B_fim`.

### Taxa, no molde do art. 28

O índice da carteira começa em 1 no primeiro dia acompanhado e cresce pelo retorno ponderado pelo tempo. É a "cota" da carteira.

```
linha d'água atualizada = índice da linha d'água x fator do CDI desde a data dela x percentual do índice
excedente em reais = V_fim x (1 - linha d'água atualizada / índice no fim do semestre)
taxa calculada = alíquota x excedente, arredondada para baixo, e zero se o excedente não é positivo
```

- Apuração semestral (art. 28, § 1º, III).
- O valor é líquido de impostos, e nada é cobrado antes de deduzir despesas (§ 1º, IV).
- Com taxa calculada maior que zero, a linha d'água sobe para o índice do fim do semestre. Ela sobe mesmo com a cobrança desligada, para a simulação ser a mesma conta que valeria ligada.

## As duas chaves

| Variável | Padrão | Desligada | Ligada |
|---|---|---|---|
| `PERFORMANCE_FEE_CHARGING` | `off` | A apuração é calculada e guardada com valor devido zero | **Não liga por variável.** `on` faz o processo recusar a subida, com a mensagem de que a cobrança depende de decisão do Luigi e de parecer jurídico. Ligar é uma mudança de código: uma segunda `ChargingPolicy` e um adapter de cobrança, que não existem |
| `ALLOCATION_SUGGESTION` | `off` | As rotas de perfil e de sugestão respondem 404 `feature_disabled`. Nenhum agente de natureza `investment_advice` é registrado, e o domínio recusa criar sugestão dessa natureza | As rotas respondem e os agentes de consultoria passam a sugerir. Só o operador liga, e o README avisa que abrir para outra pessoa depende do parecer (Res. CVM 19) |

## API

Todas as rotas exigem o mesmo `Authorization` das atuais. Dinheiro em centavos, retorno em texto decimal (`"0.01234567"` é 1,234567%).

| Método | Rota | Ação | Fatia |
|---|---|---|---|
| POST, GET | `/v1/portfolio/connections` | Conectar uma instituição (`item_id` da Pluggy), listar | 1 |
| POST | `/v1/portfolio/connections/{id}/synchronizations` | Sincronizar agora | 1 |
| GET | `/v1/portfolio/holdings` | Carteira consolidada: posições, total por instituição e por classe | 1 |
| GET | `/v1/portfolio/performance?from=&to=` | Retorno, ganho, CDI e excedente | 3 |
| POST, GET | `/v1/portfolio/fee-assessments` | Apurar um semestre fechado, listar | 4 |
| PUT, GET | `/v1/portfolio/investor-profile` | Responder o questionário, ler o perfil | 5 |
| GET | `/v1/portfolio/allocation-suggestion` | Sugestão por classe de ativo | 5 |
| GET | `/v1/suggestions?status=` | As sugestões do usuário, com o agente, o porquê e o evento de origem | 7 |
| POST | `/v1/suggestions/{id}/acceptance` | Aceitar | 7 |
| POST | `/v1/suggestions/{id}/refusal` | Recusar | 7 |

## Banco

Migrations numeradas em `src/internal/postgres/migrations/`, só acrescentando tabela. Nada muda nas tabelas do `ledger`.

```mermaid
erDiagram
  portfolio_connections ||--o{ portfolio_holdings : tem
  portfolio_holdings ||--o{ portfolio_position_snapshots : "uma por dia"
  portfolio_holdings ||--o{ portfolio_movements : tem
  portfolio_connections { uuid id PK
    uuid investor_id
    text provider
    text item_reference
    text institution_name
    timestamptz last_synchronized_at }
  portfolio_holdings { uuid id PK
    uuid connection_id FK
    uuid investor_id
    text reference
    text kind
    text currency
    text status }
  portfolio_position_snapshots { uuid holding_id FK
    date as_of
    bigint gross_amount
    bigint net_amount
    bigint taxes_amount }
  portfolio_movements { uuid id PK
    uuid holding_id FK
    text reference
    text kind
    bigint amount
    timestamptz occurred_at }
  benchmark_rates { text benchmark
    date day
    numeric daily_rate }
  portfolio_fee_assessments { uuid id PK
    uuid investor_id
    text semester
    bigint calculated_amount
    bigint due_amount
    text charging }
  portfolio_investor_profiles { uuid investor_id PK
    text risk_profile
    timestamptz assessed_at }
  outbox_events { uuid id PK
    text name
    int version
    jsonb payload
    timestamptz occurred_at }
  agent_suggestions { uuid id PK
    uuid recipient_id
    text agent
    text nature
    text action
    uuid origin_event_id
    text origin_event_name
    text status
    timestamptz expires_at
    timestamptz answered_at }
  outbox_events ||--o{ agent_suggestions : origina
```

As tabelas do River (`river_job` e as outras) entram pela migration do próprio River, na fatia 6.

## Fatias

Uma PR por fatia. Como nada é mergeado nesta rodada e cada fatia usa o código da anterior, as PRs são empilhadas: a base de cada uma é o branch da fatia anterior, e a ordem de merge é a da tabela.

| # | Fatia | Entrega | Branch |
|---|---|---|---|
| 1 | Carteira consolidada | Domínio de `Connection` e `Holding`, port `institution.Provider`, provedor falso, repositórios, migration, casos de uso de conectar, sincronizar e consultar, rotas | `feat/portfolio-holdings` |
| 2 | Investimentos pela Pluggy | `pluggy` implementa `institution.Provider`: `/items/{id}`, `/v2/investments`, `/v2/investments/{id}/transactions`. Teste contra a sandbox | `feat/portfolio-pluggy` |
| 3 | Retorno contra o CDI | Port `Benchmark`, adapter do Banco Central com tabela, cálculo do retorno ponderado pelo tempo, rota de performance | `feat/portfolio-performance` |
| 4 | Taxa calculada e desligada | `fee.Assessment`, linha d'água, `ChargingDisabled`, chave `PERFORMANCE_FEE_CHARGING`, rotas | `feat/portfolio-fee` |
| 5 | Perfil e sugestão, desligados | `InvestorProfile`, `allocation.Drift`, chave `ALLOCATION_SUGGESTION`, rotas | `feat/portfolio-allocation` |
| 6 | Outbox no `src/` | Evento gravado na mesma transação do aggregate, envelope com payload versionado (um mapper por evento), entrega pelo River com um job por evento e assinante, worker dentro da API. O único assinante ainda é o de log | `feat/event-outbox` |
| 7 | Agentes e sugestões de organização | Contexto `agents`: aggregate `Suggestion`, cadastro de agentes, port `Reasoning` com a implementação por regra, assinante da fila, expiração, rotas. Primeiro agente: relato de retorno abaixo do CDI | `feat/agent-suggestions` |
| 8 | Agente de alocação, desligado | Agente de natureza `investment_advice` que lê o desvio de alocação, registrado só com `ALLOCATION_SUGGESTION` ligada. Teste nos dois estados da chave | `feat/agent-allocation` |
| 9 | Texto da sugestão por modelo, desligado | Adapter do OpenRouter atrás de um port do `agents`, ligado só com `AGENT_REASONING=llm`. A regra continua decidindo, o modelo só redige, e a guarda do domínio devolve o texto da regra quando o modelo falha ou foge do limite | `feat/agent-llm` |

Cada fatia fecha com `make check` verde (testes com `-race`, com e sem `devauth`, gofmt, vet e govulncheck) e com o `TestContract` intacto: as rotas novas não mudam nenhuma resposta gravada.

## Time de agentes

Pedido do Luigi de 11/12/2026: os eventos da fila acionam agentes, e cada agente sugere uma ação ao usuário, que aceita ou recusa.

### De onde vem o desenho

O desenho segue a Central dos agentes do MktLab, que o Luigi mapeou em 04/12/2026 (`~/OpenBot/Shared/time/dominio-central-dos-agentes.md`, com a construção em `~/vault/anexos/v4-backoffice-agent-boss/central-dos-agentes/`). O que vem de lá:

| Na Central do MktLab | Aqui |
|---|---|
| O evento do serviço dono abre o pedido | O evento do outbox aciona o agente |
| `DecisionRequest`: pedido de sim ou não, com identidade e estados | `Suggestion`: sugestão de ação, com identidade e estados |
| `Opinion`: recomendação, porquê e pontos conferidos | `Rationale`: o porquê e os pontos conferidos, dentro da sugestão |
| Processo é cadastro: agente novo não muda o domínio | `Agent` é cadastro: chave, evento a que reage, natureza e validade da sugestão |
| `OpinionAuthor` atrás de um port, com regra antes de modelo | `Reasoning` atrás de um port, com regra antes de modelo |
| O agente nunca assina: quem decide é uma pessoa | Só o destinatário aceita ou recusa |
| Um pedido por processo e por assunto | Uma sugestão por agente e por evento de origem |
| Parecer que falha: a mensagem é tentada de novo e depois vai para a fila morta | O job do River tenta de novo e depois fica `discarded` |
| Proposta vence e some | Sugestão sem resposta expira |

O que muda: lá a decisão aplica um efeito no serviço dono, com o token da pessoa. Aqui a sugestão aceita não executa nada, porque o limite da OS proíbe ordem e movimentação. E lá o pedido só vai para a fila com parecer, em dois passos. Aqui o agente só cria a sugestão quando tem o que sugerir, então não existe o estado "em preparo".

### Onde o código mora

```
src/internal/outbox/        envelope, gravação na transação, entrega pelo River, assinantes
src/internal/agents/
  domain/
    suggestion/   aggregate Suggestion + Repository + eventos
    agent/        cadastro Agent, port Reasoning, Nature, AdvicePolicy
  application/    um pacote por caso de uso: suggestaction, acceptsuggestion, declinesuggestion, expiresuggestions, listsuggestions
  reasoning/
    rules/        uma regra por agente, determinística
  adapter/
    persistence/  repositório em Postgres
    subscriber/   assinante do outbox: traduz o envelope para o fato que o agente entende
    portfolio/    leitura do `portfolio` (retorno, desvio) atrás de um port do `agents`
```

O `agents` não importa nenhum tipo do `portfolio`. O evento chega como envelope (nome, versão, payload JSON) e é traduzido na fronteira. O que o agente precisa ler além do evento (o retorno do período, o desvio de alocação) entra por um port do `agents`, e o adapter chama o caso de uso do `portfolio`.

### Linguagem

| Termo | No código | O que é |
|---|---|---|
| Agente | `agent.Agent` | O cadastro: a chave, o evento a que reage, a natureza do que sugere e a validade da sugestão |
| Raciocínio | `agent.Reasoning` | O port que recebe o fato e devolve uma proposta de ação, ou nada |
| Fato | `agent.Fact` | O evento que acionou o agente, já traduzido: id, nome, quando, de quem e os dados |
| Sugestão | `suggestion.Suggestion` | Uma ação sugerida a um usuário, esperando a resposta dele |
| Ação | `suggestion.Action` | O que o usuário é convidado a fazer, de uma lista fechada |
| Porquê | `suggestion.Rationale` | O texto que o usuário lê e os pontos que o agente conferiu |
| Origem | `suggestion.Origin` | O evento que originou a sugestão: id, nome e data |
| Natureza | `agent.Nature` | `organization` ou `investment_advice` |
| Resposta | `suggestion.Answer` | Aceita ou recusada, por quem e quando |

### Aggregate Suggestion

Raiz: `Suggestion`. Guarda o destinatário, o agente, a origem, a ação, o porquê, a natureza, a validade e a resposta.

- `suggestion.Suggest(id, recipient, agent, origin, action, rationale, policy, now)` cria no estado `suggested` e registra `ActionSuggested`. A validade vem do cadastro do agente.
- `Accept(by, now)` e `Decline(by, now)` gravam a resposta e registram `SuggestionAccepted` ou `SuggestionDeclined`.
- `Expire(now)` registra `SuggestionExpired`.
- Estados: `suggested` → `accepted`, `declined` ou `expired`. Os três finais não mudam mais. Cada estado é um tipo que sabe as transições que aceita, sem `switch` por status.
- Invariantes:
  - uma sugestão por agente e por evento de origem (índice único em `agent, origin_event_id`): evento entregue duas vezes não cria duas sugestões;
  - uma sugestão aberta por agente e por destinatário para a mesma ação: o agente não repete o que ainda espera resposta;
  - só o destinatário responde, uma vez, e só enquanto a sugestão está `suggested` e dentro da validade;
  - o agente nunca responde nem expira por conta própria: a expiração é do relógio;
  - sugestão de natureza `investment_advice` só nasce quando a `AdvicePolicy` permite. O padrão é `AdviceDisabled`, que recusa sempre. `AdviceToOperator` só é montada com `ALLOCATION_SUGGESTION` ligada, para uso do próprio operador;
  - a ação vem de uma lista fechada e nenhuma ação da lista é ordem, movimentação de dinheiro ou promessa de retorno. O porquê de um agente de organização não cita ativo para comprar ou vender.

| Evento | Raiz | Quando |
|---|---|---|
| `ActionSuggested` | `Suggestion` | O agente sugeriu uma ação |
| `SuggestionAccepted` | `Suggestion` | O usuário aceitou |
| `SuggestionDeclined` | `Suggestion` | O usuário recusou |
| `SuggestionExpired` | `Suggestion` | A validade passou sem resposta |

### O limite regulatório

Sugerir o que comprar, vender ou como alocar é consultoria de valores mobiliários (Res. CVM 19). A natureza do agente decide de que lado ele fica:

| Natureza | Exemplos | Estado |
|---|---|---|
| `organization` | Conectar uma conta, categorizar, reconciliar, alerta de orçamento, relato de retorno abaixo do CDI | Ligada. Diz o que aconteceu e convida a olhar. Nunca diz o que comprar |
| `investment_advice` | Rebalancear por classe, reduzir ou aumentar exposição | Atrás de `ALLOCATION_SUGGESTION`, desligada |

São duas travas para a consultoria. Com a chave desligada, o agente não entra na escala e nem consulta o desvio. E o domínio recusa criar a sugestão, com a `AdviceDisabled`. A chave escolhe as duas coisas juntas.

O relato de retorno abaixo do CDI é organização enquanto for um relato: "nos últimos 30 dias a carteira rendeu X e o CDI rendeu Y", com a ação de abrir o relatório. Ele não aponta a posição a trocar.

### Catálogo de agentes

| Agente | Reage a | Sugere | Natureza | Fatia |
|---|---|---|---|---|
| `benchmark-watcher` | `PositionRecorded` | Abrir o relato de retorno, quando a carteira ficou abaixo do CDI na janela | `organization` | 7 |
| `allocation-reviewer` | `PositionRecorded`, `InvestorProfileAssessed` | Rever a alocação por classe, quando o desvio passa do limite | `investment_advice` | 8, desligado |
| `connection-keeper` | Evento de conexão vencida ou sem sincronizar | Reconectar ou sincronizar a instituição | `organization` | Depois: precisa de agendador |
| `categorizer`, `reconciler`, `budget-watcher` | Eventos do `ledger` | Categorizar, reconciliar, olhar o orçamento | `organization` | Depois: o `ledger` não publica eventos |

### A fila

A fatia 6 traz para o `src/` o desenho que o `deprecated/` já provou (`deprecated/docs/superpowers/specs/2026-11-04-outbox-design.md`):

- o evento é gravado na mesma transação do aggregate, e o caso de uso é o dono da transação;
- envelope com nome, versão e payload JSON, um mapper por evento. O consumidor não importa tipo do produtor;
- o River entrega, com um job por evento e por assinante: cada assinante tem a sua repetição e o seu descarte;
- o worker roda dentro da API, sem `LISTEN/NOTIFY`.

O assinante dos agentes é fino: traduz o envelope para `agent.Fact`, pergunta ao `Reasoning` do agente e, havendo proposta, chama o caso de uso `suggestaction`. A expiração é um job periódico do River que chama `expiresuggestions`. A listagem também não mostra como aberta a sugestão vencida.

### O modelo de linguagem

O pedido de 12/12/2026 trocou a Anthropic pelo OpenRouter, que fala o formato da OpenAI. A fatia 9 entrega o adapter, **desligado por padrão**: o raciocínio continua por regra.

```mermaid
flowchart LR
  F[Fact] --> R[Regra do agente<br/>decide se sugere, a ação e os pontos conferidos]
  R -->|há proposta, natureza organization| W[Wording<br/>port do agents]
  W --> O[OpenRouter]
  O --> G{Guarda do domínio}
  G -->|passou| T[Texto do modelo]
  G -->|falhou, demorou ou estourou o limite| X[Texto da regra]
```

- **A regra decide, o modelo redige.** `agent.Wording` é o port. O decorador de `Reasoning` chama a regra e, havendo proposta de natureza `organization`, pede a redação. Proposta de consultoria nunca vai ao modelo.
- **Guarda no domínio.** O texto do modelo só entra se: não estiver vazio, couber no tamanho, não usar vocabulário de recomendação (comprar, vender, investir, resgatar, aplicar, recomendar e as suas flexões) e todo número citado for um dos pontos conferidos. Fora disso, vale o texto da regra, e a sugestão nasce do mesmo jeito.
- **O que sai.** Só os pontos conferidos (percentuais e datas). Nenhum id, nome, instituição ou valor em reais.
- **Custo**, pela regra do Luigi de 11/12/2026: modelo padrão `google/gemma-4-31b-it:free`, reserva `mistralai/mistral-nemo`, 300 tokens por resposta e 20 chamadas por subida da API.

| Variável | Padrão | Efeito |
|---|---|---|
| `AGENT_REASONING` | `rules` | `llm` liga a redação pelo modelo e exige `OPENROUTER_API_KEY`. Outro valor faz a API recusar a subida |
| `OPENROUTER_API_KEY` | vazio | Só lida do ambiente. Nunca em arquivo versionado nem em log |
| `OPENROUTER_MODEL` | `google/gemma-4-31b-it:free` | O modelo |
| `OPENROUTER_FALLBACK_MODEL` | `mistralai/mistral-nemo` | Usado quando o padrão falha |
| `OPENROUTER_CALL_LIMIT` | `20` | Chamadas por subida da API |
| `OPENROUTER_BASE_URL` | `https://openrouter.ai/api/v1` | Trocado nos testes, que não chamam a rede |

## Fora deste plano

- **Tela.** O MVP é a API. Não há front neste repo.
- **Widget da Pluggy e connect token.** A rota de conexão recebe o `item_id` que o widget devolve. Gerar o connect token entra junto com o front.
- **Sincronização agendada e webhook.** A sincronização é pedida pela rota. Sem agendador, o retorno só tem a resolução das sincronizações que o usuário pediu.
- **Quantidade de cotas e preço.** O retorno usa só o valor da posição.
- **Câmbio.** Posição em outra moeda é guardada e listada, e fica fora do retorno e da taxa. A resposta diz quantas ficaram de fora.
- **Acompanhamento da bolsa.** Contexto futuro, sem código agora: um bounded context de dados de mercado (`marketdata`: cotação, índice, provento, fato relevante) que publica os seus eventos na mesma fila. Os agentes reagem a eles como reagem aos do `portfolio`, e nenhum tipo de lá entra no `agents`: o evento chega pelo envelope. Agente que cruza cotação com carteira para dizer o que fazer com um ativo é consultoria e nasce atrás da chave.
- **Agentes que dependem do `ledger`.** Categorizar, reconciliar e alerta de orçamento precisam de eventos que o `ledger` do `src/` não publica e de orçamento, que não existe. Eles estão no catálogo da seção "Time de agentes" e entram quando o `ledger` publicar no outbox.
- **Execução da ação aceita.** Aceitar grava a resposta. A ação é sempre algo que o próprio usuário faz no app (abrir o relato, conectar uma conta). Nenhum agente executa nada em nome dele.

## Perguntas abertas

Cada uma tem a recomendação que as fatias seguem. Todas são reversíveis.

1. **O contexto novo em camadas dentro de um `src/` plano.** O README do `src/` diz que ele não segue DDD de propósito, e a OS pede DDD. Recomendação seguida: só o `portfolio` nasce em camadas, e o `ledger` fica como está.
2. **Alíquota da taxa.** Ninguém decidiu o número. Recomendação seguida: 20% do que excede 100% do CDI, que é o padrão de fundo. É um valor de `fee.Schedule`, fácil de trocar.
3. **O usuário vê a taxa simulada?** Recomendação seguida: a rota existe e a resposta diz `charging: "disabled"` e valor devido zero. Se o parecer achar que mostrar a simulação ao varejo já é oferta, a rota passa para trás de uma chave.
4. **A linha d'água anda com a cobrança desligada?** Recomendação seguida: anda, para a simulação valer como histórico. No dia em que a cobrança ligar, cabe decidir se a linha d'água recomeça.
5. **Conexão por `item_id` solto.** Quem souber o `item_id` de outra pessoa poderia conectá-lo. O id é um UUID que só o widget devolve, e o índice único impede duas conexões no mesmo item. Com o front, a conexão deve passar a exigir o connect token emitido para o usuário.
6. **Consentimento para usar o dado na cobrança.** A Res. Conjunta 1/2020 pede finalidade determinada. O MVP não cobra, então não pede esse consentimento. Entra na lista do parecer.
7. **Perfil com 24 meses de validade.** A Res. CVM 30 pede perfil atualizado, sem que este plano tenha conferido o prazo no texto. O número é um parâmetro do domínio.
8. **Sugestão aceita não executa nada.** Na Central do MktLab a decisão aplica um efeito. Aqui a recomendação seguida é parar na resposta gravada, porque o limite da OS proíbe ordem e movimentação. Ações internas e sem dinheiro (sincronizar uma conexão) podem passar a rodar no aceite depois.
9. **Validade da sugestão.** Recomendação seguida: 7 dias, como valor do cadastro de cada agente.
10. **Janela e gatilho do relato abaixo do CDI.** Recomendação seguida: 30 dias corridos, qualquer retorno abaixo do CDI do período, e no máximo uma sugestão aberta por vez. Sem margem, a sugestão pode aparecer por diferença de centavos. O número é do cadastro do agente.
11. **Relato de retorno abaixo do CDI é mesmo organização?** O pedido diz que sim. A recomendação seguida é manter o texto como relato, sem citar posição. Vale entrar na lista do parecer jurídico.
12. **River no `src/`.** O `src/` nasceu com poucas dependências, e o River traz as tabelas e o worker dele. Recomendação seguida: usar o River, que o pedido cita e que o `deprecated/` já usa.
13. **O que o modelo pode fazer.** Recomendação seguida: o modelo só redige o texto de uma sugestão que a regra já decidiu, e só de agente de organização. Deixar o modelo decidir se sugere, ou redigir consultoria, fica para uma decisão do Luigi.
14. **Dado que sai para o OpenRouter.** Recomendação seguida: só os pontos conferidos da sugestão (percentuais e datas). Nenhum id, nome, instituição ou valor em reais. O modelo gratuito pode guardar o que recebe.
15. **Limite de 20 chamadas.** A regra de custo fala em 20 chamadas por execução. Recomendação seguida: 20 por subida da API, configurável. Passou disso, vale o texto da regra.
