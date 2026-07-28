package app

import (
    "reflect"
    "testing"
)

func TestFindSearchMatchesReturnsLineAndSpan(t *testing.T) {
    got := findSearchMatches([]string{"alpha beta", "beta gamma", "BETA"}, "beta")
    want := []searchMatch{
        {Line: 0, Start: 6, End: 10},
        {Line: 1, Start: 0, End: 4},
        {Line: 2, Start: 0, End: 4},
    }
    if !reflect.DeepEqual(got, want) {
        t.Fatalf("findSearchMatches() = %#v, want %#v", got, want)
    }
}
