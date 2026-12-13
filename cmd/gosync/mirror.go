package main

import (
	"fmt"
	"sort"
)

// planMirrorDeletion returns only destination-only paths. The caller must pass
// complete scan results and explicit per-run authorization before using it.
func planMirrorDeletion(source, destination map[string]entry, sourceComplete, destinationComplete, deletionAuthorized bool) ([]string, error) {
	if !sourceComplete || !destinationComplete {
		return nil, fmt.Errorf("mirror requires complete source and destination scans")
	}
	if !deletionAuthorized {
		return nil, fmt.Errorf("mirror deletion requires explicit authorization")
	}
	deletions := make([]string, 0)
	for path := range destination {
		if _, exists := source[path]; !exists {
			deletions = append(deletions, path)
		}
	}
	sort.Strings(deletions)
	return deletions, nil
}
