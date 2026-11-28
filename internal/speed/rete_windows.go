package speed

import (
	"encoding/binary"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetBestRoute = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetBestRoute")

const ifTypeWifi = 71 // IF_TYPE_IEEE80211

func dettagliSistema(c *Collegamento) {
	// Gateway: la route che Windows userebbe per 1.1.1.1.
	var riga [14]uint32 // MIB_IPFORWARDROW
	dest := binary.LittleEndian.Uint32(net.IPv4(1, 1, 1, 1).To4())
	if r, _, _ := procGetBestRoute.Call(uintptr(dest), 0, uintptr(unsafe.Pointer(&riga[0]))); r == 0 {
		gw := make(net.IP, 4)
		binary.LittleEndian.PutUint32(gw, riga[3])
		if !gw.Equal(net.IPv4zero) && !gw.Equal(c.IP) {
			c.Gateway = gw
		}
	}

	// Velocità e nome "parlante" della scheda.
	dim := uint32(16 * 1024)
	for tentativi := 0; tentativi < 3; tentativi++ {
		buf := make([]byte, dim)
		primo := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_INET, 0, 0, primo, &dim)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return
		}
		for a := primo; a != nil; a = a.Next {
			for u := a.FirstUnicastAddress; u != nil; u = u.Next {
				if !u.Address.IP().Equal(c.IP) {
					continue
				}
				c.Nome = windows.UTF16PtrToString(a.FriendlyName)
				c.Wifi = a.IfType == ifTypeWifi
				tx, rx := float64(a.TransmitLinkSpeed)/1e6, float64(a.ReceiveLinkSpeed)/1e6
				if a.TransmitLinkSpeed == ^uint64(0) {
					tx = 0
				}
				c.VelocitaMbit = tx
				if rx != tx && a.ReceiveLinkSpeed != ^uint64(0) {
					c.RicezioneMbit = rx
				}
				return
			}
		}
		return
	}
}
