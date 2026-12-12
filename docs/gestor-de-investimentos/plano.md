# Gestor de investimentos: plano e modelagem do MVP

Etapa 2 da OS "OpenFinance vira gestor de investimentos", de 11/12/2026. Este documento define o bounded context novo, os aggregates, os eventos e as fatias de código. As decisões de produto vêm da OS e do benchmark do PM, e não são rediscutidas aqui.

## O que o MVP entrega

1. Consolida os investimentos de várias instituições, lidos pelo Open Finance (Pluggy).
2. Mede o retorno da carteira contra o CDI. A Pluggy não entrega rentabilidade nem série histórica: o app guarda uma foto de cada posição a cada sincronização e calcula o retorno sozinho.
3. Calcula a taxa sobre o ganho no molde da Res. CVM 175, Anexo I, art. 28, e nunca cobra. A chave da cobrança nasce desligada.
4. Deixa prontos o perfil do investidor e a sugestão de alocação, atrás de uma chave desligada.

Fica fora, por decisão do Luigi: ordem de compra ou venda, movimentação de dinheiro, promessa de retorno e cobrança real. Nenhuma fatia cria código para isso.

```mermaid
flowchart LR
  P[Pluggy<br/>posição e movimentação] -->|sincronização| H[Holding<br/>foto da posição + movimentos]
  H --> R[Retorno ponderado<br/>pelo tempo]
  C[CDI<br/>Banco Central, série 12] --> R
  R --> F[Taxa calculada<br/>chave desligada]
  H --> S[Sugestão de alocação<br/>chave desligada]
  I[Perfil do investidor] --> S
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
    allocation/    sugestão de alocação por classe de ativo
  application/     um pacote por caso de uso
  adapter/
    persistence/   repositórios em Postgres
    eventlog/      Dispatcher que registra os eventos, um mapper por evento
    centralbank/   CDI pela API do Banco Central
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
| Sugestão de alocação | `allocation.Suggestion` | Distância entre a carteira e a alocação alvo do perfil, por classe |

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

`allocation.Suggestion` não é aggregate: é o resultado de um cálculo do domínio sobre o perfil e a carteira. Ela fala de **classe de ativo**, nunca de um ativo, e não traz previsão de retorno.

## Eventos de domínio

Todos são imutáveis, no passado, registrados só pela raiz. O caso de uso os publica pelo port `events.Dispatcher` depois de salvar. No MVP o `Dispatcher` grava os eventos no log estruturado, com um mapper por evento em `adapter/eventlog`. Não há outbox no `src/`: quando houver um consumidor de verdade, troca-se o adapter.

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
| `ALLOCATION_SUGGESTION` | `off` | As rotas de perfil e de sugestão respondem 404 `feature_disabled` | As rotas respondem. Só o operador liga, e o README avisa que abrir para outra pessoa depende do parecer (Res. CVM 19) |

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
```

## Fatias

Uma PR por fatia. Como nada é mergeado nesta rodada e cada fatia usa o código da anterior, as PRs são empilhadas: a base de cada uma é o branch da fatia anterior, e a ordem de merge é a da tabela.

| # | Fatia | Entrega | Branch |
|---|---|---|---|
| 1 | Carteira consolidada | Domínio de `Connection` e `Holding`, port `institution.Provider`, provedor falso, repositórios, migration, casos de uso de conectar, sincronizar e consultar, rotas | `feat/portfolio-holdings` |
| 2 | Investimentos pela Pluggy | `pluggy` implementa `institution.Provider`: `/items/{id}`, `/v2/investments`, `/v2/investments/{id}/transactions`. Teste contra a sandbox | `feat/portfolio-pluggy` |
| 3 | Retorno contra o CDI | Port `Benchmark`, adapter do Banco Central com tabela, cálculo do retorno ponderado pelo tempo, rota de performance | `feat/portfolio-performance` |
| 4 | Taxa calculada e desligada | `fee.Assessment`, linha d'água, `ChargingDisabled`, chave `PERFORMANCE_FEE_CHARGING`, rotas | `feat/portfolio-fee` |
| 5 | Perfil e sugestão, desligados | `InvestorProfile`, `allocation.Suggestion`, chave `ALLOCATION_SUGGESTION`, rotas | `feat/portfolio-allocation` |

Cada fatia fecha com `make check` verde (testes com `-race`, com e sem `devauth`, gofmt, vet e govulncheck) e com o `TestContract` intacto: as rotas novas não mudam nenhuma resposta gravada.

## Fora deste plano

- **Tela.** O MVP é a API. Não há front neste repo.
- **Widget da Pluggy e connect token.** A rota de conexão recebe o `item_id` que o widget devolve. Gerar o connect token entra junto com o front.
- **Sincronização agendada e webhook.** A sincronização é pedida pela rota. Sem agendador, o retorno só tem a resolução das sincronizações que o usuário pediu.
- **Quantidade de cotas e preço.** O retorno usa só o valor da posição.
- **Câmbio.** Posição em outra moeda é guardada e listada, e fica fora do retorno e da taxa. A resposta diz quantas ficaram de fora.
- **Time de agentes e acompanhamento da bolsa.** A OS registrou esse pedido às 22h10 de 11/12, depois de aberta esta etapa. Ele não está neste plano. Os eventos de domínio acima são o ponto de costura: um agente que sugere ação reage a `PositionRecorded` ou a um retorno abaixo do CDI. Vale notar que o outbox com River só existe no `deprecated/`. O `src/` não tem fila.

## Perguntas abertas

Cada uma tem a recomendação que as fatias seguem. Todas são reversíveis.

1. **O contexto novo em camadas dentro de um `src/` plano.** O README do `src/` diz que ele não segue DDD de propósito, e a OS pede DDD. Recomendação seguida: só o `portfolio` nasce em camadas, e o `ledger` fica como está.
2. **Alíquota da taxa.** Ninguém decidiu o número. Recomendação seguida: 20% do que excede 100% do CDI, que é o padrão de fundo. É um valor de `fee.Schedule`, fácil de trocar.
3. **O usuário vê a taxa simulada?** Recomendação seguida: a rota existe e a resposta diz `charging: "disabled"` e valor devido zero. Se o parecer achar que mostrar a simulação ao varejo já é oferta, a rota passa para trás de uma chave.
4. **A linha d'água anda com a cobrança desligada?** Recomendação seguida: anda, para a simulação valer como histórico. No dia em que a cobrança ligar, cabe decidir se a linha d'água recomeça.
5. **Conexão por `item_id` solto.** Quem souber o `item_id` de outra pessoa poderia conectá-lo. O id é um UUID que só o widget devolve, e o índice único impede duas conexões no mesmo item. Com o front, a conexão deve passar a exigir o connect token emitido para o usuário.
6. **Consentimento para usar o dado na cobrança.** A Res. Conjunta 1/2020 pede finalidade determinada. O MVP não cobra, então não pede esse consentimento. Entra na lista do parecer.
7. **Perfil com 24 meses de validade.** A Res. CVM 30 pede perfil atualizado, sem que este plano tenha conferido o prazo no texto. O número é um parâmetro do domínio.
