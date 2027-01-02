package engine_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/mcp"
	"github.com/jvaldesbit/timbreai-engine/openapi"
	"github.com/jvaldesbit/timbreai-engine/spec"
)

func init() {
	offer := `"slug":"enfermera-clinica","cargo":"Enfermera clínica","empresa":"Clínica Ribera","comuna":"Valdivia","region":"Los Ríos","modalidad":"Presencial","contrato":"Indefinido","jornada":"Completa","sueldo_desde":"$ 1.100.000","sueldo_hasta":"$ 1.300.000","sueldo_nota":"Líquido","publicada":"2026-12-28"`
	house := `"id":"h-12","headline":"Bungalow near the lake","type":"House","price":"325,000","hoa":"$120","sqft":"1,450","acres":"0.25","beds":3,"baths":2.5,"garage":1,"neighborhood":"Lakeview","city":"Springfield","state":"Illinois","listed_at":"2026-12-20T15:00:00Z","listed_by":"Owner","contact_name":"Jane Roe"`
	car := `"slug":"serra-2019","titulo":"Serra 1.6 2019","categoria":"Carro","marca":"Aurora","modelo":"Serra","versao":"1.6","ano":2019,"km":"62.000","combustivel":"Flex","cambio":"Manual","zero_km":false,"preco":"R$ 58.900,00","cidade":"Goiânia","estado":"Goiás","publicado":"2026-12-29","anunciante":"João Prado"`
	maps.Copy(trialPages, map[string]string{
		"https://empleosdelaribera.example/api/ofertas":                  `{"ofertas":[{` + offer + `},{"slug":"cuidadora","cargo":"Cuidadora","empresa":"Ana Soto","particular":true,"comuna":"Valdivia","publicada":"2026-12-27"}]}`,
		"https://empleosdelaribera.example/api/oferta/enfermera-clinica": `{` + offer + `,"descripcion":"<p>Turnos de día.</p>","requisitos":["Título profesional"],"beneficios":["Casino"],"vacantes":2}`,
		"https://harborhomes.example/api/sales":                          `{"listings":[{` + house + `},{"id":"h-13","headline":"Lake house","type":"House","price":"Call for price","sqft":"2,100","beds":4,"city":"Springfield","listed_by":"Broker","contact_name":"Harbor Realty"}]}`,
		"https://harborhomes.example/api/listing/h-12":                   `{` + house + `,"status":"For sale","remarks":"Ask for Jane, 555-010-0199.","features":["Porch"],"built":1962}`,
		"https://carrosdoplanalto.example/api/anuncios.json":             `{"anuncios":[{` + car + `},{"slug":"vale-2022","titulo":"Vale 2022","categoria":"Carro","marca":"Aurora","modelo":"Vale","ano":2022,"km":"15.000","cambio":"Automático","zero_km":false,"preco":"Sob consulta","cidade":"Anápolis","loja":"Planalto Veículos"}]}`,
		"https://carrosdoplanalto.example/api/anuncio/serra-2019":        `{` + car + `,"descricao":"Falar com João: (62) 90000-1234.","opcionais":["Ar-condicionado"],"portas":4,"donos":1}`,
	})
}

// listingSite is a made-up site that lists everything. What it says of its country, its currency and its inputs comes first.
const listingSite = `{"site":"listings.test","name":"Listings","category":"services","home":"https://listings.test/",%s"reads":{
	"job_offers":[{"request":{"url":"https://listings.test/api/jobs?q={either(escape(query), '-')}&in={either(escape(place), '-')}&mode={either(mode, '-')}&type={either(escape(contract), '-')}&min={min_salary}&per={either(salary_period, '-')}&since={either(posted_since, '-')}&sort={either(sort, '-')}&page={page}"},` + jobRow + `}}],
	"job_offer":[{"request":{"url":"https://listings.test/api/job/{key(after(pathof(job), '/job/'))}"},"absent":true,` + jobRow + `,"description":"x.text","requirements":"x.needs","benefits":"x.gives","experience":"x.experience","openings":"x.openings","how_to_apply":"x.how","apply_url":"own(x.apply)"}}],
	"home_listings":[{"request":{"url":"https://listings.test/api/homes?deal={deal}&type={either(escape(kind), '-')}&in={either(escape(place), '-')}&q={either(escape(query), '-')}&price={min_price}-{max_price}&per={either(price_period, '-')}&area={min_area}-{max_area}&rooms={min_rooms}-{min_bedrooms}-{min_bathrooms}&by={either(seller_kind, '-')}&since={either(posted_since, '-')}&sort={either(sort, '-')}&page={page}"},` + homeRow + `}}],
	"home_listing":[{"request":{"url":"https://listings.test/api/home/{key(after(pathof(home), '/home/'))}"},"absent":true,` + homeRow + `,"description":"x.text","features":"x.features","address":"x.address","floor":"x.floor","year_built":"x.built","available_from":"x.from","energy":"x.energy"}}],
	"vehicle_listings":[{"request":{"url":"https://listings.test/api/vehicles?make={either(escape(make), '-')}&model={either(escape(model), '-')}&type={either(escape(kind), '-')}&in={either(escape(place), '-')}&q={either(escape(query), '-')}&state={either(condition, '-')}&year={min_year}-{max_year}&price={min_price}-{max_price}&run={max_distance}&fuel={either(escape(fuel), '-')}&box={either(gearbox, '-')}&by={either(seller_kind, '-')}&since={either(posted_since, '-')}&sort={either(sort, '-')}&page={page}"},` + vehicleRow + `}}],
	"vehicle_listing":[{"request":{"url":"https://listings.test/api/vehicle/{key(after(pathof(vehicle), '/vehicle/'))}"},"absent":true,` + vehicleRow + `,"description":"x.text","features":"x.features","color":"x.color","doors":"x.doors","engine":"x.engine","power":"x.power","consumption":"x.uses","owners":"x.owners","inspection":"x.inspection"}}]}}`

