package main

import (
	"reflect"
	"testing"
)

func TestMirrorDeletionRequiresCompleteScansAndAuthorization(t *testing.T) {
	source := map[string]entry{"keep": {}}
	destination := map[string]entry{"keep": {}, "remove-a": {}, "remove-b": {}}
	for _, tc := range []struct {
		name                                            string
		sourceComplete, destinationComplete, authorized bool
	}{
		{"incomplete source", false, true, true},
		{"incomplete destination", true, false, true},
		{"no authorization", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if paths, err := planMirrorDeletion(source, destination, tc.sourceComplete, tc.destinationComplete, tc.authorized); err == nil || paths != nil {
				t.Fatalf("paths=%v err=%v", paths, err)
			}
		})
	}
}

func TestMirrorDeletionPlanOnlySelectsDestinationOnlyAndSorts(t *testing.T) {
	source := map[string]entry{"keep": {}, "new": {}}
	destination := map[string]entry{"keep": {}, "z-old": {}, "a-old": {}}
	got, err := planMirrorDeletion(source, destination, true, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a-old", "z-old"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
