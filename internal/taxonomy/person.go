package taxonomy

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const (
	// PersonModeNone disables appending person names to filenames (default, strictest privacy).
	PersonModeNone = "none"
	// PersonModeInitials appends 2-letter initials (e.g. "JS").
	PersonModeInitials = "initials"
	// PersonModeFirstName appends only the given name (e.g. "John").
	PersonModeFirstName = "first_name"
	// PersonModeInitialSurname appends first initial and surname (e.g. "J Smith").
	PersonModeInitialSurname = "initial_surname"
	// PersonModeFullName appends the cleaned full name (e.g. "John Smith").
	PersonModeFullName = "full_name"
)

var (
	jointSplitRe = regexp.MustCompile(`(?i)\s+(?:&|and)\s+|\s*&\s*`)

	personPlaceholders = map[string]struct{}{
		"none":                   {},
		"n/a":                    {},
		"na":                     {},
		"unknown":                {},
		"unspecified":            {},
		"various":                {},
		"family":                 {},
		"household":              {},
		"the occupier":           {},
		"occupier":               {},
		"the homeowner":          {},
		"homeowner":              {},
		"resident":               {},
		"the resident":           {},
		"customer":               {},
		"valued customer":        {},
		"client":                 {},
		"patient":                {},
		"member":                 {},
		"tenant":                 {},
		"account holder":         {},
		"policyholder":           {},
		"cardholder":             {},
		"dear sir":               {},
		"dear madam":             {},
		"sir/madam":              {},
		"to whom it may concern": {},
	}

	personHonorifics = map[string]struct{}{
		"mr":        {},
		"mrs":       {},
		"ms":        {},
		"miss":      {},
		"mx":        {},
		"dr":        {},
		"prof":      {},
		"professor": {},
		"rev":       {},
		"reverend":  {},
		"sir":       {},
		"lady":      {},
		"lord":      {},
		"dame":      {},
		"cllr":      {},
		"master":    {},
		"capt":      {},
		"captain":   {},
		"maj":       {},
		"major":     {},
		"col":       {},
		"colonel":   {},
		"sgt":       {},
		"hon":       {},
	}

	personSuffixes = map[string]struct{}{
		"jr":   {},
		"sr":   {},
		"ii":   {},
		"iii":  {},
		"iv":   {},
		"v":    {},
		"esq":  {},
		"phd":  {},
		"md":   {},
		"dds":  {},
		"rn":   {},
		"obe":  {},
		"mbe":  {},
		"cbe":  {},
		"kbe":  {},
		"frcs": {},
		"mrcp": {},
		"bsc":  {},
		"msc":  {},
		"ba":   {},
		"ma":   {},
	}

	surnameParticles = map[string]struct{}{
		"van":   {},
		"von":   {},
		"de":    {},
		"del":   {},
		"della": {},
		"di":    {},
		"da":    {},
		"du":    {},
		"la":    {},
		"le":    {},
		"st":    {},
	}
)

// NormalizePersonMode validates and canonicalizes a FILENAME_PERSON_MODE value.
func NormalizePersonMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "off", "false", PersonModeNone:
		return PersonModeNone, nil
	case PersonModeInitials:
		return PersonModeInitials, nil
	case PersonModeFirstName:
		return PersonModeFirstName, nil
	case PersonModeInitialSurname:
		return PersonModeInitialSurname, nil
	case PersonModeFullName:
		return PersonModeFullName, nil
	default:
		return "", fmt.Errorf("invalid FILENAME_PERSON_MODE %q (supported: none, initials, first_name, initial_surname, full_name)", raw)
	}
}

// PersonModeEnabled reports whether mode appends person labels to filenames.
func PersonModeEnabled(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case PersonModeInitials, PersonModeFirstName, PersonModeInitialSurname, PersonModeFullName:
		return true
	default:
		return false
	}
}

// CleanPersonRaw normalizes whitespace and trims edge punctuation for recipient comparisons.
func CleanPersonRaw(raw string) string {
	s := invalidFnRe.ReplaceAllString(strings.TrimSpace(raw), "")
	return strings.TrimSpace(multiSpaceRe.ReplaceAllString(s, " "))
}