const jobRow = `"each":["root as x"],"fields":{"title":"x.title","about":"x.about","company":"x.company","private_employer":"x.private","city":"x.city","region":"x.region","country":"x.land","mode":"x.mode","contract":"x.contract","hours":"x.hours",
	"salary_from":"amount(x.low)","salary_to":"amount(x.high)","salary_period":"x.per","currency":"x.money","salary_note":"x.note","posted":"x.posted","closes":"x.closes","available":"x.open","url":"=https://listings.test/job/{key(x.id)}"`

const homeRow = `"each":["root as x"],"fields":{"title":"x.title","about":"x.about","deal":"x.deal","kind":"x.type","price":"amount(x.price)","currency":"x.money","price_period":"x.per","price_on_request":"x.ask","price_note":"x.note","price_includes":"x.with","fees":"amount(x.fees)","fees_period":"x.fees_per",
	"area":"x.area","area_unit":"x.unit","area_note":"x.area_note","land_area":"x.land","land_area_unit":"x.land_unit","rooms":"x.rooms","bedrooms":"x.beds","bathrooms":"x.baths","parking":"x.parking","district":"x.district","city":"x.city","region":"x.region","posted":"x.posted","seller_kind":"x.by","seller":"x.seller","available":"x.open","url":"=https://listings.test/home/{key(x.id)}"`

const vehicleRow = `"each":["root as x"],"fields":{"title":"x.title","about":"x.about","kind":"x.type","make":"x.make","model":"x.model","version":"x.version","year":"x.year","distance":"x.run","distance_unit":"x.unit","fuel":"x.fuel","gearbox":"x.box","condition":"x.state","price":"amount(x.price)","currency":"x.money","price_on_request":"x.ask",
	"price_note":"x.note","city":"x.city","region":"x.region","posted":"x.posted","seller_kind":"x.by","seller":"x.seller","available":"x.open","url":"=https://listings.test/vehicle/{key(x.id)}"`

// daysAgo is a date near now: these sites are read by engines with a real clock.
func daysAgo(n int) string { return time.Now().UTC().AddDate(0, 0, -n).Format(time.DateOnly) }

const (
	jobNurse  = `{"id":"nurse","title":"Night nurse","about":"Ward work","company":"Green Clinic","city":"Green Bay","region":"North","mode":"on_site","contract":["Permanent","Direct"],"hours":"Full time","low":"3000","high":"3600.50","per":"month","note":"Plus a night bonus","posted":"2020-01-02","closes":"2020-03-01"%s}`
	homeFlat  = `{"id":"flat","title":"Sunny flat","deal":"rent","type":"Apartment","price":"900","per":"month","note":"Two months in advance","with":["Water","Heating"],"fees":"50","fees_per":"month","area":80,"unit":"m2","area_note":"Built","rooms":4,"beds":2,"baths":1.5,"parking":1,"district":"Old Port","city":"Green Bay","region":"North","posted":"2020-01-02","by":"agency","seller":"Port Agency"%s}`
	carFinch  = `{"id":"finch","title":"Finch 1.4 2018","type":"Car","make":"Aurora","model":"Finch","version":"1.4","year":2018,"run":60000,"unit":"km","fuel":"Diesel","box":"manual","state":"used","price":"9500.50","note":"Open to offers","city":"Green Bay","region":"North","posted":"2020-01-02","by":"dealer","seller":"Bay Motors"%s}`
	reachable = `Call Jane on +1 (555) 010-0199 or 555.010.0199, jane.roe@mail.test, jane (at) mail.test, https://chat.test/15550100199 or t.me/janeroe. ROE, 2 doors, built 2015-2018, free from 2027-01-15, was $1.200.000`
)

