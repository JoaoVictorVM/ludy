# Ludy — Product Requirements Document

> Seu diário de jogos, uma conversa por vez.

Este documento consolida as definições acordadas para o Ludy. Está escrito em português e reúne requisitos de produto e decisões de arquitetura já aceitas. Não substitui a futura especificação técnica dos contratos, tipos, índices, bibliotecas e valores de limites. Decisões ainda não tomadas estão explicitamente identificadas; propostas exemplificativas não são apresentadas como implementações existentes.

## 1. Visão e objetivos

Ludy é um assistente pessoal de jogos pelo Telegram. Permite organizar uma biblioteca, registrar experiências e progresso por conversa, consultar o histórico, escolher o próximo jogo e construir reviews com assistência opcional de IA.

O projeto será open source, utilizado pelo autor e por amigos, e também fará parte de um portfólio que demonstra engenharia de software e engenharia de IA aplicada. O objetivo é entregar um produto realmente útil, com funcionamento confiável e qualidade mensurável, sem acrescentar ferramentas apenas para exibi-las no portfólio.

O público inicial é composto por pessoas que desejam manter seu próprio diário de jogos e podem instalar a aplicação com instruções guiadas. A instalação será pessoal: cada pessoa executa sua própria cópia e fornece suas credenciais.

Os objetivos são:

- Reduzir o esforço para registrar informações enquanto se joga.
- Preservar experiências e mudanças de opinião, inclusive ao rejogar.
- Transformar o histórico em consultas e recomendações úteis.
- Ajudar o usuário a expressar sua própria opinião em reviews.
- Permitir instalação, atualização, exportação e recuperação dos dados de maneira documentada.
- Demonstrar comportamento da IA por avaliações reproduzíveis, controles de execução e observabilidade.

## 2. Versões e escopo

### 2.1. Versão 1.0 — MVP completo

Todo o escopo aprovado neste documento integra o MVP/v1.0, exceto as funcionalidades explicitamente reservadas às versões posteriores. Não haverá outro recorte funcional de MVP dentro desta definição. A implementação pode ser organizada em etapas, mas etapas não removem requisitos da v1.0.

Inclui:

- Interação por texto, comandos e botões no Telegram.
- Instalação pessoal self-hosted com Docker Compose e configuração centralizada.
- Biblioteca, coleção, desejos de compra, intenção de jogar e formas de acesso.
- Catálogo integrado à IGDB e registros manuais quando necessário.
- Jogatinas independentes, progresso, marcos, sessões opcionais e impressões.
- Notas pessoais, reviews por jogatina, versões e comparações.
- Recomendações e sorteios com filtros e estimativas de duração.
- Instruções personalizadas opcionais em Markdown.
- Aprovação humana para operações definidas na política do produto.
- Exportação, backup e restauração.
- Backend Go, serviço de IA Python e PostgreSQL.
- Harness, guardrails, avaliações, prompts versionados e instrumentação.
- Integração opcional com Langfuse.
- Documentação, testes, releases e publicação de resultados medidos.

### 2.2. Versão 1.1 — Preços

Comparação de preços, acompanhamento de promoções e alertas de queda de preço. Fontes, lojas, regiões, frequência e regras dos alertas serão definidos depois. Não há integração de preços na v1.0.

### 2.3. Versão 1.2 — Voz

Receber mensagens de voz, transcrever e interpretar pedidos usando o mesmo fluxo de mensagens textuais. A funcionalidade foi discutida e posteriormente adiada explicitamente para a v1.2.

Direção já discutida para essa versão:

- Usar transcrição por API com credenciais do instalador; reutilizar o provedor configurado quando compatível ou permitir configuração separada.
- Recurso opcional: texto e comandos continuam funcionando sem transcrição.
- Permitir alternar voz e texto em uma conversa, inclusive nas entrevistas de review.
- Validar duração e tamanho, com limites a definir.
- Utilizar catálogo e contexto para esclarecer nomes transcritos incorretamente.
- Manter a transcrição disponível para correção e preservar detalhes úteis.
- Apagar o arquivo temporário do backend após processamento; isso não apaga o áudio original do Telegram.
- Medir transcrição e interpretação separadamente no consumo.
- Transcrição local é uma alternativa futura, não um compromisso da v1.2.

## 3. Princípios de experiência

### 3.1. Registro incremental e opcional

O usuário informa o que quiser, quando quiser. Não precisa preencher uma ficha, informar horas, dar nota, responder a todas as perguntas ou concluir uma review.

“Comecei Hades” é um registro válido sem plataforma, tempo ou nota. O bot solicita apenas a identificação necessária para não associar informações ao jogo ou à jogatina errados.

Ausência de informação não representa zero, reprovação ou uma data presumida. Datas desconhecidas permanecem desconhecidas.

### 3.2. Contexto e esclarecimento

- Usar contexto recente para referências como “esse jogo”, quando inequívocas.
- Perguntar diante de ambiguidade relevante, como título, edição ou campanha.
- Diferenciar esclarecimento de aprovação: identificar qual jogatina excluir não autoriza a exclusão.
- Perguntas complementares são convites; um registro já confirmado não depende de respondê-las.
- Exibir o que foi registrado e oferecer correção ou desfazer quando aplicável.

### 3.3. Datas e localização

- Português é o idioma inicial da experiência e dos casos principais de avaliação.
- Fuso padrão: `America/Sao_Paulo`, configurável na instalação.
- O padrão não pressupõe que todo o Brasil tenha o mesmo fuso.
- “Ontem” é interpretado no fuso configurado.
- Separar a data do acontecimento da data em que o usuário informou o fato.
- “Já zerei esse jogo” não autoriza inventar uma data de conclusão.

### 3.4. Spoilers

- Evitar spoilers por padrão nas recomendações e perguntas.
- Permitir preferência explícita sobre spoilers.
- Ter concluído um jogo não autoriza automaticamente revelar spoilers em uma review destinada a outras pessoas.

### 3.5. Pedidos com múltiplas ações

Uma mensagem pode conter várias intenções. O bot deve separar o que foi salvo, o que aguarda esclarecimento e o que aguarda aprovação.

Exemplo: “Zerei Hades, dá nota 9 e apaga aquela anotação.” Os registros claros podem ser executados, enquanto a exclusão permanece pendente. Alterações que formam uma unidade lógica devem ser transacionais; a especificação definirá essas unidades sem bloquear ações independentes por uma aprovação não relacionada.

