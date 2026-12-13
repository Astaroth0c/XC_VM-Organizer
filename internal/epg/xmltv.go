package epg

import (
 "encoding/xml"
 "fmt"
 "io"
 "strings"
)

type Channel struct { ID string; Name string; Icon string }
type Programme struct { ChannelID string; Start string; Stop string; Title string; Description string }
type channelXML struct { ID string `xml:"id,attr"`; DisplayNames []string `xml:"display-name"`; Icons []struct{Src string `xml:"src,attr"`} `xml:"icon"` }
type programmeXML struct { Channel string `xml:"channel,attr"`; Start string `xml:"start,attr"`; Stop string `xml:"stop,attr"`; Titles []string `xml:"title"`; Descriptions []string `xml:"desc"` }

func Parse(r io.Reader, onChannel func(Channel) error, onProgramme func(Programme) error) (int64,int64,error) {
 dec:=xml.NewDecoder(r); var channels,programmes int64
 for {
  tok,err:=dec.Token(); if err==io.EOF { break }; if err!=nil { return channels,programmes,fmt.Errorf("XMLTV inválido: %w",err) }
  start,ok:=tok.(xml.StartElement); if !ok { continue }
  switch start.Name.Local {
  case "channel":
   var x channelXML; if err=dec.DecodeElement(&x,&start);err!=nil{return channels,programmes,err}
   id:=strings.TrimSpace(x.ID); if id=="" {continue}; name:="";if len(x.DisplayNames)>0{name=strings.TrimSpace(x.DisplayNames[0])};icon:="";if len(x.Icons)>0{icon=strings.TrimSpace(x.Icons[0].Src)}
   if err=onChannel(Channel{ID:id,Name:name,Icon:icon});err!=nil{return channels,programmes,err};channels++
  case "programme":
   var x programmeXML;if err=dec.DecodeElement(&x,&start);err!=nil{return channels,programmes,err}
   if strings.TrimSpace(x.Channel)==""||len(x.Titles)==0{continue};desc:="";if len(x.Descriptions)>0{desc=strings.TrimSpace(x.Descriptions[0])}
   if err=onProgramme(Programme{ChannelID:strings.TrimSpace(x.Channel),Start:strings.TrimSpace(x.Start),Stop:strings.TrimSpace(x.Stop),Title:strings.TrimSpace(x.Titles[0]),Description:desc});err!=nil{return channels,programmes,err};programmes++
  }
 }
 if channels==0&&programmes==0{return 0,0,fmt.Errorf("o arquivo não contém canais ou programas XMLTV")}
 return channels,programmes,nil
}
