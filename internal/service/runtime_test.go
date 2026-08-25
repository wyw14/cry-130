package service

import (
	"context"
	"testing"
)

func TestRuntimePersistsWellAcrossRestart(t *testing.T) {
	directory := t.TempDir()
	first, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	created, err := first.CreateWell(context.Background(), "GW-17")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(second.Wells()) != 1 || second.Wells()[0].ID != created.ID {
		t.Fatalf("restored wells do not match created well")
	}
}
