package hosting

import (
	"regexp"
	"strings"

	"github.com/PierreThiollent/adar-mygo/native/internal/shared"
)

var forkName = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// CloudForkURL returns the address of a Bitbucket Cloud fork (fullName "owner/repo") in the form of the remote's
// address (ssh or https); ok is false for a name that is not one.
func CloudForkURL(remoteURL, fullName string) (url string, ok bool) {
	if !forkName.MatchString(fullName) {
		return "", false
	}
	for part := range strings.SplitSeq(fullName, "/") {
		if part == "." || part == ".." {
			return "", false
		}
	}
	if remote, ok := shared.ParseRemoteURL(remoteURL); ok && remote.SSHLike {
		return "git@bitbucket.org:" + fullName + ".git", true
	}
	return "https://bitbucket.org/" + fullName + ".git", true
}
