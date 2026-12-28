package config

// What people get for a system
const (
	Executable = "executable" // a program that runs where it is
	AppZip     = "app"        // a ready .app, in a zip
	Installer  = "installer"  // a program that makes itself an app when it is run
)

// Outputs are the choices for windows.output and linux.output, and MacOutputs
// those for mac.output
var (
	Outputs    = []string{Executable, Installer}
	MacOutputs = []string{Executable, AppZip, Installer}
)

// SystemOptions are for what computers with Windows or Linux get
type SystemOptions struct {
	Output string `json:"output"`
}

func newSystem() SystemOptions { return SystemOptions{Output: Installer} }

// MacOptions are for what Macs get
type MacOptions struct {
	Output        string `json:"output"`
	ID            string `json:"id"`
	SignIdentity  string `json:"signIdentity,omitempty"`
	NotaryProfile string `json:"notaryProfile,omitempty"`
}

func newMac() MacOptions { return MacOptions{Output: Installer} }
