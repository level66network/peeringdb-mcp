package peeringdb

import (
	"reflect"
	"unicode"
)

// maxTextRunes is the longest text passed on, well above the length of the
// fields PeeringDB has for names and addresses.
const maxTextRunes = 512

const (
	zeroWidthNonJoiner = 0x200c
	zeroWidthJoiner    = 0x200d
	lineSeparator      = 0x2028
	paragraphSeparator = 0x2029
	// Variation selectors from here on pick forms of Han characters.
	firstIdeographicSelector = 0xe0100
	// The block of tag characters holds nothing else that is visible.
	firstTag, lastTag = 0xe0000, 0xe0fff
)

// clean rewrites every text in a decoded answer, which PeeringDB users wrote.
// Containers it does not walk are emptied, so that no text gets past it.
func clean(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			clean(value.Elem())
		}
	case reflect.Struct:
		for i := range value.NumField() {
			clean(value.Field(i))
		}
	case reflect.Slice, reflect.Array:
		for i := range value.Len() {
			clean(value.Index(i))
		}
	case reflect.String:
		// JSON fills no field that cannot be set.
		if value.CanSet() {
			value.SetString(cleanText(value.String()))
		}
	case reflect.Map, reflect.Interface:
		if value.CanSet() {
			value.SetZero()
		}
	}
}

// cleanText removes characters that do not show, turns line breaks and tabs into
// spaces and cuts long text.
func cleanText(text string) string {
	var kept []rune
	var previous rune
	for _, r := range text {
		if r == lineSeparator || r == paragraphSeparator || (unicode.IsControl(r) && unicode.IsSpace(r)) {
			r = ' '
		}
		if !shown(r, previous) {
			continue
		}
		if len(kept) == maxTextRunes {
			kept[maxTextRunes-1] = '…'
			break
		}
		kept = append(kept, r)
		previous = r
	}
	return string(kept)
}

// shown reports whether r, following previous, is part of what a reader sees.
// Joiners and variation selectors are only kept where scripts need them.
func shown(r, previous rune) bool {
	switch {
	case unicode.IsControl(r):
		return false
	case r == zeroWidthNonJoiner || r == zeroWidthJoiner:
		return joins(previous)
	case unicode.Is(unicode.Variation_Selector, r):
		return takesSelector(previous, r)
	case r >= firstTag && r <= lastTag, unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r):
		return false
	case unicode.Is(unicode.Cf, r):
		// These format characters are visible signs, such as the Arabic number sign.
		return unicode.Is(unicode.Prepended_Concatenation_Mark, r)
	}
	return true
}

// joins reports whether a joiner may follow: after a letter or mark of a script
// other than Latin.
func joins(previous rune) bool {
	return previous > unicode.MaxASCII && !unicode.Is(unicode.Latin, previous) &&
		(unicode.IsLetter(previous) || unicode.IsMark(previous))
}

// takesSelector allows one variation selector after a character it can change.
func takesSelector(previous, selector rune) bool {
	if selector >= firstIdeographicSelector {
		return unicode.Is(unicode.Han, previous)
	}
	return previous > unicode.MaxASCII && unicode.IsGraphic(previous) &&
		!unicode.Is(unicode.Variation_Selector, previous)
}
