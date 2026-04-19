package main

import (
	"log"
	"net/http"
)

func main() {
	log.Println("Iniciando Orquestador Auto-Escalable...")

	go monitorLoop()

	http.HandleFunc("/", handleDashboard)
	http.HandleFunc("/status", handleStatus)
	http.HandleFunc("/api/config", handleConfig)
	http.HandleFunc("/api/stress", handleStress)

	log.Println("Servidor HTTP escuchando en :8000")
	log.Fatal(http.ListenAndServe(":8000", nil))
}