func listingPages() map[string]string {
	return map[string]string{
		"/api/jobs": `[` + fmt.Sprintf(jobNurse, "") + `,
			{"id":"baker","title":"Baker","company":"Old Mill","city":"Green Bay","mode":"on_site","contract":"Temporary","low":"20","per":"hour","posted":"` + daysAgo(2) + `"},
			{"id":"coder","title":"Coder","company":"Far Works","city":"Elsewhere","mode":"remote","contract":"Permanent","low":"5000","high":"6000","per":"month","posted":"` + daysAgo(1) + `"},
			{"id":"abroad","title":"Coder abroad","company":"Far Works","land":"Northland","contract":"Permanent","low":"9000","per":"month","money":"eur"},
			{"id":"quiet","title":"Helper","low":"0"},
			{"id":"filled","title":"Filled","city":"Green Bay","open":false}]`,
		"/api/job/nurse": `[` + fmt.Sprintf(jobNurse, `,"text":"Nights only.","needs":["A degree","Two years"],"gives":"Meals","experience":"2 years","openings":3,"how":"Fill the form","apply":"https://listings.test/job/nurse/apply"`) + `]`,
		"/api/job/quiet": `[{"id":"quiet","title":"Helper","low":"0","open":false}]`,
		"/api/job/carer": `[{"id":"carer","title":"Carer for Jane Roe's mother","private":true,"company":"Jane Roe","contract":"Ask 5550100199","note":"By jane@mail.test","text":"` + reachable + `","needs":["Write to jane@mail.test","Patience"],"how":"Call 555 010 0199","apply":"https://chat.test/15550100199"}]`,
		"/api/homes": `[` + fmt.Sprintf(homeFlat, "") + `,
			{"id":"loft","title":"Loft","deal":"rent","type":"Loft","price":"300","per":"week","area":1000,"unit":"ft2","beds":1,"city":"Green Bay","by":"private","seller":"Jane Roe","posted":"` + daysAgo(1) + `"},
			{"id":"villa","title":"Villa","deal":"rent","type":"House","price":"0","ask":true,"area":200,"unit":"m2","beds":5,"city":"Hilltop","by":"developer","seller":"Hill Builders"},
			{"id":"cabin","title":"Cabin","deal":"rent","type":"House","price":"500","per":"month","beds":0,"city":"Green Bay Hills"},
			{"id":"sold","title":"Shop","deal":"sale","price":"90000","city":"Green Bay"}]`,
		"/api/home/flat": `[` + fmt.Sprintf(homeFlat, `,"text":"Near the park.","features":["Balcony","Lift"],"address":"12 Pier Road","floor":"3","built":1990,"from":"At once","energy":"B"`) + `]`,
		"/api/home/hut":  `[{"id":"hut","title":"Hut of Jane Roe","by":"private","seller":"Jane Roe","note":"jane@mail.test","text":"` + reachable + `","features":["Garden","Tel 5550100199"],"address":"Ask 555-010-0199"}]`,
		// Who advertises is not said, so its name is not either.
		"/api/home/unsaid": `[{"id":"unsaid","title":"Room","seller":"Jane Roe","text":"Jane shows it"}]`,
		"/api/vehicles": `[` + fmt.Sprintf(carFinch, "") + `,
			{"id":"heron","title":"Heron estate","type":"Car","make":"Aurora","model":"Heron","year":2021,"run":20000,"unit":"mi","fuel":"Hybrid","box":"automatic","state":"used","price":"15000","city":"Green Bay","by":"private","seller":"Jane Roe","posted":"` + daysAgo(3) + `"},
			{"id":"wren","title":"Wren","type":"Motorcycle","make":"Brisk","model":"Wren","year":2026,"run":0,"unit":"km","state":"new","price":"Ask us","ask":true,"city":"Hilltop"},
			{"id":"robin","title":"Aurora Robin","price":"7000"}]`,
		"/api/vehicle/finch": `[` + fmt.Sprintf(carFinch, `,"text":"One owner.","features":"Radio","color":"Red","doors":5,"engine":"1.4","power":"66 kW","uses":"5 l per 100 km","owners":1,"inspection":"Until June"`) + `]`,
		"/api/vehicle/wreck": `[{"id":"wreck","title":"Wreck, ring 5550100199","by":"private","seller":"Jane Roe","make":"Aurora","text":"` + reachable + `","features":["jane@mail.test"],"inspection":"Ask Jane","color":"Red"}]`,
		// Figures that are not a phone, because the listing says them elsewhere or for how they are written, and one that is.
		"/api/vehicle/swift": `[{"id":"swift","title":"Swift 208 2019","make":"Aurora","model":"Swift 208","version":"1.6","year":2019,"run":62000,"unit":"km","price":"5400000","text":"208 1.6 2019, 62.000 5.400.000, 208 2020 no, 300 555 2019 no","features":["3 2.0 2018","2019 120.000 km"]}]`,
		"/api/vehicle/snipe": `[{"id":"snipe","title":"Snipe","model":"ring 300 5550199","text":"300 5550199"}]`,
		"/api/vehicle/two":   `[{"id":"one","title":"One"},{"id":"three","title":"Three"}]`,
		"/api/vehicle/none":  `[]`,
	}
}

// listingEngine reads that site from a test server, over a real client, and tells what it was asked.
func listingEngine(t *testing.T, says string, s spec.Settings) (*engine.Engine, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	pages := listingPages()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		page, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("page") == "9" {
			page = "[]"
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, page)
	}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a fake site
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	e, err := engine.NewForTest(engine.WithSender(&fetch.Client{HTTP: &http.Client{Transport: tr}}), engine.WithSettings(s))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJSON([]byte(fmt.Sprintf(listingSite, says))); err != nil {
		t.Fatal(err)
	}
	return e, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(asked) }
}

type listingAnswer struct {
	Message string         `json:"message"`
	Data    map[string]any `json:"data"`
}

