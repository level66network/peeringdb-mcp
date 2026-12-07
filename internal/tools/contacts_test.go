package tools_test

import "testing"

type contactList struct {
	ASN      uint32 `json:"asn"`
	Total    int    `json:"total"`
	Contacts []struct {
		Role  string `json:"role"`
		Name  string `json:"name"`
		Email string `json:"email"`
		Phone string `json:"phone"`
	} `json:"contacts"`
	Note string `json:"note"`
}

func TestContacts(t *testing.T) {
	out := succeed[contactList](t, sample(), "network_contacts", args{"asn": 64500})
	if out.ASN != 64500 || out.Total != 2 || out.Note != "" || out.Contacts[0].Email != "noc@example.net" || out.Contacts[0].Phone != "+1 555 0100" {
		t.Errorf("out = %+v", out)
	}
}

func TestContactsFilterByRole(t *testing.T) {
	out := succeed[contactList](t, sample(), "network_contacts", args{"asn": 64500, "role": "noc"})
	if out.Total != 1 || out.Contacts[0].Role != "NOC" {
		t.Errorf("out = %+v", out)
	}
}

func TestNoVisibleContacts(t *testing.T) {
	out := succeed[contactList](t, sample(), "network_contacts", args{"asn": 64501})
	if out.Total != 0 || out.Contacts == nil || out.Note == "" {
		t.Errorf("out = %+v", out)
	}
}
