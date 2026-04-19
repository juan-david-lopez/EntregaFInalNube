package main

import (
	"fmt"
	"log"
	"os/exec"
	"strings"
	"time"
)

// SCALING ACTIONS
// ============================================================================

func reloadHAProxy(activeIPs []string) {
	log.Printf("[HAPROXY] Updating with IPs: %v", activeIPs)

	var confBuilder strings.Builder
	confBuilder.WriteString(`global
    log /dev/log local0
    log /dev/log local1 notice
    chroot /var/lib/haproxy
    stats socket /run/haproxy/admin.sock mode 660 level admin
    stats timeout 30s
    user haproxy
    group haproxy
    daemon
defaults
    log global
    mode http
    option httplog
    option dontlognull
    timeout connect 5000
    timeout client  50000
    timeout server  50000
backend servidores_imagenes
    balance roundrobin
`)

	for i, ip := range activeIPs {
		confBuilder.WriteString(fmt.Sprintf("    server img%d %s:8080 check\n", i+1, ip))
	}

	confBuilder.WriteString(`frontend http_front
    bind *:80
    default_backend servidores_imagenes
`)

	confData := confBuilder.String()

	// SSH to VM0 to write config and reload
	cmdStr := fmt.Sprintf("echo '%s' > /etc/haproxy/haproxy.cfg && systemctl reload haproxy", confData)
	cmd := exec.Command("ssh", "-q", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "root@"+VM0_IP, cmdStr)
	out, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("[ERROR] HAProxy Reload: %v - %s", err, out)
	} else {
		log.Printf("[HAPROXY] Reload OK")
	}
}

func scaleOut(vm *EstadoVM) {
	log.Printf("[VBOX] Starting %s...", vm.Nombre)
	exec.Command("vboxmanage", "startvm", vm.Nombre, "--type", "headless").Run()
	time.Sleep(15 * time.Second) // Wait for boot

	mutex.RLock()
	var ips []string
	if vms["vm1"].Disponible || vm.Nombre == vms["vm1"].Nombre {
		ips = append(ips, vms["vm1"].IP)
	}
	if vms["vm2"].Disponible || vm.Nombre == vms["vm2"].Nombre {
		ips = append(ips, vms["vm2"].IP)
	}
	mutex.RUnlock()

	reloadHAProxy(ips)
}

func scaleIn(vm *EstadoVM) {
	log.Printf("[VBOX] Stopping %s...", vm.Nombre)
	exec.Command("vboxmanage", "controlvm", vm.Nombre, "poweroff").Run()

	mutex.RLock()
	var ips []string
	if vms["vm1"].Disponible && vm.Nombre != vms["vm1"].Nombre {
		ips = append(ips, vms["vm1"].IP)
	}
	if vms["vm2"].Disponible && vm.Nombre != vms["vm2"].Nombre {
		ips = append(ips, vms["vm2"].IP)
	}
	mutex.RUnlock()

	reloadHAProxy(ips)
}

// ============================================================================
