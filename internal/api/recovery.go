package api

import (
	"net/http"

	"github.com/wyw14/cry-130/internal/service"
)

func recoveryHandler(runtime *service.Runtime) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		writeJSON(writer, http.StatusOK, runtime.RecoveryStatus())
	}
}