// FormatPersonName deterministically formats an extracted recipient/subject person name
// according to mode while rejecting placeholders, organization echoes, digits, and emails.
func FormatPersonName(raw, mode, organization string) string {
	normMode, err := NormalizePersonMode(mode)
	if err != nil || !PersonModeEnabled(normMode) {
		return ""
	}

	s := strings.TrimSpace(multiSpaceRe.ReplaceAllString(raw, " "))
	if s == "" {
		return ""
	}
	if isRejectedPersonRaw(s, organization) {
		return ""
	}

	var formatted string
	parts := jointSplitRe.Split(s, -1)
	switch len(parts) {
	case 1:
		toks := cleanPersonTokens(parts[0], true)
		formatted = formatSinglePersonTokens(toks, normMode)
	case 2:
		// Reject lists like "Alice, Bob & Carol Smith" (>2 people separated by comma + &).
		if hasNonSuffixComma(parts[0]) {
			return ""
		}
		t0 := cleanPersonTokens(parts[0], false)
		t1 := cleanPersonTokens(parts[1], false)
		if len(t0) == 0 && len(t1) == 0 {
			return ""
		}
		if len(t0) == 0 {
			formatted = formatSinglePersonTokens(t1, normMode)
		} else if len(t1) == 0 {
			formatted = formatSinglePersonTokens(t0, normMode)
		} else if len(t0) == 1 && len(t1) >= 2 {
			formatted = formatSharedSurnameJoint(t0[0], t1, normMode)
		} else {
			f0 := formatSinglePersonTokens(t0, normMode)
			f1 := formatSinglePersonTokens(t1, normMode)
			switch {
			case f0 != "" && f1 != "":
				formatted = f0 + " & " + f1
			case f0 != "":
				formatted = f0
			default:
				formatted = f1
			}
		}
	default:
		return ""
	}

	formatted = invalidFnRe.ReplaceAllString(formatted, "")
	formatted = strings.TrimSpace(multiSpaceRe.ReplaceAllString(formatted, " "))
	if r := []rune(formatted); len(r) > 60 {
		formatted = strings.TrimSpace(string(r[:60]))
	}
	return formatted
}

func isRejectedPersonRaw(s, organization string) bool {
	low := strings.ToLower(strings.Trim(strings.TrimSpace(s), ".,;:!?'\""))
	if low == "" {
		return true
	}
	if _, bad := personPlaceholders[low]; bad {
		return true
	}
	if strings.ContainsRune(s, '@') {
		return true
	}
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	if strings.TrimSpace(organization) != "" && NormalizeName(s) == NormalizeName(organization) {
		return true
	}
	return false
}

func cleanPersonTokens(part string, allowCommaReorder bool) []string {
	s := strings.TrimSpace(part)
	if s == "" {
		return nil
	}

	// Reorder "Surname, Firstname" when there is a single comma and the right side is not a suffix.
	if allowCommaReorder && strings.Count(s, ",") == 1 {
		halves := strings.SplitN(s, ",", 2)
		left := strings.TrimSpace(halves[0])
		right := strings.TrimSpace(halves[1])
		rightKey := strings.ToLower(strings.Trim(right, ". "))
		if left != "" && right != "" {
			if _, isSuffix := personSuffixes[rightKey]; !isSuffix && !isAllSuffixTokens(right) {
				s = right + " " + left
			}
		}
	}

	rawToks := strings.Fields(s)
	toks := make([]string, 0, len(rawToks))
	for _, rt := range rawToks {
		t := strings.Trim(rt, ".,;:()\"'-’")
		if t == "" {
			continue
		}
		toks = append(toks, t)
	}

	// Strip leading honorific prefixes.
	for len(toks) > 0 {
		key := strings.ToLower(strings.TrimSuffix(toks[0], "."))
		if _, ok := personHonorifics[key]; ok {
			toks = toks[1:]
			continue
		}
		break
	}

	// Strip trailing academic/generational suffixes.
	for len(toks) > 0 {
		key := strings.ToLower(strings.TrimSuffix(toks[len(toks)-1], "."))
		if _, ok := personSuffixes[key]; ok {
			toks = toks[:len(toks)-1]
			continue
		}
		break
	}

	if len(toks) == 0 {
		return nil
	}

	// Re-check placeholder after honorific stripping (e.g. "Mr The Occupier").
	if _, bad := personPlaceholders[strings.ToLower(strings.Join(toks, " "))]; bad {
		return nil
	}

	for i, t := range toks {
		low := strings.ToLower(t)
		if i > 0 && i < len(toks)-1 {
			if _, isParticle := surnameParticles[low]; isParticle {
				toks[i] = low
				continue
			}
		}
		toks[i] = normalizeTokenCase(t)
	}
	return toks
}

