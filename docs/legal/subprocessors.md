> **Draft for counsel, not in force.** Fill in the bracketed providers when the infrastructure is
> chosen, and publish it at `/subprocessors` before launch. Customers under the DPA get 30 days'
> notice of a new subprocessor.

# Subprocessors

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

| Subprocessor | What for | Data | Where |
|---|---|---|---|
| Hostinger (KVM 2 VPS) | Current single-VM cloud host (API, Postgres, object storage) until Kubernetes in `deploy/` | Everything the service holds | As provisioned; see [hostinger-kvm2.md](../runbooks/hostinger-kvm2.md) |
| [Cloud provider: AWS / Google Cloud / Azure] | Later production hosting: the cloud, the database, the media bucket, backups | Everything the service holds | [Region] |
| Cloudflare | CDN and firewall in front of the service and the content domain; Turnstile on signup | Requests (IP address, headers), cached media | Global edge |
| payments.lk (with Payable) | Billing in Sri Lanka: subscriptions, invoices, card payments | Billing contact, organization name, subscription; card details (payments.lk only) | Sri Lanka |
| Stripe (when enabled) | Billing: subscriptions, invoices, card payments | Billing contact, organization name, subscription; card details (Stripe only) | US / EU |
| [Email provider] | Sending sign-in links, invitations and security notices | Email address, name, message content | [Region] |
| Sentry | Crash reports from the app | Stack traces, device model, app version (no name, email or content) | [US / EU region] |
| Expo (EAS) | Building the app and delivering its updates | App build artifacts; update requests (app version, platform) | US |
| Apple, Google | App distribution (App Store, Google Play) | As their store terms, not NEXIQ's data | Global |

Screens in venues connect only to NEXIQ's cloud and the content domain.
