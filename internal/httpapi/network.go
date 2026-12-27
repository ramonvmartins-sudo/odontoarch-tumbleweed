package httpapi

import (
	"net"
	"net/http"
	"strings"
)

// virtualInterfacePrefixes cobre adaptadores de rede virtuais comuns
// (Docker, VPNs, bridges) que não são úteis para acessar o app pela LAN.
var virtualInterfacePrefixes = []string{
	"docker", "br-", "veth", "tun", "tap", "virbr", "vmnet", "vboxnet", "utun", "wg",
}

func isVirtualInterface(name string) bool {
	name = strings.ToLower(name)
	for _, prefix := range virtualInterfacePrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// LocalNetworkIPs lista os endereços IPv4 das interfaces de rede "reais" da
// máquina (Wi-Fi/Ethernet), para exibir ao usuário quais URLs usar em
// outros computadores da rede local. Interfaces virtuais (Docker, VPN,
// bridges) são ignoradas para não poluir a lista.
func LocalNetworkIPs() ([]string, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	var ips []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualInterface(iface.Name) {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() {
				continue
			}
			ips = append(ips, ip4.String())
		}
	}
	return ips, nil
}

func (h *Handler) handleNetworkInfo(w http.ResponseWriter, r *http.Request) {
	ips, err := LocalNetworkIPs()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"port": h.deps.NetworkPort,
		"ips":  ips,
	})
}
