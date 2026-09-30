# Security policy

## Reporting a vulnerability

Email **security@nexiq.app** (or the contact in `/.well-known/security.txt` on any NEXIQ host). Please
include what you found, how to reproduce it, and what it lets an attacker do. Encrypt the report if
you like: ask for our key in a first message.

We will:

- acknowledge the report within **3 business days**;
- tell you within **10 business days** what we think of it and when we expect a fix;
- fix critical issues as a priority, and aim to fix every valid report within **90 days**;
- credit you when the fix ships, if you'd like.

Please give us that time before telling anyone else.

## Scope

In scope:

- the NEXIQ cloud (`*.nexiq.app`), including the consoles, the API and the device gateway;
- the NEXIQ mobile app;
- the screen software (nexiqd, the TV player, the OS images and their update path).

Out of scope:

- denial of service, and volumetric or automated scanning that degrades the service;
- social engineering of staff or customers;
- physical attacks on screens you don't own;
- reports only from automated tools, without a demonstrated impact;
- missing headers or settings that have no security consequence;
- third-party services we use (report those to them).

## Safe harbour

We will not pursue or support legal action against research that:

- is done in good faith, within the scope above;
- avoids privacy violations, data destruction and service disruption;
- uses only accounts and organizations you own or have permission to test;
- stops as soon as you reach someone else's data, and reports it.

There is no bug bounty at present.
