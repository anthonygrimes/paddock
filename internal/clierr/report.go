package clierr

import (
	"os"
	"strings"

	"github.com/anthonygrimes/paddock/internal/buildinfo"
)

// issuesURL is where users report unexpected failures.
const issuesURL = "https://github.com/anthonygrimes/paddock/issues"

// report is what a user needs to report an unexpected failure.
type report struct {
	URL      string `json:"url"`
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Command  string `json:"command"`
}

func newReport() *report {
	return &report{
		URL:      issuesURL,
		Version:  buildinfo.Version(),
		Platform: buildinfo.Platform(),
		Command:  strings.Join(append([]string{"paddock"}, os.Args[1:]...), " "),
	}
}
