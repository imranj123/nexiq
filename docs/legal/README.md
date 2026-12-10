# Legal texts

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Drafts, **not in force** until counsel has reviewed them and they're published on the public site
(`/terms`, `/privacy`, `/acceptable-use`, `/subprocessors`; the admin app's `features/public/legal.tsx`
shows placeholders until then). The product facts in them are checked against the code; keep them
in step when retention, subprocessors or data collection change.

| Text | For |
|---|---|
| [terms.md](terms.md) | Terms of service, including the end-user licence (ADR 0017) |
| [privacy.md](privacy.md) | Privacy notice for account holders |
| [dpa.md](dpa.md) | Data processing agreement, with its operational annexes |
| [subprocessors.md](subprocessors.md) | Who processes data for NEXIQ |
| [acceptable-use.md](acceptable-use.md) | What may be shown, and the takedown process |

Publishing a new version of the terms: bump `billing.signup.termsVersion` (signup records the
accepted version in `terms_acceptances`), and email account holders before material changes take
effect.
