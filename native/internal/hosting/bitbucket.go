package hosting

// CloudForkURL returns the address of a Bitbucket Cloud fork (fullName "owner/repo") in the form of the remote's
// address (ssh or https); ok is false for a name that is not one.
func CloudForkURL(remoteURL, fullName string) (url string, ok bool) {
	// not ported
	return "", false
}
