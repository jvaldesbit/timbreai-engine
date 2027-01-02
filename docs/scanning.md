<p align="center">
  <b>🇺🇸 English</b> · <a href="scanning.es.md">🇨🇴 Español</a>
</p>

# Scanning a page nobody described

`timbre scan` opens one page, once, and tells which data it publishes. Then it writes a draft of the
[definition](definitions.md) that reads it.

```sh
timbre scan https://www.some-site.example/offices              # what is there, and the draft
timbre scan -o draft.json https://www.some-site.example/offices  # writes the draft in a new file
timbre scan -use 2 https://www.some-site.example/offices       # the draft reads the second rows listed
timbre scan -json https://www.some-site.example/offices        # everything as JSON
```

**A draft is for a person to review.** It passes `timbre check` and it reads the page it came from, but whether each field
means what its name says is a guess. The engine never puts one to use, and `-o` never replaces a file.

It takes the same flags as `check` and `try` (`-country`, `-language`, `-categories`…): the page is asked for as that engine
would, and the draft is written for it. The categories are the ones of that engine. A price such as `1.250` counts as over a
thousand, unless the money of the country has three decimals.

It also says what the page is built with, and if that can be read without a definition: with your platforms in `-rules` and your
[signatures](extending.md#a-new-platform-technology) in `-signatures`, also for them.

## What it finds

| In the page | Read with `format` |
|---|---|
| Things described in JSON-LD or microdata | `jsonld`, `microdata` |
| JSON in a `<script type="application/json">`, such as the data a framework starts with | `script` |
| JSON left in a variable: `window.NAME = {…}` | `state` |
| Lists that a Next.js page pushes | `next` |
| Tables | `tables` |
| An address that answers JSON | `json` |

For each group of rows it gives how many there are, how to open them (`each`, `where`) and, for each field, the expression
that reads it, what kind of value it is, how many rows have it and one example.

It uses no browser and no language model: the same page always gives the same answer.

## How it writes the draft

1. It compares the names of the fields with the ones in [`scan/hints.json`](../scan/hints.json), which say what a read of a
   toolset usually calls its fields, and with the [words of each language](words.md). A list with names and prices becomes the reads of a shop; one with names and addresses,
   those of `places`.
2. When nothing more particular fits, it uses `records`, a toolset for any list or table: a title, a link and the other
   fields by name.
3. In the address, it takes the words of a search (`?q=…`) or the last part of the path as what changes.
4. It checks the draft with the rules of the engine and runs its tools on the page it already has. A draft that does not
   pass or reads nothing is not given.

## What to review

The scan lists what it guessed. Look at least at:

- **What each field means.** `price` can be the price before a discount, or come in cents.
- **The category and the name** of the site, and the `note`, which tells agents that nobody reviewed the draft until you
  change it.
- **The address.** That other pages are at `/list/{category}` is a guess from one page. Run `timbre try`, and try others.
- **What is missing.** It only has the rows of that page, not the ones of the next.
- **The terms of the site** and its `robots.txt`. The scan identifies itself and stops when the site refuses, but it does not
  read `robots.txt` for you.

## What it does not see

- Data that a page only shows after its scripts run. If the page asks an address for it, scan that address, or use
  `request.watch` in the definition.
- Lists written only with plain HTML, such as cards. Read them with `html` and `marks`.
- JSON packed by a framework, where each value is the position of another. The scan says when it finds it.
- A page without rows: one thing is only read when structured data says what it is.
- Pages over 2 MB, behind a sign-in, or that refuse automated visits.

`timbre scan` does not open a browser yet. For a program, `Learner.Record` of the package `browser` opens a page in one and
gives the calls for data it makes: address, method, what it sends, and how the answer begins. It repeats none and signs in
nowhere. Of cookies and of the headers that could carry a secret it keeps no value, but an address or an answer can have a token
of that visit: do not publish a recording.

## From Go

```go
p, err := scan.Site(ctx, scan.Client(e.Settings()), "https://www.some-site.example/offices")
for _, r := range p.Found {
	fmt.Println(r.Count, r.Type, r.Fields)
}

draft, err := p.Propose(e)              // the draft is for e, an *engine.Engine, which only checks it
draft, err = p.Propose(e, p.Found[1])   // from the rows you choose
fmt.Println(draft.Guesses)
```

`scan.Read` does the same with a page you already have. Names of a field in one more language go
in the [vocabulary](words.md) of the engine that proposes the draft. For a new toolset, take `scan.DefaultHints()` or write
yours, read it with `scan.ParseHints`, and use its `Site` and `Read` instead of the ones of the package.
