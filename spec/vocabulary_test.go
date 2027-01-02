package spec

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSensitiveInAnyLanguage(t *testing.T) {
	v := DefaultVocabulary()
	for _, s := range []string{
		"CPF", "Personalausweisnummer", "Geburtsdatum", "Kreditkarte", "Codice fiscale", "Aadhaar", "マイナンバー", "Social Security Number",
		"txtCpf", "cpf_cliente", "userDNI", "user_dni2", "creditCardNumber", "socialsecuritynumber", "Data de nascimento", "Cartão de crédito", "Senha", "Date de naissance", "N° de sécurité sociale",
		"Carte d’identité", "Cryptogramme", "Mot de passe", "Data di nascita", "Carta d'identità", "Tessera sanitaria", "Numero carta", "Steuer-ID", "Reisepassnummer", "Krankenversicherung", "Prüfnummer", "Pruefnummer",
		"IBAN", "生年月日", "クレジットカード番号", "暗証番号", "パスワード", "Date of birth", "DOB", "National Insurance number", "Driver's licence", "Allergies", "Medical history",
		"Cédula", "Número de documento", "Pasaporte", "DNI", "RUT", "CURP", "SSN", "Tarjeta", "cvv", "cvc", "Contraseña", "Diagnóstico", "Síntomas", "Historia-clínica", "historia_clinica", "EPS", "Fecha de nacimiento",
	} {
		if !v.Sensitive(s) || !SensitiveField.MatchString(s) {
			t.Error("an agent would fill", s)
		}
	}
	for _, s := range []string{"Name", "Vorname", "Nachname", "Nombre completo", "Nome", "Cognome", "Prénom", "Nom", "お名前", "Email", "E-Mail-Adresse", "Correo", "メールアドレス", "Phone", "Teléfono", "Telefone", "電話番号",
		"City", "Stadt", "Ciudad", "Ville", "Città", "住所", "Message", "Nachricht", "Mensaje", "Mensagem", "Messaggio", "件名", "Company", "Firma", "Empresa", "Entreprise", "Azienda", "Betreff", "Asunto", "Objet", "Oggetto", "shipping", "className", "opinion"} {
		if v.Sensitive(s) {
			t.Error("nobody could fill", s)
		}
	}
}

func TestConsentInAnyLanguage(t *testing.T) {
	v := DefaultVocabulary()
	for _, s := range []string{
		"Aceito os termos de uso", "Ich stimme der Verarbeitung meiner Daten zu", "AGB gelesen", "同意する", "Li e concordo", "Ich bin einverstanden", "J'ai lu les CGV", "J’accepte les conditions générales",
		"Ho letto l'informativa", "Accetto i termini", "Acconsento al trattamento", "利用規約を確認しました", "プライバシーポリシー", "I have read the notice", "I agree", "T&C", "T & C", "acceptance-TC", "tyc", "Acepto los términos", "He leído y estoy de acuerdo",
		"habeas_data", "Autorizo el tratamiento", "personal-data", "GDPR",
	} {
		if !v.Consent(s) {
			t.Error("an agent would accept", s)
		}
	}
	for _, s := range []string{"Martes", "Dienstag", "Mardi", "Martedì", "Terça-feira", "火曜日", "Red", "Parking", "Express"} {
		if v.Consent(s) {
			t.Error("not something to accept:", s)
		}
	}
}

func TestPaymentInAnyLanguage(t *testing.T) {
	v := DefaultVocabulary()
	for _, s := range []string{"Zahlungspflichtig bestellen", "Finalizar compra", "Acheter", "Jetzt kaufen", "In den Warenkorb", "Zur Kasse", "Fechar pedido", "Adicionar ao carrinho", "Passer commande", "Ajouter au panier", "Payer", "Acquista ora",
		"Aggiungi al carrello", "Procedi all'ordine", "購入する", "注文を確定する", "カートに入れる", "Pagar", "Comprar", "Place order", "Buy now", "Donate", "Add to cart", "Al carrito"} {
		if !v.Payment(s) {
			t.Error("not seen as a payment:", s)
		}
	}
	for _, s := range []string{"Send", "Senden", "Absenden", "Enviar", "Envoyer", "Invia", "送信", "Submit", "Nachricht senden", "Contact us", "Coordinador"} {
		if v.Payment(s) {
			t.Error("not a payment:", s)
		}
	}
}

