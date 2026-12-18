package content

import (
	"bytes"
	"context"
	"errors"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"golang.org/x/net/html"
	"net/url"
	"strings"
)

// Return inert formatting instructions instead of passing HTML into a WebView.
type Part struct {
	Depth          int
	Tag, Text, URL string
}
type Details struct {
	Item                       Item
	Client, Server             string
	Categories, Games, Loaders []string
	Description                []Part
	Gallery                    []Picture
}
type Picture struct{ URL, Title, Description string }
type Edition struct {
	ID, Number, Date, Type string
	Games, Loaders         []string
	Dependencies           []Edge
}

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

func safeLink(raw string, image bool) string {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || strings.ContainsAny(raw, "\\\r\n\x00") || len(raw) > 4096 {
		return ""
	}
	if image && u.Host != "cdn.modrinth.com" {
		return ""
	}
	return u.String()
}

func formatted(source string) ([]Part, error) {
	if len(source) > 1<<20 {
		return nil, ErrInvalid
	}
	var buf bytes.Buffer
	if err := markdown.Convert([]byte(source), &buf); err != nil {
		return nil, err
	}
	doc, err := html.Parse(&buf)
	if err != nil {
		return nil, err
	}
	parts := []Part{}
	var walk func(*html.Node, int) error
	walk = func(n *html.Node, depth int) error {
		if depth > 64 || len(parts) > 50000 {
			return errors.New("Слишком сложное описание.")
		}
		if n.Type == html.TextNode {
			parts = append(parts, Part{Depth: depth, Text: n.Data})
			return nil
		}
		if n.Type == html.ElementNode {
			switch n.Data {
			case "html", "body":
			case "p", "br", "hr", "h1", "h2", "h3", "h4", "h5", "h6", "pre", "code", "li", "ol", "ul", "del", "em", "strong", "blockquote", "table", "thead", "tbody", "tr", "th", "td", "a", "img":
				part := Part{Depth: depth, Tag: n.Data}
				for _, a := range n.Attr {
					if n.Data == "a" && a.Key == "href" || n.Data == "img" && a.Key == "src" {
						part.URL = safeLink(a.Val, n.Data == "img")
					}
					if n.Data == "img" && a.Key == "alt" {
						part.Text = a.Val
					}
				}
				parts = append(parts, part)
				depth++
			default:
				return nil
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if e := walk(c, depth); e != nil {
				return e
			}
		}
		return nil
	}
	if e := walk(doc, 0); e != nil {
		return nil, e
	}
	return parts, nil
}

var authors Memo[string]

func DetailsFor(ctx context.Context, id string) (Details, error) {
	p, err := Metadata(ctx, id)
	if err != nil {
		return Details{}, err
	}
	author, err := authors.Get(ctx, id, 300, func() (string, error) {
		var members []struct {
			Role string
			User struct{ Username string }
		}
		if err := read(ctx, origin+"project/"+id+"/members", "", &members); err != nil {
			return "", err
		}
		names := []string{}
		for _, m := range members {
			if strings.EqualFold(m.Role, "owner") {
				return m.User.Username, nil
			}
			if len(names) < 4 {
				names = append(names, m.User.Username)
			}
		}
		return strings.Join(names, ", "), nil
	})
	if ctx.Err() != nil {
		return Details{}, ctx.Err()
	}
	if err != nil || author == "" {
		author = "Команда " + p.Team
	}
	desc, e := formatted(p.Body)
	if e != nil {
		return Details{}, e
	}
	d := Details{Item: Item{Source: "modrinth", Kind: "mod", ID: id, Title: p.Title, Author: author, Icon: safeLink(p.Icon, true), Description: p.Description, Downloads: p.Downloads}, Client: p.Client, Server: p.Server, Categories: p.Categories, Games: p.Games, Loaders: p.Loaders, Description: desc}
	for _, g := range p.Gallery {
		if u := safeLink(g.URL, true); u != "" {
			d.Gallery = append(d.Gallery, Picture{u, g.Title, g.Description})
		}
	}
	return d, nil
}

func Editions(ctx context.Context, id string) ([]Edition, error) {
	vs, err := History(ctx, id)
	if err != nil {
		return nil, err
	}
	out := []Edition{}
	for _, v := range vs {
		out = append(out, Edition{v.ID, v.Number, v.Date, v.Type, v.Games, v.Loaders, v.Dependencies})
	}
	return out, nil
}
func Notes(ctx context.Context, id, version string) ([]Part, error) {
	vs, err := History(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if v.ID == version {
			return formatted(v.Changelog)
		}
	}
	return nil, ErrMissing
}
