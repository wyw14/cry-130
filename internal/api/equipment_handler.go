package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/wyw14/cry-130/internal/circulation"
	"github.com/wyw14/cry-130/internal/model"
	"github.com/wyw14/cry-130/internal/service"
)

type equipmentHandler struct {
	runtime *service.Runtime
}

func postInput[T any](writer http.ResponseWriter, request *http.Request, execute func(T) (any, error)) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	var input T
	if err := decodeJSON(request, &input); err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	result, err := execute(input)
	if err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusOK, result)
}

func (handler equipmentHandler) cement(writer http.ResponseWriter, request *http.Request) {
	postInput(writer, request, func(input service.CementApprovalInput) (any, error) {
		return handler.runtime.ApproveCement(request.Context(), input)
	})
}

func (handler equipmentHandler) permit(writer http.ResponseWriter, request *http.Request) {
	postInput(writer, request, func(input service.CirculationPermitInput) (any, error) {
		return handler.runtime.GrantCirculation(request.Context(), input)
	})
}

func (handler equipmentHandler) injection(writer http.ResponseWriter, request *http.Request) {
	postInput(writer, request, func(input service.InjectionInput) (any, error) {
		return handler.runtime.ReserveInjectionFlow(request.Context(), input)
	})
}

func (handler equipmentHandler) separatorRoute(writer http.ResponseWriter, request *http.Request) {
	postInput(writer, request, func(input service.SeparatorRouteInput) (any, error) { return handler.runtime.ConfigureSeparator(input) })
}

func (handler equipmentHandler) separatorSwitch(writer http.ResponseWriter, request *http.Request) {
	postInput(writer, request, func(input service.SeparatorSwitchInput) (any, error) {
		return handler.runtime.SwitchSeparator(request.Context(), input)
	})
}

func (handler equipmentHandler) bopAck(writer http.ResponseWriter, request *http.Request) {
	postInput(writer, request, func(input service.BOPAckInput) (any, error) {
		return handler.runtime.ApplyBOPAck(request.Context(), input)
	})
}

func (handler equipmentHandler) kill(writer http.ResponseWriter, request *http.Request) {
	postInput(writer, request, func(input service.KillInput) (any, error) {
		return map[string]string{"status": "accepted"}, handler.runtime.StartKillFlow(request.Context(), input)
	})
}

func (handler equipmentHandler) returns(writer http.ResponseWriter, request *http.Request) {
	postInput(writer, request, func(input circulation.FlowSample) (any, error) {
		if input.ObservedAt.IsZero() {
			input.ObservedAt = time.Now()
		}
		return handler.runtime.ObserveReturns(request.Context(), input)
	})
}

func (handler equipmentHandler) barrier(writer http.ResponseWriter, request *http.Request) {
	id, err := model.ParseID(chi.URLParam(request, "wellID"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	if request.Method == http.MethodGet {
		writeJSON(writer, http.StatusOK, handler.runtime.BarrierResult(id))
		return
	}
	epoch, err := strconv.ParseUint(request.URL.Query().Get("epoch"), 10, 64)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	state, err := handler.runtime.OpenWellBarrier(id, epoch)
	if err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusOK, state)
}

func (handler equipmentHandler) timeout(writer http.ResponseWriter, request *http.Request) {
	id, err := model.ParseID(chi.URLParam(request, "wellID"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	result, err := handler.runtime.MarkBOPTimeout(request.Context(), id)
	if err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusOK, result)
}

func (handler equipmentHandler) pressure(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, handler.runtime.SeparatorPressure(request.Context(), chi.URLParam(request, "train")))
}

func (handler equipmentHandler) events(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, handler.runtime.Events(request.URL.Query().Get("stream")))
}

func (handler equipmentHandler) event(writer http.ResponseWriter, request *http.Request) {
	event, ok := handler.runtime.Event(chi.URLParam(request, "eventID"))
	if !ok {
		writeError(writer, http.StatusNotFound, strconv.ErrSyntax)
		return
	}
	writeJSON(writer, http.StatusOK, event)
}

func (handler equipmentHandler) generation(writer http.ResponseWriter, request *http.Request) {
	id, err := model.ParseID(chi.URLParam(request, "wellID"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	state, err := handler.runtime.AdvanceWellGeneration(id)
	if err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusOK, state)
}

func (handler equipmentHandler) ramp(writer http.ResponseWriter, request *http.Request) {
	id, err := model.ParseID(chi.URLParam(request, "wellID"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	if err := handler.runtime.CheckRamp(id); err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"status": "allowed"})
}

func (handler equipmentHandler) recover(writer http.ResponseWriter, request *http.Request) {
	id, err := model.ParseID(chi.URLParam(request, "operationID"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, err)
		return
	}
	if err := handler.runtime.RecoverOperation(request.Context(), id); err != nil {
		writeError(writer, http.StatusConflict, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"status": "recovered"})
}
