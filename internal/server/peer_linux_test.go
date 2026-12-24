package server

import "testing"

func TestBelongsTo(t *testing.T) {
	const connections = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 11 1
   1: 0100007F:0FA1 0100007F:1F90 01 00000000:00000000 00:00000000 00000000  1000        0 12 1
   2: 0100007F:0FA2 0100007F:1F90 01 00000000:00000000 00:00000000 00000000  1001        0 13 1
   3: 0100007F:1F90 0100007F:0FA2 01 00000000:00000000 00:00000000 00000000  1000        0 14 1
`
	for client, want := range map[string]bool{
		"127.0.0.1:4001": true,
		"127.0.0.1:4002": false,
		"127.0.0.1:4003": false,
	} {
		if got := belongsTo(1000, connections, client, "127.0.0.1:8080"); got != want {
			t.Errorf("%s: %v, want %v", client, got, want)
		}
	}
}
