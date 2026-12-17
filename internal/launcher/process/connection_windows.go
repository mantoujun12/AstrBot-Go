//go:build windows

package process

import (
	"encoding/binary"
	"net"
	"net/netip"
	"runtime"
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/mantoujun12/AstrBot-Go/internal/launcher/platform"
)

const (
	afInet                      = 2
	afInet6                     = 23
	tcpTableOwnerPIDConnections = 4
	mibTCPStateEstab            = 5
	tcpTableMaxRetries          = 4
	errorInsufficientBuffer     = 122
	tcp4TableHeaderSize         = 4
	tcp4RowSize                 = 24
	tcp6TableHeaderSize         = 4
	tcp6RowSize                 = 56
)

var (
	iphlpapi                = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
)

type tcpConnectionEndpoint struct {
	addr  netip.Addr
	port  uint16
	scope uint32
}

type tcpOwnerRow struct {
	state     uint32
	local     tcpConnectionEndpoint
	remote    tcpConnectionEndpoint
	owningPID uint32
}

func (row tcpOwnerRow) matches(server, client tcpConnectionEndpoint) bool {
	if row.state != mibTCPStateEstab {
		return false
	}
	if row.local.addr != server.addr || row.local.port != server.port {
		return false
	}
	if row.remote.addr != client.addr || row.remote.port != client.port {
		return false
	}
	if server.addr.Is6() || client.addr.Is6() {
		if row.local.scope != server.scope || row.remote.scope != client.scope {
			return false
		}
	}
	return true
}

func connectionEndpointFromAddr(addr net.Addr) (tcpConnectionEndpoint, bool) {
	tcpAddr, ok := addr.(*net.TCPAddr)
	if !ok || tcpAddr == nil || tcpAddr.Port <= 0 || tcpAddr.Port > 65535 {
		return tcpConnectionEndpoint{}, false
	}
	ip, ok := netip.AddrFromSlice(tcpAddr.IP)
	if !ok {
		return tcpConnectionEndpoint{}, false
	}
	ip = ip.Unmap()
	if !ip.Is4() && !ip.Is6() {
		return tcpConnectionEndpoint{}, false
	}
	endpoint := tcpConnectionEndpoint{addr: ip, port: uint16(tcpAddr.Port)}
	if ip.Is6() && tcpAddr.Zone != "" {
		if zone, err := strconv.ParseUint(tcpAddr.Zone, 10, 32); err == nil {
			endpoint.scope = uint32(zone)
		} else if iface, err := net.InterfaceByName(tcpAddr.Zone); err == nil && iface != nil {
			endpoint.scope = uint32(iface.Index)
		}
	}
	return endpoint, true
}

func parseTCP4Table(data []byte) ([]tcpOwnerRow, bool) {
	if len(data) < tcp4TableHeaderSize {
		return nil, false
	}
	count := int(binary.LittleEndian.Uint32(data[:tcp4TableHeaderSize]))
	available := (len(data) - tcp4TableHeaderSize) / tcp4RowSize
	if count > available {
		count = available
	}
	rows := make([]tcpOwnerRow, 0, count)
	for index := 0; index < count; index++ {
		offset := tcp4TableHeaderSize + index*tcp4RowSize
		rowData := data[offset : offset+tcp4RowSize]
		rows = append(rows, tcpOwnerRow{
			state: binary.LittleEndian.Uint32(rowData[0:4]),
			local: tcpConnectionEndpoint{
				addr: netip.AddrFrom4([4]byte{rowData[4], rowData[5], rowData[6], rowData[7]}),
				port: binary.BigEndian.Uint16(rowData[8:10]),
			},
			remote: tcpConnectionEndpoint{
				addr: netip.AddrFrom4([4]byte{rowData[12], rowData[13], rowData[14], rowData[15]}),
				port: binary.BigEndian.Uint16(rowData[16:18]),
			},
			owningPID: binary.LittleEndian.Uint32(rowData[20:24]),
		})
	}
	return rows, true
}

