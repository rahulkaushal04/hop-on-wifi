package router

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// The sign-in page identifies the Jio family. Only signed-in pages
// identify the model. Check the firmware before trusting the AP table.
type jioRouter struct {
	c     *routerClient
	slots []jioAP
}

// The Jio console sends the gateway origin and the sign-in page as referrer.
func (j *jioRouter) fetch(path string, form url.Values) (string, error) {
	return j.c.fetchWithHeaders(path, form, http.Header{"Origin": {j.c.base}, "Referer": {j.c.base + "/"}})
}

func jioSignIn(c *routerClient, page, user, password string) (*jioRouter, error) {
	if !strings.HasPrefix(c.base, "https://") || !strings.Contains(page, "Jio Centrum Home Gateway") ||
		!strings.Contains(page, "button.login.users.dashboard") || parseInputs(page)["thispage"]["value"] != "index.html" {
		return nil, errUnexpectedPage
	}
	// Never replay the password on a redirect, even to another local address.
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	j := &jioRouter{c: c}
	dashboard, err := j.fetch("/platform.cgi", url.Values{
		"thispage": {"index.html"}, "users.username": {user}, "users.password": {password},
		"button.login.users.dashboard": {"Login"},
	})
	if err != nil {
		return nil, err
	}
	if parseInputs(dashboard)["users.password"] != nil || strings.Contains(dashboard, "Invalid credentials") {
		return nil, ErrSession
	}
	if strings.Contains(dashboard, "SRCMTF1_") && !strings.Contains(dashboard, "SRCMTF1_JCOW414_") {
		return nil, errUnexpectedPage
	}
	j.slots, err = j.accessPoints()
	if err != nil {
		return nil, err
	}
	return j, nil
}

func (j *jioRouter) SlotCount() int { return len(j.slots) }
func (j *jioRouter) FiveGHz(slot int) bool {
	return slot > 0 && slot <= len(j.slots) && j.slots[slot-1].fiveGHz
}

// A profile name can be derived from the checked AP id. SSIDs can repeat.
type jioAP struct {
	id, ssid    string
	on, fiveGHz bool
}

func (j *jioRouter) accessPoints() ([]jioAP, error) {
	page, err := j.fetch("/platform.cgi?page=accessPoints.html", nil)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(page, "SRCMTF1_JCOW414_") {
		if parseInputs(page)["users.password"] != nil {
			return nil, ErrSession
		}
		return nil, errUnexpectedPage
	}
	return parseJioAPs(page)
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
		aps[i] = jioAP{id: id, ssid: jioText(cells[3]), on: on, fiveGHz: i >= 3}
	}
	for _, ap := range aps {
		if ap.id == "" {
			return nil, errUnexpectedPage
		}
	}
	return []jioAP{aps[1], aps[2], aps[4], aps[5]}, nil
}
