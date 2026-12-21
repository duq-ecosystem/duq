package main

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

func TestTheShippedListBuildsTheManager(t *testing.T) {
	t.Parallel()
	list, err := featured()
	if err != nil || len(list) == 0 {
		t.Fatalf("featured() = %d servers, %v; want the shipped servers, nil", len(list), err)
	}
	if _, err := manager.New(manager.Dependencies{Featured: list}, manager.Config{}); err != nil {
		t.Errorf("manager.New(the shipped list) = _, %v; want nil", err)
	}
}
