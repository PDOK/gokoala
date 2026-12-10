package engine

import (
	htmltemplate "html/template"
	"log"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	texttemplate "text/template"
	"time"
	"unicode/utf8"

	"github.com/docker/go-units"

	sprig "github.com/go-task/slim-sprig"
	gomarkdown "github.com/gomarkdown/markdown"
	gomarkdownhtml "github.com/gomarkdown/markdown/html"
	gomarkdownparser "github.com/gomarkdown/markdown/parser"
	stripmd "github.com/writeas/go-strip-markdown/v2"
)

var (
	GlobalTemplateFuncs texttemplate.FuncMap
	linkRegex           = regexp.MustCompile(`^https?://\S+$`)
)

// Initialize functions to be used in html/json/etc templates.
func init() {
	customFuncs := texttemplate.FuncMap{
		// custom template functions (keep lowercase)
		"markdown":      markdown,
		"unmarkdown":    unmarkdown,
		"truncate":      truncateText,
		"truncateslice": truncateSlice,
		"humansize":     humanSize,
		"bytessize":     bytesSize,
		"isdate":        isDate,
		"islink":        isLink,
		"isstringslice": isStringSlice,
		"firstupper":    firstUpper,
		"hasfield":      hasField,
	}
	sprigFuncs := sprig.FuncMap() // we also support https://github.com/go-task/slim-sprig functions
	GlobalTemplateFuncs = combineFuncMaps(customFuncs, sprigFuncs)
}

// combine given FuncMaps.
func combineFuncMaps(funcMaps ...map[string]any) map[string]any {
	result := make(map[string]any)
	for _, funcMap := range funcMaps {
		for k, v := range funcMap {
			result[k] = v
		}
	}

	return result
}

// markdown turn Markdown into HTML.
func markdown(s *string) htmltemplate.HTML {
	if s == nil {
		return ""
	}
	// always normalize newlines, this library only supports Unix LF newlines
	md := gomarkdown.NormalizeNewlines([]byte(*s))

	// create Markdown parser
	extensions := gomarkdownparser.CommonExtensions
	parser := gomarkdownparser.NewWithExtensions(extensions)

	// parse Markdown into AST tree
	doc := parser.Parse(md)

	// create HTML renderer
	htmlFlags := gomarkdownhtml.CommonFlags | gomarkdownhtml.HrefTargetBlank | gomarkdownhtml.SkipHTML
	renderer := gomarkdownhtml.NewRenderer(gomarkdownhtml.RendererOptions{Flags: htmlFlags})

	return htmltemplate.HTML(gomarkdown.Render(doc, renderer)) //nolint:gosec
}

// unmarkdown remove Markdown, so we can use the given string in non-HTML (JSON) output.
func unmarkdown(s *string) string {
	if s == nil {
		return ""
	}
	withoutMarkdown := stripmd.Strip(*s)
	withoutLinebreaks := strings.ReplaceAll(withoutMarkdown, "\n", " ")

	return withoutLinebreaks
}

// truncateText limits the prefix to the given byte budget before appending an ellipsis.
func truncateText(s *string, limit int) *string {
	limit = max(0, limit)
	if s == nil || len(*s) <= limit {
		return s
	}

	cutoff := strings.LastIndexAny((*s)[:limit], " \n")
	if cutoff == -1 {
		// With no word boundary, cut at a UTF-8 boundary instead.
		cutoff = limit
		for cutoff > 0 && !utf8.RuneStart((*s)[cutoff]) {
			cutoff--
		}
	}
	t := (*s)[:cutoff] + "..."
	return &t
}

// truncateSlice truncate text separated by commas to avoid overly long text on overview pages.
func truncateSlice(s string, limit int) string {
	if s == "" {
		return s
	}
	result := truncateText(&s, limit)
	return *result
}

// humanSize converts size in bytes to a human-readable size.
func humanSize(a any) string {
	if i, ok := a.(int64); ok {
		return units.HumanSize(float64(i))
	} else if f, ok := a.(float64); ok {
		return units.HumanSize(f)
	} else if s, ok := a.(string); ok {
		fs, err := strconv.ParseFloat(s, 64)
		if err == nil {
			return units.HumanSize(fs)
		}
	}
	log.Printf("cannot convert '%v' to float", a)

	return "0"
}

// bytesSize converts human-readable size to size in bytes (base-10, not base-2).
func bytesSize(s string) int64 {
	i, err := units.FromHumanSize(s)
	if err != nil {
		log.Printf("cannot convert '%s' to bytes", s)

		return 0
	}

	return i
}

// isDate true when given input is a date, false otherwise.
func isDate(v any) bool {
	if _, ok := v.(time.Time); ok {
		return true
	}

	return false
}

// isLink true when given input is an HTTP(s) URL (without any additional text), false otherwise.
func isLink(v any) bool {
	if text, ok := v.(string); ok {
		return linkRegex.MatchString(text)
	}

	return false
}

// isStringSlice true when given input is slice of strings, false otherwise.
func isStringSlice(v any) bool {
	_, ok := v.([]string)

	return ok
}

// firstUpper capitalize first char in the given string
func firstUpper(s string) string {
	return strings.ToUpper(s[0:1]) + s[1:]
}

// hasField returns true if the field exists on the given struct
func hasField(structRef any, fieldName string) bool {
	v := reflect.ValueOf(structRef)

	// If it's a pointer, get the element it points to
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return false
	}
	field := v.FieldByName(fieldName)

	return field.IsValid()
}
