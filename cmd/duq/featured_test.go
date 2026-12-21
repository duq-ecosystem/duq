package main

import (
	"testing"

	"github.com/duq-ecosystem/duq/internal/connectors/manager"
)

func TestTheShippedListBuildsTheManager(t *testing.T) {
	t.Parallel()
	list, err := featured()
	if err != nil || len(list) == 0 {
		t.Fatalf("featured returned %d servers, %v; want the shipped servers", len(list), err)
	}
	if _, err := manager.New(nil, nil, nil, nil, list, nil, nil, manager.Config{}, nil); err != nil {
		t.Fatalf("New refused the shipped list: %v", err)
	}
}