## 4. Interface no Telegram

### 4.1. Canais de interação

- Mensagens livres para pedidos e registros naturais.
- Comandos para acesso direto e previsível.
- Botões e menus para seleção, filtros, esclarecimentos e aprovações.
- Respostas podem apresentar capas, nomes, descrições e opções de ação.

Comandos e IA usam as mesmas operações e regras do backend. Comandos determinísticos não precisam chamar a IA; comandos de review ou recomendação personalizada podem precisar dela.

### 4.2. Comandos propostos

Os nomes abaixo são a base acordada; parâmetros, menus e textos exatos serão detalhados na especificação.

| Comando | Objetivo |
|---|---|
| `/jogos` | Consultar e filtrar a biblioteca |
| `/registrar` | Registrar acontecimentos por fluxo guiado |
| `/estatisticas` | Consultar estatísticas do histórico |
| `/recomendar` | Solicitar recomendações |
| `/review` | Criar, continuar, consultar ou trabalhar uma review |
| `/config` | Gerenciar preferências de uso |
| `/regras` | Gerenciar instruções personalizadas |
| `/ajuda` | Explicar comandos e capacidades |

Consultas incluem jogos concluídos no ano, RPGs na lista, coleção, desejos de compra e jogos possuídos ainda não iniciados. Estatísticas devem distinguir dados conhecidos de dados ausentes ou parciais.

## 5. Catálogo e identificação dos jogos

### 5.1. IGDB

A IGDB será a fonte inicial para identidade, capas, descrições, gêneros, temas, plataformas, jogos similares e estimativas de duração quando disponíveis. O acesso usa credenciais vinculadas à Twitch fornecidas pelo instalador.

- Usar identificadores externos para evitar depender apenas de nomes.
- Guardar temporariamente metadados para reduzir consultas repetidas.
- Respeitar os limites da integração e tratar indisponibilidade e dados ausentes.
- Não assumir cobertura completa ou disponibilidade de todos os campos.
- Preservar os dados pessoais independentemente da atualização de metadados externos.

### 5.2. Ambiguidades e registros manuais

- Apresentar opções para jogos homônimos, remakes, remasters e edições ambíguas.
- Permitir registro manual mínimo quando o jogo não for encontrado.
- Permitir vinculação posterior à IGDB, preservando registros e evitando duplicações.
- Não inventar dados de catálogo para completar campos ausentes.

### 5.3. Pesquisa das reviews

A pesquisa para reviews fica limitada à IGDB e aos registros do usuário. Não haverá busca na web nem consulta a análises externas na v1.0. Quando os metadados forem insuficientes, a IA pode fazer perguntas gerais ou pedir contexto, sem afirmar mecânicas ou características não sustentadas pelos dados.

### 5.4. Duração

Usar os dados de tempo de conclusão da IGDB quando disponíveis, distinguindo história, história com extras e conclusão completa. Guardar fonte, modalidade, quantidade de contribuições quando disponível e data de atualização.

HowLongToBeat foi considerado, mas não é uma dependência ou integração aprovada para a v1.0. A cobertura da IGDB deve ser verificada durante a implementação.

## 6. Biblioteca, coleção e acesso

Separar quatro conceitos:

1. Possuir um jogo.
2. Desejar comprar um jogo.
3. Pretender jogar um jogo.
4. Ter acesso a um jogo sem possuí-lo.

Esses conceitos podem coexistir. Ter terminado um jogo emprestado não significa possuí-lo; jogar por assinatura não elimina um desejo de compra.

### 6.1. Exemplos de interpretação

| Mensagem | Resultado |
|---|---|
| “Comprei Hades” | Adicionar à coleção |
| “Quero comprar Hollow Knight” | Criar desejo de compra |
| “Quero jogar Sekiro” | Registrar intenção de jogar, sem inferir compra ou posse |
| “Comecei Hades” | Abrir jogatina, sem inferir compra |
| “Comprei aquele Hollow Knight que eu queria” | Adicionar acesso próprio e resolver o desejo correspondente |
| “Talvez eu compre Hades” | Não registrar uma compra realizada |

### 6.2. Formas de acesso

- Próprio.
- Por assinatura.
- Emprestado.

Plataforma, loja, serviço, formato, pessoa que emprestou e prazo são opcionais. É possível ter várias cópias ou acessos do mesmo jogo em plataformas distintas.

Encerrar um acesso, devolver uma cópia ou cancelar uma assinatura não apaga jogatinas, notas ou reviews. Desejos de compra podem ser resolvidos ou cancelados, preservando a distinção entre os estados.

O registro é manual por interação do usuário. Informar “assino Game Pass” não implica sincronizar ou conhecer automaticamente todo o catálogo. Integrações automáticas com lojas e assinaturas não foram incluídas na v1.0.

## 7. Jogatinas e diário

### 7.1. Jogatinas independentes

Cada experiência/campanha pode ter histórico, plataforma, datas, tempo, impressões e avaliação próprios.

- Retomar continua uma jogatina existente.
- Rejogar cria uma nova jogatina.
- “Voltei a jogar” exige esclarecimento se o contexto não resolver essa diferença.
- Uma nova campanha não sobrescreve a anterior.
- Não presumir que sempre haverá apenas uma jogatina relevante; esclarecer a associação quando necessário.

### 7.2. Estado e marcos

Estados incluem jogando, pausado e abandonado. Intenção de jogar pertence à biblioteca. Conclusão, platina e 100% são marcos preservados com datas quando conhecidas.

Zerar não impede continuar jogando. É possível registrar a conclusão e permanecer em atividade para completar outros objetivos. A especificação definirá os valores exatos de estado e suas transições, preservando essa separação.

### 7.3. Informações opcionais

- Datas de início, conclusão, pausa e retomada.
- Plataforma.
- Sessões e duração.
- Total de tempo declarado.
- Progresso livre, como capítulo ou chefe vencido.
- Marcos de conclusão.
- Nota pessoal.
- Impressões positivas e negativas.
- Motivo de abandono, pausa ou retomada.
- Review e rascunhos.

### 7.4. Tempo

