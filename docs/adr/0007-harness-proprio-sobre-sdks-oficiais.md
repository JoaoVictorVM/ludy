# Harness próprio sobre os SDKs oficiais, sem framework de agentes

O serviço Python fala com OpenAI e Anthropic pelos SDKs oficiais, atrás de uma interface fina do próprio Ludy; o laço de ferramentas, os limites de tempo, consumo e tentativas, a validação de argumentos e o rastreamento são código do projeto. O harness é a parte que o Ludy existe para demonstrar e medir, e com apenas dois provedores e um provedor ativo por instalação a abstração necessária é pequena.

## Considered Options

- LangChain, PydanticAI ou outro framework de agentes: escondem o laço e os limites que as evals e a observabilidade precisam controlar, e acrescentam uma dependência que muda rápido.
- LiteLLM: unifica muitos provedores, mais do que os dois suportados exigem.
