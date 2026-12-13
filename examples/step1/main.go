// Step 1: build one ModelInput and print it. Nothing is sent anywhere yet.
package main

import (
	"fmt"

	"github.com/GunjanPatel359/ergon/ergon"
)

func main() {
	question := "what is Go?"

	msg := ergon.Message{Role: ergon.RoleUser, Text: question}

	in := ergon.ModelInput{
		System:   "You are helpful.",
		Messages: []ergon.Message{msg},
	}

	fmt.Println("1. you typed:  ", question)
	fmt.Printf("2. Message:     %+v\n", msg)
	fmt.Printf("3. ModelInput:  %+v\n", in)
	fmt.Println("4. the model:   not called here. see examples/step2")
}
