package router

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var jioJCOW414 = Driver{
	Model:            "Jio Centrum",
	matchesLoginPage: jioLoginPage,
	signIn: func(c *routerClient, page, user, password string) (Router, error) {
		return jioSignIn(c, page, user, password)
	},
}

func jioLoginPage(page string) bool {
	return strings.Contains(page, "Jio Centrum Home Gateway") && strings.Contains(page, "button.login.users.dashboard") && parseInputs(page)["thispage"]["value"] == "index.html"
}

// The sign-in page identifies the Jio family. Only signed-in pages
// identify the model. Check the firmware before trusting the AP table.
type jioRouter struct {
	c     *routerClient
	slots []jioAP
}

// The Jio console sends the gateway origin and the sign-in page as referrer.
func (j *jioRouter) fetch(path string, form url.Values) (string, error) {
	return j.c.fetchWithHeaders(path, form, http.Header{"User-Agent": {"Mozilla/5.0"}, "Origin": {j.c.base}, "Referer": {j.c.base + "/"}})
}

func jioSignIn(c *routerClient, page, user, password string) (*jioRouter, error) {
	if !strings.HasPrefix(c.base, "https://") || !jioLoginPage(page) {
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
	j.slots, _, err = j.accessPoints()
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

func (j *jioRouter) accessPoints() ([]jioAP, string, error) {
	page, err := j.fetch("/platform.cgi?page=accessPoints.html", nil)
	if err != nil {
		return nil, "", err
	}
	if !strings.Contains(page, "SRCMTF1_JCOW414_") {
		if parseInputs(page)["users.password"] != nil {
			return nil, "", ErrSession
		}
		return nil, "", errUnexpectedPage
	}
	aps, err := parseJioAPs(page)
	return aps, parseInputs(page)["token"]["value"], err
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

// Read the editor for this exact row. An SSID alone cannot identify a profile.
func (j *jioRouter) profile(ap jioAP) (url.Values, error) {
	page, err := j.fetch("/platform.cgi", url.Values{
		"button.edit.profiles.profiles." + ap.id: {"edit"}, "thispage": {"profiles.html"}, "configRowId": {ap.id},
	})
	if err != nil {
		return nil, err
	}
	inputs := parseInputs(page)
	if inputs["users.password"] != nil {
		return nil, ErrSession
	}
	security := map[string]string{"dot11Profile.security": "WPA2", "dot11Profile.authMethods": "PSK", "dot11Profile.pairwiseCiphers": "CCMP"}
	form := url.Values{}
	for name, attrs := range inputs {
		if (attrs["type"] == "hidden" && !strings.HasPrefix(name, "button.")) || name == "dot11Profile.ssid" || name == "dot11Profile.pskPassAscii" {
			form.Set(name, attrs["value"])
		}
	}
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return nil, err
	}
	submit := "button.config.profiles.profiles." + ap.id
	for n := range doc.Descendants() {
		name := jioAttr(n, "name")
		if (n.DataAtom == atom.Button || n.DataAtom == atom.Input) && name == submit {
			form.Set(name, jioAttr(n, "value"))
		}
		expected, ok := security[name]
		if n.DataAtom != atom.Select || !ok {
			continue
		}
		for opt := range n.Descendants() {
			if opt.DataAtom != atom.Option || !slices.ContainsFunc(opt.Attr, func(a html.Attribute) bool { return a.Key == "selected" }) {
				continue
			}
			if !strings.EqualFold(strings.TrimSpace(jioText(opt)), expected) || jioAttr(opt, "value") == "" {
				return nil, errUnexpectedPage
			}
			form.Set(name, jioAttr(opt, "value"))
			delete(security, name)
		}
	}
	if len(security) != 0 || !form.Has(submit) || form.Get("dot11Profile.ssid") != ap.ssid {
		return nil, errUnexpectedPage
	}
	return form, nil
}

func (j *jioRouter) slot(slot int) (jioAP, string, error) {
	if slot < 1 || slot > j.SlotCount() {
		return jioAP{}, "", errUnexpectedPage
	}
	aps, token, err := j.accessPoints()
	if err != nil {
		return jioAP{}, "", err
	}
	return aps[slot-1], token, nil
}

func (j *jioRouter) ReadNetwork(slot int) (Network, error) {
	ap, _, err := j.slot(slot)
	if err != nil {
		return Network{}, err
	}
	n := Network{On: ap.on, SSID: ap.ssid}
	if !ap.on {
		return n, nil
	}
	f, err := j.profile(ap)
	if err != nil {
		return Network{}, err
	}
	n.Key = f.Get("dot11Profile.pskPassAscii")
	if len(n.Key) < 8 || strings.Trim(n.Key, "*") == "" {
		return Network{}, errUnexpectedPage
	}
	return n, nil
}

var errJioUnconfirmed = errors.New("The Jio gateway did not confirm the requested network settings.")

// Hop-on handles expiry on both bands. Never enable a profile before verifying
// the new credentials, or rewrite a network that is already in use.
func (j *jioRouter) WriteNetwork(slot int, n Network, _ int) error {
	ap, token, err := j.slot(slot)
	if err != nil {
		return err
	}
	if ap.on {
		if ap.ssid != n.SSID {
			return errJioUnconfirmed
		}
		if n.On {
			current, err := j.ReadNetwork(slot)
			if err != nil {
				return err
			}
			if current != n {
				return errJioUnconfirmed
			}
			return nil
		}
	} else if !n.On {
		return nil
	}
	action := "disable"
	if n.On {
		action = "enable"
		form, err := j.profile(ap)
		if err != nil {
			return err
		}
		if form.Get("token") == "" || token == "" || len(n.Key) < 8 || len(n.Key) > 63 || n.SSID == "" {
			return errUnexpectedPage
		}
		form.Set("dot11Profile.ssid", n.SSID)
		form.Set("dot11Profile.pskPassAscii", n.Key)
		if _, err = j.fetch("/platform.cgi", form); err != nil {
			return err
		}
		ap, _, err = j.slot(slot)
		if err != nil {
			return err
		}
		if ap.on || ap.ssid != n.SSID {
			return errJioUnconfirmed
		}
		saved, err := j.profile(ap)
		if err != nil {
			return err
		}
		if saved.Get("dot11Profile.pskPassAscii") != n.Key {
			return errJioUnconfirmed
		}
		// Opening the profile may have invalidated the earlier status token.
		ap, token, err = j.slot(slot)
		if err != nil {
			return err
		}
		if ap.on || ap.ssid != n.SSID {
			return errJioUnconfirmed
		}
	}
	if token == "" {
		return errUnexpectedPage
	}
	_, err = j.fetch("/platform.cgi", url.Values{"thispage": {"accessPoints.html"}, "token": {token}, "accessPoints.checkbox": {ap.id}, "button." + action + ".accessPoints.accessPoints": {action}})
	if err != nil {
		return err
	}
	got, err := j.ReadNetwork(slot)
	if err != nil {
		return err
	}
	if got.On != n.On || n.On && got != n {
		return errJioUnconfirmed
	}
	return nil
}
