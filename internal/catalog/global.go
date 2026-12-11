package catalog

import (
 "database/sql"
 "fmt"
 "net/url"
 "sort"
 "strings"
)

type GlobalCandidate struct {
 StreamID int64 `json:"streamId"`
 PlaylistID int64 `json:"playlistId"`
 PlaylistName string `json:"playlistName"`
 Name string `json:"name"`
 Category string `json:"category"`
 TVGID string `json:"tvgId"`
 URLHost string `json:"urlHost"`
}
type GlobalGroup struct {
 Key string `json:"key"`
 MatchType string `json:"matchType"`
 DisplayName string `json:"displayName"`
 Count int `json:"count"`
 PlaylistCount int `json:"playlistCount"`
 Categories []string `json:"categories"`
 TVGIDs []string `json:"tvgIds"`
 Candidates []GlobalCandidate `json:"candidates"`
}
type GlobalReport struct {
 Playlists int64 `json:"playlists"`
 TotalStreams int64 `json:"totalStreams"`
 UniqueIdentities int64 `json:"uniqueIdentities"`
 CrossPlaylistGroups int64 `json:"crossPlaylistGroups"`
 CrossPlaylistStreams int64 `json:"crossPlaylistStreams"`
 Groups []GlobalGroup `json:"groups"`
}
func AnalyzeGlobal(db *sql.DB, limit int)(GlobalReport,error){
 if limit<1||limit>1000{limit=200}
 report:=GlobalReport{Groups:[]GlobalGroup{}}
 if err:=db.QueryRow("SELECT COUNT(*) FROM playlists").Scan(&report.Playlists);err!=nil{return report,err}
 if err:=db.QueryRow("SELECT COUNT(*) FROM streams").Scan(&report.TotalStreams);err!=nil{return report,err}
 rows,err:=db.Query(`SELECT s.id,s.playlist_id,p.name,s.name,s.group_title,s.tvg_id,s.url
 FROM streams s JOIN playlists p ON p.id=s.playlist_id ORDER BY s.position`)
 if err!=nil{return report,err};defer rows.Close()
 type agg struct{g GlobalGroup; playlists map[int64]bool; cats map[string]bool; ids map[string]bool}
 groups:=map[string]*agg{}
 identities:=map[string]bool{}
 for rows.Next(){
  var c GlobalCandidate;var rawURL string
  if err=rows.Scan(&c.StreamID,&c.PlaylistID,&c.PlaylistName,&c.Name,&c.Category,&c.TVGID,&rawURL);err!=nil{return report,err}
  c.Category=strings.TrimSpace(c.Category);if c.Category==""{c.Category="(Sem categoria)"}
  if u,e:=url.Parse(rawURL);e==nil{c.URLHost=strings.ToLower(u.Hostname())}
  nameKey:=Normalize(c.Name);tvg:=strings.TrimSpace(c.TVGID)
  if nameKey==""&&tvg==""{continue}
  key,kind:="",""
  if tvg!=""{key="tvg:"+strings.ToLower(tvg);kind="TVG-ID"}else if len(nameKey)>=3{key="name:"+nameKey;kind="Nome normalizado"}else{continue}
  identities[key]=true
  a:=groups[key]
  if a==nil{a=&agg{g:GlobalGroup{Key:key,MatchType:kind,DisplayName:c.Name,Candidates:[]GlobalCandidate{},Categories:[]string{},TVGIDs:[]string{}},playlists:map[int64]bool{},cats:map[string]bool{},ids:map[string]bool{}};groups[key]=a}
  a.g.Count++;a.playlists[c.PlaylistID]=true;a.cats[c.Category]=true;if tvg!=""{a.ids[tvg]=true}
  if len(a.g.Candidates)<12{a.g.Candidates=append(a.g.Candidates,c)}
 }
 if err=rows.Err();err!=nil{return report,err}
 report.UniqueIdentities=int64(len(identities))
 for _,a:=range groups{
  a.g.PlaylistCount=len(a.playlists)
  if a.g.PlaylistCount<2{continue}
  for v:=range a.cats{a.g.Categories=append(a.g.Categories,v)}
  for v:=range a.ids{a.g.TVGIDs=append(a.g.TVGIDs,v)}
  sort.Strings(a.g.Categories);sort.Strings(a.g.TVGIDs)
  report.CrossPlaylistGroups++;report.CrossPlaylistStreams+=int64(a.g.Count)
  report.Groups=append(report.Groups,a.g)
 }
 sort.Slice(report.Groups,func(i,j int)bool{if report.Groups[i].PlaylistCount!=report.Groups[j].PlaylistCount{return report.Groups[i].PlaylistCount>report.Groups[j].PlaylistCount};if report.Groups[i].Count!=report.Groups[j].Count{return report.Groups[i].Count>report.Groups[j].Count};return report.Groups[i].DisplayName<report.Groups[j].DisplayName})
 if len(report.Groups)>limit{report.Groups=report.Groups[:limit]}
 return report,nil
}
var _ = fmt.Sprintf
