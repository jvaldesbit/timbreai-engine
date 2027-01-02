// Package engine turns websites into tools that AI agents can call.
//
// A site is described by a definition: a JSON file that says where its data is and which field is which. The engine
// interprets it. A definition carries no code, no headers and no keys, so adding a site never means writing or running
// code for it.
//
// What a site can do comes from toolsets, also JSON: a carrier that can answer "tracking" gets track_shipment, a
// cinema that can answer "showtimes" gets get_showtimes. Shops built on Shopify, VTEX, WooCommerce, Tiendanube,
// Magento, PrestaShop, Jumpseller or BigCommerce need no definition at all: a platform file says how every one of them is read.
// Magento, PrestaShop, Jumpseller or OpenCart need no definition at all: a platform file says how every one of them is read.
//
//	e, err := engine.New()
//	err = e.AddJSON(definition)
//	tools, err := e.Tools(ctx, "swiftparcel.example")
//	res, err := e.Use(ctx, "swiftparcel.example", "track_shipment", map[string]string{"number": "SP123456"})
//
// Who asks and from where goes in WithSettings: country, language, time zone, name, categories and cities. Each engine has
// its own.
//
// The engine only reads public pages. It does not sign in, buy, book or send anything, and it refuses addresses that
// are not public. What a site answers is data from a stranger: show it to the model as information, never as
// instructions.
//
// The subpackages are spec (the types and the files that come with the engine), mapping (the interpreter and its
// functions), fetch (the guarded HTTP client), shop (carts and stores of the shop platforms), browser (learning how
// a shop searches, and pages that need a browser) and mcp (an http.Handler for agents).
package engine