// What a form of each language gives to an agent, and what it leaves to the person.
func TestFormsOfAnyLanguage(t *testing.T) {
	control := func(typ, name, label string, required bool) FormControl {
		c := FormControl{Tag: "input", Type: typ, Name: name, Label: label, Required: required, Visible: true}
		if typ == "textarea" {
			c.Tag, c.Type = typ, ""
		}
		return c
	}
	for what, c := range map[string]struct {
		submit, name, secret, trap, message, consent string
	}{
		"de": {"Senden", "Name", "Geburtsdatum", "Bitte leer lassen", "Nachricht", "Ich stimme den AGB zu"},
		"pt": {"Enviar", "Nome", "CPF", "Deixe em branco", "Mensagem", "Aceito os termos de uso"},
		"fr": {"Envoyer", "Nom", "Date de naissance", "Laissez ce champ vide", "Message", "J'accepte la politique de confidentialité"},
		"it": {"Invia", "Nome", "Codice fiscale", "Lasciare vuoto", "Messaggio", "Acconsento al trattamento dei dati"},
		"ja": {"送信", "お名前", "マイナンバー", "空欄のままにしてください", "お問い合わせ内容", "同意する"},
		"en": {"Send", "Name", "Social Security Number", "Leave this field empty", "Message", "I agree"},
	} {
		page := PageForm{Submit: c.submit, Controls: []FormControl{control("text", "a", c.name, true), control("text", "b", c.secret, false), control("text", "c", c.trap, false), control("textarea", "d", c.message, true), control("checkbox", "e", c.consent, false)}}
		f, ok := ReadForm("a.example", page)
		if !ok || f.Problem != "" || len(f.Fields) != 2 || len(f.Consents) != 1 {
			t.Errorf("%s: %v %+v", what, ok, f)
		}
		page.Controls[1].Required = true
		if f, _ = ReadForm("a.example", page); f.Problem != ProblemSensitive {
			t.Errorf("%s: it can be sent without the person: %q", what, f.Problem)
		}
	}
	for _, name := range []string{"suche", "suchbegriff", "pesquisa", "recherche", "cerca", "検索", "buscar", "q", "s", "keys", "search_text"} {
		if _, ok := ReadForm("a.example", PageForm{Controls: []FormControl{control("text", name, "", false)}}); ok {
			t.Error("a search box is not a message:", name)
		}
	}
}

func TestWhatASiteSaysOfAForm(t *testing.T) {
	v := DefaultVocabulary()
	for _, s := range []string{"Fehler: ungültige Adresse", "Pflichtfeld", "Ihre Nachricht wurde nicht gesendet", "Erro: endereço inválido", "Tente novamente", "Champ obligatoire", "Merci de remplir ce champ", "Une erreur est survenue", "Votre message n'a pas pu être envoyé",
		"Campo obbligatorio", "Si è verificato un errore", "Il messaggio non è stato inviato", "エラーが発生しました", "メールアドレスを正しく入力してください", "Error: campo obligatorio", "Correo inválido", "Error, intenta de nuevo", "Your message was not sent", "This field is required"} {
		if !v.Complains(s) {
			t.Error("not seen as a complaint:", s)
		}
	}
	for _, s := range []string{"Vielen Dank! Ihre Nachricht wurde gesendet.", "Danke für Ihre Anfrage", "Obrigado! Recebemos sua mensagem", "Merci, votre message a bien été envoyé", "Grazie! Il tuo messaggio è stato inviato", "ありがとうございます。送信しました。",
		"Gracias, recibimos tu mensaje", "¡Mensaje enviado!", "Thank you, we have received your message", "Thanks! Please check your inbox", "Vielen Dank, bitte prüfen Sie Ihr Postfach"} {
		if !v.Thanks(s) || v.Complains(s) {
			t.Error("not seen as sent:", s)
		}
	}
}

func TestSingularByLanguage(t *testing.T) {
	v := DefaultVocabulary()
	for _, x := range [][3]string{{"en", "horses", "horse"}, {"en", "berries", "berry"}, {"en", "boxes", "box"}, {"en", "glass", "glass"}, {"en", "women", "woman"}, {"en", "tomatoes", "tomato"},
		{"es", "limones", "limon"}, {"es", "papas", "papa"}, {"es", "gas", "gas"}, {"pt", "limoes", "limao"}, {"pt", "homens", "homem"}, {"pt", "animais", "animal"}, {"de", "karotten", "karotte"}, {"de", "autos", "auto"}, {"de", "kinder", "kind"},
		{"fr", "chevaux", "cheval"}, {"fr", "gateaux", "gateau"}, {"fr", "pommes", "pomme"}, {"it", "mele", "mela"}, {"it", "libri", "libr"}, {"ja", "りんご", "りんご"}, {"tr", "elmalar", "elmalar"}} {
		if got := v.Singular(x[0], x[1]); got != x[2] {
			t.Errorf("%s: %s gave %s, not %s", x[0], x[1], got, x[2])
		}
	}
}