func hasNonSuffixComma(part string) bool {
	if !strings.Contains(part, ",") {
		return false
	}
	halves := strings.SplitN(part, ",", 2)
	right := strings.TrimSpace(halves[1])
	return right != "" && !isAllSuffixTokens(right)
}

func isAllSuffixTokens(s string) bool {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return false
	}
	for _, f := range fields {
		key := strings.ToLower(strings.Trim(f, ".,;:()\"'"))
		if _, ok := personSuffixes[key]; !ok {
			return false
		}
	}
	return true
}

func normalizeTokenCase(tok string) string {
	hasUpper, hasLower := false, false
	for _, r := range tok {
		if unicode.IsUpper(r) {
			hasUpper = true
		} else if unicode.IsLower(r) {
			hasLower = true
		}
	}
	// Preserve already mixed-case tokens such as McDonald, MacLeod, DeVries.
	if hasUpper && hasLower {
		return tok
	}
	var b strings.Builder
	b.Grow(len(tok))
	capNext := true
	for _, r := range tok {
		if r == '-' || r == '\'' || r == '’' {
			b.WriteRune(r)
			capNext = true
			continue
		}
		if capNext {
			b.WriteRune(unicode.ToUpper(r))
			capNext = false
		} else {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func extractSurname(toks []string) string {
	if len(toks) == 0 {
		return ""
	}
	if len(toks) >= 3 {
		if _, isParticle := surnameParticles[strings.ToLower(toks[len(toks)-2])]; isParticle {
			return toks[len(toks)-2] + " " + toks[len(toks)-1]
		}
	}
	return toks[len(toks)-1]
}

func firstRuneUpper(s string) string {
	for _, r := range s {
		return string(unicode.ToUpper(r))
	}
	return ""
}

func formatSinglePersonTokens(toks []string, mode string) string {
	if len(toks) == 0 {
		return ""
	}
	if len(toks) == 1 {
		if len([]rune(toks[0])) < 2 || mode == PersonModeInitials {
			return ""
		}
		return toks[0]
	}

	firstInit := firstRuneUpper(toks[0])
	lastInit := firstRuneUpper(toks[len(toks)-1])
	surname := extractSurname(toks)

	switch mode {
	case PersonModeInitials:
		return firstInit + lastInit
	case PersonModeFirstName:
		return toks[0]
	case PersonModeInitialSurname:
		return firstInit + " " + surname
	case PersonModeFullName:
		return strings.Join(toks, " ")
	default:
		return ""
	}
}

func formatSharedSurnameJoint(firstGiven string, secondToks []string, mode string) string {
	surname := extractSurname(secondToks)
	init0 := firstRuneUpper(firstGiven)
	init1 := firstRuneUpper(secondToks[0])
	lastInit := firstRuneUpper(secondToks[len(secondToks)-1])

	switch mode {
	case PersonModeInitials:
		return init0 + lastInit + " & " + init1 + lastInit
	case PersonModeFirstName:
		return firstGiven + " & " + secondToks[0]
	case PersonModeInitialSurname:
		return init0 + " & " + init1 + " " + surname
	case PersonModeFullName:
		return firstGiven + " & " + strings.Join(secondToks, " ")
	default:
		return ""
	}
}
