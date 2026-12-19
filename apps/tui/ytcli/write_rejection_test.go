package ytcli

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestWriteResponseClassificationDoesNotConfuseRejectedWithUnknown(t *testing.T) {
	for _, example := range []struct {
		status   int
		rejected bool
	}{
		{http.StatusBadRequest, true},
		{http.StatusUnauthorized, true},
		{http.StatusConflict, true},
		{http.StatusUnprocessableEntity, true},
		{http.StatusRequestTimeout, false},
		{http.StatusTooManyRequests, false},
		{http.StatusInternalServerError, false},
		{http.StatusServiceUnavailable, false},
	} {
		err := parseAPIError(example.status, []byte(`{"error":"rejected","error_description":"request declined"}`))
		if got := DefinitelyRejected(fmt.Errorf("sending issue: %w", err)); got != example.rejected {
			t.Errorf("HTTP %d rejected=%t, expected %t", example.status, got, example.rejected)
		}
	}
	if DefinitelyRejected(errors.New("connection reset")) {
		t.Fatal("transport failure must remain uncertain")
	}
}
