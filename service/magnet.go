package service

import (
	"fmt"
	"strings"
)

var trackers = []string{
	"http://t.nyaatracker.com/announce",
	"http://tracker.kamigami.org:2710/announce",
	"http://share.camoe.cn:8080/announce",
	"http://opentracker.acgnx.se/announce",
	"http://anidex.moe:6969/announce",
	"http://t.acg.rip:6699/announce",
	"https://tr.bangumi.moe:9696/announce",
	"udp://tr.bangumi.moe:6969/announce",
	"http://open.acgtracker.com:1096/announce",
	"udp://tracker.opentrackr.org:1337/announce",
}

func BuildMagnet(hash string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("magnet:?xt=urn:btih:%s", hash))
	for _, tr := range trackers {
		b.WriteString("&tr=" + tr)
	}
	return b.String()
}
