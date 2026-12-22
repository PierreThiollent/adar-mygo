package shared

// CliStatus says whether the adar command is installed.
type CliStatus struct {
	// Available: the script exists in this build (false in the browser dev bridge or a broken bundle).
	Available bool `json:"available"`
	// Source is the absolute path of the bundled script.
	Source *string `json:"source"`
	// InstalledAt is where adar is linked to this build's script, when installed.
	InstalledAt *string `json:"installedAt"`
	// OnPath: the directory of InstalledAt is on the user's login-shell PATH.
	OnPath bool `json:"onPath"`
	// Conflict is an unrelated adar already where Adar would install (Force replaces it).
	Conflict *string `json:"conflict"`
}

// CliInstallOptions tunes CliAPI.CliInstall.
type CliInstallOptions struct {
	// Force replaces an unrelated adar that is in the way.
	Force bool `json:"force,omitempty"`
}
