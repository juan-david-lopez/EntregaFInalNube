package main

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// CORE FUNCTIONS
// ============================================================================

func obtenerMetricasVM(vm *EstadoVM) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[ERROR] Panic en %s: %v", vm.Nombre, r)
		}
	}()

	cmdStr := `vmstat 1 2 | tail -1 | awk '{print 100 - $15}'; free -m | awk '/Mem:/ {print $3/$2 * 100}'`
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ssh", "-q", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR", "-o", "ConnectTimeout=5", "-p", fmt.Sprintf("%d", vm.PuertoSSH), fmt.Sprintf("root@%s", vm.IP), cmdStr)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	mutex.Lock()
	defer mutex.Unlock()

	if err != nil || stdout.Len() == 0 {
		vm.Estado = "error"
		vm.Disponible = false
		vm.CPU = 0
		vm.RAM = 0
		return
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) >= 2 {
		var cpu, ram float64
		_, errCpu := fmt.Sscanf(strings.TrimSpace(lines[0]), "%f", &cpu)
		_, errRam := fmt.Sscanf(strings.TrimSpace(lines[1]), "%f", &ram)
		if errCpu == nil && errRam == nil {
			vm.CPU = cpu
			vm.RAM = ram
			vm.Estado = "online"
			vm.Disponible = true
			vm.UltimaLectura = time.Now()
		} else {
			vm.Estado = "error_parse"
			vm.Disponible = false
			vm.CPU = 0
			vm.RAM = 0
		}
	} else {
		vm.Estado = "error_parse"
		vm.Disponible = false
		vm.CPU = 0
		vm.RAM = 0
	}
}

func monitorLoop() {
	for {
		mutex.RLock()
		freq := config.CheckFreq
		mutex.RUnlock()

		if freq < 1 {
			freq = 5
		}

		var wg sync.WaitGroup
		for _, vm := range vms {
			wg.Add(1)
			go func(v *EstadoVM) {
				defer wg.Done()
				obtenerMetricasVM(v)
			}(vm)
		}
		wg.Wait()

		mutex.Lock()
		var sumCpu float64
		var count int
		vm1On := vms["vm1"].Disponible
		vm2On := vms["vm2"].Disponible

		if vm1On {
			sumCpu += vms["vm1"].CPU
			count++
		}
		if vm2On {
			sumCpu += vms["vm2"].CPU
			count++
		}

		avgCpu := 0.0
		if count > 0 {
			avgCpu = sumCpu / float64(count)
		}

		// AutoScaler Logic
		if avgCpu >= config.CpuUpper && count > 0 {
			highCpuSeconds += freq
			lowCpuSeconds = 0
		} else if avgCpu <= config.CpuLower && count > 0 {
			lowCpuSeconds += freq
			highCpuSeconds = 0
		} else {
			highCpuSeconds = 0
			lowCpuSeconds = 0
		}

		if highCpuSeconds >= config.HoldTime {
			if !vm1On || !vm2On {
				targetVM := "vm1"
				if vm1On {
					targetVM = "vm2"
				}
				lastAction = fmt.Sprintf("Scale OUT: Encendiendo %s (CPU Avg %.1f%% > %.1f%% por %ds)", vms[targetVM].Nombre, avgCpu, config.CpuUpper, highCpuSeconds)
				log.Println("[AUTOSCALE]", lastAction)
				go scaleOut(vms[targetVM])
			}
			highCpuSeconds = 0
		}

		if lowCpuSeconds >= config.HoldTime {
			if vm1On && vm2On {
				targetVM := "vm2" // Always shutdown VM2 first
				lastAction = fmt.Sprintf("Scale IN: Apagando %s (CPU Avg %.1f%% < %.1f%% por %ds)", vms[targetVM].Nombre, avgCpu, config.CpuLower, lowCpuSeconds)
				log.Println("[AUTOSCALE]", lastAction)
				go scaleIn(vms[targetVM])
			}
			lowCpuSeconds = 0
		}
		mutex.Unlock()

		time.Sleep(time.Duration(freq) * time.Second)
	}
}

// ============================================================================
