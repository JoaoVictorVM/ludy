# Trabalho assíncrono com River sobre o próprio PostgreSQL

Envio de mensagens pelo outbox, expiração de ações pendentes e reversões, limpeza por retenção e atualização do cache da IGDB rodam como jobs do River, uma fila em Go que usa o PostgreSQL já existente. Assim a instalação mínima continua com três containers, os jobs podem ser criados na mesma transação que as alterações do domínio, e tentativas, agendamento e recuperação de jobs travados não precisam ser escritos do zero.

## Considered Options

- Redis ou NATS: infraestrutura extra contrária à instalação mínima do PRD.
- Worker próprio com `SELECT … FOR UPDATE SKIP LOCKED`: sem dependência, mas reescreve tentativas, agendamento e recuperação.
