package capture

import "testing"

func TestVisible(t *testing.T) {
	for name, tc := range map[string]struct{ page, want string }{
		"a block starts a line":                             {"<h1>Cart</h1><p>Your cart is <b>empty</b>.</p>", "Cart\nYour cart is empty.\n"},
		"a run of space is one":                             {"<p>Pay\n\t  now</p>", "Pay now\n"},
		"a character reference":                             {"<p>Fish &amp; chips &lt;3</p>", "Fish & chips <3\n"},
		"no script, style or note":                          {"<style>p{}</style><script>a<b</script><!-- x --><p>Hi</p>", "Hi\n"},
		"no template":                                       {"<template><p>Later</p></template><p>Now</p>", "Now\n"},
		"no hidden element":                                 {"<div hidden><div>a</div>b</div><div>c</div>", "c\n"},
		"no hidden input":                                   {"<form><input type=hidden value=x><input type='submit' value='Pay'></form>", "Pay\n"},
		"a placeholder":                                     {"<label>Name <input placeholder=\"Ada\"></label>", "Name Ada\n"},
		"a pre keeps its lines":                             {"<pre>a  b\nc</pre><p>d</p>", "a  b\nc\nd\n"},
		"a table's cells in order":                          {"<table><tr><th>Item</th><td>$9</td></tr></table>", "Item\n$9\n"},
		"a br ends a line":                                  {"<p>1 Main St<br>Austin</p>", "1 Main St\nAustin\n"},
		"a title is a line":                                 {"<html><head><title>Cart</title></head><body><main>Hi</main></body></html>", "Cart\nHi\n"},
		"a less-than sign as text":                          {"<p>1 < 2</p>", "1 < 2\n"},
		"a tag over two lines":                              {"<a\nhref=\"/\">Home</a>", "Home\n"},
		"a hidden span ends at its end tag, not at a slash": {"<p>a<span hidden/>b</span>c</p>", "ac\n"},
		"a line break in the source is a space":             {"<p>Pay\nnow</p>", "Pay now\n"},
		"a value in place of the placeholder":               {`<label>Name <input value="Ada" placeholder="Your name"></label>`, "Name Ada\n"},
		"a value that a browser does not draw":              {`<p><input type=checkbox value="on"> Gift</p><input type=password value="x" placeholder="Password">`, "Gift\nPassword\n"},
		"a textarea's text in place of the placeholder":     {`<textarea placeholder="Note">Ring twice</textarea>`, "Ring twice\n"},
		"a textarea keeps its lines":                        {"<label>\n Note\n <textarea>Ring  twice\nNo nuts</textarea></label>", "Note Ring  twice\nNo nuts\n"},
		"a button apart from the text beside it":            {"<p>Soup<button>Add</button><button>Remove</button>$9</p>", "Soup Add Remove $9\n"},
		"no password, whatever the case of its type":        {`<input type="PASSWORD" value="x" placeholder="Password">`, "Password\n"},
		"no hidden input, whatever the case of its type":    {`<p>Hi<input type="Hidden" value="x"></p>`, "Hi\n"},
		"no noscript":                                       {"<noscript><p>Turn on JavaScript</p></noscript><p>Hi</p>", "Hi\n"},
	} {
		if got, err := visible(tc.page); err != nil || got != tc.want {
			t.Errorf("%s: visible(%q) = %q, %v; want %q", name, tc.page, got, err, tc.want)
		}
	}
}
