package engine_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	engine "github.com/jvaldesbit/timbreai-engine"
	"github.com/jvaldesbit/timbreai-engine/fetch"
	"github.com/jvaldesbit/timbreai-engine/internal/charset"
)

// legacySite serves a list in windows-1251 and reads its addresses in it, through a real client.
func legacySite(t *testing.T) (*fetch.Client, *[]string) {
	asked := &[]string{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.RawQuery)
		w.Header().Set("Content-Type", "text/html; charset=windows-1251")
		fmt.Fprint(w, charset.Encode("windows-1251", `<table><tr><th>Статус</th></tr><tr><td>В пути</td></tr></table>`+strings.Repeat(" ", 1<<20)+strings.Repeat("я", 600<<10)))
	}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.InsecureSkipVerify = true //nolint:gosec // a fake site
	tr.DialContext = func(ctx context.Context, n, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
	}
	return &fetch.Client{HTTP: &http.Client{Transport: tr}}, asked
}

func TestADefinitionOfASiteInAnotherEncoding(t *testing.T) {
	t.Parallel()
	web, asked := legacySite(t)
	e, err := engine.NewForTest(engine.WithSender(web))
	if err != nil {
		t.Fatal(err)
	}
	definition := func(escape string) []byte {
		return []byte(`{"site":"parcel.example","name":"Parcel","category":"shipping","home":"https://parcel.example/","reads":{"tracking_page":[{"each":["[number] as n"],"fields":{"url":"=https://parcel.example/find?n={n}"}}],"tracking":[{
			"request":{"url":"https://parcel.example/find?n={` + escape + `}","format":"tables"},
			"each":["root as t","t.rows as r"],"fields":{"status":"r.cells[0]"}}]}}`)
	}
	if err := e.AddJSON(definition(`escape(number, 'latin-none')`)); err == nil {
		t.Error("it took an encoding that does not exist")
	}
	if err := e.AddJSON(definition(`escape('Ж' + number, 'windows-1251')`)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		res, err := e.Use(t.Context(), "parcel.example", "track_shipment", map[string]string{"number": "123456"})
		if err != nil || res.Data["status"] != "В пути" {
			t.Fatal(res, err)
		}
	}
	// Once read it is longer than what the engine keeps, but what arrived is not.
	if len(*asked) != 1 || (*asked)[0] != "n=%C6123456" {
		t.Error("it asked for", *asked)
	}
}
