package domain

type Server struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Loader      string `json:"loader"`
	RAM         int    `json:"ram"`
	Status      string `json:"status"`
	CustomArgs  string `json:"customArgs"`
	JavaVersion int    `json:"-"`
}
