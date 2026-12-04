package main

import (
    "testing"
    "log"
)

func TestListFilesWrapper(t *testing.T) {
    out, err := listFilesWrapper(".", false, 100, false)
    if err != nil {
        t.Fatalf("error: %v", err)
    }
    // Log output for inspection
    log.Printf("listFilesWrapper output:\n%s", out)
}
