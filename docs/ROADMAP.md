# Roadmap de evolução — XC_VM Organizer

Este documento transforma as sete frentes aprovadas em entregas testáveis. A ordem pode ser ajustada conforme os testes reais, mas nenhuma etapa deve comprometer a playlist original.

## Princípios obrigatórios

1. A playlist importada é uma fonte imutável. Edições acontecem nos registros de trabalho e podem ser desfeitas.
2. Nenhuma URL repetida é removida ou mesclada automaticamente: canais diferentes podem compartilhar uma origem.
3. Falhas HTTP isoladas, autenticação, rate limit e timeout não provam que um canal está morto.
4. Operações longas são paginadas/em lotes, persistem progresso e podem ser retomadas.
5. URLs com credenciais ou tokens devem ser mascaradas em logs e relatórios.
6. Exportações devem ser verificadas e nunca ultrapassar o limite individual configurado por arquivo.
7. Compatibilidade com cada painel só é declarada após testes de importação reais.

## As sete frentes

### 1. Central de diagnóstico
- [x] Relatório somente leitura de nomes/categorias ausentes, URLs inválidas, protocolos não HTTP, TVG incompleto e URLs repetidas.
- [x] Amostra limitada de ocorrências para não carregar todos os problemas na interface.
- [ ] Diagnóstico estrutural M3U: cabeçalho, EXTINF órfão, tags fora de posição, linhas sem URL e caracteres/encoding.
- [ ] Exportar relatório CSV/JSON e permitir filtrar a lista por tipo de problema.

### 2. Editor inteligente de canais
- [ ] Edição individual de nome, categoria e metadados TVG.
- [ ] Seleção em massa, mover categoria, renomear padrões e limpeza de espaços.
- [ ] Exclusão lógica/arquivamento, restauração e desfazer/refazer.
- [ ] Histórico de alterações com autor, data e valores anteriores.
- [ ] Pré-visualização do impacto antes de operações em massa.

### 3. Validação avançada
- [ ] Configuração de concorrência, timeout, tentativas e intervalo entre lotes.
- [ ] Separar validação HTTP, leitura de manifesto HLS, obtenção de segmentos e análise básica MPEG-TS.
- [ ] Classificações ACTIVE, INACTIVE, INDETERMINATE e SUSPECT, com evidências por teste.
- [ ] Histórico por canal e revalidação seletiva.
- [ ] Pausa/retomada persistente e cancelamento seguro.

### 4. Comparador e atualização de playlists
- [ ] Importar uma nova versão como revisão, sem apagar a anterior.
- [ ] Comparar adições, remoções, mudança de URL, nome, categoria e metadados.
- [ ] Pareamento por identificadores/metadados e heurísticas explícitas; nunca usar somente URL como identidade.
- [ ] Aceitar/rejeitar mudanças individualmente ou em lote.
- [ ] Preservar ajustes manuais e gerar relatório da atualização.

### 5. Distribuição e exportação
- [ ] Estratégias de divisão: categoria, tamanho, quantidade de canais e combinação.
- [ ] Prévia de pacotes, contagem e tamanho estimado antes de gerar.
- [ ] Exportação individual e em lote, com retomada e manifesto versionado.
- [ ] Validar sintaxe e consistência M3U/M3U Plus além do CRC do ZIP.
- [ ] Perfis de exportação para XC_VM e outros destinos, após testes de compatibilidade.

### 6. Robustez, histórico e desempenho
- [ ] Migrações versionadas do SQLite e backups automáticos com restauração testada.
- [ ] Fila persistente para importação, diagnóstico, validação e exportação.
- [ ] Índices e paginação/virtualização para centenas de milhares de canais.
- [ ] Testes de carga reproduzíveis com arquivos de 150 MB, 500 MB e 1 GB.
- [ ] Métricas de memória, duração, throughput, recuperação após encerramento e integridade dos dados.
- [ ] Testes de regressão e CI em Windows e Linux.

### 7. Distribuição multiplataforma
- [ ] Windows: build desktop, instalador, atalho, atualização e persistência do banco em diretório de usuário.
- [ ] Linux: build desktop e pacotes AppImage/DEB, diretórios XDG, permissões e documentação de dependências.
- [ ] Android: aplicativo móvel separado, interface responsiva, SAF para seleção/compartilhamento de arquivos, armazenamento privado, banco local e limites de memória.
- [ ] Android: definir a ponte com o núcleo Go somente após um protótipo técnico; não presumir que Wails v2 suporta APK.
- [ ] Builds assináveis, versionamento, changelog, testes de instalação/atualização e instruções de recuperação.

## Experiência visual
- [x] Tema PanelX Control opcional com paleta azul-marinho, ciano, verde e laranja
- [x] Tema clássico preservado e seleção persistente por usuário
- [x] EPG: importação XMLTV em streaming, armazenamento transacional, associação exata de tvg-id e relatório de canais vinculados/não vinculados (amostra de até 200 canais).

## Arquitetura alvo

- Núcleo de domínio Go independente da interface: parser, diagnóstico, organização, validação, comparação e exportação.
- Adaptador desktop Wails v2 para Windows/Linux.
- Cliente Android independente, consumindo contratos estáveis do núcleo por uma ponte móvel apropriada ou reimplementação compartilhada e testada.
- SQLite local com migrações explícitas e repositórios por domínio.
- React/TypeScript para a experiência desktop; componentes móveis podem compartilhar linguagem visual e contratos, mas não devem forçar uma interface desktop no celular.

## Critérios de conclusão

Uma frente só será marcada como concluída quando tiver:
- implementação funcional;
- testes automatizados relevantes;
- tratamento de erro e recuperação;
- interface/documentação correspondente;
- validação no sistema operacional/dispositivo alvo quando aplicável.

## Estado atual

A base já importa playlists em lotes, consulta canais, valida URLs via HTTP com retomada por resultados salvos e gera ZIP com M3U/M3U Plus. O primeiro módulo de diagnóstico foi iniciado. HLS/MPEG-TS, editor com histórico, comparação de revisões, stress tests e instaladores multiplataforma ainda não estão implementados.


## Catálogo Inteligente de Canais

- [x] Normalização de nomes ignorando acentos, caixa e pontuação.
- [x] Agrupamento de nomes semelhantes e amostras limitadas de até cinco candidatos por grupo.
- [x] Comparação de categorias, TVG IDs e hosts de origem para apoiar revisão humana.
- [x] Escolha canônica persistente por playlist, sem alterar ou excluir os canais originais.
- [x] Testes automatizados para normalização, análise, persistência e remoção de decisões.
- [ ] Catálogo global entre playlists, com detecção de equivalências por TVG ID e revisão cruzada.
- [ ] Enriquecimento assistido de logos e metadados, sempre com confirmação antes de gravar.

## Entrega Windows

- [x] Build automatizado do executável Windows x64.
- [x] Pacote portátil ZIP com instruções em português.
- [x] Script Inno Setup para instalador, entrada no Menu Iniciar e atalho opcional na Área de Trabalho.
- [x] Preservação dos dados locais durante a desinstalação (dados em diretório do usuário, fora da pasta do programa).
- [x] Workflow para publicar instalador e ZIP em GitHub Releases após cada push da branch de entrega.
- [ ] Testar instalação, atualização e desinstalação em uma máquina Windows limpa.
- [ ] Assinatura digital do instalador e do executável.

