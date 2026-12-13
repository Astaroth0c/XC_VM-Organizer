package epg

import (
 "strings"
 "testing"
)

func TestParseXMLTV(t *testing.T) {
 input:=`<?xml version="1.0"?><tv><channel id="br.news"><display-name>Notícias</display-name><icon src="https://example.test/logo.png"/></channel><programme channel="br.news" start="20261211180000 -0300" stop="20261211190000 -0300"><title>Jornal</title><desc>Resumo</desc></programme></tv>`
 var gotChannel Channel;var gotProgramme Programme
 c,p,err:=Parse(strings.NewReader(input),func(x Channel)error{gotChannel=x;return nil},func(x Programme)error{gotProgramme=x;return nil})
 if err!=nil{t.Fatal(err)}
 if c!=1||p!=1{t.Fatalf("counts = %d/%d",c,p)}
 if gotChannel.ID!="br.news"||gotChannel.Name!="Notícias"||gotChannel.Icon==""{t.Fatalf("channel = %#v",gotChannel)}
 if gotProgramme.Title!="Jornal"||gotProgramme.ChannelID!="br.news"{t.Fatalf("programme = %#v",gotProgramme)}
}
func TestParseRejectsEmptyXMLTV(t *testing.T){
 _,_,err:=Parse(strings.NewReader("<tv></tv>"),func(Channel)error{return nil},func(Programme)error{return nil})
 if err==nil{t.Fatal("expected empty XMLTV error")}
}
