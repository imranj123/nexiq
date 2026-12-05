> **Draft for counsel, not in force.** Facts about the product (what's collected, how long it's kept,
> who processes it) are accurate as of 2026-09-28 and are checked against the code. The legal framing,
> the controller's identity and the jurisdiction clauses need a lawyer.

# Privacy notice

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

NEXIQ runs digital signage: the screens in a venue, and the consoles and app that manage them. This
notice covers the people who use NEXIQ's consoles and app: our customers' staff. It doesn't cover the
public who look at the screens; screens don't collect data about viewers.

**Who we are:** Arshad Aiyoob (NEXIQ; legal entity pending counsel),
https://github.com/arshadaiyoob, the controller of account data. For the
content and screens an organization manages, the organization is the controller and we are its
processor (see the Data Processing Agreement).

**Contact:** privacy@nexiq.app

## What we collect, and why

| Data | Why | Lawful basis |
|---|---|---|
| Name, email address, password (stored only as an argon2id hash), authenticator secret (sealed) | Your account and signing in securely | Contract |
| Your organizations and your role in each | Deciding what you may see and do | Contract |
| Sessions: when and where you signed in (IP address, browser or app) | Letting you see and end sessions; spotting misuse | Legitimate interest (security) |
| The activity log: what you did (published a playlist, rebooted a screen), with IP address and browser | Accountability within your organization; security investigations | Legitimate interest; your organization's instructions |
| Billing contact and subscription (Stripe holds card details; we never see them) | Charging for the service | Contract; legal obligation (tax records) |
| Terms acceptance: version, time, IP address | Proof of what was agreed | Legal obligation / legitimate interest |
| Crash reports from the app (no name, email or content) | Fixing bugs | Legitimate interest |
| Emails we send (address, type, time) | Delivering sign-in links and security notices | Contract |

We don't sell data, use it for advertising, or track you across other apps and sites.

## How long we keep it

| Data | Kept |
|---|---|
| Your account | Until you delete it (More → Delete account in the app, or Security → Your data on the web) |
| Sessions | Until they expire or you end them |
| Activity log | 2 years. When you delete your account, your email, IP address and browser are removed from it; the entries themselves stay for your organization's records |
| Proof-of-play records (which screen played what) | 13 months |
| Stripe notifications | 90 days |
| Unconfirmed signups | 7 days |
| A deleted organization | 30 days, in case it was a mistake, then everything is deleted |
| Backups | 35 days |

## Your rights

You can see, download, correct and delete your data:

- **Download:** Security → Your data → Download my data (a JSON file). This covers your profile,
  memberships, sessions, terms accepted and activity.
- **Correct:** change your name in the console. To change your email, contact us.
- **Delete:** Delete account, in the app or on the web. It takes effect at once. If you're the only
  owner of an organization other people use, you'll be asked to make someone else an owner first.
- **Object or restrict:** email privacy@nexiq.app.
- **Complain:** to your data protection authority.

Your organization controls its content: media, playlists and schedules. Ask your organization's
admins about it.

## Who processes it for us

See [the subprocessor list](subprocessors.md). Data is hosted in [region]. Transfers outside the
EEA/UK rely on [the EU Standard Contractual Clauses / adequacy decisions].

## Security

We use TLS everywhere, and each organization's data is isolated at the database. Passwords are
hashed; second factors are available, and required for owners and staff. Access is logged. See
SECURITY.md for how to report a vulnerability.

## Changes

We'll tell account holders by email before a material change takes effect.
