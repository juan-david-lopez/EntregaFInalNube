package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http"
	"os"
	"runtime"
	"time"
)

var (
	machineID      string
	requestCounter int64
	startTime      time.Time
	cpuSimulation  float64
)

type MetricasVM struct {
	MachineID           string    `json:"machine_id"`
	CPUPercent          float64   `json:"cpu_percent"`
	RAMPercent          float64   `json:"ram_percent"`
	ConnectionesActivas int       `json:"conexiones_activas"`
	RequestsTotal       int64     `json:"requests_total"`
	Uptime              int       `json:"uptime_segundos"`
	Timestamp           time.Time `json:"timestamp"`
	CargaPromedio       float64   `json:"carga_promedio"`
}

type Foto struct {
	ID     int    `json:"id"`
	Titulo string `json:"titulo"`
	Color  string `json:"color"`
	Url    string `json:"url"`
}

type RespuestaGaleria struct {
	MachineID string `json:"machine_id"`
	Fotos     []Foto `json:"fotos"`
	RequestID int64  `json:"request_id"`
	Timestamp string `json:"timestamp"`
	HostName  string `json:"hostname"`
}

func init() {
	startTime = time.Now()
	machineID = fmt.Sprintf("VM-%04d-%s", rand.Intn(9999), getMachineHostname())
	log.Printf("[OK] Maquina iniciada con ID: %s", machineID)
}

func generarFotos() []Foto {
	colores := []string{
		"#FF6B6B", "#4ECDC4", "#45B7D1", "#FFA07A",
		"#98D8C8", "#F7DC6F", "#BB8FCE", "#85C1E2",
		"#F8B88B", "#B8E6D5",
	}

	fotos := make([]Foto, len(colores))
	for i, color := range colores {
		idStr := fmt.Sprintf("%d", i+1)
		url := ""
		if _, err := os.Stat(fmt.Sprintf("/shared/foto_%s.png", idStr)); err == nil {
			url = fmt.Sprintf("/imagenes/foto_%s.png", idStr)
		}
		
		fotos[i] = Foto{
			ID:     i + 1,
			Titulo: fmt.Sprintf("Foto %d", i+1),
			Color:  color,
			Url:    url,
		}
	}
	return fotos
}

func handleRoot(w http.ResponseWriter, r *http.Request) {
	requestCounter++
	simulateCPU()

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	html := `<!DOCTYPE html><html><head><meta charset="UTF-8"><title>Galeria de Fotos</title>
<style>
* { margin: 0; padding: 0; box-sizing: border-box; }
body { font-family: Arial, sans-serif; background: linear-gradient(135deg, #667eea 0%, #764ba2 100%); min-height: 100vh; }
.container { max-width: 1200px; margin: 0 auto; padding: 20px; }
.header { text-align: center; color: white; margin-bottom: 30px; }
.header h1 { font-size: 3em; margin-bottom: 20px; }
.info-box { background: rgba(255,255,255,0.2); padding: 15px 25px; border-radius: 10px; display: flex; justify-content: center; gap: 40px; flex-wrap: wrap; }
.machine-id { background: rgba(255,255,255,0.3); padding: 8px 15px; border-radius: 5px; font-family: monospace; }
.control-panel { display: flex; gap: 15px; justify-content: center; margin-bottom: 30px; flex-wrap: wrap; }
.btn { padding: 12px 30px; font-size: 1em; border: none; border-radius: 8px; cursor: pointer; font-weight: bold; color: white; }
.btn-stress { background: linear-gradient(135deg, #f093fb 0%, #f5576c 100%); }
.btn-stress:hover { transform: translateY(-2px); }
.btn-stress:disabled { opacity: 0.5; cursor: not-allowed; }
.galeria { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 20px; margin-bottom: 30px; }
.foto-card { background: white; border-radius: 10px; padding: 20px; display: flex; align-items: center; justify-content: center; flex-direction: column; cursor: pointer; transition: all 0.3s; box-shadow: 0 4px 15px rgba(0,0,0,0.1); }
.foto-card:hover { transform: translateY(-5px); box-shadow: 0 8px 25px rgba(0,0,0,0.2); }
.foto-thumbnail { width: 100%; height: 100%; border-radius: 8px; display: flex; align-items: center; justify-content: center; font-size: 3em; aspect-ratio: 1; }
.foto-titulo { margin-top: 10px; text-align: center; font-weight: bold; }
.metrics-panel { background: white; border-radius: 10px; padding: 25px; box-shadow: 0 4px 15px rgba(0,0,0,0.1); }
.metrics-panel h3 { margin-bottom: 20px; color: #667eea; }
.metrics-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 15px; }
.metric { background: linear-gradient(135deg, #f5f7fa 0%, #c3cfe2 100%); padding: 15px; border-radius: 8px; display: flex; flex-direction: column; align-items: center; }
.metric .label { font-size: 0.9em; color: #666; margin-bottom: 5px; }
.metric .value { font-size: 1.5em; font-weight: bold; color: #667eea; font-family: monospace; }
.stress-info { background: rgba(255,255,255,0.9); padding: 10px 20px; border-radius: 5px; margin-top: 10px; color: #f5576c; min-height: 30px; }
.footer { text-align: center; color: rgba(255,255,255,0.8); padding: 20px; margin-top: 30px; }
</style></head><body>
<div class="container">
<div class="header">
<h1>Galeria de Fotos</h1>
<div class="info-box">
<span class="machine-id" id="machineId">Cargando...</span>
</div>
</div>
<div class="control-panel">
<button class="btn btn-stress" onclick="location.reload()">Recargar</button>
</div>
<input type="file" id="fileUpload" style="display:none" accept="image/*">
<div class="galeria" id="galeria"><div>Cargando galeria...</div></div>
<div class="footer"><p>Sistema de Escalado Automatico</p></div>
</div>
<script>
let activeFotoId = null;
document.addEventListener('DOMContentLoaded', function() {
    cargarGaleria();
    actualizarMachineID();
    
    document.getElementById('fileUpload').addEventListener('change', function(e) {
        if(!activeFotoId || !e.target.files[0]) return;
        const formData = new FormData();
        formData.append('imagen', e.target.files[0]);
        formData.append('id', activeFotoId);
        
        fetch('/upload', {method: 'POST', body: formData}).then(() => {
            cargarGaleria();
        });
    });
});

function triggerUpload(id) {
    activeFotoId = id;
    document.getElementById('fileUpload').click();
}

function cargarGaleria() {
    fetch('/galeria').then(r => r.json()).then(d => {
        const g = document.getElementById('galeria');
        g.innerHTML = '';
        d.fotos.forEach(f => {
            const c = document.createElement('div');
            c.className = 'foto-card';
            c.onclick = () => triggerUpload(f.id);
            
            let content = f.url ? '<img src="' + f.url + '?t=' + new Date().getTime() + '" style="width:100%; height:100%; object-fit:cover; border-radius:8px;">' : '<div class="foto-thumbnail" style="background-color:' + f.color + ';">📸</div>';
            c.innerHTML = content + '<div class="foto-titulo">Foto ' + f.id + ' <span style="font-size:0.8em;color:#666"><br>(Clic para Editar)</span></div>';
            
            g.appendChild(c);
        });
    });
}
function actualizarMachineID() {
    fetch('/metrics').then(r => r.json()).then(d => {
        document.getElementById('machineId').textContent = 'ID: ' + d.machine_id;
    });
}
</script>
</body></html>`

	w.Write([]byte(html))
}

