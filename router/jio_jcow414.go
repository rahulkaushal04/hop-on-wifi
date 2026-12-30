package router

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// jioAP holds the two identities needed to manage a spare network. Different
// profiles can broadcast the same SSID, across bands.
type jioAP struct {
	id, profile, ssid string
	on, fiveGHz       bool
}

func jioAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func jioText(n *html.Node) string {
	var b strings.Builder
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			b.WriteString(child.Data)
		}
	}
	return b.String()
}

// parseJioAPs accepts the six-row JCOW414 R2.61 layout. The browser sorts
// the table by status. Never use display order for persisted slot numbers.
func parseJioAPs(page string) ([]jioAP, error) {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, err
	}
	var table *html.Node
	for n := range doc.Descendants() {
		if n.DataAtom == atom.Input && jioAttr(n, "name") == "users.password" {
			return nil, ErrSession
		}
		if n.DataAtom == atom.Table && jioAttr(n, "id") == "recordsData" {
			if table != nil {
				return nil, errUnexpectedPage
			}
			table = n
		}
	}
	if table == nil {
		return nil, errUnexpectedPage
	}
	var aps [6]jioAP
	for row := range table.Descendants() {
		if row.DataAtom != atom.Tr {
			continue
		}
		var cells []*html.Node
		for c := range row.ChildNodes() {
			if c.DataAtom == atom.Td {
				cells = append(cells, c)
			}
		}
		if len(cells) == 0 {
			continue
		}
		if len(cells) != 7 {
			return nil, errUnexpectedPage
		}
		id := jioAttr(row, "id")
		if len(id) != 1 || id[0] < '1' || id[0] > '6' {
			return nil, errUnexpectedPage
		}
		i := int(id[0] - '1')
		field := func(k int) string { return strings.TrimSpace(jioText(cells[k])) }
		// Refuse reassigned or shared profiles so a spare cannot change a main network.
		if aps[i].id != "" || field(1) != "ap"+id || field(6) != "Jio_"+id {
			return nil, errUnexpectedPage
		}
		band := "2.4 GHz"
		if i >= 3 {
			band = "5 GHz"
		}
		if field(2) != band {
			return nil, errUnexpectedPage
		}
		classes := strings.Fields(jioAttr(cells[0], "class"))
		on := slices.Contains(classes, "enableIcon")
		if on == slices.Contains(classes, "disableIcon") {
			return nil, errUnexpectedPage
		}
		aps[i] = jioAP{id: id, profile: field(6), ssid: jioText(cells[3]), on: on, fiveGHz: i >= 3}
	}
	for _, ap := range aps {
		if ap.id == "" {
			return nil, errUnexpectedPage
		}
	}
	return []jioAP{aps[1], aps[2], aps[4], aps[5]}, nil
}

// readJioAPs only reads the access point inventory. It does not retrieve
// credentials or infer that a disabled network is safe to overwrite.
func readJioAPs(c *routerClient) ([]jioAP, error) {
	page, err := c.fetchPage("/platform.cgi?page=accessPoints.html", nil)
	if err != nil {
		return nil, err
	}
	return parseJioAPs(page)
}
