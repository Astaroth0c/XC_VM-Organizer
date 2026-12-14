# Central de distribuição para painéis

## Objetivo

O XC_VM Organizer é o sistema de preparação e distribuição. Ele importa fontes M3U/M3U8 e XMLTV, mantém a origem imutável, aplica correções em uma revisão de trabalho, valida os resultados e publica somente a revisão aprovada em um ou mais painéis.

## Fluxo

1. Importar e preservar a fonte original.
2. Corrigir metadados, categorias, IDs EPG e URLs na revisão de trabalho.
3. Validar sintaxe, duplicidades, disponibilidade e consistência.
4. Gerar um manifesto de publicação com hash, contagens e diferenças.
5. Enviar ao adaptador específico do painel.
6. Consultar o resultado, reconciliar falhas e registrar auditoria.

## Adaptadores

Cada painel terá implementação independente do contrato Go comum. O Organizer não deve presumir que APIs XC-like são equivalentes.

- OrangeXCVM: investigar e usar a API administrativa documentada, com permissões mínimas. A documentação atual lista ações de leitura e escrita de streams/categorias; o payload real e as regras de criação precisam ser cobertos por testes de contrato antes de habilitar publicação.
- OrangeNextPainel: as APIs públicas documentadas cobrem linhas/testes e controle XAccel, mas não documentam importação administrativa de catálogo M3U. Não enviar listas por endpoints de reprodução nem por XAccel. Primeiro definir uma API de ingestão autenticada no painel.
- Outros destinos: não alterar o núcleo do Organizer; implementar novo adaptador.

## Segurança e integridade

- TLS obrigatório e validação de certificado.
- Segredos fora do banco de dados em texto puro e sempre mascarados em logs.
- Timeout, limites de tamanho, paginação/lotes e repetição idempotente.
- Prévia/diff obrigatórios antes de publicar.
- Nunca excluir canais existentes por ausência em uma nova lista sem política explícita.
- Não alterar uma playlist original.
- Operações administrativas sensíveis exigem confirmação.
- Cada publicação guarda destino, revisão, hash, usuário, horário, contagens e erros.

## Primeira entrega

1. Contrato de capacidades e conexão.
2. Teste de conexão sem escrita.
3. Prévia de importação e mapeamento de categorias.
4. Publicação em modo simulado.
5. Publicação real por painel somente após teste de contrato em ambiente controlado.

## Não objetivos

- O Organizer não hospedará streams.
- Não será usado endpoint de player para gravar catálogo.
- Não haverá alteração automática de linhas, revendedores ou credenciais durante a publicação de canais.
