package main

import (
	"fmt"
	"os"

	"pos/adapters"
	"pos/app"
	"pos/domain"
)

type Container struct {
	Service *app.Service
}

func NewContainer() *Container {
	repository := adapters.NewMemoryRepository()
	service := app.NewService(repository, domain.StrictWeighted{}, domain.CurrentWeighted{})
	return &Container{Service: service}
}

func main() {
	container := NewContainer()
	console := adapters.NewConsole(container.Service, os.Stdin, os.Stdout)
	if err := console.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка ввода:", err)
		os.Exit(1)
	}
}
