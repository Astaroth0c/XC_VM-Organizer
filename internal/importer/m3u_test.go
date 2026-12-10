package importer
import "testing"
func TestParseMetadata(t *testing.T){s:=parse(1,`#EXTINF:-1 tvg-id="abc" tvg-logo="logo" group-title="News",Canal`,[]string{"#EXTVLCOPT:test"},"https://example.test/a");if s.Name!="Canal"||s.GroupTitle!="News"||s.TVGID!="abc"||s.ExtraTags!="#EXTVLCOPT:test"{t.Fatalf("metadata lost: %#v",s)}}
