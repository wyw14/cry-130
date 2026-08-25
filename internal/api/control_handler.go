package api

import (
	"net/http"

	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/service"
)

type controlHandler struct {
	runtime *service.Runtime
}

func (handler controlHandler) servePressure(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	var input service.PressureInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	evidence, decision, err := handler.runtime.ObservePressure(request.Context(), input)
	if err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"evidence": evidence, "decision": decision})
}

type emergencyInput struct {
	WellID      model.ID `json:"well_id"`
	OperationID model.ID `json:"operation_id"`
}

func (handler controlHandler) serveEmergency(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	var input emergencyInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	incident, err := handler.runtime.EnterEmergency(request.Context(), input.WellID, input.OperationID)
	if err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, incident)
}

type wellInput struct {
	Name string `json:"name"`
}

func (handler controlHandler) serveWells(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, handler.runtime.Wells())
	case http.MethodPost:
		var input wellInput
		if err := decodeJSON(request, &input); err != nil {
			writeError(writer, http.StatusBadRequest, err)
			return
		}
		state, err := handler.runtime.CreateWell(request.Context(), input.Name)
		if err != nil {
			writeError(writer, http.StatusConflict, err)
			return
		}
		writeJSON(writer, http.StatusCreated, state)
	default:
		methodNotAllowed(writer)
	}
}
