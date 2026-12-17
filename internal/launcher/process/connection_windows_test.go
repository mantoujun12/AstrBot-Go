//go:build windows

package process

import (
	"encoding/binary"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
)

func TestParseTCP4TableAndMatchConnection(t *testing.T) {
	rowData := make([]byte, tcp4RowSize)
	binary.LittleEndian.PutUint32(rowData[0:4], mibTCPStateEstab)
	copy(rowData[4:8], []byte{127, 0, 0, 1})
	rowData[8], rowData[9] = 0x18, 0x29 // 6185 in network byte order
	copy(rowData[12:16], []byte{127, 0, 0, 1})
	rowData[16], rowData[17] = 0x30, 0x39 // 12345 in network byte order
	binary.LittleEndian.PutUint32(rowData[20:24], 4321)

	data := make([]byte, tcp4TableHeaderSize+tcp4RowSize)
	binary.LittleEndian.PutUint32(data[:tcp4TableHeaderSize], 1)
	copy(data[tcp4TableHeaderSize:], rowData)

	rows, ok := parseTCP4Table(data)
	if !ok || len(rows) != 1 {
		t.Fatalf("rows=%v ok=%v, want one row", rows, ok)
	}
	row := rows[0]
	if row.owningPID != 4321 || row.local.port != 6185 || row.remote.port != 12345 {
		t.Fatalf("row = %+v", row)
	}
	server := tcpConnectionEndpoint{addr: netip.MustParseAddr("127.0.0.1"), port: 6185}
	client := tcpConnectionEndpoint{addr: netip.MustParseAddr("127.0.0.1"), port: 12345}
	if !row.matches(server, client) {
		t.Fatal("established loopback connection did not match")
	}
	if row.matches(server, tcpConnectionEndpoint{addr: client.addr, port: 12346}) {
		t.Fatal("different remote port matched")
	}
	if row.matches(tcpConnectionEndpoint{addr: server.addr, port: 6186}, client) {
		t.Fatal("different local port matched")
	}
	otherState := row
	otherState.state = 2
	if otherState.matches(server, client) {
		t.Fatal("non-established connection matched")
	}
}

func TestParseTCP6TableAndMatchConnection(t *testing.T) {
	rowData := make([]byte, tcp6RowSize)
	rowData[15] = 1 // ::1
	binary.BigEndian.PutUint32(rowData[16:20], 7)
	rowData[20], rowData[21] = 0x18, 0x29 // 6185
	rowData[24+15] = 1                    // ::1
	binary.BigEndian.PutUint32(rowData[40:44], 9)
	rowData[44], rowData[45] = 0x30, 0x39 // 12345
	binary.LittleEndian.PutUint32(rowData[48:52], mibTCPStateEstab)
	binary.LittleEndian.PutUint32(rowData[52:56], 4321)

	data := make([]byte, tcp6TableHeaderSize+tcp6RowSize)
	binary.LittleEndian.PutUint32(data[:tcp6TableHeaderSize], 1)
	copy(data[tcp6TableHeaderSize:], rowData)

	rows, ok := parseTCP6Table(data)
	if !ok || len(rows) != 1 {
		t.Fatalf("rows=%v ok=%v, want one row", rows, ok)
	}
	row := rows[0]
	if row.owningPID != 4321 || row.local.port != 6185 || row.remote.port != 12345 {
		t.Fatalf("row = %+v", row)
	}
	if row.local.scope != 7 || row.remote.scope != 9 {
		t.Fatalf("scopes = %d/%d, want 7/9", row.local.scope, row.remote.scope)
	}
	server := tcpConnectionEndpoint{addr: netip.MustParseAddr("::1"), port: 6185, scope: 7}
	client := tcpConnectionEndpoint{addr: netip.MustParseAddr("::1"), port: 12345, scope: 9}
	if !row.matches(server, client) {
		t.Fatal("established IPv6 loopback connection did not match")
	}
	server.scope = 8
	if row.matches(server, client) {
		t.Fatal("different scope ID matched")
	}
}

func TestParseTCPTableRejectsShortBuffers(t *testing.T) {
	if _, ok := parseTCP4Table([]byte{1, 2, 3}); ok {
		t.Fatal("short IPv4 table accepted")
	}
	if _, ok := parseTCP6Table([]byte{1, 2, 3}); ok {
		t.Fatal("short IPv6 table accepted")
	}
}

func TestOwnsDashboardConnectionChecksLiveGuardState(t *testing.T) {
	manager := NewManager()
	server := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 6185}
	client := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 50000}
	if manager.OwnsDashboardConnection("missing", client, server) {
		t.Fatal("missing instance accepted")
	}
	cases := map[string]instanceEntry{
		"guard":      {kind: slotGuard},
		"starting":   {kind: slotStarting},
		"stopping":   {kind: slotStopping, dashboardEnabled: true, port: 6185},
		"off":        {kind: slotLive, dashboardEnabled: false, port: 6185, launchExited: &atomic.Bool{}},
		"unmanaged":  {kind: slotLive, dashboardEnabled: true, port: 6185, launchExited: &atomic.Bool{}},
		"noExitFlag": {kind: slotLive, dashboardEnabled: true, port: 6185},
	}
	for id, entry := range cases {
		manager.slots[id] = entry
		if manager.OwnsDashboardConnection(id, client, server) {
			t.Errorf("ineligible slot %q accepted", id)
		}
	}
}