func handleGaleria(w http.ResponseWriter, r *http.Request) {
	requestCounter++
	simulateCPU()

	w.Header().Set("Content-Type", "application/json")

	respuesta := RespuestaGaleria{
		MachineID: machineID,
		Fotos:     generarFotos(),
		RequestID: requestCounter,
		Timestamp: time.Now().Format("2006-01-02 15:04:05"),
		HostName:  getMachineHostname(),
	}

	json.NewEncoder(w).Encode(respuesta)
}

func handleMetricas(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	uptime := int(time.Since(startTime).Seconds())
	cpu := getSimulatedCPU()
	ram := 30 + rand.Float64()*50

	metricas := MetricasVM{
		MachineID:           machineID,
		CPUPercent:          cpu,
		RAMPercent:          ram,
		ConnectionesActivas: rand.Intn(50) + 10,
		RequestsTotal:       requestCounter,
		Uptime:              uptime,
		Timestamp:           time.Now(),
		CargaPromedio:       (cpu*0.6 + ram*0.4),
	}

	json.NewEncoder(w).Encode(metricas)
}

func handleStress(w http.ResponseWriter, r *http.Request) {
	requestCounter++

	cpuSimulation = 85 + rand.Float64()*15

	start := time.Now()
	for time.Since(start) < 2*time.Second {
		_ = calculatePrimes(100000)
	}

	w.Header().Set("Content-Type", "application/json")
	response := map[string]interface{}{
		"message":    "Maquina estresada",
		"machine_id": machineID,
		"cpu_peak":   cpuSimulation,
		"timestamp":  time.Now(),
	}

	json.NewEncoder(w).Encode(response)
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	response := map[string]interface{}{
		"status":     "healthy",
		"machine_id": machineID,
		"uptime":     int(time.Since(startTime).Seconds()),
	}

	json.NewEncoder(w).Encode(response)
}

func simulateCPU() {
	if cpuSimulation > 0 {
		cpuSimulation -= 2
		if cpuSimulation < 0 {
			cpuSimulation = 0
		}
	}
}

func getSimulatedCPU() float64 {
	baseline := 15 + rand.Float64()*10
	return baseline + cpuSimulation
}

func getMachineHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return hostname
}

func calculatePrimes(max int) int {
	count := 0
	for i := 2; i < max; i++ {
		isPrime := true
		for j := 2; j*j <= i; j++ {
			if i%j == 0 {
				isPrime = false
				break
			}
		}
		if isPrime {
			count++
		}
	}
	return count
}

func handleUpload(w http.ResponseWriter, r *http.Request) {
	r.ParseMultipartForm(10 << 20) // 10 MB limit
	file, _, err := r.FormFile("imagen")
	if err != nil { 
		return 
	}
	defer file.Close()
	
	id := r.FormValue("id")
	if id == "" {
		return
	}
	
	// Asegurar persistencia en el disco maestro
	os.MkdirAll("/shared", 0777)
	
	out, err := os.Create(fmt.Sprintf("/shared/foto_%s.png", id))
	if err != nil { 
		return 
	}
	defer out.Close()
	
	io.Copy(out, file)
	
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func main() {
	http.HandleFunc("/", handleRoot)
	http.HandleFunc("/galeria", handleGaleria)
	http.HandleFunc("/metrics", handleMetricas)
	http.HandleFunc("/stress", handleStress)
	http.HandleFunc("/health", handleHealth)
	http.HandleFunc("/upload", handleUpload)
	
	// Servir las imagenes directamente desde el disco compartido
	http.Handle("/imagenes/", http.StripPrefix("/imagenes/", http.FileServer(http.Dir("/shared"))))

	port := "8080"
	log.Printf("[OK] Servidor iniciado en http://localhost:%s", port)
	log.Printf("[OK] Maquina ID: %s", machineID)
	log.Printf("[OK] Goroutines: %d", runtime.NumGoroutine())

	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("[ERROR] Error iniciando servidor: %v", err)
	}
}