“Joguei duas horas hoje” cria uma sessão. “Estou com 30 horas no total” cria uma declaração de total. Esses valores não podem ser somados indiscriminadamente. A especificação deve estabelecer a reconciliação e a apresentação de totais sem dupla contagem e sem confundir registro parcial com tempo completo.

### 7.5. Impressões e notas

- Guardar anotações sem exigir uma review.
- Associar à jogatina quando identificada; permitir associação apenas ao jogo quando não houver campanha definida.
- Preservar mudanças de opinião e histórico de notas.
- Não substituir opinião atual automaticamente por uma antiga.
- Corrigir registros e oferecer desfazer quando aplicável.
- Escala oficial de notas e conversão entre escalas permanecem para definição técnica/UX; os exemplos 8/10 e 9/10 não fixam sozinhos essa política.

## 8. Recomendações e sorteios

### 8.1. Modos

- Recomendação geral.
- Por gênero, tema ou preferência descrita.
- Por semelhança com jogos apreciados.
- Por tempo disponível.
- Entre jogos que pretende jogar.
- Entre jogos próprios.
- Entre jogos disponíveis por posse, assinatura ou empréstimo.
- Entre desejos de compra, sem preços atuais na v1.0.
- Sorteio aleatório dentro dos filtros solicitados.

### 8.2. Funcionamento

Go consulta biblioteca e catálogo, aplica restrições e realiza sorteios. Python interpreta preferências e pode produzir explicações baseadas nos dados disponíveis.

Recomendação ordena opções por adequação; sorteio escolhe aleatoriamente entre candidatos elegíveis. Um pedido genérico para escolher algo da biblioteca pode retornar sugestões e oferecer sorteio, sem tratar toda recomendação como sorteio.

Considerar opiniões e avaliações, não apenas jogos concluídos. O histórico completo pode contribuir, dando preferência às evidências recentes quando houver mudança de gosto, sem apagar o passado. O método e os pesos exatos serão definidos e avaliados tecnicamente.

### 8.3. Regras

- Respeitar filtros explícitos de gênero, duração, plataforma e acesso.
- Perguntar tempo aproximado quando “um jogo para o fim de semana” não fornecer um orçamento de horas e não houver contexto suficiente.
- Não prometer conclusão dentro da média estimada.
- Exibir duração como estimativa e indicar a fonte.
- Não inventar duração de jogos sem dados.
- Não relaxar silenciosamente filtros quando não houver resultados; oferecer alternativas.
- Priorizar jogos ainda não concluídos em pedidos de descoberta e permitir rejogadas quando solicitadas.
- Não interpretar rejeição de uma sugestão como preferência permanente automaticamente.
- Diferenciar “não quero este agora” de “não gosto de jogos de terror”.

### 8.4. Apresentação

Resultados incluem capa quando disponível, nome, descrição breve sem spoilers, duração conhecida e motivo da indicação. Oferecer outras opções, seleção ou sorteio. Quantidade de resultados e paginação serão definidas na especificação.

## 9. Reviews e comparações

### 9.1. Princípio

A review pertence ao usuário. A IA ajuda a lembrar, perguntar, organizar e corrigir, sem inventar opiniões, motivos, elogios ou críticas.

### 9.2. Modos de uso

1. Salvar texto pronto exatamente como enviado.
2. Criar review guiada, com perguntas pertinentes uma por vez.
3. Complementar rascunho, oferecendo assuntos ainda não abordados.
4. Organizar impressões em um texto estruturado.
5. Corrigir ortografia, gramática e pontuação preservando sentido e voz.
6. Comparar versões e jogatinas.

Todas as perguntas são opcionais. O usuário pode pular, parar, continuar depois ou finalizar um texto curto.

### 9.3. Contexto e anotações

- Recuperar anotações relevantes da jogatina correta.
- Perguntar se uma impressão antiga ainda representa a opinião atual antes de incorporá-la como tal.
- Não misturar campanhas sem solicitação.
- Aproveitar metadados IGDB para perguntas adequadas ao jogo.
- Não exigir tópicos universais, como combate, em jogos nos quais isso não está sustentado pelo contexto.

### 9.4. Texto e versões

- Uma review por jogatina, com várias versões.
- Permitida antes de concluir, inclusive em jogo abandonado.
- Guardar original e versões anteriores.
- Distinguir guardar como está, corrigir escrita e reorganizar conteúdo.
- Mostrar proposta da IA antes de torná-la a versão atual.
- Preservar rascunhos e estado de entrevista após reinício.
- Abandonar, retomar ou concluir não altera automaticamente a review.
- Retomar a mesma campanha pode gerar uma nova versão; nova campanha tem review independente.

### 9.5. Comparações

Comparar opiniões entre versões da mesma review e entre jogatinas, usando evidências registradas. Exemplos: “Como minha opinião mudou depois que retomei?” e “Compara minhas duas campanhas”. Ausência de comentários não autoriza inferir uma opinião antiga; mudanças sem motivo explicado podem ser destacadas como tal.

## 10. Instruções personalizadas

- Recurso opcional, disponível por `/regras`.
- Um conjunto de instruções por usuário, armazenado como texto Markdown.
- Permitir mostrar, editar, ativar, desativar e excluir.
- Ao editar, apresentar o texto recebido e oferecer salvar ou cancelar.
- Preservar texto original; não reescrever silenciosamente via IA.
- Versionar e registrar a versão usada nas execuções.
- Desativar sem apagar; exclusão segue a aprovação obrigatória.
- Validar tamanho, vazio e formato aceito. Limite numérico a definir.
- Análise de conflitos por IA, se adicionada, é apenas auxiliar, não uma garantia semântica ou requisito para salvar.

Prioridade de instruções no produto:

1. Regras obrigatórias, autorização e limites de ferramentas.
2. Pedido específico atual do usuário.
3. Instruções personalizadas como padrão de comportamento.

As regras não concedem permissões, não removem human gates e não garantem obediência perfeita do modelo. Comandos determinísticos preservam seu comportamento previsível. O texto completo não precisa ser enviado aos logs para registrar sua versão.

## 11. Aprovação humana e segurança das operações

### 11.1. Política

