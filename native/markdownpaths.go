package main

// markdownReference identifies a document or image inside the repository.
type markdownReference struct{ path, anchor string }

// repoReference resolves a document-relative reference without crossing the repository boundary.
func repoReference(doc, ref string) *markdownReference {
	// not ported
	return nil
}
