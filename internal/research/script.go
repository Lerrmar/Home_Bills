package research

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed observer.js
var observer string

func script(hosts []string) string {
	h, _ := json.Marshal(hosts)
	return strings.Replace(observer, "HOSTS.includes", string(h)+".includes", 1)
}
