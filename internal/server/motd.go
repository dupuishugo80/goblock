package server

// MOTD models the JSON payload Mojang clients expect in the status
// (server-list) response.
type MOTD struct {
	Version     MOTDVersion     `json:"version"`
	Players     MOTDPlayers     `json:"players"`
	Description MOTDDescription `json:"description"`
	Favicon     string          `json:"favicon,omitempty"`
}

type MOTDVersion struct {
	Name     string `json:"name"`
	Protocol int    `json:"protocol"`
}

type MOTDPlayers struct {
	Max    int                `json:"max"`
	Online int                `json:"online"`
	Sample []MOTDPlayerSample `json:"sample,omitempty"`
}

type MOTDPlayerSample struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

type MOTDDescription struct {
	Text string `json:"text"`
}

// buildDefaultMOTD synthesises the initial MOTD payload from server
// configuration. Player counts are filled in dynamically when
// responding to a status request.
func buildDefaultMOTD(config Config) *MOTD {
	return &MOTD{
		Version: MOTDVersion{
			Name:     config.MinecraftVersion,
			Protocol: config.ProtocolVersion,
		},
		Players: MOTDPlayers{
			Max: config.MaxPlayers,
		},
		Description: MOTDDescription{
			Text: config.DisplayName,
		},
	}
}
