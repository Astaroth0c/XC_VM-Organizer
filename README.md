# XC_VM Organizer

## DOWNLOAD PARA WINDOWS

**[CLIQUE AQUI PARA BAIXAR O INSTALADOR DO WINDOWS](https://github.com/Astaroth0c/XC_VM-Organizer/releases/latest/download/XC_VM-Organizer-Setup.exe)**

Baixe e execute o instalador. Ele cria o atalho no Menu Iniciar e oferece atalho na Área de Trabalho. Também há uma versão portátil ZIP na mesma página. Não é necessário usar PowerShell, Go ou Node.js.

---

Aplicativo desktop para importar, explorar, validar, empacotar e exportar playlists M3U/M3U8 para XC_VM.

## Interface
- Tema PanelX Control opcional (azul-marinho, ciano e verde), com preferência salva localmente
- Tema clássico preservado e alternável sem afetar os dados

## Stack
- Go + Wails v2
- React + TypeScript
- SQLite local com WAL e driver Go sem CGO

## Funcionalidades
- [x] Importação sequencial M3U/M3U8 em lotes, sem alterar o original
- [x] Biblioteca de playlists e consulta paginada de canais
- [x] Diagnóstico somente leitura: nomes/categorias ausentes, URLs inválidas, protocolos não HTTP, metadados TVG incompletos e URLs repetidas (sem mesclar canais automaticamente)
- [x] Filtro por categoria e pesquisa por nome, URL e TVG ID
- [x] Validação HTTP em lotes de 500 registros, até 20 workers e estados ACTIVE / INACTIVE / INDETERMINATE
- [x] Persistência dos resultados da validação
- [x] Empacotamento por categoria, dividindo arquivos em até 10 MiB
- [x] Exportação ZIP com M3U, M3U Plus e manifest.json
- [x] Geração em fluxo, sem manter todos os pacotes na memória
- [x] Verificação automática do ZIP e CRC de todos os arquivos antes de informar sucesso
- [x] Verificação HLS/MPEG-TS conservadora: manifesto, playlist filha, mapa/primeiro segmento e amostra de sincronismo TS
- [x] Pausa segura e retomada de validações: resultados são gravados em lotes e canais já verificados são ignorados ao continuar
- [ ] Testes de carga automatizados com listas de 150 MB, 500 MB e 1 GB

- [x] Edição individual/em massa com histórico reversível e sincronização de metadados EXTINF
- [x] Comparação de revisões com aplicação seletiva e desfazer
- [x] Fontes remotas com atualização manual e atualização automática opcional a cada 24 horas enquanto o app estiver aberto
- [x] Montador de playlists a partir de seleções de canais de diferentes listas
- [x] Deduplicação assistida por URL, TVG ID e nome, com escolha de registro canônico sem exclusão automática
- [x] Motor de regras por trecho, igualdade ou expressão regular, com prévia e aplicação reversível
- [x] Histórico de validação e resumo de canais que mudaram de estado
- [x] Backup SQLite consistente e restauração com preservação do banco anterior
- [x] Catálogo Inteligente: normalização de nomes com acentos/pontuação, grupos de possíveis repetições, metadados ausentes e escolha persistente de canal principal sem exclusão automática

> Os módulos de evolução estão em integração na branch `feat/panelx-control-theme`. A compilação e os testes automatizados precisam concluir nesta revisão; validação prática da interface e dos fluxos reais continua sendo parte do aceite.

## Dados locais
No Windows, o banco fica em `%APPDATA%\\XC_VM Organizer\\organizer.db`. As playlists originais não são alteradas.

## Desenvolvimento
Na raiz do projeto, no PowerShell:

```powershell
go mod tidy
go test ./...
cd frontend
npm install
cd ..
wails dev
```

## Observações
- Validação de 300 mil links pode levar bastante tempo e gerar tráfego significativo. O usuário deve iniciar conscientemente e manter o aplicativo aberto.
- ACTIVE indica resposta HTTP bem-sucedida; INACTIVE é reservado a respostas 404/410. Falhas temporárias, autenticação e rate limit ficam como INDETERMINATE.
- Cada arquivo M3U e M3U Plus é limitado a 10 MiB; uma entrada individual que ultrapasse o limite gera erro explícito.
- O ZIP é gerado sob demanda e não duplica as linhas dos canais no banco.


## Evolução do produto

O plano completo está em [docs/ROADMAP.md](docs/ROADMAP.md). A branch `feat/full-product-evolution` reúne os módulos de edição, comparação, fontes remotas, montagem, deduplicação, regras, monitoramento e backup. A integração final ainda depende de build e validação prática no Windows.

## Plataformas

- Windows e Linux: aplicativos desktop nativos baseados em Wails.
- Android: cliente móvel separado, com interface responsiva e fluxo de arquivos adaptado a permissões e armazenamento Android. O Wails v2 atual não gera APK; a implementação Android será feita como alvo próprio, compartilhando contratos e regras de negócio quando tecnicamente viável.
- iOS não faz parte do escopo atual.

