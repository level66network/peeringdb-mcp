package peeringdb

type Network struct {
	ID int `json:"id"`
	NetworkInfo
}

type NetworkInfo struct {
	ASN             uint32   `json:"asn"`
	Name            string   `json:"name"`
	AKA             string   `json:"aka"`
	Website         string   `json:"website"`
	ASSet           string   `json:"irr_as_set"`
	Types           []string `json:"info_types"`
	Traffic         string   `json:"info_traffic"`
	Scope           string   `json:"info_scope"`
	Prefixes4       int      `json:"info_prefixes4"`
	Prefixes6       int      `json:"info_prefixes6"`
	PolicyGeneral   string   `json:"policy_general"`
	PolicyURL       string   `json:"policy_url"`
	PolicyLocations string   `json:"policy_locations"`
	LookingGlass    string   `json:"looking_glass"`
	RouteServer     string   `json:"route_server"`
	Ratio           string   `json:"info_ratio"`
	RatioRequired   bool     `json:"policy_ratio"`
	Contracts       string   `json:"policy_contracts"`
	Exchanges       int      `json:"ix_count"`
	Facilities      int      `json:"fac_count"`
	Updated         string   `json:"updated" jsonschema:"when the network record last changed"`
	PortsUpdated    string   `json:"netixlan_updated" jsonschema:"when the exchange ports last changed"`
	SitesUpdated    string   `json:"netfac_updated" jsonschema:"when the list of facilities last changed"`
}

type Port struct {
	IXID int    `json:"ix_id"`
	Name string `json:"name"`
	ASN  uint32 `json:"asn"`
	// Speed is in Mbit/s.
	Speed       int    `json:"speed"`
	IPv4        string `json:"ipaddr4"`
	IPv6        string `json:"ipaddr6"`
	RouteServer bool   `json:"is_rs_peer"`
	Operational bool   `json:"operational"`
}

// Presence is a network listed at a facility.
type Presence struct {
	FacilityID int    `json:"fac_id"`
	ASN        uint32 `json:"local_asn"`
	Name       string `json:"name"`
	City       string `json:"city"`
	Country    string `json:"country"`
}

type Exchange struct {
	ID int `json:"id"`
	ExchangeInfo
}

type ExchangeInfo struct {
	Name     string `json:"name"`
	LongName string `json:"name_long"`
	City     string `json:"city"`
	Country  string `json:"country"`
	Website  string `json:"website"`
	Members  int    `json:"net_count"`
}

type Contact struct {
	Role  string `json:"role"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
	URL   string `json:"url"`
}

// Facility is a data centre, with how much PeeringDB lists there.
type Facility struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	City      string `json:"city"`
	Country   string `json:"country"`
	Networks  int    `json:"net_count"`
	Carriers  int    `json:"carrier_count"`
	Exchanges int    `json:"ix_count"`
}

// Carrier is a transport or fibre provider.
type Carrier struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// IXLink says that an exchange is present in a facility, whose name and place it
// carries.
type IXLink struct {
	IXID       int    `json:"ix_id"`
	FacilityID int    `json:"fac_id"`
	Name       string `json:"name"`
	City       string `json:"city"`
	Country    string `json:"country"`
}
