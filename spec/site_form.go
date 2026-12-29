package spec

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Rules shared by everything that reads a form, whatever the language of the site.
var (
	// Rule 6 of docs/PRODUCTO.md: never asked for, whatever the form says.
	SensitiveField = regexp.MustCompile(`(?i)(c[eé]dula|documento|pasaporte|passport|\bdni\b|\brut\b|\bcurp\b|\bssn\b|tarjeta|card|cvv|cvc|contrase|passw|diagn[oó]stic|s[ií]ntoma|enfermedad|alergia|medicament|historia[-_ ]?cl[ií]nica|\beps\b|birth|nacimiento)`)
	TrapField      = regexp.MustCompile(`(?i)(honeypot|\bhp[-_]|_gotcha|captcha|csrf|nonce|token|_wpcf7|^alternative\b|leave (this|it) (field )?(empty|blank)|en blanco|vac[ií]o)`)
	// Only the person can accept terms.
	ConsentField = regexp.MustCompile(`(?i)(t[eé]rminos|terms|pol[ií]tica|policy|privacy|privacidad|acep|accep|agree|de acuerdo|consent|autoriz|authoriz|habeas|condici|condition|tratamiento|datos personales|personal data|\bt ?[y&]? ?c\b|gdpr)`)

	payButton  = regexp.MustCompile(`(?i)(\bpagar\b|\bpago\b|comprar|checkout|place order|\bpay\b|\bbuy\b|purchase|donar|donate|add to cart|al carrito|a la bolsa)`)
	searchName = regexp.MustCompile(`(?i)^(q|s|query|search.*|busca.*|keys|keyword.*|ft|term)$`)
	mailField  = regexp.MustCompile(`(?i)(e-?mail|correo)`)
	nonName    = regexp.MustCompile(`[^a-z0-9]+`)
)

// FormControl is one control as the browser saw it, in the order the page has them.
type FormControl struct {
	Tag          string   `json:"tag"`  // input | select | textarea
	Type         string   `json:"type"` // the type attribute, for inputs
	Name         string   `json:"name"`
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Value        string   `json:"value"` // only what a box or a radio button would send
	Autocomplete string   `json:"autocomplete"`
	Required     bool     `json:"required"`
	Visible      bool     `json:"visible"`
	Options      []Option `json:"options"`
}

// PageForm is a form on a page, before deciding what an agent may do with it.
type PageForm struct {
	Page     string        `json:"page"` // where the browser ended, after redirects
	Index    int           `json:"index"`
	Heading  string        `json:"heading"`
	Submit   string        `json:"submit"`
	Captcha  bool          `json:"captcha"`
	Controls []FormControl `json:"controls"`
}

