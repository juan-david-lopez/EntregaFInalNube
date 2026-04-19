package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"time"
)

// HTTP API & HANDLERS
// ============================================================================

func handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var newConf AutoScaleConfig
		if err := json.NewDecoder(r.Body).Decode(&newConf); err == nil {
			mutex.Lock()
			config.CpuUpper = newConf.CpuUpper
			config.CpuLower = newConf.CpuLower
			config.HoldTime = newConf.HoldTime
			config.CheckFreq = newConf.CheckFreq
			highCpuSeconds = 0
			lowCpuSeconds = 0
			mutex.Unlock()
			log.Printf("[CONFIG] Updated: %+v", newConf)
		}
	}
	mutex.RLock()
	json.NewEncoder(w).Encode(config)
	mutex.RUnlock()
}

func handleStress(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		var req struct {
			Target string `json:"target"`
			Load   int    `json:"load"`
			Time   int    `json:"time"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
			mutex.RLock()
			targetVM, exists := vms[req.Target]
			mutex.RUnlock()

			if exists {
				go func(ip string, load, t int) {
					log.Printf("[STRESS] Injecting %d%% load for %ds on %s", load, t, ip)
					cmdStr := fmt.Sprintf("nohup stress-ng -c 2 -l %d -t %ds > /dev/null 2>&1 &", load, t)
					exec.Command("ssh", "-q", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "root@"+ip, cmdStr).Run()
				}(targetVM.IP, req.Load, req.Time)
			}
		}
	}
	w.WriteHeader(http.StatusOK)
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	mutex.RLock()
	defer mutex.RUnlock()

	var cpuMax, cpuAvg, ramAvg float64
	var count int

	for _, vm := range vms {
		if vm.Disponible {
			count++
			if vm.CPU > cpuMax {
				cpuMax = vm.CPU
			}
			cpuAvg += vm.CPU
			ramAvg += vm.RAM
		}
	}

	if count > 0 {
		cpuAvg /= float64(count)
		ramAvg /= float64(count)
	}

	resp := RespuestaStatus{
		Timestamp:     time.Now(),
		VMsActivas:    vms,
		CargaPromedio: cpuAvg,
		CPUMaxima:     cpuMax,
		RAMPromedio:   ramAvg,
		Config:        config,
		LastAction:    lastAction,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func handleDashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, htmlTemplate)
}

const htmlTemplate = `<!DOCTYPE html>
<html>
<head>
    <title>Escalado Automático - HAProxy</title>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <style>
        body { font-family: 'Segoe UI', Tahoma, Geneva, Verdana, sans-serif; background: #f0f2f5; color: #333; margin: 0; padding: 20px; }
        .container { max-width: 1200px; margin: 0 auto; }
        h1 { text-align: center; color: #2c3e50; }
        .panel { background: white; border-radius: 8px; padding: 20px; margin-bottom: 20px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(300px, 1fr)); gap: 20px; }
        .card { border: 1px solid #ddd; border-radius: 6px; padding: 15px; }
        .status { display: inline-block; padding: 4px 8px; border-radius: 4px; font-weight: bold; font-size: 12px; }
        .online { background: #d4edda; color: #155724; }
        .offline { background: #f8d7da; color: #721c24; }
        .bar-bg { background: #e9ecef; height: 10px; border-radius: 5px; margin-top: 5px; overflow: hidden; }
        .bar-fg { background: #007bff; height: 100%; transition: width 0.3s; }
        .form-group { margin-bottom: 15px; }
        label { display: block; margin-bottom: 5px; font-weight: bold; }
        input, select { width: 100%; padding: 8px; border: 1px solid #ccc; border-radius: 4px; box-sizing: border-box; }
        button { background: #007bff; color: white; border: none; padding: 10px 15px; border-radius: 4px; cursor: pointer; font-weight: bold; }
        button:hover { background: #0056b3; }
        .action-log { font-family: monospace; background: #2c3e50; color: #2ecc71; padding: 10px; border-radius: 4px; margin-top: 10px; }
    </style>
</head>
<body>
    <div class="container">
        <h1>⚖️ Panel de Orquestación y Auto-Escalado</h1>

        <div class="grid">
            <div class="panel">
                <h3>⚙️ Configuración de Auto-Escalado</h3>
                <div class="form-group">
                    <label>Umbral CPU Máximo (%):</label>
                    <input type="number" id="cpu_upper" value="80">
                </div>
                <div class="form-group">
                    <label>Umbral CPU Mínimo (%):</label>
                    <input type="number" id="cpu_lower" value="20">
                </div>
                <div class="form-group">
                    <label>Tiempo de Sostenimiento (segs):</label>
                    <input type="number" id="hold_time" value="30">
                </div>
                <div class="form-group">
                    <label>Frecuencia de Muestreo (segs):</label>
                    <input type="number" id="check_freq" value="5">
                </div>
                <button onclick="saveConfig()">Guardar Configuración</button>
                
                <h4 style="margin-top: 20px;">Última Acción del AutoScaler:</h4>
                <div class="action-log" id="last_action">Ninguna</div>
            </div>

            <div class="panel">
                <h3>🔥 Simulador de Carga (stress-ng)</h3>
                <div class="form-group">
                    <label>Objetivo (VM):</label>
                    <select id="stress_target">
                        <option value="vm1">VMAPP-1</option>
                        <option value="vm2">VMAPP-2</option>
                          <option value="vm0">practicaAdmin_clonar (VM Base)</option>
                    </select>
                </div>
                <div class="form-group">
                    <label>Carga CPU (%):</label>
                    <input type="number" id="stress_load" value="90">
                </div>
                <div class="form-group">
                    <label>Duración (segs):</label>
                    <input type="number" id="stress_time" value="60">
                </div>
                <button onclick="runStress()" style="background: #dc3545;">Inyectar Carga</button>
            </div>
        </div>

        <div class="panel">
            <h3>🖥️ Estado de Servidores</h3>
            <div class="grid" id="vms_grid"></div>
        </div>
    </div>

    <script>
        function loadData() {
            fetch('/status').then(r => r.json()).then(data => {
                document.getElementById('cpu_upper').value = data.config.cpu_upper;
                document.getElementById('cpu_lower').value = data.config.cpu_lower;
                document.getElementById('hold_time').value = data.config.hold_time;
                document.getElementById('check_freq').value = data.config.check_freq;
                document.getElementById('last_action').innerText = data.last_action;

                let grid = document.getElementById('vms_grid');
                grid.innerHTML = '';
                ['vm0', 'vm1', 'vm2'].forEach(key => {
                    let vm = data.vms_activas[key];
                    let status = vm.disponible ? '🟢 Online' : '🔴 Offline';
                    let statusCls = vm.disponible ? 'online' : 'offline';
                    let loadColor = vm.cpu > data.config.cpu_upper ? '#dc3545' : '#007bff';
                    
                      let displayName = vm.nombre;
                      if (key === 'vm0') displayName += ' (VM Base)';

                      grid.innerHTML += ` + "`" + `
                      <div class="card">
                          <h4>${displayName}</h4>
                        <p><span class="status ${statusCls}">${status}</span></p>
                        <p style="font-size:12px;color:#666">${vm.ip}:${vm.puerto_ssh}</p>
                        <div style="margin-top:10px">
                            <strong>CPU: ${vm.cpu.toFixed(1)}%</strong>
                            <div class="bar-bg"><div class="bar-fg" style="width: ${Math.min(vm.cpu, 100)}%; background: ${loadColor}"></div></div>
                        </div>
                        <div style="margin-top:10px">
                            <strong>RAM: ${vm.ram.toFixed(1)}%</strong>
                            <div class="bar-bg"><div class="bar-fg" style="width: ${Math.min(vm.ram, 100)}%; background: #28a745"></div></div>
                        </div>
                    </div>` + "`" + `;
                });
            });
        }

        function saveConfig() {
            let conf = {
                cpu_upper: parseFloat(document.getElementById('cpu_upper').value),
                cpu_lower: parseFloat(document.getElementById('cpu_lower').value),
                hold_time: parseInt(document.getElementById('hold_time').value),
                check_freq: parseInt(document.getElementById('check_freq').value)
            };
            fetch('/api/config', { method: 'POST', body: JSON.stringify(conf) })
                .then(() => alert('Configuración guardada'));
        }

        function runStress() {
            let req = {
                target: document.getElementById('stress_target').value,
                load: parseInt(document.getElementById('stress_load').value),
                time: parseInt(document.getElementById('stress_time').value)
            };
            fetch('/api/stress', { method: 'POST', body: JSON.stringify(req) })
                .then(() => alert('Comando stress-ng enviado a ' + req.target));
        }

        loadData();
        setInterval(loadData, 2000);
    </script>
</body>
</html>`

