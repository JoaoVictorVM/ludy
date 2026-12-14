# SQL explícito com pgx, sqlc e goose, sem ORM

O backend Go acessa o PostgreSQL com `pgx`, consultas SQL escritas à mão e compiladas para código tipado pelo `sqlc`, e migrações versionadas com `goose`. As regras do domínio dependem de transações por intenção e de constraints do banco (uma jogatina aberta por jogo, unicidade usuário/jogo e review/jogatina); com SQL explícito, essas garantias ficam visíveis nas migrações e nas consultas, em vez de escondidas no comportamento de um ORM.

## Considered Options

- GORM ou ent: menos SQL para escrever, mas transações, locks e constraints parciais ficam menos explícitos e mais difíceis de revisar.
