package memory

type Access struct {
	NextInstruction uint64            `json:"nextInstruction"`
	Module          string            `json:"module,omitempty"`
	ModuleOffset    uint64            `json:"moduleOffset,omitempty"`
	Count           int               `json:"count"`
	Registers       map[string]uint64 `json:"registers"`
	Before          []byte            `json:"before,omitempty"`
	After           []byte            `json:"after,omitempty"`
}
