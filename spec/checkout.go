package spec

import (
	_ "embed"
	"encoding/json"
)

// CartItem is a product someone asked for.
type CartItem struct {
	URL      string
	Variant  string // "" for the first one in stock
	Quantity int
}

const (
	MostCartItems = 40
	MostOfOne     = 20
)

//go:embed departments.json
var departmentsFile []byte

// departments of the cities, as shops write them.
var departments = func() (out map[string]string) {
	if err := json.Unmarshal(departmentsFile, &out); err != nil {
		panic(err) // it is part of the program
	}
	return
}()

func (c City) Department() string { return departments[c.Key] }
