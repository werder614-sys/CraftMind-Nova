package core

import "testing"

func TestRanking(t *testing.T) {
	a := Target{"1.20.1", "forge"}
	b := Target{"1.21.1", "fabric"}
	r, e := Analyze([]Mod{{"a", "A", []Target{a, b, a}}, {"b", "B", []Target{a}}, {"c", "C", nil}})
	if e != nil || len(r) != 2 || r[0].Target != a || len(r[0].Available) != 2 || len(r[0].Missing) != 1 || r[0].Missing[0] != "c" {
		t.Fatalf("%+v %v", r, e)
	}
}
func TestDuplicate(t *testing.T) {
	_, e := Analyze([]Mod{{ID: "a"}, {ID: "a"}})
	if e == nil {
		t.Fatal("expected error")
	}
}
func TestEmpty(t *testing.T) {
	r, e := Analyze(nil)
	if e != nil || len(r) != 0 {
		t.Fatal(r, e)
	}
}
func TestInvalidTarget(t *testing.T) {
	_, e := Analyze([]Mod{{ID: "a", Targets: []Target{{"", "forge"}}}})
	if e == nil {
		t.Fatal("expected error")
	}
}
func TestTie(t *testing.T) {
	r, e := Analyze([]Mod{{ID: "a", Targets: []Target{{"1.21", "forge"}, {"1.20", "fabric"}}}})
	if e != nil || len(r) != 2 || r[0].Target.Minecraft != "1.20" {
		t.Fatal(r, e)
	}
}
