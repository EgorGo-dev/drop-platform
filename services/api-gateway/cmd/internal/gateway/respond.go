package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, statusCode int, code, message string) {
	writeJSON(w, statusCode, errorBody{Code: code, Message: message})
}

// decodeJSON читает ровно один JSON-объект и не разрешает лишние поля:
// так опечатка в имени поля сразу превращается в понятную ошибку 400.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		message := "некорректный JSON"
		if errors.Is(err, io.EOF) {
			message = "тело запроса пустое"
		}
		writeError(w, http.StatusBadRequest, "invalid_json", message)
		return false
	}
	return true
}

func grpcToHTTP(err error) (statusCode int, code, message string) {
	st, ok := status.FromError(err)
	if !ok {
		return http.StatusInternalServerError, "internal", "внутренняя ошибка"
	}
	message = st.Message()
	switch st.Code() {
	case codes.InvalidArgument:
		return http.StatusBadRequest, "invalid_argument", message
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		return http.StatusBadRequest, "business_error", message
	case codes.Unauthenticated:
		return http.StatusUnauthorized, "unauthenticated", message
	case codes.PermissionDenied:
		return http.StatusForbidden, "forbidden", message
	case codes.NotFound:
		return http.StatusNotFound, "not_found", message
	case codes.ResourceExhausted:
		return http.StatusTooManyRequests, "rate_limited", message
	case codes.Unavailable, codes.DeadlineExceeded:
		return http.StatusInternalServerError, "service_unavailable", "сервис временно недоступен, попробуйте позже"
	default:
		return http.StatusInternalServerError, "internal", "внутренняя ошибка"
	}
}

func writeGRPCError(w http.ResponseWriter, err error) {
	statusCode, code, message := grpcToHTTP(err)
	writeError(w, statusCode, code, message)
}
