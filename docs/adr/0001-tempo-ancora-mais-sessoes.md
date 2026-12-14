# Tempo de jogo: total declarado como âncora mais sessões posteriores

O usuário informa tempo de duas formas que não podem ser somadas: sessões ("joguei 2h hoje") e totais declarados ("estou com 30h"). O tempo exibido de uma jogatina é o total declarado mais recente somado às sessões com data posterior a ele; sessões anteriores à âncora já estão contidas nela e não somam. Sem nenhum total declarado, o tempo é a soma das sessões e é sempre apresentado como parcial (mínimo conhecido), nunca como tempo completo.

## Consequences

- Sessões e totais declarados ficam em registros separados e ambos guardam data do acontecimento.
- Sessões sem data conhecida precisam de uma regra própria na especificação (provisoriamente: tratar pela data de registro).
