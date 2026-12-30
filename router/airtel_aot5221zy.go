package router

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// This file drives the Airtel AOT5221ZY through the same pages its web admin uses.
// The spare networks are on Wireless > More AP.
var airtelAOT5221ZY = Driver{
	Model:            "Airtel AOT5221ZY",
	loginPath:        "/cgi-bin/login_advance.cgi",
	matchesLoginPage: func(page string) bool { return strings.Contains(page, "AOT5221ZY") },
	signIn:           airtelSignIn,
}

// Saving restarts Wi-Fi, which cuts off a computer on Wi-Fi for a few seconds. Variables so tests can shorten them.
var settleWait, settleStep = 45 * time.Second, 2 * time.Second

// airtelRouter is a signed-in Airtel AOT5221ZY.
type airtelRouter struct {
	c *routerClient
	// Spare networks as the router reports them. Slots 1 to low are 2.4 GHz, the rest 5 GHz.
	low, high int
}

// sessionIDPattern finds the one-time id the sign-in page mixes into the password hash.
var sessionIDPattern = regexp.MustCompile(`var sid = '(\w+)'`)

// signInPagePattern matches the sign-in page, or a page that sends the browser to it.
var signInPagePattern = regexp.MustCompile(`(?i)var sid = |login`)

var errUnexpectedPage = errors.New("The router did not show its settings page. Try again in a minute.")

// airtelSignIn repeats what the sign-in page does in the browser, then reads a protected
// page to find out whether it worked.
func airtelSignIn(c *routerClient, loginPage, user, password string) (Router, error) {
	sid := sessionIDPattern.FindStringSubmatch(loginPage)
	if sid == nil {
		return nil, errors.New("The router's sign-in page has changed. Nothing was sent.")
	}
	if _, err := c.fetchPage("/cgi-bin/login_advance.cgi", url.Values{
		"Loginuser": {user}, "LoginPasswordValue": {loginHash(password, sid[1])},
		"LoginSidValue": {sid[1]}, "submitValue": {"1"}, "Prestige_Login": {"Login"},
	}); err != nil {
		return nil, err
	}
	a := &airtelRouter{c: c}
	// The counts below include the main network.
	for _, band := range []struct {
		count string
		spare *int
		slot  int
	}{{"BssidNum", &a.low, 1}, {"MbssMaxNum", &a.high, 0}} {
		if band.slot == 0 {
			band.slot = a.low + 1
		}
		_, inputs, err := a.readSlot(band.slot)
		if err == nil {
			var n int
			if n, err = strconv.Atoi(inputs[band.count]["value"]); err != nil || n < 2 {
				return nil, errUnexpectedPage
			}
			*band.spare = n - 1
			continue
		}
		// Right after a sign-in, an unexpected page counts as a refusal, so it is never retried.
		if errors.Is(err, errUnexpectedPage) {
			return nil, ErrSession
		}
		return nil, err
	}
	return a, nil
}

// encodeLikeLoginPage matches the sign-in page: percent-encoding with lowercase hex.
func encodeLikeLoginPage(s string) string {
	const safe = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_.-~!*'()"
	var b strings.Builder
	for _, ch := range []byte(s) {
		if strings.IndexByte(safe, ch) >= 0 {
			b.WriteByte(ch)
		} else {
			fmt.Fprintf(&b, "%%%02x", ch)
		}
	}
	return b.String()
}

// loginHash is what the sign-in page sends instead of the password.
func loginHash(password, sid string) string {
	sum := md5.Sum([]byte(encodeLikeLoginPage(password) + ":" + sid))
	return hex.EncodeToString(sum[:])
}

// parseInputs returns the attributes of every named <input> on the page.
func parseInputs(page string) map[string]map[string]string {
	found := map[string]map[string]string{}
	tokenizer := html.NewTokenizer(strings.NewReader(page))
	for {
		switch tokenizer.Next() {
		case html.ErrorToken:
			return found
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokenizer.Token()
			if token.Data != "input" {
				continue
			}
			attrs := map[string]string{}
			for _, attribute := range token.Attr {
				attrs[attribute.Key] = attribute.Val
			}
			if attrs["name"] != "" {
				found[attrs["name"]] = attrs
			}
		}
	}
}

// scriptValue reads `.name.value = decodeURIComponent("...")` from the page script.
func scriptValue(page, name string) string {
	m := regexp.MustCompile(name + `\.value = decodeURIComponent\("([^"]*)"\)`).FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	v, err := url.PathUnescape(m[1])
	if err != nil {
		return m[1]
	}
	return v
}

// SlotCount implements Router.
func (a *airtelRouter) SlotCount() int { return a.low + a.high }

// FiveGHz implements Router.
func (a *airtelRouter) FiveGHz(slot int) bool { return a.low > 0 && slot > a.low }

