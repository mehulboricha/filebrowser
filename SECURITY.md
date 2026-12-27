# Security Policy

## Supported Versions

This fork tracks `v2.63.x` and receives dependency security updates and surgical bug fixes on `master`.

| Version | Supported |
| ------- | --------- |
| 2.63.x (`master`) | ✅ |
| < 2.63  | ❌        |

## Known Upstream Architectural Limitations

- **Command execution (`--disable-exec`):** Disabled by default. If enabled, treat it as shell access on the host.
- **Stateless JWT sessions:** Issued tokens remain valid until they expire.

## Reporting a Vulnerability

Please report security vulnerabilities privately via [GitHub Security Advisories](https://github.com/mehulboricha/filebrowser/security/advisories/new) or open an issue if it is a public dependency CVE.

Include where possible:
- The commit or image tag affected
- Steps to reproduce or CVE/GHSA identifier
- Suggested remediation, if any
