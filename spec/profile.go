package spec

type Hours struct {
	Day    int    `json:"day"` // 0 is Sunday
	Opens  string `json:"opens"`
	Closes string `json:"closes"`
}
