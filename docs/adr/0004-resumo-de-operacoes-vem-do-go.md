# O resumo do que foi salvo vem do Go, não do texto da IA

Cada resposta a uma interação com IA tem duas partes: o texto conversacional gerado pelo serviço Python e um resumo estruturado do que foi salvo, está pendente ou falhou, montado pelo Go a partir das operações que ele próprio registrou naquela execução, com os botões de reversão e aprovação. O texto da IA é instruído a não afirmar gravações. Assim, "não anunciar sucesso antes da confirmação" é garantido por código e testável de forma convencional, em vez de depender de um guardrail probabilístico; se a IA falhar ou expirar no meio, o resumo continua correto.

## Considered Options

- A IA escreve a resposta inteira: mais natural, mas só evals poderiam detectar uma alegação falsa de gravação.
