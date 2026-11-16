package main

import "testing"

func TestContainer(t *testing.T) {
	first := NewContainer()
	second := NewContainer()
	if first.Service == nil || second.Service == nil || first.Service == second.Service {
		t.Fatal("контейнеры должны собирать независимые сервисы")
	}
	if _, err := first.Service.AddStudent("Иван"); err != nil {
		t.Fatal(err)
	}
	state, err := second.Service.Overview()
	if err != nil || len(state.Students) != 0 {
		t.Fatal("состояние контейнеров должно быть независимым")
	}
}