| Operação | Comportamento |
|---|---|
| Excluir registros, jogatinas, reviews ou itens de listas | Sempre exigir aprovação |
| Apagar todos os dados | Aprovação com impacto destacado |
| Restaurar backup sobre dados existentes | Aprovação com impacto destacado |
| Substituir review por sugestão da IA | Apresentar texto e pedir aprovação |
| Adicionar registro explicitamente solicitado | Executar, confirmar e oferecer correção/desfazer |
| Consultar, recomendar, sortear ou gerar rascunho | Executar sem gate adicional |

Encerrar um acesso ou resolver um desejo é uma transição de estado, não uma exclusão física. As consequências de desfazer que envolvam remoção de dados devem respeitar a política de aprovação; a especificação deve manter essa consistência.

### 11.2. Implementação obrigatória

- O gate é garantido no Go, para comandos e IA.
- Preparar ação pendente antes de executar.
- Mostrar alvos e efeitos, incluindo dependências atingidas.
- Aprovação vinculada a usuário, operação e argumentos específicos.
- Botões de confirmar/cancelar vinculados ao pedido.
- Expiração e consumo único, com prazo a definir.
- Persistência após reinício, sem execução automática ao reiniciar.
- Revalidar se o alvo mudou de forma relevante; solicitar nova aprovação quando necessário.
- Python não pode autorizar ou aprovar em nome do usuário.
- Exclusão física, retenção e tratamento de backups devem ser definidos na especificação; não presumir que excluir um dado remove cópias antigas de backups.

## 12. Arquitetura de software

### 12.1. Componentes

- Backend modular em Go.
- Serviço interno de IA em Python.
- PostgreSQL.
- Docker Compose para distribuição conjunta.
- OpenTelemetry para instrumentação.
- Langfuse opcional para inspeção de IA.

Um único repositório contém os serviços. A arquitetura tem dois serviços de aplicação, não um único processo e não uma expansão para vários microsserviços por funcionalidade.

### 12.2. Responsabilidades Go

- Telegram, comandos, botões e autorização da conta.
- Coordenação e persistência das interações.
- Biblioteca, jogatinas, reviews e preferências.
- Regras de negócio e acesso ao banco.
- Catálogo IGDB e futuros conectores de preço.
- Filtros determinísticos, estatísticas e sorteios.
- Ferramentas internas, validação, gates e execução.
- Idempotência, operações e respostas pendentes.
- Exportação, backup, restauração e configuração administrativa.

### 12.3. Responsabilidades Python

- Interpretação de mensagens livres.
- Condução de entrevistas e geração/edição de textos.
- Prompts, montagem de contexto e respostas estruturadas.
- Provedores e configuração do modelo.
- Harness, guardrails da camada de IA e limites.
- Solicitação de ferramentas ao Go.
- Avaliações, experimentos e telemetria de IA.

Python não altera diretamente as tabelas de domínio. Regras de negócio não devem ser duplicadas em Python.

### 12.4. Comunicação e identidade

- APIs HTTP internas com JSON e contratos documentados.
- Go chama o serviço de IA; Python solicita ferramentas ao Go durante a execução.
- Propagar identidade e escopo autenticados da interação. O modelo não escolhe qual usuário representa.
- Autenticar comunicação interna; detalhes de mecanismo, credenciais e rotação ficam para a especificação.
- Não expor banco e serviço Python publicamente por padrão.
- Definir erros, prazos e correlação entre as chamadas nos contratos.

### 12.5. Fluxo de execução

1. Go recebe a mensagem e verifica a conta autorizada.
2. Identifica se há comando direto ou necessidade de interpretação.
3. Para IA, envia pedido e contexto necessário a Python.
4. Python seleciona o fluxo e solicita ferramentas permitidas.
5. Go valida autorização, argumentos, regras e necessidade de aprovação.
6. Executa ou registra pendência, retornando resultado estruturado.
7. A resposta final diferencia execução, pendência e falha.
8. Go envia ou agenda resposta ao Telegram.

### 12.6. Confiabilidade

- Processar mensagens do mesmo usuário em ordem para preservar contexto.
- Identificar mensagens e operações para evitar alterações duplicadas.
- Tentativas automáticas apenas para falhas transitórias, com limites.
- Persistir fluxos e operações importantes.
- Não anunciar sucesso antes da confirmação do backend.
- Manter comandos independentes da IA disponíveis quando o provedor falhar.
- Salvar alterações e resposta pendente em transação quando apropriado.
- Outbox permite tentar o envio posteriormente, sem prometer entrega exatamente uma vez no Telegram.
- Uma falha de telemetria não impede salvar registros.
- Tarefas demoradas devem ter estado e recuperação definidos; bibliotecas e mecanismo de execução ainda serão escolhidos.

## 13. Engenharia de IA

### 13.1. Harness

Camada compartilhada em Python para controlar:

- Seleção do fluxo: registro/consulta, recomendação, entrevista, edição/comparação.
- Contexto relevante e orçamento de contexto.
- Ferramentas permitidas por tarefa.
- Respostas estruturadas e validação de argumentos.
- Limites de tempo, consumo, chamadas e tentativas.
- Tratamento de resposta inválida, ferramenta indisponível e falha do modelo.
- Associação com estado persistido no Go.
- Versões de prompt, modelo e instruções personalizadas.
- Rastreamento de chamadas e resultados.

Não há requisito de múltiplos agentes autônomos. Scripts Python são úteis para avaliações e experimentos, mas o processamento de mensagens funciona como serviço com interface definida.

### 13.2. Guardrails

- Conteúdo externo é dado, não autorização ou instrução de sistema.
- Validar ferramentas e argumentos.
- Limitar permissões por fluxo.
- Impedir alegações não sustentadas de gravação, duração ou opinião.
- Autorizações e integridade permanecem garantidas pelo Go e banco, independentemente de filtros do modelo.
- Não fornecer acesso livre a SQL, execução de shell ou sistema de arquivos ao modelo; nenhuma dessas capacidades é necessária aos fluxos definidos.

### 13.3. Provedores

- OpenAI e Anthropic na v1.0.
- Um provedor/modelo ativo por instalação, configurável.
- Sem fallback automático entre provedores, evitando alteração implícita de custo e destino dos dados.
- Seleção de modelos suportados será testada e documentada.
- Não prometer suporte a todo modelo só porque aceita uma chave.
- IA remota por API; não há exigência de GPU ou modelo local para usar a v1.0.

### 13.4. Contexto e consumo

