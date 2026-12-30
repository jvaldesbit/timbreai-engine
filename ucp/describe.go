package ucp

import "github.com/jvaldesbit/timbreai-engine/spec"

// text is a string of a schema that says what it is.
func text(voice spec.Voice, key string) object {
	return object{"type": "string", "description": voice.Say(spec.Phrase{Key: "ucp." + key})}
}

func list(of object) object { return object{"type": "array", "items": of} }

// about is a tool of the catalog: its fields, besides the ones that the three have.
func (s *Server) about(voice spec.Voice, tool string, fields object, needed ...string) Description {
	price := voice.Say(spec.Phrase{Key: "ucp.input.price"})
	if s.o.Currency != "" {
		price = voice.Say(spec.Phrase{Key: "ucp.input.price_in", Args: spec.Args{"currency": s.o.Currency}})
	}
	categories := list(object{"type": "string"})
	if s.o.CategoryHelp != "" {
		categories["description"] = s.o.CategoryHelp
	}
	units := object{"type": "integer", "minimum": 0}
	fields["context"] = object{"type": "object", "properties": object{
		"language": text(voice, "input.language"), "currency": text(voice, "input.currency"), "address_country": text(voice, "input.country"), "intent": text(voice, "input.intent")}}
	fields["filters"] = object{"type": "object", "properties": object{
		"categories":   categories,
		"price":        object{"type": "object", "description": price, "properties": object{"min": units, "max": units}},
		s.o.ShopFilter: list(text(voice, "input.shop"))}}
	return Description{Title: voice.Say(spec.Phrase{Key: "ucp." + tool + ".title"}), Text: voice.Say(spec.Phrase{Key: "ucp." + tool}),
		Payload: object{"type": "object", "properties": fields, "required": needed}}
}

func (s *Server) aboutSearch(voice spec.Voice) Description {
	return s.about(voice, "search_catalog", object{"query": text(voice, "input.query"),
		"pagination": object{"type": "object", "properties": object{"cursor": object{"type": "string"}, "limit": object{"type": "integer", "minimum": 1, "maximum": s.o.MaxPageSize}}}}, "query")
}

func (s *Server) aboutLookup(voice spec.Voice) Description {
	ids := list(text(voice, "input.id"))
	ids["minItems"], ids["maxItems"] = 1, mostIDs
	return s.about(voice, "lookup_catalog", object{"ids": ids}, "ids")
}

func (s *Server) aboutProduct(voice spec.Voice) Description {
	return s.about(voice, "get_product", object{"id": text(voice, "input.id")}, "id")
}
