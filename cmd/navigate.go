package cmd

import (
	"fmt"

	"roderik/internal/browserdriver"
)

func hasCurrentElement() bool {
	if CurrentElement == nil {
		fmt.Println("Error: CurrentElement is not defined. Please load a page or navigate to an element first.")
		return false
	}
	return true
}

var elementList []*browserdriver.Element
var currentIndex int