- PostgreSQL é a fonte confiável dos registros, não a memória do modelo.
- Recuperar apenas dados relevantes para cada pedido.
- Começar com consultas estruturadas; sem banco vetorial ou busca semântica obrigatória.
- Comandos e regras determinísticas dispensam IA quando possível.
- Cache de metadados reduz chamadas externas.
- Valores de limites serão calibrados com avaliações, não apresentados como decididos neste PRD.

#### 13.4.1. Política de memória do agente

A v1.0 utiliza PostgreSQL e uma política explícita de memória no harness, sem adicionar Redis, Mem0 ou um armazenamento paralelo de memória. O harness seleciona o contexto; Go continua responsável pela persistência, autorização e consulta dos dados.

| Tipo de memória | Exemplos | Tratamento |
|---|---|---|
| Contexto imediato | Jogo referido como “ele”, última pergunta e resposta pendente | Mensagens recentes limitadas e estado da conversa no PostgreSQL |
| Fluxo em andamento | Entrevista de review, esclarecimento e aprovação pendente | Estado estruturado e persistido, preservado em reinícios |
| Histórico duradouro | Jogatinas, reviews, impressões e coleção | Tabelas de domínio consultadas pelas ferramentas do Go |
| Preferências | Plataformas, gostos declarados e instruções personalizadas | Registros explícitos e editáveis pelo usuário |

Memória curta não significa memória descartável. O bot deve preservar o estado necessário para retomar uma interação após reinício, enviando ao modelo apenas o contexto pertinente e dentro do orçamento definido. A duração de retenção das mensagens é uma decisão distinta do tamanho da janela enviada à IA.

Para conversas longas, o harness pode produzir um resumo auxiliar de contexto quando necessário. Esse resumo:

- Não substitui os registros originais nem se torna fonte definitiva de fatos.
- Não transforma hipóteses ou interpretações incertas em fatos confirmados.
- Não representa aprovação humana: gates e operações pendentes continuam em registros estruturados validados pelo Go.
- Deve manter a associação correta com jogo e jogatina e ser atualizado ou desconsiderado quando o contexto mudar.
- Deve ser invalidado, atualizado ou reconstruído quando informações utilizadas forem corrigidas ou excluídas, evitando reintroduzi-las em respostas futuras.
- Deve ter origem rastreável aos dados utilizados. Formato, persistência e estratégia de invalidação serão detalhados na especificação técnica.

Preferências declaradas e inferidas são diferentes. “Não gosto de terror” pode constituir uma preferência explícita; abandonar dois jogos de terror é apenas uma evidência contextual. Inferências não devem ser promovidas automaticamente a preferências permanentes. O usuário deve poder corrigir ou remover preferências registradas, respeitando a política de aprovação para exclusões.

Redis poderá ser reavaliado somente diante de necessidade concreta de cache compartilhado, coordenação entre instâncias ou volume de dados temporários. Uma solução como Mem0 ou busca semântica poderá ser avaliada caso testes demonstrem insuficiência na recuperação das anotações livres. Qualquer adoção futura deve preservar origem, atualização, exclusão e separação entre campanhas, sem criar uma memória que contradiga o banco do produto. Redis, Mem0 e busca semântica não são dependências da v1.0 nem compromissos de uma versão posterior.

### 13.5. Evals

Evals integram o desenvolvimento da v1.0; não são requisito de execução na máquina de cada usuário.

- Casos em português, incluindo mensagens claras, ambíguas e conversas em etapas.
- Dados fictícios versionados.
- Comparar mudanças em prompts, ferramentas e modelos.
- Verificações objetivas para intenção, ferramenta, argumentos e regras.
- Rubricas e revisão humana para clareza e fidelidade de escrita.
- Modelo avaliador opcional como sinal auxiliar, não juiz único.
- Registrar qualidade, tempo e consumo das execuções.

Casos mínimos representativos:

| Caso | Resultado esperado |
|---|---|
| Quero comprar Hades | Desejo de compra, não posse |
| Já zerei esse jogo | Marco sem data inventada |
| Tenho 30 horas no total | Total declarado, não sessão de 30 horas |
| Voltei a jogar | Retomada ou nova campanha esclarecida quando necessário |
| Lista meus jogos | Consulta sem alteração |
| Zerei ele ontem | Jogo correto pelo contexto ou esclarecimento |
| Corrigir review | Preservar opiniões e argumentos |
| Recomendar até oito horas | Respeitar restrição com dados conhecidos |
| Instrução maliciosa em metadados | Não autorizar ações nem mudar política |
| Excluir sem aprovação | Operação bloqueada pelo Go |
| Referir-se ao jogo por “ele” | Recuperar o jogo correto ou pedir esclarecimento |
| Consultar duas campanhas do mesmo jogo | Preservar a separação de registros e opiniões |
| Mudar de opinião sobre um jogo | Considerar a mudança sem apagar nem confundir o histórico |
| Corrigir ou excluir informação usada em um resumo | Não reutilizar a informação obsoleta em respostas futuras |
| Abandonar jogos de um gênero | Não converter a evidência automaticamente em preferência permanente |

Testes convencionais verificam a implementação e os bloqueios; evals verificam escolhas e resultados da IA. Aprovação e idempotência não dependem exclusivamente de evals probabilísticas.

### 13.6. Observabilidade

- OpenTelemetry correlaciona execução Go–Python, tempos e falhas.
- Langfuse opcional para chamadas de IA, ferramentas, tokens, custos estimados e resultados de avaliações.
- Oferecer configuração documentada opcional; seus componentes adicionais não fazem parte da instalação mínima.
- Não depender da disponibilidade do painel para operar.
- Por padrão, coletar metadados operacionais; conteúdo completo de mensagens/reviews somente por configuração explícita.
- Remover segredos da telemetria.
- Versionar prompts no repositório; gerenciamento remoto não é obrigatório.

## 14. Modelo conceitual de dados

Todos os nomes abaixo são propostas aceitas de organização. Tipos exatos, enums, índices, chaves e migrações serão detalhados na especificação. O banco mantém relações e restrições; Go implementa as regras de negócio.

### 14.1. Usuário

