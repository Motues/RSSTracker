package service

import (
	"strings"
	"testing"

	"github.com/mmcdole/gofeed"
)

func rssWithItem(itemBody string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>Test</title><link>https://example.com</link><description>d</description><item>` + itemBody + `</item></channel></rss>`
}

func TestParseFeedXMLValid(t *testing.T) {
	body := []byte(rssWithItem(`<title>Hello</title><link>https://example.com/1</link><description>body</description>`))
	feed, repaired, err := parseFeedXML(body)
	if err != nil {
		t.Fatalf("parse valid feed: %v", err)
	}
	if repaired {
		t.Fatal("valid feed should not be marked as repaired")
	}
	if feed.Title != "Test" || len(feed.Items) != 1 || feed.Items[0].Title != "Hello" {
		t.Fatalf("unexpected parsed feed: title=%q items=%d", feed.Title, len(feed.Items))
	}
}

func TestParseFeedXMLRepairsSyntaxErrors(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		check func(t *testing.T, feed *gofeed.Feed)
	}{
		{
			name: "invalid control characters",
			body: rssWithItem("<title>A\x00B\x0bC</title>"),
			check: func(t *testing.T, feed *gofeed.Feed) {
				if got := feed.Items[0].Title; got != "ABC" {
					t.Fatalf("title = %q", got)
				}
			},
		},
		{
			name: "invalid numeric reference",
			body: rssWithItem(`<title>bad &#0; ref</title>`),
			check: func(t *testing.T, feed *gofeed.Feed) {
				got := feed.Items[0].Title
				if !strings.Contains(got, "bad") || !strings.Contains(got, "\uFFFD") || !strings.Contains(got, "ref") {
					t.Fatalf("title = %q", got)
				}
			},
		},
		{
			name: "leading garbage and utf8 bom",
			body: "\xEF\xBB\xBFWidget timeout\n" + rssWithItem(`<title>After Junk</title>`),
			check: func(t *testing.T, feed *gofeed.Feed) {
				if feed.Title != "Test" || feed.Items[0].Title != "After Junk" {
					t.Fatalf("unexpected feed: %q / %q", feed.Title, feed.Items[0].Title)
				}
			},
		},
		{
			name: "invalid utf8 bytes",
			body: rssWithItem("<title>bad \xff byte</title>"),
			check: func(t *testing.T, feed *gofeed.Feed) {
				got := feed.Items[0].Title
				if !strings.Contains(got, "bad") || !strings.Contains(got, "byte") {
					t.Fatalf("title = %q", got)
				}
			},
		},
		{
			name: "truncated document",
			body: `<?xml version="1.0"?><rss version="2.0"><channel><title>Cut</title><item><title>Item</title><link>https://e/2</link></item>`,
			check: func(t *testing.T, feed *gofeed.Feed) {
				if feed.Title != "Cut" || len(feed.Items) != 1 || feed.Items[0].Title != "Item" {
					t.Fatalf("unexpected feed: title=%q items=%d", feed.Title, len(feed.Items))
				}
			},
		},
		{
			name: "unclosed cdata",
			body: rssWithItem(`<title>CD</title><description><![CDATA[unclosed & content`),
			check: func(t *testing.T, feed *gofeed.Feed) {
				if got := feed.Items[0].Description; got != "unclosed & content" {
					t.Fatalf("description = %q", got)
				}
			},
		},
		{
			name: "unquoted attributes",
			body: `<?xml version="1.0"?><rss version=2.0><channel><title>Attrs</title><link>https://e</link><item><title>X</title><guid isPermaLink=false>g1</guid><enclosure url=https://e/a.mp3 length=123 type=audio/mpeg /></item></channel></rss>`,
			check: func(t *testing.T, feed *gofeed.Feed) {
				if feed.Title != "Attrs" || len(feed.Items) != 1 {
					t.Fatalf("unexpected feed: title=%q items=%d", feed.Title, len(feed.Items))
				}
				item := feed.Items[0]
				if len(item.Enclosures) != 1 || item.Enclosures[0].URL != "https://e/a.mp3" {
					t.Fatalf("enclosures = %+v", item.Enclosures)
				}
			},
		},
		{
			name: "unknown declared encoding",
			body: `<?xml version="1.0" encoding="x-unknown"?><rss version="2.0"><channel><title>Encoding</title><link>https://e</link><description>d</description><item><title>I</title></item></channel></rss>`,
			check: func(t *testing.T, feed *gofeed.Feed) {
				if feed.Title != "Encoding" {
					t.Fatalf("title = %q", feed.Title)
				}
			},
		},
		{
			name: "unescaped less-than in text",
			body: rssWithItem(`<title>1 < 2</title>`),
			check: func(t *testing.T, feed *gofeed.Feed) {
				if got := feed.Items[0].Title; got != "1 < 2" {
					t.Fatalf("title = %q", got)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			feed, repaired, err := parseFeedXML([]byte(tc.body))
			if err != nil {
				t.Fatalf("parse failed: %v", err)
			}
			if !repaired {
				t.Fatal("expected repair path to be used")
			}
			if len(feed.Items) == 0 {
				t.Fatal("expected at least one item")
			}
			tc.check(t, feed)
		})
	}
}

