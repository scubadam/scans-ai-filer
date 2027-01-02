package taxonomy

import "testing"

func TestNormalizePersonMode(t *testing.T) {
	tests := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"", PersonModeNone, false},
		{"none", PersonModeNone, false},
		{"OFF", PersonModeNone, false},
		{"false", PersonModeNone, false},
		{"initials", PersonModeInitials, false},
		{"first_name", PersonModeFirstName, false},
		{"  INITIAL_SURNAME ", PersonModeInitialSurname, false},
		{"full_name", PersonModeFullName, false},
		{"surname_only", "", true},
	}

	for _, tc := range tests {
		got, err := NormalizePersonMode(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizePersonMode(%q): expected error, got %q", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizePersonMode(%q): unexpected error: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizePersonMode(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestFormatPersonName(t *testing.T) {
	const org = "Barchester Healthcare Homes Limited"

	tests := []struct {
		name string
		raw  string
		mode string
		org  string
		want string
	}{
		// Disabled mode
		{"none mode", "John Smith", PersonModeNone, org, ""},
		{"empty mode", "John Smith", "", org, ""},

		// All modes on standard name
		{"initials", "John Smith", PersonModeInitials, org, "JS"},
		{"first_name", "John Smith", PersonModeFirstName, org, "John"},
		{"initial_surname", "John Smith", PersonModeInitialSurname, org, "J Smith"},
		{"full_name", "John Smith", PersonModeFullName, org, "John Smith"},

		// Honorifics, middle names, already-initialed
		{"honorific mr", "Mr John Smith", PersonModeInitialSurname, org, "J Smith"},
		{"honorific mrs", "Mrs Margaret Elizabeth Jones", PersonModeInitialSurname, org, "M Jones"},
		{"honorific dr dot", "Dr. Alice Brown", PersonModeInitialSurname, org, "A Brown"},
		{"already initialed", "Mr J. Smith", PersonModeInitialSurname, org, "J Smith"},
		{"double initials", "J. A. Smith", PersonModeInitialSurname, org, "J Smith"},

		// Comma reordering and suffixes
		{"surname comma upper", "MORRIS, JOHN", PersonModeInitialSurname, org, "J Morris"},
		{"surname comma initial", "Smith, J", PersonModeInitialSurname, org, "J Smith"},
		{"suffix phd", "John Smith, PhD", PersonModeInitialSurname, org, "J Smith"},
		{"suffix jr", "Robert Jones, Jr.", PersonModeInitialSurname, org, "R Jones"},

		// Hyphens, apostrophes, mixed case, particles, Unicode
		{"hyphenated upper", "MARY SMITH-JONES", PersonModeInitialSurname, org, "M Smith-Jones"},
		{"apostrophe upper", "JOHN O'CONNOR", PersonModeInitialSurname, org, "J O'Connor"},
		{"mixed case preserved", "James McDonald", PersonModeInitialSurname, org, "J McDonald"},
		{"particle preserved", "Jan van Dijk", PersonModeInitialSurname, org, "J van Dijk"},
		{"particle upper normalized", "JAN VAN DIJK", PersonModeInitialSurname, org, "J van Dijk"},
		{"unicode", "Élodie Müller", PersonModeInitialSurname, org, "É Müller"},

		// Single token
		{"single surname", "Mr Smith", PersonModeInitialSurname, org, "Smith"},
		{"single token initials omitted", "Smith", PersonModeInitials, org, ""},
		{"single letter rejected", "J.", PersonModeInitialSurname, org, ""},

		// Joint recipients
		{"joint shared surname initial_surname", "Mr D & Mrs S Morris", PersonModeInitialSurname, org, "D & S Morris"},
		{"joint shared surname full words", "John & Jane Smith", PersonModeInitialSurname, org, "J & J Smith"},
		{"joint shared surname first_name", "John & Jane Smith", PersonModeFirstName, org, "John & Jane"},
		{"joint shared surname initials", "Mr D & Mrs S Morris", PersonModeInitials, org, "DM & SM"},
		{"joint shared surname full_name", "Mr D & Mrs S Morris", PersonModeFullName, org, "D & S Morris"},
		{"joint distinct surnames", "John Smith & Jane Doe", PersonModeInitialSurname, org, "J Smith & J Doe"},
		{"joint with and keyword", "John Smith and Jane Doe", PersonModeInitialSurname, org, "J Smith & J Doe"},
		{"joint >2 rejected", "Alice, Bob & Carol Smith", PersonModeInitialSurname, org, ""},

		// Rejections: placeholders, org echoes, digits, emails
		{"occupier", "The Occupier", PersonModeInitialSurname, org, ""},
		{"na", "N/A", PersonModeInitialSurname, org, ""},
		{"unknown", "Unknown", PersonModeInitialSurname, org, ""},
		{"org echo", "Barchester Healthcare Homes Limited", PersonModeInitialSurname, org, ""},
		{"address with digit", "123 High St", PersonModeInitialSurname, org, ""},
		{"email rejected", "user@example.com", PersonModeInitialSurname, org, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FormatPersonName(tc.raw, tc.mode, tc.org)
			if got != tc.want {
				t.Errorf("FormatPersonName(%q, %q, %q) = %q, want %q", tc.raw, tc.mode, tc.org, got, tc.want)
			}
		})
	}
}
