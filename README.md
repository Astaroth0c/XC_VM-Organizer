# XC_VM Organizer

Aplicativo desktop para importar, organizar, validar, dividir e exportar playlists M3U/M3U8 para uso com XC_VM.

## Stack
- Go + Wails v2
- React + TypeScript
- SQLite local com driver Go sem CGO

## Dados locais
No Windows, o banco é criado em `%APPDATA%\\XC_VM Organizer\\organizer.db`. A playlist original não é alterada.

## Funcionalidades
- [x] Interface desktop inicial
- [x] Seleção nativa de arquivos M3U/M3U8
- [x] Leitura sequencial em lotes de 500 entradas
- [x] Persistência de playlists e canais em SQLite/WAL
- [x] Armazenamento de nome, URL, grupo, atributos TVG, EXTINF e tags extras
- [x] Indicadores e progresso de importação
- [ ] Retomada automática de importações interrompidas
- [ ] Organização, busca e deduplicação assistida
- [ ] Validação profunda HTTP/HLS
- [ ] Divisão em pacotes de até 10 MiB
- [ ] Exportação M3U e M3U Plus

## Desenvolvimento
No PowerShell, na raiz do projeto:

```powershell
go mod tidy
go test ./...
cd frontend
npm install
cd ..
wails dev
```