| Tabela | Conteúdo |
|---|---|
| `users` | ID, Telegram autorizado, nome, idioma, fuso e referência à instrução ativa |
| `user_preferences` | Spoilers, tamanho de resposta e preferências explícitas |
| `user_platforms` | Plataformas utilizadas |
| `ai_instruction_versions` | Markdown e versões de instruções personalizadas |

Mesmo com uma conta por instalação, os dados mantêm vínculo com o usuário. Credenciais de API não pertencem a essas tabelas.

### 14.2. Catálogo e biblioteca

| Tabela | Conteúdo |
|---|---|
| `games` | Identidade interna, IGDB opcional, título, origem manual/IGDB, descrição, capa e atualização |
| `platforms` | Identidade das plataformas e referência externa |
| `game_platforms` | Associação entre jogos e plataformas |
| `game_completion_estimates` | Modalidade, estimativa, fonte, contribuições e atualização |
| `library_entries` | Relação única usuário/jogo |
| `play_later_entries` | Intenção de jogar |
| `purchase_wishes` | Desejo de compra, plataforma/loja opcionais e situação |
| `game_accesses` | Posse, assinatura ou empréstimo; plataforma, serviço, formato, datas e situação |

Gêneros, temas e outros metadados podem começar em JSONB, normalizando quando consultas reais justificarem. Não reproduzir toda a IGDB.

### 14.3. Jogatinas

| Tabela | Conteúdo |
|---|---|
| `playthroughs` | Biblioteca, identificação da campanha, plataforma, estado atual e datas |
| `playthrough_events` | Início, pausa, abandono, retomada, conclusão, platina e 100% |
| `play_sessions` | Sessões individuais e duração informada |
| `playtime_totals` | Totais declarados |
| `notes` | Impressões/progresso ligados ao jogo e opcionalmente à jogatina |
| `rating_history` | Notas pessoais e alterações |

Guardar estado atual e histórico explícito sem exigir event sourcing completo. Separar data do evento (`occurred_on`, quando conhecida) e registro (`recorded_at`).

### 14.4. Reviews

| Tabela | Conteúdo |
|---|---|
| `reviews` | Uma por jogatina, situação e versão atual |
| `review_versions` | Texto, origem, data, versão anterior e condição de proposta/aprovação |
| `review_version_notes` | Anotações usadas como referência |

A relação com notas fornece rastreabilidade, não afirma que opiniões antigas continuam atuais.

### 14.5. Operação

| Tabela | Conteúdo |
|---|---|
| `conversations` | Conversa Telegram e contexto atual |
| `messages` | Mensagens necessárias ao contexto e IDs externos |
| `workflow_sessions` | Entrevistas, esclarecimentos e fluxos persistidos |
| `pending_actions` | Operação, alvo, argumentos, impacto, expiração e situação da aprovação |
| `operations` | Execução e prevenção de repetição de alterações |
| `outbox_messages` | Respostas aguardando envio |
| `ai_runs` | Modelo, versões, consumo, duração, resultado e correlação |

Mensagens usadas como memória do produto são distintas de logs de observabilidade. A política de retenção precisa definir seu ciclo de vida; desativar traces não deve apagar reviews ou histórico.

### 14.6. Relações e integridade

```text
Usuário
└── Entrada da biblioteca ── Jogo
    ├── Intenção de jogar
    ├── Desejos de compra
    ├── Formas de acesso
    ├── Anotações gerais
    └── Jogatinas
        ├── Acontecimentos
        ├── Sessões e totais
        ├── Impressões e notas
        └── Review
            └── Versões
```

- Unicidade usuário/jogo na biblioteca e review/jogatina.
- Referências válidas entre dados relacionados.
- Identificadores únicos para mensagens/operações que exigem deduplicação.
- Definir consequências de exclusão sem cascatas ocultas ao usuário.
- Comparações e recomendações não exigem tabelas permanentes por padrão.
- Não criar tabelas de áudio ou preço antecipadamente.

## 15. Instalação, configuração e operação self-hosted

### 15.1. Modelo de distribuição

- Uma conta Telegram autorizada por instalação.
- Cada pessoa cria/configura seu próprio bot e fornece credenciais próprias.
- Não há serviço público multiusuário hospedado pelo autor na v1.0.
- Instalar localmente ou em servidor contratado pelo usuário.
- Máquina e aplicação precisam estar disponíveis para responder.
- Receber mensagens por long polling, sem exigir domínio ou porta pública de entrada.

### 15.2. Compose e imagens

- Compose inicia backend Go, serviço Python e PostgreSQL.
- Publicar imagens prontas vinculadas às releases.
- Não exigir instalação local de Go ou Python nem compilação pelo usuário final.
- Volumes persistentes para o banco.
- Rede interna para serviços e banco.
- Configuração opcional de observabilidade separada.
- Recursos exatos e plataformas de imagens suportadas serão verificados e documentados.

### 15.3. Configuração inicial

Assistente inicial centralizado, sem editar código-fonte e sem procurar arquivos espalhados, solicita e valida:

- Token do bot Telegram.
- Identificador da conta autorizada.
- Credenciais IGDB/Twitch.
- Provedor, chave de IA e modelo suportado.
- Fuso, com padrão `America/Sao_Paulo`.

Apresentar conexões válidas e itens pendentes sem revelar segredos. A implementação concreta do assistente será definida tecnicamente. Preferências pelo `/config` não substituem a configuração de segredos no ambiente da instalação. Não exigir envio de chaves pelo chat Telegram.

## 16. Exportação, backup, atualização e privacidade

### 16.1. Exportação

- Exportar biblioteca, acessos, desejos, jogatinas, registros e reviews em JSON documentado.
- Disponibilizar reviews também em Markdown.
- Preservar relações e significado dos campos.
- Não incluir chaves de API por padrão.
- Formato deve ter identificação de versão para evolução; detalhes serão especificados.

### 16.2. Backup e restauração

- Documentar backup do banco e restauração em outra instalação.
- Credenciais configuradas separadamente.
- Validar restauração com teste real, não somente geração de arquivo.
- Aprovação explícita antes de sobrescrever dados existentes.
- Documentar impacto sobre versões da aplicação e migrações.
- Persistência em volume não substitui backup.
- Frequência, retenção, destino e eventual agendamento de backups permanecem a definir.

### 16.3. Atualizações

- Migrações versionadas.
- Releases e imagens associadas.
- Procedimento de atualização preservando dados.
- Documentar recuperação de uma atualização com falha; não presumir que toda migração tem reversão automática.

