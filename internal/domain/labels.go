package domain

type BusinessLabel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    int32  `json:"color"`
	Revision string `json:"revision"`
}

type LabelChange struct {
	ID        string
	Revision  string
	Name      string
	Chat      string
	MessageID string
	Labeled   *bool
}
