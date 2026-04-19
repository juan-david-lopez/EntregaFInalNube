package main

import (
	"sync"
	"time"
)

// CONFIG
// ============================================================================

const (
	VM0_NAME = "practicaAdmin_clonar"
	VM1_NAME = "VMAPP-1"
	VM2_NAME = "VMAPP-2"
	VM0_IP   = "192.168.1.24"
	VM1_IP   = "192.168.1.41"
	VM2_IP   = "192.168.1.42"
	VM0_SSH  = 22
	VM1_SSH  = 22
	VM2_SSH  = 22
	VM0_HTTP = 8080
	VM1_HTTP = 8080
	VM2_HTTP = 8080
)

// ============================================================================
// STRUCTURES
// ============================================================================

type EstadoVM struct {
	Nombre        string    `json:"nombre"`
	IP            string    `json:"ip"`
	PuertoSSH     int       `json:"puerto_ssh"`
	PuertoHTTP    int       `json:"puerto_http"`
	CPU           float64   `json:"cpu"`
	RAM           float64   `json:"ram"`
	Estado        string    `json:"estado"`
	Disponible    bool      `json:"disponible"`
	UltimaLectura time.Time `json:"ultima_lectura"`
}

type AutoScaleConfig struct {
	CpuUpper  float64 `json:"cpu_upper"`
	CpuLower  float64 `json:"cpu_lower"`
	HoldTime  int     `json:"hold_time"`  // seconds
	CheckFreq int     `json:"check_freq"` // seconds
}

type RespuestaStatus struct {
	Timestamp     time.Time            `json:"timestamp"`
	VMsActivas    map[string]*EstadoVM `json:"vms_activas"`
	CargaPromedio float64              `json:"carga_promedio"`
	CPUMaxima     float64              `json:"cpu_maxima"`
	RAMPromedio   float64              `json:"ram_promedio"`
	Config        AutoScaleConfig      `json:"config"`
	LastAction    string               `json:"last_action"`
}

// ============================================================================
// GLOBAL VARIABLES
// ============================================================================

var (
	vms = map[string]*EstadoVM{
		"vm0": {Nombre: VM0_NAME, IP: VM0_IP, PuertoSSH: VM0_SSH, PuertoHTTP: VM0_HTTP},
		"vm1": {Nombre: VM1_NAME, IP: VM1_IP, PuertoSSH: VM1_SSH, PuertoHTTP: VM1_HTTP},
		"vm2": {Nombre: VM2_NAME, IP: VM2_IP, PuertoSSH: VM2_SSH, PuertoHTTP: VM2_HTTP},
	}
	config = AutoScaleConfig{
		CpuUpper:  80.0,
		CpuLower:  20.0,
		HoldTime:  30,
		CheckFreq: 5,
	}
	lastAction     = "Ninguna"
	highCpuSeconds = 0
	lowCpuSeconds  = 0
	mutex          sync.RWMutex
)

// ============================================================================
