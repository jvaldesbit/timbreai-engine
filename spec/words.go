package spec

// Words are the sentences the engine writes about what somebody filled in. A program whose people read another language
// can change them before the engine is made.
var Words = InputWords{
	Check:    "Check the marked fields.",
	Unknown:  "This action has no such field.",
	OneText:  "This field takes one text.",
	BadValue: "The value is not valid.",
	Required: "This field is required.",
	TooLong:  "Use at most %d characters.",
	Number:   "Write a number.",
	Date:     "Write it as YYYY-MM-DD.",
	Boolean:  "Use true or false.",
	Choice:   "Choose one of the options.",
	Yes:      "Yes",
	No:       "No",
	Site:     "example.com",
}

// InputWords has one sentence for each thing that can be wrong with an input, and how a ticked box reads.
type InputWords struct {
	Check    string // the message of Invalid, above the ones of each field
	Unknown  string
	OneText  string // a list came where one text goes
	BadValue string
	Required string
	TooLong  string // with one %d, the most letters it takes
	Number   string
	Date     string
	Boolean  string
	Choice   string
	Yes, No  string
	Site     string // the domain that shows how to write one, when the one of a definition is wrong
}
