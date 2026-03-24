package buildinfo

import "fmt"

var (
	Version   = "dev"
	BuildDate = "unknown"
)

func Text() string {
	return fmt.Sprintf("version: %s\nbuild_date: %s\n", Version, BuildDate)
}
