package normalize_test

import (
	"encoding/json"
	"testing"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/normalize"
)

func TestMarkup(t *testing.T) {
	tests := []struct{ name, html, plain, markup string }{
		{"paragraphs", "<p>Hello <b>wor</b>ld</p><p>Bye<br/>now</p>", "Hello world\nBye\nnow", "Hello world\nBye\nnow"},
		{"headings", "<h2>The role</h2><p>Text</p><h3><strong>You</strong></h3>", "The role\nText\nYou", "## The role\nText\n## You"},
		{"bold only line", "<p><strong>What you’ll do</strong>:</p><div><b>Why us?</b></div>", "What you’ll do:\nWhy us?", "## What you’ll do:\n## Why us?"},
		{"bold sentence stays", "<p><strong>We are an equal opportunity employer.</strong></p><p><b>Note:</b> read this</p>", "We are an equal opportunity employer.\nNote: read this", "We are an equal opportunity employer.\nNote: read this"},
		{"unclosed bold ends at its block", "<p><strong>Title</p><p>plain text</p>", "Title\nplain text", "## Title\nplain text"},
		{"bullets", "<ul>\n<li>one</li>\n<li><p><strong>two</strong></p></li><li> </li></ul><p>after</p>", "one\ntwo\nafter", "- one\n- two\nafter"},
		{"numbered and nested", "<ol><li>a<ul><li>b</li></ul></li><li>c</li></ol><ol><li>d</li></ol>", "a\nb\nc\nd", "1. a\n- b\n2. c\n1. d"},
		{"no raw html", "<p>&lt;img src=x&gt;</p>", "<img src=x>", "<img src=x>"},
		{
			"hard wrapped lines",
			"<div>We are hiring an Account Executive for our Mid-Market<br>segment. We get an AE who works to solve real-</div><div>&nbsp;world problems.</div><ul><li>Own the full sales cycle from the very first call<br>to the close.</li></ul>",
			"We are hiring an Account Executive for our Mid-Market segment. We get an AE who works to solve real-world problems.\nOwn the full sales cycle from the very first call to the close.",
			"We are hiring an Account Executive for our Mid-Market segment. We get an AE who works to solve real-world problems.\n- Own the full sales cycle from the very first call to the close.",
		},
		{"short lines stay", "<p>python<br>sql</p>", "python\nsql", "python\nsql"},
		{"unclosed heading", "<h2>Role<ul><li>one</li></ul>", "Role\none", "## Role\n- one"},
		{"entities write no marks", "<p>&#2;Hi&#x1;- &#01x</p>", "Hi- x", "Hi- x"},
		{"text that looks like a heading", "<p>## not one</p>", "##\u00a0not one", "##\u00a0not one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]string{"descriptionHtml": tt.html})
			if err != nil {
				t.Fatal(err)
			}
			got, err := normalize.Ashby(raw)
			if err != nil {
				t.Fatal(err)
			}
			if got.Description != tt.plain || got.Markup != tt.markup {
				t.Errorf("description = %q, markup = %q; want %q, %q", got.Description, got.Markup, tt.plain, tt.markup)
			}
		})
	}
}
