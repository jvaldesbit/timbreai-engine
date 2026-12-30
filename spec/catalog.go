package spec

// CatalogSite is a public website we try every day. Being here says nothing about its owner: it is
// not a customer and does not endorse us.
type CatalogSite struct {
	Domain   string `json:"domain"`
	Address  string `json:"address"` // host that opens: some shops only answer with www
	Name     string `json:"name"`
	Category string `json:"category"`
	Bogota   bool   `json:"bogota"`  // its own page names the city
	Example  string `json:"example"` // something a person would search there. Empty when the site has no search
	// Sells are search words, in Spanish, for what it mostly has. People do not see them.
	Sells string `json:"sells"`
	// General shops have a bit of everything, so they are asked when few others match.
	General bool `json:"general"`
	// Login is what a person saw on its page, for sites whose platform does not say.
	Login []LoginMethod `json:"login"`

	Color       string `json:"color"`        // of its brand, such as #dc0000; empty when unknown
	Logo        string `json:"logo"`         // path of its icon; empty when it has none
	AccountPage string `json:"account_page"` // where it asks for the password, when the account is read page by page
}

// Searches is false for a site read with tools of its own, such as a public office.
func (s CatalogSite) Searches() bool { return s.Example != "" }

// CatalogCategories are the ones a site can have in an engine whose Settings have no Categories: it copies them when it is
// made. People see them translated.
var CatalogCategories = []string{"banking", "beauty", "books", "entertainment", "family_funds", "fashion", "food", "gifts", "government", "groceries", "hardware", "health", "home", "insurance", "laundry", "music", "pensions", "pets", "pharmacy", "restaurants", "services", "shipping", "sports", "stationery", "technology", "toys", "travel", "utilities", "vehicles", "workshops"}

// CategoryWords lets people look for a category in Spanish too. They are search words, not labels.
var CategoryWords = map[string]string{
	"banking":      "banco cuenta tarjeta certificado bancario",
	"family_funds": "caja de compensacion subsidio familiar recreacion afiliacion",
	"hardware":     "ferreteria herramientas construccion pintura",
	"health":       "salud eps citas medicas medico laboratorio autorizaciones afiliacion",
	"insurance":    "seguros soat poliza",
	"laundry":      "lavanderia lavado en seco ropa planchado",
	"restaurants":  "restaurantes reservas mesa reservar almuerzo cena carta",
	"services":     "servicios domicilio aseo limpieza",
	"stationery":   "papeleria utiles escolares cuadernos",
	"travel":       "viajes vuelos hoteles buses tiquetes aerolinea equipaje",
	"utilities":    "servicios publicos luz agua gas internet factura recibo pagar",
	"beauty":       "belleza maquillaje cosmeticos", "books": "libros libreria", "entertainment": "entretenimiento boletas",
	"fashion": "moda ropa zapatos calzado", "food": "comida alimentos cafe", "gifts": "regalos", "groceries": "mercado supermercado",
	"home": "hogar casa muebles decoracion", "music": "musica instrumentos", "pets": "mascotas veterinaria", "pharmacy": "farmacia drogueria medicamentos",
	"government": "tramites citas gobierno licencia pasaporte", "pensions": "pensiones cesantias fondos afp",
	"workshops":  "taller mecanico carro cambio de aceite frenos revision mantenimiento",
	"shipping":   "mensajeria envios transportadora paquetes encomiendas guia",
	"sports":     "deportes gimnasio camping",
	"technology": "tecnologia electronica computadores celulares", "toys": "juguetes jugueteria", "vehicles": "vehiculos carros motos repuestos",
}
