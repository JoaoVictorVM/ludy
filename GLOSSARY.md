# Ludy

Diário pessoal de jogos conduzido por conversa no Telegram: biblioteca, experiências de jogo, reviews e recomendações de uma única pessoa por instalação.

## Biblioteca

**Jogo**:
Um título identificado, vindo do catálogo da IGDB ou criado manualmente quando não encontrado.
_Avoid_: Game, título (como entidade)

**Entrada da biblioteca**:
O vínculo único entre o usuário e um jogo, ao qual se prendem acessos, desejos, intenções e jogatinas.
_Avoid_: Item da coleção

**Desejo de compra**:
A vontade declarada de comprar um jogo, que pode ser resolvida (comprou) ou cancelada.
_Avoid_: Wishlist, lista de desejos

**Intenção de jogar**:
A vontade declarada de jogar um jogo, independente de possuí-lo ou ter acesso a ele, que pode ser resolvida (começou a jogar) ou cancelada.
_Avoid_: Backlog, "quero jogar" como posse

**Resolver** (desejo ou intenção):
Marcar um desejo de compra ou intenção de jogar como atendido, preservando o registro; acontece ao ganhar um acesso próprio ou ao começar uma jogatina, respectivamente.
_Avoid_: Remover, concluir

**Acesso**:
Uma forma pela qual o usuário pode jogar um jogo: própria, por assinatura ou por empréstimo. Encerrar um acesso não apaga nada.
_Avoid_: Posse como conceito separado

**Acesso próprio**:
Um acesso do tipo próprio; "possuir um jogo" significa ter ao menos um acesso próprio ativo.
_Avoid_: Posse, cópia (como entidade)

**Vinculação**:
Dizer a qual jogo da IGDB corresponde um registro manual, que passa a ser esse jogo com todos os seus registros. Se o jogo já tem uma entrada na biblioteca, é uma fusão.
_Avoid_: Importar, converter

**Fusão**:
Unir duas entradas da biblioteca que se revelaram o mesmo jogo (por exemplo, um registro manual e o da IGDB); as jogatinas convivem sem se misturar e uma das entradas deixa de existir, por isso exige aprovação.
_Avoid_: Mesclar jogatinas, deduplicar

**Coleção**:
Os jogos com ao menos um acesso próprio ativo; uma visão derivada, não uma lista mantida à parte.

## Experiência de jogo

**Jogatina**:
Uma experiência contínua de jogar um jogo, do início ao fim ou abandono, com histórico, nota, anotações e review próprios.
_Avoid_: Campanha, run, playthrough, experiência

**Retomada**:
Voltar a jogar dentro de uma jogatina existente.

**Rejogada**:
Começar uma nova jogatina de um jogo já jogado; não altera as anteriores.
_Avoid_: Replay, nova campanha

**Pausada**:
Estado de uma jogatina interrompida com intenção de voltar.

**Abandonada**:
Estado de uma jogatina interrompida sem intenção de voltar; ainda pode ser retomada se o usuário quiser.

**Encerrada**:
Estado de uma jogatina que o usuário deixou de jogar por ter chegado aonde queria, com ou sem marco de conclusão.
_Avoid_: Concluída, zerada (esses são marcos, não estados)

**Jogatina aberta**:
Uma jogatina jogando ou pausada; cada jogo tem no máximo uma.

**Nota**:
A avaliação numérica do usuário sobre uma jogatina, de 0 a 10 em passos de meio ponto, com histórico de alterações.
_Avoid_: Avaliação, score, rating; "nota" para texto livre

**Anotação**:
Qualquer texto livre do usuário sobre um jogo ou jogatina: impressão, progresso, motivo de pausa.
_Avoid_: Nota, impressão (como entidade), comentário

**Marco**:
Um feito registrado numa jogatina, como conclusão, platina ou 100%, com data apenas quando conhecida. Não encerra a jogatina.

**Sessão**:
Um período de jogo informado ("joguei duas horas hoje").

**Total declarado**:
O tempo acumulado que o usuário afirma ter num momento ("estou com 30 horas"). Não é uma sessão.

## Reviews

**Review**:
O texto de opinião do usuário sobre uma jogatina; existe no máximo uma por jogatina.

**Versão da review**:
Um estado do texto de uma review, preservado ao ser substituído; a IA só propõe versões, nunca as torna atuais sozinha.

## Recomendação

**Recomendação**:
Opções ordenadas por adequação ao pedido e ao histórico.

**Sorteio**:
Escolha aleatória entre candidatos elegíveis aos filtros pedidos.

## Operação

**Ação pendente**:
Uma operação preparada que só executa após aprovação explícita do usuário, vinculada a alvo e argumentos específicos.
_Avoid_: Confirmação (quando se trata de esclarecimento)

**Reversão**:
Desfazer o que uma interação registrou, restaurando o estado anterior, enquanto nada depende disso e dentro do prazo; não é uma exclusão e não exige aprovação.
_Avoid_: Desfazer (quando o alvo já tem dependências: aí é exclusão)

**Exclusão**:
Remover um registro do diário; sempre passa por uma ação pendente.

**Esclarecimento**:
Uma pergunta para resolver ambiguidade (qual jogo, qual jogatina); nunca autoriza a operação.

**Instruções personalizadas**:
Texto em Markdown do usuário que define padrões de comportamento da IA, sem conceder permissões.
_Avoid_: Regras (no código), prompt do usuário
