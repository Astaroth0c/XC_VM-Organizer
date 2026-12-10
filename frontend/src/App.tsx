import { useRef, useState } from 'react';
import './App.css';

type NavItem = 'Visão geral' | 'Playlists' | 'Organização' | 'Validação' | 'Pacotes' | 'Exportações';

const navItems: { label: NavItem; icon: string }[] = [
  { label: 'Visão geral', icon: '▦' },
  { label: 'Playlists', icon: '▤' },
  { label: 'Organização', icon: '⌘' },
  { label: 'Validação', icon: '◉' },
  { label: 'Pacotes', icon: '▧' },
  { label: 'Exportações', icon: '⇧' },
];

function formatBytes(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

function App() {
  const [activePage, setActivePage] = useState<NavItem>('Visão geral');
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [isDragging, setIsDragging] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);

  const acceptFile = (file?: File) => {
    if (!file) return;
    const name = file.name.toLowerCase();
    if (!name.endsWith('.m3u') && !name.endsWith('.m3u8') && !name.endsWith('.txt')) {
      window.alert('Selecione um arquivo M3U, M3U8 ou TXT.');
      return;
    }
    setSelectedFile(file);
  };

  const pageDescriptions: Record<NavItem, string> = {
    'Visão geral': 'Gerencie suas listas IPTV em um só lugar.',
    Playlists: 'Importe e acompanhe suas listas de reprodução.',
    Organização: 'Prepare categorias e canais para organizar sua lista.',
    Validação: 'Verifique disponibilidade e integridade dos links.',
    Pacotes: 'Divida listas grandes em pacotes menores.',
    Exportações: 'Gere arquivos M3U e M3U Plus prontos para o XC_VM.',
  };

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-mark">X</div>
          <div className="brand-copy">
            <strong>XC_VM <span>ORGANIZER</span></strong>
            <small>PLAYLIST WORKSPACE</small>
          </div>
        </div>

        <div className="nav-caption">WORKSPACE</div>
        <nav className="main-nav" aria-label="Navegação principal">
          {navItems.map((item) => (
            <button
              className={`nav-item ${activePage === item.label ? 'active' : ''}`}
              key={item.label}
              onClick={() => setActivePage(item.label)}
            >
              <span className="nav-icon">{item.icon}</span>
              <span>{item.label}</span>
              {item.label === 'Playlists' && <span className="nav-count">0</span>}
            </button>
          ))}
        </nav>

        <div className="sidebar-bottom">
          <div className="sidebar-status"><span className="status-dot" /> Ambiente local</div>
          <div className="version-label">XC_VM Organizer <span>v0.1.0</span></div>
        </div>
      </aside>

      <main className="main-area">
        <header className="topbar">
          <div className="breadcrumb">Workspace <span>/</span> <strong>{activePage}</strong></div>
          <div className="topbar-right"><span className="local-pill"><span className="status-dot" /> PROCESSAMENTO LOCAL</span></div>
        </header>

        <section className="page-content">
          <div className="page-heading">
            <div>
              <div className="eyebrow">CENTRAL DE CONTROLE</div>
              <h1>{activePage === 'Visão geral' ? 'Visão geral' : activePage}</h1>
              <p>{pageDescriptions[activePage]}</p>
            </div>
            <div className="heading-chip"><span className="chip-icon">✦</span> Seu espaço de trabalho</div>
          </div>

          {activePage !== 'Visão geral' && (
            <div className="coming-panel">
              <div className="coming-icon">✧</div>
              <div>
                <h2>{activePage}</h2>
                <p>Esta área já está reservada na estrutura do aplicativo. Estamos construindo os módulos por etapas, começando pela importação segura de playlists.</p>
              </div>
              <span className="coming-tag">EM DESENVOLVIMENTO</span>
            </div>
          )}

          <div className="stats-grid">
            <article className="stat-card">
              <div className="stat-top"><span>PLAYLISTS</span><span className="stat-icon purple">▤</span></div>
              <div className="stat-value">0</div>
              <div className="stat-foot">Nenhuma lista importada</div>
            </article>
            <article className="stat-card">
              <div className="stat-top"><span>CANAIS</span><span className="stat-icon blue">◉</span></div>
              <div className="stat-value">0</div>
              <div className="stat-foot">Aguardando importação</div>
            </article>
            <article className="stat-card">
              <div className="stat-top"><span>VALIDADOS</span><span className="stat-icon green">✓</span></div>
              <div className="stat-value">0<span className="stat-unit">%</span></div>
              <div className="stat-foot">Nenhuma validação executada</div>
            </article>
            <article className="stat-card">
              <div className="stat-top"><span>PACOTES</span><span className="stat-icon orange">▧</span></div>
              <div className="stat-value">0</div>
              <div className="stat-foot">Limite planejado: 10 MB</div>
            </article>
          </div>

          <div className="section-title">
            <div><h2>Começar uma playlist</h2><p>Selecione um arquivo para preparar a importação.</p></div>
            <span className="step-label">ETAPA 01 <i /> IMPORTAÇÃO</span>
          </div>

          <section
            className={`dropzone ${isDragging ? 'dragging' : ''} ${selectedFile ? 'has-file' : ''}`}
            onDragOver={(event) => { event.preventDefault(); setIsDragging(true); }}
            onDragLeave={() => setIsDragging(false)}
            onDrop={(event) => { event.preventDefault(); setIsDragging(false); acceptFile(event.dataTransfer.files[0]); }}
            onClick={() => fileInput.current?.click()}
            role="button"
            tabIndex={0}
            onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') fileInput.current?.click(); }}
          >
            <input
              ref={fileInput}
              className="file-input"
              type="file"
              accept=".m3u,.m3u8,.txt"
              onChange={(event) => acceptFile(event.target.files?.[0])}
            />
            <div className="upload-symbol">{selectedFile ? '✓' : '↑'}</div>
            <div className="drop-copy">
              <h3>{selectedFile ? selectedFile.name : 'Arraste sua playlist para cá'}</h3>
              <p>{selectedFile ? `${formatBytes(selectedFile.size)} · Arquivo selecionado` : 'ou clique para procurar no seu computador'}</p>
              <div className="file-types"><span>M3U</span><span>M3U8</span><span>TXT</span><span>ARQUIVOS GRANDES</span></div>
            </div>
            <button className="browse-button" type="button" onClick={(event) => { event.stopPropagation(); fileInput.current?.click(); }}>
              {selectedFile ? 'Trocar arquivo' : 'Selecionar arquivo'} <span>↗</span>
            </button>
          </section>

          {selectedFile && (
            <div className="selected-notice">
              <span className="notice-check">✓</span>
              <div><strong>Arquivo pronto para a próxima etapa</strong><small>Apenas a seleção foi feita. A leitura e gravação no banco de dados ainda serão implementadas.</small></div>
              <button onClick={() => setSelectedFile(null)}>Remover</button>
            </div>
          )}

          <div className="bottom-grid">
            <section className="info-card">
              <div className="info-card-heading"><span className="mini-icon">⌁</span><h3>Fluxo de trabalho</h3></div>
              <div className="workflow">
                {['Importar playlist', 'Organizar canais', 'Validar links', 'Gerar pacotes', 'Exportar para XC_VM'].map((step, index) => (
                  <div className="workflow-step" key={step}><span>{String(index + 1).padStart(2, '0')}</span>{step}</div>
                ))}
              </div>
            </section>
            <section className="info-card limits-card">
              <div className="info-card-heading"><span className="mini-icon">◈</span><h3>Configuração de pacotes</h3></div>
              <div className="limit-row"><span>Divisão</span><strong>Por categoria e tamanho</strong></div>
              <div className="limit-row"><span>Tamanho máximo</span><strong>10 MB por arquivo</strong></div>
              <div className="limit-row"><span>Formatos de saída</span><strong>M3U + M3U Plus</strong></div>
              <div className="limit-note">A playlist original será preservada.</div>
            </section>
          </div>
          <footer className="footer-note">XC_VM ORGANIZER <span>•</span> FERRAMENTA LOCAL PARA PLAYLISTS IPTV</footer>
        </section>
      </main>
    </div>
  );
}

export default App;
