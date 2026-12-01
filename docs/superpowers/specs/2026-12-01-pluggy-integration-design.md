# Open Finance Integration + ACL da Pluggy (PR4): Design Spec

**Data:** 2026-12-01
**Status:** Proposta. Aguarda as decisões da §12 antes da primeira fatia.
**Linguagem-alvo:** Go 1.26+
**Projeto:** Gestor de gastos com Open Finance. Troca do provider mock pela Pluggy real e nascimento do bounded context Open Finance Integration.

> Spec formal para implementação, no mesmo regime dos anteriores: ajuste pontual durante a implementação entra com nota no histórico; mudança de escopo pede spec novo. O PR4 sai em fatias (§10), cada uma com o esqueleto montado e os trechos `// TODO LUIGI:` para o autor implementar.

---

## Sumário

1. [Pergunta e recomendação](#1-pergunta-e-recomendação)
2. [O que já existe, o que falta, o que a pesquisa diz diferente](#2-o-que-já-existe-o-que-falta-o-que-a-pesquisa-diz-diferente)
3. [Mapa de contextos](#3-mapa-de-contextos)
4. [Decisões e alternativas rejeitadas](#4-decisões-e-alternativas-rejeitadas)
5. [Layout de pacotes](#5-layout-de-pacotes)
6. [Modelagem](#6-modelagem)
7. [Fluxos](#7-fluxos)
8. [Eventos](#8-eventos)
9. [A ACL: regras de tradução](#9-a-acl-regras-de-tradução)
10. [Fatiamento em PRs](#10-fatiamento-em-prs)
11. [Fatia 1 em detalhe: o que o Engenheiro monta e o que é TODO LUIGI](#11-fatia-1-em-detalhe)
12. [Perguntas para o autor](#12-perguntas-para-o-autor)
13. [Fora do PR4 (vira backlog)](#13-fora-do-pr4)
14. [Estratégia de testes](#14-estratégia-de-testes)
15. [Histórico](#15-histórico)

---

## 1. Pergunta e recomendação

**Pergunta:** como a Pluggy entra no sistema sem que o vocabulário dela (Item, Connector, `DEBIT/CREDIT`, decimal em JSON, cursor) passe da borda, e como o novo bounded context Open Finance Integration conversa com o Financial Tracking?

**Recomendação:** o Open Finance Integration nasce dono da **conexão bancária** (consentimento, Item, saúde da conexão). As transações e o saldo continuam entrando pelo Financial Tracking, pela porta `openfinance.Provider` que já existe, agora implementada por um adapter da Pluggy. O transporte HTTP da Pluggy fica num cliente técnico em `internal/platform/pluggy`, usado pelos adapters dos dois contextos, e cada contexto tem o seu tradutor. Os dois contextos se falam por um fato: `openfinance.connection.synced`. O Financial Tracking reage a ele e importa.

```mermaid
flowchart LR
  subgraph EXT[Pluggy]
    API[(API REST)]
    WH[Webhooks]
  end
  subgraph PLAT[platform/pluggy  NOVO]
    CLI[Cliente HTTP<br/>auth, apiKey, cursor, erros]
  end
  subgraph OFI[Open Finance Integration  NOVO]
    GW[adapter pluggygateway]:::novo --> CONN[BankConnection]:::novo
  end
  subgraph FT[Financial Tracking  existe]
    PP[adapter pluggyprovider]:::novo --> PORT[porta openfinance.Provider]
    PORT --> IMP[ImportFromProvider]
    SUB[assinante connection.synced]:::novo --> SYNC[SyncConnection]:::novo
    SYNC --> IMP
  end
  API --> CLI
  CLI --> GW
  CLI --> PP
  WH --> OFI
  CONN -- "fato: connection.synced (outbox)" --> SUB
  classDef novo fill:#fde68a,stroke:#b45309
```

O que já está escrito no projeto sustenta a escolha: a porta de FT foi desenhada para "trocar é uma linha no composition root" (`mock_provider.go`, comentário do package) e o spec v1 prometeu que "adicionar `PluggyAdapter` no PR4 é só registrar no `main.go`" (spec v1, §1, garantia 2). O README descreve o Open Finance Integration como "Consent, Item, conexões bancárias". Esta spec cumpre as duas coisas.

## 2. O que já existe, o que falta, o que a pesquisa diz diferente

### Já protegido hoje

| Mecanismo que o PR4 precisa | O que já protege | Onde |
|---|---|---|
| Porta de leitura sem jargão de provedor | `openfinance.Provider` com `FetchTransactions` e `FetchBalance` | `internal/financialtracking/domain/openfinance/provider.go:80` |
| Busca fora da transação de banco, gravação atômica | `ImportFromProvider` busca antes do `Begin` e grava tudo numa unidade | `internal/financialtracking/application/import_from_provider.go:110` e `:131` |
| Conta de outro provedor recusada | `resolveConnection` compara `Source.Provider()` com `provider.Name()` | `import_from_provider.go:226` |
| Saldo fora de ordem ignorado | `Account.UpdateBalance` recusa retrocesso com `ErrStaleBalance` | `internal/financialtracking/domain/account/account.go:141` |
| Uma conta do provedor vira uma conta local só | índice único parcial em `(source_provider, source_provider_account_id)` | `internal/financialtracking/adapter/entrepo/ent/schema/account.go:87` |
| Origem Open Finance com referência obrigatória | `NewOpenFinanceSource` | `internal/financialtracking/domain/account/source.go:33` |
| Erros de consentimento e indisponibilidade tipados | `ErrConsentExpired`, `ErrProviderUnavailable` | `internal/financialtracking/domain/openfinance/errors.go:19` e `:23` |
| Evento gravado na mesma transação da escrita | `TransactionRunner.Begin` | `internal/kernel/transaction_runner.go:45` |
| Entrega at-least-once, assinante deduplica | contrato `events.Subscriber` | `internal/kernel/events/subscriber.go:11` |
| Transação futura recusada | `validateOccurredAt` | `internal/financialtracking/domain/transaction/transaction.go:82` |
| Conciliação idempotente, sem evento repetido | `MarkReconciled` | `transaction.go:222` |

### Falta

| Falta | Fatia |
|---|---|
| Cliente HTTP da Pluggy (auth, cache do apiKey, cursor, classificação de erro) | 1 |
| Adapter de FT que traduz conta e transação da Pluggy para a porta existente | 1 |
| Seleção explícita do provider no composition root | 1 |
| Idempotência da importação (hoje reimportar duplica: comentário em `import_from_provider.go:81`) | 2 |
| Bounded context Open Finance Integration: aggregate, persistência, endpoints de consentimento | 3 |
| Descoberta de contas: hoje **nenhum caminho cria conta Open Finance**. `NewOpenFinanceSource` só é chamado pelo `FromSnapshot` (`account/snapshot.go:125`); `CreateAccount` sempre cria manual (`create_account.go:78`) | 4 |
| Reação de FT ao fato de sincronização | 4 |
| Webhook com autenticação por cabeçalho e deduplicação | 5 |

### O que o OAS da Pluggy diz diferente da pesquisa

A pesquisa (`docs/research/pluggy-api.md`) é de 2026-06-22. O OAS público (`https://api.pluggy.ai/oas3.json`), lido em 2026-12-01, diverge em cinco pontos. Vale o OAS; a sandbox confirma o que ainda for dúvida.

| Ponto | Pesquisa | OAS em 2026-12-01 | Efeito no desenho |
|---|---|---|---|
| Rota de auth | `POST /auth/create` | `POST /auth`, corpo `{clientId, clientSecret}`, resposta `{apiKey}` | o cliente usa `/auth` |
| Sinal em cartão (§5.2) | `amount` com sinal embutido no cartão | "Pluggy normalizes the value so purchases are always `DEBIT` and payments to the card statement are `CREDIT`" | a direção sai do `type`; o valor entra em módulo. Funciona nas duas convenções (§9.2). Confirmar na sandbox |
| Filtros de `/v2/transactions` | `from`, `to` | `dateFrom`, `dateTo`, `createdAtFrom`, `after` | o cliente usa os nomes do OAS |
| Cursor | "`next` ou similar, confirmar" | `next` é uma query string pronta: `GET /v2/transactions{next}`; `null` encerra | resolvido |
| Dono do Item | webhooks trazem `clientUserId` | o schema `Item` de `GET /items/{id}` **não** tem `clientUserId` | o registro da conexão não consegue provar o dono pelo Item (§4, D8) |

Fatos novos do OAS que mudam o desenho: transação `PENDING` em conta corrente pode vir com **data futura** (pagamento agendado, até 90 dias no Itaú), e uma compra em moeda estrangeira traz `amountInAccountCurrency` quando difere da moeda da conta.

## 3. Mapa de contextos

```mermaid
flowchart TB
  ID[Identity<br/>upstream de todos]
  OFI[Open Finance Integration<br/>dono da conexão bancária]
  FT[Financial Tracking<br/>núcleo]
  GB[Goals & Budgets<br/>PR5]
  PL[(Pluggy<br/>externo)]
  ID -- "UserID em uuid, traduzido na borda" --> OFI
  ID -- "UserID em uuid, traduzido na borda" --> FT
  PL -- "ACL: pluggygateway" --> OFI
  PL -- "ACL: pluggyprovider" --> FT
  OFI -- "evento: connection.synced" --> FT
  FT -- "eventos (PR5)" --> GB
```

O Open Finance Integration é upstream do Financial Tracking só pelo fato publicado. Não há chamada síncrona entre os dois e nenhum importa o domínio do outro: FT conhece o envelope versionado do evento, como já acontece entre Identity e FT.

## 4. Decisões e alternativas rejeitadas

| # | Decisão | Razão | Alternativas rejeitadas |
|---|---|---|---|
| D1 | **Transporte em `internal/platform/pluggy`, tradutor por contexto** (pergunta 1 da §12) | Um só lugar sabe falar HTTP com a Pluggy (auth, apiKey, cursor, 429). Cada contexto traduz só o que consome: OFI traduz Item, FT traduz conta e transação. Cumpre a garantia do spec v1 | (a) OFI dono de tudo da Pluggy e FT consultando OFI por uma fachada in-process: segunda tradução, FT importando `application` de outro BC. (b) OFI busca as transações e publica evento com os dados: payload de centenas de transações por job no outbox, e reprocessar exige reemitir |
| D2 | **O Open Finance Integration modela a conexão, não os dados** | O README já define o BC como "Consent, Item, conexões". Conta e transação têm dono: FT | Duplicar Account e Transaction em OFI: dois modelos do mesmo fato |
| D3 | **Fato publicado: `openfinance.connection.synced`**, e FT reage | O barramento leva só fato no passado. "A Pluggy terminou de sincronizar a conexão" é fato; "importe" seria comando | Evento `ImportRequested`: evento comando, recusado. Chamada direta de OFI para FT: acopla os ciclos de falha |
| D4 | **Só transação `POSTED` entra** (pergunta 3) | `PENDING` muda de valor e descrição, pode trocar de `id` e, em conta corrente, vem com data futura, que o domínio recusa (`transaction.go:82`). Um único pendente futuro abortaria a importação da conta inteira | Importar pendente e conciliar depois: exige casar pendente com liquidada, o que a Pluggy só faz "por valor e data" quando o banco não mantém o `providerId` |
| D5 | **Chave de importação calculada na ACL** (pergunta 2) | Como identificar o mesmo fato na origem é regra do provedor, não do domínio. O domínio só guarda a chave e o banco garante a unicidade | Só o `id` da Pluggy: instável. Fingerprint sem ordinal: perde a segunda compra igual no mesmo dia |
| D6 | **O webhook vira gatilho, não fonte de dados** | O payload da Pluggy só traz `itemId`; o estado real vem de `GET /items/{id}`. Assim o webhook e o refresh manual passam pelo mesmo método do aggregate | Confiar no payload: o webhook não é assinado (sem HMAC) |
| D7 | **A fila é o outbox que já existe** | O webhook só grava estado curto e o evento; a importação pesada roda no assinante do River, com retry. Responde à Pluggy em bem menos de 5 s | Canal e goroutine próprios: perdem o trabalho se o processo cair |
| D8 | **Registro da conexão confia no `itemId` vindo do usuário autenticado**, com a dívida registrada | O OAS não expõe `clientUserId` no Item. Para um sistema de um usuário, o risco é baixo; a prova de dono fica para quando o webhook `item/created` (que traz `clientUserId`) estiver de pé | Exigir o webhook antes de registrar: trava o fluxo local sem túnel |
| D9 | **Provider escolhido por variável obrigatória `OPENFINANCE_PROVIDER` (`mock` ou `pluggy`)** | Mesma regra do `DATABASE_URL`: sem default silencioso. Com `pluggy` e sem credenciais, o processo não sobe | Escolher pela presença de `PLUGGY_CLIENT_ID`: default silencioso. Build tag: não há risco de segurança que a justifique, como havia no `devauth` |
| D10 | **Sem retry dentro do cliente HTTP** | Quem tenta de novo é o River, que já tem backoff e dead letter. 429 e 5xx viram `ErrProviderUnavailable` | Retry com `time.Sleep` no cliente: segura a goroutine e duplica política |

## 5. Layout de pacotes

```
internal/platform/pluggy/                       # NOVO (fatia 1): transporte, sem regra de negócio
  client.go          Client, Config, New, do(request)
  apikey.go          cache do apiKey com renovação e retry único em 401
  accounts.go        GetAccount, ListAccounts (fatia 4)
  transactions.go    ListTransactions seguindo o cursor
  items.go           GetItem, CreateConnectToken (fatia 3)
  wire.go            DTOs de fio, valores como json.Number
  errors.go          ErrUnauthorized, ErrConsentRejected, ErrNotFound, ErrRateLimited, ErrUnavailable

internal/financialtracking/
  domain/openfinance/
    provider.go      ProviderTransaction ganha ImportKey (fatia 2)
    catalog.go       NOVO (fatia 4): porta AccountCatalog
  domain/transaction/externalref.go   ExternalRef ganha importKey (fatia 2)
  domain/account/repository.go        FindBySource (fatia 4)
  application/sync_connection.go      NOVO (fatia 4)
  adapter/openfinance/pluggyprovider/ NOVO (fatia 1): implementa Provider e AccountCatalog
  adapter/subscriber/connection_synced.go  NOVO (fatia 4)

internal/openfinance/                           # NOVO BC (fatia 3)
  domain/connection/
    connection.go    aggregate BankConnection
    health.go        VO Health
    providerref.go   VO ProviderConnectionRef
    status.go        VO ProviderStatus (o que a ACL entrega)
    events.go        Established, Synced, HealthChanged, Removed
    repository.go    porta Repository
    gateway.go       porta ConsentGateway
    inbox.go         porta NotificationInbox (fatia 5)
    snapshot.go      Snapshot/FromSnapshot
  application/       start_connection.go, register_connection.go, list_connections.go,
                     refresh_connection.go (fatia 4), receive_notification.go (fatia 5)
  adapter/
    pluggygateway/   implementa ConsentGateway e traduz status do Item
    entrepo/         schema Ent próprio do BC
    eventmapper/     um mapper por evento
    ginhandler/      /v1/connections e /webhooks/pluggy

migrations/openfinance/                         # NOVO (fatia 3)
```

Regras de dependência inalteradas: `domain` não importa nada fora dele; `platform/pluggy` não importa BC; os dois adapters importam `platform/pluggy`; nenhum BC importa o outro. O package de domínio do BC novo se chama `connection`, e não `openfinance`, para não confundir com a porta `financialtracking/domain/openfinance`.

## 6. Modelagem

### Aggregate BankConnection (Open Finance Integration)

| Elemento | Tipo DDD | Por quê |
|---|---|---|
| `BankConnection` | Aggregate Root | Tem identidade própria e ciclo de vida (estabelecida, saudável, precisa reconectar, removida). É a fronteira de consistência da saúde da conexão |
| `ConnectionID` | `kernel.TypedID[connectionIdentity]` | Padrão do projeto para identidade |
| `ProviderConnectionRef` | Value Object (`provider`, `ref`) | Referência externa ao Item. Vínculo, não registro: o Item é da Pluggy |
| `Health` | Value Object de vocabulário | `syncing`, `healthy`, `needs_reconnect`, `unavailable`, `failed`. Reduz os ~20 estados da Pluggy a cinco que significam ação diferente |
| `ProviderStatus` | Value Object | O que a ACL entrega: `Health` traduzido, motivo legível e `lastUpdatedAt` do provedor. É a entrada de `RecordProviderStatus` |
| `institutionName` | atributo | Só exibição |
| `lastSyncedAt` | atributo | Guarda o último `lastUpdatedAt` que virou `Synced`, para não repetir o fato |

Métodos do root:

| Método | Regra | Evento |
|---|---|---|
| `Establish(userID, ref, institution, status)` | ref obrigatória; nasce com a saúde que o provedor informou | `Established` |
| `RecordProviderStatus(status)` | saúde mudou: registra e emite `HealthChanged`. Saudável com `lastUpdatedAt` posterior a `lastSyncedAt`: avança e emite `Synced`. Repetição é no-op sem evento (mesma regra de `MarkReconciled`) | `HealthChanged`, `Synced` |
| `MarkRemoved()` (fatia 5) | conexão removida não recebe mais status | `Removed` |

```mermaid
stateDiagram-v2
  [*] --> syncing: Establish
  syncing --> healthy: RecordProviderStatus (emite Synced)
  healthy --> healthy: lastUpdatedAt novo (emite Synced)
  syncing --> needs_reconnect
  healthy --> needs_reconnect: credencial ou consentimento caiu
  healthy --> unavailable: instituição fora
  unavailable --> healthy
  needs_reconnect --> syncing: reconexão (backlog)
  syncing --> failed: não suportado
  healthy --> removed: item/deleted
  removed --> [*]
```

### Mudanças em Financial Tracking

| Elemento | Mudança | Fatia |
|---|---|---|
| `ExternalRef` | ganha `importKey`, obrigatório no construtor | 2 |
| `ProviderTransaction` | ganha `ImportKey string`: "o mesmo fato na origem gera a mesma chave" é contrato da porta | 2 |
| `transaction.Repository` | ganha `ImportedKeys(ctx, accountID, keys) (map[string]bool, error)` | 2 |
| `account.Repository` | ganha `FindBySource(ctx, userID, source)` | 4 |
| porta `AccountCatalog` | `ListAccounts(ctx, providerConnectionRef) ([]ProviderAccount, error)`, separada da `Provider` (ISP: o comentário de `provider.go` já previa "métodos/portas próprias no PR4") | 4 |

### Modelo de dados alvo

```mermaid
erDiagram
  bank_connections {
    uuid id PK "NOVO"
    uuid user_id "NOVO, sem FK (outro BC)"
    string provider "NOVO"
    string provider_ref "NOVO, unique com provider"
    string institution_name "NOVO"
    string health "NOVO"
    string health_reason "NOVO"
    timestamptz last_synced_at "NOVO, nulo"
    timestamptz created_at "NOVO"
    timestamptz updated_at "NOVO"
  }
  provider_notifications {
    string event_id PK "NOVO (fatia 5)"
    string kind "NOVO"
    timestamptz received_at "NOVO"
  }
  transactions {
    uuid id PK "existe"
    uuid account_id "existe"
    string external_ref_provider "existe"
    string external_ref_provider_transaction_id "existe"
    string external_ref_import_key "NOVO (fatia 2)"
  }
  accounts {
    uuid id PK "existe"
    string source_provider "existe"
    string source_provider_account_id "existe, unique parcial"
  }
  bank_connections ||..o{ accounts : "vínculo por referência do provedor, sem FK"
```

```prisma
// Modelo do BC novo, em notação Prisma só para leitura. O schema real é Ent.
model BankConnection {                 // NOVO
  id              String    @id @db.Uuid
  userId          String    @db.Uuid
  provider        String
  providerRef     String
  institutionName String
  health          String
  healthReason    String    @default("")
  lastSyncedAt    DateTime?
  createdAt       DateTime  @default(now())
  updatedAt       DateTime  @updatedAt
  @@unique([provider, providerRef])
  @@map("bank_connections")
}

model ProviderNotification {           // NOVO (fatia 5)
  eventId    String   @id
  kind       String
  receivedAt DateTime @default(now())
  @@map("provider_notifications")
}

model Transaction {                    // existe
  // ...campos atuais
  externalRefImportKey String @default("")   // NOVO (fatia 2)
  @@unique([accountId, externalRefImportKey])  // NOVO, índice parcial: WHERE external_ref_import_key <> ''
}
```

**Compatibilidade de banco:** tudo é expand. Tabelas novas num schema Ent e numa pasta de migration próprios (`migrations/openfinance`), como cada BC já tem. Em `transactions`, a coluna nova nasce com default `''` e o índice único é parcial. As linhas antigas, importadas pelo mock, recebem na mesma migration `external_ref_import_key = 'legacy:' || id`: assim o construtor de `ExternalRef` continua exigindo a chave, a rehidratação passa, e a linha antiga nunca colide com uma importação nova. Sem isso, as duplicatas que o mock já gravou no banco de dev impediriam criar o índice. A migration é gerada pelo Atlas, com o backfill acrescentado à mão e `atlas migrate hash` em seguida; quem aplica é o autor.

## 7. Fluxos

### 7.1 Conectar um banco (fatia 3)

```mermaid
sequenceDiagram
  actor U as Usuário
  participant W as Frontend + widget Pluggy
  participant H as ginhandler (OFI)
  participant A as application (OFI)
  participant G as pluggygateway
  participant P as Pluggy
  U->>W: quero conectar meu banco
  W->>H: POST /v1/connections/consent-token
  H->>A: StartConnection(userID)
  A->>G: IssueConsentToken(userID)
  G->>P: POST /auth (apiKey em cache) e POST /connect_token {clientUserId}
  P-->>G: accessToken (30 min)
  G-->>W: consentToken
  W->>P: widget com o token, usuário autoriza no banco
  P-->>W: onSuccess({item.id})
  W->>H: POST /v1/connections {item_id}
  H->>A: RegisterConnection(userID, itemID)
  A->>G: Describe(ref)
  G->>P: GET /items/{id}
  P-->>G: status, executionStatus, connector.name, lastUpdatedAt
  G-->>A: ProviderStatus traduzido
  A->>A: Begin: BankConnection.Establish, Save, outbox(Established)
  A-->>W: 201 {id, institution, health}
```

`RegisterConnection` é idempotente pelo par `(provider, ref)`: o mesmo Item registrado de novo pelo mesmo usuário devolve a conexão que já existe; por outro usuário, devolve `ErrConnectionTaken` (409).

### 7.2 Sincronizar (fatia 4: gatilho manual; fatia 5: webhook)

```mermaid
sequenceDiagram
  actor U as Usuário
  participant O as OFI
  participant P as Pluggy
  participant Q as Outbox (River)
  participant F as FT: assinante + SyncConnection
  U->>O: POST /v1/connections/{id}/refresh
  O->>P: GET /items/{id}
  P-->>O: UPDATED, lastUpdatedAt
  O->>O: Begin: RecordProviderStatus (emite Synced se lastUpdatedAt avançou)
  O->>Q: connection.synced v1
  O-->>U: 202 {health}
  Q->>F: Handle(envelope)
  F->>P: GET /accounts?itemId=ref
  loop cada conta do provedor
    F->>F: FindBySource, ou cria conta com NewOpenFinanceSource
    F->>P: GET /v2/transactions?accountId&dateFrom, seguindo next
    F->>P: GET /accounts/{id}
    F->>F: Begin por conta: grava só chaves novas, saldo, eventos
  end
```

Uma transação de banco **por conta**, e não uma para a conexão inteira: conta é a fronteira de consistência. Se a terceira conta falhar, as duas primeiras ficam gravadas, o River tenta de novo e a idempotência pula o que já entrou.

Janela da busca: na primeira importação de uma conta, `since` zero (todo o histórico que a Pluggy tem, até 365 dias). Nas seguintes, o início do dia local, em `America/Sao_Paulo`, da transação mais recente já importada, menos 7 dias. A sobreposição é de propósito: a idempotência absorve, e o corte em dia inteiro mantém estável o ordinal da chave (§9.3).

### 7.3 Webhook (fatia 5)

```mermaid
sequenceDiagram
  participant P as Pluggy
  participant H as POST /webhooks/pluggy
  participant A as ReceiveNotification (OFI)
  participant DB as Postgres
  P->>H: {event, eventId, itemId} + cabeçalho com o segredo
  H->>H: compara o segredo em tempo constante, e se falhar devolve 401
  H->>A: notificação traduzida
  A->>P: GET /items/{id} (fora da transação)
  A->>DB: Begin: inbox.MarkReceived(eventId), e se já visto encerra
  A->>DB: RecordProviderStatus ou MarkRemoved, Save, outbox
  H-->>P: 200
```

Eventos tratados: `item/updated`, `item/error`, `item/waiting_user_input`, `item/login_succeeded` (todos viram `Describe` + `RecordProviderStatus`) e `item/deleted` (`MarkRemoved`). Os demais respondem 200 e são ignorados. O endpoint fica fora do grupo `/v1` autenticado pelo Google.

## 8. Eventos

| Evento | Emissor | Consumidor no PR4 | Fatia |
|---|---|---|---|
| `openfinance.connection.established` | BankConnection | log | 3 |
| `openfinance.connection.synced` | BankConnection | **FT: `SyncConnection`** e log | 4 |
| `openfinance.connection.health_changed` | BankConnection | log (Notifier depois) | 4 |
| `openfinance.connection.removed` | BankConnection | log (reação de FT é backlog) | 5 |
| eventos de FT existentes | Account, Transaction | não mudam | |

### Contrato de `openfinance.connection.synced`, versão 1

| Campo | Tipo | Nulo | Nota |
|---|---|---|---|
| `connection_id` | uuid | não | identidade da conexão em OFI |
| `user_id` | uuid | não | o mesmo uuid do usuário nos dois BCs |
| `provider` | string | não | `"pluggy"`; casa com `Source.Provider()` de FT |
| `provider_connection_ref` | string | não | referência opaca do Item. FT precisa dela para pedir as contas à própria porta, e FT já guarda referências do provedor (`Source`), então não vaza nada novo |
| `synced_at` | RFC 3339 | não | `lastUpdatedAt` do provedor |

Idempotência: o `ID` do envelope identifica o fato. O consumidor não precisa de tabela de inbox, porque a importação é idempotente pela chave de importação: reentregar só repete leitura.

```ts
// Forma do payload, para leitura. O mapper Go é o contrato.
interface ConnectionSyncedV1 {
  connection_id: string;            // uuid
  user_id: string;                  // uuid
  provider: string;                 // "pluggy"
  provider_connection_ref: string;  // opaco
  synced_at: string;                // RFC 3339
}
```

`established`, `health_changed` e `removed` seguem o mesmo molde (`connection_id`, `user_id`, `provider`, `occurred_at`, mais `health` e `reason` no `health_changed`). Os contratos dos eventos de FT não mudam.

## 9. A ACL: regras de tradução

### 9.1 Valor

Decimal JSON vira `int64` em centavos sem passar por `float64`. O DTO de fio declara o valor como `json.Number` e o tradutor faz a conversão pela string: parte inteira, ponto, até duas casas. Mais de duas casas, expoente (`1e3`) ou texto inválido viram erro de tradução, que aborta a importação daquela conta. Dado corrompido na fronteira não entra arredondado.

### 9.2 Direção e sinal

| Origem | Regra | Resultado na porta |
|---|---|---|
| Transação, qualquer conta | direção pelo `type`: `CREDIT` entra, `DEBIT` sai; valor em módulo | `CREDIT` positivo, `DEBIT` negativo |
| Transação em moeda estrangeira | `amountInAccountCurrency` presente: usa ele, com a moeda da conta | sem `ErrCurrencyMismatch` por compra internacional no cartão |
| Saldo de conta `BANK` | `balance` como vem | positivo soma ao patrimônio |
| Saldo de conta `CREDIT` | `balance` é a fatura em aberto: inverte | dívida negativa (convenção do spec v1, histórico de 2026-07-04) |
| `AsOf` do saldo | `updatedAt` da conta na Pluggy; ausente vira erro | `ProviderBalance.AsOf` |

Usar `type` mais módulo é correto tanto na convenção da pesquisa (valor com sinal no cartão) quanto na do OAS (cartão normalizado). A sandbox confirma; se divergir, a regra muda num lugar só.

### 9.3 Chave de importação (fatia 2)

```mermaid
flowchart TD
  T[transação POSTED da Pluggy] --> Q{providerId presente?}
  Q -- sim --> K1["pid:" + providerId]
  Q -- não --> F["fp: sha256(conta do provedor, dia local, centavos com sinal, descrição normalizada)"]
  F --> O["sufixo com o ordinal entre iguais no mesmo dia"]
```

`providerId` só existe em conector Open Finance regulado, e é o id do banco: estável. Sem ele, o fingerprint usa o dia em `America/Sao_Paulo`, os centavos com sinal e a descrição em minúsculas, sem espaços repetidos. O ordinal separa duas compras iguais no mesmo dia: são indistinguíveis, então importa só a contagem, não qual é a primeira. Fica estável porque a janela da busca sempre começa num dia inteiro.

### 9.4 Saúde da conexão

| Pluggy (`status` / `executionStatus`) | `Health` |
|---|---|
| `UPDATING`, `CREATED`, `*_IN_PROGRESS`, `MERGING`, `USER_AUTHORIZATION_PENDING` | `syncing` |
| `UPDATED` com `SUCCESS` ou `PARTIAL_SUCCESS` | `healthy` |
| `LOGIN_ERROR`, `INVALID_CREDENTIALS*`, `ACCOUNT_CREDENTIALS_RESET`, `USER_AUTHORIZATION_REVOKED`, `USER_AUTHORIZATION_NOT_GRANTED`, `WAITING_USER_INPUT`, `USER_INPUT_TIMEOUT` | `needs_reconnect` |
| `SITE_NOT_AVAILABLE`, `CONNECTION_ERROR`, `OUTDATED` com `ERROR` ou `MERGE_ERROR` | `unavailable` |
| `USER_NOT_SUPPORTED`, `ACCOUNT_LOCKED`, `ACCOUNT_NEEDS_ACTION`, `ALREADY_LOGGED_IN` | `failed` |
| valor desconhecido | erro de tradução, com o valor no erro. Força atualizar a tabela quando a Pluggy criar estado novo, sem `panic` |

### 9.5 Erros

| Pluggy | Sentinel de `platform/pluggy` | FT | OFI |
|---|---|---|---|
| 401 depois de renovar o apiKey uma vez | `ErrUnauthorized` | `ErrProviderUnavailable` (credencial do app, não do usuário) | idem no BC |
| 403 de consentimento (`BALANCE_CONSENT_ERROR` e afins) | `ErrConsentRejected` | `ErrConsentExpired` | `needs_reconnect` |
| 404 | `ErrNotFound` | `ErrProviderUnavailable` | `ErrConnectionNotFound` |
| 429, 5xx, timeout | `ErrRateLimited`, `ErrUnavailable` | `ErrProviderUnavailable` | idem |

### 9.6 Segredos e configuração

| Variável | Obrigatória | Uso |
|---|---|---|
| `OPENFINANCE_PROVIDER` | sim | `mock` ou `pluggy`. Os alvos `make run*` passam `mock` |
| `PLUGGY_CLIENT_ID`, `PLUGGY_CLIENT_SECRET` | com `pluggy` | nunca em arquivo versionado; o autor exporta no shell |
| `PLUGGY_BASE_URL` | não | default `https://api.pluggy.ai`; o teste aponta para o `httptest.Server` |
| `PLUGGY_WEBHOOK_SECRET` | com webhook (fatia 5) | comparado com `crypto/subtle` |

Nenhuma credencial real entra em teste: todo teste do cliente e dos tradutores roda contra `httptest.Server` com JSON de fixture escrito à mão a partir do OAS.

## 10. Fatiamento em PRs

Uma PR por vez, a seguinte depois do merge da anterior. O teto de 20 arquivos não vale neste repositório, mas cada fatia cabe numa sessão de revisão.

```mermaid
flowchart LR
  F1["1. Cliente Pluggy + ACL de FT<br/>~14 arquivos<br/>depende de: nada"] --> F2["2. Importação idempotente<br/>~10 arquivos + migration<br/>depende de: 1"]
  F2 --> F3["3. BC Open Finance Integration<br/>~25 arquivos + Ent gerado<br/>depende de: 1"]
  F3 --> F4["4. Refresh + FT reage ao synced<br/>~14 arquivos<br/>depende de: 2 e 3"]
  F4 --> F5["5. Webhook<br/>~10 arquivos + migration<br/>depende de: 4"]
```

| Fatia | Entra | Fica fora | Pronto quando |
|---|---|---|---|
| 1 | `platform/pluggy` (auth, apiKey, contas, transações com cursor, erros); `pluggyprovider` implementando a porta existente; filtro `POSTED`; `OPENFINANCE_PROVIDER` e `PLUGGY_*` no config e no composition root | idempotência, conexão, descoberta de contas, webhook | testes com `httptest` verdes; `make run` com `mock` igual a hoje; com `pluggy`, `POST /v1/transactions/import` funciona para uma conta cujo `Source` aponte para uma conta da sandbox |
| 2 | `ImportKey` na porta e no `ExternalRef`; fingerprint e `pid:` no `pluggyprovider`; chave determinística no mock; `ImportedKeys` no repositório; coluna, índice parcial e backfill; janela por dia local; `import _ "time/tzdata"` | conciliação | importar duas vezes a mesma janela não duplica (teste de integração) |
| 3 | BC novo: aggregate, VOs, eventos, Snapshot, portas; `pluggygateway` (connect token, `GET /items`); schema Ent, migration e alvos do Makefile do BC; `POST /v1/connections/consent-token`, `POST /v1/connections`, `GET /v1/connections`; mapper do `established` | refresh, webhook, reconexão | conectar pela sandbox cria a conexão com a saúde certa |
| 4 | `RecordProviderStatus` com `Synced` e `HealthChanged`; `POST /v1/connections/:id/refresh`; porta `AccountCatalog`; `FindBySource`; `SyncConnection`; assinante de FT registrado no `outbox.go` | webhook | conectar e dar refresh traz contas, transações e saldo, uma vez só |
| 5 | `POST /webhooks/pluggy`, segredo, inbox `provider_notifications`, `MarkRemoved`; roteiro para registrar o webhook com `POST /webhooks` | eventos `transactions/*` | evento repetido não processa duas vezes; segredo errado dá 401 |

## 11. Fatia 1 em detalhe

### O que o Engenheiro monta

| Arquivo | Conteúdo |
|---|---|
| `internal/platform/pluggy/client.go` | `Config`, `Client`, `New`, e um `do(ctx, method, path, body, out)` que monta a requisição, põe `X-API-KEY`, decodifica com `json.Decoder.UseNumber()` e classifica o status. `http.Client` com `Timeout` explícito (o default do Go não tem timeout) |
| `internal/platform/pluggy/wire.go` | `Account` e `Transaction` de fio, só os campos usados, valores como `json.Number`, ponteiro onde o OAS diz `null` |
| `internal/platform/pluggy/errors.go` | sentinels da §9.5 e a função que classifica o status HTTP |
| `internal/platform/pluggy/accounts.go` | `GetAccount`: modelo pronto de chamada simples, para o autor copiar o desenho |
| `internal/platform/pluggy/apikey.go` | o tipo `apiKeySource` com os campos (`sync.Mutex`, chave, validade) e as assinaturas; corpo em TODO |
| `internal/platform/pluggy/transactions.go` | assinatura de `ListTransactions(ctx, accountID, dateFrom)`; corpo em TODO |
| `internal/financialtracking/adapter/openfinance/pluggyprovider/provider.go` | `Provider`, `New`, `Name() == "pluggy"`, `var _ openfinance.Provider`, e os dois métodos da porta orquestrando cliente e tradutores |
| `.../pluggyprovider/errors.go` | tradução dos sentinels do cliente para os de `openfinance` com `errors.Is` |
| `.../pluggyprovider/amount.go` e `translate.go` | assinaturas; corpos em TODO |
| testes `*_test.go` dos dois packages | `httptest.Server` com fixtures do OAS e testes de tabela que hoje falham e passam quando os TODO estiverem feitos (lista abaixo) |
| `internal/platform/config/config.go` e teste | `OPENFINANCE_PROVIDER`, `PLUGGY_*`; recusa `pluggy` sem credencial |
| `cmd/api/main.go` | escolha do provider pela config |
| `Makefile` | `OPENFINANCE_PROVIDER=mock` nos alvos `run` e `run-devauth` |
| `README.md` | só as linhas novas da tabela de variáveis (§9.6) |

### O que fica como `// TODO LUIGI:`

| # | Onde | O que implementar | O idioma de Go que o exercício treina |
|---|---|---|---|
| 1 | `pluggyprovider/amount.go`: `centsFrom(json.Number) (int64, error)` | decimal em string para centavos, sem float, recusando mais de duas casas e expoente | `strings.Cut`, `strconv.ParseInt`, erro embrulhado com `%w`, testes de tabela |
| 2 | `pluggyprovider/translate.go`: `toProviderTransaction` e `toProviderBalance` | direção pelo `type`, módulo do valor, `amountInAccountCurrency`, fatura de cartão negativa, `AsOf`; pular o que não é `POSTED` | `switch` sem fallthrough, ponteiro para campo anulável, valor zero de `time.Time` |
| 3 | `platform/pluggy/transactions.go`: corpo de `ListTransactions` | seguir `next` até `null`, acumulando resultados e parando se o `ctx` for cancelado | `for` como único laço, `append` e capacidade, `ctx.Err()`, `url.Values` |
| 4 | `platform/pluggy/apikey.go`: `current(ctx)` e `invalidate()` | devolver o apiKey em cache, renovar com `POST /auth` quando faltar ou passar de ~110 min, e no `do` renovar uma vez só depois de um 401 | `sync.Mutex` com `defer Unlock`, receptor ponteiro, por que o mutex não pode ser copiado (`go vet` avisa) |

### Testes que guiam os TODO

| Teste | Prova |
|---|---|
| `centsFrom`: `"1500"`→150000, `"75.5"`→7550, `"-42.31"`→-4231, `"0.001"` erro, `"1e3"` erro, `""` erro | §9.1 |
| `DEBIT` de 10.00 vira -1000; `CREDIT` vira +1000; cartão com valor negativo e `type=CREDIT` vira +; `PENDING` não aparece | §9.2 e D4 |
| compra em USD com `amountInAccountCurrency` sai em BRL | §9.2 |
| saldo de `CREDIT` 500.00 vira -50000; `updatedAt` ausente dá erro | §9.2 |
| cursor: o servidor falso devolve três páginas; o cliente faz três chamadas e junta tudo; `ctx` cancelado para no meio | TODO 3 |
| duas chamadas seguidas fazem um `POST /auth` só; 401 renova uma vez e repete; segundo 401 devolve `ErrUnauthorized` | TODO 4 |
| 429 e 503 viram `openfinance.ErrProviderUnavailable` | §9.5 |

## 12. Perguntas para o autor

As perguntas 1 e 3 travam a fatia 1. A 2 trava a fatia 2. A 4 trava as fatias 4 e 5.

1. **Onde mora o cliente HTTP da Pluggy?**
   1. Em `internal/platform/pluggy`, com um tradutor em cada BC. Custo: dois tradutores pequenos; cumpre a garantia do spec v1. **Recomendo.**
   2. Dentro do Open Finance Integration, que expõe uma consulta in-process para FT. Custo: segunda tradução e FT importando `application` de outro BC.
   3. OFI busca e publica as transações no evento. Custo: payload grande no outbox e reprocessamento por reemissão.

2. **Qual a chave de idempotência da transação importada?**
   1. `providerId` quando existe, senão fingerprint com ordinal no dia local, calculada na ACL, com índice único parcial. **Recomendo**: cobre conector regulado e não regulado sem perder compra repetida.
   2. Só o `id` da Pluggy, apagando os antigos pelo webhook `transactions/deleted`. Custo: duplica até o webhook chegar e passa a depender dele.
   3. Fingerprint sem ordinal, como na pesquisa. Custo: a segunda compra igual no mesmo dia some.

3. **Transação pendente entra no PR4?**
   1. Não: só `POSTED`. **Recomendo**: o pendente de conta corrente vem com data futura, que o domínio recusa, e abortaria a importação da conta.
   2. Sim, com conciliação pendente para liquidada usando `MarkReconciled`. Custo: regra de casamento por valor e data, que a própria Pluggy diz ser aproximada, e decidir o que é "lançamento futuro" no domínio.

4. **Como a sincronização chega no ambiente local?**
   1. Fatia 4 com refresh manual, que funciona sem URL pública; fatia 5 com o webhook, usando um túnel (`cloudflared` ou `ngrok`) só para testar. **Recomendo**: o webhook é o caminho de produção e o refresh fica como plano B.
   2. Sem webhook no PR4: refresh manual e um job periódico no River. Custo: chamadas à Pluggy sem necessidade e o webhook vira outro PR.
   3. Só webhook. Custo: sem túnel, nada sincroniza no ambiente local.

## 13. Fora do PR4

| Item | Por que fica para depois |
|---|---|
| Reconexão (connect token com `itemId`) e MFA | o estado `needs_reconnect` já é registrado; a tela e o fluxo de update vêm depois |
| `transactions/updated` e `transactions/deleted` | a chave de importação cobre a criação; edição e remoção na origem pedem regra própria |
| Transação pendente e conciliação (`MarkReconciled` ativo) | depende da pergunta 3 |
| Prova de dono do Item (D8) | o OAS não expõe `clientUserId` no Item; o webhook `item/created` traz, e entra quando houver mais de um usuário |
| Reação de FT a `connection.removed` (arquivar contas) | decisão de produto: apagar histórico ou só parar de importar |
| Faturas, investimentos, identidade | outros produtos da Pluggy, fora do gestor de gastos |
| Backoff respeitando `RateLimit-Reset` | o retry do River cobre o volume de um usuário |
| `DELETE /items/{id}` pelo app | ação irreversível na Pluggy; pede confirmação de produto |

## 14. Estratégia de testes

| Nível | O quê | Ferramenta |
|---|---|---|
| Unidade | tradutores, chave de importação, transições de `Health`, `RecordProviderStatus` sem evento repetido | `testing`, testes de tabela |
| Borda HTTP de saída | cliente Pluggy contra servidor falso: auth, cache, 401, cursor, 429 | `httptest.Server` |
| Borda HTTP de entrada | handlers de conexão e webhook (segredo, 401, 200) | `httptest.NewRecorder` com Gin |
| Integração | idempotência da importação, unicidade `(provider, ref)`, inbox do webhook, fluxo `synced` até as transações gravadas | build tag `integration`, Postgres real |
| Contrato com a Pluggy | sinal do cartão, forma do `next`, `updatedAt` da conta | uma rodada manual do autor na sandbox, com as credenciais dele no shell; nenhuma vai para arquivo |

## 15. Histórico

| Data | Mudança |
|---|---|
| 2026-12-01 | Proposta inicial. OAS público lido para resolver os pontos "a verificar" da pesquisa: cursor resolvido, e cinco divergências registradas na §2. Quatro perguntas abertas na §12. |
