package support

import (
	"io"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	left        = "…"
	maxSecret   = 64 << 10
	leastSecret = 8
)

const choices = `adfs admin all allow anthropic auditor auth0 authentik auto chain cognito database default deny entra external failed file github gitlab
 google ha high https id internal jumpcloud keycloak kms local low maintainer max medium member memory mitoshi none now off oidc okta onelogin openai_compat
 otlp ping plain postgres postgresql private provider public s3 single start static syslog verify viewer xhigh zitadel openid profile email groups`

const errorWords = `a accepted access acquire address after allowed already an and another any argument attempt attempts authentication authority authorization
 available bad be before begin being body broken bucket budget busy by bytes cache call cannot canceled cancelled certificate chain change changed check checked
 client close closed code column commit conflict connect connection connections constraint content context copy could count create credential credentials
 cycle data date day days deadline deadlock decode decrypt default delete delivery denied detected dial did different directory disabled disk does done down
 duplicate empty enabled encode end entry error event exceeded exist existing exists exit expected expired failed failure fatal feature field file files find
 first folder for forbidden format found from full function gateway get given gone group handshake has header held holds host in index input insert installation
 internal invalid is issuer it item its job journal json key killed large last late leader length less limit line list listen load lock locked log logs lookup
 lost malformed many match matching maximum memory message method migration minimum missing mode more moved must name names need needs network new next no
 none not nothing number of off old on one only open operation or other out over page parse parser permission permitted pool port process protocol provider
 proxy put query queue range rate read reading receive received record refused relation remote replica repository request requests required reset resource
 response result retry returned role root row rows run running same schema second seconds secret security send sent server service session set shared short
 shutdown signature signed size space start starting state statement status stopped store stream string such support supported syntax system table take
 temporarily temporary text than that the there time timeout timed to today token too transaction trusted try type unable unauthorized unavailable unexpected
 unknown unmarshal unreachable unsupported until update use used user using valid value values variable verify version violates wait waiting want was while
 with without wrong write x509 yet zero EOF HTTP HTTPS JSON OIDC PEM RSA SCIM SQLSTATE TCP TLS UDP URL UTC UTF tcp udp tls http https oauth2 pgx sql
 GET POST PUT PATCH DELETE HEAD OPTIONS get post put patch audit auth backup bus config engine leader pg pgconn restore scim`

var (
	known     = wordSet(choices, errorWords)
	ordinary  = regexp.MustCompile(`^[A-Za-z][a-z'-]{0,19}$`)
	number    = regexp.MustCompile(`^-?[0-9]{1,9}(\.[0-9]{1,6})?(ms|s|m|h|d)?$`)
	sqlState  = regexp.MustCompile(`^[0-9A-Z]{5}$`)
	routeForm = regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE|HEAD) /[A-Za-z0-9_./{}$-]*$`)
	sensitive = regexp.MustCompile(`(?i)(token|secret|key|pass|pwd|credential|dsn)`)
)

func wordSet(lists ...string) map[string]bool {
	out := map[string]bool{}
	for _, list := range lists {
		for _, w := range strings.Fields(list) {
			out[w] = true
		}
	}
	return out
}

func sentence(text string, constant bool, private map[string]bool) string {
	var out []string
	var before string
	for _, word := range strings.Fields(text) {
		core := strings.Trim(word, "\"'`()[]{}<>,.:;=")
		keep := core != "" && !private[strings.ToLower(core)] &&
			(known[core] || known[strings.ToLower(core)] || number.MatchString(core) || constant && ordinary.MatchString(core) || before == "SQLSTATE" && sqlState.MatchString(core))
		before = core
		switch {
		case keep:
			out = append(out, word)
		case len(out) == 0 || out[len(out)-1] != left:
			out = append(out, left)
		}
	}
	return strings.Join(out, " ")
}

func describe(name, text string) string {
	if text == "" || known[text] {
		return text
	}
	switch {
	case strings.HasSuffix(name, "_env"):
		return "a variable"
	case strings.HasSuffix(name, "_file") || strings.HasSuffix(name, "_dir"):
		return "a path"
	}
	if kind, _, ok := strings.Cut(text, ":"); ok && known[kind] {
		return kind + " address"
	}
	return "set"
}

func shape(name string, v reflect.Value) any {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return shape(name, v.Elem())
	case reflect.Bool:
		return v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if strings.HasSuffix(name, "_id") && v.Int() != 0 {
			return "set"
		}
		return v.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return v.Uint()
	case reflect.Float32, reflect.Float64:
		return v.Float()
	case reflect.String:
		return describe(name, v.String())
	case reflect.Slice, reflect.Array:
		return shapeList(name, v)
	case reflect.Map:
		return entries(v.Len())
	case reflect.Struct:
		return shapeStruct(v)
	}
	return "set"
}

func entries(n int) string { return strconv.Itoa(n) + " entries" }

func shapeList(name string, v reflect.Value) any {
	kind := v.Type().Elem()
	for kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}
	if v.Len() == 0 || kind.Kind() != reflect.Struct {
		return entries(v.Len())
	}
	out := make([]any, v.Len())
	for i := range out {
		out[i] = shape(name, v.Index(i))
	}
	return out
}

func shapeStruct(v reflect.Value) any {
	out := map[string]any{}
	for field, value := range v.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if !field.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		out[name] = shape(name, value)
	}
	return out
}

func eachString(name string, v reflect.Value, visit func(name, text string)) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			eachString(name, v.Elem(), visit)
		}
	case reflect.String:
		visit(name, v.String())
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			eachString(name, v.Index(i), visit)
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			eachString(name, it.Key(), visit)
			eachString(name, it.Value(), visit)
		}
	case reflect.Struct:
		for field, value := range v.Fields() {
			if field.IsExported() {
				tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
				eachString(tag, value, visit)
			}
		}
	}
}

func secretsOf(config any, environ []string) []string {
	vars := map[string]string{}
	var out []string
	for _, pair := range environ {
		name, value, _ := strings.Cut(pair, "=")
		vars[name] = value
		if sensitive.MatchString(name) {
			out = append(out, value)
		}
	}
	eachString("", reflect.ValueOf(config), func(name, text string) {
		switch {
		case text == "" || !sensitive.MatchString(name):
		case strings.HasSuffix(name, "_env"):
			out = append(out, vars[text])
		case strings.HasSuffix(name, "_file") || name == "tls_key":
			out = append(out, linesOf(text)...)
		default:
			out = append(out, text)
		}
		if u, err := url.Parse(text); err == nil && u.User != nil {
			password, _ := u.User.Password()
			out = append(out, password)
		}
	})
	if path := vars["PGPASSFILE"]; path != "" {
		for _, line := range linesOf(path) {
			out = append(out, line[strings.LastIndex(line, ":")+1:])
		}
	}
	slices.Sort(out)
	return slices.DeleteFunc(slices.Compact(out), func(s string) bool { return len(s) < leastSecret || known[s] })
}

func linesOf(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, maxSecret))
	if err != nil {
		return nil
	}
	var out []string
	for line := range strings.Lines(string(body)) {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "-----") {
			out = append(out, line)
		}
	}
	return out
}

func namesOf(config any) map[string]bool {
	out := map[string]bool{}
	eachString("", reflect.ValueOf(config), func(_, text string) {
		if known[text] {
			return
		}
		for _, part := range strings.FieldsFunc(text, separator) {
			if len(part) > 2 {
				out[strings.ToLower(part)] = true
			}
		}
	})
	return out
}

func separator(r rune) bool {
	return r != '-' && r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
}