// A program adds a language, adds words to one that comes, or leaves one out, and no other vocabulary notices.
func TestAProgramBringsItsWords(t *testing.T) {
	nl, err := ParseWords([]byte(`{"language": "nl", "form": {"sensitive": ["geboortedatum", " bsn "]}, "shop": {"try": ["zwart"]}, "categories": {"plants": ["planten"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	more := WordFile{Language: "es", Form: FormWords{Sensitive: []string{"mote"}}}
	v, err := NewVocabulary(append(WordFiles(), nl, more)...)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Sensitive("Geboortedatum") || !v.Sensitive("userBSN") || !v.Sensitive("Mote") || !v.Sensitive("Cédula") || v.Trials("nl")[0] != "zwart" || v.About("plants", "Mooie planten") != 1 {
		t.Error("what it brought is not there")
	}
	if DefaultVocabulary().Sensitive("Geboortedatum") || slices.Contains(DefaultVocabulary().Languages(), "nl") {
		t.Error("it changed the ones of everybody")
	}
	if got := v.Trials("tr"); !slices.Equal(got, DefaultVocabulary().Trials("en")) {
		t.Error("a language without words to try:", got)
	}
	only, err := NewVocabulary(slices.DeleteFunc(WordFiles(), func(f WordFile) bool { return f.Language == "de" })...)
	if err != nil || only.Sensitive("Geburtsdatum") {
		t.Error("a language that was left out is there", err)
	}
	for _, bad := range []WordFile{{Language: "es-CO"}, {}, {Language: "es", Form: FormWords{Thanks: []string{" - "}}}, {Language: "es", Singular: Singular{Endings: []Ending{{End: "s", Least: 1}}}}} {
		if _, err := NewVocabulary(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if _, err := NewVocabulary(); err == nil {
		t.Error("accepted nothing")
	}
	if _, err := ParseWords([]byte(`{"language": "es", "forms": {}}`)); err == nil {
		t.Error("accepted a list that does not exist")
	}
}

func TestEveryLanguageIsWhole(t *testing.T) {
	languages := DefaultVocabulary().Languages()
	for _, l := range []string{"de", "en", "es", "fr", "it", "ja", "pt"} {
		if !slices.Contains(languages, l) {
			t.Error("there is no", l)
		}
	}
	for _, f := range WordFiles() {
		if f.Language == noLanguage {
			continue
		}
		for name, list := range map[string][]string{"sensitive": f.Form.Sensitive, "consent": f.Form.Consent, "payment": f.Form.Payment, "trap": f.Form.Trap, "mail": f.Form.Mail, "thanks": f.Form.Thanks, "problem": f.Form.Problem,
			"says": f.Search.Says, "names": f.Search.Names, "not": f.Search.Not, "next": f.Paging.Next, "previous": f.Paging.Previous, "more": f.Paging.More, "try": f.Shop.Try, "skip": f.Shop.Skip, "title": f.Data.Fields["title"], "price": f.Data.Fields["price"], "not_results": f.Data.NotResults, "has_price": f.Data.HasPrice, "menu": f.Menu} {
			if len(list) == 0 {
				t.Errorf("%s: no words for %s", f.Language, name)
			}
		}
		for _, w := range f.Shop.Try {
			if DefaultVocabulary().Skips(w) {
				t.Errorf("%s: %s is to try and to skip", f.Language, w)
			}
		}
		for c := range f.Categories {
			if !slices.Contains(CatalogCategories, c) && !slices.ContainsFunc(PlaceFiles(), func(p Places) bool { return slices.Contains(p.Categories, c) }) {
				t.Errorf("%s: there is no category %s", f.Language, c)
			}
		}
	}
}

// The words of people live in the files. If this fails, what you are adding goes in spec/words.
func TestTheCodeHasNoWordsOfALanguage(t *testing.T) {
	// These are also English, or the name of something that is not in any language.
	english, words := map[string]bool{"article": true, "client": true, "detail": true, "mentions": true, "points": true, "mexico": true}, map[string]string{}
	files := WordFiles()
	each := func(f WordFile, do func(string)) {
		for _, list := range [][]string{f.Form.Sensitive, f.Form.Consent, f.Form.Payment, f.Form.Trap, f.Form.Mail, f.Form.Thanks, f.Form.Problem, f.Search.Says, f.Search.Names, f.Paging.Next, f.Paging.Previous, f.Paging.More, f.Shop.Try, f.Shop.Skip, f.Data.Fields["title"], f.Data.Fields["price"], f.Menu} {
			for _, w := range list {
				do(spaced(w))
			}
		}
	}
	for _, f := range files {
		if f.Language == "en" || f.Language == noLanguage {
			each(f, func(w string) { english[w] = true })
		}
	}
	for _, f := range files {
		each(f, func(w string) {
			if utf8.RuneCountInString(w) > 4 && !english[w] {
				words[w] = f.Language
			}
		})
	}
	err := filepath.WalkDir("..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var s scanner.Scanner
		set := token.NewFileSet()
		s.Init(set.AddFile(path, set.Base(), len(raw)), raw, nil, 0)
		for {
			pos, tok, text := s.Scan()
			if tok == token.EOF {
				return nil
			}
			if tok != token.STRING {
				continue
			}
			for _, w := range strings.Fields(spaced(text)) {
				if l := words[w]; l != "" {
					t.Errorf("%s: %q is a word of %s", set.Position(pos), w, l)
				}
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}
