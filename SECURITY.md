# Security Policy

## Supported Versions

Only the latest released version receives security fixes.
Older versions are not backported.

| Version | Supported |
|---------|-----------|
| Latest  | ✅        |
| Older   | ❌        |

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Use GitHub's private vulnerability reporting instead:
**[Report a vulnerability](https://github.com/aafeher/go-microdata-extract/security/advisories/new)**

Include:
- A description of the vulnerability and its potential impact
- Steps to reproduce or a minimal proof-of-concept
- Affected version(s)

You can expect an acknowledgement within **72 hours** and a status update within **7 days**.
If a fix is warranted, a patched release will be published and you will be credited in the changelog (unless you prefer to remain anonymous).

## Security Considerations

### Network requests

`Extract()` sends one HTTP request, to the URL it is given, and follows its redirects. It sends none when the content is passed in through `urlContent`, and it never requests the URLs it finds in a document.

Only `http` and `https` URLs are requested, but the host is not checked. If the URL comes from an untrusted source and the program has access to an internal network, the request may reach an internal endpoint (**SSRF**), directly or through a redirect. Mitigations:

- Supply a custom `*http.Client` via `SetHTTPClient()` that checks the address of every connection in the `Control` function of its `net.Dialer`. The function is called once the host is resolved and before the connection is made, so the check also holds for redirects and for names that resolve to an internal address. A check of the URL alone does not. Give such a transport no proxy, as `Control` would then see the address of the proxy.
- Restrict or disable redirects with the `CheckRedirect` function of the client.
- Route the requests through an egress proxy that restricts the reachable hosts.

### Resource exhaustion

- `SetMaxBodySize()` caps the size of the response body (default: 10 MB). The limit applies to the content after the transparent gzip decompression of Go's HTTP client. It does **not** apply to content passed in through `urlContent`; limit the size of that yourself.
- `SetFetchTimeout()` limits the time of the request (default: 3 seconds). It is ignored when a custom client is set, so give that client a `Timeout` of its own.
- The context passed to `Extract()` cancels the HTTP request. It does not interrupt the parsing of a document that has been read.
- Documents nested deeper than 512 elements are rejected by `golang.org/x/net/html`. The Microdata, RDFa, Dublin Core and Microformats extractors report this as a `*ParseError`.
- Every enabled syntax processes the document separately and concurrently. Enable only the ones you need with `SetSyntaxes()`.

### Untrusted output

The extracted values are those of the document and are **not sanitised**. Treat them as untrusted input:

- Text values may contain HTML markup. Escape them before you insert them into a page, for example with `html/template`.
- URL values may have any scheme, including `javascript:` and `data:`. Check the scheme before you use a value as a link or a source.
- URL values may point to internal hosts. Requesting them carries the SSRF risk described above.

### TLS verification

By default the package uses Go's standard `http.Client`, which enforces TLS certificate verification. Disabling verification via a custom transport is the caller's responsibility and is strongly discouraged in production.