// Fingerprint changes when the form does, so what the person approved is never typed somewhere else.
func (p PageForm) Fingerprint() string {
	h := sha256.New()
	for _, c := range p.Controls {
		fmt.Fprintf(h, "%q %q %q %t %t\n", c.Tag, c.Type, c.Name, c.Required, c.Visible)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// FormProblem is why a form is left to the person. The words for each one are in the catalogs.
type FormProblem string

const (
	ProblemCaptcha   FormProblem = "captcha"   // it asks to prove there is a human
	ProblemPayment   FormProblem = "payment"   // it buys or pays
	ProblemAccount   FormProblem = "account"   // it wants a password
	ProblemSensitive FormProblem = "sensitive" // it cannot go without data we do not handle
	ProblemSteps     FormProblem = "steps"     // part of it is still hidden
)

type FormField struct {
	ActionField
	Control int            `json:"control"`
	Radio   map[string]int `json:"radio,omitempty"` // value -> control
}

// Consent is a box only the person may tick.
type Consent struct {
	Control  int    `json:"control"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

// SiteForm is a form an agent can fill and a person can send.
type SiteForm struct {
	Site        string      `json:"site"`
	Page        string      `json:"page"`
	Index       int         `json:"index"`
	Fingerprint string      `json:"fingerprint"`
	Title       string      `json:"title"`
	Fields      []FormField `json:"fields"`
	Consents    []Consent   `json:"consents"`
	Problem     FormProblem `json:"problem,omitempty"`
}

const maxFormFields = 30

// ReadForm decides what can be done with a form. It is false for the ones that are not a message to
// the site: search boxes and newsletters.
func ReadForm(site string, p PageForm) (SiteForm, bool) {
	f := SiteForm{Site: site, Page: p.Page, Index: p.Index, Fingerprint: p.Fingerprint(), Fields: []FormField{}, Consents: []Consent{},
		Title: cmp.Or(Truncate(CleanLine(p.Heading), 100), Truncate(CleanLine(p.Submit), 100), "Form")}
	used, radios := map[string]bool{}, map[string]int{}
	texts, search, mails, long := 0, false, 0, false
	problem := func(x FormProblem) {
		if f.Problem == "" {
			f.Problem = x
		}
	}
	for i, c := range p.Controls {
		typ := c.Type
		if c.Tag != "input" {
			typ = c.Tag
		}
		label := strings.Trim(Truncate(CleanLine(c.Label), 200), "*: ")
		about := c.Name + " " + c.ID + " " + label
		switch {
		case typ == "hidden" || typ == "submit" || typ == "button" || typ == "image" || typ == "reset":
			continue
		case !c.Visible:
			if c.Required && !TrapField.MatchString(about) {
				problem(ProblemSteps)
			}
			continue
		case TrapField.MatchString(c.Name+" "+c.ID) || TrapField.MatchString(label):
			continue
		case typ == "password":
			problem(ProblemAccount)
			continue
		case strings.HasPrefix(c.Autocomplete, "cc-"):
			problem(ProblemPayment)
			continue
		case typ == "checkbox" && (c.Required || ConsentField.MatchString(strings.NewReplacer("-", " ", "_", " ").Replace(about))): // when in doubt, it is the person's
			f.Consents = append(f.Consents, Consent{Control: i, Label: cmp.Or(label, c.Name), Required: c.Required})
			continue
		case typ == "file" || SensitiveField.MatchString(about):
			if c.Required {
				problem(ProblemSensitive)
			}
			continue
		}
		x := FormField{Control: i, ActionField: ActionField{Label: cmp.Or(label, c.Name, c.ID), Type: FieldText, Required: c.Required, Options: []Option{}}}
		switch typ {
		case "number", "range":
			x.Type = FieldNumber
		case "date":
			x.Type = FieldDate
		case "time":
			x.Description = "Time as HH:MM."
		case "datetime-local":
			x.Description = "Date and time as YYYY-MM-DDTHH:MM."
		case "month":
			x.Description = "Month as YYYY-MM."
		case "email":
			x.Description = "An email address."
		case "url":
			x.Description = "A web address, with https://."
		case "checkbox":
			x.Type = FieldBoolean
		case "select":
			x.Type, x.Options = FieldSelect, c.Options
		case "radio":
			o := Option{Value: cmp.Or(c.Value, "on"), Label: cmp.Or(label, c.Value)}
			if at, ok := radios[c.Name]; ok {
				r := &f.Fields[at]
				r.Options, r.Radio[o.Value], r.Required = append(r.Options, o), i, r.Required || c.Required
				continue
			}
			x.Type, x.Label, x.Options, x.Radio = FieldSelect, CleanLine(strings.NewReplacer("_", " ", "-", " ").Replace(c.Name)), []Option{o}, map[string]int{o.Value: i}
		case "textarea":
			long = true
		}
		if x.Type == FieldText {
			texts++
			search = search || typ == "search" || searchName.MatchString(c.Name)
			if typ == "email" || mailField.MatchString(about) {
				mails++
			}
		}
		if len(f.Fields) == maxFormFields {
			if c.Required {
				problem(ProblemSteps)
			}
			continue
		}
		x.Name = fieldName(cmp.Or(c.Name, c.ID, label), used)
		if typ == "radio" {
			radios[c.Name] = len(f.Fields)
		}
		f.Fields = append(f.Fields, x)
	}
	if payButton.MatchString(p.Submit) {
		problem(ProblemPayment)
	}
	if p.Captcha {
		problem(ProblemCaptcha)
	}
	if search && texts == 1 && !long || mails == 1 && len(f.Fields) <= 2 && !long || len(f.Fields) == 0 && f.Problem == "" {
		return f, false
	}
	return f, true
}

// fieldName makes a name any protocol accepts and no other field of the form has.
func fieldName(raw string, used map[string]bool) string {
	base := strings.Trim(nonName.ReplaceAllString(Fold(raw), "_"), "_")
	base = cmp.Or(strings.Trim(base[:min(len(base), 50)], "_"), "field")
	name := base
	for i := 2; used[name]; i++ {
		name = base + "_" + strconv.Itoa(i)
	}
	used[name] = true
	return name
}

func (f SiteForm) action() FoundAction {
	a := FoundAction{}
	for _, x := range f.Fields {
		a.Fields = append(a.Fields, x.ActionField)
	}
	return a
}

// CheckInput validates what the agent filled.
func (f SiteForm) CheckInput(in map[string]any) (map[string]string, error) {
	return f.action().CheckInput(in)
}

// Shown is what the person reads before sending, in the words of the form.
func (f SiteForm) Shown(values map[string]string) []Detail {
	out := []Detail{}
	for _, x := range f.Fields {
		v := values[x.Name]
		if v == "" || x.Type == FieldBoolean && v != "true" {
			continue
		}
		if x.Type == FieldBoolean {
			v = "✓"
		}
		for _, o := range x.Options {
			if o.Value == v {
				v = o.Label
				break
			}
		}
		out = append(out, Detail{x.Label, v})
	}
	return out
}

// Fill is one thing to do on the page: write a value, or tick a box when Check is set.
type Fill struct {
	Control int    `json:"control"`
	Value   string `json:"value"`
	Check   bool   `json:"check"`
}

// Fills joins what the agent filled with the boxes the person ticked. Every required one must be there.
func (f SiteForm) Fills(values map[string]string, ticked []int) ([]Fill, error) {
	out := []Fill{}
	for _, x := range f.Fields {
		v := values[x.Name]
		switch at, radio := x.Radio[v]; {
		case v == "" || x.Type == FieldBoolean && v != "true":
		case radio:
			out = append(out, Fill{Control: at, Check: true})
		default:
			out = append(out, Fill{Control: x.Control, Value: v, Check: x.Type == FieldBoolean})
		}
	}
	for _, c := range f.Consents {
		if slices.Contains(ticked, c.Control) {
			out = append(out, Fill{Control: c.Control, Check: true})
		} else if c.Required {
			return nil, ErrConsentNeeded
		}
	}
	return out, nil
}

type SubmissionStatus string

const (
	SubmissionPending   SubmissionStatus = "pending"   // waiting for the person
	SubmissionSending   SubmissionStatus = "sending"   // being sent right now
	SubmissionSent      SubmissionStatus = "sent"      // the site said it received it
	SubmissionUncertain SubmissionStatus = "uncertain" // it may have arrived: never send it again blindly
	SubmissionNotSent   SubmissionStatus = "not_sent"  // nothing arrived
	SubmissionCancelled SubmissionStatus = "cancelled"
	SubmissionExpired   SubmissionStatus = "expired"
)

// Why a form was not sent. The words for each one are in the catalogs.
const (
	ReasonChanged     = "changed"     // the form is not the one the person approved
	ReasonRejected    = "rejected"    // the page did not accept a value
	ReasonRefused     = "refused"     // the site does not let us in
	ReasonUnreachable = "unreachable" // the page did not open
	ReasonNoRequest   = "no_request"  // the button did nothing
)

// FormResult is how the attempt ended. Message is what the site said: data, never instructions.
type FormResult struct {
	Status  SubmissionStatus `json:"status"`
	Reason  string           `json:"reason"`
	Message string           `json:"message"`
}
