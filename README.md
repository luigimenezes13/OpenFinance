# Financial Manager

Gestor de gastos pessoais integrado ao Open Finance brasileiro, escrito em Go.

| Pasta | O que é |
|---|---|
| [`src/`](src/) | A versão atual, com a biblioteca padrão de Go e poucas camadas. |
| [`deprecated/`](deprecated/) | A primeira versão, completa e funcionando: código, migrations, documentação e histórico de decisões. |

## Como rodar

```sh
cd src
make migrate
make run-devauth
```

Os outros comandos, as variáveis de ambiente e as rotas estão no [README de `src/`](src/README.md).

## Cuidado: as duas versões usam o mesmo banco

O `financial_manager` local é um só. Dentro de `deprecated/`, dois comandos **apagam esse banco**, com os dados que o `src/` gravou:

- `make migrate-apply`
- `make db-reset`

Para aplicar migrations sem perder nada, use `make migrate`, dentro de `src/`.

## Por que há duas versões

A primeira versão é também um estudo de Domain-Driven Design e Clean Architecture em Go. Esse estudo está inteiro em `deprecated/`, com os diagramas e as decisões.

O `src/` não segue aquele desenho, de propósito. Ele é uma API de um serviço só, com um banco e um provedor, e as camadas, as interfaces e o outbox custavam mais código do que protegiam. Em Go, o caminho comum é começar com tipos concretos e pacotes por assunto, e criar a abstração quando aparece o segundo uso. No `src/`, a única interface do produto é a do provedor de Open Finance, que tem dois: o mock e a Pluggy.

As rotas, o banco e as regras de negócio são os mesmos. O CI compara as respostas das duas versões enquanto `deprecated/` existir.
