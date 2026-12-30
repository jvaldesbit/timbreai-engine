package browser

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/jvaldesbit/timbreai-engine/spec"
)

const fields = `<label>Nombre* <input name=name required></label><label>Correo <input type=email name=mail required></label>
<label>Ciudad <select name=city><option value="">Elige</option><option value=bog>Bogotá</option></select></label>
<label>Mensaje <textarea name=msg></textarea></label><label><input type=checkbox name=terms required> Acepto los términos</label>
<input name=website_hp style="position:absolute;left:-9999px"><input type=hidden name=csrf value=x1><button>Enviar</button></form>`

// Each page is a way real sites answer a form. None of them is a real business.
func TestFormsWithBrowser(t *testing.T) {
	path := os.Getenv("BROWSER_PATH")
	if path == "" {
		t.Skip("BROWSER_PATH is not set")
	}
	script := func(do string) string {
		return `<h2>Contacto</h2><form id=f>` + fields + `<p id=out></p><script>f.addEventListener('submit',async e=>{e.preventDefault();` + do + `})</script>`
	}
	post := `const r=await fetch('/send',{method:'POST',body:new FormData(f)});`
	for _, c := range []struct {
		name, page, answer string
		status             int
		want               spec.SubmissionStatus
		reason             string
		posts              int32
	}{
		{"classic", `<h2>Contacto</h2><form method=post action=/send target=_blank>` + fields, "<h1>Gracias, recibimos tu mensaje</h1>", 200, spec.SubmissionSent, "", 1},
		{"redirect", `<h2>Contacto</h2><form method=post action=/send>` + fields, "> /thanks", 302, spec.SubmissionSent, "", 1},
		{"script", script(post + `if(r.ok){f.reset();out.textContent='¡Mensaje enviado!'}`), "{}", 200, spec.SubmissionSent, "", 1},
		{"alert", script(post + `alert('Gracias por escribirnos')`), "{}", 200, spec.SubmissionSent, "", 1},
		{"silent", script(post), "{}", 200, spec.SubmissionUncertain, "", 1},
		{"failing", script(post + `out.textContent='Error, intenta de nuevo'`), "{}", 500, spec.SubmissionUncertain, "", 1},
		{"refused", script(post + `out.textContent='Correo inválido'`), "{}", 422, spec.SubmissionNotSent, spec.ReasonRejected, 1},
		{"lies", script(post + `out.textContent='Error: campo obligatorio'`), "{}", 200, spec.SubmissionUncertain, "", 1},
		{"lies in German", script(post + `out.textContent='Fehler: ungültige Adresse';f.reset()`), "{}", 200, spec.SubmissionUncertain, "", 1},
		{"thanks in Japanese", script(post + `out.textContent='ありがとうございます'`), "{}", 200, spec.SubmissionSent, "", 1},
		{"dead", script(``), "", 200, spec.SubmissionNotSent, spec.ReasonNoRequest, 0},
		{"changed", `<form method=post action=/send>%s` + fields, "", 200, spec.SubmissionNotSent, spec.ReasonChanged, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var posts, visits atomic.Int32
			srv, _ := shop(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/send":
					posts.Add(1)
					if err := r.ParseMultipartForm(1 << 20); err != nil {
						_ = r.ParseForm()
					}
					if r.Form.Get("name") != "Ana" || r.Form.Get("mail") != "ana@x.co" || r.Form.Get("city") != "bog" || r.Form.Get("terms") == "" || r.Form.Get("csrf") != "x1" || r.Form.Get("website_hp") != "" {
						t.Error("arrived wrong", r.Form)
					}
					if to, ok := strings.CutPrefix(c.answer, "> "); ok {
						http.Redirect(w, r, to, c.status)
						return
					}
					w.WriteHeader(c.status)
					fmt.Fprint(w, c.answer)
				case "/thanks":
					fmt.Fprint(w, "<h1>¡Gracias!</h1>")
				case "/":
					extra := ""
					if visits.Add(1) > 1 {
						extra = "<input name=new>"
					}
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					fmt.Fprint(w, strings.Replace(c.page, "%s", extra, 1))
				default:
					w.WriteHeader(404)
				}
			})
			l := func() Learner {
				p := NewProxy()
				p.Dial = func(ctx context.Context, n, _ string) (net.Conn, error) {
					return (&net.Dialer{}).DialContext(ctx, n, srv.Listener.Addr().String())
				}
				return Learner{Proxy: p}
			}
			start := time.Now()
			list, err := l().ReadForms(t.Context(), path, "https://shop.test/", chromedp.IgnoreCertErrors, chromedp.NoSandbox)
			if err != nil || len(list) != 1 {
				t.Fatal(list, err)
			}
			f, ok := spec.ReadForm("shop.test", list[0])
			if !ok || f.Problem != "" || len(f.Fields) != 4 || len(f.Consents) != 1 || !f.Fields[0].Required || f.Fields[2].Type != spec.FieldSelect {
				t.Fatalf("%+v", f)
			}
			if posts.Load() != 0 {
				t.Fatal("reading sent something")
			}
			values, err := f.CheckInput(map[string]any{"name": "Ana", "mail": "ana@x.co", "city": "bog", "msg": "Hola"})
			if err != nil {
				t.Fatal(err)
			}
			fills, err := f.Fills(values, []int{f.Consents[0].Control})
			if err != nil {
				t.Fatal(err)
			}
			res, err := l().SendForm(t.Context(), path, f, fills, chromedp.IgnoreCertErrors, chromedp.NoSandbox)
			t.Logf("%.1fs %+v %v", time.Since(start).Seconds(), res, err)
			if err != nil || res.Status != c.want || res.Reason != c.reason || posts.Load() != c.posts {
				t.Errorf("%+v %v, %d posts", res, err, posts.Load())
			}
		})
	}
}