func TestRepairEntities(t *testing.T) {
	input := `<title>A & B &amp; C &nbsp; &#39; &bad; </title>` +
		`<description><![CDATA[x & y < z]]></description><!-- a & b -->`
	want := `<title>A &amp; B &amp; C &#xa0; &#39; &amp;bad; </title>` +
		`<description><![CDATA[x & y < z]]></description><!-- a & b -->`
	if got := repairEntities(input); got != want {
		t.Fatalf("repairEntities() =\n%s\nwant:\n%s", got, want)
	}
}

func TestRepairXMLStructure(t *testing.T) {
	input := `<rss version="2.0"><channel><title>T</title><item><description><p>Hello <b>world</description><link>https://e</link></item><item><description>line1<br>line2</description><guid isPermaLink=false>x</guid></item></channel></bogus></rss>`
	repaired := repairXMLStructure(input)
	if strings.Contains(repaired, "</bogus>") || strings.Contains(repaired, "<br>") {
		t.Fatalf("unexpected repaired output:\n%s", repaired)
	}
	if !strings.Contains(repaired, `isPermaLink="false"`) {
		t.Fatalf("attribute was not quoted:\n%s", repaired)
	}
	feed, err := gofeed.NewParser().ParseString(repaired)
	if err != nil {
		t.Fatalf("repaired output should parse: %v\n%s", err, repaired)
	}
	if len(feed.Items) != 2 || feed.Items[0].Title != "" || !strings.Contains(feed.Items[0].Description, "Hello <b>world") {
		t.Fatalf("unexpected parsed items: %+v", feed.Items)
	}
}

func TestParseFeedXMLDeclaredGBK(t *testing.T) {
	body := "<?xml version=\"1.0\" encoding=\"gbk\"?><rss version=\"2.0\"><channel><title>\xD6\xD0\xCE\xC4</title><link>https://e</link><description>d</description></channel></rss>"
	feed, repaired, err := parseFeedXML([]byte(body))
	if err != nil {
		t.Fatalf("parse gbk feed: %v", err)
	}
	if repaired {
		t.Fatal("declared gbk feed should parse without repair")
	}
	if feed.Title != "\u4e2d\u6587" {
		t.Fatalf("title = %q", feed.Title)
	}
}

func TestParseFeedXMLUnrecoverable(t *testing.T) {
	for _, body := range []string{"not a feed", "<html><body>oops</body></html>"} {
		feed, repaired, err := parseFeedXML([]byte(body))
		if err == nil {
			t.Fatalf("%q: expected error, got feed %+v", body, feed)
		}
		if repaired {
			t.Fatalf("%q: should not be marked repaired", body)
		}
	}
}