// page is where the router keeps a slot: the two bands have their own pages and row numbers.
func (a *airtelRouter) page(slot int) (prefix, enable string, row int) {
	if a.FiveGHz(slot) {
		return "/cgi-bin/wlan5_", "WlEnable", slot - a.low
	}
	return "/cgi-bin/wlan_", "APOn", slot
}

// readSlot loads one network's edit page. It returns ErrSession when the router shows
// anything else, and the form inputs that a write has to send back.
func (a *airtelRouter) readSlot(slot int) (Network, map[string]map[string]string, error) {
	prefix, enable, row := a.page(slot)
	page, err := a.c.fetchPage(prefix+"moreap_edit.cgi?EditSSIDIdx="+strconv.Itoa(row), nil)
	if err != nil {
		return Network{}, nil, err
	}
	inputs := parseInputs(page)
	box, ok := inputs[enable]
	if !ok || !strings.Contains(page, "moreap_edit") {
		// Only a page about signing in means the session ended. Anything else, say while the
		// router restarts Wi-Fi, must not make Hop-on send the password again.
		if signInPagePattern.MatchString(page) {
			return Network{}, nil, ErrSession
		}
		return Network{}, nil, errUnexpectedPage
	}
	_, on := box["checked"]
	return Network{On: on, SSID: scriptValue(page, "OldSSID"), Key: scriptValue(page, "OldWPAKey")}, inputs, nil
}

// ReadNetwork implements Router.
func (a *airtelRouter) ReadNetwork(slot int) (Network, error) {
	n, _, err := a.readSlot(slot)
	return n, err
}

// airtelTimer picks the router's own time limit: the first one it offers that is not shorter
// than asked, so Hop-on can end the pass on time and the router still ends it if Hop-on cannot.
// It returns 0, no limit, when none is long enough.
func airtelTimer(minutes int) int {
	if minutes > 0 {
		for _, offered := range []int{30, 60, 180, 360, 720, 1440} {
			if offered >= minutes {
				return offered
			}
		}
	}
	return 0
}

// WriteNetwork submits the edit form, then reads it back to see that it was applied.
func (a *airtelRouter) WriteNetwork(slot int, n Network, minutes int) error {
	_, inputs, err := a.readSlot(slot)
	if err != nil {
		return err
	}
	prefix, enable, row := a.page(slot)
	countName := "BssidNum"
	if a.FiveGHz(slot) {
		countName = "MbssMaxNum"
	}
	index, count := inputs["CurSSIDIdx"]["value"], inputs[countName]["value"]
	if index != strconv.Itoa(row) || count == "" {
		return errors.New("The router page is not what Hop-on expects. Nothing was changed.")
	}
	on := "0"
	if n.On {
		on = "1"
	}
	// The fields each page's own script sends for a WPA2 (AES) network.
	form := url.Values{
		"IsDelSSID": {"0"}, "saveflag": {"1"}, enable: {on}, "SSID": {n.SSID}, "WEP_Key1": {""},
		"PreSharedKey": {n.Key}, "EncrypTypeMode": {"AESEncryption"}, "CurSecurityMode": {"3"},
		"CurSSIDIdx": {index}, countName: {count}, "Group_Key_Update_Timer": {"86400"},
	}
	extra := map[string]string{"HideSSID": "0", "AuthMode": "WPA2PSK", "DefWEPKey": "1", "AutoWepKey": "0",
		"WPA2_Pre_Authentication": "0", "timeLimit": strconv.Itoa(airtelTimer(minutes))}
	if a.FiveGHz(slot) { // this page has no time limit
		clients := inputs["MaxAssoc"]["value"]
		if clients == "" {
			clients = "64"
		}
		extra = map[string]string{"EnableHideSsid": "0", "MaxAssoc": clients, "WpaAuthMode": "psk2",
			"WpaEncryMode": "AESEncryption", "BeaconType": "11i", "EnblAutoGenerateKeyPassphrase": "0"}
	}
	for field, value := range extra {
		form.Set(field, value)
	}
	// The connection can drop while Wi-Fi restarts, so the read-back below decides the result.
	_, _ = a.c.fetchPage(prefix+"moreAP.cgi", form)
	after, _, err := a.readSlot(slot)
	for end := time.Now().Add(settleWait); errors.Is(err, errUnreachable) && time.Now().Before(end); {
		time.Sleep(settleStep)
		after, _, err = a.readSlot(slot)
	}
	if err != nil {
		return err
	}
	if after.On != n.On || (n.On && (after.Key != n.Key || after.SSID != n.SSID)) {
		return errors.New("The router did not apply the change. Check its Wireless > More AP page.")
	}
	return nil
}
