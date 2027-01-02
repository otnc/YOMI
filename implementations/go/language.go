package yomi

import (
	"regexp"
	"strings"
)

// anyLanguage marks an entry that applies to every input language.
const anyLanguage = "*"

var languageTagRe = regexp.MustCompile(`^(?i:[a-z]{2,8}|x)(-[A-Za-z0-9]{1,8})*$`)

func isLanguageTag(tag string) bool { return languageTagRe.MatchString(tag) }

// language returns the lower-case language that metadata gives to entries without their own.
func (d *Dictionary) language() string {
	if declared := d.Metadata["language"]; declared != "" {
		return strings.ToLower(declared)
	}
	return "ja"
}

// languageOf returns the lower-case input language of an entry.
func languageOf(e *Entry, inherited string) string {
	if own := extString(e.Ext, "language"); own != "" {
		return strings.ToLower(own)
	}
	return inherited
}

// languagesOverlap reports whether some input language matches both tags. "ja" covers "ja-jp".
func languagesOverlap(a, b string) bool {
	return a == anyLanguage || b == anyLanguage || strings.HasPrefix(a+"-", b+"-") || strings.HasPrefix(b+"-", a+"-")
}

func (d *Dictionary) warnInvalidLanguage() {
	if declared := d.Metadata["language"]; declared != "" && !isLanguageTag(declared) {
		d.warnf("metadata language %q is not a BCP 47 language tag (kept)", declared)
	}
}

func (d *Dictionary) warnInvalidLanguageOf(e *Entry) {
	for _, key := range [...]string{"language", "surface_language"} {
		value, exists := e.Ext[key]
		tag, _ := value.(string)
		if exists && !isLanguageTag(tag) && (key != "language" || tag != anyLanguage) {
			d.warnf("line %d: ext.%s is not a BCP 47 language tag (kept)", e.Line, key)
		}
	}
}
