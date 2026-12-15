import {startTask,finishTask} from './taskBus';
import { useEffect, useState } from 'react';
import { GetCatalogInsights, SaveCatalogCanonicalChoice, DeleteCatalogCanonicalChoice } from '../wailsjs/go/main/App';

type Playlist={id:number;name:string;streamCount:number};
type Candidate={streamId:number;name:string;category:string;tvgId:string;urlHost:string};
type Group={key:string;displayName:string;count:number;categories:string[];tvgIds:string[];candidates:Candidate[];decisionStreamId:number};
type Report={playlistId:number;total:number;missingTvgId:number;missingName:number;uniqueNames:number;possibleDuplicates:number;groups:Group[]};
type Props={playlists:Playlist[];selectedPlaylist:number;onPlaylistChange:(id:number)=>void;onMessage:(message:string)=>void};

export default function CatalogPanel({playlists,selectedPlaylist,onPlaylistChange,onMessage}:Props){
 const [report,setReport]=useState<Report|null>(null);
 const [choices,setChoices]=useState<Record<string,number>>({});
 const [loading,setLoading]=useState(false);
 const [saving,setSaving]=useState('');
 const [filter,setFilter]=useState('');
 const load=async()=>{
  if(!selectedPlaylist){setReport(null);return}
  const task=startTask('Análise de identidade do catálogo','Catálogo','Agrupando canais semelhantes e possíveis duplicidades');setLoading(true);
  try{const r=await GetCatalogInsights(selectedPlaylist);setReport(r);setChoices(Object.fromEntries(r.groups.map(g=>[g.key,g.decisionStreamId||g.candidates[0]?.streamId||0])));finishTask(task,'completed',r.groups.length.toLocaleString('pt-BR')+' grupos analisados')}
  catch(e){finishTask(task,'failed',String(e));onMessage('Falha na análise do catálogo: '+String(e))}
  finally{setLoading(false)}
 };
 useEffect(()=>{load()},[selectedPlaylist]);
 const visible=(report?.groups||[]).filter(g=>(g.displayName+' '+g.categories.join(' ')+' '+g.tvgIds.join(' ')).toLowerCase().includes(filter.toLowerCase()));
 const save=async(g:Group)=>{
  const id=choices[g.key];if(!id)return;
  setSaving(g.key);
  try{await SaveCatalogCanonicalChoice(selectedPlaylist,g.key,id);onMessage('Escolha principal salva para '+g.displayName+'. Nenhum canal foi alterado ou apagado.');await load()}
  catch(e){onMessage('Não foi possível salvar a escolha: '+String(e))}
  finally{setSaving('')}
 };
 const clear=async(g:Group)=>{
  setSaving(g.key);
  try{await DeleteCatalogCanonicalChoice(selectedPlaylist,g.key);onMessage('Escolha principal removida. Os canais continuam intactos.');await load()}
  catch(e){onMessage('Não foi possível remover a escolha: '+String(e))}
  finally{setSaving('')}
 };
 return <section className="data-panel">
  <div className="panel-toolbar"><div><h2>Catálogo inteligente de canais</h2><p>Reconhecimento de nomes semelhantes, metadados incompletos e escolhas canônicas — sem mesclar ou apagar registros.</p></div><select className="playlist-select" value={selectedPlaylist} onChange={e=>onPlaylistChange(Number(e.target.value))}>{playlists.map(p=><option key={p.id} value={p.id}>{p.name}</option>)}</select></div>
  <div className="workflow-actions"><button className="primary-action" disabled={!selectedPlaylist||loading} onClick={load}>{loading?'Analisando catálogo...':'Analisar novamente'}</button><span className="catalog-status">{report?report.total.toLocaleString('pt-BR')+' canais analisados':'Aguardando análise'}</span></div>
  {report&&<><div className="validation-cards">
   <article><small>CANAIS ANALISADOS</small><strong>{report.total.toLocaleString('pt-BR')}</strong></article>
   <article><small>NOMES ÚNICOS NORMALIZADOS</small><strong>{report.uniqueNames.toLocaleString('pt-BR')}</strong></article>
   <article><small>SEM TVG-ID</small><strong>{report.missingTvgId.toLocaleString('pt-BR')}</strong></article>
   <article><small>POSSÍVEIS REPETIÇÕES</small><strong>{report.possibleDuplicates.toLocaleString('pt-BR')}</strong></article>
  </div>
  <div className="evolution-toolbar"><label>Filtrar grupos<input value={filter} onChange={e=>setFilter(e.target.value)} placeholder="Nome, categoria ou TVG ID"/></label><span>{visible.length} grupos exibidos · até 100 grupos por análise</span></div>
  <div className="evolution-list">{visible.map(g=><article className="duplicate-card" key={g.key}>
   <div className="duplicate-heading"><span className="compare-kind ambiguous">{g.count} registros</span><strong>{g.displayName}</strong><small>Nome normalizado: {g.key} · {g.categories.length} categoria(s) · {g.tvgIds.length} TVG ID(s)</small></div>
   <div className="table-wrap"><table className="data-table"><thead><tr><th>Canal candidato</th><th>Categoria</th><th>TVG ID</th><th>Servidor</th><th>Escolher principal</th></tr></thead><tbody>{g.candidates.map(c=><tr key={c.streamId}><td><strong>{c.name||'(sem nome)'}</strong><small className="sub-cell">ID interno {c.streamId}</small></td><td>{c.category}</td><td>{c.tvgId||'—'}</td><td>{c.urlHost||'—'}</td><td><label className="canonical-choice"><input type="radio" name={'catalog-'+g.key} checked={choices[g.key]===c.streamId} onChange={()=>setChoices(v=>({...v,[g.key]:c.streamId}))}/> Principal</label></td></tr>)}</tbody></table></div>
   <div className="evolution-actions"><button className="primary-action" disabled={!choices[g.key]||saving===g.key} onClick={()=>save(g)}>{saving===g.key?'Salvando...':'Salvar escolha'}</button>{g.decisionStreamId>0&&<button className="secondary-action" disabled={saving===g.key} onClick={()=>clear(g)}>Limpar escolha</button>}</div>
  </article>)}{visible.length===0&&<div className="empty-state">{loading?'Analisando...':'Nenhum grupo semelhante encontrado com esse filtro.'}</div>}</div>
  <p className="module-note">A normalização ignora diferenças entre maiúsculas/minúsculas, acentos e pontuação. Os grupos são sugestões, não prova de que os canais são iguais. A escolha principal fica registrada como metadado de revisão; não altera URLs, categorias, nomes, listas de origem nem remove canais. Cada grupo mostra até cinco candidatos para manter a interface leve.</p></>}
 </section>
}
