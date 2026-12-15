import {startTask,finishTask} from './taskBus';
import { useEffect,useMemo,useState } from 'react';
import { GetGlobalCatalogInsights } from '../wailsjs/go/main/App';

type Candidate={streamId:number;playlistId:number;playlistName:string;name:string;category:string;tvgId:string;urlHost:string};
type Group={key:string;matchType:string;displayName:string;count:number;playlistCount:number;categories:string[];tvgIds:string[];candidates:Candidate[]};
type Report={playlists:number;totalStreams:number;uniqueIdentities:number;crossPlaylistGroups:number;crossPlaylistStreams:number;groups:Group[]};

export default function GlobalCatalogPanel(){
 const [report,setReport]=useState<Report|null>(null);
 const [loading,setLoading]=useState(false);
 const [filter,setFilter]=useState('');
 const [limit,setLimit]=useState(200);
 const load=async()=>{const task=startTask('Análise do catálogo global','Catálogo Global','Cruza identidades entre todas as playlists');setLoading(true);try{const r=await GetGlobalCatalogInsights(limit);setReport(r);finishTask(task,'completed',r.crossPlaylistGroups.toLocaleString('pt-BR')+' grupos encontrados entre playlists')}catch(e){finishTask(task,'failed',String(e));console.error(e)}finally{setLoading(false)}};
 useEffect(()=>{load()},[limit]);
 const visible=useMemo(()=>report?.groups.filter(g=>(g.displayName+' '+g.matchType+' '+g.categories.join(' ')+' '+g.tvgIds.join(' ')+' '+g.candidates.map(c=>c.playlistName).join(' ')).toLocaleLowerCase().includes(filter.toLocaleLowerCase()))||[],[report,filter]);
 return <section className="data-panel">
  <div className="panel-toolbar"><div><h2>Catálogo global de todas as playlists</h2><p>Encontra canais compartilhados entre listas diferentes. Primeiro compara TVG-ID; quando ele não existe, usa nome normalizado.</p></div><button className="secondary-action" onClick={load} disabled={loading}>{loading?'Analisando...':'↻ Atualizar análise'}</button></div>
  {report&&<>
   <div className="validation-cards">
    <article><small>PLAYLISTS</small><strong>{report.playlists.toLocaleString('pt-BR')}</strong></article>
    <article><small>CANAIS NO BANCO</small><strong>{report.totalStreams.toLocaleString('pt-BR')}</strong></article>
    <article><small>GRUPOS ENTRE LISTAS</small><strong>{report.crossPlaylistGroups.toLocaleString('pt-BR')}</strong></article>
    <article><small>CANAIS NOS GRUPOS</small><strong>{report.crossPlaylistStreams.toLocaleString('pt-BR')}</strong></article>
   </div>
   <div className="evolution-toolbar"><label>Pesquisar no catálogo<input value={filter} onChange={e=>setFilter(e.target.value)} placeholder="Canal, TVG-ID, categoria ou playlist"/></label><label>Limite de grupos<select value={limit} onChange={e=>setLimit(Number(e.target.value))}><option value={100}>100</option><option value={200}>200</option><option value={500}>500</option><option value={1000}>1.000</option></select></label><span>{visible.length} grupos exibidos</span></div>
   <div className="evolution-list">{visible.map(g=><article className="duplicate-card" key={g.key}>
    <div className="duplicate-heading"><span className="compare-kind ambiguous">{g.matchType}</span><strong>{g.displayName||'(sem nome)'}</strong><small>{g.count} registros em {g.playlistCount} playlists · {g.categories.length} categoria(s)</small></div>
    <div className="table-wrap"><table className="data-table"><thead><tr><th>Playlist</th><th>Canal</th><th>Categoria</th><th>TVG-ID</th><th>Servidor</th></tr></thead><tbody>{g.candidates.map(c=><tr key={c.playlistId+'-'+c.streamId}><td>{c.playlistName}</td><td><strong>{c.name||'(sem nome)'}</strong><small className="sub-cell">Registro #{c.streamId}</small></td><td>{c.category}</td><td>{c.tvgId||'—'}</td><td>{c.urlHost||'—'}</td></tr>)}</tbody></table></div>
    {g.count>g.candidates.length&&<p className="module-note">Exibindo {g.candidates.length} de {g.count} registros deste grupo.</p>}
   </article>)}{visible.length===0&&<div className="empty-state">{loading?'Analisando playlists...':'Nenhuma correspondência entre playlists diferentes foi encontrada.'}</div>}</div>
   <p className="module-note">A análise é somente leitura: não altera, mescla, renomeia ou exclui canais. Correspondência por TVG-ID tem prioridade. Sem TVG-ID, o sistema compara nomes ignorando acentos, maiúsculas e pontuação. Grupos são sugestões para revisão, não garantia de que os streams sejam idênticos. Cada grupo mostra até 12 registros para manter o desempenho.</p>
  </>}
 </section>
}
