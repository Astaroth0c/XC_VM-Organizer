package epg

import (
	"database/sql"
	"sort"
	"strings"
	"time"
)

type ScheduleEntry struct {
	ChannelID string `json:"channelId"`
	ChannelName string `json:"channelName"`
	PlaylistName string `json:"playlistName"`
	Start string `json:"start"`
	Stop string `json:"stop"`
	Title string `json:"title"`
	Description string `json:"description"`
}

func ParseXMLTVTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	layouts := []string{"20060102150405 -0700", "20060102150405 -0700 MST", "20060102150405"}
	var last error
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			if layout == "20060102150405" { return t.In(time.Local), nil }
			return t, nil
		} else { last = err }
	}
	return time.Time{}, last
}

// Upcoming returns a bounded, time-zone-aware guide sample for the selected playlist.
func Upcoming(db *sql.DB, playlistID int64, now time.Time, limit int) ([]ScheduleEntry, error) {
	if playlistID <= 0 { return []ScheduleEntry{}, nil }
	if limit < 1 || limit > 200 { limit = 100 }
	// XMLTV stores wall-clock digits before the explicit offset. A wide date window
	// keeps timezone differences from excluding programmes before Go parses them.
	cutoff := now.Add(-36 * time.Hour).Format("20060102150405")
	rows, err := db.Query(`SELECT p.channel_id,c.name,p.start_time,p.stop_time,p.title,p.description
		FROM epg_programmes p LEFT JOIN epg_channels c ON c.id=p.channel_id
		WHERE substr(p.start_time,1,14)>=? ORDER BY p.start_time LIMIT 10000`, cutoff)
	if err != nil { return nil, err }
	defer rows.Close()
	type timed struct { entry ScheduleEntry; start time.Time; stop time.Time }
	items := make([]timed, 0, limit)
	for rows.Next() {
		var item timed
		if err = rows.Scan(&item.entry.ChannelID,&item.entry.ChannelName,&item.entry.Start,&item.entry.Stop,&item.entry.Title,&item.entry.Description); err != nil { return nil, err }
		item.start, err = ParseXMLTVTime(item.entry.Start); if err != nil { continue }
		item.stop, err = ParseXMLTVTime(item.entry.Stop); if err != nil || item.stop.Before(now) { continue }
		if item.start.After(now.Add(48*time.Hour)) { continue }
		items = append(items,item)
	}
	if err = rows.Err(); err != nil { return nil, err }
	if err = rows.Close(); err != nil { return nil, err }
	playlistRows, err := db.Query("SELECT tvg_id,name FROM streams WHERE playlist_id=? AND tvg_id<>''", playlistID)
	if err != nil { return nil, err }
	names := map[string]string{}
	for playlistRows.Next() { var id,name string; if err=playlistRows.Scan(&id,&name);err!=nil{playlistRows.Close();return nil,err};if _,ok:=names[id];!ok{names[id]=name} }
	if err=playlistRows.Close();err!=nil{return nil,err}
	sort.Slice(items,func(i,j int)bool{return items[i].start.Before(items[j].start)})
	out:=make([]ScheduleEntry,0,limit)
	for _,item:=range items {
		item.entry.PlaylistName=names[item.entry.ChannelID]
		out=append(out,item.entry)
		if len(out)>=limit { break }
	}
	return out,nil
}
