# Financial Manager

Gestor de gastos pessoais integrado ao Open Finance brasileiro, escrito em Go.

O projeto está sendo reescrito. Por isso, o repositório tem duas partes:

| Pasta | O que é |
|---|---|
| [`deprecated/`](deprecated/) | A primeira versão, completa e funcionando: código, migrations, documentação e histórico de decisões. |
| `src/` | A nova versão, com práticas de Go mais simples. Entra na próxima PR. |

## Por que o código foi para `deprecated/`

A nova versão nasce ao lado da antiga, e não por cima dela. Assim dá para comparar as duas e provar que respondem igual. O código foi movido sem alteração, e o CI continua compilando e testando tudo a partir da pasta nova.

## Como rodar a versão atual

```sh
cd deprecated
make test
```

Os outros comandos, as variáveis de ambiente e os endpoints estão no [README de `deprecated/`](deprecated/README.md). Todos rodam de dentro da pasta.
