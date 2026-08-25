package api

import (
	"net/http"

	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/service"
)

type operationHandler struct {
	runtime *service.Runtime
}

func (handler operationHandler) serveOperations(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, handler.runtime.Operations())
	case http.MethodPost:
		var input service.CreateOperationInput
		if err := decodeJSON(request, &input); err != nil {
			writeError(writer, http.StatusBadRequest, err)
			return
		}
		operationState, err := handler.runtime.CreateOperation(request.Context(), input)
		if err != nil {
			writeError(writer, http.StatusConflict, err)
			return
		}
		writeJSON(writer, http.StatusCreated, operationState)
	default:
		methodNotAllowed(writer)
	}
}

func (handler operationHandler) serveCirculation(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	var input service.StartCirculationInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	if err := handler.runtime.StartCirculation(request.Context(), input); err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusAccepted, map[string]any{"operation_id": input.OperationID, "status": "ramping"})
}

type suspendInput struct {
	OperationID model.ID `json:"operation_id"`
	Reason      string   `json:"reason"`
}

func (handler operationHandler) serveSuspend(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	var input suspendInput
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	operationState, err := handler.runtime.SuspendOperation(request.Context(), input.OperationID, input.Reason)
	if err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusOK, operationState)
}