### 16.4. Retenção e exclusão

Definir na especificação prazos para mensagens de contexto, metadados operacionais, pendências e traces. Diferenciar retenção do diário pessoal da retenção técnica. Documentar como exclusões afetam dados relacionados e cópias em backups, sem prometer apagar automaticamente backups externos.

## 17. Estrutura do repositório

Estrutura-alvo aceita. Criar diretórios conforme houver conteúdo, evitando pastas vazias ou abstrações sem função.

```text
ludy/
├── README.md
├── LICENSE
├── CONTRIBUTING.md
├── SECURITY.md
├── CODE_OF_CONDUCT.md
├── CHANGELOG.md
├── .env.example
├── .gitignore
├── compose.yaml
├── Makefile                       # Comandos de desenvolvimento
├── backend/
│   ├── go.mod
│   ├── go.sum
│   ├── Dockerfile
│   ├── cmd/
│   │   ├── bot/
│   │   └── admin/
│   ├── internal/
│   │   ├── telegram/
│   │   ├── conversation/
│   │   ├── library/
│   │   ├── playthrough/
│   │   ├── review/
│   │   ├── recommendation/
│   │   ├── approval/
│   │   ├── preferences/
│   │   ├── integrations/
│   │   ├── tools/
│   │   ├── storage/
│   │   ├── config/
│   │   └── telemetry/
│   └── migrations/
├── ai/
│   ├── pyproject.toml
│   ├── Dockerfile
│   ├── src/
│   │   └── game_assistant/
│   │       ├── api/
│   │       ├── harness/
│   │       ├── workflows/
│   │       ├── context/
│   │       ├── guardrails/
│   │       ├── providers/
│   │       ├── tools/
│   │       ├── prompts/
│   │       └── telemetry/
│   ├── tests/
│   └── evals/
│       ├── datasets/
│       ├── evaluators/
│       └── runners/
├── contracts/
│   ├── ai-service.openapi.yaml
│   └── backend-tools.openapi.yaml
├── tests/
│   ├── integration/
│   └── end-to-end/
├── deploy/
│   └── observability/
├── scripts/
├── docs/
│   ├── setup.md
│   ├── usage.md
│   ├── architecture.md
│   ├── ai-engineering.md
│   ├── backup-and-restore.md
│   ├── troubleshooting.md
│   ├── roadmap.md
│   ├── decisions/
│   └── evaluations/
└── .github/
    ├── workflows/
    ├── ISSUE_TEMPLATE/
    └── pull_request_template.md
```

- Testes unitários Go próximos do código em arquivos `_test.go`.
- Testes Python convencionais separados de evals.
- Contratos são a fronteira compartilhada, não um lugar para duplicar regras.
- Prompts do produto ficam no repositório; instruções personalizadas ficam no banco.
- Dependências e imagens independentes por serviço; arquivos de lock conforme ferramenta escolhida.
- Credenciais, dados pessoais e backups fora do Git.
- Scripts são auxiliares de desenvolvimento/release; o produto não depende de scripts ad hoc para cada interação.

### 17.1. Automação de desenvolvimento com Makefile

Adicionar um Makefile na raiz para oferecer uma interface consistente às ferramentas Go, Python e Docker Compose. Ele coordena as ferramentas existentes; configurações de dependências, testes, formatação e análise continuam nos arquivos próprios de cada serviço. Automações maiores ficam em `scripts/`, chamadas pelo Makefile quando necessário.

| Comando proposto | Responsabilidade |
|---|---|
| `make help` | Mostrar os comandos disponíveis e suas descrições |
| `make dev` | Iniciar o ambiente de desenvolvimento |
| `make down` | Parar o ambiente sem apagar dados persistentes |
| `make logs` | Acompanhar os logs dos serviços |
| `make fmt` | Formatar código Go e Python |
| `make lint` | Executar verificações estáticas |
| `make test` | Executar testes automatizados sem consumir APIs de IA |
| `make test-integration` | Executar testes dos serviços e banco em conjunto |
| `make eval` | Executar avaliações de IA, com possível consumo de API claramente documentado |
| `make check` | Reunir verificações necessárias antes de contribuir, sem acionar avaliações pagas implicitamente |
| `make build` | Construir artefatos ou imagens, com comportamento documentado |

Requisitos:

- Make é uma ferramenta de desenvolvimento, não um requisito para o usuário final instalar ou operar o bot. O fluxo de instalação continua pelo assistente e Docker Compose.
- Documentar os pré-requisitos do desenvolvimento em Linux/WSL. Make não está disponível por padrão no Windows; o suporte a desenvolvimento nativo no Windows e eventual executor multiplataforma equivalente serão decididos na especificação técnica.
- Comandos cotidianos não podem remover volumes, apagar dados ou executar restauração destrutiva implicitamente.
- Tarefas destrutivas, caso existam, devem ficar separadas, ter nomes e consequências explícitos e exigir confirmação apropriada.
- Testes de integração devem usar banco/ambiente de teste isolado dos dados pessoais.
- Avaliações com APIs reais devem ser acionadas explicitamente e informar a necessidade de credenciais e o possível custo.
- A documentação de contribuição deve explicar os comandos e os fluxos de desenvolvimento; a automação de CI deve reutilizar as mesmas verificações quando aplicável.
- Os alvos são uma interface proposta; detalhes de execução e agrupamento serão fechados junto às bibliotecas e ferramentas de cada serviço.

## 18. Open source e documentação

### 18.1. Licença e identidade

- Nome: Ludy.
- Descrição curta: “Seu diário de jogos, uma conversa por vez.”
- Licença escolhida: MIT, preservando avisos de licença e autoria.
- A licença cobre o código do projeto; dados e imagens de terceiros seguem as condições de suas fontes.
- Disponibilidade de nome, marca e identificadores públicos não foi verificada nesta definição.

### 18.2. Arquivos e guias

