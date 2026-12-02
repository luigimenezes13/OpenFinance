# Open Finance Integration + ACL da Pluggy (PR4): Design Spec

**Data:** 2026-12-01
**Status:** Proposta. Decisões do autor de 2026-12-01 incorporadas (§12). A fatia 1 pode começar; a fatia 3 (pendente) espera as perguntas P1 e P2 da §12.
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
12. [Decisões do autor e perguntas abertas](#12-decisões-do-autor-e-perguntas-abertas)
13. [Fora do PR4 (vira backlog)](#13-fora-do-pr4)
14. [Estratégia de testes](#14-estratégia-de-testes)
15. [Histórico](#15-histórico)

---

## 1. Pergunta e recomendação

**Pergunta:** como a Pluggy entra no sistema sem que o vocabulário dela (Item, Connector, `DEBIT/CREDIT`, `PENDING/POSTED`, decimal em JSON, cursor) passe da borda, e como o novo bounded context Open Finance Integration conversa com o Financial Tracking?

**Desenho:** o Open Finance Integration nasce dono da **conexão bancária** (consentimento, Item, saúde da conexão). As transações e o saldo continuam entrando pelo Financial Tracking, pela porta `openfinance.Provider` que já existe, agora implementada por um adapter da Pluggy. O transporte HTTP da Pluggy fica num cliente técnico em `internal/platform/pluggy`, usado pelos adapters dos dois contextos, e cada contexto tem o seu tradutor. Os dois contextos se falam por um fato: `openfinance.connection.synced`. O Financial Tracking reage a ele e importa. A transação pendente entra como `Transaction` com liquidação pendente e é conciliada no próprio aggregate quando a Pluggy a entrega liquidada.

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
    PORT --> IMP[ImportFromProvider<br/>pendente e conciliação]:::novo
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

O que já está escrito no projeto sustenta a escolha: a porta de FT foi desenhada para "trocar é uma linha no composition root" (`mock_provider.go`, comentário do package) e o spec v1 prometeu que "adicionar `PluggyAdapter` no PR4 é só registrar no `main.go`" (spec v1, §1, garantia 2). O README descreve o Open Finance Integration como "Consent, Item, conexões bancárias". O spec v1 também reservou a reconciliação para o PR4 (§1, backlog: "`TransactionReconciled` ativo").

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
| Conciliação idempotente, só para transação importada | `MarkReconciled`, sem nenhum chamador fora de teste | `internal/financialtracking/domain/transaction/transaction.go:222` |
| Conciliada exige referência externa, no banco | CHECK `transactions_reconciled_requires_ref` | `internal/financialtracking/adapter/entrepo/ent/schema/transaction.go:36` |

### O que contradiz a decisão 3 (pendente entra)

| Regra de hoje | Onde | Conflito | Como esta spec resolve |
|---|---|---|---|
| Transação com data futura é recusada: "lançamento agendado é conceito próprio (backlog), não um hack de data" (decisão de 2026-07-07) | `validateOccurredAt`, `transaction.go:82` | pagamento agendado chega `PENDING` com data futura, até 90 dias no Itaú (OAS). Um só abortaria a importação da conta inteira | a regra passa a depender da liquidação: futuro só para pendente (§6, pergunta P1) |
| Item inválido aborta a importação inteira (v1) | `import_from_provider.go`, `toImportedTransactions` | continua valendo; com a regra acima, pendente futura deixa de ser item inválido | sem mudança |

### Falta

| Falta | Fatia |
|---|---|
| Cliente HTTP da Pluggy (auth, cache do apiKey, cursor, classificação de erro) | 1 |
| Adapter de FT que traduz conta, transação e liquidação da Pluggy para a porta existente | 1 |
| Seleção explícita do provider no composition root | 1 |
| Idempotência da importação (hoje reimportar duplica: comentário em `import_from_provider.go:81`) | 2 |
| Liquidação pendente no aggregate Transaction, conciliação de pendente para liquidada, descarte da pendente que some | 3 |
| Bounded context Open Finance Integration: aggregate, persistência, endpoints de consentimento | 4 |
| Descoberta de contas: hoje **nenhum caminho cria conta Open Finance**. `NewOpenFinanceSource` só é chamado pelo `FromSnapshot` (`account/snapshot.go:125`); `CreateAccount` sempre cria manual (`create_account.go:78`) | 5 |
| Reação de FT ao fato de sincronização | 5 |
| Webhook com autenticação por cabeçalho e deduplicação | 6 |

### O que o OAS da Pluggy diz diferente da pesquisa

A pesquisa (`docs/research/pluggy-api.md`) é de 2026-06-22. O OAS público (`https://api.pluggy.ai/oas3.json`), lido em 2026-12-01, diverge em cinco pontos. Vale o OAS; a sandbox confirma o que ainda for dúvida.

| Ponto | Pesquisa | OAS em 2026-12-01 | Efeito no desenho |
|---|---|---|---|
| Rota de auth | `POST /auth/create` | `POST /auth`, corpo `{clientId, clientSecret}`, resposta `{apiKey}` | o cliente usa `/auth` |
| Sinal em cartão (§5.2) | `amount` com sinal embutido no cartão | "Pluggy normalizes the value so purchases are always `DEBIT` and payments to the card statement are `CREDIT`" | a direção sai do `type`; o valor entra em módulo. Funciona nas duas convenções (§9.2). Confirmar na sandbox |
| Filtros de `/v2/transactions` | `from`, `to` | `dateFrom`, `dateTo`, `createdAtFrom`, `after` | o cliente usa os nomes do OAS |
| Cursor | "`next` ou similar, confirmar" | `next` é uma query string pronta: `GET /v2/transactions{next}`; `null` encerra | resolvido |
| Dono do Item | webhooks trazem `clientUserId` | o schema `Item` de `GET /items/{id}` **não** tem `clientUserId` | o registro da conexão não consegue provar o dono pelo Item (§4, D8) |

O que o OAS diz da pendente, e que o desenho da §6 segue: "`PENDING`: on credit cards, a purchase not yet included in a closed bill. On checking accounts, a transaction the institution is still processing or a scheduled payment [...] with a `date` in the future. When the payment settles the transaction becomes `POSTED`; it keeps its `id` when the institution keeps the `providerId`, otherwise it is matched to the settled one by amount and date." Uma compra em moeda estrangeira traz `amountInAccountCurrency` quando difere da moeda da conta.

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
| D1 | **Transporte em `internal/platform/pluggy`, tradutor por contexto** (decisão 1 do autor) | Um só lugar sabe falar HTTP com a Pluggy (auth, apiKey, cursor, 429). Cada contexto traduz só o que consome: OFI traduz Item, FT traduz conta e transação. Cumpre a garantia do spec v1 | (a) OFI dono de tudo da Pluggy e FT consultando OFI por uma fachada in-process: segunda tradução, FT importando `application` de outro BC. (b) OFI busca as transações e publica evento com os dados: payload de centenas de transações por job no outbox |
| D2 | **O Open Finance Integration modela a conexão, não os dados** | O README já define o BC como "Consent, Item, conexões". Conta e transação têm dono: FT | Duplicar Account e Transaction em OFI: dois modelos do mesmo fato |
| D3 | **Fato publicado: `openfinance.connection.synced`**, e FT reage | O barramento leva só fato no passado. "A Pluggy terminou de sincronizar a conexão" é fato; "importe" seria comando | Evento `ImportRequested`: evento comando, recusado. Chamada direta de OFI para FT: acopla os ciclos de falha |
| D4 | **Pendente entra no PR4 e é conciliada quando liquida** (decisão 3 do autor) | A compra no cartão que ainda não fechou fatura é gasto real e o usuário quer vê-la. A conciliação é o ciclo de vida da própria transação, então mora no aggregate (§6) | Só `POSTED`: recomendada na primeira versão desta spec e recusada pelo autor em 2026-12-01 |
| D5 | **Chave de importação calculada na ACL** (decisão 2 do autor) | Como identificar o mesmo fato na origem é regra do provedor, não do domínio. O domínio só guarda a chave e o banco garante a unicidade | Só o `id` da Pluggy: instável. Fingerprint sem ordinal: perde a segunda compra igual no mesmo dia |
| D6 | **O webhook vira gatilho, não fonte de dados** | O payload da Pluggy só traz `itemId`; o estado real vem de `GET /items/{id}`. Assim o webhook e o refresh manual passam pelo mesmo método do aggregate | Confiar no payload: o webhook não é assinado (sem HMAC) |
| D7 | **A fila é o outbox que já existe** | O webhook só grava estado curto e o evento; a importação pesada roda no assinante do River, com retry. Responde à Pluggy em bem menos de 5 s | Canal e goroutine próprios: perdem o trabalho se o processo cair |
| D8 | **Registro da conexão confia no `itemId` vindo do usuário autenticado**, com a dívida registrada | O OAS não expõe `clientUserId` no Item. Para um sistema de um usuário, o risco é baixo; a prova de dono fica para quando o webhook `item/created` (que traz `clientUserId`) estiver de pé | Exigir o webhook antes de registrar: trava o fluxo local sem túnel |
| D9 | **Provider escolhido por variável obrigatória `OPENFINANCE_PROVIDER` (`mock` ou `pluggy`)** | Mesma regra do `DATABASE_URL`: sem default silencioso. Com `pluggy` e sem credenciais, o processo não sobe | Escolher pela presença de `PLUGGY_CLIENT_ID`: default silencioso. Build tag: não há risco de segurança que a justifique, como havia no `devauth` |
| D10 | **Sem retry dentro do cliente HTTP** | Quem tenta de novo é o River, que já tem backoff e dead letter. 429 e 5xx viram `ErrProviderUnavailable` | Retry com `time.Sleep` no cliente: segura a goroutine e duplica política |
| D11 | **Sincronização local: refresh manual na fatia 5, webhook na fatia 6**, túnel só para testar (decisão 4 do autor) | O refresh funciona sem URL pública; o webhook é o caminho de produção | Job periódico no River; só webhook |
| D12 | **A conciliação segue os ids que a própria Pluggy mantém** (pergunta P2, recomendação) | A Pluggy já casa a pendente com a liquidada; repetir o casamento por valor e data no nosso lado arrisca casar duas compras iguais. Pendente que some da Pluggy é descartada | Casamento próprio por valor e data; só `providerId` |

## 5. Layout de pacotes

```
internal/platform/pluggy/                       # NOVO (fatia 1): transporte, sem regra de negócio
  client.go          Client, Config, New, do(request)
  apikey.go          cache do apiKey com renovação e retry único quando a chave é recusada (§9.5)
  accounts.go        GetAccount, ListAccounts (fatia 5)
  transactions.go    ListTransactions seguindo o cursor
  items.go           GetItem, CreateConnectToken (fatia 4)
  wire.go            DTOs de fio, valores como json.Number
  errors.go          ErrUnauthorized, ErrConsentRejected, ErrForbidden, ErrNotFound, ErrRateLimited, ErrUnavailable

internal/financialtracking/
  domain/openfinance/
    provider.go      ProviderTransaction ganha Settlement (fatia 1) e ImportKey (fatia 2)
    catalog.go       NOVO (fatia 5): porta AccountCatalog
  domain/transaction/
    externalref.go   ExternalRef ganha importKey (fatia 2)
    settlement.go    NOVO (fatia 3): VO Settlement
    transaction.go   Settle, RevisePending, Discard; regra de data por liquidação (fatia 3)
    events.go        Imported e Reconciled mudam de payload; Discarded NOVO (fatia 3)
    repository.go    ImportedKeys (fatia 2), PendingOf (fatia 3)
  domain/account/repository.go        FindBySource (fatia 5)
  application/import_from_provider.go  conciliação (fatia 3)
  application/sync_connection.go      NOVO (fatia 5)
  adapter/openfinance/pluggyprovider/ NOVO (fatia 1): implementa Provider e AccountCatalog
  adapter/subscriber/connection_synced.go  NOVO (fatia 5)

internal/openfinance/                           # NOVO BC (fatia 4)
  domain/connection/
    connection.go    aggregate BankConnection
    health.go        VO Health
    providerref.go   VO ProviderConnectionRef
    status.go        VO ProviderStatus (o que a ACL entrega)
    events.go        Established, Synced, HealthChanged, Removed
    repository.go    porta Repository
    gateway.go       porta ConsentGateway
    inbox.go         porta NotificationInbox (fatia 6)
    snapshot.go      Snapshot/FromSnapshot
  application/       start_connection.go, register_connection.go, list_connections.go,
                     refresh_connection.go (fatia 5), receive_notification.go (fatia 6)
  adapter/
    pluggygateway/   implementa ConsentGateway e traduz status do Item
    entrepo/         schema Ent próprio do BC
    eventmapper/     um mapper por evento
    ginhandler/      /v1/connections e /webhooks/pluggy

migrations/openfinance/                         # NOVO (fatia 4)
```

Regras de dependência inalteradas: `domain` não importa nada fora dele; `platform/pluggy` não importa BC; os dois adapters importam `platform/pluggy`; nenhum BC importa o outro. O package de domínio do BC novo se chama `connection`, e não `openfinance`, para não confundir com a porta `financialtracking/domain/openfinance`.

## 6. Modelagem

### Transaction com liquidação (Financial Tracking, fatia 3)

A pendente é a mesma `Transaction`, com um Value Object novo de vocabulário, `Settlement`: `pending`, `settled` ou `discarded`. Transação manual nasce `settled`. A conciliação é um método do root, e não do use case.

```mermaid
stateDiagram-v2
  [*] --> pending: NewFromProvider(pending)
  [*] --> settled: NewFromProvider(settled) ou New (manual)
  pending --> pending: RevisePending (valor, data ou descrição mudou)
  pending --> settled: Settle (emite Reconciled)
  pending --> discarded: Discard (emite Discarded)
  settled --> [*]
  discarded --> [*]
```

| Método do root | Regra | Evento |
|---|---|---|
| `NewFromProvider(..., settlement)` | `pending` aceita data futura; `settled` continua recusando futuro | `Imported` (payload ganha `settlement`) |
| `RevisePending(money, occurredAt, description)` | só de `pending`; nada mudou é no-op | nenhum (a pendente ainda não é fato liquidado) |
| `Settle(money, occurredAt, description, ref)` | só de `pending`; a data final não pode ser futura; troca a referência e a chave pela da liquidada; mantém a categoria; marca conciliada | `Reconciled` (payload ganha valor e data finais) |
| `Discard()` | só de `pending`; descartada não aceita `Categorize` | `Discarded` (novo) |
| `MarkReconciled()` | passa a ser chamado só por `Settle` e deixa de ser exportado. Hoje não tem chamador fora de teste | |

A regra da data, que hoje é uma função solta (`validateOccurredAt`), passa a depender da liquidação: **futuro só para pendente**. É a única revisão da decisão de 2026-07-07, e ela continua valendo para o que importa: transação liquidada e lançamento manual registram fato que já aconteceu. A pendente futura registra o que o banco informou que vai acontecer, e por isso o domínio a separa por estado em vez de aceitar qualquer data.

Saldo não muda: continua vindo só do provedor (decisão de 2026-08-27). A pendente não mexe em saldo, como nenhuma transação mexe.

### Aggregate BankConnection (Open Finance Integration, fatia 4)

| Elemento | Tipo DDD | Por quê |
|---|---|---|
| `BankConnection` | Aggregate Root | Tem identidade própria e ciclo de vida (estabelecida, saudável, precisa reconectar, removida). É a fronteira de consistência da saúde da conexão |
| `ConnectionID` | `kernel.TypedID[connectionIdentity]` | Padrão do projeto para identidade |
| `ProviderConnectionRef` | Value Object (`provider`, `ref`) | Referência externa ao Item. Vínculo, não registro: o Item é da Pluggy |
| `Health` | Value Object de vocabulário | `syncing`, `healthy`, `needs_reconnect`, `unavailable`, `failed`. Reduz os ~20 estados da Pluggy a cinco que significam ação diferente |
| `ProviderStatus` | Value Object | O que a ACL entrega: `Health` traduzido, motivo legível e `lastUpdatedAt` do provedor. É a entrada de `RecordProviderStatus` |
| `institutionName` | atributo | Só exibição |
| `lastSyncedAt` | atributo | Guarda o último `lastUpdatedAt` que virou `Synced`, para não repetir o fato |

| Método | Regra | Evento |
|---|---|---|
| `Establish(userID, ref, institution, status)` | ref obrigatória; nasce com a saúde que o provedor informou | `Established` |
| `RecordProviderStatus(status)` | saúde mudou: registra e emite `HealthChanged`. Saudável com `lastUpdatedAt` posterior a `lastSyncedAt`: avança e emite `Synced`. Repetição é no-op sem evento (mesma regra de `MarkReconciled`) | `HealthChanged`, `Synced` |
| `MarkRemoved()` (fatia 6) | conexão removida não recebe mais status | `Removed` |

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

### Outras mudanças em Financial Tracking

| Elemento | Mudança | Fatia |
|---|---|---|
| `ProviderTransaction` | ganha `Settlement string` (`"pending"` ou `"settled"`, vocabulário) | 1 |
| `ProviderTransaction` | ganha `ImportKey string`: "o mesmo fato na origem gera a mesma chave" é contrato da porta | 2 |
| `ExternalRef` | ganha `importKey`, obrigatório no construtor | 2 |
| `transaction.Repository` | ganha `ImportedKeys(ctx, accountID, keys) (map[string]bool, error)` | 2 |
| `transaction.Repository` | ganha `PendingOf(ctx, accountID) ([]*Transaction, error)` | 3 |
| `transaction.Criteria` | o extrato traz `pending` e `settled` e esconde `discarded`; a saída do use case ganha `settlement` | 3 |
| `account.Repository` | ganha `FindBySource(ctx, userID, source)` | 5 |
| porta `AccountCatalog` | `ListAccounts(ctx, providerConnectionRef) ([]ProviderAccount, error)`, separada da `Provider` (ISP: o comentário de `provider.go` já previa "métodos/portas próprias no PR4") | 5 |

### Modelo de dados alvo

```mermaid
erDiagram
  bank_connections {
    uuid id PK "NOVO (fatia 4)"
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
    string event_id PK "NOVO (fatia 6)"
    string kind "NOVO"
    timestamptz received_at "NOVO"
  }
  transactions {
    uuid id PK "existe"
    uuid account_id "existe"
    string external_ref_provider "existe"
    string external_ref_provider_transaction_id "existe"
    bool reconciled "existe"
    string external_ref_import_key "NOVO (fatia 2)"
    string settlement "NOVO (fatia 3)"
  }
  accounts {
    uuid id PK "existe"
    string source_provider "existe"
    string source_provider_account_id "existe, unique parcial"
  }
  bank_connections ||..o{ accounts : "vínculo por referência do provedor, sem FK"
```

```prisma
// Modelo em notação Prisma só para leitura. O schema real é Ent.
model BankConnection {                 // NOVO (fatia 4)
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

model ProviderNotification {           // NOVO (fatia 6)
  eventId    String   @id
  kind       String
  receivedAt DateTime @default(now())
  @@map("provider_notifications")
}

model Transaction {                    // existe
  // ...campos atuais
  externalRefImportKey String @default("")          // NOVO (fatia 2)
  settlement           String @default("settled")   // NOVO (fatia 3)
  @@unique([accountId, externalRefImportKey])  // NOVO, índice parcial: WHERE external_ref_import_key <> ''
}
```

**Compatibilidade de banco:** tudo é expand. Tabelas novas num schema Ent e numa pasta de migration próprios (`migrations/openfinance`), como cada BC já tem.

- Fatia 2: `external_ref_import_key` nasce com default `''` e o índice único é parcial. As linhas antigas, importadas pelo mock, recebem na mesma migration `external_ref_import_key = 'legacy:' || id`: o construtor de `ExternalRef` continua exigindo a chave, a rehidratação passa, e a linha antiga nunca colide com uma importação nova. Sem isso, as duplicatas que o mock já gravou no banco de dev impediriam criar o índice.
- Fatia 3: `settlement` nasce com default `'settled'`, que é a verdade de toda linha que já existe. CHECK estrutural novo, no espírito dos que já existem: `settlement = 'settled' OR external_ref_provider <> ''` (só transação importada fica pendente ou descartada). O vocabulário fica fora do schema, como `kind` e `currency`.
- As migrations são geradas pelo Atlas, com o backfill acrescentado à mão e `atlas migrate hash` em seguida. Quem aplica é o autor.

## 7. Fluxos

### 7.1 Conectar um banco (fatia 4)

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

### 7.2 Sincronizar (fatia 5: refresh manual; fatia 6: webhook)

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
    F->>F: Begin por conta: conciliação da §7.4, saldo, eventos
  end
```

Uma transação de banco **por conta**, e não uma para a conexão inteira: conta é a fronteira de consistência. Se a terceira conta falhar, as duas primeiras ficam gravadas, o River tenta de novo e a idempotência pula o que já entrou.

Janela da busca: na primeira importação de uma conta, `since` zero (todo o histórico que a Pluggy tem, até 365 dias). Nas seguintes, o início do dia local, em `America/Sao_Paulo`, da **mais antiga** entre: a pendente mais antiga ainda aberta e a transação liquidada mais recente menos 7 dias. Cobrir a pendente mais antiga é o que permite saber se ela liquidou ou sumiu. Sem `dateTo`, para que as pendentes futuras venham. A sobreposição é de propósito: a idempotência absorve, e o corte em dia inteiro mantém estável o ordinal da chave (§9.3).

### 7.3 Webhook (fatia 6)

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

### 7.4 Pendente e conciliação na importação de uma conta (fatia 3)

O use case continua buscando tudo antes do `Begin`. Dentro da transação de banco, cada item da Pluggy passa por uma cascata de casamento, e no fim as pendentes que a Pluggy não devolveu mais são descartadas.

```mermaid
flowchart TD
  IN[item da Pluggy já traduzido] --> S{liquidação}
  S -- settled --> K{chave liquidada já importada?}
  K -- sim --> SKIP[pula]
  K -- não --> PK{existe pendente com a chave pend: + id da Pluggy?}
  PK -- sim --> SETTLE[Transaction.Settle<br/>emite Reconciled]
  PK -- não --> NEWS[NewFromProvider settled<br/>emite Imported]
  S -- pending --> PP{existe pendente com a mesma chave pend:?}
  PP -- sim --> REV[RevisePending se algo mudou]
  PP -- não --> NEWP[NewFromProvider pending<br/>emite Imported]
  END[fim da lista] --> DIS[pendente aberta da conta, dentro da janela,<br/>que não casou com nenhum item: Discard]
```

| Situação na Pluggy | Chave na porta | O que acontece aqui |
|---|---|---|
| Pendente nova | `pend:` + id da Pluggy | entra `pending` |
| Pendente que mudou valor ou data (pré-autorização, agendamento remarcado) | a mesma `pend:` | `RevisePending` |
| Liquidou e a Pluggy manteve o id (o banco manteve o `providerId`) | `pid:` + `providerId` | casa pela `pend:` do mesmo id, `Settle` troca a chave para `pid:` |
| Liquidou e a Pluggy casou por valor e data, com o mesmo id | `pid:` ou `fp:` | casa pela `pend:` do mesmo id, `Settle` |
| Liquidou com id novo | `pid:` ou `fp:` | a liquidada entra nova; a pendente antiga some da lista e é descartada no fim |
| Pendente cancelada no banco | some da lista | descartada no fim |

A chave da pendente é o id da Pluggy porque, enquanto pendente, valor, data e descrição podem mudar, e o fingerprint mudaria junto. O índice único `(account_id, external_ref_import_key)` continua valendo para os dois prefixos. Se a liquidada tiver id novo, a categoria dada à pendente se perde: é o custo de não casar por valor e data no nosso lado (pergunta P2).

## 8. Eventos

| Evento | Emissor | Muda | Consumidor no PR4 | Fatia |
|---|---|---|---|---|
| `financialtracking.transaction.imported` | Transaction | **versão 2**: ganha `settlement` | log | 3 |
| `financialtracking.transaction.reconciled` | Transaction | **versão 2**: ganha `amount`, `currency`, `occurred_at`, `provider_transaction_id` finais. Passa a ser emitido de verdade | log | 3 |
| `financialtracking.transaction.discarded` | Transaction | **novo**, versão 1 | log | 3 |
| `financialtracking.transaction.categorized`, `financialtracking.account.balance_updated` | | não mudam | log | |
| `openfinance.connection.established` | BankConnection | novo | log | 4 |
| `openfinance.connection.synced` | BankConnection | novo | **FT: `SyncConnection`** e log | 5 |
| `openfinance.connection.health_changed` | BankConnection | novo | log (Notifier depois) | 5 |
| `openfinance.connection.removed` | BankConnection | novo | log (reação de FT é backlog) | 6 |

**Compatibilidade de evento:** hoje o único assinante dos eventos de FT é o log (`outbox.NewDomainEventLog`, em `cmd/api/outbox.go:31`). Subir `imported` e `reconciled` para a versão 2 não quebra ninguém. O campo novo entra no envelope com `Version: 2`, como manda o contrato do `Envelope` ("Version changes only when Payload changes shape"). Job da versão 1 ainda na fila é entregue ao log, que não lê payload.

### `financialtracking.transaction.imported`, versão 2

| Campo | Tipo | Nulo | Nota |
|---|---|---|---|
| `transaction_id`, `user_id`, `account_id` | uuid | não | como na versão 1 |
| `provider`, `provider_transaction_id` | string | não | como na versão 1 |
| `settlement` | string | não | **novo**: `pending` ou `settled` |

### `financialtracking.transaction.reconciled`, versão 2

| Campo | Tipo | Nulo | Nota |
|---|---|---|---|
| `transaction_id`, `user_id` | uuid | não | como na versão 1 |
| `amount` | int64 (centavos) | não | **novo**: valor liquidado, com sinal |
| `currency` | string | não | **novo** |
| `occurred_at` | RFC 3339 | não | **novo**: data liquidada |
| `provider_transaction_id` | string | não | **novo**: id da liquidada no provedor |

### `financialtracking.transaction.discarded`, versão 1

| Campo | Tipo | Nulo | Nota |
|---|---|---|---|
| `transaction_id`, `user_id`, `account_id` | uuid | não | |
| `occurred_at` | RFC 3339 | não | quando o descarte foi registrado |

### `openfinance.connection.synced`, versão 1

| Campo | Tipo | Nulo | Nota |
|---|---|---|---|
| `connection_id` | uuid | não | identidade da conexão em OFI |
| `user_id` | uuid | não | o mesmo uuid do usuário nos dois BCs |
| `provider` | string | não | `"pluggy"`; casa com `Source.Provider()` de FT |
| `provider_connection_ref` | string | não | referência opaca do Item. FT precisa dela para pedir as contas à própria porta, e FT já guarda referências do provedor (`Source`), então não vaza nada novo |
| `synced_at` | RFC 3339 | não | `lastUpdatedAt` do provedor |

Idempotência de todos: o `ID` do envelope identifica o fato. O consumidor de `synced` não precisa de tabela de inbox, porque a importação é idempotente pela chave de importação: reentregar só repete leitura.

```ts
// Formas dos payloads, para leitura. Os mappers Go são o contrato.
interface TransactionImportedV2 {
  transaction_id: string; user_id: string; account_id: string;
  provider: string; provider_transaction_id: string;
  settlement: "pending" | "settled";      // novo
}
interface TransactionReconciledV2 {
  transaction_id: string; user_id: string;
  amount: number;                          // novo, centavos com sinal
  currency: string;                        // novo
  occurred_at: string;                     // novo, RFC 3339
  provider_transaction_id: string;         // novo
}
interface TransactionDiscardedV1 {
  transaction_id: string; user_id: string; account_id: string;
  occurred_at: string;
}
interface ConnectionSyncedV1 {
  connection_id: string; user_id: string;
  provider: string; provider_connection_ref: string;
  synced_at: string;
}
```

`established`, `health_changed` e `removed` seguem o molde do `synced` (`connection_id`, `user_id`, `provider`, `occurred_at`, mais `health` e `reason` no `health_changed`).

## 9. A ACL: regras de tradução

### 9.1 Valor

Decimal JSON vira `int64` em centavos sem passar por `float64`. O DTO de fio declara o valor como `json.Number` e o tradutor faz a conversão pela string: parte inteira, ponto, até duas casas. Mais de duas casas, expoente (`1e3`) ou texto inválido viram erro de tradução, que aborta a importação daquela conta. Dado corrompido na fronteira não entra arredondado.

### 9.2 Direção, sinal e liquidação

| Origem | Regra | Resultado na porta |
|---|---|---|
| Transação, qualquer conta | direção pelo `type`: `CREDIT` entra, `DEBIT` sai; valor em módulo | `CREDIT` positivo, `DEBIT` negativo |
| Transação em moeda estrangeira | `amountInAccountCurrency` presente: usa ele, com a moeda da conta | sem `ErrCurrencyMismatch` por compra internacional no cartão |
| `status` da transação | `POSTED` vira `settled`, `PENDING` vira `pending`; outro valor é erro de tradução | `ProviderTransaction.Settlement` |
| Data da transação | passa como vem, em UTC, **sem** recusar futuro: quem decide se o futuro é aceitável é o aggregate, pela liquidação | `ProviderTransaction.OccurredAt` |
| Saldo de conta `BANK` | `balance` como vem | positivo soma ao patrimônio |
| Saldo de conta `CREDIT` | `balance` é a fatura em aberto: inverte | dívida negativa (convenção do spec v1, histórico de 2026-07-04) |
| `AsOf` do saldo | `updatedAt` da conta na Pluggy; ausente vira erro | `ProviderBalance.AsOf` |

Usar `type` mais módulo é correto tanto na convenção da pesquisa (valor com sinal no cartão) quanto na do OAS (cartão normalizado). A sandbox confirma; se divergir, a regra muda num lugar só.

### 9.3 Chave de importação (fatias 2 e 3)

```mermaid
flowchart TD
  T[transação da Pluggy] --> ST{liquidação}
  ST -- pending --> KP["pend: + id da Pluggy"]
  ST -- settled --> Q{providerId presente?}
  Q -- sim --> K1["pid: + providerId"]
  Q -- não --> F["fp: sha256(conta do provedor, dia local, centavos com sinal, descrição normalizada)"]
  F --> O["sufixo com o ordinal entre iguais no mesmo dia"]
```

`providerId` só existe em conector Open Finance regulado, e é o id do banco: estável. Sem ele, o fingerprint usa o dia em `America/Sao_Paulo`, os centavos com sinal e a descrição em minúsculas, sem espaços repetidos. O ordinal separa duas compras iguais no mesmo dia: são indistinguíveis, então importa só a contagem, não qual é a primeira. O ordinal conta só as liquidadas. A chave `pend:` entra na fatia 3; até lá, a fatia 2 só calcula as chaves de liquidada.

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
| 401, ou 403 com `API_KEY_MISSING_OR_INVALID`, depois de renovar o apiKey uma vez | `ErrUnauthorized` | `ErrProviderUnavailable` (credencial do app, não do usuário) | idem no BC |
| 401 no próprio `POST /auth`, sem repetir o login | `ErrUnauthorized` | `ErrProviderUnavailable` | idem no BC |
| 403 com `BALANCE_CONSENT_ERROR` | `ErrConsentRejected` | `ErrConsentExpired` | `needs_reconnect` |
| 403 com outro código (`CLIENT_IP_NOT_ALLOWED`, `FORBIDDEN_INSUFFICIENT_PERMISSIONS`) ou sem código legível | `ErrForbidden` | `ErrProviderUnavailable` (configuração do app, não do usuário) | idem no BC |
| 404 | `ErrNotFound` | `ErrProviderUnavailable` | `ErrConnectionNotFound` |
| 429, 5xx, timeout, conexão que cai no meio do corpo | `ErrRateLimited`, `ErrUnavailable` | `ErrProviderUnavailable` | idem |

O 403 se decide pelo `codeDescription` do corpo, porque a Pluggy usa o mesmo status para chave recusada, consentimento e configuração. No OAS lido em 2026-12-02, `BALANCE_CONSENT_ERROR` é o único código de consentimento de leitura de conta, e só aparece em `GET /accounts/{id}/balance`, que a fatia 1 não chama. Os outros códigos de consentimento em 403 (`PIX_BIOMETRIC_DATA_CONSENT_NOT_AVAILABLE`, `SMART_TRANSFER_DATA_CONSENT_NOT_AVAILABLE`) são de iniciação de pagamento, fora do PR4. O consentimento que cai aparece pela saúde do Item (§9.4), na fatia 4.

O cliente não segue redirecionamento, para a credencial não sair do host configurado, e recusa cursor repetido em `/v2/transactions`, para a listagem sempre terminar. Os dois viram erro sem sentinel: são resposta fora do contrato, não indisponibilidade.

### 9.6 Segredos e configuração

| Variável | Obrigatória | Uso |
|---|---|---|
| `OPENFINANCE_PROVIDER` | sim | `mock` ou `pluggy`. Os alvos `make run*` passam `mock` |
| `PLUGGY_CLIENT_ID`, `PLUGGY_CLIENT_SECRET` | com `pluggy` | nunca em arquivo versionado; o autor exporta no shell |
| `PLUGGY_BASE_URL` | não | default `https://api.pluggy.ai`; o teste aponta para o `httptest.Server` |
| `PLUGGY_WEBHOOK_SECRET` | com webhook (fatia 6) | comparado com `crypto/subtle` |

Nenhuma credencial real entra em teste: todo teste do cliente e dos tradutores roda contra `httptest.Server` com JSON de fixture escrito à mão a partir do OAS.

## 10. Fatiamento em PRs

Uma PR por vez, a seguinte depois do merge da anterior. O teto de 20 arquivos não vale neste repositório, mas cada fatia cabe numa sessão de revisão. A decisão 3 acrescentou a fatia 3 (pendente e conciliação) e empurrou as seguintes uma posição.

```mermaid
flowchart LR
  F1["1. Cliente Pluggy + ACL de FT<br/>~15 arquivos<br/>depende de: nada"] --> F2["2. Importação idempotente<br/>~10 arquivos + migration<br/>depende de: 1"]
  F2 --> F3["3. Pendente e conciliação<br/>~14 arquivos + migration<br/>depende de: 2, P1 e P2"]:::novo
  F3 --> F4["4. BC Open Finance Integration<br/>~25 arquivos + Ent gerado<br/>depende de: 1"]
  F4 --> F5["5. Refresh + FT reage ao synced<br/>~14 arquivos<br/>depende de: 3 e 4"]
  F5 --> F6["6. Webhook<br/>~10 arquivos + migration<br/>depende de: 5"]
  classDef novo fill:#fde68a,stroke:#b45309
```

| Fatia | Entra | Fica fora | Pronto quando |
|---|---|---|---|
| 1 | `platform/pluggy` (auth, apiKey, contas, transações com cursor, erros); `pluggyprovider` implementando a porta existente, já traduzindo `status` para `Settlement`; campo `Settlement` na porta; `ImportFromProvider` importa só `settled` até a fatia 3 (guarda explícita, com teste); `OPENFINANCE_PROVIDER` e `PLUGGY_*` no config e no composition root | idempotência, pendente no domínio, conexão, descoberta de contas, webhook | testes com `httptest` verdes; `make run` com `mock` igual a hoje; com `pluggy`, `POST /v1/transactions/import` funciona para uma conta cujo `Source` aponte para uma conta da sandbox |
| 2 | `ImportKey` na porta e no `ExternalRef`; chaves `pid:` e `fp:` no `pluggyprovider`; chave determinística no mock; `ImportedKeys` no repositório; coluna, índice parcial e backfill; janela por dia local; `import _ "time/tzdata"` | chave `pend:` | importar duas vezes a mesma janela não duplica (teste de integração) |
| 3 | VO `Settlement`; regra de data por liquidação; `Settle`, `RevisePending`, `Discard`; `MarkReconciled` não exportado; eventos `imported` v2, `reconciled` v2, `discarded` v1 com mappers; chave `pend:`; `PendingOf`; cascata da §7.4 no `ImportFromProvider`, sem a guarda da fatia 1; janela pela pendente mais antiga; coluna `settlement` com CHECK; extrato com `settlement` na saída e sem descartadas; pendente com data futura no mock | categoria herdada pela liquidada de id novo | pendente futura não aborta; pendente que liquida vira a mesma transação, com a categoria; pendente que some é descartada; tudo sem duplicar em reimportação |
| 4 | BC novo: aggregate, VOs, eventos, Snapshot, portas; `pluggygateway` (connect token, `GET /items`); schema Ent, migration e alvos do Makefile do BC; `POST /v1/connections/consent-token`, `POST /v1/connections`, `GET /v1/connections`; mapper do `established` | refresh, webhook, reconexão | conectar pela sandbox cria a conexão com a saúde certa |
| 5 | `RecordProviderStatus` com `Synced` e `HealthChanged`; `POST /v1/connections/:id/refresh`; porta `AccountCatalog`; `FindBySource`; `SyncConnection`; assinante de FT registrado no `outbox.go` | webhook | conectar e dar refresh traz contas, transações (pendentes inclusive) e saldo, uma vez só |
| 6 | `POST /webhooks/pluggy`, segredo, inbox `provider_notifications`, `MarkRemoved`; roteiro para registrar o webhook com `POST /webhooks` | eventos `transactions/*` | evento repetido não processa duas vezes; segredo errado dá 401 |

## 11. Fatia 1 em detalhe

O que mudou com a decisão 3: a fatia 1 não descarta mais a pendente no tradutor. Ela traduz o `status` para o campo novo `Settlement` da porta, deixa a data futura passar, e a pendente só é segurada no use case, por uma guarda que a fatia 3 remove. Assim a ACL nasce completa e a fatia 3 mexe só no domínio e na aplicação.

### O que o Engenheiro monta

| Arquivo | Conteúdo |
|---|---|
| `internal/platform/pluggy/client.go` | `Config`, `Client`, `New`, e um `do(ctx, method, path, body, out)` que monta a requisição, põe `X-API-KEY`, decodifica com `json.Decoder.UseNumber()` e classifica o status. `http.Client` com `Timeout` explícito (o default do Go não tem timeout) |
| `internal/platform/pluggy/wire.go` | `Account` e `Transaction` de fio, só os campos usados (inclusive `status`, `providerId`, `amountInAccountCurrency`), valores como `json.Number`, ponteiro onde o OAS diz `null` |
| `internal/platform/pluggy/errors.go` | sentinels da §9.5 e a função que classifica o status HTTP |
| `internal/platform/pluggy/accounts.go` | `GetAccount`: modelo pronto de chamada simples, para o autor copiar o desenho |
| `internal/platform/pluggy/apikey.go` | o tipo `apiKeySource` com os campos (`sync.Mutex`, chave, validade) e as assinaturas; corpo em TODO |
| `internal/platform/pluggy/transactions.go` | assinatura de `ListTransactions(ctx, accountID, dateFrom)`, sem `dateTo`; corpo em TODO |
| `internal/financialtracking/domain/openfinance/provider.go` | campo `Settlement string` em `ProviderTransaction`, com o vocabulário `pending` e `settled` documentado na porta |
| `internal/financialtracking/adapter/openfinance/mockprovider/mock_provider.go` | devolve `settled` em todas, para não mudar o comportamento de hoje |
| `internal/financialtracking/application/import_from_provider.go` e teste | guarda que importa só `settled`, com o teste "pendente não é importada nesta fatia" |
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
| 2 | `pluggyprovider/translate.go`: `toProviderTransaction` e `toProviderBalance` | direção pelo `type`, módulo do valor, `amountInAccountCurrency`, `status` para `Settlement` (desconhecido é erro), data passando sem filtro de futuro, fatura de cartão negativa, `AsOf` | `switch` sem fallthrough e com `default` que devolve erro, ponteiro para campo anulável, valor zero de `time.Time` |
| 3 | `platform/pluggy/transactions.go`: corpo de `ListTransactions` | seguir `next` até `null`, acumulando resultados e parando se o `ctx` for cancelado | `for` como único laço, `append` e capacidade, `ctx.Err()`, `url.Values` |
| 4 | `platform/pluggy/apikey.go`: `current(ctx)` e `invalidate(refused)` | devolver o apiKey em cache, renovar com `POST /auth` quando faltar ou passar de ~110 min, e no `do` renovar uma vez só depois de a chave ser recusada (§9.5) | `sync.Mutex` com `defer Unlock`, receptor ponteiro, por que o mutex não pode ser copiado (`go vet` avisa) |

### Testes que guiam os TODO

| Teste | Prova |
|---|---|
| `centsFrom`: `"1500"`→150000, `"75.5"`→7550, `"-42.31"`→-4231, `"0.001"` erro, `"1e3"` erro, `""` erro | TODO 1, §9.1 |
| `DEBIT` de 10.00 vira -1000; `CREDIT` vira +1000; cartão com valor negativo e `type=CREDIT` vira + | TODO 2, §9.2 |
| `POSTED` vira `settled`; `PENDING` vira `pending`; `status` desconhecido devolve erro | TODO 2, decisão 3 |
| `PENDING` com data 30 dias à frente sai traduzida, com a data intacta | TODO 2: o futuro é decisão do aggregate |
| compra em USD com `amountInAccountCurrency` sai em BRL | TODO 2 |
| saldo de `CREDIT` 500.00 vira -50000; `updatedAt` ausente dá erro | TODO 2 |
| cursor: o servidor falso devolve três páginas; o cliente faz três chamadas e junta tudo; `ctx` cancelado para no meio; a URL não leva `dateTo` | TODO 3 |
| duas chamadas seguidas fazem um `POST /auth` só; chave recusada (§9.5) renova uma vez e repete; segunda recusa devolve `ErrUnauthorized` | TODO 4 |
| 429 e 503 viram `openfinance.ErrProviderUnavailable` | §9.5 (pronto pelo Engenheiro) |
| `ImportFromProvider` com uma `settled` e uma `pending` grava só a `settled` | guarda da fatia 1 (pronto pelo Engenheiro) |

## 12. Decisões do autor e perguntas abertas

### Decisões de 2026-12-01

| # | Pergunta | Decisão | Onde está na spec |
|---|---|---|---|
| 1 | Onde mora o cliente HTTP da Pluggy | `internal/platform/pluggy`, com um tradutor em cada contexto | D1, §5 |
| 2 | Chave de idempotência | `providerId` quando existe, senão fingerprint com ordinal no dia local, com índice único parcial | D5, §9.3 |
| 3 | Pendente entra no PR4 | **Sim, com conciliação de pendente para liquidada**, contra a recomendação da primeira versão | D4, §6, §7.4, §8, fatia 3 |
| 4 | Sincronização local | refresh manual na fatia 5, webhook na fatia 6, túnel só para testar | D11, §7.2, §7.3 |

### Perguntas abertas pela decisão 3

As duas travam só a fatia 3. As fatias 1 e 2 podem andar.

**P1. Onde mora a pendente com data futura?**
1. Na própria `Transaction`, com o VO `Settlement`, e a regra de data passando a ser "futuro só para pendente". Custo: revisa a decisão de 2026-07-07 só para a pendente; um aggregate, uma tabela, um caminho de conciliação. **Recomendo**: a conciliação vira um método do root (`Settle`) e vale igual para a compra pendente no cartão e para o pagamento agendado.
2. Num aggregate próprio de lançamento agendado (o "conceito próprio" que a decisão de 2026-07-07 previa), e só a pendente com data passada vira `Transaction`. Custo: aggregate, tabela, repositório e mapper novos, e dois caminhos de conciliação (agendado para transação, entre aggregates; pendente para liquidada, dentro do aggregate). Mais uma fatia, por volta de 2 pontos.
3. A pendente com data passada entra como `Transaction`; a com data futura não entra até liquidar. Custo: o pagamento agendado fica invisível até o dia; é a decisão 3 cumprida pela metade.

**P2. Como casar a pendente com a liquidada?**
1. Seguir os ids que a Pluggy mantém: a pendente é guardada pela chave `pend:` + id da Pluggy, a liquidada que chega com o mesmo id concilia, e a pendente que some da Pluggy é descartada. **Recomendo**: a Pluggy já faz o casamento por valor e data do lado dela; repetir aqui arrisca casar duas compras iguais. Custo: quando a liquidada vem com id novo, a categoria dada à pendente se perde.
2. Além dos ids, casar no nosso lado por valor e data, numa janela de alguns dias, antes de descartar. Custo: regra de proximidade para manter e risco de casar errado duas compras iguais no mesmo período; preserva a categoria em mais casos.
3. Casar só pelo `providerId`. Custo: em conector não regulado, toda pendente que liquida vira descartada mais nova, e a categoria sempre se perde.

## 13. Fora do PR4

| Item | Por que fica para depois |
|---|---|
| Reconexão (connect token com `itemId`) e MFA | o estado `needs_reconnect` já é registrado; a tela e o fluxo de update vêm depois |
| `transactions/updated` e `transactions/deleted` | a importação periódica já pega liquidação e sumiço da pendente; editar ou apagar a liquidada na origem pede regra própria |
| Herdar a categoria quando a liquidada vem com id novo | depende de casamento por valor e data (P2, opção 2) |
| Prova de dono do Item (D8) | o OAS não expõe `clientUserId` no Item; o webhook `item/created` traz, e entra quando houver mais de um usuário |
| Reação de FT a `connection.removed` (arquivar contas) | decisão de produto: apagar histórico ou só parar de importar |
| Faturas, investimentos, identidade | outros produtos da Pluggy, fora do gestor de gastos |
| Backoff respeitando `RateLimit-Reset` | o retry do River cobre o volume de um usuário |
| `DELETE /items/{id}` pelo app | ação irreversível na Pluggy; pede confirmação de produto |

## 14. Estratégia de testes

| Nível | O quê | Ferramenta |
|---|---|---|
| Unidade | tradutores, chave de importação, transições de `Settlement` (`Settle`, `RevisePending`, `Discard` e as recusas), data futura aceita só para pendente, transições de `Health`, eventos sem repetição | `testing`, testes de tabela |
| Borda HTTP de saída | cliente Pluggy contra servidor falso: auth, cache, 401, cursor, 429 | `httptest.Server` |
| Borda HTTP de entrada | handlers de conexão e webhook (segredo, 401, 200); extrato com `settlement` | `httptest.NewRecorder` com Gin |
| Integração | idempotência da importação; cascata da §7.4 em três sincronizações seguidas (pendente entra, liquida, outra some); unicidade `(provider, ref)`; inbox do webhook; fluxo `synced` até as transações gravadas | build tag `integration`, Postgres real |
| Contrato com a Pluggy | sinal do cartão, forma do `next`, `updatedAt` da conta, pendente futura vindo sem `dateTo`, id mantido quando a pendente liquida | uma rodada manual do autor na sandbox, com as credenciais dele no shell; nenhuma vai para arquivo |

## 15. Histórico

| Data | Mudança |
|---|---|
| 2026-12-01 | Proposta inicial. OAS público lido para resolver os pontos "a verificar" da pesquisa: cursor resolvido, e cinco divergências registradas na §2. Quatro perguntas abertas na §12. |
| 2026-12-01 | Decisões do autor incorporadas. Decisões 1, 2 e 4 como recomendado. Decisão 3, contra a recomendação: a pendente entra no PR4, com conciliação. Desenho novo da pendente (§6, §7.4, §8, §9.2, §9.3), fatia 3 nova e fatias seguintes renumeradas (4 a 6). A fatia 1 passa a traduzir `status` para `Settlement` e a deixar a data futura passar, com a pendente segurada no use case até a fatia 3. Duas perguntas abertas (P1 e P2), que travam só a fatia 3. |
| 2026-12-02 | §9.5 ajustada depois da revisão da fatia 1. O 403 passa a ser decidido pelo `codeDescription`: a API pública responde 403 `API_KEY_MISSING_OR_INVALID`, e não 401, quando a chave falta. Entra o sentinel `ErrForbidden` para o 403 que não é de chave nem de consentimento. Corpo interrompido conta como indisponibilidade. Registrados a recusa de redirecionamento e de cursor repetido. A sandbox ainda confirma o status da chave expirada. |
