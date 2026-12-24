package server

import (
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// Columns of /proc/net/tcp, which lists every connection and the user it belongs to.
const (
	localColumn  = 1
	remoteColumn = 2
	userColumn   = 7
)

// fromSameUser reports whether a program of the user that runs Signoff sent the request.
func fromSameUser(r *http.Request) bool {
	server, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok {
		return false
	}
	var connections strings.Builder
	for _, table := range []string{"/proc/self/net/tcp", "/proc/self/net/tcp6"} {
		data, _ := os.ReadFile(table)
		connections.Write(data)
	}
	return belongsTo(os.Getuid(), connections.String(), r.RemoteAddr, server.String())
}

func belongsTo(user int, connections, client, server string) bool {
	from, to, found := hexPort(client), hexPort(server), false
	for line := range strings.Lines(connections) {
		f := strings.Fields(line)
		if len(f) <= userColumn || !strings.HasSuffix(f[localColumn], from) || !strings.HasSuffix(f[remoteColumn], to) {
			continue
		}
		if f[userColumn] != strconv.Itoa(user) {
			return false
		}
		found = true
	}
	return found
}

// hexPort returns the port the way /proc/net/tcp writes it, such as ":1F90".
func hexPort(address string) string {
	_, port, _ := net.SplitHostPort(address)
	n, _ := strconv.Atoi(port)
	hex := strings.ToUpper(strconv.FormatInt(int64(n), 16))
	return ":" + strings.Repeat("0", max(0, 4-len(hex))) + hex
}