func parseTCP6Table(data []byte) ([]tcpOwnerRow, bool) {
	if len(data) < tcp6TableHeaderSize {
		return nil, false
	}
	count := int(binary.LittleEndian.Uint32(data[:tcp6TableHeaderSize]))
	available := (len(data) - tcp6TableHeaderSize) / tcp6RowSize
	if count > available {
		count = available
	}
	rows := make([]tcpOwnerRow, 0, count)
	for index := 0; index < count; index++ {
		offset := tcp6TableHeaderSize + index*tcp6RowSize
		rowData := data[offset : offset+tcp6RowSize]
		var localAddr, remoteAddr [16]byte
		copy(localAddr[:], rowData[0:16])
		copy(remoteAddr[:], rowData[24:40])
		rows = append(rows, tcpOwnerRow{
			state: binary.LittleEndian.Uint32(rowData[48:52]),
			local: tcpConnectionEndpoint{
				addr:  netip.AddrFrom16(localAddr),
				port:  binary.BigEndian.Uint16(rowData[20:22]),
				scope: binary.BigEndian.Uint32(rowData[16:20]),
			},
			remote: tcpConnectionEndpoint{
				addr:  netip.AddrFrom16(remoteAddr),
				port:  binary.BigEndian.Uint16(rowData[44:46]),
				scope: binary.BigEndian.Uint32(rowData[40:44]),
			},
			owningPID: binary.LittleEndian.Uint32(rowData[52:56]),
		})
	}
	return rows, true
}

func fetchTCPTable(af uint32, class uint32) ([]byte, bool) {
	for attempt := 0; attempt < tcpTableMaxRetries; attempt++ {
		var size uint32
		result, _, _ := procGetExtendedTcpTable.Call(
			0,
			uintptr(unsafe.Pointer(&size)),
			0,
			uintptr(af),
			uintptr(class),
			0,
		)
		if result != errorInsufficientBuffer || size == 0 {
			return nil, false
		}
		buffer := make([]uint64, (int(size)+7)/8)
		result, _, _ = procGetExtendedTcpTable.Call(
			uintptr(unsafe.Pointer(&buffer[0])),
			uintptr(unsafe.Pointer(&size)),
			0,
			uintptr(af),
			uintptr(class),
			0,
		)
		runtime.KeepAlive(buffer)
		if result == 0 {
			byteLength := int(size)
			if byteLength == 0 || byteLength > len(buffer)*8 {
				return nil, false
			}
			raw := unsafe.Slice((*byte)(unsafe.Pointer(&buffer[0])), byteLength)
			data := make([]byte, byteLength)
			copy(data, raw)
			runtime.KeepAlive(buffer)
			return data, true
		}
		if result != errorInsufficientBuffer {
			return nil, false
		}
	}
	return nil, false
}

func connectionOwner(server, client net.Addr) (uint32, bool) {
	serverEndpoint, ok := connectionEndpointFromAddr(server)
	if !ok {
		return 0, false
	}
	clientEndpoint, ok := connectionEndpointFromAddr(client)
	if !ok {
		return 0, false
	}
	if serverEndpoint.addr.Is4() != clientEndpoint.addr.Is4() {
		return 0, false
	}
	var rows []tcpOwnerRow
	if serverEndpoint.addr.Is4() {
		data, fetched := fetchTCPTable(afInet, tcpTableOwnerPIDConnections)
		if !fetched {
			return 0, false
		}
		rows, ok = parseTCP4Table(data)
	} else {
		data, fetched := fetchTCPTable(afInet6, tcpTableOwnerPIDConnections)
		if !fetched {
			return 0, false
		}
		rows, ok = parseTCP6Table(data)
	}
	if !ok {
		return 0, false
	}
	for _, row := range rows {
		if row.owningPID != 0 && row.matches(serverEndpoint, clientEndpoint) {
			return row.owningPID, true
		}
	}
	return 0, false
}

func ownsConnection(job *platform.InstanceJob, client, server net.Addr) bool {
	if job == nil {
		return false
	}
	pid, ok := connectionOwner(server, client)
	if !ok {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	if !job.ContainsProcess(handle) {
		return false
	}
	owner, ok := connectionOwner(server, client)
	return ok && owner == pid
}
