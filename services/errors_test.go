package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"financeplus/internal/bookkeeping"
	"financeplus/internal/db"
)

func TestToPayloadKeepsDomainCodeAndParams(t *testing.T) {
	err := fmt.Errorf("posting: %w", bookkeeping.ErrUnbalanced.With("sum", int64(50)))
	got := ToPayload(err)
	if got.Code != "unbalanced_transaction" || got.Params["sum"] != int64(50) {
		t.Errorf("payload = %+v", got)
	}
}

func TestToPayloadHidesUnexpectedErrors(t *testing.T) {
	got := ToPayload(errors.New("open /home/me/secret.db: permission denied"))
	if got.Code != CodeInternal || len(got.Params) != 0 {
		t.Errorf("payload = %+v", got)
	}
}

func TestMarshalError(t *testing.T) {
	b := MarshalError(db.ErrSchemaTooNew.With("found", 3, "supported", 1))
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	params := got["params"].(map[string]any)
	if got["code"] != "schema_too_new" || params["found"] != float64(3) || params["supported"] != float64(1) {
		t.Errorf("json = %s", b)
	}
}
