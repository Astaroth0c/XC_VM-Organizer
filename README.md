# XC_VM Organizer

Aplicativo desktop para importar, explorar, validar, empacotar e exportar playlists M3U/M3U8 para XC_VM.

## Stack
- Go + Wails v2
- React + TypeScript
- SQLite local com WAL e driver Go sem CGO

## Funcionalidades
- [x] Importação sequencial M3U/M3U8 em lotes, sem alterar o original
- [x] Biblioteca de playlists e consulta paginada de canais
- [x] Filtro por categoria e pesquisa por nome, URL e TVG ID
- [x] Validação HTTP em lotes de 500 registros, até 20 workers e estados ACTIVE / INACTIVE / INDETERMINATE
- [x] Persistência dos resultados da validação
- [x] Empacotamento por categoria, dividindo arquivos em até 10 MiB
- [x] Exportação ZIP com M3U, M3U Plus e manifest.json\n- [x] Geração em fluxo, sem manter todos os pacotes na memória\n- [x] Verificação automática do ZIP e CRC de todos os arquivos antes de informar sucesso
- [ ] Verificação HLS avançada (manifestos e segmentos), análise MPEG-TS e retomada de validações interrompidas
- [x] Pausa segura e retomada de validações: resultados são gravados em lotes e canais já verificados são ignorados ao continuar
- [ ] Testes de carga automatizados com listas de 150 MB, 500 MB e 1 GB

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
