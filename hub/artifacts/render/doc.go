// Package render is the interface Artifact render (if-artifact-render in
// docs/architecture/05-building-blocks.arc42.md). It turns the content of an artifact into an HTML
// fragment, the same way on the stage, in the portal and in the wiki (dec-artifact-rendering).
//
// The contract, in short:
//
//   - A request has the path, the content and the name of the schema. It may also have the targets
//     of relative links (target path to address) and the title of the page that shows the artifact.
//   - The answer is an HTML fragment, or a refusal in plain words when the content is larger than
//     the display limit of this interface (MaxBytes). The limit is about display only: it does
//     not limit what the hub stores, checks or syncs. The fragment has no script, no inline style
//     and no raw HTML of the author.
//   - A relative link that the targets name leads to its address. Any other relative link shows
//     only its text. An absolute link and a link to a place on the page stay as they are.
//   - A first heading that repeats the title of the page is left out.
//   - The interface also gives the style sheet of the fragments (CSS): the rules of all parts in
//     one sheet. The caller serves it from its own address.
//   - The artifacts part routes a request to the part that owns the schema, like a check. A
//     Markdown file without a schema goes to the documents part. A file of another kind shows as
//     its text.
//
// The signatures use only types that Go has built in.
package render