// askListings asks over MCP and over plain HTTP, which have to answer the same. The text is all that both said.
func askListings(t *testing.T, e *engine.Engine, tool string, in map[string]any) (listingAnswer, string) {
	t.Helper()
	input, _ := json.Marshal(in)
	plain := askIn(t.Context(), openapi.Handler(e, openapi.Options{Server: "https://agents.test", Version: "1"}), http.MethodPost, "/sites/listings.test/actions/"+tool, `{"input":`+string(input)+`}`)
	over := askIn(t.Context(), mcp.Handler(e, mcp.Options{Version: "1"}), http.MethodPost, "/",
		fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"use_site_action","arguments":{"site":"listings.test","action":%q,"input":%s}}}`, tool, input))
	var a listingAnswer
	var b struct {
		Result struct {
			IsError           bool
			StructuredContent listingAnswer
		}
	}
	if err := json.Unmarshal([]byte(plain), &a); err != nil {
		t.Fatal(plain)
	}
	if err := json.Unmarshal([]byte(over), &b); err != nil {
		t.Fatal(over)
	}
	if b.Result.IsError != (a.Data == nil) || !b.Result.IsError && !reflect.DeepEqual(a, b.Result.StructuredContent) {
		t.Fatalf("they do not answer the same:\n%s\n%s", plain, over)
	}
	return a, plain + over
}

// told is what an answer has without what is null.
func told(row any) map[string]any {
	out := maps.Clone(row.(map[string]any))
	maps.DeleteFunc(out, func(_ string, v any) bool { return v == nil })
	return out
}

func titlesIn(list any) string {
	var out []string
	rows, _ := list.([]any)
	for _, x := range rows {
		x := x.(map[string]any)
		one := x["title"].(string)
		if m, ok := x["missing"]; ok {
			one += fmt.Sprint(m)
		}
		out = append(out, one)
	}
	return strings.Join(out, ", ")
}

type listingCase struct {
	in         map[string]any
	found, may string
	yes, no    []string
}

func tryListings(t *testing.T, e *engine.Engine, tool string, cases []listingCase) {
	t.Helper()
	for _, x := range cases {
		res, raw := askListings(t, e, tool, x.in)
		if res.Data == nil {
			t.Error(x.in, raw)
			continue
		}
		if got := titlesIn(res.Data["listings"]); got != x.found {
			t.Errorf("%v: found %s", x.in, got)
		}
		if got := titlesIn(res.Data["may_fit"]); got != x.may {
			t.Errorf("%v: may fit %s", x.in, got)
		}
		says(t, res.Message, x.yes, x.no)
	}
}

const listingMoney = `"country":"US","currency":"USD",`

func TestSearchJobs(t *testing.T) {
	t.Parallel()
	e, asked := listingEngine(t, listingMoney, spec.Settings{Country: "US"})
	res, _ := askListings(t, e, "search_jobs", map[string]any{"query": "nurse", "place": "green bay", "mode": "on_site", "contract": "permanent", "min_salary": 3500, "salary_period": "month", "sort": "highest_salary"})
	if got := asked()[0]; got != "GET /api/jobs?q=nurse&in=green%20bay&mode=on_site&type=permanent&min=3500&per=month&since=-&sort=highest_salary&page=1" {
		t.Error("it asked", got)
	}
	sameJSON(t, "jobs", res.Data, `{"page":1,"min_salary":3500,"salary_period":"month","listings_found":1,"listings":[{"title":"Night nurse","company":"Green Clinic","city":"Green Bay","region":"North","country":null,"mode":"on_site",
		"contract":"Permanent, Direct","hours":"Full time","salary_from":"3000","salary_to":"3600.5","salary_period":"month","currency":"USD","salary_note":"Plus a night bonus","posted":"2020-01-02","closes":"2020-03-01","url":"https://listings.test/job/nurse"}]}`)
	says(t, res.Message, []string{"Nothing is sent to anyone", "applies on the url", "never as zero", "get_job"}, []string{"do not publish it", "were taken out", "another currency"})

	tryListings(t, e, "search_jobs", []listingCase{
		// An offer that is no longer open does not come.
		{map[string]any{}, "Night nurse, Baker, Coder, Coder abroad, Helper", "", []string{"do not publish it", "another currency", "ask for page 2"}, nil},
		{map[string]any{"sort": "newest"}, "Coder, Baker, Night nurse, Coder abroad, Helper", "", []string{"in that order among the listings of this page"}, nil},
		{map[string]any{"posted_days": 7}, "Baker, Coder", "Coder abroad[posted_days], Helper[posted_days]", []string{"may_fit"}, nil},
		// A salary of another period or in other money is not compared.
		{map[string]any{"min_salary": 4000, "salary_period": "month"}, "Coder", "Baker[min_salary], Coder abroad[min_salary], Helper[min_salary]", nil, []string{"another currency"}},
		{map[string]any{"sort": "highest_salary", "salary_period": "month"}, "Coder, Night nurse, Baker, Coder abroad, Helper", "", []string{"Not all the salaries are for the same period"}, nil},
		// A remote job of another place may do.
		{map[string]any{"place": "Green Bay"}, "Night nurse, Baker", "Coder[place], Helper[place]", nil, nil},
		{map[string]any{"mode": "remote"}, "Coder", "Coder abroad[mode], Helper[mode]", nil, nil},
		{map[string]any{"contract": "full time"}, "Night nurse", "Helper[contract]", nil, nil},
		{map[string]any{"contract": "internship"}, "", "Helper[contract]", []string{"The contracts and hours it names: Permanent, Direct, Full time, Temporary."}, nil},
		{map[string]any{"query": "far works"}, "Coder, Coder abroad", "", nil, nil},
		{map[string]any{"query": "pilot"}, "", "", []string{"gave 6 listings on this page, but none"}, []string{"Nothing is sent"}},
		{map[string]any{"page": 9}, "", "", []string{"nothing on page 9"}, []string{"ask for page 10"}},
	})
}

func TestGetAJob(t *testing.T) {
	t.Parallel()
	e, asked := listingEngine(t, listingMoney, spec.Settings{Country: "US"})
	res, _ := askListings(t, e, "get_job", map[string]any{"job": "https://listings.test/job/nurse"})
	if got := asked()[0]; got != "GET /api/job/nurse" {
		t.Error("it asked", got)
	}
	sameJSON(t, "job", res.Data, `{"title":"Night nurse","company":"Green Clinic","city":"Green Bay","region":"North","mode":"on_site","contract":"Permanent, Direct","hours":"Full time","salary_from":"3000","salary_to":"3600.5","salary_period":"month",
		"currency":"USD","salary_note":"Plus a night bonus","posted":"2020-01-02","closes":"2020-03-01","url":"https://listings.test/job/nurse","description":"Nights only.","experience":"2 years","how_to_apply":"Fill the form",
		"requirements":["A degree","Two years"],"benefits":["Meals"],"openings":3,"apply_url":"https://listings.test/job/nurse/apply"}`)
	says(t, res.Message, []string{"applies on apply_url"}, []string{"does not say here", "were taken out", "no longer available"})

	// What it does not say is unknown, a salary of 0 too.
	res, _ = askListings(t, e, "get_job", map[string]any{"job": "https://listings.test/job/quiet"})
	sameJSON(t, "quiet", res.Data, `{"title":"Helper","currency":"USD","url":"https://listings.test/job/quiet","apply_url":"https://listings.test/job/quiet"}`)
	says(t, res.Message, []string{"no longer available", "does not say here: company, city, mode, contract, hours, salary_period, posted, closes, requirements.", "do not publish it"}, nil)
}

func TestSearchHomes(t *testing.T) {
	t.Parallel()
	e, asked := listingEngine(t, listingMoney, spec.Settings{Country: "MX"})
	res, _ := askListings(t, e, "search_homes", map[string]any{"deal": "rent", "kind": "apartment", "place": "old port", "min_price": 500, "max_price": 1000, "price_period": "month", "min_area": 70, "min_bedrooms": 2, "seller_kind": "agency", "sort": "lowest_price"})
	if got := asked()[0]; got != "GET /api/homes?deal=rent&type=apartment&in=old%20port&q=-&price=500-1000&per=month&area=70-0&rooms=0-2-0&by=agency&since=-&sort=lowest_price&page=1" {
		t.Error("it asked", got)
	}
	sameJSON(t, "homes", res.Data, `{"page":1,"deal":"rent","listings_found":1,"listings":[{"title":"Sunny flat","deal":"rent","kind":"Apartment","price":"900","currency":"USD","price_period":"month","price_on_request":null,"price_note":"Two months in advance",
		"price_includes":"Water, Heating","fees":"50","fees_period":"month","area":80,"area_unit":"m2","area_note":"Built","land_area":null,"land_area_unit":null,"rooms":4,"bedrooms":2,"bathrooms":1.5,"parking":1,"district":"Old Port","city":"Green Bay","region":"North",
		"posted":"2020-01-02","seller_kind":"agency","seller":"Port Agency","url":"https://listings.test/home/flat"}]}`)
	says(t, res.Message, []string{"Nothing is sent to anyone", "contacts on the url", "with its area_unit", "price_includes and fees", "get_home"}, []string{"converted", "do not publish it", "same period"})

	tryListings(t, e, "search_homes", []listingCase{
		{map[string]any{"deal": "rent"}, "Sunny flat, Loft, Villa, Cabin", "", []string{"say that it is unknown", "same period"}, nil},
		// On request goes last when they are ordered by price, and is never under a ceiling.
		{map[string]any{"deal": "rent", "sort": "lowest_price"}, "Loft, Cabin, Sunny flat, Villa", "", nil, nil},
		{map[string]any{"deal": "rent", "sort": "highest_price"}, "Sunny flat, Cabin, Loft, Villa", "", nil, nil},
		{map[string]any{"deal": "rent", "max_price": 600, "price_period": "month"}, "Cabin", "Loft[max_price], Villa[max_price]", nil, nil},
		{map[string]any{"deal": "sale"}, "Shop", "", nil, []string{"without their period"}},
		// A place by its whole name first.
		{map[string]any{"deal": "rent", "place": "Green Bay"}, "Sunny flat, Loft", "", nil, nil},
		{map[string]any{"deal": "rent", "place": "Hills"}, "Cabin", "", nil, nil},
		{map[string]any{"deal": "rent", "place": "Nowhere"}, "", "", []string{"The places it names: Old Port, Green Bay, North, Hilltop, Green Bay Hills."}, nil},
		{map[string]any{"deal": "rent", "kind": "castle"}, "", "", []string{"The kinds it names: Apartment, Loft, House"}, nil},
		{map[string]any{"deal": "rent", "min_rooms": 3}, "Sunny flat", "Loft[min_rooms], Villa[min_rooms], Cabin[min_rooms]", nil, nil},
	})
}

// An area is compared in one unit and shown in the one of each listing, and the answer says both.
func TestTheUnitsOfAListing(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		country, says, site string
		least               float64
		converted           bool
	}{
		{"MX", listingMoney, "area=90-0", 90, true},         // asked in m2, one is in ft2
		{"US", listingMoney, "area=83.612736-0", 900, true}, // asked in ft2, the site counts in m2
		{"US", listingMoney + `"inputs":{"search_homes":{"min_area":{"unit":"ft2"},"max_area":{"unit":"ft2"}}},`, "area=900-0", 900, true},
	} {
		e, asked := listingEngine(t, x.says, spec.Settings{Country: x.country})
		res, _ := askListings(t, e, "search_homes", map[string]any{"deal": "rent", "min_area": x.least, "sort": "largest"})
		if got := asked()[0]; !strings.Contains(got, "&"+x.site+"&") {
			t.Error("it asked", got)
		}
		list := res.Data["listings"].([]any)
		if titlesIn(list) != "Villa, Loft" {
			t.Fatal(x, titlesIn(list))
		}
		if villa, loft := told(list[0]), told(list[1]); villa["area"] != 200.0 || villa["area_unit"] != "m2" || loft["area"] != 1000.0 || loft["area_unit"] != "ft2" {
			t.Error("an area was changed:", villa, loft)
		}
		if strings.Contains(res.Message, "was converted only to compare") != x.converted {
			t.Error(x, res.Message)
		}
	}

	e, asked := listingEngine(t, listingMoney+`"inputs":{"search_vehicles":{"max_distance":{"unit":"mi"}}},`, spec.Settings{Country: "MX"})
	res, _ := askListings(t, e, "search_vehicles", map[string]any{"max_distance": 50000, "sort": "least_distance"})
	if got := asked()[0]; !strings.Contains(got, "&run=31068.559612&") {
		t.Error("it asked", got)
	}
	if got := titlesIn(res.Data["listings"]); got != "Wren, Heron estate" {
		t.Error(got)
	}
	if one := told(res.Data["listings"].([]any)[1]); one["distance"] != 20000.0 || one["distance_unit"] != "mi" {
		t.Error("a distance was changed:", one)
	}
	says(t, res.Message, []string{"in km, was converted only to compare", "with its distance_unit"}, nil)
	field := func(country string) spec.ActionField {
		e, _ := listingEngine(t, listingMoney, spec.Settings{Country: country})
		tools, err := e.Tools(t.Context(), "listings.test")
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range tools {
			for _, f := range x.Input {
				if x.Name == "search_homes" && f.Name == "min_area" {
					return f
				}
			}
		}
		t.Fatal("no area")
		return spec.ActionField{}
	}
	if us, mx := field("US"), field("MX"); us.Unit != "ft2" || mx.Unit != "m2" || us.Label != "Least area (ft2)" {
		t.Error("the input does not say its unit:", us, mx)
	}
}

func TestGetAHome(t *testing.T) {
	t.Parallel()
	e, _ := listingEngine(t, listingMoney, spec.Settings{Country: "US"})
	res, _ := askListings(t, e, "get_home", map[string]any{"home": "https://listings.test/home/flat"})
	sameJSON(t, "home", res.Data, `{"title":"Sunny flat","deal":"rent","kind":"Apartment","price":"900","currency":"USD","price_period":"month","price_note":"Two months in advance","price_includes":"Water, Heating","fees":"50","fees_period":"month",
		"area":80,"area_unit":"m2","area_note":"Built","rooms":4,"bedrooms":2,"bathrooms":1.5,"parking":1,"district":"Old Port","city":"Green Bay","region":"North","posted":"2020-01-02","seller_kind":"agency","seller":"Port Agency","url":"https://listings.test/home/flat",
		"description":"Near the park.","address":"12 Pier Road","floor":"3","available_from":"At once","energy":"B","features":["Balcony","Lift"],"year_built":1990,"contact_url":"https://listings.test/home/flat"}`)
	says(t, res.Message, []string{"contacts on contact_url"}, []string{"does not say here", "were taken out"})
}

func TestSearchVehicles(t *testing.T) {
	t.Parallel()
	e, asked := listingEngine(t, listingMoney, spec.Settings{Country: "MX"})
	res, _ := askListings(t, e, "search_vehicles", map[string]any{"make": "aurora", "model": "finch", "kind": "car", "place": "Green Bay", "condition": "used", "min_year": 2015, "max_year": 2020, "min_price": 5000, "max_price": 10000, "max_distance": 70000,
		"fuel": "diesel", "gearbox": "manual", "seller_kind": "dealer"})
	if got := asked()[0]; got != "GET /api/vehicles?make=aurora&model=finch&type=car&in=Green%20Bay&q=-&state=used&year=2015-2020&price=5000-10000&run=70000&fuel=diesel&box=manual&by=dealer&since=-&sort=-&page=1" {
		t.Error("it asked", got)
	}
	sameJSON(t, "vehicles", res.Data, `{"page":1,"listings_found":1,"may_fit":[{"title":"Aurora Robin","missing":["model","kind","place","fuel","condition","min_year","max_year","max_distance","gearbox","seller_kind"],"url":"https://listings.test/vehicle/robin"}],
		"listings":[{"title":"Finch 1.4 2018","kind":"Car","make":"Aurora","model":"Finch","version":"1.4","year":2018,"distance":60000,"distance_unit":"km","fuel":"Diesel","gearbox":"manual","condition":"used","price":"9500.5","currency":"USD","price_on_request":null,
		"price_note":"Open to offers","city":"Green Bay","region":"North","posted":"2020-01-02","seller_kind":"dealer","seller":"Bay Motors","url":"https://listings.test/vehicle/finch"}]}`)
	says(t, res.Message, []string{"Nothing is sent to anyone", "with its distance_unit", "get_vehicle"}, []string{"converted", "do not publish it"})

	tryListings(t, e, "search_vehicles", []listingCase{
		{map[string]any{"sort": "latest_year"}, "Wren, Heron estate, Finch 1.4 2018, Aurora Robin", "", []string{"say that it is unknown"}, nil},
		{map[string]any{"sort": "newest"}, "Heron estate, Finch 1.4 2018, Wren, Aurora Robin", "", nil, nil},
		{map[string]any{"sort": "lowest_price"}, "Aurora Robin, Finch 1.4 2018, Heron estate, Wren", "", nil, nil},
		{map[string]any{"max_price": 8000}, "Aurora Robin", "Wren[max_price]", nil, nil},
		{map[string]any{"make": "Aurora"}, "Finch 1.4 2018, Heron estate, Aurora Robin", "", nil, nil},
		{map[string]any{"make": "Brisk", "model": "Heron"}, "", "Aurora Robin[make model]", []string{"The ones on this page: Aurora Finch, Aurora Heron, Brisk Wren."}, nil},
		{map[string]any{"condition": "new"}, "Wren", "Aurora Robin[condition]", nil, nil},
	})
}

func TestGetAVehicle(t *testing.T) {
	t.Parallel()
	e, _ := listingEngine(t, listingMoney, spec.Settings{Country: "US"})
	res, _ := askListings(t, e, "get_vehicle", map[string]any{"vehicle": "https://listings.test/vehicle/finch"})
	sameJSON(t, "vehicle", res.Data, `{"title":"Finch 1.4 2018","kind":"Car","make":"Aurora","model":"Finch","version":"1.4","year":2018,"distance":60000,"distance_unit":"km","fuel":"Diesel","gearbox":"manual","condition":"used","price":"9500.5","currency":"USD",
		"price_note":"Open to offers","city":"Green Bay","region":"North","posted":"2020-01-02","seller_kind":"dealer","seller":"Bay Motors","url":"https://listings.test/vehicle/finch","description":"One owner.","color":"Red","engine":"1.4","power":"66 kW",
		"consumption":"5 l per 100 km","inspection":"Until June","features":["Radio"],"doors":5,"owners":1,"contact_url":"https://listings.test/vehicle/finch"}`)
	for _, id := range []string{"two", "none", "missing"} {
		if res, raw := askListings(t, e, "get_vehicle", map[string]any{"vehicle": "https://listings.test/vehicle/" + id}); res.Data != nil || strings.Count(raw, "has no listing there") < 2 {
			t.Error(id, raw)
		}
	}
}

// No tool gives or asks for the phone, the email or the name of a private person, wherever the site writes them.
func TestNoListingSaysHowToReachAPerson(t *testing.T) {
	t.Parallel()
	e, asked := listingEngine(t, listingMoney, spec.Settings{Country: "US"})
	for tool, in := range map[string]map[string]any{
		"get_job":     {"job": "https://listings.test/job/carer"},
		"get_home":    {"home": "https://listings.test/home/hut"},
		"get_vehicle": {"vehicle": "https://listings.test/vehicle/wreck"},
	} {
		res, raw := askListings(t, e, tool, in)
		if res.Data == nil {
			t.Fatal(raw)
		}
		for _, x := range []string{"jane", "roe", "555", "0199", "mail.test", "chat.test", "t.me", "@"} {
			if strings.Contains(strings.ToLower(raw), x) {
				t.Errorf("%s says %q: %s", tool, x, raw)
			}
		}
		// The rest of the text stays: years, a date, a price.
		if text, _ := res.Data["description"].(string); !strings.Contains(text, "2 doors, built 2015-2018, free from 2027-01-15, was $1.200.000") {
			t.Error(tool, "description:", text)
		}
		says(t, res.Message, []string{"were taken out of the texts"}, nil)
	}
	res, _ := askListings(t, e, "get_vehicle", map[string]any{"vehicle": "https://listings.test/vehicle/swift"})
	if fmt.Sprintf("%v|%v|%v", res.Data["title"], res.Data["description"], res.Data["features"]) != "Swift 208 2019|208 1.6 2019, 62.000 5.400.000, no, no|[3 2.0 2018 2019 120.000 km]" {
		t.Error(res.Data)
	}
	if res, raw := askListings(t, e, "get_vehicle", map[string]any{"vehicle": "https://listings.test/vehicle/snipe"}); res.Data["model"] != "ring" || strings.Contains(raw, "5550199") {
		t.Error(raw)
	}
	res, raw := askListings(t, e, "get_home", map[string]any{"home": "https://listings.test/home/unsaid"})
	if strings.Contains(raw, "Jane") || res.Data["description"] != "shows it" {
		t.Error(raw)
	}
	for tool, in := range map[string]map[string]any{"search_homes": {"deal": "rent"}, "search_vehicles": {}} {
		if res, raw := askListings(t, e, tool, in); res.Data == nil || strings.Contains(raw, "Jane") || strings.Contains(raw, "Roe") {
			t.Error(tool, raw)
		}
	}

	// What looks like the way to reach someone stops before the site is asked.
	visits := len(asked())
	for tool, fields := range map[string][]string{
		"search_jobs": {"query", "place", "contract"}, "search_homes": {"query", "place", "kind"}, "search_vehicles": {"query", "place", "kind", "make", "model", "fuel"},
	} {
		for _, f := range fields {
			for _, v := range []string{"+1 555 010 0199", "jane@mail.test"} {
				if res, raw := askListings(t, e, tool, map[string]any{"deal": "rent", f: v}); res.Data != nil || strings.Count(raw, "looks like a phone, an email or a link") < 2 {
					t.Error(tool, f, raw)
				}
			}
		}
	}
	if len(asked()) != visits {
		t.Error("it visited the site:", asked()[visits:])
	}

	// No field of a read, an input or an answer is for it, and a definition cannot add one.
	reach := []string{"phone", "mobile", "email", "mail", "whatsapp", "contact_name", "advertiser", "recruiter", "plate", "vin"}
	for _, set := range spec.RuleFiles().Toolsets {
		if !slices.Contains([]string{"jobs", "homes", "vehicles"}, set.Kind) {
			continue
		}
		var names []string
		for _, r := range set.Reads {
			names = slices.Concat(names, r.Fields, r.Given)
		}
		for _, p := range set.Tools {
			if p.Effect != "read" || p.Login {
				t.Error(p.Name, "does more than read")
			}
			for _, f := range p.Input {
				names = append(names, f.Name)
			}
			for _, f := range p.Output {
				names = append(names, f.Name)
				for _, g := range f.Fields {
					names = append(names, g.Name)
				}
			}
		}
		if len(set.Does) > 0 || slices.ContainsFunc(names, func(n string) bool { return slices.Contains(reach, n) }) {
			t.Error(set.Kind, names)
		}
	}
	bad := strings.Replace(fmt.Sprintf(listingSite, ""), `"floor":"x.floor"`, `"phone":"x.phone"`, 1)
	if err := e.AddJSON([]byte(bad)); err == nil || !strings.Contains(err.Error(), `there is no "phone"`) {
		t.Error("a definition gave a phone:", err)
	}
}

func TestWhatAListingIsAskedWith(t *testing.T) {
	t.Parallel()
	e, asked := listingEngine(t, listingMoney, spec.Settings{Country: "US"})
	for _, x := range []struct {
		tool string
		in   map[string]any
		want string
	}{
		{"search_jobs", map[string]any{"min_salary": 10}, "Say what the salary is for"},
		{"search_jobs", map[string]any{"sort": "highest_salary"}, "Say what the salary is for"},
		{"search_jobs", map[string]any{"mode": "moon"}, "Choose remote, hybrid or on_site."},
		{"search_homes", map[string]any{}, "Choose sale or rent."},
		{"search_homes", map[string]any{"deal": "sale", "price_period": "month"}, "only for a rent"},
		{"search_homes", map[string]any{"deal": "sale", "min_price": 9, "max_price": 5}, "cannot be under the lowest"},
		{"search_homes", map[string]any{"deal": "sale", "min_area": 9000, "max_area": 50}, "cannot be under the lowest"},
		{"search_vehicles", map[string]any{"min_year": 2020, "max_year": 2010}, "cannot be under the lowest"},
		{"search_vehicles", map[string]any{"page": 0}, "page"},
		{"get_job", map[string]any{"job": "https://other.test/job/nurse"}, "as search_jobs returns it"},
		{"get_home", map[string]any{"home": "flat"}, "as search_homes returns it"},
		{"get_vehicle", map[string]any{"vehicle": "https://other.test/vehicle/finch"}, "as search_vehicles returns it"},
	} {
		if res, raw := askListings(t, e, x.tool, x.in); res.Data != nil || strings.Count(raw, x.want) < 2 {
			t.Error(x, raw)
		}
	}
	if len(asked()) > 0 {
		t.Error("it visited the site:", asked())
	}
}

// The prices are in the currency of the site, whatever the country of the engine.
func TestTheCurrencyOfAListing(t *testing.T) {
	t.Parallel()
	for _, x := range []struct{ says, country, currency, price string }{
		{`"country":"JP",`, "US", "JPY", "9500"},
		{`"currency":"EUR",`, "MX", "EUR", "9500.5"},
		{"", "US", "USD", "9500.5"},
	} {
		e, _ := listingEngine(t, x.says, spec.Settings{Country: x.country})
		res, _ := askListings(t, e, "get_vehicle", map[string]any{"vehicle": "https://listings.test/vehicle/finch"})
		if res.Data["currency"] != x.currency || !strings.HasPrefix(fmt.Sprint(res.Data["price"]), x.price[:4]) {
			t.Error(x, res.Data["currency"], res.Data["price"])
		}
	}
}

func TestTheExamplesOfListings(t *testing.T) {
	t.Parallel()
	for _, x := range []struct {
		site, country, language, search, get, input, url string
		in                                               map[string]string
		found, side, detail                              string
		last                                             string
	}{
		{"empleosdelaribera.example", "CL", "es", "search_jobs", "get_job", "job", "https://empleosdelaribera.example/oferta/enfermera-clinica", map[string]string{"place": "valdivia", "contract": "indefinido", "min_salary": "1200000"},
			"Enfermera clínica", "1.100.000 – $", "Clínica Ribera · Valdivia · presencial · Indefinido · Completa · publicado 2026-12-28", "https://empleosdelaribera.example/oferta/enfermera-clinica/postular"},
		{"harborhomes.example", "US", "en", "search_homes", "get_home", "home", "https://harborhomes.example/listing/h-12", map[string]string{"deal": "sale", "place": "Lakeview", "min_area": "1200"},
			"Bungalow near the lake", "325,000", "for sale · House · 1450 sq ft · 3 bedrooms · 2.5 bathrooms · Lakeview · Springfield · private", "https://harborhomes.example/listing/h-12/contact"},
		{"carrosdoplanalto.example", "BR", "pt", "search_vehicles", "get_vehicle", "vehicle", "https://carrosdoplanalto.example/anuncio/serra-2019", map[string]string{"make": "aurora", "max_price": "60000"},
			"Serra 1.6 2019", "58.900", "2019 · usado · 62000 km · Flex · manual · Goiânia · particular", "https://carrosdoplanalto.example/anuncio/serra-2019"},
	} {
		raw := readExample(t, x.site)
		g := coreIn(t, spec.Settings{Country: x.country, Language: x.language}, town{trialPages, &[]fetch.Request{}}, raw)
		d, err := spec.ParseDefinition([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if out, err := g.Try(t.Context(), engine.Plain{Definition: d}); err != nil || len(out.Answers) != 2 {
			t.Error(x.site, "both tools should answer:", out, err)
		}
		res, err := ask(t, g, x.site, x.search, x.in)
		if err != nil {
			t.Fatal(x.site, err)
		}
		if titlesIn(res.Data["listings"]) != x.found {
			t.Error(x.site, res.Data)
		}
		if l := res.Lines[x.language]; len(l) == 0 || l[0].Detail != x.detail || !strings.Contains(l[0].Side, x.side) || l[0].Href != x.url {
			t.Errorf("%+v", l)
		}
		for lang, word := range map[string]string{"en": "Nothing is sent to anyone", "es": "No se envía nada a nadie", "pt": "Nada é enviado a ninguém"} {
			r, _ := g.Known(x.site)
			res, err := g.Use(spec.WithLanguage(t.Context(), lang), r, x.get, map[string]string{x.input: x.url})
			if err != nil || !strings.Contains(res.Message, word) {
				t.Error(x.site, lang, err, res.Message)
			}
			if l := res.Lines[lang]; len(l) < 3 || l[0].Title != x.found || l[len(l)-1].Href != x.last {
				t.Errorf("%s: %+v", lang, l)
			}
			if said := fmt.Sprint(res); strings.Contains(said, "Jane") || strings.Contains(said, "João") || strings.Contains(said, "0199") || strings.Contains(said, "90000") {
				t.Error("it says who advertises:", said)
			}
		}
	}
}
