package importer
import("bufio";"fmt";"io";"os";"regexp";"strings")
type Stream struct{Position int;Name,URL,GroupTitle,TVGID,TVGName,TVGLogo,Duration,RawExtinf,ExtraTags string}
type Progress struct{ProcessedBytes,TotalBytes int64;Streams int}
var attrs=regexp.MustCompile(`([A-Za-z0-9_-]+)="([^"]*)"`)
func ParseFile(path string,batchSize int,onBatch func([]Stream)error,onProgress func(Progress))(int,error){
 f,e:=os.Open(path);if e!=nil{return 0,e};defer f.Close();info,e:=f.Stat();if e!=nil{return 0,e};if batchSize<1{batchSize=500}
 r:=bufio.NewReaderSize(f,1024*1024);batch:=make([]Stream,0,batchSize);var ext string;var tags []string;var bytes int64;count,pos:=0,0
 flush:=func()error{if len(batch)==0{return nil};if e:=onBatch(batch);e!=nil{return e};count+=len(batch);batch=batch[:0];if onProgress!=nil{onProgress(Progress{bytes,info.Size(),count})};return nil}
 for{line,re:=r.ReadString('\n');bytes+=int64(len(line));line=strings.TrimSpace(line);if line!=""{switch{case strings.HasPrefix(line,"#EXTINF:"):ext=line;tags=nil
 case strings.HasPrefix(line,"#"):if ext!=""{tags=append(tags,line)}
 default:if ext!=""{pos++;batch=append(batch,parse(pos,ext,tags,line));ext="";tags=nil;if len(batch)>=batchSize{if e:=flush();e!=nil{return count,e}}}}};if re==io.EOF{break};if re!=nil{return count,re}}
 if e:=flush();e!=nil{return count,e};if onProgress!=nil{onProgress(Progress{info.Size(),info.Size(),count})};return count,nil
}
func parse(pos int,ext string,tags []string,url string)Stream{s:=Stream{Position:pos,URL:url,RawExtinf:ext,ExtraTags:strings.Join(tags,"\n")};m:=map[string]string{};for _,a:=range attrs.FindAllStringSubmatch(ext,-1){m[strings.ToLower(a[1])]=a[2]};s.GroupTitle=m["group-title"];s.TVGID=m["tvg-id"];s.TVGName=m["tvg-name"];s.TVGLogo=m["tvg-logo"];if i:=strings.Index(ext,",");i>=0{s.Name=strings.TrimSpace(ext[i+1:])};if i:=strings.Index(ext,":");i>=0{if j:=strings.Index(ext,",");j>i{s.Duration=strings.TrimSpace(ext[i+1:j])}};return s}
func ValidatePlaylist(path string)error{f,e:=os.Open(path);if e!=nil{return e};defer f.Close();line,e:=bufio.NewReader(f).ReadString('\n');if e!=nil&&e!=io.EOF{return e};if !strings.HasPrefix(strings.TrimSpace(line),"#EXTM3U"){return fmt.Errorf("o arquivo não começa com #EXTM3U")};return nil}