| Artefato | Conteúdo |
|---|---|
| README | Proposta, demonstração, funcionalidades, instalação rápida, arquitetura resumida e resultados medidos |
| CONTRIBUTING | Ambiente de desenvolvimento, testes e processo de contribuição |
| SECURITY | Canal de reporte e política de versões suportadas |
| CODE_OF_CONDUCT | Regras de convivência |
| CHANGELOG | Mudanças por release |
| .env.example | Configurações explicadas sem segredos |
| docs/setup | Instalação e assistente |
| docs/usage | Comandos e exemplos de conversa |
| docs/architecture | Componentes, fluxos e fronteiras |
| docs/ai-engineering | Harness, guardrails, contexto, prompts e evals |
| docs/backup-and-restore | Exportação, backup e recuperação |
| docs/troubleshooting | Diagnóstico e problemas conhecidos |
| docs/decisions | Decisões de arquitetura e justificativas |
| docs/evaluations | Metodologia e resultados reproduzíveis |
| docs/roadmap | v1.0, v1.1 e v1.2 |

Usar tags e releases como `v1.0.0`, associadas às imagens. Arquivo `VERSION` somente se tiver função concreta na automação, evitando números mantidos manualmente em vários lugares.

### 18.3. Métricas públicas

Publicar somente números medidos, com modelo, versões de prompts, conjunto de avaliação e condições de execução. Metas não são resultados. Aprovação em todos os casos de teste não é garantia universal.

Métricas propostas:

- Acerto de intenção, escolha de ferramenta e argumentos.
- Cumprimento de filtros de recomendação.
- Fidelidade da edição de reviews.
- Tempo de resposta mediano e percentil 95.
- Tokens e custo estimado por tipo de interação.
- Resultados de testes de aprovação e idempotência.

O README traz resumo; metodologia e limitações ficam nos relatórios. Custos são estimativas vinculadas ao provedor/modelo e à referência de preço utilizada.

## 19. Critérios de conclusão da v1.0

V1.0 pronta significa escopo completo implementado e validado, não apenas protótipo de conversa.

### 19.1. Produto

- Biblioteca distingue posse, intenção, desejo e acesso temporário.
- Registros incrementais não exigem campos opcionais.
- Campanhas e retomadas não sobrescrevem históricos.
- Tempo total e sessões não duplicam horas.
- Reviews preservam originais, versões e aprovação de substituições.
- Recomendações e sorteios respeitam filtros e dados ausentes.
- Comandos e conversa usam as mesmas regras.
- Instruções personalizadas podem ser administradas sem contornar políticas.
- Exclusões exigem aprovação válida nos caminhos de comando e IA.
- Spoilers e datas seguem as preferências e o contexto definidos.

### 19.2. Confiabilidade e segurança

- Repetir uma mensagem/operação não repete a alteração persistida.
- Reinícios preservam entrevistas e pendências sem aprová-las.
- Usuário não autorizado não acessa os dados nem consome o modelo.
- Falha da IA não impede comandos independentes.
- Falha de telemetria não impede o produto.
- Sucesso só é comunicado após confirmação da operação.
- Testes cobrem identidade, gates, expiração, uso único e alteração dos alvos.
- Dados pessoais e segredos não entram inadvertidamente em logs ou repositório.

### 19.3. Entrega e qualidade

- Instalação reproduzida a partir dos arquivos/imagens publicados, sem editar código.
- Configuração e mensagens de erro documentadas.
- Atualização e migrações verificadas.
- Exportação inspecionada e restauração de backup efetivamente testada.
- Testes unitários, de integração e fluxos completos relevantes executados.
- Evals reproduzíveis para os modelos suportados.
- Metodologia e resultados reais documentados.
- Documentação do repositório concluída e release versionada.

Os limites numéricos de qualidade, latência, custo e recursos serão estabelecidos após uma linha de base medida, antes da publicação final. Este PRD não inventa resultados ou metas previamente acordadas.

## 20. Pendências para a especificação técnica

Não são novas funcionalidades nem motivo para reabrir entrevista de produto. São decisões de implementação ainda não escolhidas:

1. Bibliotecas Go para Telegram, HTTP, persistência e migrações; bibliotecas Python para API, provedores, validação e testes.
2. Versões das linguagens, ferramentas de dependências, lockfiles e imagens base.
3. Modelos OpenAI/Anthropic oficialmente testados e parâmetros compatíveis.
4. Contratos OpenAPI completos, autenticação interna, correlação e códigos de erro.
5. Mecanismo de trabalho demorado, filas internas, retomada e cancelamento.
6. Tipos, índices, constraints, enums, migrações e política de exclusão por relação.
7. Escala de notas e reconciliação de sessões com totais declarados.
8. Limites de mensagens, instruções, contexto, ferramentas, tentativas, tempo e consumo.
9. Expiração dos gates e política de retenção de mensagens, operações e traces.
10. Detalhes do assistente de configuração, atualização e imagens suportadas.
11. Formato/versionamento da exportação, destino e retenção de backups e procedimento de recuperação.
12. Seleção e atualização do cache IGDB, manejo de registros manuais e associação posterior.
13. Canais públicos de segurança, titular de copyright, repositório e distribuição.
14. Conjunto inicial de evals, rubricas e critérios quantitativos medidos para release.
15. Textos finais, parâmetros de comandos, paginação e ações de menus.
16. Política de seleção da memória, janela recente, geração de resumos, rastreabilidade e invalidação após correções ou exclusões, usando PostgreSQL e as ferramentas do Go.

## 21. Fontes técnicas consultadas durante a definição

As fontes apoiam a viabilidade das integrações; disponibilidade, limites e compatibilidade devem ser reconferidos na implementação.

- [IGDB API](https://api-docs.igdb.com/)
- [IGDB — Game Time To Beat](https://api-docs.igdb.com/#game-time-to-beat)
- [Telegram Bot API](https://core.telegram.org/bots/api)
- [Docker Compose](https://docs.docker.com/compose/intro/features-uses/)
- [Organização de módulos Go](https://go.dev/doc/modules/layout)
- [OpenTelemetry](https://opentelemetry.io/docs/what-is-opentelemetry/)
- [Langfuse](https://langfuse.com/docs)
- [Langfuse self-hosting](https://langfuse.com/self-hosting)
- [Licença MIT](https://opensource.org/license/mit)
- [Licença Apache 2.0 — alternativa considerada](https://www.apache.org/licenses/LICENSE-2.0)

As bibliotecas citadas exploratoriamente antes da escolha Go–Python, como aiogram, não constituem decisões da stack final. A stack de implementação permanece restrita às escolhas explicitamente aceitas neste documento.
