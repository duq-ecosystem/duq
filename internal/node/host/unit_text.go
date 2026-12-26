package host

import (
	"fmt"
	"strconv"
	"strings"
)

const unitTemplate = `[Unit]
Description=Duq node
After=network-online.target
Wants=network-online.target

[Service]
User=root
Type=notify
NotifyAccess=main
TimeoutStartSec=infinity
EnvironmentFile=%s
ExecStart=%s
Restart=always

[Install]
WantedBy=multi-user.target
`

// unitText returns the text of the node's unit, which runs executable with envFile, each path written as systemd
// reads it. A percent sign begins a specifier in both and is doubled (systemd.unit(5)). The value of EnvironmentFile=
// is the path whole, never quoted. The command line of ExecStart= is split at white space, so the executable is one
// quoted item, its escapes those of systemd.syntax(7), which strconv.Quote writes.
func unitText(envFile, executable string) []byte {
	return fmt.Appendf(nil, unitTemplate, strings.ReplaceAll(envFile, "%", "%%"), strconv.Quote(strings.ReplaceAll(executable, "%", "%%")))
}
