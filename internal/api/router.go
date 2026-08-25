package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/wyw14/cry-130/internal/service"
)

func NewRouter(runtime *service.Runtime) http.Handler {
	router := chi.NewRouter()
	operations := operationHandler{runtime: runtime}
	controls := controlHandler{runtime: runtime}
	equipment := equipmentHandler{runtime: runtime}
	router.Get("/healthz", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, http.StatusOK, runtime.Health())
	})
	router.HandleFunc("/api/wells", controls.serveWells)
	router.HandleFunc("/api/operations", operations.serveOperations)
	router.HandleFunc("/api/operations/circulation", operations.serveCirculation)
	router.HandleFunc("/api/operations/suspend", operations.serveSuspend)
	router.HandleFunc("/api/pressure", controls.servePressure)
	router.HandleFunc("/api/emergencies", controls.serveEmergency)
	router.HandleFunc("/api/cement/approve", equipment.cement)
	router.HandleFunc("/api/permits/circulation", equipment.permit)
	router.HandleFunc("/api/injection/reserve", equipment.injection)
	router.HandleFunc("/api/separators/routes", equipment.separatorRoute)
	router.HandleFunc("/api/separators/switch", equipment.separatorSwitch)
	router.Get("/api/separators/{train}/pressure", equipment.pressure)
	router.HandleFunc("/api/bop/ack", equipment.bopAck)
	router.Post("/api/bop/{wellID}/timeout", equipment.timeout)
	router.HandleFunc("/api/emergencies/kill", equipment.kill)
	router.HandleFunc("/api/circulation/returns", equipment.returns)
	router.HandleFunc("/api/wells/{wellID}/barrier", equipment.barrier)
	router.Post("/api/wells/{wellID}/generation", equipment.generation)
	router.Get("/api/wells/{wellID}/ramp", equipment.ramp)
	router.Post("/api/operations/{operationID}/recover", equipment.recover)
	router.Get("/api/events", equipment.events)
	router.Get("/api/events/{eventID}", equipment.event)
	router.Get("/api/equipment", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, http.StatusOK, runtime.Equipment())
	})
	router.Get("/api/interlocks", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, http.StatusOK, runtime.Interlocks())
	})
	router.Get("/api/incidents", func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, http.StatusOK, runtime.Incidents())
	})
	router.Get("/api/recovery", recoveryHandler(runtime))
	return router
}
