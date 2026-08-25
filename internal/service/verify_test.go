package service

import (
	"context"
	"reflect"
	"testing"
)

func TestRecoveryLoadsWellBarriersBeforeCirculation(t *testing.T) {
	runtime, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"foundation", "barriers", "evidence", "circulation"}
	if got := runtime.RecoveryPhases(); !reflect.DeepEqual(got, want) {
		t.Fatalf("unsafe recovery order: got %v want %v", got, want)
	}
}
