# Ferramentas chamadas pelo serviço de IA usam um token de execução, fora da fila do usuário

O Go processa as mensagens de cada usuário em ordem e, durante uma interação, espera o serviço Python, que por sua vez chama ferramentas no Go. Se essas chamadas entrassem na fila do usuário, a interação esperaria a si mesma. Por isso o Go cria, a cada chamada ao Python, uma execução (`run_id`) com um token de curta duração: as chamadas de ferramenta apresentam esse token, não passam pela fila, e o Go deriva dele a identidade do usuário e o escopo de ferramentas permitido no fluxo. O Python nunca informa qual usuário representa; quando a execução termina, o token deixa de valer.

## Considered Options

- Chamadas de ferramenta como mensagens comuns na fila do usuário: causa deadlock.
- Python informando o usuário em cada chamada com uma credencial de serviço fixa: permite que um erro ou injeção no lado da IA aja em nome de qualquer usuário ou fora do fluxo.
